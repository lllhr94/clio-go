import ClioCore
import SafariServices
import SwiftUI
import UIKit

/// Settings › 模型: the DeepSeek key, the ChatGPT sign-in with its quota, and
/// the default model. Everything is stored on the brain; the key typed here
/// lives only in this view's memory until it is sent, then the field is cleared.
struct ModelSettingsView: View {
    let model: AppModel
    @Environment(\.scenePhase) private var scenePhase
    @State private var keyDraft = ""
    @State private var replacingKey = false
    @State private var localError: String?
    @State private var confirmRemoveKey = false
    @State private var confirmLogout = false
    @State private var loginPage: LoginPage?
    @State private var codeCopied = false
    @State private var choosing: ModelDefault?
    @FocusState private var keyFocused: Bool

    private var state: ClientState { model.state }
    private var catalog: ModelCatalog? { state.models }
    private var client: BrainClient? { model.client }

    var body: some View {
        List {
            if !state.canWrite {
                Text(model.connectionNotice ?? "现在只能看，不能改")
                    .font(.system(size: 14)).foregroundStyle(Color.clioSecondary)
                    .listRowBackground(Color.clioSunk)
            }
            if let localError {
                statusRow(icon: "exclamationmark.circle", text: localError, tone: .warning)
            }
            deepSeekSection
            chatGPTSection
            defaultSection
        }
        .scrollContentBackground(.hidden)
        .background(Color.clioCanvas)
        .navigationTitle("模型")
        .navigationBarTitleDisplayMode(.inline)
        .refreshable { client?.refreshModels() }
        .onAppear {
            client?.refreshModels()
            for kind in ModelCommandKind.allCases where !state.isRunning(kind) { client?.clearModelOutcome(kind) }
        }
        .onDisappear { forgetDraft() }
        .onChange(of: scenePhase) { _, phase in
            if phase != .active { forgetDraft() }
        }
        .onChange(of: state.modelOutcomes[.setKey]) { _, outcome in
            if outcome?.succeeded == true {
                replacingKey = false
                Haptics.light()
            }
        }
        .onChange(of: state.codexLogin) { _, login in
            if login?.status == .succeeded {
                loginPage = nil
                Haptics.light()
            }
        }
        .animation(.snappy(duration: 0.28), value: animationKey)
        .sheet(item: $loginPage) { page in
            SafariView(url: page.url).ignoresSafeArea()
        }
        .confirmationDialog("移除 DeepSeek 密钥", isPresented: $confirmRemoveKey, titleVisibility: .visible) {
            Button("移除", role: .destructive) { act { try client?.removeDeepSeekKey() } }
            Button("取消", role: .cancel) {}
        } message: {
            Text("移除后，没有别的密钥时 DeepSeek 就不能回答了。")
        }
        .confirmationDialog("退出 ChatGPT", isPresented: $confirmLogout, titleVisibility: .visible) {
            Button("退出登录", role: .destructive) { act { try client?.logoutCodex() } }
            Button("取消", role: .cancel) {}
        } message: {
            Text("退出后要用 GPT 得重新登录。")
        }
    }

    /// Changes worth animating between.
    private var animationKey: [String] {
        [
            "\(catalog?.deepseek?.key.isSet ?? false)", "\(replacingKey)",
            "\(state.isRunning(.setKey))", "\(state.modelOutcomes[.setKey]?.id ?? "")",
            "\(String(describing: catalog?.codex?.login))", "\(state.codexLogin?.loginId ?? "")",
            "\(state.codexLogin?.isPending ?? false)", "\(state.isRunning(.loginStart))",
        ]
    }

    // MARK: - DeepSeek

    @ViewBuilder
    private var deepSeekSection: some View {
        Section {
            if let ds = catalog?.deepseek {
                if ds.key.isSet, !replacingKey {
                    keySummary(ds.key)
                } else {
                    keyEntry
                }
                keyOutcome
            } else {
                loadingRow
            }
        } header: { header("DeepSeek") } footer: {
            footer("密钥交给大脑验证后保存在大脑上，手机上不留。")
        }
    }

