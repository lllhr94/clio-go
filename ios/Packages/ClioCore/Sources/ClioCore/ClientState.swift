import Foundation

/// A message the phone sent and the brain has not yet shown back as an event.
public struct OutgoingMessage: Sendable, Equatable, Codable, Identifiable {
    public enum State: Sendable, Equatable, Codable {
        /// On the wire, waiting for a receipt.
        case sending
        /// Receipt arrived (accepted or duplicate); waiting for the events it
        /// committed (up to the receipt's seq) to arrive.
        case delivered
        /// No receipt before the connection dropped or the wait ran out. Not
        /// resent automatically; the user taps to resend with the same id.
        case undelivered
        case rejected(reason: String?)
    }

    /// The idempotent `send` id, reused on resend.
    public var id: String
    public var sessionId: String?
    public var assistantId: String?
    /// Who answers a new conversation; nil follows the brain's default.
    public var provider: ModelProvider?
    public var text: String
    public var state: State
    public var createdAt: Date
    /// From the receipt: the last event committed with this send.
    public var committedSeq: Int64?

    public init(id: String, sessionId: String?, assistantId: String?, provider: ModelProvider? = nil,
                text: String, state: State, createdAt: Date, committedSeq: Int64? = nil) {
        self.id = id
        self.sessionId = sessionId
        self.assistantId = assistantId
        self.provider = provider
        self.text = text
        self.state = state
        self.createdAt = createdAt
        self.committedSeq = committedSeq
    }
}

public enum ConnectionState: Sendable, Equatable {
    case notPaired
    case joiningNetwork
    case connecting
    /// Connected; the brain is replaying what the phone missed.
    case syncing
    case online
    /// Not connected. `reason` is plain words for the UI.
    case offline(reason: String)
    /// The brain refused the device token: pair again. No retries.
    case unauthorized
}

/// What applying a `delta` did.
public enum DeltaOutcome: Sendable, Equatable {
    case applied
    /// For a message the phone does not have or that already finished.
    case ignored
    /// Offset did not match the local length: reconnect for a snapshot.
    case mismatch
}

/// Everything the UI shows, as a value. The brain is the source of truth; this
/// is rebuilt from events and lists and may be thrown away at any time.
public struct ClientState: Sendable, Equatable {
    public var connection: ConnectionState = .notPaired
    public var access: WriteAccess?
    public var welcome: Welcome?
    public var markers = SyncMarkers()

    public var sessions: [String: Session] = [:]
    /// Per session, ordered by seq.
    public var messages: [String: [Message]] = [:]
    /// Per session, the `beforeSeq` for older messages; absent when there are none.
    public var olderMessages: [String: Int64] = [:]
    public var memories: [String: Memory] = [:]
    public var outbox: [OutgoingMessage] = []
    /// Send id → session the brain put it in (a send without a session creates one).
    public var sentSessionIds: [String: String] = [:]
    /// Last command failure, in plain words, for a transient banner.
    public var lastError: String?

    /// The `models.list` answer; nil until the first one after connecting.
    /// Not cached: it is the brain's state and cheap to ask for.
    public var models: ModelCatalog?
    /// The ChatGPT sign-in this phone is going through, if any.
    public var codexLogin: CodexLogin?
    /// Model-settings commands waiting for a receipt: id → kind.
    public var modelCommands: [String: ModelCommandKind] = [:]
    /// How the last command of each kind ended.
    public var modelOutcomes: [ModelCommandKind: ModelCommandOutcome] = [:]

    public init() {}

    public var canWrite: Bool { connection == .online && (access?.canWrite ?? false) }

    public var sortedSessions: [Session] {
        sessions.values.sorted { ($0.updatedAt, $0.id) > ($1.updatedAt, $1.id) }
    }

    public var sortedMemories: [Memory] {
        memories.values.sorted { a, b in
            if a.isProposed != b.isProposed { return a.isProposed }
            return (a.updatedAt ?? 0, a.id) > (b.updatedAt ?? 0, b.id)
        }
    }

    public func outbox(for sessionId: String?) -> [OutgoingMessage] {
        outbox.filter { $0.sessionId == sessionId }
    }

    public func isRunning(_ kind: ModelCommandKind) -> Bool {
        modelCommands.values.contains(kind)
    }

    public func isGenerating(_ sessionId: String) -> Bool {
        messages[sessionId]?.contains { $0.status == .generating } ?? false
    }

    // MARK: - Cache

    public mutating func dropCache() {
        sessions = [:]
        messages = [:]
        olderMessages = [:]
        memories = [:]
        sentSessionIds = [:]
        models = nil
    }

    // MARK: - Events

