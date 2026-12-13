import Foundation

// Brain protocol v0 over one WebSocket (`ws://<brain>/ws`).
//
// Follows `protocol/README.md` and the Zod schema in `protocol/src/index.ts`
// (brain foundation branch). Every frame is one JSON object with a `type`.
// Decoding is lenient where the schema is strict: unknown frame types are
// ignored and extra fields are tolerated, so a newer brain does not break an
// older phone.

/// What the phone sends. Write commands carry an `id` that the brain answers
/// with a `receipt` and uses as its idempotency key; `hello` and the list
/// requests have none and are answered by their own frame types.
public enum ClientCommand: Sendable, Equatable {
    case hello(lastSeq: Int64?)
    case sessionsList
    case messagesList(sessionId: String, beforeSeq: Int64?, limit: Int)
    case memoryList
    case send(id: String, sessionId: String?, assistantId: String?, text: String)
    case stop(id: String, sessionId: String)
    case memoryConfirm(id: String, memoryId: String)
    case memoryUpdate(id: String, memoryId: String, text: String)
    case memoryDelete(id: String, memoryId: String)

    /// The receipt id, for write commands.
    public var id: String? {
        switch self {
        case .hello, .sessionsList, .messagesList, .memoryList: nil
        case .send(let id, _, _, _), .stop(let id, _), .memoryConfirm(let id, _),
             .memoryUpdate(let id, _, _), .memoryDelete(let id, _):
            id
        }
    }

    public var type: String {
        switch self {
        case .hello: "hello"
        case .sessionsList: "sessions.list"
        case .messagesList: "messages.list"
        case .memoryList: "memory.list"
        case .send: "send"
        case .stop: "stop"
        case .memoryConfirm: "memory.confirm"
        case .memoryUpdate: "memory.update"
        case .memoryDelete: "memory.delete"
        }
    }

    /// The frame as a JSON object. Optional fields are omitted, not sent as null
    /// (the brain's schema is strict).
    public var json: [String: JSONValue] {
        var o: [String: JSONValue] = ["type": .string(type)]
        if let id { o["id"] = .string(id) }
        switch self {
        case .hello(let lastSeq):
            if let lastSeq { o["lastSeq"] = .number(Double(lastSeq)) }
        case .sessionsList, .memoryList:
            break
        case .messagesList(let sessionId, let beforeSeq, let limit):
            o["sessionId"] = .string(sessionId)
            if let beforeSeq { o["beforeSeq"] = .number(Double(beforeSeq)) }
            o["limit"] = .number(Double(limit))
        case .send(_, let sessionId, let assistantId, let text):
            if let sessionId { o["sessionId"] = .string(sessionId) }
            if let assistantId { o["assistantId"] = .string(assistantId) }
            o["text"] = .string(text)
        case .stop(_, let sessionId):
            o["sessionId"] = .string(sessionId)
        case .memoryConfirm(_, let memoryId), .memoryDelete(_, let memoryId):
            o["memoryId"] = .string(memoryId)
        case .memoryUpdate(_, let memoryId, let text):
            o["memoryId"] = .string(memoryId)
            o["text"] = .string(text)
        }
        return o
    }

    public func encoded() throws -> String {
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.sortedKeys, .withoutEscapingSlashes]
        let data = try encoder.encode(JSONValue.object(json))
        return String(decoding: data, as: UTF8.self)
    }
}

/// The brain's limit on `messages.list`.
public let messagesListMaxLimit = 100

public struct Welcome: Sendable, Equatable {
    public var nodeId: String
    public var epoch: Int64
    public var role: NodeRole
    /// The newest persisted seq when the brain read our hello.
    public var seq: Int64

    public init(nodeId: String, epoch: Int64, role: NodeRole, seq: Int64) {
        self.nodeId = nodeId
        self.epoch = epoch
        self.role = role
        self.seq = seq
    }
}

public enum ReceiptStatus: String, Sendable, Equatable {
    case accepted
    case duplicate
    case rejected
}

public struct Receipt: Sendable, Equatable {
    public var id: String
    public var status: ReceiptStatus
    /// Why it was rejected: `not_primary`, `session_busy`, `id_conflict`, …
    public var reason: String?
    public var sessionId: String?
    public var messageId: String?
    /// The last event committed with this command. Does not move the event cursor.
    public var seq: Int64?

    public init(id: String, status: ReceiptStatus, reason: String? = nil,
                sessionId: String? = nil, messageId: String? = nil, seq: Int64? = nil) {
        self.id = id
        self.status = status
        self.reason = reason
        self.sessionId = sessionId
        self.messageId = messageId
        self.seq = seq
    }

