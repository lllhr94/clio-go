import Foundation

// Model settings: which provider answers, the DeepSeek key and the ChatGPT
// sign-in. Follows the "模型设置" part of `protocol/README.md`.

/// Who answers. `codex` is GPT through the owner's ChatGPT account; the UI
/// calls it ChatGPT.
public enum ModelProvider: String, Sendable, Equatable, Codable, CaseIterable {
    case deepseek
    case codex

    public var displayName: String {
        switch self {
        case .deepseek: "DeepSeek"
        case .codex: "ChatGPT"
        }
    }
}

/// A text that must never be printed: `description`, `debugDescription` and
/// reflection all show a mask, so a stray `print` or `dump` of a command does
/// not leak an API key.
public struct SecretText: Sendable, Equatable, CustomStringConvertible, CustomDebugStringConvertible,
    CustomReflectable {
    private let value: String

    public init(_ value: String) { self.value = value }

    /// The real text, only for putting it on the wire.
    public func reveal() -> String { value }

    public var isEmpty: Bool { value.isEmpty }
    public var description: String { "<secret>" }
    public var debugDescription: String { "<secret>" }
    public var customMirror: Mirror { Mirror(self, children: []) }
}

/// A default model, global (`assistantId == nil`) or for one assistant.
public struct ModelDefault: Sendable, Equatable {
    public var assistantId: String?
    public var provider: ModelProvider
    public var model: String

    public init(assistantId: String? = nil, provider: ModelProvider, model: String) {
        self.assistantId = assistantId
        self.provider = provider
        self.model = model
    }

    init?(wire v: JSONValue) {
        guard let provider = v["provider"]?.stringValue.flatMap(ModelProvider.init(rawValue:)),
              let model = v["model"]?.stringValue
        else { return nil }
        self.init(assistantId: v["assistantId"]?.stringValue, provider: provider, model: model)
    }
}

/// What the brain says about the DeepSeek key. Never the key itself.
public struct ModelKeyStatus: Sendable, Equatable {
    public var isSet: Bool
    public var last4: String?
    /// Unix ms. `nil` for the old environment-variable fallback.
    public var setAt: Int64?
    /// `"valid"` once verified; `nil` otherwise.
    public var lastVerification: String?

    public init(isSet: Bool, last4: String? = nil, setAt: Int64? = nil, lastVerification: String? = nil) {
        self.isSet = isSet
        self.last4 = last4
        self.setAt = setAt
        self.lastVerification = lastVerification
    }

    init?(wire v: JSONValue) {
        guard let isSet = v["isSet"]?.boolValue else { return nil }
        self.init(isSet: isSet, last4: v["last4"]?.stringValue, setAt: v["setAt"]?.int64Value,
                  lastVerification: v["lastVerification"]?.stringValue)
    }

    /// Set by an environment variable on the brain, not from the app.
    public var isFallback: Bool { isSet && setAt == nil }
}

/// One ChatGPT quota window, from the last ChatGPT reply's headers.
public struct QuotaWindow: Sendable, Equatable {
    /// 0–100.
    public var usedPercent: Int
    /// Unix ms, or nil when the brain was not told.
    public var resetsAt: Int64?

    public init(usedPercent: Int, resetsAt: Int64? = nil) {
        self.usedPercent = usedPercent
        self.resetsAt = resetsAt
    }

    init?(wire v: JSONValue) {
        guard let used = v["usedPercent"]?.int64Value else { return nil }
        self.init(usedPercent: Int(min(max(used, 0), 100)), resetsAt: v["resetsAt"]?.int64Value)
    }
}

public enum CodexLoginStatus: Sendable, Equatable {
    case signedIn
    case signedOut
    /// The brain cannot run the ChatGPT sign-in at all.
    case unavailable
    case other(String)

    public init(rawValue: String) {
        switch rawValue {
        case "signed_in": self = .signedIn
        case "signed_out": self = .signedOut
        case "unavailable": self = .unavailable
        default: self = .other(rawValue)
        }
    }
}

public struct DeepSeekStatus: Sendable, Equatable {
    public var models: [String]
    public var key: ModelKeyStatus

    public init(models: [String], key: ModelKeyStatus) {
        self.models = models
        self.key = key
    }
}

public struct CodexStatus: Sendable, Equatable {
    public var login: CodexLoginStatus
    public var models: [String]
    /// Only after at least one ChatGPT reply since the brain started.
    public var fiveHour: QuotaWindow?
    public var weekly: QuotaWindow?

    public init(login: CodexLoginStatus, models: [String], fiveHour: QuotaWindow? = nil, weekly: QuotaWindow? = nil) {
        self.login = login
        self.models = models
        self.fiveHour = fiveHour
        self.weekly = weekly
    }

    public var hasQuota: Bool { fiveHour != nil || weekly != nil }
}

/// The `models.list` answer.
public struct ModelCatalog: Sendable, Equatable {
    public var defaults: [ModelDefault]
    public var deepseek: DeepSeekStatus?
    public var codex: CodexStatus?

