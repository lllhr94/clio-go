import Foundation

/// One open WebSocket to the brain. Text frames only.
public protocol BrainConnection: Sendable {
    func send(_ text: String) async throws
    /// Next text frame. Throws when the connection is closed or fails.
    func receive() async throws -> String
    func close() async
}

/// Opens connections to the brain (through the tailnet on the phone, an
/// in-process fake in tests). Carries the device token itself.
public protocol BrainTransport: Sendable {
    func connect() async throws -> any BrainConnection
}

public struct BrainClientTiming: Sendable {
    /// How long a sent message waits for its receipt before it is undelivered.
    public var receiptTimeout: Duration
    /// How long a model-settings command waits for its receipt. Longer than
    /// `receiptTimeout` because the brain checks a new key with DeepSeek first.
    public var modelReceiptTimeout: Duration
    public var welcomeTimeout: Duration
    /// Waits between reconnect attempts; the last one repeats.
    public var backoff: [Duration]

    public init(receiptTimeout: Duration = .seconds(15), modelReceiptTimeout: Duration = .seconds(45),
                welcomeTimeout: Duration = .seconds(10),
                backoff: [Duration] = [.seconds(1), .seconds(2), .seconds(4), .seconds(8), .seconds(15)]) {
        self.receiptTimeout = receiptTimeout
        self.modelReceiptTimeout = modelReceiptTimeout
        self.welcomeTimeout = welcomeTimeout
        self.backoff = backoff
    }
}

public enum SendRefusal: Error, Equatable, CustomStringConvertible {
    case notConnected
    case syncing
    case readOnly(WriteAccess)
    case emptyText
    case unknownMessage

    public var description: String {
        switch self {
        case .notConnected: "没连上大脑，字先留在输入框里"
        case .syncing: "正在和大脑同步，稍等一下再发"
        case .readOnly(.stale): "这台节点的纪元过期了，不能写"
        case .readOnly: "这台不是主节点，只能看"
        case .emptyText: "没有要发的字"
        case .unknownMessage: "这条消息已经不在了"
        }
    }
}

/// Talks protocol v0 with the brain: keeps one connection while started,
/// applies the seq and epoch rules, tracks receipts and the outbox, and keeps
/// the disposable cache. Never resends on its own.
///
/// Per connection: `hello {lastSeq?}` → `welcome` → replayed events and
/// snapshots → `ready`. Commands and lists go out only after `ready`.
@MainActor
public final class BrainClient {
    public private(set) var state = ClientState()

    private let transport: any BrainTransport
    private let store: any LocalStore
    private let timing: BrainClientTiming
    private let makeID: @Sendable () -> String

    private var loop: Task<Void, Never>?
    /// Set once the connection is `ready`; commands go out on it.
    private var connection: (any BrainConnection)?
    private var pendingCommands: [String: String] = [:]
    private var observers: [Int: @MainActor (ClientState) -> Void] = [:]
    private var nextObserver = 0
    private var cacheSaveScheduled = false

    /// The session on screen. Its messages are listed when not cached.
    public var focusedSessionId: String? {
        didSet {
            if let id = focusedSessionId, id != oldValue, state.messages[id] == nil { loadMessages(sessionId: id) }
        }
    }

    public init(transport: any BrainTransport, store: any LocalStore,
                timing: BrainClientTiming = BrainClientTiming(),
                makeID: @escaping @Sendable () -> String = { UUID().uuidString.lowercased() }) {
        self.transport = transport
        self.store = store
        self.timing = timing
        self.makeID = makeID
        state.markers = store.loadMarkers()
        if let cache = store.loadCache(), cache.epoch == state.markers.maxEpoch,
           cache.nodeId == nil || cache.nodeId == state.markers.nodeId {
            state.replaceSessions(cache.sessions)
            for m in cache.messages { state.messages[m.sessionId, default: []].append(m) }
            for k in state.messages.keys { state.messages[k]?.sort { $0.seq < $1.seq } }
            state.replaceMemories(cache.memories)
            state.outbox = cache.outbox
        }
        // Anything that was mid-flight when the app last quit got no receipt.
        state.markSendingUndelivered()
    }

    // MARK: - Observing

    @discardableResult
    public func observe(_ body: @escaping @MainActor (ClientState) -> Void) -> Int {
        nextObserver += 1
        observers[nextObserver] = body
        body(state)
        return nextObserver
    }

    public func removeObserver(_ token: Int) { observers[token] = nil }