    private func keySummary(_ key: ModelKeyStatus) -> some View {
        Group {
            VStack(alignment: .leading, spacing: 4) {
                HStack {
                    Text("密钥").font(.system(size: 16)).foregroundStyle(Color.clioUI)
                    Spacer()
                    Text("已设置 ····\(key.last4 ?? "")")
                        .font(.system(size: 15, design: .monospaced))
                        .foregroundStyle(Color.clioSecondary)
                }
                Text(keyDetail(key)).font(.system(size: 13)).foregroundStyle(Color.clioMuted)
            }
            .padding(.vertical, 2)
            .listRowBackground(Color.clioElevated)

            Button("更换密钥") {
                replacingKey = true
                keyFocused = true
            }
            .foregroundStyle(Color.clioUI)
            .disabled(!state.canWrite)
            .listRowBackground(Color.clioElevated)

            if !key.isFallback {
                Button("移除密钥", role: .destructive) { confirmRemoveKey = true }
                    .disabled(!state.canWrite || state.isRunning(.removeKey))
                    .listRowBackground(Color.clioElevated)
            }
        }
    }

    private func keyDetail(_ key: ModelKeyStatus) -> String {
        guard let at = key.setAt else { return "用的是大脑启动时配置的密钥" }
        let date = Date(timeIntervalSince1970: Double(at) / 1000)
        let when = date.formatted(.dateTime.year().month().day().hour().minute())
        return key.lastVerification == "valid" ? "\(when) 设置，已验证可用" : "\(when) 设置"
    }

    private var verifyingKey: Bool { state.isRunning(.setKey) }

