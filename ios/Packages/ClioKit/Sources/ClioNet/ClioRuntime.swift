import ClioCore
import Foundation

/// Ties the pieces together: secure store, local store, the Tailscale node and
/// the brain client. Owns pairing and the foreground/background rule (connected
/// only while the app is open, ADR-0006).
@MainActor
public final class ClioRuntime {
    public enum Phase: Equatable {
        case needsPairing
        case paired(PairingRecord)
    }

    public enum PairingStep: Equatable {
        case joiningNetwork
        case pairing
    }

    public enum PairingFailure: Error, PlainWordsError {
        /// HTTP status and the brain's `{"error": …}` code.
        case http(Int, String?)
        case badAnswer
        case network(String)

        public var plainWords: String {
            switch self {
            case .http(_, "invalid_code"?), .http(401, nil): "配对码用过了或过期了，在主节点上重新生成一个"
            case .http(_, "not_primary"?), .http(409, nil): "这台是备用节点，不能配对，请扫主节点的二维码"
            case .http(_, "rate_limited"?), .http(429, nil): "试错太多次了，过十分钟再试"
            case .http(_, "temporary_failure"?), .http(503, nil): "大脑暂时读写失败，稍后再试"
            case .http(_, "invalid_request"?), .http(400, nil), .http(413, nil): "配对请求格式不对，请重新扫码"
            case .http(let code, let msg): "配对失败（\(code)）\(msg.map { "：\($0)" } ?? "")"
            case .badAnswer: "大脑的回答看不懂"
            case .network(let s): "连不上大脑：\(s)"
            }
        }
    }

    public let secureStore: any SecureStore
    public let store: any LocalStore
    public let link: TailscaleLink
    public private(set) var phase: Phase
    public private(set) var client: BrainClient?
    public var onPhaseChange: ((Phase) -> Void)?
    private var inForeground = true
    private let transportFactory: (@MainActor (PairingRecord) -> any BrainTransport)?
    private let timing: BrainClientTiming

    /// `transportFactory` replaces the tailnet transport (screenshot demo mode).
    public init(secureStore: any SecureStore, store: any LocalStore, link: TailscaleLink,
                timing: BrainClientTiming = BrainClientTiming(),
                transportFactory: (@MainActor (PairingRecord) -> any BrainTransport)? = nil) {
        self.secureStore = secureStore
        self.store = store
        self.link = link
        self.timing = timing
        self.transportFactory = transportFactory
        if let record = store.loadPairing() {
            // Only a credential that is really gone means "pair again". A
            // Keychain that cannot be read yet (iOS prewarming the app before
            // the first unlock) keeps the pairing; the transport reads the
            // token again on every connect and retries.
            let missing: Bool
            do { missing = try secureStore.deviceCredential() == nil } catch { missing = false }
            phase = missing ? .needsPairing : .paired(record)
        } else {
            // Keychain items outlive the app: after a reinstall the files are
            // gone but the old token is not. Forget it.
            try? secureStore.deleteDeviceCredential()
            phase = .needsPairing
        }
        if case .paired(let record) = phase { makeClient(record) }
    }

    public static func standard() -> ClioRuntime {
        ClioRuntime(
            secureStore: KeychainSecureStore(),
            store: FileLocalStore.standard(),
            link: TailscaleLink(stateDir: TailscaleLink.standardStateDir()))
    }

    private func makeClient(_ record: PairingRecord) {
        let transport = transportFactory?(record)
            ?? TailnetTransport(link: link, controlURL: record.controlURL, brain: record.brain, secureStore: secureStore)
        client = BrainClient(transport: transport, store: store, timing: timing)
    }

    private func setPhase(_ p: Phase) {
        phase = p
        onPhaseChange?(p)
    }

    // MARK: - Foreground / background

    public func enterForeground() {
        inForeground = true
        guard case .paired = phase, let client else { return }
        client.start()
    }

    public func enterBackground() {
        inForeground = false
        client?.stop()
        let link = self.link
        Task { await link.down() }
    }

    // MARK: - Pairing

    /// Joins the tailnet with the QR code's one-time key, then pairs with the brain.
    public func pair(_ payload: PairingPayload, deviceName: String,
                     progress: @escaping (PairingStep) -> Void) async throws {
        guard let brain = BrainAddress(payload.brain) else { throw PairingPayload.Invalid.badBrainAddress }
        client?.stop()

        // A new pairing always starts from a clean node: old state goes.
        await link.wipeState()
        try secureStore.deleteDeviceCredential()
        var key = Data(count: 32)
        for i in key.indices { key[i] = UInt8.random(in: .min ... .max) }
        try secureStore.saveTailscaleStateKey(key)

        progress(.joiningNetwork)
        let session = try await link.up(controlURL: payload.controlURL, authKey: payload.authKey)

        progress(.pairing)
        var request = URLRequest(url: brain.pairURL)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONEncoder().encode(PairingRequest(code: payload.code, deviceName: deviceName))
        request.timeoutInterval = 20
        let (data, response): (Data, URLResponse)
        do {
            (data, response) = try await session.data(for: request)
        } catch {
            throw PairingFailure.network(error.localizedDescription)
        }
        guard let http = response as? HTTPURLResponse else { throw PairingFailure.badAnswer }
        guard (200..<300).contains(http.statusCode) else {
            let message = (try? JSONDecoder().decode([String: String].self, from: data))?["error"]
            throw PairingFailure.http(http.statusCode, message)
        }
        guard let result = try? JSONDecoder().decode(PairingResult.self, from: data) else {
            throw PairingFailure.badAnswer
        }

        try secureStore.saveDeviceCredential(DeviceCredential(deviceId: result.deviceId, deviceToken: result.deviceToken))
        let record = PairingRecord(controlURL: payload.controlURL, brain: brain, nodeId: result.nodeId,
                                   deviceId: result.deviceId, pairedAt: Date())
        store.wipe()
        store.savePairing(record)
        makeClient(record)
        client?.adoptPairing(epoch: result.epoch, nodeId: result.nodeId)
        setPhase(.paired(record))
        if inForeground { client?.start() }
    }

    /// Forgets this phone's pairing, its node identity and all cached data.
    public func unpair() async {
        client?.reset()
        client = nil
        try? secureStore.deleteDeviceCredential()
        try? secureStore.deleteTailscaleStateKey()
        await link.wipeState()
        store.wipe()
        setPhase(.needsPairing)
    }

    /// On launch: a state directory without its key in the secure store is not
    /// reused. A Keychain that cannot be read right now is not "no key": the
    /// state is kept rather than wiped on a transient error.
    public func checkTailscaleState() async {
        // `try?` would flatten the error and "not found" into the same nil.
        let key: Data?
        do { key = try secureStore.tailscaleStateKey() } catch { return }
        if key == nil { await link.wipeState() }
    }
}
