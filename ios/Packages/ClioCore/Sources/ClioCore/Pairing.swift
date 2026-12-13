import Foundation

/// The QR code the primary node shows for pairing:
/// `{"v":1,"controlURL":"…","authKey":"…","brain":"<host>:7420","code":"…"}`.
public struct PairingPayload: Sendable, Equatable, Decodable {
    public var v: Int
    /// The Headscale control server.
    public var controlURL: String
    /// One-time Headscale pre-auth key. Used once to join; never stored.
    public var authKey: String
    /// The brain's tailnet host and port, `host:port`.
    public var brain: String
    /// One-time pairing code for `POST /pair`.
    public var code: String

    public enum Invalid: Error, Equatable, CustomStringConvertible {
        case notJSON
        case unsupportedVersion(Int)
        case badControlURL
        case badBrainAddress
        case emptyField(String)

        public var description: String {
            switch self {
            case .notJSON: "这不是 Clio 的配对码"
            case .unsupportedVersion(let v): "配对码版本 \(v) 太新，先更新 App"
            case .badControlURL: "配对码里的网络地址不对"
            case .badBrainAddress: "配对码里的大脑地址不对"
            case .emptyField(let f): "配对码缺少 \(f)"
            }
        }
    }

    public static func parse(_ text: String) throws -> PairingPayload {
        guard let data = text.trimmingCharacters(in: .whitespacesAndNewlines).data(using: .utf8),
              let p = try? JSONDecoder().decode(PairingPayload.self, from: data)
        else { throw Invalid.notJSON }
        guard p.v == 1 else { throw Invalid.unsupportedVersion(p.v) }
        for (name, value) in [("authKey", p.authKey), ("code", p.code)] where value.isEmpty {
            throw Invalid.emptyField(name)
        }
        guard let url = URL(string: p.controlURL), let scheme = url.scheme?.lowercased(),
              scheme == "https" || scheme == "http", url.host?.isEmpty == false
        else { throw Invalid.badControlURL }
        guard BrainAddress(p.brain) != nil else { throw Invalid.badBrainAddress }
        return p
    }
}

/// `host:port` of the brain on the tailnet. Host is a MagicDNS name or an IP.
public struct BrainAddress: Sendable, Equatable, Codable, CustomStringConvertible {
    public var host: String
    public var port: Int

    public init?(_ text: String) {
        // IPv6 literals come bracketed: [fd7a::1]:7420
        let hostPart: Substring
        let portPart: Substring
        if text.hasPrefix("[") {
            guard let close = text.firstIndex(of: "]"),
                  text.index(after: close) < text.endIndex,
                  text[text.index(after: close)] == ":"
            else { return nil }
            hostPart = text[text.index(after: text.startIndex)..<close]
            portPart = text[text.index(close, offsetBy: 2)...]
        } else {
            let parts = text.split(separator: ":", omittingEmptySubsequences: false)
            guard parts.count == 2 else { return nil }
            hostPart = parts[0]
            portPart = parts[1]
        }
        guard !hostPart.isEmpty,
              hostPart.allSatisfy({ $0.isLetter || $0.isNumber || $0 == "." || $0 == "-" || $0 == ":" }),
              let port = Int(portPart), (1...65535).contains(port)
        else { return nil }
        host = String(hostPart)
        self.port = port
    }

    public var description: String { host.contains(":") ? "[\(host)]:\(port)" : "\(host):\(port)" }

    public var pairURL: URL { URL(string: "http://\(description)/pair")! }
    public var webSocketURL: URL { URL(string: "ws://\(description)/ws")! }
}

/// Body of `POST /pair`.
public struct PairingRequest: Sendable, Equatable, Codable {
    public var code: String
    public var deviceName: String

    public init(code: String, deviceName: String) {
        self.code = code
        self.deviceName = deviceName
    }
}

/// Answer to `POST /pair`.
public struct PairingResult: Sendable, Equatable, Codable {
    public var deviceId: String
    public var deviceToken: String
    public var nodeId: String
    public var epoch: Int64
}

/// What the phone remembers about its pairing apart from the secrets. Not
/// secret: the control server and the brain's tailnet address.
public struct PairingRecord: Sendable, Equatable, Codable {
    public var controlURL: String
    public var brain: BrainAddress
    public var nodeId: String
    public var deviceId: String
    public var pairedAt: Date

    public init(controlURL: String, brain: BrainAddress, nodeId: String, deviceId: String, pairedAt: Date) {
        self.controlURL = controlURL
        self.brain = brain
        self.nodeId = nodeId
        self.deviceId = deviceId
        self.pairedAt = pairedAt
    }
}
