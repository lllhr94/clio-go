import Foundation

/// A message the phone sent and the brain has not yet echoed back as an event.
public struct OutgoingMessage: Sendable, Equatable, Codable, Identifiable {
    public enum State: Sendable, Equatable, Codable {
        /// On the wire, waiting for a receipt.
        case sending
        /// Receipt arrived (accepted or duplicate); waiting for `message.created`.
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
    public var text: String
    public var state: State
    public var createdAt: Date

    public init(id: String, sessionId: String?, assistantId: String?, text: String, state: State, createdAt: Date) {
        self.id = id
        self.sessionId = sessionId
        self.assistantId = assistantId
        self.text = text
        self.state = state
        self.createdAt = createdAt
    }
}

public enum ConnectionState: Sendable, Equatable {
    case notPaired
    case joiningNetwork
    case connecting
    case online
    /// Not connected. `reason` is plain words for the UI.
    case offline(reason: String)
    /// The brain refused the device token: pair again. No retries.
    case unauthorized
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
    public var memories: [String: Memory] = [:]
    public var outbox: [OutgoingMessage] = []
    /// Last command failure, in plain words, for a transient banner.
    public var lastError: String?

    /// Deltas that arrived before their `message.created`.
    var orphanText: [String: String] = [:]

    public init() {}

    public var canWrite: Bool { connection == .online && (access?.canWrite ?? false) }

    public var sortedSessions: [Session] {
        sessions.values.sorted { ($0.updatedAt, $0.id) > ($1.updatedAt, $1.id) }
    }

    public var sortedMemories: [Memory] {
        memories.values.sorted { a, b in
            if a.isProposed != b.isProposed { return a.isProposed }
            return a.id < b.id
        }
    }

    public func outbox(for sessionId: String?) -> [OutgoingMessage] {
        outbox.filter { $0.sessionId == sessionId }
    }

    // MARK: - Cache

    public mutating func dropCache() {
        sessions = [:]
        messages = [:]
        memories = [:]
        orphanText = [:]
    }

    // MARK: - Events

    /// Applies one persisted event. Returns false for replays already applied.
    @discardableResult
    public mutating func apply(_ event: Event) -> Bool {
        guard SyncRules.shouldApply(eventSeq: event.seq, lastSeq: markers.lastSeq) else { return false }
        markers.lastSeq = event.seq

        switch event.decoded {
        case .messageCreated(var message):
            if let orphan = orphanText.removeValue(forKey: message.id),
               orphan.utf16.count > message.text.utf16.count {
                message.text = orphan
            }
            upsert(message)
            if let clientId = message.clientId {
                outbox.removeAll { $0.id == clientId }
            }
            touchSession(message.sessionId,
                         state: message.role == .assistant && message.status == .streaming ? "working" : nil)
        case .messageCompleted(let sessionId, let messageId, let text):
            updateMessage(sessionId: sessionId, id: messageId) {
                $0.text = text
                $0.status = .completed
            }
            orphanText[messageId] = nil
            touchSession(sessionId, state: "idle")
        case .messageFailed(let sessionId, let messageId, let reason):
            updateMessage(sessionId: sessionId, id: messageId) {
                $0.status = .failed
                $0.failureReason = reason
            }
            touchSession(sessionId, state: "idle")
        case .turnStopped(let sessionId, let messageId):
            for i in messages[sessionId]?.indices ?? (0..<0) {
                let m = messages[sessionId]![i]
                if m.status == .streaming, messageId == nil || m.id == messageId {
                    messages[sessionId]![i].status = .stopped
                }
            }
            touchSession(sessionId, state: "idle")
        case .memoryProposed(let memory), .memoryChanged(let memory):
            memories[memory.id] = memory
        case .memoryDeleted(let id):
            memories[id] = nil
        case .sessionCreated(let session):
            sessions[session.id] = session
        case .other:
            break
        }
        return true
    }

    public mutating func apply(_ delta: Delta) {
        for (sessionId, list) in messages {
            if let i = list.firstIndex(where: { $0.id == delta.messageId }) {
                let current = list[i].text
                if let merged = StreamText.merge(current: current, offset: delta.offset, fragment: delta.text) {
                    messages[sessionId]![i].text = merged
                }
                return
            }
        }
        let current = orphanText[delta.messageId] ?? ""
        if let merged = StreamText.merge(current: current, offset: delta.offset, fragment: delta.text) {
            orphanText[delta.messageId] = merged
        }
    }

    // MARK: - Lists

    public mutating func replaceSessions(_ list: [Session]) {
        sessions = Dictionary(list.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
    }

    public mutating func mergeMessages(_ list: [Message], sessionId: String) {
        for m in list where m.sessionId == sessionId {
            // Keep live streaming text when a list answer is older than the deltas.
            if let existing = messages[sessionId]?.first(where: { $0.id == m.id }),
               existing.status == .streaming, m.status == .streaming,
               existing.text.utf16.count > m.text.utf16.count {
                continue
            }
            upsert(m)
            if let clientId = m.clientId { outbox.removeAll { $0.id == clientId } }
        }
    }

    public mutating func replaceMemories(_ list: [Memory]) {
        memories = Dictionary(list.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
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
        case .rejected:
            outbox[i].state = .rejected(reason: r.reason)
        }
    }

    // MARK: - Helpers

    private mutating func upsert(_ m: Message) {
        var list = messages[m.sessionId] ?? []
        if let i = list.firstIndex(where: { $0.id == m.id }) {
            var merged = m
            merged.seq = min(list[i].seq, m.seq)
            list[i] = merged
        } else {
            list.append(m)
        }
        list.sort { $0.seq < $1.seq }
        messages[m.sessionId] = list
    }

    private mutating func updateMessage(sessionId: String, id: String, _ change: (inout Message) -> Void) {
        guard let i = messages[sessionId]?.firstIndex(where: { $0.id == id }) else { return }
        change(&messages[sessionId]![i])
    }

    private mutating func touchSession(_ id: String, state: String?) {
        guard var s = sessions[id] else { return }
        if let state { s.state = state }
        sessions[id] = s
    }
}
