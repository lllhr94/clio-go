import ClioCore
import Foundation

/// A queue of text frames with one async reader.
final class FrameChannel: @unchecked Sendable {
    private let lock = NSLock()
    private var buffer: [String] = []
    private var waiter: CheckedContinuation<String, Error>?
    private var closedWith: Error?

    struct Closed: Error {}

    func push(_ frame: String) {
        lock.lock()
        if closedWith != nil { lock.unlock(); return }
        if let w = waiter {
            waiter = nil
            lock.unlock()
            w.resume(returning: frame)
        } else {
            buffer.append(frame)
            lock.unlock()
        }
    }

    /// Closes the channel; the reader gets `error` once the buffer is drained.
    func close(_ error: Error = Closed()) {
        lock.lock()
        if closedWith == nil { closedWith = error }
        let e = closedWith!
        let w = buffer.isEmpty ? waiter : nil
        if w != nil { waiter = nil }
        lock.unlock()
        w?.resume(throwing: e)
    }

    func next() async throws -> String {
        try await withCheckedThrowingContinuation { (c: CheckedContinuation<String, Error>) in
            lock.lock()
            if !buffer.isEmpty {
                let f = buffer.removeFirst()
                lock.unlock()
                c.resume(returning: f)
            } else if let e = closedWith {
                lock.unlock()
                c.resume(throwing: e)
            } else {
                waiter = c
                lock.unlock()
            }
        }
    }