    /// The rejection reason in plain words.
    public var plainReason: String {
        switch reason {
        case "not_primary": "这台不是主节点，只能看"
        case "id_conflict": "这条消息的编号被占用了"
        case "assistant_not_found": "找不到这个助手"
        case "assistant_mismatch": "这段对话属于别的助手"
        case "session_not_found": "这段对话在大脑那边没有了"
        case "session_busy": "上一条还没答完，等它答完再发"
        case "no_active_turn": "现在没有在回答的内容"
        case "memory_not_found": "这条记忆已经不在了"
        case "memory_conflict": "这条记忆刚被改过，刷新后再试"
        case let r?: "大脑拒绝了（\(r)）"
        case nil: "大脑拒绝了"
        }
    }
}

/// A persisted event. `body` is the whole frame so kind-specific fields stay
/// available; `kind` is decoded into `EventKind`.
public struct Event: Sendable, Equatable {
    public var seq: Int64
    public var kind: String
    public var body: JSONValue

    public init(seq: Int64, kind: String, body: JSONValue) {
        self.seq = seq
        self.kind = kind
        self.body = body
    }

    public var decoded: EventKind { EventKind(self) }
}

/// A streamed text fragment. Not persisted, not sequenced. `offset` counts
/// UTF-16 code units into the message text and must equal the local length.
public struct Delta: Sendable, Equatable {
    public var messageId: String
    public var offset: Int
    public var text: String

    public init(messageId: String, offset: Int, text: String) {
        self.messageId = messageId
        self.offset = offset
        self.text = text
    }
}

/// Full text of a message that is still generating, sent once per such
/// message after the replay. Replaces whatever the phone has, even with "".
public struct Snapshot: Sendable, Equatable {
    public var messageId: String
    public var text: String

    public init(messageId: String, text: String) {
        self.messageId = messageId
        self.text = text
    }
}

public struct MessagePage: Sendable, Equatable {
    public var sessionId: String
    /// In creation order (ascending seq).
    public var messages: [Message]
    /// Pass as `beforeSeq` to load older messages; nil when there are none.
    public var nextBeforeSeq: Int64?

    public init(sessionId: String, messages: [Message], nextBeforeSeq: Int64? = nil) {
        self.sessionId = sessionId
        self.messages = messages
        self.nextBeforeSeq = nextBeforeSeq
    }
}

public enum ServerMessage: Sendable, Equatable {
    case welcome(Welcome)
    /// Replay is over; commands may be sent.
    case ready(seq: Int64)
    case receipt(Receipt)
    case event(Event)
    case snapshot(Snapshot)
    case delta(Delta)
    case sessionsList([Session])
    case messagesList(MessagePage)
    case memoryList([Memory])
    /// A protocol-level complaint: `cursor_ahead`, `replay_in_progress`, …
    case error(code: String)
    /// A frame type this client does not know; ignored.
    case unknown(String)
}

public enum ProtocolError: Error, Equatable, CustomStringConvertible {
    case notJSONObject
    case missingField(type: String, field: String)
    case badValue(type: String, field: String)

    public var description: String {
        switch self {
        case .notJSONObject: "frame is not a JSON object"
        case .missingField(let t, let f): "\(t): missing \(f)"
        case .badValue(let t, let f): "\(t): bad \(f)"
        }
    }
}

