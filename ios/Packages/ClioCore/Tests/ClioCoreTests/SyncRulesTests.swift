import ClioCore
import XCTest

final class SyncRulesTests: XCTestCase {
    func w(epoch: Int64, role: NodeRole = .primary, seq: Int64, node: String = "n") -> Welcome {
        Welcome(nodeId: node, epoch: epoch, role: role, seq: seq)
    }

    func testHelloCarriesTheCursor() {
        XCTAssertEqual(SyncRules.hello(for: SyncMarkers()), .hello(lastSeq: nil))
        XCTAssertEqual(SyncRules.hello(for: SyncMarkers(maxEpoch: 2, lastSeq: 70, nodeId: "n")), .hello(lastSeq: 70))
    }

    func testFirstConnectionAdoptsTheNode() {
        let d = SyncRules.onWelcome(w(epoch: 1, seq: 40), markers: SyncMarkers(), sentLastSeq: nil)
        XCTAssertEqual(d.access, .writable)
        XCTAssertFalse(d.reconnectFresh, "no cursor was sent, so the replay is already complete")
        XCTAssertFalse(d.ignoreData)
        XCTAssertEqual(d.markers, SyncMarkers(maxEpoch: 1, lastSeq: nil, nodeId: "n"))
    }

    func testPairedNodeReplaysFromZero() {
        // Pairing seeds epoch and node without a cursor.
        let m = SyncMarkers(maxEpoch: 5, lastSeq: nil, nodeId: "n")
        let d = SyncRules.onWelcome(w(epoch: 5, seq: 12), markers: m, sentLastSeq: nil)
        XCTAssertFalse(d.dropCache)
        XCTAssertFalse(d.reconnectFresh)
        XCTAssertEqual(d.markers, m)
    }

    func testSameNodeAndEpochKeepsTheCursor() {
        let m = SyncMarkers(maxEpoch: 2, lastSeq: 70, nodeId: "n")
        let d = SyncRules.onWelcome(w(epoch: 2, seq: 90), markers: m, sentLastSeq: 70)
        XCTAssertFalse(d.dropCache)
        XCTAssertFalse(d.reconnectFresh)
        XCTAssertEqual(d.markers, m)
    }

    func testNewerEpochDropsCacheAndReconnectsWithoutCursor() {
        let d = SyncRules.onWelcome(w(epoch: 3, seq: 5), markers: SyncMarkers(maxEpoch: 2, lastSeq: 70, nodeId: "n"),
                                    sentLastSeq: 70)
        XCTAssertTrue(d.dropCache)
        XCTAssertTrue(d.reconnectFresh)
        XCTAssertEqual(d.markers, SyncMarkers(maxEpoch: 3, lastSeq: nil, nodeId: "n"))
        XCTAssertEqual(d.access, .writable)
    }

    func testAnotherNodeDropsCache() {
        let d = SyncRules.onWelcome(w(epoch: 2, seq: 5, node: "b"), markers: SyncMarkers(maxEpoch: 2, lastSeq: 70, nodeId: "a"),
                                    sentLastSeq: 70)
        XCTAssertTrue(d.dropCache)
        XCTAssertTrue(d.reconnectFresh)
        XCTAssertEqual(d.markers.nodeId, "b")
    }

    func testOlderEpochIsStaleAndLeavesMarkers() {
        let m = SyncMarkers(maxEpoch: 4, lastSeq: 70, nodeId: "new")
        let d = SyncRules.onWelcome(w(epoch: 3, seq: 500), markers: m, sentLastSeq: 70)
        XCTAssertEqual(d.access, .stale(nodeEpoch: 3, knownEpoch: 4))
        XCTAssertFalse(d.access.canWrite)
        XCTAssertTrue(d.ignoreData)
        XCTAssertFalse(d.dropCache)
        XCTAssertFalse(d.reconnectFresh)
        XCTAssertEqual(d.markers, m)
    }

    func testStandbyIsReadOnly() {
        let d = SyncRules.onWelcome(w(epoch: 2, role: .standby, seq: 9), markers: SyncMarkers(maxEpoch: 2, lastSeq: 9, nodeId: "n"),
                                    sentLastSeq: 9)
        XCTAssertEqual(d.access, .readOnlyNotPrimary(.standby))
        XCTAssertFalse(d.access.canWrite)
    }