    /// Applies one persisted event. Returns false for replays already applied.
    @discardableResult
    public mutating func apply(_ event: Event) -> Bool {
        guard SyncRules.shouldApply(eventSeq: event.seq, lastSeq: markers.lastSeq) else { return false }
        markers.lastSeq = event.seq

        switch event.decoded {
        case .sessionCreated(var session):
            if let old = sessions[session.id] {
                session.title = old.title
                session.state = old.state
            }
            sessions[session.id] = session
            refreshSession(session.id)
        case .messageCreated(let message):
            upsert(message)
            refreshSession(message.sessionId)
        case .messageCompleted(let sessionId, let messageId, let text):
            finish(sessionId: sessionId, messageId: messageId, text: text, status: .completed, reason: nil)
        case .messageFailed(let sessionId, let messageId, let text, let reason):
            finish(sessionId: sessionId, messageId: messageId, text: text, status: .failed, reason: reason)
        case .turnStopped(let sessionId, let messageId, let text):
            finish(sessionId: sessionId, messageId: messageId, text: text, status: .stopped, reason: nil)
        case .memoryChanged(let id, _, _, "deleted"):
            memories[id] = nil
        // Memory events carry only metadata; `memory.list` brings the text.
        case .memoryChanged(let id, let assistantId, let status, _):
            if var m = memories[id] {
                if !status.isEmpty { m.status = status }
                if !assistantId.isEmpty { m.assistantId = assistantId }
                memories[id] = m
            }
        case .memoryProposed(let id, let assistantId):
            if var m = memories[id] {
                m.status = "proposed"
                if !assistantId.isEmpty { m.assistantId = assistantId }
                memories[id] = m
            }
        case .modelsKeyChanged(.deepseek, let key):
            models?.deepseek?.key = key
        case .modelsKeyChanged:
            break
        case .modelsDefaultChanged(let selection):
            models?.setDefault(selection)
        case .other:
            break
        }
        // Protocol v0 sends a session only once; its events keep it current.
        if let sid = event.body["sessionId"]?.stringValue ?? event.body["message"]?["sessionId"]?.stringValue,
           let at = event.body["at"]?.int64Value, var s = sessions[sid], at > s.updatedAt {
            s.updatedAt = at
            sessions[sid] = s
        }
        settleOutbox()
        return true
    }

    /// True when the event changes memories, which then need re-listing.
    public static func touchesMemories(_ event: Event) -> Bool {
        event.kind == "memory.proposed" || event.kind == "memory.changed"
    }

    /// True when the event changes model settings; the phone re-lists them.
    public static func touchesModels(_ event: Event) -> Bool {
        event.kind == "models.key.changed" || event.kind == "models.default.changed"
    }

    @discardableResult
    public mutating func apply(_ delta: Delta) -> DeltaOutcome {
        guard let (sessionId, i) = locate(delta.messageId),
              messages[sessionId]![i].status == .generating
        else { return .ignored }
        guard let merged = StreamText.merge(current: messages[sessionId]![i].text,
                                            offset: delta.offset, fragment: delta.text)
        else { return .mismatch }
        messages[sessionId]![i].text = merged
        return .applied
    }

    public mutating func apply(_ snapshot: Snapshot) {
        guard let (sessionId, i) = locate(snapshot.messageId) else { return }
        messages[sessionId]![i].text = snapshot.text
    }

    // MARK: - Lists

    public mutating func replaceSessions(_ list: [Session]) {
        var next: [String: Session] = [:]
        for var s in list {
            if let old = sessions[s.id] {
                s.title = old.title
                s.state = old.state
            }
            next[s.id] = s
        }
        sessions = next
        for id in sessions.keys { refreshSession(id) }
    }

    public mutating func mergeMessages(_ page: MessagePage) {
        for m in page.messages where m.sessionId == page.sessionId {
            // A list answer holds only persisted text; keep the live text of a
            // reply that is still generating.
            if m.status == .generating, let (s, i) = locate(m.id), messages[s]![i].status == .generating {
                continue
            }
            upsert(m)
        }
        // Only the page that reaches furthest back decides whether there is more.
        let pageOldest = page.messages.map(\.seq).min()
        let known = olderMessages[page.sessionId]
        if known == nil || (pageOldest ?? .max) < known! {
            olderMessages[page.sessionId] = page.nextBeforeSeq
        }
        refreshSession(page.sessionId)
        settleOutbox()
    }

