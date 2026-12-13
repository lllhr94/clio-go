import ClioCore
import XCTest

/// End-to-end protocol behaviour against the in-process fake brain.
final class BrainClientTests: XCTestCase {
    let fast = BrainClientTiming(receiptTimeout: .milliseconds(300), welcomeTimeout: .seconds(2),
                                 backoff: [.milliseconds(30)])

    @MainActor
    func makeClient(_ brain: FakeBrain, store: MemoryLocalStore = MemoryLocalStore()) -> BrainClient {
        BrainClient(transport: FakeTransport(brain: brain), store: store, timing: fast)
    }

    @MainActor
    func waitUntil(_ what: String, timeout: Duration = .seconds(3), _ cond: () async -> Bool,
                   file: StaticString = #filePath, line: UInt = #line) async throws {
        let deadline = ContinuousClock.now + timeout
        while ContinuousClock.now < deadline {
            if await cond() { return }
            try await Task.sleep(for: .milliseconds(10))
        }
        XCTFail("timed out waiting for: \(what)", file: file, line: line)
        throw CancellationError()
    }

    @MainActor
    func testConnectsSendsHelloAndLoadsLists() async throws {
        let brain = FakeBrain()
        await brain.addMemory(Memory(id: "k", text: "喜欢茶", status: "proposed"), proposed: true)
        let client = makeClient(brain)
        client.start()
        try await waitUntil("online") { client.state.connection == .online }
        try await waitUntil("memories listed") { client.state.memories["k"] != nil }
        let hellos = await brain.hellos()
        XCTAssertEqual(hellos.count, 1)
        XCTAssertNil(hellos[0]["lastSeq"], "first start asks for no replay")
        XCTAssertEqual(client.state.access, .writable)
        XCTAssertEqual(client.state.markers.lastSeq, 1)
        client.stop()
    }

    @MainActor
    func testSendGetsReceiptAndEchoAndStreamedReply() async throws {
        let brain = FakeBrain()
        await brain.setAutoReply("好的，我来看看。")
        let client = makeClient(brain)
        client.start()
        try await waitUntil("online") { client.state.connection == .online }

        let id = try client.send(text: "  帮我看下日程 ", sessionId: nil)
        try await waitUntil("reply completed") {
            client.state.messages.values.flatMap { $0 }.contains { $0.role == .assistant && $0.status == .completed }
        }
        let sent = await brain.sends()
        XCTAssertEqual(sent.first?["id"]?.stringValue, id)
        XCTAssertEqual(sent.first?["text"]?.stringValue, "帮我看下日程")
        XCTAssertTrue(client.state.outbox.isEmpty)
        let msgs = client.state.messages["s1"] ?? []
        XCTAssertEqual(msgs.map(\.role), [.user, .assistant])
        XCTAssertEqual(msgs.last?.text, "好的，我来看看。")
        XCTAssertEqual(client.state.sessions["s1"]?.title, "帮我看下日程")
        client.stop()
    }

    @MainActor
    func testLostReceiptTimesOutAndReplayProvesDelivery() async throws {
        let brain = FakeBrain()
        let client = makeClient(brain)
        client.start()
        try await waitUntil("online") { client.state.connection == .online }

        // The brain runs the send, but its receipt and echo never arrive.
        await brain.setMuteReplies(true)
        let id = try client.send(text: "一", sessionId: "s1")
        XCTAssertEqual(client.state.outbox.first?.state, .sending)
        try await waitUntil("undelivered after the wait") { client.state.outbox.first?.state == .undelivered }

        // Reconnecting replays the echo, which proves delivery: no resend needed.
        await brain.setMuteReplies(false)
        await brain.dropAll()
        try await waitUntil("echo replayed") { client.state.outbox.isEmpty }
        XCTAssertEqual(client.state.messages["s1"]?.first?.clientId, id)
        let sends = await brain.sends()
        XCTAssertEqual(sends.count, 1, "never resent automatically")
        let v1 = await brain.executed(id)
        XCTAssertEqual(v1, 1)
        client.stop()
    }

