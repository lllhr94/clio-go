import Foundation

/// A conversation as the brain reports it. The brain owns it; the phone keeps a
/// disposable copy.
public struct Session: Sendable, Equatable, Codable, Identifiable {
    public var id: String
    public var title: String
    public var assistantId: String?
    /// Milliseconds since 1970, as the brain sends it.
    public var updatedAt: Int64
    /// "idle", "working" or "waiting" (waiting for an approval). Unknown values read as idle.
    public var state: String?

    public init(id: String, title: String, assistantId: String? = nil, updatedAt: Int64, state: String? = nil) {
        self.id = id
        self.title = title
        self.assistantId = assistantId
        self.updatedAt = updatedAt
        self.state = state
    }

    public var isInProgress: Bool { state == "working" || state == "waiting" }
}

public enum MessageRole: String, Sendable, Codable {
    case user
    case assistant
}

/// Where a message stands. `streaming` messages grow through `delta` frames.
public enum MessageStatus: String, Sendable, Codable {
    case streaming
    case completed
    case failed
    case stopped
}

public struct Message: Sendable, Equatable, Codable, Identifiable {
    public var id: String
    public var sessionId: String
    public var role: MessageRole
    public var text: String
    public var status: MessageStatus
    /// The idempotent `send` id this message came from, when the phone sent it.
    public var clientId: String?
    /// Sequence number of the event that created it; orders the transcript.
    public var seq: Int64
    public var failureReason: String?

    public init(
        id: String, sessionId: String, role: MessageRole, text: String,
        status: MessageStatus, clientId: String? = nil, seq: Int64, failureReason: String? = nil
    ) {
        self.id = id
        self.sessionId = sessionId
        self.role = role
        self.text = text
        self.status = status
        self.clientId = clientId
        self.seq = seq
        self.failureReason = failureReason
    }
}

/// A memory an assistant keeps about the user. `proposed` ones wait for the user
/// to confirm them.
public struct Memory: Sendable, Equatable, Codable, Identifiable {
    public var id: String
    public var text: String
    /// "proposed" or "confirmed".
    public var status: String
    public var assistantId: String?

    public init(id: String, text: String, status: String, assistantId: String? = nil) {
        self.id = id
        self.text = text
        self.status = status
        self.assistantId = assistantId
    }

    public var isProposed: Bool { status == "proposed" }
}

/// A node's role. Only the primary accepts writes (ADR-0022).
public enum NodeRole: Sendable, Equatable, Codable {
    case primary
    case standby
    case other(String)

    public init(rawValue: String) {
        switch rawValue {
        case "primary": self = .primary
        case "standby": self = .standby
        default: self = .other(rawValue)
        }
    }

    public var rawValue: String {
        switch self {
        case .primary: "primary"
        case .standby: "standby"
        case .other(let s): s
        }
    }

    public init(from decoder: Decoder) throws {
        self.init(rawValue: try decoder.singleValueContainer().decode(String.self))
    }

    public func encode(to encoder: Encoder) throws {
        var c = encoder.singleValueContainer()
        try c.encode(rawValue)
    }
}