    public mutating func replaceMemories(_ list: [Memory]) {
        memories = Dictionary(list.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
    }

    public mutating func replaceModels(_ catalog: ModelCatalog) {
        models = catalog
        // Signed in while the phone was away: the success push was missed.
        if let login = codexLogin, login.isPending, catalog.codex?.login == .signedIn {
            codexLogin = CodexLogin(loginId: login.loginId, status: .succeeded)
        }
    }

    // MARK: - Model settings

    public mutating func apply(_ login: CodexLogin) {
        codexLogin = login
        if login.status == .succeeded { models?.codex?.login = .signedIn }
    }

    /// Records a model-settings command on the wire.
    public mutating func beginModelCommand(id: String, kind: ModelCommandKind) {
        modelCommands[id] = kind
        modelOutcomes[kind] = nil
    }

    /// Settles a model-settings receipt. False when the receipt is for something else.
    public mutating func applyModelReceipt(_ r: Receipt) -> Bool {
        guard let kind = modelCommands.removeValue(forKey: r.id) else { return false }
        let ok = r.status != .rejected
        modelOutcomes[kind] = ModelCommandOutcome(id: r.id, kind: kind, succeeded: ok, reason: ok ? nil : r.reason)
        switch (kind, ok) {
        case (.logout, true):
            codexLogin = nil
            if models?.codex != nil {
                models?.codex?.login = .signedOut
                models?.codex?.fiveHour = nil
                models?.codex?.weekly = nil
            }
        case (.loginCancel, true):
            codexLogin = nil
        case (.loginCancel, false) where r.reason == "codex_login_not_found":
            // Nothing left to cancel on the brain; stop showing the code.
            codexLogin = nil
        default:
            break
        }
        return true
    }

    /// A model-settings command whose receipt never came (wait over or connection gone).
    public mutating func expireModelCommand(id: String) {
        guard let kind = modelCommands.removeValue(forKey: id) else { return }
        modelOutcomes[kind] = ModelCommandOutcome(id: id, kind: kind, succeeded: false, reason: "no_receipt")
    }

    public mutating func expireModelCommands() {
        for id in modelCommands.keys { expireModelCommand(id: id) }
    }

    // MARK: - Outbox

    /// Marks every message still waiting for a receipt as undelivered.
    public mutating func markSendingUndelivered() {
        for i in outbox.indices where outbox[i].state == .sending {
            outbox[i].state = .undelivered
        }
    }

    public mutating func markUndelivered(id: String) {
        if let i = outbox.firstIndex(where: { $0.id == id }), outbox[i].state == .sending {
            outbox[i].state = .undelivered
        }
    }

    public mutating func applySendReceipt(_ r: Receipt) {
        guard let i = outbox.firstIndex(where: { $0.id == r.id }) else { return }
        switch r.status {
        case .accepted, .duplicate:
            outbox[i].state = .delivered
            outbox[i].committedSeq = r.seq
            if let sid = r.sessionId {
                if outbox[i].sessionId == nil { outbox[i].sessionId = sid }
                sentSessionIds[r.id] = sid
            }
        case .rejected:
            outbox[i].state = .rejected(reason: r.plainReason)
        }
        settleOutbox()
    }

    /// Drops delivered entries once the events their receipt committed have
    /// been applied: the user message is in the transcript by then.
    mutating func settleOutbox() {
        let last = markers.lastSeq ?? 0
        outbox.removeAll { o in
            guard o.state == .delivered else { return false }
            guard let seq = o.committedSeq else { return true }
            return seq <= last
        }
    }

    // MARK: - Helpers

    private func locate(_ messageId: String) -> (String, Int)? {
        for (sessionId, list) in messages {
            if let i = list.firstIndex(where: { $0.id == messageId }) { return (sessionId, i) }
        }
        return nil
    }

    private mutating func upsert(_ m: Message) {
        var list = messages[m.sessionId] ?? []
        if let i = list.firstIndex(where: { $0.id == m.id }) {
            list[i] = m
        } else {
            list.append(m)
        }
        list.sort { $0.seq < $1.seq }
        messages[m.sessionId] = list
    }

    private mutating func finish(sessionId: String, messageId: String, text: String,
                                 status: MessageStatus, reason: String?) {
        if let i = messages[sessionId]?.firstIndex(where: { $0.id == messageId }) {
            messages[sessionId]![i].text = text
            messages[sessionId]![i].status = status
            messages[sessionId]![i].failureReason = reason
        }
        refreshSession(sessionId)
    }

    /// Recomputes the local title and working state of a session.
    private mutating func refreshSession(_ id: String) {
        guard var s = sessions[id] else { return }
        let list = messages[id] ?? []
        if s.title.isEmpty, let first = list.first(where: { $0.role == .user }) {
            s.title = Session.title(from: first.text)
        }
        s.state = list.contains { $0.status == .generating } ? "working" : "idle"
        sessions[id] = s
    }
}