    @MainActor
    func testUndeliveredIsResentOnlyOnTapWithSameId() async throws {
        let brain = FakeBrain()
        let client = makeClient(brain)
        client.start()
        try await waitUntil("online") { client.state.connection == .online }

        // The frame is lost on the way up.
        await brain.setIgnoreSends(true)
        let id = try client.send(text: "二", sessionId: "s1")
        await brain.dropAll()
        try await waitUntil("undelivered on disconnect") { client.state.outbox.first?.state == .undelivered }
        await brain.setIgnoreSends(false)
        try await waitUntil("back online") { client.state.connection == .online }
        try await Task.sleep(for: .milliseconds(400))
        XCTAssertEqual(client.state.outbox.first?.state, .undelivered)
        let before = await brain.sends()
        XCTAssertTrue(before.isEmpty, "reconnect does not resend")

        try client.resend(id: id)
        try await waitUntil("delivered after the tap") { client.state.outbox.isEmpty }
        let after = await brain.sends()
        XCTAssertEqual(after.map { $0["id"]?.stringValue }, [id], "same id on resend")
        let v2 = await brain.executed(id)
        XCTAssertEqual(v2, 1)
        client.stop()
    }

    @MainActor
    func testResendAfterLostReceiptIsDeduplicated() async throws {
        let brain = FakeBrain()
        let client = makeClient(brain)
        client.start()
        try await waitUntil("online") { client.state.connection == .online }

        await brain.setMuteReplies(true)
        let id = try client.send(text: "三", sessionId: "s1")
        try await waitUntil("undelivered") { client.state.outbox.first?.state == .undelivered }
        await brain.setMuteReplies(false)

        try client.resend(id: id)
        try await waitUntil("duplicate receipt counts as delivered") { client.state.outbox.first?.state == .delivered }
        let sends = await brain.sends()
        XCTAssertEqual(sends.count, 2)
        let v3 = await brain.executed(id)
        XCTAssertEqual(v3, 1, "the brain ran it once")
        client.stop()
    }

    @MainActor
    func testOfflineSendIsRefused() async throws {
        let brain = FakeBrain()
        let client = makeClient(brain)
        client.start()
        try await waitUntil("online") { client.state.connection == .online }
        await brain.setRefuseConnections(true)
        await brain.dropAll()
        try await waitUntil("offline") { client.state.connection != .online }
        XCTAssertThrowsError(try client.send(text: "四", sessionId: "s1")) {
            XCTAssertEqual($0 as? SendRefusal, .notConnected, "the text stays in the composer")
        }
        XCTAssertTrue(client.state.outbox.isEmpty)
        client.stop()
    }

    @MainActor
    func testReconnectReplaysMissedEventsFromLastSeq() async throws {
        let brain = FakeBrain()
        let store = MemoryLocalStore()
        let client = makeClient(brain, store: store)
        client.start()
        try await waitUntil("online") { client.state.connection == .online }
        await brain.emit("session.created", ["session": .object([
            "id": .string("s9"), "title": .string("旧会话"), "updatedAt": .number(1),
        ])])
        try await waitUntil("session arrives") { client.state.sessions["s9"] != nil }
        let seen = client.state.markers.lastSeq

        client.stop()
        // While the phone is away the turn keeps running on the brain.
        await brain.emit("message.created", [
            "sessionId": .string("s9"), "messageId": .string("m1"), "role": .string("assistant"),
            "status": .string("completed"), "text": .string("你不在时做完了"),
        ])
        await brain.emit("memory.proposed", ["memory": .object([
            "id": .string("k2"), "text": .string("周三开会"), "status": .string("proposed"),
        ])])

        client.start()
        try await waitUntil("replayed") { client.state.messages["s9"]?.first?.text == "你不在时做完了" }
        try await waitUntil("memory replayed") { client.state.memories["k2"]?.isProposed == true }
        let hellos = await brain.hellos()
        XCTAssertEqual(hellos.last?["lastSeq"]?.int64Value, seen)
        let brainSeq = await brain.currentSeq()
        XCTAssertEqual(client.state.markers.lastSeq, brainSeq)
        XCTAssertEqual(store.loadMarkers().lastSeq, brainSeq, "markers are saved as events apply")
        client.stop()
    }

