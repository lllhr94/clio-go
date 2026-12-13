import ClioCore
import XCTest

final class ProtocolTests: XCTestCase {
    func testCommandsEncodeWithTypeAndOmitNil() throws {
        XCTAssertEqual(try ClientCommand.hello(lastSeq: nil).encoded(), #"{"type":"hello"}"#)
        XCTAssertEqual(try ClientCommand.hello(lastSeq: 42).encoded(), #"{"lastSeq":42,"type":"hello"}"#)
        XCTAssertEqual(
            try ClientCommand.send(id: "u1", sessionId: nil, assistantId: "a1", provider: nil, text: "你好").encoded(),
            #"{"assistantId":"a1","id":"u1","text":"你好","type":"send"}"#)
        XCTAssertEqual(
            try ClientCommand.stop(id: "u2", sessionId: "s1").encoded(),
            #"{"id":"u2","sessionId":"s1","type":"stop"}"#)
        XCTAssertEqual(try ClientCommand.sessionsList.encoded(), #"{"type":"sessions.list"}"#)
        XCTAssertEqual(
            try ClientCommand.messagesList(sessionId: "s1", beforeSeq: 9, limit: 50).encoded(),
            #"{"beforeSeq":9,"limit":50,"sessionId":"s1","type":"messages.list"}"#)
        XCTAssertEqual(try ClientCommand.memoryList.encoded(), #"{"type":"memory.list"}"#)
        XCTAssertEqual(
            try ClientCommand.memoryConfirm(id: "c", memoryId: "m").encoded(),
            #"{"id":"c","memoryId":"m","type":"memory.confirm"}"#)
        XCTAssertEqual(
            try ClientCommand.memoryUpdate(id: "c", memoryId: "m", text: "t").encoded(),
            #"{"id":"c","memoryId":"m","text":"t","type":"memory.update"}"#)
        XCTAssertEqual(
            try ClientCommand.memoryDelete(id: "c", memoryId: "m").encoded(),
            #"{"id":"c","memoryId":"m","type":"memory.delete"}"#)
    }

    func testDecodeHandshakeReceiptSnapshotDelta() throws {
        XCTAssertEqual(
            try ServerMessage.decode(#"{"type":"welcome","nodeId":"n","epoch":3,"role":"standby","seq":120}"#),
            .welcome(Welcome(nodeId: "n", epoch: 3, role: .standby, seq: 120)))
        XCTAssertEqual(try ServerMessage.decode(#"{"type":"ready","seq":120}"#), .ready(seq: 120))
        XCTAssertEqual(
            try ServerMessage.decode(#"{"type":"receipt","id":"u1","status":"rejected","reason":"session_busy"}"#),
            .receipt(Receipt(id: "u1", status: .rejected, reason: "session_busy")))
        XCTAssertEqual(
            try ServerMessage.decode(#"{"type":"receipt","id":"u1","status":"accepted","sessionId":"s","messageId":"m","seq":7}"#),
            .receipt(Receipt(id: "u1", status: .accepted, sessionId: "s", messageId: "m", seq: 7)))
        XCTAssertEqual(
            try ServerMessage.decode(#"{"type":"snapshot","messageId":"m","text":""}"#),
            .snapshot(Snapshot(messageId: "m", text: "")))
        XCTAssertEqual(
            try ServerMessage.decode(#"{"type":"delta","messageId":"m","offset":4,"text":"字"}"#),
            .delta(Delta(messageId: "m", offset: 4, text: "字")))
        XCTAssertEqual(try ServerMessage.decode(#"{"type":"error","code":"cursor_ahead"}"#), .error(code: "cursor_ahead"))
        XCTAssertEqual(Receipt(id: "x", status: .rejected, reason: "session_busy").plainReason, "上一条还没答完，等它答完再发")
    }

    func testDecodeRejectsBrokenFramesAndIgnoresUnknownTypes() {
        XCTAssertThrowsError(try ServerMessage.decode("not json"))
        XCTAssertThrowsError(try ServerMessage.decode("[1,2]"))
        XCTAssertThrowsError(try ServerMessage.decode(#"{"type":"welcome","nodeId":"n","role":"primary","seq":1}"#)) {
            XCTAssertEqual($0 as? ProtocolError, .missingField(type: "welcome", field: "epoch"))
        }
        XCTAssertThrowsError(try ServerMessage.decode(#"{"type":"receipt","id":"x","status":"maybe"}"#))
        XCTAssertThrowsError(try ServerMessage.decode(#"{"type":"delta","messageId":"m","offset":-1,"text":""}"#))
        XCTAssertEqual(try ServerMessage.decode(#"{"type":"approval.requested","x":1}"#), .unknown("approval.requested"))
    }

    func testEventKinds() throws {
        func kind(_ json: String) throws -> EventKind {
            guard case .event(let e) = try ServerMessage.decode(json) else { throw ProtocolError.notJSONObject }
            return e.decoded
        }
        XCTAssertEqual(
            try kind(#"{"type":"event","seq":5,"at":1,"kind":"message.created","message":{"id":"m","sessionId":"s","role":"user","status":"completed","text":"hi","createdAt":1,"finishedAt":1,"reason":null}}"#),
            .messageCreated(Message(id: "m", sessionId: "s", role: .user, text: "hi", status: .completed, seq: 5)))
        XCTAssertEqual(
            try kind(#"{"type":"event","seq":6,"at":1,"kind":"message.created","message":{"id":"r","sessionId":"s","role":"assistant","status":"generating","text":"","createdAt":1,"finishedAt":null,"reason":null}}"#),
            .messageCreated(Message(id: "r", sessionId: "s", role: .assistant, text: "", status: .generating, seq: 6)))
        XCTAssertEqual(
            try kind(#"{"type":"event","seq":7,"at":1,"kind":"message.completed","sessionId":"s","messageId":"r","text":"done"}"#),
            .messageCompleted(sessionId: "s", messageId: "r", text: "done"))
        XCTAssertEqual(
            try kind(#"{"type":"event","seq":8,"at":1,"kind":"message.failed","sessionId":"s","messageId":"r","text":"半","reason":"重启中断"}"#),
            .messageFailed(sessionId: "s", messageId: "r", text: "半", reason: "重启中断"))
        XCTAssertEqual(
            try kind(#"{"type":"event","seq":9,"at":1,"kind":"turn.stopped","sessionId":"s","messageId":"r","text":"一半"}"#),
            .turnStopped(sessionId: "s", messageId: "r", text: "一半"))
        XCTAssertEqual(
            try kind(#"{"type":"event","seq":10,"at":1,"kind":"memory.proposed","memoryId":"k","assistantId":"a","status":"proposed"}"#),
            .memoryProposed(memoryId: "k", assistantId: "a"))
        XCTAssertEqual(
            try kind(#"{"type":"event","seq":11,"at":1,"kind":"memory.changed","memoryId":"k","assistantId":"a","status":"confirmed","action":"deleted"}"#),
            .memoryChanged(memoryId: "k", assistantId: "a", status: "confirmed", action: "deleted"))
        XCTAssertEqual(
            try kind(#"{"type":"event","seq":12,"at":1,"kind":"session.created","session":{"id":"s","assistantId":"a","createdAt":1,"updatedAt":2}}"#),
            .sessionCreated(Session(id: "s", assistantId: "a", createdAt: 1, updatedAt: 2)))
        XCTAssertEqual(try kind(#"{"type":"event","seq":13,"at":1,"kind":"message.created","sessionId":"s"}"#),
                       .other("message.created"))
        XCTAssertEqual(try kind(#"{"type":"event","seq":14,"at":1,"kind":"approval.requested"}"#), .other("approval.requested"))
    }

    func testListFrames() throws {
        XCTAssertEqual(
            try ServerMessage.decode(#"{"type":"messages.list","sessionId":"s","messages":[{"id":"m","sessionId":"s","role":"assistant","status":"completed","text":"x","createdAt":1,"finishedAt":2,"reason":null,"seq":3},{"id":"bad"}],"nextBeforeSeq":3}"#),
            .messagesList(MessagePage(sessionId: "s",
                                      messages: [Message(id: "m", sessionId: "s", role: .assistant, text: "x", status: .completed, seq: 3)],
                                      nextBeforeSeq: 3)))
        XCTAssertEqual(
            try ServerMessage.decode(#"{"type":"sessions.list","sessions":[{"id":"s","assistantId":"default","createdAt":1,"updatedAt":5}]}"#),
            .sessionsList([Session(id: "s", assistantId: "default", createdAt: 1, updatedAt: 5)]))
        XCTAssertEqual(
            try ServerMessage.decode(#"{"type":"memory.list","memories":[{"id":"k","assistantId":"a","text":"喜欢茶","status":"proposed","sourceMessageId":"m","createdAt":1,"updatedAt":2}]}"#),
            .memoryList([Memory(id: "k", text: "喜欢茶", status: "proposed", assistantId: "a", sourceMessageId: "m", updatedAt: 2)]))
    }
}

final class StreamTextTests: XCTestCase {
    func testOnlyMatchingOffsetsApply() {
        XCTAssertEqual(StreamText.merge(current: "", offset: 0, fragment: "你好"), "你好")
        XCTAssertEqual(StreamText.merge(current: "你好", offset: 2, fragment: "，世界"), "你好，世界")
        XCTAssertNil(StreamText.merge(current: "你好，世界", offset: 0, fragment: "你好"), "overlap means we are out of step")
        XCTAssertNil(StreamText.merge(current: "ab", offset: 5, fragment: "x"), "gap")
    }

    func testOffsetsAreUTF16() {
        // An emoji is two UTF-16 units.
        XCTAssertEqual(StreamText.merge(current: "😀", offset: 2, fragment: "!"), "😀!")
        XCTAssertNil(StreamText.merge(current: "😀", offset: 1, fragment: "!"))
    }
}

final class PairingTests: XCTestCase {
    let good = #"{"v":1,"controlURL":"https://hs.example","authKey":"k","brain":"clio-brain:7420","code":"123456"}"#

    func testParsesPayload() throws {
        let p = try PairingPayload.parse(good)
        XCTAssertEqual(p.brain, "clio-brain:7420")
        XCTAssertEqual(BrainAddress(p.brain)?.webSocketURL.absoluteString, "ws://clio-brain:7420/ws")
        XCTAssertEqual(BrainAddress(p.brain)?.pairURL.absoluteString, "http://clio-brain:7420/pair")
    }

    func testRejectsBadPayloads() {
        XCTAssertThrowsError(try PairingPayload.parse("https://not-a-payload")) {
            XCTAssertEqual($0 as? PairingPayload.Invalid, .notJSON)
        }
        XCTAssertThrowsError(try PairingPayload.parse(good.replacingOccurrences(of: #""v":1"#, with: #""v":2"#))) {
            XCTAssertEqual($0 as? PairingPayload.Invalid, .unsupportedVersion(2))
        }
        XCTAssertThrowsError(try PairingPayload.parse(good.replacingOccurrences(of: "https://hs.example", with: "ftp://x"))) {
            XCTAssertEqual($0 as? PairingPayload.Invalid, .badControlURL)
        }
        XCTAssertThrowsError(try PairingPayload.parse(good.replacingOccurrences(of: "clio-brain:7420", with: "clio-brain"))) {
            XCTAssertEqual($0 as? PairingPayload.Invalid, .badBrainAddress)
        }
        XCTAssertThrowsError(try PairingPayload.parse(good.replacingOccurrences(of: #""code":"123456""#, with: #""code":"""#))) {
            XCTAssertEqual($0 as? PairingPayload.Invalid, .emptyField("code"))
        }
    }

    func testBrainAddress() {
        XCTAssertEqual(BrainAddress("100.64.0.7:7420")?.host, "100.64.0.7")
        XCTAssertEqual(BrainAddress("[fd7a:115c::1]:7420")?.description, "[fd7a:115c::1]:7420")
        XCTAssertNil(BrainAddress("host:0"))
        XCTAssertNil(BrainAddress("host:99999"))
        XCTAssertNil(BrainAddress("ho st:7420"))
        XCTAssertNil(BrainAddress("host/path:7420"))
    }

    func testInMemorySecureStore() throws {
        let s = InMemorySecureStore()
        XCTAssertNil(try s.deviceCredential())
        try s.saveDeviceCredential(DeviceCredential(deviceId: "d", deviceToken: "t"))
        XCTAssertEqual(try s.deviceCredential()?.deviceToken, "t")
        try s.deleteDeviceCredential()
        XCTAssertNil(try s.deviceCredential())
        try s.saveTailscaleStateKey(Data([1, 2]))
        XCTAssertEqual(try s.tailscaleStateKey(), Data([1, 2]))
        try s.deleteTailscaleStateKey()
        XCTAssertNil(try s.tailscaleStateKey())
    }
}