    var isClosed: Bool {
        lock.lock()
        defer { lock.unlock() }
        return closedWith != nil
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

/// An in-process brain that follows `protocol/README.md` v0: hello first,
/// welcome, replay after `lastSeq`, snapshots of generating replies, ready;
/// idempotent receipts; list frames; metadata-only memory events.
actor FakeBrain {
    var epoch: Int64 = 1
    var role = "primary"
    var nodeId = "node-a"
    var seq: Int64 = 0
    /// Event frames, in order.
    private(set) var log: [[String: JSONValue]] = []
    /// Times each send id was executed (must stay 1 under resends).
    private(set) var executions: [String: Int] = [:]
    private var receipts: [String: [String: JSONValue]] = [:]
    /// Every frame the phone sent.
    private(set) var received: [[String: JSONValue]] = []
    private var sessions: [String: [String: JSONValue]] = [:]
    private var messages: [String: [String: JSONValue]] = [:]
    private var memories: [String: Memory] = [:]
    /// Text so far of replies still generating.
    private(set) var generating: [String: String] = [:]

    /// The brain acts on commands but nothing it sends back arrives (lost replies).
    var muteReplies = false
    /// `send` frames are lost on the way to the brain.
    var ignoreSends = false
    var refuseConnections = false
    var rejectToken = false
    var autoReply: String?

    // Model settings.
    var deepseekKey: (last4: String, setAt: Int64)?
    var deepseekFallback = false
    var defaults: [[String: JSONValue]] = [["provider": "deepseek", "model": "deepseek-flash"]]
    var codexLogin = "signed_out"
    var rateLimits: JSONValue?
    /// The pending sign-in: start command id and the connection number that started it.
    private(set) var pendingLogin: (id: String, device: Int)?
    /// Session id → provider it was created with.
    private var sessionProviders: [String: String] = [:]

    private var live: [Int: FakeConnection] = [:]
    private var initialized: Set<Int> = []
    private var connectionCount = 0
    private let now: Int64 = 1_700_000_000_000

    var accepted: Int { connectionCount }
    func executed(_ id: String) -> Int? { executions[id] }
    func currentSeq() -> Int64 { seq }

    func set(epoch: Int64? = nil, role: String? = nil, nodeId: String? = nil) {
        if let epoch { self.epoch = epoch }
        if let role { self.role = role }
        if let nodeId { self.nodeId = nodeId }
    }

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
        return c
    }

    func forget(_ c: FakeConnection) {
        live[c.number] = nil
        initialized.remove(c.number)
    }

    /// Cuts every connection, like a network drop.
    func dropAll() {
        for c in live.values { c.toClient.close() }
        live = [:]
        initialized = []
    }

    /// The node's epoch moves on; open connections close with 4001.
    func bumpEpoch() {
        epoch += 1
        for c in live.values { c.toClient.close(BrainClientError.epochChanged) }
        live = [:]
        initialized = []
    }

    func handle(_ text: String, from c: FakeConnection) {
        guard let value = try? JSONDecoder().decode(JSONValue.self, from: Data(text.utf8)),
              case .object(let o) = value, let type = o["type"]?.stringValue
        else { return }
        if type == "send", ignoreSends { return }
        received.append(o)

        if type == "hello" {
            guard !initialized.contains(c.number) else {
                return push(["type": "error", "code": "already_initialized"], to: c)
            }
            let last = o["lastSeq"]?.int64Value ?? 0
            push(["type": "welcome", "nodeId": .string(nodeId), "epoch": .number(Double(epoch)),
                  "role": .string(role), "seq": .number(Double(seq))], to: c)
            if last > seq {
                push(["type": "error", "code": "cursor_ahead"], to: c)
                c.toClient.close()
                return
            }
            for e in log where (e["seq"]?.int64Value ?? 0) > last { push(e, to: c) }
            for (id, text) in generating.sorted(by: { $0.key < $1.key }) {
                push(["type": "snapshot", "messageId": .string(id), "text": .string(text)], to: c)
            }
            push(["type": "ready", "seq": .number(Double(seq))], to: c)
            initialized.insert(c.number)
            // The brain repeats a pending challenge to the device waiting on it.
            if let p = pendingLogin {
                pendingLogin = (p.id, c.number)
                pushPending(p.id, to: c)
            }
            return
        }
        guard initialized.contains(c.number) else {
            return push(["type": "error", "code": "hello_required"], to: c)
        }

        let id = o["id"]?.stringValue ?? ""
        switch type {
        case "send":
            if executions[id] != nil, var r = receipts[id] {
                if r["status"] == "accepted" { r["status"] = "duplicate" }
                return reply(r, to: c)
            }
            executions[id] = 1
            let text = o["text"]?.stringValue ?? ""
            var sessionId = o["sessionId"]?.stringValue
            let provider = o["provider"]?.stringValue
            if let sid = sessionId, let provider, provider != (sessionProviders[sid] ?? "deepseek") {
                executions[id] = nil
                let r: [String: JSONValue] = ["type": "receipt", "id": .string(id), "status": "rejected",
                                              "reason": "provider_mismatch"]
                receipts[id] = r
                return reply(r, to: c)
            }
            if sessionId == nil {
                let sid = "s\(sessions.count + 1)"
                sessionProviders[sid] = provider ?? defaultProvider
                session(sid, assistantId: o["assistantId"]?.stringValue ?? "default")
                sessionId = sid
            }
            let mid = "m-\(id)"
            let at = createMessage(id: mid, sessionId: sessionId!, role: "user", status: "completed", text: text)
            let r: [String: JSONValue] = [
                "type": "receipt", "id": .string(id), "status": "accepted",
                "sessionId": .string(sessionId!), "messageId": .string(mid), "seq": .number(Double(at)),
            ]
            receipts[id] = r
            reply(r, to: c)
            if let text = autoReply { replyStreaming(sessionId: sessionId!, text: text, messageId: "r-\(id)") }
        case "stop":
            let sid = o["sessionId"]?.stringValue ?? ""
            guard let mid = generating.keys.first(where: { messages[$0]?["sessionId"]?.stringValue == sid }) else {
                return reply(["type": "receipt", "id": .string(id), "status": "rejected", "reason": "no_active_turn"], to: c)
            }
            let text = generating.removeValue(forKey: mid) ?? ""
            let at = emit("turn.stopped", ["sessionId": .string(sid), "messageId": .string(mid), "text": .string(text)])
            reply(["type": "receipt", "id": .string(id), "status": "accepted", "seq": .number(Double(at))], to: c)
        case "sessions.list":
            reply(["type": "sessions.list", "sessions": .array(sessions.values.map { .object($0) })], to: c)
        case "messages.list":
            let sid = o["sessionId"]?.stringValue
            let before = o["beforeSeq"]?.int64Value ?? .max
            let limit = Int(o["limit"]?.int64Value ?? 100)
            let all = messages.values
                .filter { $0["sessionId"]?.stringValue == sid && ($0["seq"]?.int64Value ?? 0) < before }
                .sorted { ($0["seq"]?.int64Value ?? 0) < ($1["seq"]?.int64Value ?? 0) }
            let page = Array(all.suffix(limit))
            var f: [String: JSONValue] = ["type": "messages.list", "sessionId": .string(sid ?? ""),
                                          "messages": .array(page.map { .object($0) })]
            if all.count > page.count, let first = page.first?["seq"] { f["nextBeforeSeq"] = first }
            reply(f, to: c)
        case "memory.list":
            reply(["type": "memory.list", "memories": .array(memories.values.map(Self.json))], to: c)
        case "memory.confirm", "memory.update", "memory.delete":
            let mid = o["memoryId"]?.stringValue ?? ""
            guard var m = memories[mid] else {
                return reply(["type": "receipt", "id": .string(id), "status": "rejected", "reason": "memory_not_found"], to: c)
            }
            let action: String
            switch type {
            case "memory.confirm":
                m.status = "confirmed"
                action = "confirmed"
            case "memory.update":
                m.text = o["text"]?.stringValue ?? m.text
                action = "updated"
            default:
                action = "deleted"
            }
            memories[mid] = action == "deleted" ? nil : m
            let at = emit("memory.changed", [
                "memoryId": .string(mid), "assistantId": .string(m.assistantId ?? "default"),
                "status": .string(m.status), "action": .string(action),
            ])
            reply(["type": "receipt", "id": .string(id), "status": "accepted", "seq": .number(Double(at))], to: c)
        case "models.list":
            reply(modelsList(), to: c)
        case "models.setKey":
            let key = o["apiKey"]?.stringValue ?? ""
            let reason: String? = switch true {
            case o["provider"] != "deepseek": "key_not_supported"
            case key.count < 8 || key.contains("*"): "invalid_api_key"
            case key.hasPrefix("sk-bad"): "key_rejected"
            case key.hasPrefix("sk-busy"): "key_verification_rate_limited"
            case key.hasPrefix("sk-down"): "key_verification_unavailable"
            default: nil
            }
            if let reason { return reject(id, reason, to: c) }
            deepseekKey = (String(key.suffix(4)), now)
            let at = emit("models.key.changed", ["provider": "deepseek", "key": keyStatus()])
            reply(["type": "receipt", "id": .string(id), "status": "accepted", "seq": .number(Double(at))], to: c)
        case "models.removeKey":
            deepseekKey = nil
            let at = emit("models.key.changed", ["provider": "deepseek", "key": keyStatus()])
            reply(["type": "receipt", "id": .string(id), "status": "accepted", "seq": .number(Double(at))], to: c)
        case "models.setDefault":
            let provider = o["provider"]?.stringValue ?? ""
            let model = o["model"]?.stringValue ?? ""
            guard Self.models[provider]?.contains(model) == true else { return reject(id, "model_not_found", to: c) }
            var selection: [String: JSONValue] = ["provider": .string(provider), "model": .string(model)]
            if let a = o["assistantId"] { selection["assistantId"] = a }
            defaults.removeAll { $0["assistantId"] == selection["assistantId"] }
            defaults.append(selection)
            let at = emit("models.default.changed", ["selection": .object(selection)])
            reply(["type": "receipt", "id": .string(id), "status": "accepted", "seq": .number(Double(at))], to: c)
        case "models.codex.login.start":
            guard pendingLogin == nil else { return reject(id, "codex_login_in_progress", to: c) }
            pendingLogin = (id, c.number)
            // The challenge may arrive before the receipt.
            pushPending(id, to: c)
            reply(["type": "receipt", "id": .string(id), "status": "accepted"], to: c)
        case "models.codex.login.cancel":
            guard let p = pendingLogin else { return reject(id, "codex_login_not_found", to: c) }
            pendingLogin = nil
            reply(["type": "models.codex.login", "loginId": .string(p.id), "status": "cancelled"], to: c)
            reply(["type": "receipt", "id": .string(id), "status": "accepted"], to: c)
        case "models.codex.logout":
            codexLogin = "signed_out"
            rateLimits = nil
            reply(["type": "receipt", "id": .string(id), "status": "accepted"], to: c)
        default:
            push(["type": "error", "code": "invalid_message"], to: c)
        }
    }

    // MARK: - Model settings

    static let models: [String: [String]] = [
        "deepseek": ["deepseek-flash", "deepseek-pro"],
        "codex": ["gpt-5.5", "gpt-5.5-mini"],
    ]

    private var defaultProvider: String {
        defaults.first { $0["assistantId"] == nil }?["provider"]?.stringValue ?? "deepseek"
    }

    func sessionProvider(_ sessionId: String) -> String? { sessionProviders[sessionId] }

    func setFallbackKey() { deepseekFallback = true }

    private func keyStatus() -> JSONValue {
        if let k = deepseekKey {
            return .object(["isSet": true, "last4": .string(k.last4), "setAt": .number(Double(k.setAt)),
                            "lastVerification": "valid"])
        }
        if deepseekFallback {
            return .object(["isSet": true, "last4": "abcd", "setAt": .null, "lastVerification": .null])
        }
        return .object(["isSet": false, "last4": .null, "setAt": .null, "lastVerification": .null])
    }

    private func modelsList() -> [String: JSONValue] {
        var codex: [String: JSONValue] = [
            "provider": "codex", "chatAvailable": true, "login": .string(codexLogin),
            "models": .array(Self.models["codex"]!.map { .string($0) }),
        ]
        if let rateLimits { codex["rateLimits"] = rateLimits }
        return [
            "type": "models.list",
            "defaults": .array(defaults.map { .object($0) }),
            "providers": .array([
                .object(["provider": "deepseek", "chatAvailable": true,
                         "models": .array(Self.models["deepseek"]!.map { .string($0) }), "key": keyStatus()]),
                .object(codex),
            ]),
        ]
    }

    private func pushPending(_ id: String, to c: FakeConnection) {
        reply(["type": "models.codex.login", "loginId": .string(id), "status": "pending",
               "verificationUrl": "https://auth.openai.com/codex/device", "userCode": "ABCD-1234"], to: c)
    }

    /// The user finished on the web page: the waiting device gets the result.
    func finishLogin(success: Bool = true) {
        guard let p = pendingLogin else { return }
        pendingLogin = nil
        var f: [String: JSONValue] = ["type": "models.codex.login", "loginId": .string(p.id)]
        if success {
            codexLogin = "signed_in"
            f["status"] = "succeeded"
        } else {
            f["status"] = "failed"
            f["reason"] = "codex_login_failed"
        }
        if let c = live[p.device], initialized.contains(p.device) { reply(f, to: c) }
    }

    func setRateLimits(_ v: JSONValue?) { rateLimits = v }

    private func reject(_ id: String, _ reason: String, to c: FakeConnection) {
        reply(["type": "receipt", "id": .string(id), "status": "rejected", "reason": .string(reason)], to: c)
    }

    func received(type: String) -> [[String: JSONValue]] {
        received.filter { $0["type"]?.stringValue == type }
    }

    // MARK: - Driving the brain from tests

    /// Appends a persisted event and pushes it to initialized connections.
    @discardableResult
    func emit(_ kind: String, _ fields: [String: JSONValue]) -> Int64 {
        seq += 1
        var e = fields
        e["type"] = "event"
        e["seq"] = .number(Double(seq))
        e["at"] = .number(Double(now + seq))
        e["kind"] = .string(kind)
        log.append(e)
        broadcast(e)
        return seq
    }

    @discardableResult
    func createMessage(id: String, sessionId: String, role: String, status: String, text: String) -> Int64 {
        let m: [String: JSONValue] = [
            "id": .string(id), "sessionId": .string(sessionId), "role": .string(role), "status": .string(status),
            "text": .string(text), "createdAt": .number(Double(now)), "finishedAt": .null, "reason": .null,
        ]
        let at = emit("message.created", ["message": .object(m)])
        var stored = m
        stored["seq"] = .number(Double(at))
        messages[id] = stored
        return at
    }

    func session(_ id: String, assistantId: String = "default") {
        let s: [String: JSONValue] = ["id": .string(id), "assistantId": .string(assistantId),
                                      "createdAt": .number(Double(now)), "updatedAt": .number(Double(now))]
        sessions[id] = s
        emit("session.created", ["session": .object(s)])
    }

    /// Starts an assistant reply that keeps generating until `finishReply`.
    func beginReply(sessionId: String, messageId: String) {
        generating[messageId] = ""
        createMessage(id: messageId, sessionId: sessionId, role: "assistant", status: "generating", text: "")
    }

    /// Streams more text of a generating reply with the right offset. With
    /// `deliver: false` the text grows on the brain but no frame goes out.
    func stream(_ messageId: String, _ text: String, deliver: Bool = true) {
        let current = generating[messageId] ?? ""
        generating[messageId] = current + text
        if deliver { rawDelta(messageId: messageId, offset: current.utf16.count, text: text) }
    }

    func rawDelta(messageId: String, offset: Int, text: String) {
        broadcast(["type": "delta", "messageId": .string(messageId),
                   "offset": .number(Double(offset)), "text": .string(text)])
    }

    func finishReply(sessionId: String, messageId: String) {
        let text = generating.removeValue(forKey: messageId) ?? ""
        messages[messageId]?["status"] = "completed"
        messages[messageId]?["text"] = .string(text)
        emit("message.completed", ["sessionId": .string(sessionId), "messageId": .string(messageId), "text": .string(text)])
    }

    func replyStreaming(sessionId: String, text: String, messageId: String) {
        beginReply(sessionId: sessionId, messageId: messageId)
        let units = Array(text.utf16)
        var offset = 0
        while offset < units.count {
            let end = min(offset + 3, units.count)
            stream(messageId, String(decoding: units[offset..<end], as: UTF16.self))
            offset = end
        }
        finishReply(sessionId: sessionId, messageId: messageId)
    }

    func addMemory(_ m: Memory, proposed: Bool) {
        memories[m.id] = m
        if proposed {
            emit("memory.proposed", ["memoryId": .string(m.id), "assistantId": .string(m.assistantId ?? "default"),
                                     "status": "proposed"])
        } else {
            emit("memory.changed", ["memoryId": .string(m.id), "assistantId": .string(m.assistantId ?? "default"),
                                    "status": .string(m.status), "action": "created"])
        }
    }

    func sends() -> [[String: JSONValue]] { received.filter { $0["type"]?.stringValue == "send" } }
    func hellos() -> [[String: JSONValue]] { received.filter { $0["type"]?.stringValue == "hello" } }
    func userMessages(in sessionId: String) -> Int {
        messages.values.filter { $0["sessionId"]?.stringValue == sessionId && $0["role"] == "user" }.count
    }

    // MARK: - Frames

    private func broadcast(_ f: [String: JSONValue]) {
        if muteReplies { return }
        for n in initialized { if let c = live[n] { push(f, to: c) } }
    }

    private func reply(_ f: [String: JSONValue], to c: FakeConnection) {
        if muteReplies { return }
        push(f, to: c)
    }

    private func push(_ o: [String: JSONValue], to c: FakeConnection) {
        c.toClient.push(String(decoding: try! JSONEncoder().encode(JSONValue.object(o)), as: UTF8.self))
    }

    private static func json(_ m: Memory) -> JSONValue {
        .object([
            "id": .string(m.id), "assistantId": .string(m.assistantId ?? "default"), "text": .string(m.text),
            "status": .string(m.status), "sourceMessageId": .string(m.sourceMessageId ?? "m0"),
            "createdAt": 1, "updatedAt": .number(Double(m.updatedAt ?? 1)),
        ])
    }
}