    @discardableResult
    private func mutate<T>(_ change: (inout ClientState) -> T) -> T {
        let result = change(&state)
        for o in observers.values { o(state) }
        return result
    }

    /// Sets the connection label shown while the tailnet comes up.
    public func setConnection(_ c: ConnectionState) { mutate { $0.connection = c } }

    // MARK: - Lifecycle

    public var isRunning: Bool { loop != nil }

    /// Starts connecting and keeps reconnecting until `stop()`.
    public func start() {
        guard loop == nil else { return }
        loop = Task { [weak self] in await self?.runLoop() }
    }

    /// Closes the connection (app going to the background). Messages waiting for
    /// a receipt become undelivered.
    public func stop(reason: String = "App 在后台，已断开") {
        loop?.cancel()
        loop = nil
        dropConnection(reason: reason)
    }

    /// Reasons to reconnect at once instead of waiting out the backoff.
    private enum Resync: Error {
        /// Our cursor was wrong for this node or epoch; reconnect without one.
        case fresh
        /// A delta did not line up; reconnect from the last applied seq for a snapshot.
        case snapshot
    }

    private func runLoop() async {
        var attempt = 0
        var quick = 0
        while !Task.isCancelled {
            mutate { $0.connection = .connecting }
            var reason = "连不上大脑"
            do {
                let conn = try await transport.connect()
                if Task.isCancelled { await conn.close(); return }
                attempt = 0
                try await run(conn)
                reason = "和大脑的连接断了"
            } catch is CancellationError {
                return
            } catch BrainClientError.unauthorized {
                if Task.isCancelled { return }
                dropConnection(reason: BrainClientError.unauthorized.plainWords)
                mutate { $0.connection = .unauthorized }
                loop = nil
                return
            } catch let e where Self.isQuickRetry(e) {
                if Task.isCancelled { return }
                if case BrainClientError.cursorAhead = e { forgetCursor() }
                quick += 1
                // Three quick rounds in a row fall back to the normal backoff.
                if quick <= 3 {
                    dropConnection(reason: "正在重新同步", quiet: true)
                    continue
                }
                reason = "和大脑同步不上"
            } catch {
                reason = Self.describe(error)
            }
            if Task.isCancelled { return }
            quick = 0
            dropConnection(reason: reason)
            let wait = timing.backoff.isEmpty ? .seconds(5) : timing.backoff[min(attempt, timing.backoff.count - 1)]
            attempt += 1
            try? await Task.sleep(for: wait)
        }
    }

    private static func isQuickRetry(_ e: any Error) -> Bool {
        switch e {
        case is Resync, BrainClientError.cursorAhead, BrainClientError.epochChanged: true
        default: false
        }
    }

    private func forgetCursor() {
        mutate {
            $0.dropCache()
            $0.markers.lastSeq = nil
        }
        store.saveMarkers(state.markers)
    }

    private func dropConnection(reason: String, quiet: Bool = false) {
        if let c = connection { Task { await c.close() } }
        connection = nil
        pendingCommands = [:]
        mutate {
            $0.markSendingUndelivered()
            $0.expireModelCommands()
            if !quiet { $0.connection = .offline(reason: reason) }
        }
        scheduleCacheSave()
    }

