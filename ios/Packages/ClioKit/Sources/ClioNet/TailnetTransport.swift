import ClioCore
import Foundation

/// Opens `ws://<brain>/ws` over the tailnet with the device token.
public struct TailnetTransport: BrainTransport {
    public let link: TailscaleLink
    public let controlURL: String
    public let brain: BrainAddress
    public let secureStore: any SecureStore

    public init(link: TailscaleLink, controlURL: String, brain: BrainAddress, secureStore: any SecureStore) {
        self.link = link
        self.controlURL = controlURL
        self.brain = brain
        self.secureStore = secureStore
    }

    public func connect() async throws -> any BrainConnection {
        guard let credential = try secureStore.deviceCredential() else { throw BrainClientError.unauthorized }
        // The node already joined during pairing; no auth key from here on.
        let session = try await link.up(controlURL: controlURL, authKey: nil)
        var request = URLRequest(url: brain.webSocketURL)
        request.setValue("Bearer \(credential.deviceToken)", forHTTPHeaderField: "Authorization")
        request.timeoutInterval = 15
        let task = session.webSocketTask(with: request)
        task.maximumMessageSize = 16 * 1024 * 1024
        task.resume()
        return WebSocketConnection(task: task)
    }
}

/// One URLSession WebSocket. Pings every 20 seconds so a dead path is noticed.
final class WebSocketConnection: BrainConnection, @unchecked Sendable {
    private let task: URLSessionWebSocketTask
    private var pinger: Task<Void, Never>?

    init(task: URLSessionWebSocketTask) {
        self.task = task
        pinger = Task { [task] in
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(20))
                if Task.isCancelled { return }
                let ok = await withCheckedContinuation { (c: CheckedContinuation<Bool, Never>) in
                    task.sendPing { c.resume(returning: $0 == nil) }
                }
                if !ok {
                    task.cancel(with: .goingAway, reason: nil)
                    return
                }
            }
        }
    }

    deinit { pinger?.cancel() }

    func send(_ text: String) async throws {
        try await task.send(.string(text))
    }

    func receive() async throws -> String {
        do {
            switch try await task.receive() {
            case .string(let s): return s
            case .data(let d): return String(decoding: d, as: UTF8.self)
            @unknown default: return ""
            }
        } catch {
            // The brain answers a missing, wrong or revoked token with 401 on the upgrade.
            if let http = task.response as? HTTPURLResponse, http.statusCode == 401 || http.statusCode == 403 {
                throw BrainClientError.unauthorized
            }
            // 4001: the node's epoch changed; reconnect and read the new welcome.
            if task.closeCode.rawValue == 4001 { throw BrainClientError.epochChanged }
            throw error
        }
    }

    func close() async {
        pinger?.cancel()
        task.cancel(with: .normalClosure, reason: nil)
    }
}