    private var keyEntry: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 10) {
                Image(systemName: "key")
                    .font(.system(size: 15))
                    .foregroundStyle(Color.clioMuted)
                SecureField("粘贴 DeepSeek 密钥", text: $keyDraft)
                    .font(.system(size: 16, design: .monospaced))
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .privacySensitive()
                    .focused($keyFocused)
                    .submitLabel(.done)
                    .onSubmit(saveKey)
                    .disabled(verifyingKey)
                PasteButton(payloadType: String.self) { strings in
                    let pasted = strings.first?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                    Task { @MainActor in keyDraft = pasted }
                }
                .labelStyle(.iconOnly)
                .buttonBorderShape(.circle)
                .tint(Color.clioSecondary)
                .disabled(verifyingKey)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .background(Color.clioSunk, in: RoundedRectangle(cornerRadius: 14, style: .continuous))

            HStack(spacing: 10) {
                if replacingKey {
                    Button("不换了") {
                        forgetDraft()
                        replacingKey = false
                    }
                    .buttonStyle(.bordered)
                    .disabled(verifyingKey)
                }
                Spacer()
                Button(action: saveKey) {
                    HStack(spacing: 8) {
                        if verifyingKey { ProgressView().controlSize(.small).tint(Color.clioPrimaryFG) }
                        Text(verifyingKey ? "验证中…" : "验证并保存")
                    }
                    .padding(.horizontal, 6)
                }
                .buttonStyle(.borderedProminent)
                .tint(Color.clioPrimaryBG)
                .foregroundStyle(Color.clioPrimaryFG)
                .disabled(keyDraft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || verifyingKey
                          || !state.canWrite)
            }
            .font(.system(size: 15, weight: .medium))
        }
        .padding(.vertical, 6)
        .listRowBackground(Color.clioElevated)
    }

    @ViewBuilder
    private var keyOutcome: some View {
        if verifyingKey {
            statusRow(icon: nil, text: "正在请 DeepSeek 核对这把密钥，几秒钟就好", tone: .muted)
        } else if let o = state.modelOutcomes[.setKey] {
            if o.succeeded {
                statusRow(icon: "checkmark.circle", text: "密钥可用，已保存", tone: .good)
            } else {
                statusRow(icon: "exclamationmark.circle", text: o.plainReason, tone: .warning)
            }
        } else if let o = state.modelOutcomes[.removeKey] {
            statusRow(icon: o.succeeded ? "checkmark.circle" : "exclamationmark.circle",
                      text: o.succeeded ? "密钥已移除" : o.plainReason, tone: o.succeeded ? .good : .warning)
        }
    }

    private func saveKey() {
        guard let client else { return }
        let text = keyDraft
        guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return }
        do {
            try client.setDeepSeekKey(SecretText(text))
            localError = nil
            keyFocused = false
            keyDraft = ""
        } catch let e as PlainWordsError {
            localError = e.plainWords
        } catch {
            localError = "没发出去，再试一次"
        }
    }

    private func forgetDraft() {
        keyDraft = ""
        keyFocused = false
    }

    // MARK: - ChatGPT

    @ViewBuilder
    private var chatGPTSection: some View {
        Section {
            if let codex = catalog?.codex {
                switch codex.login {
                case .signedIn:
                    signedIn(codex)
                case .unavailable:
                    statusRow(icon: "exclamationmark.circle", text: "大脑这边的 ChatGPT 登录组件用不了", tone: .warning)
                default:
                    signedOut
                }
            } else {
                loadingRow
            }
        } header: { header("ChatGPT") } footer: {
            footer("用你自己的 ChatGPT 账号登录，就能让 GPT 来回答。")
        }
    }

    @ViewBuilder
    private func signedIn(_ codex: CodexStatus) -> some View {
        HStack {
            Text("账号").font(.system(size: 16)).foregroundStyle(Color.clioUI)
            Spacer()
            Label("已登录", systemImage: "checkmark.circle.fill")
                .font(.system(size: 15))
                .foregroundStyle(Color.clioSecondary)
        }
        .listRowBackground(Color.clioElevated)

        if state.codexLogin?.status == .succeeded {
            statusRow(icon: "checkmark.circle", text: "登录成功，可以用 GPT 了", tone: .good)
        }

        if codex.hasQuota {
            if let w = codex.fiveHour { QuotaRow(title: "5 小时额度", window: w) }
            if let w = codex.weekly { QuotaRow(title: "每周额度", window: w) }
        } else {
            HStack(spacing: 8) {
                Image(systemName: "gauge.with.dots.needle.33percent").foregroundStyle(Color.clioMuted)
                Text("聊一次后显示额度").font(.system(size: 14)).foregroundStyle(Color.clioMuted)
            }
            .listRowBackground(Color.clioElevated)
        }

        Button("退出登录", role: .destructive) { confirmLogout = true }
            .disabled(!state.canWrite || state.isRunning(.logout))
            .listRowBackground(Color.clioElevated)
        if let o = state.modelOutcomes[.logout], !o.succeeded {
            statusRow(icon: "exclamationmark.circle", text: o.plainReason, tone: .warning)
        }
    }

    @ViewBuilder
    private var signedOut: some View {
        if case .pending(let url, let code)? = state.codexLogin?.status {
            loginCard(url: url, code: code)
        } else if state.isRunning(.loginStart) {
            HStack(spacing: 10) {
                ProgressView().controlSize(.small)
                Text("正在向 ChatGPT 要验证码…").font(.system(size: 15)).foregroundStyle(Color.clioSecondary)
            }
            .padding(.vertical, 4)
            .listRowBackground(Color.clioElevated)
        } else {
            Button {
                codeCopied = false
                act { try client?.startCodexLogin() }
            } label: {
                Label("登录 ChatGPT", systemImage: "person.crop.circle.badge.checkmark")
                    .font(.system(size: 16, weight: .medium))
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 6)
            }
            .buttonStyle(.borderedProminent)
            .tint(Color.clioPrimaryBG)
            .foregroundStyle(Color.clioPrimaryFG)
            .disabled(!state.canWrite)
            .listRowBackground(Color.clioElevated)

            if let message = loginMessage {
                statusRow(icon: message.ok ? "checkmark.circle" : "exclamationmark.circle", text: message.text,
                          tone: message.ok ? .muted : .warning)
            }
        }
    }

    /// What became of the last sign-in attempt, when it is over and not a success.
    private var loginMessage: (ok: Bool, text: String)? {
        switch state.codexLogin?.status {
        case .failed(let reason)?: return (false, plainWords(forCodexLoginFailure: reason))
        case .cancelled?: return (true, "已取消登录")
        default: break
        }
        if let o = state.modelOutcomes[.loginStart], !o.succeeded { return (false, o.plainReason) }
        if let o = state.modelOutcomes[.loginCancel], !o.succeeded, o.reason != "codex_login_not_found" {
            return (false, o.plainReason)
        }
        return nil
    }

    private func loginCard(url: String, code: String) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("在打开的页面输入这串验证码")
                .font(.system(size: 15))
                .foregroundStyle(Color.clioSecondary)

            Button { copy(code) } label: {
                HStack {
                    Text(code)
                        .font(.system(size: 34, weight: .semibold, design: .monospaced))
                        .tracking(3)
                        .minimumScaleFactor(0.6)
                        .lineLimit(1)
                        .foregroundStyle(Color.clioProse)
                    Spacer(minLength: 8)
                    Image(systemName: codeCopied ? "checkmark" : "doc.on.doc")
                        .font(.system(size: 17))
                        .foregroundStyle(codeCopied ? Color.clioAccentText : Color.clioMuted)
                        .contentTransition(.symbolEffect(.replace))
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 14)
                .background(Color.clioSunk, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
            }
            .buttonStyle(.plain)
            .accessibilityLabel("验证码 \(code.map(String.init).joined(separator: " "))")
            .accessibilityHint("点按复制")

            Text(codeCopied ? "已复制，到页面里粘贴就行" : "点按验证码可以复制")
                .font(.system(size: 13))
                .foregroundStyle(Color.clioMuted)

            Button {
                copy(code)
                // The protocol pins this address; anything else is not opened.
                if let u = URL(string: url), u.scheme == "https", u.host() == "auth.openai.com" {
                    loginPage = LoginPage(url: u)
                }
            } label: {
                Label("打开登录页", systemImage: "safari")
                    .font(.system(size: 16, weight: .medium))
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 6)
            }
            .buttonStyle(.borderedProminent)
            .tint(Color.clioPrimaryBG)
            .foregroundStyle(Color.clioPrimaryFG)

            HStack(spacing: 8) {
                ProgressView().controlSize(.small)
                Text("等你在网页上确认…").font(.system(size: 14)).foregroundStyle(Color.clioSecondary)
                Spacer()
                Button("取消") { act { try client?.cancelCodexLogin() } }
                    .buttonStyle(.borderless)
                    .font(.system(size: 15, weight: .medium))
                    .foregroundStyle(Color.clioAccentText)
                    .disabled(state.isRunning(.loginCancel) || !state.canWrite)
            }
        }
        .padding(.vertical, 8)
        .listRowBackground(Color.clioElevated)
    }

    private func copy(_ code: String) {
        UIPasteboard.general.setItems([["public.utf8-plain-text": code]],
                                      options: [.localOnly: true, .expirationDate: Date().addingTimeInterval(600)])
        if !codeCopied { Haptics.selection() }
        codeCopied = true
    }

    // MARK: - Default model

    @ViewBuilder
    private var defaultSection: some View {
        if let catalog {
            Section {
                ForEach(ModelProvider.allCases, id: \.self) { provider in
                    ForEach(catalog.models(for: provider), id: \.self) { m in
                        defaultRow(provider: provider, model: m, catalog: catalog)
                    }
                }
                if let o = state.modelOutcomes[.setDefault], !o.succeeded {
                    statusRow(icon: "exclamationmark.circle", text: o.plainReason, tone: .warning)
                }
            } header: { header("默认模型") } footer: {
                footer("新对话默认用它，也可以在新对话的输入框上方临时换。用 ChatGPT 的模型要先登录。")
            }
        }
    }

    private func defaultRow(provider: ModelProvider, model m: String, catalog: ModelCatalog) -> some View {
        let selection = ModelDefault(provider: provider, model: m)
        let current = catalog.globalDefault.map { $0.provider == provider && $0.model == m } ?? false
        let working = state.isRunning(.setDefault) && choosing == selection
        return Button {
            guard !current else { return }
            choosing = selection
            Haptics.selection()
            act { try client?.setDefaultModel(provider: provider, model: m) }
        } label: {
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(m).font(.system(size: 16, design: .monospaced)).foregroundStyle(Color.clioUI)
                    Text(provider.displayName + (provider == .codex && catalog.codex?.login != .signedIn ? " · 还没登录" : ""))
                        .font(.system(size: 13)).foregroundStyle(Color.clioMuted)
                }
                Spacer()
                if working {
                    ProgressView().controlSize(.small)
                } else if current {
                    Image(systemName: "checkmark").font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(Color.clioAccentText)
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(!state.canWrite || state.isRunning(.setDefault))
        .accessibilityAddTraits(current ? .isSelected : [])
        .listRowBackground(Color.clioElevated)
    }

    // MARK: - Pieces

    private var loadingRow: some View {
        HStack(spacing: 10) {
            ProgressView().controlSize(.small)
            Text(state.canWrite || state.connection == .online ? "正在读取…" : "连上大脑后显示")
                .font(.system(size: 15)).foregroundStyle(Color.clioMuted)
        }
        .listRowBackground(Color.clioElevated)
    }

    enum Tone { case good, warning, muted }

    private func statusRow(icon: String?, text: String, tone: Tone) -> some View {
        let color: Color = switch tone {
        case .good: .clioSecondary
        case .warning: .clioAccentText
        case .muted: .clioMuted
        }
        return HStack(alignment: .firstTextBaseline, spacing: 8) {
            if let icon {
                Image(systemName: icon).font(.system(size: 14))
            } else {
                ProgressView().controlSize(.mini)
            }
            Text(text).font(.system(size: 14)).fixedSize(horizontal: false, vertical: true)
        }
        .foregroundStyle(color)
        .listRowBackground(Color.clioElevated)
        .transition(.opacity)
    }

    private func header(_ text: String) -> some View {
        Text(text).font(.system(size: 13)).foregroundStyle(Color.clioMuted)
    }

    private func footer(_ text: String) -> some View {
        Text(text).font(.system(size: 13)).foregroundStyle(Color.clioMuted)
    }

    private func act(_ body: () throws -> Void) {
        do {
            try body()
            localError = nil
        } catch let e as PlainWordsError {
            localError = e.plainWords
        } catch {
            localError = "没发出去，再试一次"
        }
    }
}