    private func run(_ conn: any BrainConnection) async throws {
        defer { Task { await conn.close() } }
        let sentLastSeq = state.markers.lastSeq
        try await conn.send(SyncRules.hello(for: state.markers).encoded())
        let welcome = try await firstWelcome(conn)
        let d = SyncRules.onWelcome(welcome, markers: state.markers, sentLastSeq: sentLastSeq)
        mutate {
            if d.dropCache { $0.dropCache() }
            $0.welcome = welcome
            $0.access = d.access
            $0.markers = d.markers
            $0.connection = .syncing
        }
        store.saveMarkers(state.markers)
        if d.dropCache { scheduleCacheSave() }
        if d.reconnectFresh { throw Resync.fresh }

        let ignore = d.ignoreData
        var ready = false

        while true {
            try Task.checkCancellation()
            let frame = try await conn.receive()
            try Task.checkCancellation()
            guard let msg = try? ServerMessage.decode(frame) else { continue }
            switch msg {
            case .welcome, .unknown:
                break
            case .event(let e):
                // A stale node's events belong to an old history; never cache them.
                guard !ignore else { continue }
                if mutate({ $0.apply(e) }) {
                    store.saveMarkers(state.markers)
                    scheduleCacheSave()
                    // `ready` lists memories anyway; after it, re-list on each change.
                    if ready, ClientState.touchesMemories(e) {
                        try await conn.send(ClientCommand.memoryList.encoded())
                    }
                    if ready, ClientState.touchesModels(e) {
                        try await conn.send(ClientCommand.modelsList.encoded())
                    }
                }
            case .snapshot(let s):
                guard !ignore else { continue }
                mutate { $0.apply(s) }
            case .delta(let delta):
                guard !ignore else { continue }
                if mutate({ $0.apply(delta) }) == .mismatch { throw Resync.snapshot }
            case .ready:
                ready = true
                connection = conn
                mutate { $0.connection = .online }
                guard !ignore else { continue }
                try await conn.send(ClientCommand.sessionsList.encoded())
                try await conn.send(ClientCommand.memoryList.encoded())
                try await conn.send(ClientCommand.modelsList.encoded())
                if let id = focusedSessionId, sentLastSeq == nil || state.messages[id] == nil {
                    try await conn.send(ClientCommand.messagesList(
                        sessionId: id, beforeSeq: nil, limit: messagesListMaxLimit).encoded())
                }
            case .receipt(let r):
                handle(r)
            case .sessionsList(let list):
                guard !ignore else { continue }
                mutate { $0.replaceSessions(list) }
                scheduleCacheSave()
            case .messagesList(let page):
                guard !ignore else { continue }
                mutate { $0.mergeMessages(page) }
                scheduleCacheSave()
            case .memoryList(let list):
                guard !ignore else { continue }
                mutate { $0.replaceMemories(list) }
                scheduleCacheSave()
            case .modelsList(let catalog):
                guard !ignore else { continue }
                mutate { $0.replaceModels(catalog) }
            case .codexLogin(let login):
                guard !ignore else { continue }
                mutate { $0.apply(login) }
                if ready, login.status == .succeeded {
                    try await conn.send(ClientCommand.modelsList.encoded())
                }
            case .error(let code):
                if code == "cursor_ahead" { throw BrainClientError.cursorAhead }
                mutate { $0.lastError = plainWords(forErrorCode: code) }
            }
        }
    }

    private func firstWelcome(_ conn: any BrainConnection) async throws -> Welcome {
        let timeout = timing.welcomeTimeout
        return try await withThrowingTaskGroup(of: Welcome?.self) { group in
            group.addTask {
                while true {
                    switch try ServerMessage.decode(try await conn.receive()) {
                    case .welcome(let w): return w
                    case .error("cursor_ahead"): throw BrainClientError.cursorAhead
                    default: continue
                    }
                }
            }
            group.addTask {
                try await Task.sleep(for: timeout)
                // Closing unblocks the reader, which may not react to cancellation.
                await conn.close()
                return nil
            }
            defer { group.cancelAll() }
            guard let first = try await group.next(), let w = first else {
                throw BrainClientError.noWelcome
            }
            return w
        }
    }

    // MARK: - Incoming

    private func handle(_ r: Receipt) {
        if mutate({ $0.applyModelReceipt(r) }) {
            // The brain's account state moved; ask for it rather than guess.
            if r.status != .rejected { request(.modelsList) }
            return
        }
        if let label = pendingCommands.removeValue(forKey: r.id) {
            if r.status == .rejected {
                mutate { $0.lastError = "\(label)没成功：\(r.plainReason)" }
            }
            return
        }
        mutate { $0.applySendReceipt(r) }
        scheduleCacheSave()
    }

    // MARK: - Lists

    private func request(_ cmd: ClientCommand) {
        guard let conn = connection else { return }
        let frame = try? cmd.encoded()
        Task { try? await conn.send(frame ?? "") }
    }

    /// Loads the newest messages of a session.
    public func loadMessages(sessionId: String) {
        request(.messagesList(sessionId: sessionId, beforeSeq: nil, limit: messagesListMaxLimit))
    }

    /// Loads the page before the oldest loaded message, if there is one.
    public func loadOlderMessages(sessionId: String) {
        guard let before = state.olderMessages[sessionId] else { return }
        request(.messagesList(sessionId: sessionId, beforeSeq: before, limit: messagesListMaxLimit))
    }

    public func refreshMemories() { request(.memoryList) }

    public func refreshModels() { request(.modelsList) }

    // MARK: - Commands

