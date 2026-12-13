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
    func online(_ client: BrainClient) async throws {
        client.start()
        try await waitUntil("online") { client.state.connection == .online }
    }

    @MainActor
    func testHelloFirstThenFullReplayAndReady() async throws {
        let brain = FakeBrain()
        await brain.session("s1")
        await brain.createMessage(id: "m1", sessionId: "s1", role: "user", status: "completed", text: "今天几点开会？\n第二行")
        await brain.addMemory(Memory(id: "k", text: "喜欢茶", status: "proposed"), proposed: true)
        let client = makeClient(brain)
        try await online(client)
        try await waitUntil("memory text listed after ready") { client.state.memories["k"]?.text == "喜欢茶" }

        let hellos = await brain.hellos()
        XCTAssertEqual(hellos.count, 1)
        XCTAssertNil(hellos[0]["lastSeq"], "first start replays everything")
        XCTAssertEqual(client.state.access, .writable)
        let brainSeq = await brain.currentSeq()
        XCTAssertEqual(client.state.markers.lastSeq, brainSeq)
        XCTAssertEqual(client.state.messages["s1"]?.map(\.id), ["m1"])
        XCTAssertEqual(client.state.sessions["s1"]?.title, "今天几点开会？", "title comes from the first user message")
        XCTAssertEqual(client.state.sessions["s1"]?.assistantId, "default")
        client.stop()
    }

    @MainActor
    func testSendGetsReceiptAndStreamedReply() async throws {
        let brain = FakeBrain()
        await brain.setAutoReply("好的，我来看看。")
        let client = makeClient(brain)
        try await online(client)

        let id = try client.send(text: "  帮我看下日程 ", sessionId: nil)
        try await waitUntil("reply completed") {
            client.state.messages.values.flatMap { $0 }.contains { $0.role == .assistant && $0.status == .completed }
        }
        let sent = await brain.sends()
        XCTAssertEqual(sent.first?["id"]?.stringValue, id)
        XCTAssertEqual(sent.first?["text"]?.stringValue, "帮我看下日程")
        XCTAssertNil(sent.first?["sessionId"], "a new conversation sends no session id")
        XCTAssertTrue(client.state.outbox.isEmpty)
        XCTAssertEqual(client.state.sentSessionIds[id], "s1", "the receipt names the new session")
        let msgs = client.state.messages["s1"] ?? []
        XCTAssertEqual(msgs.map(\.role), [.user, .assistant])
        XCTAssertEqual(msgs.last?.text, "好的，我来看看。")
        XCTAssertEqual(client.state.sessions["s1"]?.title, "帮我看下日程")
        XCTAssertEqual(client.state.sessions["s1"]?.isInProgress, false)
        client.stop()
    }

    @MainActor
    func testLostReceiptStaysUndeliveredUntilTapThenDeduplicates() async throws {
        let brain = FakeBrain()
        await brain.session("s1")
        let client = makeClient(brain)
        try await online(client)

        // The brain runs the send, but nothing it sends back arrives.
        await brain.setMuteReplies(true)
        let id = try client.send(text: "一", sessionId: "s1")
        XCTAssertEqual(client.state.outbox.first?.state, .sending)
        try await waitUntil("undelivered after the wait") { client.state.outbox.first?.state == .undelivered }

        // Reconnecting replays the message, but without a receipt the phone
        // cannot tell it is ours: it stays undelivered for the user to decide.
        await brain.setMuteReplies(false)
        await brain.dropAll()
        try await waitUntil("replayed") { client.state.messages["s1"]?.count == 1 }
        try await waitUntil("online again") { client.state.connection == .online }
        XCTAssertEqual(client.state.outbox.first?.state, .undelivered)
        var sends = await brain.sends()
        XCTAssertEqual(sends.count, 1, "never resent automatically")

        // The tap resends with the same id; the brain answers duplicate.
        try client.resend(id: id)
        try await waitUntil("duplicate receipt clears it") { client.state.outbox.isEmpty }
        sends = await brain.sends()
        XCTAssertEqual(sends.map { $0["id"]?.stringValue }, [id, id])
        let runs = await brain.executed(id)
        XCTAssertEqual(runs, 1, "the brain ran it once")
        let users = await brain.userMessages(in: "s1")
        XCTAssertEqual(users, 1)
        XCTAssertEqual(client.state.messages["s1"]?.count, 1)
        client.stop()
    }

    @MainActor
    func testUndeliveredIsResentOnlyOnTapWithSameId() async throws {
        let brain = FakeBrain()
        await brain.session("s1")
        let client = makeClient(brain)
        try await online(client)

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
        XCTAssertEqual(client.state.messages["s1"]?.first?.text, "二")
        let after = await brain.sends()
        XCTAssertEqual(after.map { $0["id"]?.stringValue }, [id], "same id on resend")
        client.stop()
    }

    @MainActor
    func testOfflineSendIsRefused() async throws {
        let brain = FakeBrain()
        let client = makeClient(brain)
        try await online(client)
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
        try await online(client)
        await brain.session("s9")
        try await waitUntil("session arrives") { client.state.sessions["s9"] != nil }
        let seen = client.state.markers.lastSeq

        client.stop()
        // While the phone is away the brain keeps going.
        await brain.createMessage(id: "m1", sessionId: "s9", role: "assistant", status: "completed", text: "你不在时做完了")
        await brain.addMemory(Memory(id: "k2", text: "周三开会", status: "proposed"), proposed: true)

        client.start()
        try await waitUntil("replayed") { client.state.messages["s9"]?.first?.text == "你不在时做完了" }
        try await waitUntil("memory listed") { client.state.memories["k2"]?.isProposed == true }
        let hellos = await brain.hellos()
        XCTAssertEqual(hellos.last?["lastSeq"]?.int64Value, seen)
        let brainSeq = await brain.currentSeq()
        XCTAssertEqual(client.state.markers.lastSeq, brainSeq)
        XCTAssertEqual(store.loadMarkers().lastSeq, brainSeq, "markers are saved as events apply")
        client.stop()
    }

    @MainActor
    func testSnapshotRestoresAReplyThatGrewWhileAway() async throws {
        let brain = FakeBrain()
        await brain.session("s1")
        let client = makeClient(brain)
        try await online(client)
        await brain.beginReply(sessionId: "s1", messageId: "r")
        await brain.stream("r", "早上")
        try await waitUntil("streaming") { client.state.messages["s1"]?.first?.text == "早上" }
        XCTAssertEqual(client.state.sessions["s1"]?.isInProgress, true)

        client.stop()
        await brain.stream("r", "好", deliver: false)
        client.start()
        try await waitUntil("snapshot") { client.state.messages["s1"]?.first?.text == "早上好" }
        try await waitUntil("online") { client.state.connection == .online }
        await brain.stream("r", "呀")
        try await waitUntil("deltas continue") { client.state.messages["s1"]?.first?.text == "早上好呀" }
        await brain.finishReply(sessionId: "s1", messageId: "r")
        try await waitUntil("completed") { client.state.messages["s1"]?.first?.status == .completed }
        XCTAssertEqual(client.state.sessions["s1"]?.isInProgress, false)
        client.stop()
    }

    @MainActor
    func testDeltaMismatchReconnectsForSnapshot() async throws {
        let brain = FakeBrain()
        await brain.session("s1")
        let client = makeClient(brain)
        try await online(client)
        await brain.beginReply(sessionId: "s1", messageId: "r")
        await brain.stream("r", "ab")
        try await waitUntil("streaming") { client.state.messages["s1"]?.first?.text == "ab" }
        let cursor = client.state.markers.lastSeq

        // "cd" never arrives, then a delta past the end does.
        await brain.stream("r", "cd", deliver: false)
        await brain.stream("r", "e")
        try await waitUntil("resynced by snapshot") { client.state.messages["s1"]?.first?.text == "abcde" }
        let hellos = await brain.hellos()
        XCTAssertEqual(hellos.count, 2)
        XCTAssertEqual(hellos.last?["lastSeq"]?.int64Value, cursor, "reconnects from the last applied seq")
        client.stop()
    }

    @MainActor
    func testNewEpochDropsCacheAndStaleNodeCannotWrite() async throws {
        let brain = FakeBrain()
        let client = makeClient(brain)
        try await online(client)
        await brain.session("old")
        try await waitUntil("session") { client.state.sessions["old"] != nil }
        client.stop()

        // Switchover: a new primary with a bigger epoch.
        let next = FakeBrain()
        await next.set(epoch: 2, nodeId: "node-b")
        await next.session("new")
        let client2 = makeClient(next, store: MemoryLocalStore(markers: client.state.markers))
        try await online(client2)
        try await waitUntil("new primary's data") { client2.state.sessions["new"] != nil }
        XCTAssertNil(client2.state.sessions["old"])
        XCTAssertEqual(client2.state.markers.maxEpoch, 2)
        XCTAssertEqual(client2.state.markers.nodeId, "node-b")
        XCTAssertTrue(client2.state.canWrite)
        let hellos = await next.hellos()
        XCTAssertEqual(hellos.map { $0["lastSeq"]?.int64Value }, [client.state.markers.lastSeq, nil],
                       "the old cursor means nothing here: reconnect without one")
        client2.stop()

        // The old primary comes back still claiming epoch 1: stale, read only.
        let client3 = makeClient(brain, store: MemoryLocalStore(markers: client2.state.markers))
        try await online(client3)
        XCTAssertEqual(client3.state.access, .stale(nodeEpoch: 1, knownEpoch: 2))
        XCTAssertFalse(client3.state.canWrite)
        XCTAssertNil(client3.state.sessions["old"], "a stale node's events are not applied")
        XCTAssertThrowsError(try client3.send(text: "写", sessionId: nil)) {
            guard case .readOnly(.stale) = $0 as? SendRefusal else { return XCTFail("\($0)") }
        }
        XCTAssertThrowsError(try client3.confirmMemory("k"))
        XCTAssertEqual(client3.state.markers.maxEpoch, 2, "a stale node never lowers the epoch")
        let writes = await brain.sends()
        XCTAssertTrue(writes.isEmpty)
        client3.stop()
    }

    @MainActor
    func testEpochCloseCodeReconnectsAndStartsOver() async throws {
        let brain = FakeBrain()
        await brain.session("s1")
        let client = makeClient(brain)
        try await online(client)
        try await waitUntil("session") { client.state.sessions["s1"] != nil }

        await brain.bumpEpoch()
        try await waitUntil("new epoch") { client.state.markers.maxEpoch == 2 && client.state.connection == .online }
        try await waitUntil("rebuilt") { client.state.sessions["s1"] != nil }
        let hellos = await brain.hellos()
        XCTAssertEqual(hellos.map { $0["lastSeq"]?.int64Value }, [nil, 1, nil])
        client.stop()
    }

    @MainActor
    func testCursorAheadStartsOver() async throws {
        let brain = FakeBrain()
        await brain.session("s1")
        // The phone remembers more history than the node has (restored backup).
        let client = makeClient(brain, store: MemoryLocalStore(markers: SyncMarkers(maxEpoch: 1, lastSeq: 50, nodeId: "node-a")))
        try await online(client)
        try await waitUntil("rebuilt") { client.state.sessions["s1"] != nil }
        XCTAssertEqual(client.state.markers.lastSeq, 1)
        let hellos = await brain.hellos()
        XCTAssertEqual(hellos.map { $0["lastSeq"]?.int64Value }, [50, nil])
        client.stop()
    }

    @MainActor
    func testStandbyIsReadOnly() async throws {
        let brain = FakeBrain()
        await brain.set(role: "standby")
        let client = makeClient(brain)
        try await online(client)
        XCTAssertEqual(client.state.access, .readOnlyNotPrimary(.standby))
        XCTAssertThrowsError(try client.send(text: "x", sessionId: nil))
        XCTAssertThrowsError(try client.stopTurn(sessionId: "s"))
        client.stop()
    }

    @MainActor
    func testStopEndsTheGeneratingReply() async throws {
        let brain = FakeBrain()
        await brain.session("s1")
        let client = makeClient(brain)
        try await online(client)
        await brain.beginReply(sessionId: "s1", messageId: "r")
        await brain.stream("r", "写到一半")
        try await waitUntil("streaming") { client.state.messages["s1"]?.first?.text == "写到一半" }
        try client.stopTurn(sessionId: "s1")
        try await waitUntil("stopped") { client.state.messages["s1"]?.first?.status == .stopped }
        XCTAssertEqual(client.state.messages["s1"]?.first?.text, "写到一半")
        try client.stopTurn(sessionId: "s1")
        try await waitUntil("nothing to stop") { client.state.lastError != nil }
        client.stop()
    }

    @MainActor
    func testMemoryConfirmUpdateDelete() async throws {
        let brain = FakeBrain()
        await brain.addMemory(Memory(id: "k", text: "喜欢茶", status: "proposed"), proposed: true)
        await brain.addMemory(Memory(id: "j", text: "住在杭州", status: "confirmed"), proposed: false)
        let client = makeClient(brain)
        try await online(client)
        try await waitUntil("listed") { client.state.memories.count == 2 }
        XCTAssertEqual(client.state.sortedMemories.first?.id, "k", "proposed memories come first")
        try client.confirmMemory("k")
        try await waitUntil("confirmed") { client.state.memories["k"]?.isProposed == false }
        try client.updateMemory("k", text: "喜欢乌龙茶")
        try await waitUntil("re-listed with new text") { client.state.memories["k"]?.text == "喜欢乌龙茶" }
        try client.deleteMemory("j")
        try await waitUntil("deleted") { client.state.memories["j"] == nil }
        try client.confirmMemory("missing")
        try await waitUntil("rejection surfaces") { client.state.lastError != nil }
        XCTAssertEqual(client.state.lastError, "确认记忆没成功：这条记忆已经不在了")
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
