import ClioCore
import ClioNet
import Foundation
import Observation

/// UI-facing state shared by the UIKit screens and the SwiftUI pages.
@MainActor
@Observable
final class AppModel {
    let runtime: ClioRuntime
    private(set) var phase: ClioRuntime.Phase
    private(set) var state = ClientState()
    /// The session open in the chat page; `nil` means a new conversation.
    var currentSessionId: String? {
        didSet { client?.focusedSessionId = currentSessionId }
    }

    @ObservationIgnored private var observerToken: Int?
    @ObservationIgnored private var listeners: [UUID: @MainActor (ClientState) -> Void] = [:]
    @ObservationIgnored var onPhaseChange: (@MainActor (ClioRuntime.Phase) -> Void)?

    init(runtime: ClioRuntime) {
        self.runtime = runtime
        phase = runtime.phase
        runtime.onPhaseChange = { [weak self] phase in
            guard let self else { return }
            self.phase = phase
            self.bindClient()
            self.onPhaseChange?(phase)
        }
        bindClient()
    }

    var client: BrainClient? { runtime.client }

    private func bindClient() {
        guard let client else {
            state = ClientState()
            notify()
            return
        }
        observerToken = client.observe { [weak self] s in
            guard let self else { return }
            self.state = s
            self.notify()
        }
        client.focusedSessionId = currentSessionId
    }

    /// UIKit screens listen here; SwiftUI reads `state` through Observation.
    @discardableResult
    func listen(_ body: @escaping @MainActor (ClientState) -> Void) -> UUID {
        let id = UUID()
        listeners[id] = body
        body(state)
        return id
    }

    func stopListening(_ id: UUID) { listeners[id] = nil }

    private func notify() {
        for l in listeners.values { l(state) }
    }

    // MARK: - Words for the connection banner

    /// Plain words for the connection, or `nil` when everything is fine.
    var connectionNotice: String? {
        switch state.connection {
        case .notPaired: return "还没配对"
        case .joiningNetwork: return "正在加入私网…"
        case .connecting: return state.welcome == nil ? "正在连大脑…" : "断线了，正在重连…"
        case .syncing: return "正在同步你不在时的消息…"
        case .offline(let reason): return "\(reason) · 正在重试"
        case .unauthorized: return "大脑不认这台手机了，到设置里重新配对"
        case .online:
            switch state.access {
            case .stale(let node, let known)?:
                return "这台节点的纪元（\(node)）比见过的（\(known)）旧，已过期，只能看不能写"
            case .readOnlyNotPrimary?:
                return "连的是备用节点，只能看不能写"
            default:
                return nil
            }
        }
    }

    // MARK: - Models

    /// "DeepSeek · deepseek-flash" for the settings row.
    var modelSummary: String {
        guard let catalog = state.models else { return "—" }
        if modelNeedsAttention { return "要设置" }
        guard let d = catalog.effectiveDefault() else { return "—" }
        return "\(d.provider.displayName) · \(d.model)"
    }

    /// The default provider cannot answer yet: no key, or not signed in.
    var modelNeedsAttention: Bool {
        guard let catalog = state.models, let d = catalog.effectiveDefault() else { return false }
        return !Self.isReady(d.provider, in: catalog)
    }

    static func isReady(_ provider: ModelProvider, in catalog: ModelCatalog) -> Bool {
        switch provider {
        case .deepseek: catalog.deepseek?.key.isSet ?? false
        case .codex: catalog.codex?.login == .signedIn
        }
    }

    var connectionSummary: String {
        switch state.connection {
        case .online: state.canWrite ? "已连接" : "已连接（只读）"
        case .connecting: "正在连接"
        case .syncing: "正在同步"
        case .joiningNetwork: "正在加入私网"
        case .offline: "未连接"
        case .unauthorized: "需要重新配对"
        case .notPaired: "还没配对"
        }
    }
}
