import Foundation

// Brain protocol v0 over one WebSocket (`ws://<brain>/ws`).
//
// Written from the task brief before the brain's `protocol/README.md` landed.
// Every frame is one JSON object with a `type` field. Assumptions that the
// brief left open are listed in ios/README.md ("协议假设") and kept in this
// file only, so reconciling with the authoritative schema touches one place.

/// A command the phone sends. Every command except `hello` carries an `id`
/// that the brain answers with a `receipt` and uses as its idempotency key.
public enum ClientCommand: Sendable, Equatable {
    case hello(lastSeq: Int64?)
    case send(id: String, sessionId: String?, assistantId: String?, text: String)
    case stop(id: String, sessionId: String)
    case sessionsList(id: String)
    case messagesList(id: String, sessionId: String, beforeSeq: Int64?, limit: Int)
    case memoryList(id: String)
    case memoryConfirm(id: String, memoryId: String)
    case memoryUpdate(id: String, memoryId: String, text: String)
    case memoryDelete(id: String, memoryId: String)

    public var id: String? {
        switch self {
        case .hello: nil
        case .send(let id, _, _, _), .stop(let id, _), .sessionsList(let id),
             .messagesList(let id, _, _, _), .memoryList(let id), .memoryConfirm(let id, _),
             .memoryUpdate(let id, _, _), .memoryDelete(let id, _):
            id
        }
    }

    public var type: String {
        switch self {
        case .hello: "hello"
        case .send: "send"
        case .stop: "stop"
        case .sessionsList: "sessions.list"
        case .messagesList: "messages.list"
        case .memoryList: "memory.list"
        case .memoryConfirm: "memory.confirm"
        case .memoryUpdate: "memory.update"
        case .memoryDelete: "memory.delete"
        }
    }

