import ClioCore
import XCTest

/// Wire format of the model-settings frames.
final class ModelProtocolTests: XCTestCase {
    let key = "sk-0123456789abcdefWXYZ"

    func testModelCommandsEncode() throws {
        XCTAssertEqual(try ClientCommand.modelsList.encoded(), #"{"type":"models.list"}"#)
        XCTAssertEqual(
            try ClientCommand.modelsSetKey(id: "k1", provider: .deepseek, apiKey: SecretText(key)).encoded(),
            #"{"apiKey":"sk-0123456789abcdefWXYZ","id":"k1","provider":"deepseek","type":"models.setKey"}"#)
        XCTAssertEqual(
            try ClientCommand.modelsRemoveKey(id: "k2", provider: .deepseek).encoded(),
            #"{"id":"k2","provider":"deepseek","type":"models.removeKey"}"#)
        XCTAssertEqual(
            try ClientCommand.modelsSetDefault(id: "d1", assistantId: nil, provider: .codex, model: "gpt-5.5").encoded(),
            #"{"id":"d1","model":"gpt-5.5","provider":"codex","type":"models.setDefault"}"#)
        XCTAssertEqual(
            try ClientCommand.modelsSetDefault(id: "d2", assistantId: "nas", provider: .deepseek, model: "deepseek-pro").encoded(),
            #"{"assistantId":"nas","id":"d2","model":"deepseek-pro","provider":"deepseek","type":"models.setDefault"}"#)
        XCTAssertEqual(try ClientCommand.codexLoginStart(id: "l1").encoded(), #"{"id":"l1","type":"models.codex.login.start"}"#)
        XCTAssertEqual(try ClientCommand.codexLoginCancel(id: "l2").encoded(), #"{"id":"l2","type":"models.codex.login.cancel"}"#)
        XCTAssertEqual(try ClientCommand.codexLogout(id: "l3").encoded(), #"{"id":"l3","type":"models.codex.logout"}"#)
        XCTAssertEqual(
            try ClientCommand.send(id: "u", sessionId: nil, assistantId: nil, provider: .codex, text: "hi").encoded(),
            #"{"id":"u","provider":"codex","text":"hi","type":"send"}"#)
        XCTAssertEqual(ClientCommand.codexLogout(id: "l3").id, "l3")
        XCTAssertNil(ClientCommand.modelsList.id)
    }

    func testSecretNeverPrints() {
        let cmd = ClientCommand.modelsSetKey(id: "k1", provider: .deepseek, apiKey: SecretText(key))
        var dumped = ""
        dump(cmd, to: &dumped)
        for text in [String(describing: cmd), String(reflecting: cmd), "\(cmd)", dumped,
                     String(describing: SecretText(key)), String(reflecting: SecretText(key))] {
            XCTAssertFalse(text.contains("WXYZ"), "key leaked into: \(text)")
            XCTAssertFalse(text.contains("0123456789"))
        }
        XCTAssertEqual(SecretText(key).reveal(), key)
    }

    func testDecodeModelsList() throws {
        let json = #"""
        {"type":"models.list","defaults":[{"provider":"deepseek","model":"deepseek-flash"},{"assistantId":"nas","provider":"codex","model":"gpt-5.5"},{"provider":"llama","model":"x"}],
         "providers":[
          {"provider":"deepseek","chatAvailable":true,"models":["deepseek-flash","deepseek-pro"],"key":{"isSet":true,"last4":"WXYZ","setAt":1700000000000,"lastVerification":"valid"}},
          {"provider":"codex","chatAvailable":true,"models":["gpt-5.5"],"login":"signed_in","rateLimits":{"fiveHour":{"usedPercent":37,"resetsAt":1700000360000},"weekly":{"usedPercent":12,"resetsAt":null}}},
          {"provider":"llama","chatAvailable":true,"models":[]}
         ]}
        """#
        guard case .modelsList(let c) = try ServerMessage.decode(json) else { return XCTFail("not models.list") }
        XCTAssertEqual(c.defaults, [
            ModelDefault(provider: .deepseek, model: "deepseek-flash"),
            ModelDefault(assistantId: "nas", provider: .codex, model: "gpt-5.5"),
        ], "unknown providers are skipped")
        XCTAssertEqual(c.globalDefault, ModelDefault(provider: .deepseek, model: "deepseek-flash"))
        XCTAssertEqual(c.effectiveDefault(assistantId: "nas")?.provider, .codex)
        XCTAssertEqual(c.effectiveDefault()?.provider, .deepseek, "default assistant falls back to the global default")
        XCTAssertEqual(c.deepseek, DeepSeekStatus(models: ["deepseek-flash", "deepseek-pro"],
                                                  key: ModelKeyStatus(isSet: true, last4: "WXYZ", setAt: 1_700_000_000_000,
                                                                      lastVerification: "valid")))
        XCTAssertEqual(c.codex, CodexStatus(login: .signedIn, models: ["gpt-5.5"],
                                            fiveHour: QuotaWindow(usedPercent: 37, resetsAt: 1_700_000_360_000),
                                            weekly: QuotaWindow(usedPercent: 12, resetsAt: nil)))
        XCTAssertEqual(c.models(for: .codex), ["gpt-5.5"])
        XCTAssertFalse(c.deepseek!.key.isFallback)
    }

    func testDecodeSignedOutAndFallbackKey() throws {
        let json = #"""
        {"type":"models.list","defaults":[],"providers":[
          {"provider":"deepseek","chatAvailable":true,"models":["deepseek-flash"],"key":{"isSet":true,"last4":"abcd","setAt":null,"lastVerification":null}},
          {"provider":"codex","chatAvailable":true,"models":["gpt-5.5"],"login":"unavailable"}]}
        """#
        guard case .modelsList(let c) = try ServerMessage.decode(json) else { return XCTFail("not models.list") }
        XCTAssertTrue(c.deepseek!.key.isFallback)
        XCTAssertNil(c.deepseek!.key.lastVerification)
        XCTAssertEqual(c.codex?.login, .unavailable)
        XCTAssertFalse(c.codex!.hasQuota, "no quota until a ChatGPT reply")
        XCTAssertNil(c.globalDefault)
    }

    func testDecodeCodexLoginPushes() throws {
        XCTAssertEqual(
            try ServerMessage.decode(#"{"type":"models.codex.login","loginId":"l1","status":"pending","verificationUrl":"https://auth.openai.com/codex/device","userCode":"ABCD-1234"}"#),
            .codexLogin(CodexLogin(loginId: "l1", status: .pending(verificationUrl: "https://auth.openai.com/codex/device",
                                                                   userCode: "ABCD-1234"))))
        XCTAssertEqual(try ServerMessage.decode(#"{"type":"models.codex.login","loginId":"l1","status":"succeeded"}"#),
                       .codexLogin(CodexLogin(loginId: "l1", status: .succeeded)))
        XCTAssertEqual(try ServerMessage.decode(#"{"type":"models.codex.login","loginId":"l1","status":"cancelled"}"#),
                       .codexLogin(CodexLogin(loginId: "l1", status: .cancelled)))
        XCTAssertEqual(
            try ServerMessage.decode(#"{"type":"models.codex.login","loginId":"l1","status":"failed","reason":"codex_unavailable"}"#),
            .codexLogin(CodexLogin(loginId: "l1", status: .failed(reason: "codex_unavailable"))))
        XCTAssertThrowsError(try ServerMessage.decode(#"{"type":"models.codex.login","loginId":"l1","status":"pending"}"#))
        XCTAssertThrowsError(try ServerMessage.decode(#"{"type":"models.codex.login","loginId":"l1","status":"maybe"}"#))
        XCTAssertThrowsError(try ServerMessage.decode(#"{"type":"models.codex.login","status":"succeeded"}"#))
        XCTAssertEqual(plainWords(forCodexLoginFailure: "codex_unavailable"), "大脑这边的 ChatGPT 登录组件用不了")
        XCTAssertTrue(plainWords(forCodexLoginFailure: "codex_login_failed").contains("再试一次"))
    }

    func testDecodeModelEvents() throws {
        func kind(_ json: String) throws -> EventKind {
            guard case .event(let e) = try ServerMessage.decode(json) else { throw ProtocolError.notJSONObject }
            return e.decoded
        }
        XCTAssertEqual(
            try kind(#"{"type":"event","seq":3,"at":1,"kind":"models.key.changed","provider":"deepseek","key":{"isSet":false,"last4":null,"setAt":null,"lastVerification":null}}"#),
            .modelsKeyChanged(provider: .deepseek, key: ModelKeyStatus(isSet: false)))
        XCTAssertEqual(
            try kind(#"{"type":"event","seq":4,"at":1,"kind":"models.default.changed","selection":{"provider":"codex","model":"gpt-5.5"}}"#),
            .modelsDefaultChanged(ModelDefault(provider: .codex, model: "gpt-5.5")))
        XCTAssertEqual(try kind(#"{"type":"event","seq":5,"at":1,"kind":"models.default.changed","selection":{}}"#),
                       .other("models.default.changed"))
    }

    func testEveryReceiptReasonHasPlainWords() {
        let reasons = [
            "provider_mismatch", "provider_unavailable", "model_not_found", "device_revoked",
            "key_not_supported", "invalid_api_key", "key_rejected", "key_verification_rate_limited",
            "key_verification_unavailable", "codex_unavailable", "codex_login_in_progress",
            "codex_login_not_found", "codex_login_failed",
            "not_primary", "id_conflict", "assistant_not_found", "assistant_mismatch", "session_not_found",
            "session_busy", "no_active_turn", "memory_not_found", "memory_conflict",
        ]
        for r in reasons {
            let words = Receipt(id: "x", status: .rejected, reason: r).plainReason
            XCTAssertFalse(words.contains(r), "\(r) has no plain words")
        }
        XCTAssertEqual(Receipt(id: "x", status: .rejected, reason: "key_rejected").plainReason,
                       "DeepSeek 不认这把密钥，看看是不是复制漏了或者已经作废")
        XCTAssertTrue(ModelCommandOutcome(id: "x", kind: .setKey, succeeded: false, reason: "no_receipt")
            .plainReason.contains("没回话"))
    }
}

/// Model settings against the fake brain.
final class ModelSettingsClientTests: XCTestCase {
    let fast = BrainClientTiming(receiptTimeout: .milliseconds(300), modelReceiptTimeout: .milliseconds(300),
                                 welcomeTimeout: .seconds(2), backoff: [.milliseconds(30)])

    @MainActor
    func makeClient(_ brain: FakeBrain) -> BrainClient {
        BrainClient(transport: FakeTransport(brain: brain), store: MemoryLocalStore(), timing: fast)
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
    func online(_ brain: FakeBrain) async throws -> BrainClient {
        let client = makeClient(brain)
        client.start()
        try await waitUntil("models listed") { client.state.models != nil }
        return client
    }

    @MainActor
    func testModelsListedAfterReady() async throws {
        let client = try await online(FakeBrain())
        XCTAssertEqual(client.state.models?.globalDefault, ModelDefault(provider: .deepseek, model: "deepseek-flash"))
        XCTAssertEqual(client.state.models?.deepseek?.key.isSet, false)
        XCTAssertEqual(client.state.models?.codex?.login, .signedOut)
        client.stop()
    }

    @MainActor
    func testSetKeyVerifiesThenShowsLast4AndKeepsNoSecret() async throws {
        let brain = FakeBrain()
        let client = try await online(brain)
        let secret = "sk-0123456789abcdefWXYZ"

        try client.setDeepSeekKey(SecretText("  \(secret)\n"))
        XCTAssertTrue(client.state.isRunning(.setKey), "shows 验证中 until the receipt")
        try await waitUntil("key saved") { client.state.modelOutcomes[.setKey]?.succeeded == true }
        try await waitUntil("event applied") { client.state.models?.deepseek?.key.last4 == "WXYZ" }
        XCTAssertFalse(client.state.isRunning(.setKey))
        let sentKey = await brain.received(type: "models.setKey").first?["apiKey"]?.stringValue
        XCTAssertEqual(sentKey, secret, "sent trimmed")
        XCTAssertFalse(String(reflecting: client.state).contains("0123456789"), "the key is not kept in state")
        client.stop()
    }

    @MainActor
    func testKeyRejectionsKeepOldKeyAndExplain() async throws {
        let brain = FakeBrain()
        let client = try await online(brain)
        for (key, reason) in [("sk-bad-0123456789", "key_rejected"), ("sk-****", "invalid_api_key"),
                              ("sk-busy-0123456789", "key_verification_rate_limited"),
                              ("sk-down-0123456789", "key_verification_unavailable")] {
            try client.setDeepSeekKey(SecretText(key))
            try await waitUntil("\(reason) receipt") { client.state.modelOutcomes[.setKey] != nil }
            let outcome = client.state.modelOutcomes[.setKey]!
            XCTAssertFalse(outcome.succeeded)
            XCTAssertEqual(outcome.reason, reason)
            XCTAssertFalse(outcome.plainReason.contains(reason))
        }
        XCTAssertEqual(client.state.models?.deepseek?.key.isSet, false)
        XCTAssertThrowsError(try client.setDeepSeekKey(SecretText("   "))) {
            XCTAssertEqual($0 as? SendRefusal, .emptyText)
        }
        client.stop()
    }

    @MainActor
    func testNoReceiptExpiresAndOfflineRefuses() async throws {
        let brain = FakeBrain()
        let client = try await online(brain)
        await brain.setMuteReplies(true)
        try client.removeDeepSeekKey()
        try await waitUntil("expired") { client.state.modelOutcomes[.removeKey] != nil }
        XCTAssertEqual(client.state.modelOutcomes[.removeKey]?.reason, "no_receipt")
        XCTAssertTrue(client.state.modelCommands.isEmpty)
        client.stop()
        XCTAssertThrowsError(try client.logoutCodex()) { XCTAssertEqual($0 as? SendRefusal, .notConnected) }
    }

    @MainActor
    func testRemoveKeyAndSetDefaultFollowEvents() async throws {
        let brain = FakeBrain()
        await brain.setFallbackKey()
        let client = try await online(brain)
        XCTAssertEqual(client.state.models?.deepseek?.key.isFallback, true)

        try client.setDefaultModel(provider: .codex, model: "gpt-5.5")
        try await waitUntil("default changed") { client.state.models?.globalDefault?.provider == .codex }
        XCTAssertEqual(client.state.models?.globalDefault?.model, "gpt-5.5")

        try client.setDefaultModel(provider: .codex, model: "gpt-0")
        try await waitUntil("rejected") { client.state.modelOutcomes[.setDefault] != nil }
        XCTAssertEqual(client.state.modelOutcomes[.setDefault]?.reason, "model_not_found")
        XCTAssertEqual(client.state.models?.globalDefault?.model, "gpt-5.5")

        try client.setDeepSeekKey(SecretText("sk-0123456789abcdefWXYZ"))
        try await waitUntil("set") { client.state.models?.deepseek?.key.last4 == "WXYZ" }
        try client.removeDeepSeekKey()
        try await waitUntil("back to fallback") { client.state.models?.deepseek?.key.isFallback == true }
        client.stop()
    }

    @MainActor
    func testCodexLoginPendingSucceedsAndShowsQuota() async throws {
        let brain = FakeBrain()
        let client = try await online(brain)
        let id = try client.startCodexLogin()
        try await waitUntil("code shown") { client.state.codexLogin?.isPending == true }
        XCTAssertEqual(client.state.codexLogin, CodexLogin(
            loginId: id, status: .pending(verificationUrl: "https://auth.openai.com/codex/device", userCode: "ABCD-1234")))
        try await waitUntil("start receipt") { client.state.modelOutcomes[.loginStart]?.succeeded == true }

        await brain.setRateLimits(.object(["fiveHour": .object(["usedPercent": 40, "resetsAt": 1_700_000_360_000])]))
        await brain.finishLogin()
        try await waitUntil("signed in") {
            client.state.codexLogin?.status == .succeeded && client.state.models?.codex?.fiveHour != nil
        }
        XCTAssertEqual(client.state.models?.codex?.login, .signedIn)
        XCTAssertNil(client.state.models?.codex?.weekly)
        client.clearModelOutcome(.loginStart)
        XCTAssertNil(client.state.codexLogin)

        try client.logoutCodex()
        try await waitUntil("signed out") { client.state.models?.codex?.login == .signedOut }
        XCTAssertNil(client.state.models?.codex?.fiveHour)
        client.stop()
    }

    @MainActor
    func testCodexLoginFailureCancelAndBusy() async throws {
        let brain = FakeBrain()
        let client = try await online(brain)
        try client.startCodexLogin()
        try await waitUntil("pending") { client.state.codexLogin?.isPending == true }
        try client.startCodexLogin()
        try await waitUntil("busy") { client.state.modelOutcomes[.loginStart]?.reason == "codex_login_in_progress" }

        try client.cancelCodexLogin()
        try await waitUntil("cancelled") { client.state.codexLogin == nil && !client.state.isRunning(.loginCancel) }
        try client.cancelCodexLogin()
        try await waitUntil("nothing to cancel") { client.state.modelOutcomes[.loginCancel]?.reason == "codex_login_not_found" }

        try client.startCodexLogin()
        try await waitUntil("pending again") { client.state.codexLogin?.isPending == true }
        await brain.finishLogin(success: false)
        try await waitUntil("failed") { client.state.codexLogin?.status == .failed(reason: "codex_login_failed") }
        XCTAssertEqual(client.state.models?.codex?.login, .signedOut)
        client.stop()
    }

    @MainActor
    func testPendingLoginComesBackAfterReconnect() async throws {
        let brain = FakeBrain()
        let client = try await online(brain)
        try client.startCodexLogin()
        try await waitUntil("pending") { client.state.codexLogin?.isPending == true }
        await brain.dropAll()
        try await waitUntil("offline") { client.state.connection != .online }
        try await waitUntil("back online") { client.state.connection == .online }
        XCTAssertEqual(client.state.codexLogin?.isPending, true, "the code stays on screen across a reconnect")
        await brain.finishLogin()
        try await waitUntil("signed in after reconnect") { client.state.models?.codex?.login == .signedIn }
        client.stop()
    }

    @MainActor
    func testSignedInWhileAwayTurnsPendingIntoSuccess() {
        var s = ClientState()
        s.apply(CodexLogin(loginId: "l", status: .pending(verificationUrl: "u", userCode: "C")))
        s.replaceModels(ModelCatalog(codex: CodexStatus(login: .signedIn, models: [])))
        XCTAssertEqual(s.codexLogin?.status, .succeeded)
    }

    @MainActor
    func testNewConversationCarriesProviderButContinuingDoesNot() async throws {
        let brain = FakeBrain()
        let client = try await online(brain)
        let id = try client.send(text: "用 GPT 回答", sessionId: nil, provider: .codex)
        try await waitUntil("session created") { client.state.sentSessionIds[id] != nil }
        let sid = client.state.sentSessionIds[id]!
        let firstProvider = await brain.sessionProvider(sid)
        let firstSends = await brain.sends()
        XCTAssertEqual(firstProvider, "codex")
        XCTAssertEqual(firstSends.first?["provider"]?.stringValue, "codex")

        try client.send(text: "继续", sessionId: sid, provider: .deepseek)
        try await waitUntil("second send") { await brain.sends().count == 2 }
        let second = await brain.sends().last
        XCTAssertNil(second?["provider"], "an existing conversation keeps its provider")

        let plain = try client.send(text: "默认", sessionId: nil)
        try await waitUntil("default session") { client.state.sentSessionIds[plain] != nil }
        let third = await brain.sends().last
        let thirdProvider = await brain.sessionProvider(client.state.sentSessionIds[plain]!)
        XCTAssertNil(third?["provider"])
        XCTAssertEqual(thirdProvider, "deepseek")
        client.stop()
    }

    func testOutboxDecodesWithoutProvider() throws {
        let old = #"{"id":"u","sessionId":null,"text":"t","state":{"undelivered":{}},"createdAt":0}"#
        let o = try JSONDecoder().decode(OutgoingMessage.self, from: Data(old.utf8))
        XCTAssertNil(o.provider)
    }
}