    func testCursorAheadOfTheNodeStartsOver() {
        let d = SyncRules.onWelcome(w(epoch: 2, seq: 10), markers: SyncMarkers(maxEpoch: 2, lastSeq: 70, nodeId: "n"),
                                    sentLastSeq: 70)
        XCTAssertTrue(d.dropCache)
        XCTAssertTrue(d.reconnectFresh)
        XCTAssertNil(d.markers.lastSeq)
    }

    func testEventDedupe() {
        XCTAssertTrue(SyncRules.shouldApply(eventSeq: 1, lastSeq: nil))
        XCTAssertFalse(SyncRules.shouldApply(eventSeq: 7, lastSeq: 7))
        XCTAssertTrue(SyncRules.shouldApply(eventSeq: 9, lastSeq: 7))
    }
}

final class ClientStateTests: XCTestCase {
    func event(_ seq: Int64, _ kind: String, _ fields: [String: JSONValue]) -> Event {
        var o = fields
        o["type"] = "event"
        o["seq"] = .number(Double(seq))
        o["at"] = .number(Double(1000 + seq))
        o["kind"] = .string(kind)
        return Event(seq: seq, kind: kind, body: .object(o))
    }

    func message(_ id: String, session: String = "s", role: String, status: String, text: String = "") -> JSONValue {
        .object(["id": .string(id), "sessionId": .string(session), "role": .string(role), "status": .string(status),
                 "text": .string(text), "createdAt": 1, "finishedAt": .null, "reason": .null])
    }

    func testReplaysAreSkipped() {
        var s = ClientState()
        s.markers = SyncMarkers(maxEpoch: 1, lastSeq: 3)
        let created = event(4, "message.created", ["message": message("m", role: "user", status: "completed", text: "hi")])
        XCTAssertTrue(s.apply(created))
        XCTAssertEqual(s.messages["s"]?.map(\.id), ["m"])
        XCTAssertFalse(s.apply(created), "replayed event is skipped")
        XCTAssertFalse(s.apply(event(2, "message.created", [:])))
        XCTAssertEqual(s.markers.lastSeq, 4)
    }

    func testDeltasSnapshotsAndFinalText() {
        var s = ClientState()
        XCTAssertEqual(s.apply(Delta(messageId: "r", offset: 0, text: "早")), .ignored, "unknown message")
        s.apply(event(1, "message.created", ["message": message("r", role: "assistant", status: "generating")]))
        XCTAssertEqual(s.apply(Delta(messageId: "r", offset: 0, text: "早")), .applied)
        XCTAssertEqual(s.apply(Delta(messageId: "r", offset: 1, text: "上好")), .applied)
        XCTAssertEqual(s.apply(Delta(messageId: "r", offset: 9, text: "lost")), .mismatch)
        XCTAssertEqual(s.messages["s"]?.first?.text, "早上好")
        s.apply(Snapshot(messageId: "r", text: "早上好，今天"))
        XCTAssertEqual(s.messages["s"]?.first?.text, "早上好，今天")
        s.apply(event(2, "message.completed", ["sessionId": "s", "messageId": "r", "text": "早上好呀"]))
        XCTAssertEqual(s.messages["s"]?.first?.text, "早上好呀", "the final event's text wins")
        XCTAssertEqual(s.messages["s"]?.first?.status, .completed)
        XCTAssertEqual(s.apply(Delta(messageId: "r", offset: 4, text: "!")), .ignored, "late delta after completion")
    }

