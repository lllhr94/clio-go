import ClioCore
import Foundation

/// A queue of text frames with one async reader.
final class FrameChannel: @unchecked Sendable {
    private let lock = NSLock()
    private var buffer: [String] = []
    private var waiter: CheckedContinuation<String, Error>?
    private var closed = false

    struct Closed: Error {}

    func push(_ frame: String) {
        lock.lock()
        if closed { lock.unlock(); return }
        if let w = waiter {
            waiter = nil
            lock.unlock()
            w.resume(returning: frame)
        } else {
            buffer.append(frame)
            lock.unlock()
        }
    }

    func close() {
        lock.lock()
        closed = true
        let w = waiter
        waiter = nil
        lock.unlock()
        w?.resume(throwing: Closed())
    }

    func next() async throws -> String {
        try await withCheckedThrowingContinuation { (c: CheckedContinuation<String, Error>) in
            lock.lock()
            if !buffer.isEmpty {
                let f = buffer.removeFirst()
                lock.unlock()
                c.resume(returning: f)
            } else if closed {
                lock.unlock()
                c.resume(throwing: Closed())
            } else {
                waiter = c
                lock.unlock()
            }
        }
    }

    var isClosed: Bool {
        lock.lock()
        defer { lock.unlock() }
        return closed
    }
}

/// The phone's end of a fake connection.
final class FakeConnection: BrainConnection, @unchecked Sendable {
    let toClient = FrameChannel()
    let brain: FakeBrain
    let number: Int

    init(brain: FakeBrain, number: Int) {
        self.brain = brain
        self.number = number
    }

    func send(_ text: String) async throws {
        if toClient.isClosed { throw FrameChannel.Closed() }
        await brain.handle(text, from: self)
    }

    func receive() async throws -> String { try await toClient.next() }

    func close() async {
        toClient.close()
        await brain.forget(self)
    }
}

struct FakeTransport: BrainTransport {
    let brain: FakeBrain
    func connect() async throws -> any BrainConnection { try await brain.accept() }
}

