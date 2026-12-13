import ClioCore
import ClioNet
import Foundation

/// Screenshot mode: `-clioShot <page>` starts the app against an in-process
/// demo brain with made-up data, so the device screenshot loop can show every
/// page without a real brain. Pages: chat, chat-stream, sidebar, undelivered,
/// offline, readonly, memory, settings, models, models-login, new-chat, pair.
/// The demo never holds a real key: what is typed into the key field is
/// checked by shape only and dropped, keeping just its last four characters.
enum DemoMode {
    static var page: String? {
        let args = ProcessInfo.processInfo.arguments
        guard let i = args.firstIndex(of: "-clioShot"), i + 1 < args.count else { return nil }
        return args[i + 1]
    }

    @MainActor
    static func runtime(page: String) -> ClioRuntime {
        let secure = InMemorySecureStore()
        let store = MemoryLocalStore()
        let link = TailscaleLink(stateDir: FileManager.default.temporaryDirectory.appendingPathComponent("demo-ts"))
        if page != "pair" {
            try? secure.saveDeviceCredential(DeviceCredential(deviceId: "demo-phone", deviceToken: "demo"))
            store.savePairing(PairingRecord(controlURL: "https://headscale.invalid", brain: BrainAddress("clio-brain:7420")!,
                                            nodeId: "mac-mini", deviceId: "demo-phone", pairedAt: Date()))
        }
        if page == "undelivered" {
            store.saveMarkers(SyncMarkers(maxEpoch: 3, lastSeq: nil, nodeId: "mac-mini"))
            store.saveCache(CacheSnapshot(epoch: 3, sessions: [], messages: [], memories: [], outbox: [
                OutgoingMessage(id: "demo-out-1", sessionId: "s1", assistantId: nil,
                                text: "顺便把周四的会改到下午三点", state: .undelivered, createdAt: Date()),
            ]))
        }
        let brain = DemoBrain(page: page)
        return ClioRuntime(secureStore: secure, store: store, link: link,
                           timing: BrainClientTiming(backoff: [.seconds(3)])) { _ in DemoTransport(brain: brain, page: page) }
    }
}

struct DemoTransport: BrainTransport {
    let brain: DemoBrain
    let page: String

    struct Unreachable: Error, PlainWordsError {
        var plainWords: String { "连不上大脑：私网里找不到 clio-brain" }
    }

    func connect() async throws -> any BrainConnection {
        if page == "offline" { throw Unreachable() }
        return await brain.open()
    }
}

final class DemoConnection: BrainConnection, @unchecked Sendable {
    private let lock = NSLock()
    private var buffer: [String] = []
    private var waiter: CheckedContinuation<String, Error>?
    private var closed = false
    let brain: DemoBrain

    init(brain: DemoBrain) { self.brain = brain }

    struct Closed: Error {}

    func push(_ frame: String) {
        lock.lock()
        if let w = waiter {
            waiter = nil
            lock.unlock()
            w.resume(returning: frame)
        } else {
            buffer.append(frame)
            lock.unlock()
        }
    }

    func send(_ text: String) async throws { await brain.handle(text, from: self) }