extension ServerMessage {
    public static func decode(_ text: String) throws -> ServerMessage {
        let value: JSONValue
        do {
            value = try JSONDecoder().decode(JSONValue.self, from: Data(text.utf8))
        } catch {
            throw ProtocolError.notJSONObject
        }
        guard case .object = value, let type = value["type"]?.stringValue else {
            throw ProtocolError.notJSONObject
        }

        func string(_ key: String) throws -> String {
            guard let v = value[key] else { throw ProtocolError.missingField(type: type, field: key) }
            guard let s = v.stringValue else { throw ProtocolError.badValue(type: type, field: key) }
            return s
        }
        func int(_ key: String) throws -> Int64 {
            guard let v = value[key] else { throw ProtocolError.missingField(type: type, field: key) }
            guard let n = v.int64Value, n >= 0 else { throw ProtocolError.badValue(type: type, field: key) }
            return n
        }
        func array(_ key: String) throws -> [JSONValue] {
            guard let v = value[key] else { throw ProtocolError.missingField(type: type, field: key) }
            guard let a = v.arrayValue else { throw ProtocolError.badValue(type: type, field: key) }
            return a
        }

        switch type {
        case "welcome":
            return .welcome(Welcome(
                nodeId: try string("nodeId"),
                epoch: try int("epoch"),
                role: NodeRole(rawValue: try string("role")),
                seq: try int("seq")))
        case "ready":
            return .ready(seq: try int("seq"))
        case "receipt":
            guard let status = ReceiptStatus(rawValue: try string("status")) else {
                throw ProtocolError.badValue(type: type, field: "status")
            }
            return .receipt(Receipt(
                id: try string("id"),
                status: status,
                reason: value["reason"]?.stringValue,
                sessionId: value["sessionId"]?.stringValue,
                messageId: value["messageId"]?.stringValue,
                seq: value["seq"]?.int64Value))
        case "event":
            return .event(Event(seq: try int("seq"), kind: try string("kind"), body: value))
        case "snapshot":
            return .snapshot(Snapshot(messageId: try string("messageId"), text: try string("text")))
        case "delta":
            let offset = try int("offset")
            guard offset < Int64(Int32.max) else { throw ProtocolError.badValue(type: type, field: "offset") }
            return .delta(Delta(messageId: try string("messageId"), offset: Int(offset), text: try string("text")))
        case "sessions.list":
            return .sessionsList(try array("sessions").compactMap(Session.init(wire:)))
        case "messages.list":
            return .messagesList(MessagePage(
                sessionId: try string("sessionId"),
                messages: try array("messages").compactMap { Message(wire: $0, seq: nil) },
                nextBeforeSeq: value["nextBeforeSeq"]?.int64Value))
        case "memory.list":
            return .memoryList(try array("memories").compactMap { try? $0.decode(Memory.self) })
        case "error":
            return .error(code: try string("code"))
        default:
            return .unknown(type)
        }
    }
}

/// The event kinds this client understands, decoded from an `Event`'s body.
/// Memory events carry only what changed; the phone re-lists memories for
/// their text.
public enum EventKind: Sendable, Equatable {
    case sessionCreated(Session)
    case messageCreated(Message)
    case messageCompleted(sessionId: String, messageId: String, text: String)
    case messageFailed(sessionId: String, messageId: String, text: String, reason: String)
    case turnStopped(sessionId: String, messageId: String, text: String)
    case memoryProposed(memoryId: String, assistantId: String)
    case memoryChanged(memoryId: String, assistantId: String, status: String, action: String)
    /// Known kind with a body this client could not read, or an unknown kind.
    case other(String)

    public init(_ event: Event) {
        let b = event.body
        let sessionId = b["sessionId"]?.stringValue
        let messageId = b["messageId"]?.stringValue
        let text = b["text"]?.stringValue
        switch event.kind {
        case "session.created":
            guard let s = b["session"].flatMap(Session.init(wire:)) else { self = .other(event.kind); return }
            self = .sessionCreated(s)
        case "message.created":
            guard let m = b["message"].flatMap({ Message(wire: $0, seq: event.seq) }) else {
                self = .other(event.kind); return
            }
            self = .messageCreated(m)
        case "message.completed":
            guard let sessionId, let messageId, let text else { self = .other(event.kind); return }
            self = .messageCompleted(sessionId: sessionId, messageId: messageId, text: text)
        case "message.failed":
            guard let sessionId, let messageId else { self = .other(event.kind); return }
            self = .messageFailed(sessionId: sessionId, messageId: messageId, text: text ?? "",
                                  reason: b["reason"]?.stringValue ?? "")
        case "turn.stopped":
            guard let sessionId, let messageId else { self = .other(event.kind); return }
            self = .turnStopped(sessionId: sessionId, messageId: messageId, text: text ?? "")
        case "memory.proposed":
            guard let id = b["memoryId"]?.stringValue else { self = .other(event.kind); return }
            self = .memoryProposed(memoryId: id, assistantId: b["assistantId"]?.stringValue ?? "")
        case "memory.changed":
            guard let id = b["memoryId"]?.stringValue, let action = b["action"]?.stringValue else {
                self = .other(event.kind); return
            }
            self = .memoryChanged(memoryId: id, assistantId: b["assistantId"]?.stringValue ?? "",
                                  status: b["status"]?.stringValue ?? "", action: action)
        default:
            self = .other(event.kind)
        }
    }
}

/// Plain words for `error {code}` frames.
public func plainWords(forErrorCode code: String) -> String {
    switch code {
    case "temporary_failure": "大脑暂时读写失败，稍后再试"
    case "session_not_found": "这段对话在大脑那边没有了"
    case "cursor_ahead": "手机记的进度比大脑新，正在重新同步"
    default: "和大脑对话出了点问题（\(code)）"
    }
}