/// An in-process brain that follows protocol v0: sequenced events, replay from
/// `lastSeq`, idempotent receipts, epochs and roles.
actor FakeBrain {
    var epoch: Int64 = 1
    var role = "primary"
    var nodeId = "node-a"
    var seq: Int64 = 0
    /// Event frames, in order.
    private(set) var log: [[String: JSONValue]] = []
    /// Times each send id was executed (must stay 1 under resends).
    private(set) var executions: [String: Int] = [:]
    /// Every frame the phone sent.
    private(set) var received: [[String: JSONValue]] = []
    var sessions: [String: Session] = [:]
    var memories: [String: Memory] = [:]

    var withholdReceipts = false
    /// The brain acts on commands but nothing it sends back arrives (lost replies).
    var muteReplies = false
    /// `send` frames are lost on the way to the brain.
    var ignoreSends = false
    var refuseConnections = false
    var rejectToken = false
    var autoReply: String?

    private var live: [Int: FakeConnection] = [:]
    private var subscribed: Set<Int> = []
    private var connectionCount = 0

    var accepted: Int { connectionCount }
    func executed(_ id: String) -> Int? { executions[id] }
    func currentSeq() -> Int64 { seq }

    func set(epoch: Int64? = nil, role: String? = nil, nodeId: String? = nil) {
        if let epoch { self.epoch = epoch }
        if let role { self.role = role }
        if let nodeId { self.nodeId = nodeId }
    }

    func setWithholdReceipts(_ on: Bool) { withholdReceipts = on }
    func setMuteReplies(_ on: Bool) { muteReplies = on }
    func setIgnoreSends(_ on: Bool) { ignoreSends = on }
    func setRefuseConnections(_ on: Bool) { refuseConnections = on }
    func setRejectToken(_ on: Bool) { rejectToken = on }
    func setAutoReply(_ text: String?) { autoReply = text }

    func accept() throws -> FakeConnection {
        connectionCount += 1
        if refuseConnections { throw URLError(.cannotConnectToHost) }
        if rejectToken { throw BrainClientError.unauthorized }
        let c = FakeConnection(brain: self, number: connectionCount)
        live[c.number] = c
        c.toClient.push(frame([
            "type": .string("welcome"), "nodeId": .string(nodeId), "epoch": .number(Double(epoch)),
            "role": .string(role), "seq": .number(Double(seq)),
        ]))
        return c
    }

    func forget(_ c: FakeConnection) {
        live[c.number] = nil
        subscribed.remove(c.number)
    }

    /// Cuts every connection, like a network drop.
    func dropAll() {
        for c in live.values { c.toClient.close() }
        live = [:]
        subscribed = []
    }

    func handle(_ text: String, from c: FakeConnection) {
        guard let value = try? JSONDecoder().decode(JSONValue.self, from: Data(text.utf8)),
              case .object(let o) = value, let type = o["type"]?.stringValue
        else { return }
        if type == "send", ignoreSends { return }
        received.append(o)
        let id = o["id"]?.stringValue ?? ""

        switch type {
        case "hello":
            if let last = o["lastSeq"]?.int64Value {
                for e in log where (e["seq"]?.int64Value ?? 0) > last { c.toClient.push(frame(e)) }
            }
            subscribed.insert(c.number)
        case "send":
            if executions[id] != nil {
                receipt(id, "duplicate", to: c)
                return
            }
            executions[id] = 1
            let text = o["text"]?.stringValue ?? ""
            var sessionId = o["sessionId"]?.stringValue
            if sessionId == nil {
                let s = Session(id: "s\(sessions.count + 1)", title: String(text.prefix(12)), updatedAt: 1_700_000_000_000)
                sessions[s.id] = s
                sessionId = s.id
                emit("session.created", ["session": try! JSONDecoder().decode(JSONValue.self, from: JSONEncoder().encode(s))])
            }
            emit("message.created", [
                "sessionId": .string(sessionId!), "messageId": .string("m-\(id)"), "role": .string("user"),
                "text": .string(text), "clientId": .string(id),
            ])
            receipt(id, "accepted", to: c)
            if let reply = autoReply { replyStreaming(sessionId: sessionId!, text: reply, messageId: "r-\(id)") }
        case "stop":
            receipt(id, "accepted", to: c)
            emit("turn.stopped", ["sessionId": .string(o["sessionId"]?.stringValue ?? "")])
        case "sessions.list":
            let list = sessions.values.map { try! JSONDecoder().decode(JSONValue.self, from: JSONEncoder().encode($0)) }
            receipt(id, "accepted", to: c, result: .object(["sessions": .array(list)]))
        case "messages.list":
            let sid = o["sessionId"]?.stringValue
            let msgs: [JSONValue] = log.compactMap { e in
                guard e["kind"]?.stringValue == "message.created", e["sessionId"]?.stringValue == sid else { return nil }
                return .object([
                    "id": e["messageId"]!, "sessionId": e["sessionId"]!, "role": e["role"]!,
                    "text": e["text"] ?? .string(""), "seq": e["seq"]!, "clientId": e["clientId"] ?? .null,
                ])
            }
            receipt(id, "accepted", to: c, result: .object(["messages": .array(msgs)]))
        case "memory.list":
            let list = memories.values.map { try! JSONDecoder().decode(JSONValue.self, from: JSONEncoder().encode($0)) }
            receipt(id, "accepted", to: c, result: .object(["memories": .array(list)]))
        case "memory.confirm":
            let mid = o["memoryId"]?.stringValue ?? ""
            guard var m = memories[mid] else { receipt(id, "rejected", to: c, reason: "没有这条记忆"); return }
            m.status = "confirmed"
            memories[mid] = m
            receipt(id, "accepted", to: c)
            emit("memory.changed", ["memory": try! JSONDecoder().decode(JSONValue.self, from: JSONEncoder().encode(m))])
        case "memory.delete":
            let mid = o["memoryId"]?.stringValue ?? ""
            memories[mid] = nil
            receipt(id, "accepted", to: c)
            emit("memory.changed", ["memoryId": .string(mid), "deleted": .bool(true)])
        default:
            receipt(id, "rejected", to: c, reason: "unknown command")
        }
    }

    /// Appends a persisted event and pushes it to subscribed connections.
    @discardableResult
    func emit(_ kind: String, _ fields: [String: JSONValue]) -> Int64 {
        seq += 1
        var e = fields
        e["type"] = .string("event")
        e["seq"] = .number(Double(seq))
        e["kind"] = .string(kind)
        log.append(e)
        if muteReplies { return seq }
        for n in subscribed { live[n]?.toClient.push(frame(e)) }
        return seq
    }

    func delta(messageId: String, offset: Int, text: String) {
        let d: [String: JSONValue] = [
            "type": .string("delta"), "messageId": .string(messageId),
            "offset": .number(Double(offset)), "text": .string(text),
        ]
        if muteReplies { return }
        for n in subscribed { live[n]?.toClient.push(frame(d)) }
    }

    func replyStreaming(sessionId: String, text: String, messageId: String) {
        emit("message.created", [
            "sessionId": .string(sessionId), "messageId": .string(messageId),
            "role": .string("assistant"), "status": .string("streaming"),
        ])
        let units = Array(text.utf16)
        var offset = 0
        while offset < units.count {
            let end = min(offset + 3, units.count)
            delta(messageId: messageId, offset: offset, text: String(decoding: units[offset..<end], as: UTF16.self))
            offset = end
        }
        emit("message.completed", ["sessionId": .string(sessionId), "messageId": .string(messageId), "text": .string(text)])
    }

    func addMemory(_ m: Memory, proposed: Bool) {
        memories[m.id] = m
        emit(proposed ? "memory.proposed" : "memory.changed",
             ["memory": try! JSONDecoder().decode(JSONValue.self, from: JSONEncoder().encode(m))])
    }

    func sends() -> [[String: JSONValue]] { received.filter { $0["type"]?.stringValue == "send" } }
    func hellos() -> [[String: JSONValue]] { received.filter { $0["type"]?.stringValue == "hello" } }

    private func receipt(_ id: String, _ status: String, to c: FakeConnection, reason: String? = nil, result: JSONValue? = nil) {
        if withholdReceipts || muteReplies { return }
        var r: [String: JSONValue] = ["type": .string("receipt"), "id": .string(id), "status": .string(status)]
        if let reason { r["reason"] = .string(reason) }
        if let result { r["result"] = result }
        c.toClient.push(frame(r))
    }

    private func frame(_ o: [String: JSONValue]) -> String {
        String(decoding: try! JSONEncoder().encode(JSONValue.object(o)), as: UTF8.self)
    }
}
