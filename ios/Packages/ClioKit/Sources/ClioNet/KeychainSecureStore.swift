import ClioCore
import Foundation
import Security

/// Keeps the phone's secrets in the iOS Keychain.
///
/// - Items are generic passwords under one service, one account per secret.
/// - `kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly`: readable once the
///   phone has been unlocked after boot (same class as the Tailscale state
///   directory), never synced to iCloud and never restored onto another
///   phone from a backup. A restored phone has to pair again.
/// - No access group is set, so the app's default group from its signing
///   entitlements is used and no other app can read the items.
/// - "Not found" reads as `nil`. Every other failure throws, so a locked
///   Keychain is never mistaken for "no pairing".
public final class KeychainSecureStore: SecureStore, @unchecked Sendable {
    public struct Failure: Error, PlainWordsError, Equatable {
        public let operation: String
        public let status: OSStatus

        public var plainWords: String {
            "钥匙串\(operation)失败（\(status)），解锁手机后再试"
        }
    }

    private enum Account {
        static let deviceCredential = "device-credential"
        static let tailscaleStateKey = "tailscale-state-key"
    }

    private let service: String

    /// `service` defaults to the app's bundle id, so the old Clio app and this
    /// one never share items even if they ever ran under the same team.
    public init(service: String = (Bundle.main.bundleIdentifier ?? "io.github.lllhr94.clio.v2") + ".secrets") {
        self.service = service
    }

    // MARK: - SecureStore

    public func deviceCredential() throws -> DeviceCredential? {
        guard let data = try read(Account.deviceCredential) else { return nil }
        return try JSONDecoder().decode(DeviceCredential.self, from: data)
    }

    public func saveDeviceCredential(_ credential: DeviceCredential) throws {
        try write(Account.deviceCredential, JSONEncoder().encode(credential))
    }

    public func deleteDeviceCredential() throws {
        try delete(Account.deviceCredential)
    }

    public func tailscaleStateKey() throws -> Data? {
        try read(Account.tailscaleStateKey)
    }

    public func saveTailscaleStateKey(_ key: Data) throws {
        try write(Account.tailscaleStateKey, key)
    }

    public func deleteTailscaleStateKey() throws {
        try delete(Account.tailscaleStateKey)
    }

    // MARK: - Keychain

    private func baseQuery(_ account: String) -> [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account,
            kSecAttrSynchronizable as String: false,
        ]
    }

    private func read(_ account: String) throws -> Data? {
        var query = baseQuery(account)
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        switch status {
        case errSecSuccess:
            guard let data = result as? Data else { throw Failure(operation: "读取", status: errSecDecode) }
            return data
        case errSecItemNotFound:
            return nil
        default:
            throw Failure(operation: "读取", status: status)
        }
    }

    private func write(_ account: String, _ data: Data) throws {
        let attributes: [String: Any] = [
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly,
        ]
        var status = SecItemUpdate(baseQuery(account) as CFDictionary, attributes as CFDictionary)
        if status == errSecItemNotFound {
            let add = baseQuery(account).merging(attributes) { _, new in new }
            status = SecItemAdd(add as CFDictionary, nil)
        }
        guard status == errSecSuccess else { throw Failure(operation: "保存", status: status) }
    }

    private func delete(_ account: String) throws {
        let status = SecItemDelete(baseQuery(account) as CFDictionary)
        guard status == errSecSuccess || status == errSecItemNotFound else {
            throw Failure(operation: "删除", status: status)
        }
    }
}