    public init(defaults: [ModelDefault] = [], deepseek: DeepSeekStatus? = nil, codex: CodexStatus? = nil) {
        self.defaults = defaults
        self.deepseek = deepseek
        self.codex = codex
    }

    init(wire v: JSONValue) {
        defaults = v["defaults"]?.arrayValue?.compactMap(ModelDefault.init(wire:)) ?? []
        for p in v["providers"]?.arrayValue ?? [] {
            let models = p["models"]?.arrayValue?.compactMap(\.stringValue) ?? []
            switch p["provider"]?.stringValue {
            case "deepseek":
                let key = p["key"].flatMap(ModelKeyStatus.init(wire:)) ?? ModelKeyStatus(isSet: false)
                deepseek = DeepSeekStatus(models: models, key: key)
            case "codex":
                let limits = p["rateLimits"]
                codex = CodexStatus(
                    login: CodexLoginStatus(rawValue: p["login"]?.stringValue ?? ""),
                    models: models,
                    fiveHour: limits?["fiveHour"].flatMap(QuotaWindow.init(wire:)),
                    weekly: limits?["weekly"].flatMap(QuotaWindow.init(wire:)))
            default:
                break
            }
        }
    }

    /// The global default (no assistant).
    public var globalDefault: ModelDefault? { defaults.first { $0.assistantId == nil } }

    /// What a new conversation with `assistantId` uses when the phone does not
    /// pick a provider: the assistant's default, then the global one.
    public func effectiveDefault(assistantId: String = "default") -> ModelDefault? {
        defaults.first { $0.assistantId == assistantId } ?? globalDefault
    }

    public func models(for provider: ModelProvider) -> [String] {
        switch provider {
        case .deepseek: deepseek?.models ?? []
        case .codex: codex?.models ?? []
        }
    }

    /// Replaces the default for the same assistant (or the global one).
    public mutating func setDefault(_ d: ModelDefault) {
        defaults.removeAll { $0.assistantId == d.assistantId }
        defaults.append(d)
    }
}

/// The `models.codex.login` push: device-code sign-in progress. Not persisted,
/// no seq. `loginId` is the id of the start command.
public struct CodexLogin: Sendable, Equatable {
    public enum Status: Sendable, Equatable {
        /// Show `userCode` and let the user open `verificationUrl`.
        case pending(verificationUrl: String, userCode: String)
        case succeeded
        case cancelled
        /// `codex_login_failed` or `codex_unavailable`.
        case failed(reason: String)
    }

    public var loginId: String
    public var status: Status

    public init(loginId: String, status: Status) {
        self.loginId = loginId
        self.status = status
    }

    public var isPending: Bool {
        if case .pending = status { return true }
        return false
    }

    static func decode(_ v: JSONValue) throws -> CodexLogin {
        let type = "models.codex.login"
        guard let loginId = v["loginId"]?.stringValue else { throw ProtocolError.missingField(type: type, field: "loginId") }
        guard let status = v["status"]?.stringValue else { throw ProtocolError.missingField(type: type, field: "status") }
        switch status {
        case "pending":
            guard let url = v["verificationUrl"]?.stringValue, let code = v["userCode"]?.stringValue else {
                throw ProtocolError.missingField(type: type, field: "userCode")
            }
            return CodexLogin(loginId: loginId, status: .pending(verificationUrl: url, userCode: code))
        case "succeeded":
            return CodexLogin(loginId: loginId, status: .succeeded)
        case "cancelled":
            return CodexLogin(loginId: loginId, status: .cancelled)
        case "failed":
            return CodexLogin(loginId: loginId, status: .failed(reason: v["reason"]?.stringValue ?? "codex_login_failed"))
        default:
            throw ProtocolError.badValue(type: type, field: "status")
        }
    }
}

/// The model-settings write commands, to tell their receipts apart.
public enum ModelCommandKind: String, Sendable, Equatable, Hashable, CaseIterable {
    case setKey
    case removeKey
    case setDefault
    case loginStart
    case loginCancel
    case logout
}

/// How a model-settings command ended, for the settings page.
public struct ModelCommandOutcome: Sendable, Equatable {
    public var id: String
    public var kind: ModelCommandKind
    public var succeeded: Bool
    /// The receipt reason, or `no_receipt` / `not_sent` when none came.
    public var reason: String?

    public init(id: String, kind: ModelCommandKind, succeeded: Bool, reason: String? = nil) {
        self.id = id
        self.kind = kind
        self.succeeded = succeeded
        self.reason = reason
    }

    /// Plain words for a failure.
    public var plainReason: String {
        switch reason {
        case "no_receipt": "大脑没回话，不知道成没成，回到设置页看一下"
        case "not_sent": "没连上大脑，没发出去"
        default: Receipt(id: id, status: .rejected, reason: reason).plainReason
        }
    }
}

/// Plain words for a failed ChatGPT sign-in push.
public func plainWords(forCodexLoginFailure reason: String) -> String {
    switch reason {
    case "codex_unavailable": "大脑这边的 ChatGPT 登录组件用不了"
    default: "ChatGPT 登录没成功，可能是验证码过期了，再试一次"
    }
}
