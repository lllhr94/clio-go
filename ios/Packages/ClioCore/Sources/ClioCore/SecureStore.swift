import Foundation

/// What pairing hands the phone. `deviceToken` is the secret; the rest is
/// kept with it so one delete forgets the whole pairing.
public struct DeviceCredential: Sendable, Equatable, Codable {
    public var deviceId: String
    public var deviceToken: String

    public init(deviceId: String, deviceToken: String) {
        self.deviceId = deviceId
        self.deviceToken = deviceToken
    }
}

/// Storage for the phone's secrets. All other code reaches secrets only
/// through this protocol.
///
/// - `deviceCredential`: the brain's device token (ADR-0006: being on the
///   tailnet is not authorization; the token is).
/// - `tailscaleStateKey`: the key that vouches for the Tailscale state
///   directory (it holds the node's private key). It is created when the phone
///   joins; if it is missing the state directory is wiped instead of reused, so
///   losing the secure store always means a clean re-join. Encrypting the
///   directory with it is the Keychain implementation's job.
///
/// Implementations must be safe to call from any thread.
public protocol SecureStore: Sendable {
    func deviceCredential() throws -> DeviceCredential?
    func saveDeviceCredential(_ credential: DeviceCredential) throws
    func deleteDeviceCredential() throws

    func tailscaleStateKey() throws -> Data?
    func saveTailscaleStateKey(_ key: Data) throws
    func deleteTailscaleStateKey() throws
}

/// Keeps secrets in memory only: everything is forgotten when the app quits,
/// so the phone has to pair again after every launch.
// TODO(security): Keychain implementation by lead
public final class InMemorySecureStore: SecureStore, @unchecked Sendable {
    private let lock = NSLock()
    private var credential: DeviceCredential?
    private var stateKey: Data?

    public init() {}

    private func locked<T>(_ body: () -> T) -> T {
        lock.lock()
        defer { lock.unlock() }
        return body()
    }

    public func deviceCredential() throws -> DeviceCredential? {
        locked { credential }
    }

    public func saveDeviceCredential(_ credential: DeviceCredential) throws {
        locked { self.credential = credential }
    }

    public func deleteDeviceCredential() throws {
        locked { credential = nil }
    }

    public func tailscaleStateKey() throws -> Data? {
        locked { stateKey }
    }

    public func saveTailscaleStateKey(_ key: Data) throws {
        locked { stateKey = key }
    }

    public func deleteTailscaleStateKey() throws {
        locked { stateKey = nil }
    }
}
