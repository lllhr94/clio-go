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
    public var welcomeTimeout: Duration
    /// Waits between reconnect attempts; the last one repeats.
    public var backoff: [Duration]

    public init(receiptTimeout: Duration = .seconds(15), welcomeTimeout: Duration = .seconds(10),
                backoff: [Duration] = [.seconds(1), .seconds(2), .seconds(4), .seconds(8), .seconds(15)]) {
        self.receiptTimeout = receiptTimeout
        self.welcomeTimeout = welcomeTimeout
        self.backoff = backoff
    }
}

public enum SendRefusal: Error, Equatable, CustomStringConvertible {
    case notConnected
    case readOnly(WriteAccess)
    case emptyText
    case unknownMessage

    public var description: String {
        switch self {
        case .notConnected: "没连上大脑，字先留在输入框里"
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
@MainActor
public final class BrainClient {
    public private(set) var state = ClientState()

    private let transport: any BrainTransport
    private let store: any LocalStore
    private let timing: BrainClientTiming
    private let makeID: @Sendable () -> String

    private var loop: Task<Void, Never>?
    private var connection: (any BrainConnection)?
    private var pendingQueries: [String: Query] = [:]
    private var pendingCommands: [String: String] = [:]
    private var observers: [Int: @MainActor (ClientState) -> Void] = [:]
    private var nextObserver = 0
    private var cacheSaveScheduled = false

    /// The session whose messages are loaded after a fresh (non-replay) start.
    public var focusedSessionId: String? {
        didSet {
            if let id = focusedSessionId, id != oldValue, state.messages[id] == nil { loadMessages(sessionId: id) }
        }
    }

    private enum Query {
        case sessions
        case messages(sessionId: String)
        case memories
    }

    public init(transport: any BrainTransport, store: any LocalStore,
                timing: BrainClientTiming = BrainClientTiming(),
                makeID: @escaping @Sendable () -> String = { UUID().uuidString.lowercased() }) {
        self.transport = transport
        self.store = store
        self.timing = timing
        self.makeID = makeID
        state.markers = store.loadMarkers()
        if let cache = store.loadCache(), cache.epoch == state.markers.maxEpoch {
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

    private func mutate(_ change: (inout ClientState) -> Void) {
        change(&state)
        for o in observers.values { o(state) }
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

    private func runLoop() async {
        var attempt = 0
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
            } catch {
                reason = Self.describe(error)
            }
            if Task.isCancelled { return }
            dropConnection(reason: reason)
            let wait = timing.backoff.isEmpty ? .seconds(5) : timing.backoff[min(attempt, timing.backoff.count - 1)]
            attempt += 1
            try? await Task.sleep(for: wait)
        }
    }

    private func dropConnection(reason: String) {
        if let c = connection { Task { await c.close() } }
        connection = nil
        pendingQueries = [:]
        pendingCommands = [:]
        mutate {
            $0.markSendingUndelivered()
            $0.connection = .offline(reason: reason)
        }
        scheduleCacheSave()
    }

    private func run(_ conn: any BrainConnection) async throws {
        let welcome = try await firstWelcome(conn)
        let decision = SyncRules.onWelcome(welcome, markers: state.markers)
        connection = conn
        mutate {
            if decision.dropCache { $0.dropCache() }
            $0.welcome = welcome
            $0.access = decision.access
            $0.markers = decision.markers
            $0.connection = .online
        }
        store.saveMarkers(state.markers)

        if let hello = decision.hello {
            try await conn.send(hello.encoded())
            if case .hello(nil) = hello {
                // Fresh start: list instead of replaying.
                try await query(.sessions, on: conn)
                try await query(.memories, on: conn)
                if let id = focusedSessionId { try await query(.messages(sessionId: id), on: conn) }
            }
        }

        while true {
            try Task.checkCancellation()
            let frame = try await conn.receive()
            try Task.checkCancellation()
            guard let msg = try? ServerMessage.decode(frame) else { continue }
            handle(msg, stale: decision.hello == nil)
        }
    }

    private func firstWelcome(_ conn: any BrainConnection) async throws -> Welcome {
        let timeout = timing.welcomeTimeout
        return try await withThrowingTaskGroup(of: Welcome?.self) { group in
            group.addTask {
                while true {
                    if case .welcome(let w) = try ServerMessage.decode(try await conn.receive()) { return w }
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

    private func handle(_ msg: ServerMessage, stale: Bool) {
        switch msg {
        case .welcome:
            break
        case .event(let e):
            // A stale node's events belong to an old history; never cache them.
            guard !stale else { return }
            mutate { $0.apply(e) }
            store.saveMarkers(state.markers)
            scheduleCacheSave()
        case .delta(let d):
            guard !stale else { return }
            mutate { $0.apply(d) }
        case .receipt(let r):
            handle(r)
        case .unknown:
            break
        }
    }

    private func handle(_ r: Receipt) {
        if let q = pendingQueries.removeValue(forKey: r.id) {
            guard r.status != .rejected else {
                mutate { $0.lastError = r.reason ?? "大脑拒绝了这次读取" }
                return
            }
            mutate {
                switch q {
                case .sessions:
                    if let list = QueryResult.sessions(r.result) { $0.replaceSessions(list) }
                case .messages(let sessionId):
                    if let list = QueryResult.messages(r.result) { $0.mergeMessages(list, sessionId: sessionId) }
                case .memories:
                    if let list = QueryResult.memories(r.result) { $0.replaceMemories(list) }
                }
            }
            scheduleCacheSave()
            return
        }
        if let kind = pendingCommands.removeValue(forKey: r.id) {
            if r.status == .rejected {
                mutate { $0.lastError = "\(kind)没成功：\(r.reason ?? "大脑拒绝了")" }
            }
            return
        }
        mutate { $0.applySendReceipt(r) }
        scheduleCacheSave()
    }

    // MARK: - Commands

    private func query(_ q: Query, on conn: any BrainConnection) async throws {
        let id = makeID()
        let cmd: ClientCommand = switch q {
        case .sessions: .sessionsList(id: id)
        case .messages(let sessionId): .messagesList(id: id, sessionId: sessionId, beforeSeq: nil, limit: 100)
        case .memories: .memoryList(id: id)
        }
        pendingQueries[id] = q
        try await conn.send(cmd.encoded())
    }

    /// Loads the newest messages of a session.
    public func loadMessages(sessionId: String) {
        guard let conn = connection else { return }
        Task { try? await query(.messages(sessionId: sessionId), on: conn) }
    }

    public func refreshMemories() {
        guard let conn = connection else { return }
        Task { try? await query(.memories, on: conn) }
    }

    private func checkWritable() throws -> any BrainConnection {
        guard let conn = connection, state.connection == .online else { throw SendRefusal.notConnected }
        guard let access = state.access, access.canWrite else {
            throw SendRefusal.readOnly(state.access ?? .readOnlyNotPrimary(.other("unknown")))
        }
        return conn
    }

    /// Sends a message. Throws (and leaves no outbox entry) when it cannot go
    /// out now; the UI keeps the text in the composer.
    @discardableResult
    public func send(text: String, sessionId: String?, assistantId: String? = nil) throws -> String {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { throw SendRefusal.emptyText }
        let conn = try checkWritable()
        let entry = OutgoingMessage(id: makeID(), sessionId: sessionId, assistantId: assistantId,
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
        let frame = try? ClientCommand.send(id: entry.id, sessionId: entry.sessionId,
                                            assistantId: entry.assistantId, text: entry.text).encoded()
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

    /// Seeds markers from a fresh pairing so an older epoch is recognised as stale.
    public func adoptPairing(epoch: Int64, nodeId: String) {
        mutate {
            if epoch > $0.markers.maxEpoch {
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
    case unauthorized

    public var plainWords: String {
        switch self {
        case .noWelcome: "大脑没有应答"
        case .unauthorized: "大脑不认这台手机了，要重新配对"
        }
    }
}

extension SendRefusal: PlainWordsError {
    public var plainWords: String { description }
}

extension PairingPayload.Invalid: PlainWordsError {
    public var plainWords: String { description }
}
