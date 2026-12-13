import ClioCore
import Foundation
import Network
import TailscaleKit

/// The phone's embedded Tailscale node (ADR-0006). Joins the tailnet through
/// the owner's Headscale only while the app is in the foreground.
///
/// Traffic to the brain goes through libtailscale's loopback SOCKS5 proxy
/// (`tailscale_loopback`), wired into a `URLSession` with
/// `URLSessionConfiguration.proxyVia` from TailscaleKit. Chosen over
/// `tailscale_dial` because URLSession then speaks HTTP and WebSocket itself
/// (no hand-written WebSocket framing), and the proxy needs a per-start
/// credential, so other apps on the phone cannot ride our tunnel. The loopback
/// listener goes stale when iOS suspends the app, which is fine: the node is
/// closed on background and a new one (with a new proxy) is made on foreground.
public actor TailscaleLink {
    public enum Failure: Error, PlainWordsError {
        case timedOut
        case node(String)
        case simulator

        public var plainWords: String {
            switch self {
            case .timedOut: "加入私网超时，看看网络或 Headscale 是否在线"
            case .node(let s): "加入私网失败：\(s)"
            case .simulator: "模拟器里没有 Tailscale，只能在真机上连大脑"
            }
        }
    }

    public let stateDir: URL
    public let hostName: String
    private var node: TailscaleNode?
    private var session: URLSession?
    private var controlURL: String?

    public init(stateDir: URL, hostName: String = "clio-iphone") {
        self.stateDir = stateDir
        self.hostName = hostName
    }

    public static func standardStateDir() -> URL {
        FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("Clio/tailscale", isDirectory: true)
    }

    public var isUp: Bool { session != nil }

    /// Brings the node up (joining with `authKey` the first time) and returns a
    /// URLSession whose traffic goes over the tailnet.
    public func up(controlURL: String, authKey: String?, timeout: Duration = .seconds(60)) async throws -> URLSession {
        if let session, self.controlURL == controlURL { return session }
        await down()
        #if targetEnvironment(simulator)
        throw Failure.simulator
        #else
        try prepareStateDir()
        let node: TailscaleNode
        do {
            // Not ephemeral: Headscale would delete the phone after it has been
            // away for a while (ADR-0006). Logs are discarded; logtail is
            // compiled out with ts_omit_logtail.
            node = try TailscaleNode(
                config: Configuration(hostName: hostName, path: stateDir.path, authKey: authKey,
                                      controlURL: controlURL, ephemeral: false),
                logger: nil)
        } catch {
            throw Failure.node(Self.describe(error))
        }
        self.node = node

        let finished = try await withThrowingTaskGroup(of: Bool.self) { group in
            group.addTask {
                try await node.up()
                return true
            }
            group.addTask {
                try await Task.sleep(for: timeout)
                // tailscale_up only returns once the node is closed.
                try? await node.close()
                return false
            }
            defer { group.cancelAll() }
            return try await group.next() ?? false
        }
        guard finished else {
            await down()
            throw Failure.timedOut
        }

        let config = URLSessionConfiguration.ephemeral
        config.waitsForConnectivity = false
        config.timeoutIntervalForRequest = 30
        config.httpShouldUsePipelining = false
        config.urlCache = nil
        do {
            try await config.proxyVia(node)
        } catch {
            await down()
            throw Failure.node(Self.describe(error))
        }
        let session = URLSession(configuration: config)
        self.session = session
        self.controlURL = controlURL
        return session
        #endif
    }

    /// Leaves the tailnet (app going to the background).
    public func down() async {
        session?.invalidateAndCancel()
        session = nil
        controlURL = nil
        if let node {
            self.node = nil
            try? await node.close()
        }
    }

    /// Deletes the node's state (its private key). The next `up` must join with an auth key.
    public func wipeState() async {
        await down()
        try? FileManager.default.removeItem(at: stateDir)
    }

    public var hasState: Bool {
        FileManager.default.fileExists(atPath: stateDir.appendingPathComponent("tailscaled.state").path)
    }

    private func prepareStateDir() throws {
        let fm = FileManager.default
        try fm.createDirectory(at: stateDir, withIntermediateDirectories: true, attributes: [
            .protectionKey: FileProtectionType.completeUntilFirstUserAuthentication,
        ])
        var url = stateDir
        var values = URLResourceValues()
        values.isExcludedFromBackup = true
        try? url.setResourceValues(values)
    }

    static func describe(_ error: any Error) -> String {
        switch error {
        case TailscaleError.internalError(let details?): details
        case TailscaleError.posixError(let e, let details): details ?? e.localizedDescription
        default: String(describing: error)
        }
    }
}