    func receive() async throws -> String {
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

    func close() async { markClosed() }

    private func markClosed() {
        lock.lock()
        closed = true
        let w = waiter
        waiter = nil
        lock.unlock()
        w?.resume(throwing: Closed())
    }
}

/// A tiny pretend brain with a few conversations, speaking protocol v0:
/// hello → welcome → replay → (snapshot) → ready.
actor DemoBrain {
    let page: String
    private var log: [[String: Any]] = []
    private var memories: [[String: Any]] = []
    private var connection: DemoConnection?
    private let now = Int64(Date().timeIntervalSince1970 * 1000)

    // Model settings, made up.
    private var keyLast4: String? = "Q7mK"
    private var keySetAt: Int64?
    private var defaultSelection: [String: Any] = ["provider": "deepseek", "model": "deepseek-flash"]
    private var codexLogin: String
    private var pendingLogin: String?

    init(page: String) {
        self.page = page
        codexLogin = page == "models-login" ? "signed_out" : "signed_in"
        keySetAt = now - 4 * 86_400_000
        if page == "models-login" { pendingLogin = "demo-login" }
        let day: Int64 = 86_400_000
        let topics: [(String, String, Int64)] = [
            ("s1", "整理下周的日程", 600_000),
            ("s2", "家里 NAS 的备份方案", 3 * 3_600_000),
            ("s3", "读完《置身事内》的笔记", day),
            ("s4", "周末去杭州的路线", 3 * day),
            ("s5", "Mac mini 开机自启", 9 * day),
            ("s6", "给猫换粮的对比", 35 * day),
            ("s7", "年终总结的提纲", 80 * day),
        ]
        var seq = 0
        func event(_ kind: String, at: Int64, _ fields: [String: Any]) -> [String: Any] {
            seq += 1
            return fields.merging(["type": "event", "seq": seq, "at": at, "kind": kind]) { a, _ in a }
        }
        var log: [[String: Any]] = []
        for (id, title, ago) in topics.reversed() {
            let at = now - ago
            log.append(event("session.created", at: at - 60_000, ["session": [
                "id": id, "assistantId": id == "s2" ? "nas" : "default", "createdAt": at - 60_000, "updatedAt": at - 60_000,
            ]]))
            let text = id == "s1" ? "帮我看下下周的日程，有没有撞车的" : title
            log.append(event("message.created", at: at, ["message": Self.message("u-\(id)", id, "user", "completed", text, at)]))
        }
        let streaming = page == "chat-stream"
        log.append(event("message.created", at: now - 590_000, ["message": Self.message(
            "m2", "s1", "assistant", streaming ? "generating" : "completed", streaming ? "" : Self.reply, now - 590_000)]))
        self.log = log
        memories = [
            Self.memory("k1", "周四晚上固定有读书会", "proposed"),
            Self.memory("k2", "不喝咖啡，喝茶", "confirmed"),
            Self.memory("k3", "家里的 NAS 是极空间，跑着一台 Debian 虚拟机", "confirmed"),
        ]
    }

    static let reply = """
    看了一下，下周有三件事挤在周四：上午十点的评审、下午两点的牙医，还有晚上的读书会。

    我的建议是把评审挪到周三下午，那天你只有一个电话会。牙医不好改，读书会可以照常。要我先给评审的几个人发个消息问问周三行不行吗？
    """

    private static func message(_ id: String, _ sid: String, _ role: String, _ status: String,
                                _ text: String, _ at: Int64) -> [String: Any] {
        ["id": id, "sessionId": sid, "role": role, "status": status, "text": text,
         "createdAt": at, "finishedAt": status == "generating" ? NSNull() : at, "reason": NSNull()]
    }

    private static func memory(_ id: String, _ text: String, _ status: String) -> [String: Any] {
        ["id": id, "assistantId": "default", "text": text, "status": status, "sourceMessageId": "m2",
         "createdAt": 1, "updatedAt": 1]
    }

    private var seq: Int { log.count }

    func open() -> DemoConnection {
        let c = DemoConnection(brain: self)
        connection = c
        return c
    }

    func handle(_ text: String, from c: DemoConnection) async {
        guard let data = text.data(using: .utf8),
              let o = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let type = o["type"] as? String else { return }
        let id = o["id"] as? String ?? ""
        switch type {
        case "hello":
            let last = o["lastSeq"] as? Int ?? 0
            let role = page == "readonly" ? "standby" : "primary"
            c.push(json(["type": "welcome", "nodeId": "mac-mini", "epoch": 3, "role": role, "seq": seq]))
            for e in log where (e["seq"] as? Int ?? 0) > last { c.push(json(e)) }
            if page == "chat-stream" { c.push(json(["type": "snapshot", "messageId": "m2", "text": ""])) }
            c.push(json(["type": "ready", "seq": seq]))
            // The brain repeats a pending sign-in challenge after a reconnect.
            if let id = pendingLogin { c.push(json(pendingFrame(id))) }
            if page == "chat-stream" { await stream(to: c) }
        case "sessions.list":
            let sessions = log.compactMap { $0["kind"] as? String == "session.created" ? $0["session"] : nil }
            c.push(json(["type": "sessions.list", "sessions": sessions]))
        case "messages.list":
            let sid = o["sessionId"] as? String ?? ""
            let msgs: [[String: Any]] = log.compactMap { e in
                guard e["kind"] as? String == "message.created", var m = e["message"] as? [String: Any],
                      m["sessionId"] as? String == sid else { return nil }
                m["seq"] = e["seq"]
                return m
            }
            c.push(json(["type": "messages.list", "sessionId": sid, "messages": msgs]))
        case "memory.list":
            c.push(json(["type": "memory.list", "memories": memories]))
        case "send":
            let sid = o["sessionId"] as? String ?? "s1"
            let mid = "u-\(id)"
            let at = Int64(Date().timeIntervalSince1970 * 1000)
            log.append(["type": "event", "seq": seq + 1, "at": at, "kind": "message.created",
                        "message": Self.message(mid, sid, "user", "completed", o["text"] as? String ?? "", at)])
            c.push(json(log.last!))
            c.push(json(["type": "receipt", "id": id, "status": "accepted", "sessionId": sid, "messageId": mid, "seq": seq]))
        case "models.list":
            c.push(json(modelsList()))
        case "models.setKey":
            // Pretend to ask DeepSeek. Only the shape is checked; the key is dropped.
            try? await Task.sleep(for: .milliseconds(1200))
            let key = (o["apiKey"] as? String ?? "")
            guard key.hasPrefix("sk-"), key.count >= 20, !key.contains("*") else {
                return c.push(json(["type": "receipt", "id": id, "status": "rejected",
                                    "reason": key.contains("*") || key.count < 8 ? "invalid_api_key" : "key_rejected"]))
            }
            keyLast4 = String(key.suffix(4))
            keySetAt = Int64(Date().timeIntervalSince1970 * 1000)
            emit("models.key.changed", ["provider": "deepseek", "key": keyStatus()], to: c)
            c.push(json(["type": "receipt", "id": id, "status": "accepted", "seq": seq]))
        case "models.removeKey":
            keyLast4 = nil
            keySetAt = nil
            emit("models.key.changed", ["provider": "deepseek", "key": keyStatus()], to: c)
            c.push(json(["type": "receipt", "id": id, "status": "accepted", "seq": seq]))
        case "models.setDefault":
            try? await Task.sleep(for: .milliseconds(300))
            defaultSelection = ["provider": o["provider"] ?? "deepseek", "model": o["model"] ?? "deepseek-flash"]
            emit("models.default.changed", ["selection": defaultSelection], to: c)
            c.push(json(["type": "receipt", "id": id, "status": "accepted", "seq": seq]))
        case "models.codex.login.start":
            guard pendingLogin == nil else {
                return c.push(json(["type": "receipt", "id": id, "status": "rejected", "reason": "codex_login_in_progress"]))
            }
            try? await Task.sleep(for: .milliseconds(600))
            pendingLogin = id
            c.push(json(pendingFrame(id)))
            c.push(json(["type": "receipt", "id": id, "status": "accepted"]))
            // Outside the sign-in screenshot, pretend the user finishes on the web page.
            if page != "models-login" {
                Task {
                    try? await Task.sleep(for: .seconds(8))
                    self.finishLogin(id, to: c)
                }
            }
        case "models.codex.login.cancel":
            guard let login = pendingLogin else {
                return c.push(json(["type": "receipt", "id": id, "status": "rejected", "reason": "codex_login_not_found"]))
            }
            pendingLogin = nil
            c.push(json(["type": "models.codex.login", "loginId": login, "status": "cancelled"]))
            c.push(json(["type": "receipt", "id": id, "status": "accepted"]))
        case "models.codex.logout":
            codexLogin = "signed_out"
            c.push(json(["type": "receipt", "id": id, "status": "accepted"]))
        default:
            c.push(json(["type": "receipt", "id": id, "status": "accepted"]))
        }
    }

    private func finishLogin(_ id: String, to c: DemoConnection) {
        guard pendingLogin == id else { return }
        pendingLogin = nil
        codexLogin = "signed_in"
        c.push(json(["type": "models.codex.login", "loginId": id, "status": "succeeded"]))
    }

    private func emit(_ kind: String, _ fields: [String: Any], to c: DemoConnection) {
        let e = fields.merging(["type": "event", "seq": seq + 1, "at": Int64(Date().timeIntervalSince1970 * 1000),
                                "kind": kind]) { a, _ in a }
        log.append(e)
        c.push(json(e))
    }

    private func keyStatus() -> [String: Any] {
        guard let keyLast4 else { return ["isSet": false, "last4": NSNull(), "setAt": NSNull(), "lastVerification": NSNull()] }
        return ["isSet": true, "last4": keyLast4, "setAt": keySetAt.map { $0 as Any } ?? NSNull(),
                "lastVerification": "valid"]
    }

    private func pendingFrame(_ id: String) -> [String: Any] {
        ["type": "models.codex.login", "loginId": id, "status": "pending",
         "verificationUrl": "https://auth.openai.com/codex/device", "userCode": "QX7R-K2PM"]
    }

    private func modelsList() -> [String: Any] {
        var codex: [String: Any] = ["provider": "codex", "chatAvailable": true, "login": codexLogin,
                                    "models": ["gpt-5.5", "gpt-5.5-mini"]]
        if codexLogin == "signed_in" {
            codex["rateLimits"] = [
                "fiveHour": ["usedPercent": 37, "resetsAt": now + 2 * 3_600_000 + 1_200_000],
                "weekly": ["usedPercent": 64, "resetsAt": now + 3 * 86_400_000],
            ]
        }
        return [
            "type": "models.list",
            "defaults": [defaultSelection],
            "providers": [
                ["provider": "deepseek", "chatAvailable": true, "models": ["deepseek-flash", "deepseek-pro"],
                 "key": keyStatus()],
                codex,
            ],
        ]
    }

    private func stream(to c: DemoConnection) async {
        let units = Array(Self.reply.utf16)
        var offset = 0
        // Stops part way so the screenshot catches text mid-stream.
        let stopAt = units.count * 2 / 3
        while offset < stopAt {
            try? await Task.sleep(for: .milliseconds(60))
            let end = min(offset + 4, stopAt)
            c.push(json(["type": "delta", "messageId": "m2", "offset": offset,
                         "text": String(decoding: units[offset..<end], as: UTF16.self)]))
            offset = end
        }
    }

    private func json(_ o: [String: Any]) -> String {
        guard let d = try? JSONSerialization.data(withJSONObject: o) else { return "{}" }
        return String(decoding: d, as: UTF8.self)
    }
}