    private func checkWritable() throws -> any BrainConnection {
        if state.connection == .syncing { throw SendRefusal.syncing }
        guard let conn = connection, state.connection == .online else { throw SendRefusal.notConnected }
        guard let access = state.access, access.canWrite else {
            throw SendRefusal.readOnly(state.access ?? .readOnlyNotPrimary(.other("unknown")))
        }
        return conn
    }

    /// Sends a message. Throws (and leaves no outbox entry) when it cannot go
    /// out now; the UI keeps the text in the composer.
    @discardableResult
    /// `provider` picks who answers a new conversation (nil: the brain's
    /// default); it is not sent when continuing one.
    public func send(text: String, sessionId: String?, assistantId: String? = nil,
                     provider: ModelProvider? = nil) throws -> String {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { throw SendRefusal.emptyText }
        let conn = try checkWritable()
        let entry = OutgoingMessage(id: makeID(), sessionId: sessionId, assistantId: assistantId,
                                    provider: sessionId == nil ? provider : nil,
                                    text: trimmed, state: .sending, createdAt: Date())
        mutate { $0.outbox.append(entry) }
        transmit(entry, on: conn)
        return entry.id
    }

    /// Resends an undelivered message with the same id. Only on the user's tap.
    public func resend(id: String) throws {
        guard let entry = state.outbox.first(where: { $0.id == id }) else { throw SendRefusal.unknownMessage }
        guard entry.state == .undelivered else { return }
        let conn = try checkWritable()
        mutate {
            if let i = $0.outbox.firstIndex(where: { $0.id == id }) { $0.outbox[i].state = .sending }
        }
        transmit(entry, on: conn)
    }

    /// Drops an undelivered or rejected message from the phone.
    public func discard(id: String) {
        mutate { $0.outbox.removeAll { $0.id == id && $0.state != .sending } }
        scheduleCacheSave()
    }

    private func transmit(_ entry: OutgoingMessage, on conn: any BrainConnection) {
        let timeout = timing.receiptTimeout
        // A resend carries the same provider: the brain only deduplicates a
        // repeat with identical content.
        let frame = try? ClientCommand.send(id: entry.id, sessionId: entry.sessionId,
                                            assistantId: entry.assistantId, provider: entry.provider,
                                            text: entry.text).encoded()
        Task { [weak self] in
            do {
                try await conn.send(frame ?? "")
            } catch {
                self?.mutate { $0.markUndelivered(id: entry.id) }
                return
            }
            try? await Task.sleep(for: timeout)
            guard let self else { return }
            // The wait does not restart on reconnect: once it is over, the message is undelivered.
            self.mutate { $0.markUndelivered(id: entry.id) }
            self.scheduleCacheSave()
        }
    }

    public func stopTurn(sessionId: String) throws {
        let conn = try checkWritable()
        try fire(.stop(id: makeID(), sessionId: sessionId), label: "停止", on: conn)
    }

    public func confirmMemory(_ memoryId: String) throws {
        try fire(.memoryConfirm(id: makeID(), memoryId: memoryId), label: "确认记忆", on: checkWritable())
    }

    public func updateMemory(_ memoryId: String, text: String) throws {
        try fire(.memoryUpdate(id: makeID(), memoryId: memoryId, text: text), label: "修改记忆", on: checkWritable())
    }

    public func deleteMemory(_ memoryId: String) throws {
        try fire(.memoryDelete(id: makeID(), memoryId: memoryId), label: "删除记忆", on: checkWritable())
    }

    private func fire(_ cmd: ClientCommand, label: String, on conn: any BrainConnection) throws {
        guard let id = cmd.id else { return }
        pendingCommands[id] = label
        let frame = try cmd.encoded()
        Task { [weak self] in
            do { try await conn.send(frame) } catch {
                self?.mutate { $0.lastError = "\(label)没送出去" }
            }
        }
    }

    // MARK: - Model settings

    /// Hands a DeepSeek key to the brain, which verifies it before saving.
    /// The key is not kept on the phone; the caller should clear its field.
    @discardableResult
    public func setDeepSeekKey(_ key: SecretText) throws -> String {
        let trimmed = SecretText(key.reveal().trimmingCharacters(in: .whitespacesAndNewlines))
        guard !trimmed.isEmpty else { throw SendRefusal.emptyText }
        return try fireModel(.modelsSetKey(id: makeID(), provider: .deepseek, apiKey: trimmed), kind: .setKey)
    }

    @discardableResult
    public func removeDeepSeekKey() throws -> String {
        try fireModel(.modelsRemoveKey(id: makeID(), provider: .deepseek), kind: .removeKey)
    }

