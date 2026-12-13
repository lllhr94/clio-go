import Foundation

/// A conversation. The brain owns it; the phone keeps a disposable copy.
///
/// The brain sends `id`, `assistantId`, `createdAt` and `updatedAt`. `title`
/// and `state` are worked out on the phone (from the first user message and
/// from whether a reply is generating), because protocol v0 has neither.
public struct Session: Sendable, Equatable, Codable, Identifiable {
    public var id: String
    public var assistantId: String?
    /// Milliseconds since 1970, as the brain sends them.
    public var createdAt: Int64
    public var updatedAt: Int64
    /// Local: the first user message, shortened. Empty until one is known.
    public var title: String
    /// Local: "working" while a reply is generating, otherwise "idle".
    public var state: String?

    public init(id: String, title: String = "", assistantId: String? = nil,
                createdAt: Int64 = 0, updatedAt: Int64, state: String? = nil) {
        self.id = id
        self.title = title
        self.assistantId = assistantId
        self.createdAt = createdAt
        self.updatedAt = updatedAt
        self.state = state
    }

    /// From a brain frame: `{id, assistantId, createdAt, updatedAt}`.
    public init?(wire v: JSONValue) {
        guard let id = v["id"]?.stringValue else { return nil }
        self.init(id: id, assistantId: v["assistantId"]?.stringValue,
                  createdAt: v["createdAt"]?.int64Value ?? 0,
                  updatedAt: v["updatedAt"]?.int64Value ?? v["createdAt"]?.int64Value ?? 0)
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        assistantId = try c.decodeIfPresent(String.self, forKey: .assistantId)
        createdAt = try c.decodeIfPresent(Int64.self, forKey: .createdAt) ?? 0
        updatedAt = try c.decodeIfPresent(Int64.self, forKey: .updatedAt) ?? createdAt
        title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
        state = try c.decodeIfPresent(String.self, forKey: .state)
    }

    public var isInProgress: Bool { state == "working" }

    /// A title made from a user message: first line, at most 24 characters.
    public static func title(from text: String) -> String {
        let line = text.split(whereSeparator: \.isNewline).first.map(String.init) ?? ""
        let trimmed = line.trimmingCharacters(in: .whitespaces)
        return trimmed.count > 24 ? String(trimmed.prefix(24)) + "…" : trimmed
    }
}

public enum MessageRole: String, Sendable, Codable {
    case user
    case assistant
}

/// Where a message stands. `generating` messages grow through `snapshot` and
/// `delta` frames; the other three are final and carry the full text.
public enum MessageStatus: String, Sendable, Codable {
    case generating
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
    /// Seq of the `message.created` event; orders the transcript and pages it.
    public var seq: Int64
    /// Why it failed, for `failed` messages.
    public var failureReason: String?

    public init(
        id: String, sessionId: String, role: MessageRole, text: String,
        status: MessageStatus, seq: Int64, failureReason: String? = nil
    ) {
        self.id = id
        self.sessionId = sessionId
        self.role = role
        self.text = text
        self.status = status
        self.seq = seq
        self.failureReason = failureReason
    }

    /// From a brain message object. Events pass their own seq; list items carry `seq`.
    public init?(wire v: JSONValue, seq: Int64?) {
        guard let id = v["id"]?.stringValue,
              let sessionId = v["sessionId"]?.stringValue,
              let role = v["role"]?.stringValue.flatMap(MessageRole.init(rawValue:)),
              let seq = seq ?? v["seq"]?.int64Value
        else { return nil }
        let status = v["status"]?.stringValue.flatMap(MessageStatus.init(rawValue:))
            ?? (role == .user ? .completed : .generating)
        self.init(id: id, sessionId: sessionId, role: role, text: v["text"]?.stringValue ?? "",
                  status: status, seq: seq, failureReason: v["reason"]?.stringValue)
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
    /// The message it was drawn from.
    public var sourceMessageId: String?
    public var updatedAt: Int64?

    public init(id: String, text: String, status: String, assistantId: String? = nil,
                sourceMessageId: String? = nil, updatedAt: Int64? = nil) {
        self.id = id
        self.text = text
        self.status = status
        self.assistantId = assistantId
        self.sourceMessageId = sourceMessageId
        self.updatedAt = updatedAt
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