    @MainActor
    func testNewEpochDropsCacheAndStaleNodeCannotWrite() async throws {
        let brain = FakeBrain()
        let client = makeClient(brain)
        client.start()
        try await waitUntil("online") { client.state.connection == .online }
        await brain.emit("session.created", ["session": .object([
            "id": .string("old"), "title": .string("旧主上的"), "updatedAt": .number(1),
        ])])
        try await waitUntil("session") { client.state.sessions["old"] != nil }

        // Switchover: a new primary with a bigger epoch.
        client.stop()
        let next = FakeBrain()
        await next.set(epoch: 2, nodeId: "node-b")
        let client2 = makeClient(next, store: MemoryLocalStore(markers: client.state.markers))
        client2.start()
        try await waitUntil("online on new primary") { client2.state.connection == .online }
        XCTAssertNil(client2.state.sessions["old"])
        XCTAssertEqual(client2.state.markers.maxEpoch, 2)
        XCTAssertTrue(client2.state.canWrite)
        client2.stop()

        // The old primary comes back still claiming epoch 1: stale, read only.
        let client3 = makeClient(brain, store: MemoryLocalStore(markers: client2.state.markers))
        client3.start()
        try await waitUntil("online on stale node") { client3.state.connection == .online }
        XCTAssertEqual(client3.state.access, .stale(nodeEpoch: 1, knownEpoch: 2))
        XCTAssertFalse(client3.state.canWrite)
        XCTAssertThrowsError(try client3.send(text: "写", sessionId: nil)) {
            guard case .readOnly(.stale) = $0 as? SendRefusal else { return XCTFail("\($0)") }
        }
        XCTAssertThrowsError(try client3.confirmMemory("k"))
        XCTAssertEqual(client3.state.markers.maxEpoch, 2, "a stale node never lowers the epoch")
        let v4 = await brain.sends()
        XCTAssertTrue(v4.isEmpty)
        client3.stop()
    }

    @MainActor
    func testStandbyIsReadOnly() async throws {
        let brain = FakeBrain()
        await brain.set(role: "standby")
        let client = makeClient(brain)
        client.start()
        try await waitUntil("online") { client.state.connection == .online }
        XCTAssertEqual(client.state.access, .readOnlyNotPrimary(.standby))
        XCTAssertThrowsError(try client.send(text: "x", sessionId: nil))
        XCTAssertThrowsError(try client.stopTurn(sessionId: "s"))
        client.stop()
    }

    @MainActor
    func testMemoryConfirmAndDelete() async throws {
        let brain = FakeBrain()
        await brain.addMemory(Memory(id: "k", text: "喜欢茶", status: "proposed"), proposed: true)
        await brain.addMemory(Memory(id: "j", text: "住在杭州", status: "confirmed"), proposed: false)
        let client = makeClient(brain)
        client.start()
        try await waitUntil("listed") { client.state.memories.count == 2 }
        XCTAssertEqual(client.state.sortedMemories.first?.id, "k", "proposed memories come first")
        try client.confirmMemory("k")
        try await waitUntil("confirmed") { client.state.memories["k"]?.isProposed == false }
        try client.deleteMemory("j")
        try await waitUntil("deleted") { client.state.memories["j"] == nil }
        try client.confirmMemory("missing")
        try await waitUntil("rejection surfaces") { client.state.lastError != nil }
        client.stop()
    }

    @MainActor
    func testUnreachableBrainSaysSoAndRetries() async throws {
        let brain = FakeBrain()
        await brain.setRefuseConnections(true)
        let client = makeClient(brain)
        client.start()
        try await waitUntil("offline with a reason") {
            if case .offline = client.state.connection { return true }
            return false
        }
        await brain.setRefuseConnections(false)
        try await waitUntil("reconnects by itself") { client.state.connection == .online }
        client.stop()
        guard case .offline(let reason) = client.state.connection else { return XCTFail() }
        XCTAssertFalse(reason.isEmpty)
    }

    @MainActor
    func testRejectedTokenStopsRetryingAndAsksToPair() async throws {
        let brain = FakeBrain()
        await brain.setRejectToken(true)
        let client = makeClient(brain)
        client.start()
        try await waitUntil("unauthorized") { client.state.connection == .unauthorized }
        let attempts = await brain.accepted
        try await Task.sleep(for: .milliseconds(200))
        let later = await brain.accepted
        XCTAssertEqual(attempts, 1)
        XCTAssertEqual(later, 1, "no retries with a refused token")
        XCTAssertFalse(client.isRunning)
    }
}