    /// Sets the global default (or one assistant's).
    @discardableResult
    public func setDefaultModel(provider: ModelProvider, model: String, assistantId: String? = nil) throws -> String {
        try fireModel(.modelsSetDefault(id: makeID(), assistantId: assistantId, provider: provider, model: model),
                      kind: .setDefault)
    }

    /// Starts the ChatGPT device-code sign-in; the code arrives as a push.
    @discardableResult
    public func startCodexLogin() throws -> String {
        mutate { $0.codexLogin = nil }
        return try fireModel(.codexLoginStart(id: makeID()), kind: .loginStart)
    }

    @discardableResult
    public func cancelCodexLogin() throws -> String {
        try fireModel(.codexLoginCancel(id: makeID()), kind: .loginCancel)
    }

    @discardableResult
    public func logoutCodex() throws -> String {
        try fireModel(.codexLogout(id: makeID()), kind: .logout)
    }

    /// Forgets a finished sign-in or outcome once the page has shown it.
    public func clearModelOutcome(_ kind: ModelCommandKind) {
        mutate {
            $0.modelOutcomes[kind] = nil
            if kind == .loginStart, let l = $0.codexLogin, !l.isPending { $0.codexLogin = nil }
        }
    }

    private func fireModel(_ cmd: ClientCommand, kind: ModelCommandKind) throws -> String {
        let conn = try checkWritable()
        guard let id = cmd.id else { throw SendRefusal.unknownMessage }
        let frame = try cmd.encoded()
        mutate { $0.beginModelCommand(id: id, kind: kind) }
        let timeout = timing.modelReceiptTimeout
        Task { [weak self] in
            do {
                try await conn.send(frame)
            } catch {
                self?.mutate { $0.expireModelCommand(id: id) }
                return
            }
            try? await Task.sleep(for: timeout)
            self?.mutate { $0.expireModelCommand(id: id) }
        }
        return id
    }

    public func clearError() { mutate { $0.lastError = nil } }

    /// Forgets all brain data and markers (re-pairing).
    public func reset() {
        stop(reason: "还没配对")
        store.wipe()
        mutate {
            $0 = ClientState()
            $0.connection = .notPaired
        }
    }

    /// Seeds markers from a fresh pairing so an older epoch is recognised as
    /// stale and the first hello asks for a full replay.
    public func adoptPairing(epoch: Int64, nodeId: String) {
        mutate {
            if epoch >= $0.markers.maxEpoch {
                $0.markers = SyncMarkers(maxEpoch: epoch, lastSeq: nil, nodeId: nodeId)
            }
        }
        store.saveMarkers(state.markers)
    }

    // MARK: - Cache

    private func scheduleCacheSave() {
        guard !cacheSaveScheduled else { return }
        cacheSaveScheduled = true
        Task { [weak self] in
            try? await Task.sleep(for: .milliseconds(500))
            guard let self else { return }
            self.cacheSaveScheduled = false
            let s = self.state
            self.store.saveCache(CacheSnapshot(
                epoch: s.markers.maxEpoch,
                nodeId: s.markers.nodeId,
                sessions: Array(s.sessions.values),
                messages: s.messages.values.flatMap { $0 },
                memories: Array(s.memories.values),
                outbox: s.outbox))
        }
    }

    static func describe(_ error: any Error) -> String {
        if let e = error as? PlainWordsError { return e.plainWords }
        return "连不上大脑：\(error.localizedDescription)"
    }
}

/// An error that already explains itself in plain words for the UI.
public protocol PlainWordsError: Error {
    var plainWords: String { get }
}

public enum BrainClientError: Error, PlainWordsError {
    case noWelcome
    /// The WebSocket upgrade was refused with 401: missing, wrong or revoked token.
    case unauthorized
    /// The brain closed with 4001: its epoch changed. Reconnect at once.
    case epochChanged
    /// The brain says our cursor is ahead of its history.
    case cursorAhead

    public var plainWords: String {
        switch self {
        case .noWelcome: "大脑没有应答"
        case .unauthorized: "大脑不认这台手机了，要重新配对"
        case .epochChanged: "大脑换了纪元，正在重连"
        case .cursorAhead: "手机记的进度比大脑新，正在重新同步"
        }
    }
}

extension SendRefusal: PlainWordsError {
    public var plainWords: String { description }
}

extension PairingPayload.Invalid: PlainWordsError {
    public var plainWords: String { description }
}
