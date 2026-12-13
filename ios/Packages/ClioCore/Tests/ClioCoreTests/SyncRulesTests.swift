import ClioCore
import XCTest

final class SyncRulesTests: XCTestCase {
    func w(epoch: Int64, role: NodeRole = .primary, seq: Int64) -> Welcome {
        Welcome(nodeId: "n", epoch: epoch, role: role, seq: seq)
    }

    func testFirstConnectionStartsFreshAtBrainSeq() {
        let d = SyncRules.onWelcome(w(epoch: 1, seq: 40), markers: SyncMarkers())
        XCTAssertEqual(d.access, .writable)
        XCTAssertFalse(d.dropCache)
        XCTAssertEqual(d.hello, .hello(lastSeq: nil))
        XCTAssertEqual(d.markers, SyncMarkers(maxEpoch: 1, lastSeq: 40, nodeId: "n"))
    }

    func testSameEpochReplaysFromLastSeq() {
        let d = SyncRules.onWelcome(w(epoch: 2, seq: 90), markers: SyncMarkers(maxEpoch: 2, lastSeq: 70, nodeId: "n"))
        XCTAssertEqual(d.hello, .hello(lastSeq: 70))
        XCTAssertFalse(d.dropCache)
        XCTAssertEqual(d.markers.lastSeq, 70)
    }

    func testNewerEpochDropsCacheAndRestarts() {
        let d = SyncRules.onWelcome(w(epoch: 3, seq: 5), markers: SyncMarkers(maxEpoch: 2, lastSeq: 70))
        XCTAssertTrue(d.dropCache)
        XCTAssertEqual(d.hello, .hello(lastSeq: nil))
        XCTAssertEqual(d.markers, SyncMarkers(maxEpoch: 3, lastSeq: 5, nodeId: "n"))
        XCTAssertEqual(d.access, .writable)
    }

    func testOlderEpochIsStaleAndLeavesMarkers() {
        let m = SyncMarkers(maxEpoch: 4, lastSeq: 70, nodeId: "new")
        let d = SyncRules.onWelcome(w(epoch: 3, seq: 500), markers: m)
        XCTAssertEqual(d.access, .stale(nodeEpoch: 3, knownEpoch: 4))
        XCTAssertFalse(d.access.canWrite)
        XCTAssertNil(d.hello)
        XCTAssertFalse(d.dropCache)
        XCTAssertEqual(d.markers, m)
    }

    func testStandbyIsReadOnly() {
        let d = SyncRules.onWelcome(w(epoch: 2, role: .standby, seq: 9), markers: SyncMarkers(maxEpoch: 2, lastSeq: 9))
        XCTAssertEqual(d.access, .readOnlyNotPrimary(.standby))
        XCTAssertFalse(d.access.canWrite)
    }

    func testHistoryGoingBackwardsDropsCache() {
        let d = SyncRules.onWelcome(w(epoch: 2, seq: 10), markers: SyncMarkers(maxEpoch: 2, lastSeq: 70))
        XCTAssertTrue(d.dropCache)
        XCTAssertEqual(d.hello, .hello(lastSeq: nil))
        XCTAssertEqual(d.markers.lastSeq, 10)
    }

    func testPairedEpochWithoutSeqStartsFresh() {
        // Pairing seeds maxEpoch without a seq.
        let d = SyncRules.onWelcome(w(epoch: 5, seq: 12), markers: SyncMarkers(maxEpoch: 5, lastSeq: nil))
        XCTAssertFalse(d.dropCache)
        XCTAssertEqual(d.hello, .hello(lastSeq: nil))
        XCTAssertEqual(d.markers.lastSeq, 12)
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
        o["type"] = .string("event")
        o["seq"] = .number(Double(seq))
        o["kind"] = .string(kind)
        return Event(seq: seq, kind: kind, body: .object(o))
    }

    func testCreatedEventClearsOutboxAndReplaysAreSkipped() {
        var s = ClientState()
        s.markers = SyncMarkers(maxEpoch: 1, lastSeq: 3)
        s.outbox = [OutgoingMessage(id: "u1", sessionId: "s", assistantId: nil, text: "hi", state: .undelivered, createdAt: Date())]
        let created = event(4, "message.created", [
            "sessionId": .string("s"), "messageId": .string("m"), "role": .string("user"),
            "text": .string("hi"), "clientId": .string("u1"),
        ])
        XCTAssertTrue(s.apply(created))
        XCTAssertTrue(s.outbox.isEmpty, "a created event proves delivery even after the receipt was lost")
        XCTAssertEqual(s.messages["s"]?.map(\.id), ["m"])
        XCTAssertFalse(s.apply(created), "replayed event is skipped")
        XCTAssertFalse(s.apply(event(2, "message.created", [:])))
        XCTAssertEqual(s.markers.lastSeq, 4)
    }

    func testDeltasBeforeAndAfterCreated() {
        var s = ClientState()
        s.apply(Delta(messageId: "r", offset: 0, text: "早"))
        s.apply(event(1, "message.created", [
            "sessionId": .string("s"), "messageId": .string("r"), "role": .string("assistant"),
        ]))
        XCTAssertEqual(s.messages["s"]?.first?.text, "早")
        s.apply(Delta(messageId: "r", offset: 1, text: "上好"))
        s.apply(Delta(messageId: "r", offset: 9, text: "lost"))
        XCTAssertEqual(s.messages["s"]?.first?.text, "早上好")
        s.apply(event(2, "message.completed", [
            "sessionId": .string("s"), "messageId": .string("r"), "text": .string("早上好呀"),
        ]))
        XCTAssertEqual(s.messages["s"]?.first?.text, "早上好呀")
        XCTAssertEqual(s.messages["s"]?.first?.status, .completed)
    }

    func testTurnStoppedStopsStreaming() {
        var s = ClientState()
        s.sessions["s"] = Session(id: "s", title: "t", updatedAt: 0, state: "working")
        s.apply(event(1, "message.created", ["sessionId": .string("s"), "messageId": .string("r"), "role": .string("assistant")]))
        s.apply(event(2, "turn.stopped", ["sessionId": .string("s")]))
        XCTAssertEqual(s.messages["s"]?.first?.status, .stopped)
        XCTAssertEqual(s.sessions["s"]?.state, "idle")
    }

    func testReceiptsMoveOutboxStates() {
        var s = ClientState()
        s.outbox = [
            OutgoingMessage(id: "a", sessionId: nil, assistantId: nil, text: "1", state: .sending, createdAt: Date()),
            OutgoingMessage(id: "b", sessionId: nil, assistantId: nil, text: "2", state: .sending, createdAt: Date()),
            OutgoingMessage(id: "c", sessionId: nil, assistantId: nil, text: "3", state: .sending, createdAt: Date()),
        ]
        s.applySendReceipt(Receipt(id: "a", status: .accepted))
        s.applySendReceipt(Receipt(id: "b", status: .rejected, reason: "too long"))
        s.markSendingUndelivered()
        XCTAssertEqual(s.outbox.map(\.state), [.delivered, .rejected(reason: "too long"), .undelivered])
    }
}