    func testSessionTitleWorkingStateAndOrder() {
        var s = ClientState()
        s.apply(event(1, "session.created", ["session": .object(["id": "s", "assistantId": "a", "createdAt": 5, "updatedAt": 5])]))
        XCTAssertEqual(s.sessions["s"]?.title, "")
        s.apply(event(2, "message.created", ["message": message("u", role: "user", status: "completed", text: "帮我写一封给房东的邮件，说明下个月要晚几天交房租的事情")]))
        XCTAssertEqual(s.sessions["s"]?.title, "帮我写一封给房东的邮件，说明下个月要晚几天交房租…")
        s.apply(event(3, "message.created", ["message": message("r", role: "assistant", status: "generating")]))
        XCTAssertEqual(s.sessions["s"]?.isInProgress, true)
        XCTAssertEqual(s.sessions["s"]?.updatedAt, 1003, "events keep the session's time current")
        s.apply(event(4, "turn.stopped", ["sessionId": "s", "messageId": "r", "text": "好的"]))
        XCTAssertEqual(s.messages["s"]?.last?.status, .stopped)
        XCTAssertEqual(s.messages["s"]?.last?.text, "好的")
        XCTAssertEqual(s.sessions["s"]?.isInProgress, false)

        // A later list keeps the local title.
        s.replaceSessions([Session(id: "s", assistantId: "a", createdAt: 5, updatedAt: 2000)])
        XCTAssertEqual(s.sessions["s"]?.title, "帮我写一封给房东的邮件，说明下个月要晚几天交房租…")
        XCTAssertEqual(s.sessions["s"]?.updatedAt, 2000)
    }

    func testMemoryEventsUpdateKnownMemories() {
        var s = ClientState()
        s.replaceMemories([Memory(id: "k", text: "喜欢茶", status: "proposed"), Memory(id: "j", text: "住杭州", status: "confirmed")])
        s.apply(event(1, "memory.changed", ["memoryId": "k", "assistantId": "a", "status": "confirmed", "action": "confirmed"]))
        XCTAssertEqual(s.memories["k"]?.isProposed, false)
        s.apply(event(2, "memory.changed", ["memoryId": "j", "assistantId": "a", "status": "confirmed", "action": "deleted"]))
        XCTAssertNil(s.memories["j"])
        XCTAssertTrue(ClientState.touchesMemories(event(3, "memory.proposed", [:])))
    }

    func testReceiptsMoveOutboxStates() {
        var s = ClientState()
        s.markers.lastSeq = 4
        s.outbox = [
            OutgoingMessage(id: "a", sessionId: nil, assistantId: nil, text: "1", state: .sending, createdAt: Date()),
            OutgoingMessage(id: "b", sessionId: nil, assistantId: nil, text: "2", state: .sending, createdAt: Date()),
            OutgoingMessage(id: "c", sessionId: nil, assistantId: nil, text: "3", state: .sending, createdAt: Date()),
            OutgoingMessage(id: "d", sessionId: "s", assistantId: nil, text: "4", state: .sending, createdAt: Date()),
        ]
        s.applySendReceipt(Receipt(id: "a", status: .accepted, sessionId: "s9", messageId: "m", seq: 6))
        s.applySendReceipt(Receipt(id: "b", status: .rejected, reason: "session_busy"))
        s.applySendReceipt(Receipt(id: "d", status: .duplicate, sessionId: "s", messageId: "m2", seq: 3))
        s.markSendingUndelivered()
        XCTAssertEqual(s.outbox.map(\.id), ["a", "b", "c"], "d's events are already applied")
        XCTAssertEqual(s.outbox.map(\.state), [.delivered, .rejected(reason: "上一条还没答完，等它答完再发"), .undelivered])
        XCTAssertEqual(s.outbox.first?.sessionId, "s9")
        XCTAssertEqual(s.sentSessionIds["a"], "s9")

        // Once the committed events arrive, the delivered entry goes.
        s.apply(event(5, "session.created", ["session": .object(["id": "s9", "assistantId": "a", "createdAt": 1, "updatedAt": 1])]))
        XCTAssertEqual(s.outbox.count, 3)
        s.apply(event(6, "message.created", ["message": message("m", session: "s9", role: "user", status: "completed", text: "1")]))
        XCTAssertEqual(s.outbox.map(\.id), ["b", "c"])
    }

    func testMessagePagesTrackOlderHistory() {
        var s = ClientState()
        let m = { (id: String, seq: Int64) in Message(id: id, sessionId: "s", role: .user, text: id, status: .completed, seq: seq) }
        s.mergeMessages(MessagePage(sessionId: "s", messages: [m("c", 30), m("d", 40)], nextBeforeSeq: 30))
        XCTAssertEqual(s.olderMessages["s"], 30)
        s.mergeMessages(MessagePage(sessionId: "s", messages: [m("a", 10), m("b", 20)], nextBeforeSeq: nil))
        XCTAssertNil(s.olderMessages["s"])
        XCTAssertEqual(s.messages["s"]?.map(\.id), ["a", "b", "c", "d"])
    }
}
