import ClioCore
import ClioNet
import Foundation

/// Screenshot mode: `-clioShot <page>` starts the app against an in-process
/// demo brain with made-up data, so the device screenshot loop can show every
/// page without a real brain. Pages: chat, chat-stream, sidebar, undelivered,
/// offline, readonly, memory, settings, pair.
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

/// A tiny pretend brain with a few conversations.
actor DemoBrain {
    let page: String
    private var seq: Int64 = 0
    private var connection: DemoConnection?
    private let now = Int64(Date().timeIntervalSince1970 * 1000)

    init(page: String) { self.page = page }

    func open() -> DemoConnection {
        let c = DemoConnection(brain: self)
        connection = c
        let role = page == "readonly" ? "standby" : "primary"
        c.push(json(["type": "welcome", "nodeId": "mac-mini", "epoch": 3, "role": role, "seq": 120]))
        return c
    }

    private var sessions: [[String: Any]] {
        let day: Int64 = 86_400_000
        return [
            ["id": "s1", "title": "整理下周的日程", "updatedAt": now - 600_000, "state": page == "chat-stream" ? "working" : "idle"],
            ["id": "s2", "title": "家里 NAS 的备份方案", "updatedAt": now - 3 * 3_600_000, "state": "waiting"],
            ["id": "s3", "title": "读完《置身事内》的笔记", "updatedAt": now - day],
            ["id": "s4", "title": "周末去杭州的路线", "updatedAt": now - 3 * day],
            ["id": "s5", "title": "Mac mini 开机自启", "updatedAt": now - 9 * day],
            ["id": "s6", "title": "给猫换粮的对比", "updatedAt": now - 35 * day],
            ["id": "s7", "title": "年终总结的提纲", "updatedAt": now - 80 * day],
        ]
    }

    private let reply = """
    看了一下，下周有三件事挤在周四：上午十点的评审、下午两点的牙医，还有晚上的读书会。

    我的建议是把评审挪到周三下午，那天你只有一个电话会。牙医不好改，读书会可以照常。要我先给评审的几个人发个消息问问周三行不行吗？
    """

    func handle(_ text: String, from c: DemoConnection) async {
        guard let data = text.data(using: .utf8),
              let o = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let type = o["type"] as? String else { return }
        let id = o["id"] as? String ?? ""
        switch type {
        case "sessions.list":
            c.push(json(["type": "receipt", "id": id, "status": "accepted", "result": ["sessions": sessions]]))
        case "messages.list":
            let sid = o["sessionId"] as? String ?? ""
            var msgs: [[String: Any]] = []
            if sid == "s1" {
                msgs = [
                    ["id": "m1", "sessionId": "s1", "role": "user", "text": "帮我看下下周的日程，有没有撞车的", "seq": 101],
                ]
                if page != "chat-stream" {
                    msgs.append(["id": "m2", "sessionId": "s1", "role": "assistant", "text": reply, "seq": 102])
                }
            }
            c.push(json(["type": "receipt", "id": id, "status": "accepted", "result": ["messages": msgs]]))
            if sid == "s1", page == "chat-stream" { await stream(to: c) }
        case "memory.list":
            c.push(json(["type": "receipt", "id": id, "status": "accepted", "result": ["memories": [
                ["id": "k1", "text": "周四晚上固定有读书会", "status": "proposed"],
                ["id": "k2", "text": "不喝咖啡，喝茶", "status": "confirmed"],
                ["id": "k3", "text": "家里的 NAS 是极空间，跑着一台 Debian 虚拟机", "status": "confirmed"],
            ]]]))
        case "send":
            c.push(json(["type": "receipt", "id": id, "status": "accepted"]))
            seq += 1
            c.push(json(["type": "event", "seq": 120 + seq, "kind": "message.created", "sessionId": o["sessionId"] as? String ?? "s1",
                         "messageId": "u\(seq)", "role": "user", "text": o["text"] as? String ?? "", "clientId": id]))
        default:
            c.push(json(["type": "receipt", "id": id, "status": "accepted"]))
        }
    }

    private func stream(to c: DemoConnection) async {
        seq += 1
        c.push(json(["type": "event", "seq": 120 + seq, "kind": "message.created", "sessionId": "s1",
                     "messageId": "m2", "role": "assistant", "status": "streaming"]))
        let units = Array(reply.utf16)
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