/// One quota window: how much is used and when it resets.
struct QuotaRow: View {
    let title: String
    let window: QuotaWindow

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(title).font(.system(size: 16)).foregroundStyle(Color.clioUI)
                Spacer()
                Text("已用 \(window.usedPercent)%")
                    .font(.system(size: 14).monospacedDigit())
                    .foregroundStyle(Color.clioSecondary)
            }
            ProgressView(value: Double(window.usedPercent), total: 100)
                .tint(window.usedPercent >= 90 ? Color.clioAccentText : Color.clioProse)
            Text(resetText).font(.system(size: 13)).foregroundStyle(Color.clioMuted)
        }
        .padding(.vertical, 4)
        .listRowBackground(Color.clioElevated)
        .accessibilityElement(children: .combine)
    }

    private var resetText: String {
        guard let ms = window.resetsAt else { return "重置时间未知" }
        let date = Date(timeIntervalSince1970: Double(ms) / 1000)
        let cal = Calendar.current
        let time = date.formatted(.dateTime.hour().minute())
        if date <= Date() { return "已到重置时间，再聊一次就刷新" }
        if cal.isDateInToday(date) { return "今天 \(time) 重置" }
        if cal.isDateInTomorrow(date) { return "明天 \(time) 重置" }
        return "\(date.formatted(.dateTime.month().day())) \(time) 重置"
    }
}

struct LoginPage: Identifiable {
    let url: URL
    var id: String { url.absoluteString }
}

/// The ChatGPT sign-in page inside the app, so the connection to the brain
/// stays up and the success arrives while the user is still here.
struct SafariView: UIViewControllerRepresentable {
    let url: URL

    func makeUIViewController(context: Context) -> SFSafariViewController {
        let c = SFSafariViewController(url: url)
        c.dismissButtonStyle = .close
        return c
    }

    func updateUIViewController(_ controller: SFSafariViewController, context: Context) {}
}