    /// The frame as a JSON object. Optional fields are omitted, not sent as null.
    public var json: [String: JSONValue] {
        var o: [String: JSONValue] = ["type": .string(type)]
        if let id { o["id"] = .string(id) }
        switch self {
        case .hello(let lastSeq):
            if let lastSeq { o["lastSeq"] = .number(Double(lastSeq)) }
        case .send(_, let sessionId, let assistantId, let text):
            if let sessionId { o["sessionId"] = .string(sessionId) }
            if let assistantId { o["assistantId"] = .string(assistantId) }
            o["text"] = .string(text)
        case .stop(_, let sessionId):
            o["sessionId"] = .string(sessionId)
        case .sessionsList, .memoryList:
            break
        case .messagesList(_, let sessionId, let beforeSeq, let limit):
            o["sessionId"] = .string(sessionId)
            if let beforeSeq { o["beforeSeq"] = .number(Double(beforeSeq)) }
            o["limit"] = .number(Double(limit))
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

public struct Welcome: Sendable, Equatable {
    public var nodeId: String
    public var epoch: Int64
    public var role: NodeRole
    /// The brain's newest event sequence number.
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
    public var reason: String?
    /// Data answering a query command (`sessions.list`, `messages.list`,
    /// `memory.list`). Assumption: queries answer in their receipt.
    public var result: JSONValue?

    public init(id: String, status: ReceiptStatus, reason: String? = nil, result: JSONValue? = nil) {
        self.id = id
        self.status = status
        self.reason = reason
        self.result = result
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
/// UTF-16 code units (JavaScript string indices) into the message text.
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

public enum ServerMessage: Sendable, Equatable {
    case welcome(Welcome)
    case receipt(Receipt)
    case event(Event)
    case delta(Delta)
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
            guard let n = v.int64Value else { throw ProtocolError.badValue(type: type, field: key) }
            return n
        }

        switch type {
        case "welcome":
            return .welcome(Welcome(
                nodeId: try string("nodeId"),
                epoch: try int("epoch"),
                role: NodeRole(rawValue: try string("role")),
                seq: try int("seq")))
        case "receipt":
            guard let status = ReceiptStatus(rawValue: try string("status")) else {
                throw ProtocolError.badValue(type: type, field: "status")
            }
            return .receipt(Receipt(
                id: try string("id"),
                status: status,
                reason: value["reason"]?.stringValue,
                result: value["result"]))
        case "event":
            return .event(Event(seq: try int("seq"), kind: try string("kind"), body: value))
        case "delta":
            let offset = try int("offset")
            guard offset >= 0, offset < Int64(Int32.max) else {
                throw ProtocolError.badValue(type: type, field: "offset")
            }
            return .delta(Delta(messageId: try string("messageId"), offset: Int(offset), text: try string("text")))
        default:
            return .unknown(type)
        }
    }
}

/// The event kinds this client understands, decoded from an `Event`'s body.
///
/// Assumed shapes (flat, next to `seq` and `kind`):
/// - `message.created`: `sessionId`, `messageId`, `role`, `text?`, `clientId?`, `status?`
/// - `message.completed`: `sessionId`, `messageId`, `text`
/// - `message.failed`: `sessionId`, `messageId`, `reason?`
/// - `turn.stopped`: `sessionId`, `messageId?`
/// - `memory.proposed` / `memory.changed`: `memory {id, text, status, assistantId?}`;
///   `memory.changed` with `deleted: true` and `memoryId` removes one
/// - `session.created`: `session {id, title, assistantId?, updatedAt, state?}`
public enum EventKind: Sendable, Equatable {
    case messageCreated(Message)
    case messageCompleted(sessionId: String, messageId: String, text: String)
    case messageFailed(sessionId: String, messageId: String, reason: String?)
    case turnStopped(sessionId: String, messageId: String?)
    case memoryProposed(Memory)
    case memoryChanged(Memory)
    case memoryDeleted(memoryId: String)
    case sessionCreated(Session)
    /// Known kind with a body this client could not read, or an unknown kind.
    case other(String)

    public init(_ event: Event) {
        let b = event.body
        switch event.kind {
        case "message.created":
            guard let sessionId = b["sessionId"]?.stringValue,
                  let messageId = b["messageId"]?.stringValue,
                  let role = b["role"]?.stringValue.flatMap(MessageRole.init(rawValue:))
            else { self = .other(event.kind); return }
            let status = b["status"]?.stringValue.flatMap(MessageStatus.init(rawValue:))
                ?? (role == .user ? .completed : .streaming)
            self = .messageCreated(Message(
                id: messageId, sessionId: sessionId, role: role,
                text: b["text"]?.stringValue ?? "", status: status,
                clientId: b["clientId"]?.stringValue, seq: event.seq))
        case "message.completed":
            guard let sessionId = b["sessionId"]?.stringValue,
                  let messageId = b["messageId"]?.stringValue,
                  let text = b["text"]?.stringValue
            else { self = .other(event.kind); return }
            self = .messageCompleted(sessionId: sessionId, messageId: messageId, text: text)
        case "message.failed":
            guard let sessionId = b["sessionId"]?.stringValue,
                  let messageId = b["messageId"]?.stringValue
            else { self = .other(event.kind); return }
            self = .messageFailed(sessionId: sessionId, messageId: messageId, reason: b["reason"]?.stringValue)
        case "turn.stopped":
            guard let sessionId = b["sessionId"]?.stringValue else { self = .other(event.kind); return }
            self = .turnStopped(sessionId: sessionId, messageId: b["messageId"]?.stringValue)
        case "memory.proposed", "memory.changed":
            if event.kind == "memory.changed", b["deleted"]?.boolValue == true,
               let id = b["memoryId"]?.stringValue ?? b["memory"]?["id"]?.stringValue {
                self = .memoryDeleted(memoryId: id)
                return
            }
            guard let memory = try? b["memory"]?.decode(Memory.self) else { self = .other(event.kind); return }
            self = event.kind == "memory.proposed" ? .memoryProposed(memory) : .memoryChanged(memory)
        case "session.created":
            guard let session = try? b["session"]?.decode(Session.self) else { self = .other(event.kind); return }
            self = .sessionCreated(session)
        default:
            self = .other(event.kind)
        }
    }
}

/// Result payloads for query receipts.
public enum QueryResult {
    /// `sessions.list` → `result.sessions`
    public static func sessions(_ result: JSONValue?) -> [Session]? {
        guard let items = result?["sessions"]?.arrayValue else { return nil }
        return items.compactMap { try? $0.decode(Session.self) }
    }

    /// `messages.list` → `result.messages`, each `{id, sessionId, role, text, status?, clientId?, seq}`
    public static func messages(_ result: JSONValue?) -> [Message]? {
        guard let items = result?["messages"]?.arrayValue else { return nil }
        return items.compactMap { item in
            guard let id = item["id"]?.stringValue,
                  let sessionId = item["sessionId"]?.stringValue,
                  let role = item["role"]?.stringValue.flatMap(MessageRole.init(rawValue:)),
                  let seq = item["seq"]?.int64Value
            else { return nil }
            return Message(
                id: id, sessionId: sessionId, role: role,
                text: item["text"]?.stringValue ?? "",
                status: item["status"]?.stringValue.flatMap(MessageStatus.init(rawValue:)) ?? .completed,
                clientId: item["clientId"]?.stringValue, seq: seq,
                failureReason: item["reason"]?.stringValue)
        }
    }

    /// `memory.list` → `result.memories`
    public static func memories(_ result: JSONValue?) -> [Memory]? {
        guard let items = result?["memories"]?.arrayValue else { return nil }
        return items.compactMap { try? $0.decode(Memory.self) }
    }
}
