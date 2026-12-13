import Foundation

/// The disposable copy of brain data the phone keeps for instant start and
/// offline reading. Losing it only costs a reload.
public struct CacheSnapshot: Sendable, Equatable, Codable {
    public var epoch: Int64
    /// The node the cache came from; nil in caches written before it was kept.
    public var nodeId: String?
    public var sessions: [Session]
    public var messages: [Message]
    public var memories: [Memory]
    /// Undelivered messages stay on the phone until the user resends or drops them.
    public var outbox: [OutgoingMessage]

    public init(epoch: Int64, nodeId: String? = nil, sessions: [Session], messages: [Message],
                memories: [Memory], outbox: [OutgoingMessage]) {
        self.epoch = epoch
        self.nodeId = nodeId
        self.sessions = sessions
        self.messages = messages
        self.memories = memories
        self.outbox = outbox
    }
}

/// Where `SyncMarkers` and the cache live. Markers are kept apart from the
/// cache because the system may purge caches but the largest seen epoch must
/// survive (ADR-0022).
public protocol LocalStore: Sendable {
    func loadMarkers() -> SyncMarkers
    func saveMarkers(_ markers: SyncMarkers)
    func loadCache() -> CacheSnapshot?
    func saveCache(_ snapshot: CacheSnapshot)
    func loadPairing() -> PairingRecord?
    func savePairing(_ record: PairingRecord?)
    /// Forgets everything (re-pairing).
    func wipe()
}

/// Plain JSON files. Markers and pairing go to Application Support, the cache
/// to Caches. A GRDB cache (ADR-0015) can replace `saveCache`/`loadCache` later.
public final class FileLocalStore: LocalStore, @unchecked Sendable {
    private let supportDir: URL
    private let cacheDir: URL
    private let queue = DispatchQueue(label: "clio.localstore")
    /// Messages kept per session in the cache.
    public var messagesPerSession = 200

    public init(supportDir: URL, cacheDir: URL) {
        self.supportDir = supportDir
        self.cacheDir = cacheDir
    }

    public static func standard() -> FileLocalStore {
        let fm = FileManager.default
        let support = fm.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent("Clio")
        let caches = fm.urls(for: .cachesDirectory, in: .userDomainMask)[0].appendingPathComponent("Clio")
        return FileLocalStore(supportDir: support, cacheDir: caches)
    }

    private var markersURL: URL { supportDir.appendingPathComponent("sync-markers.json") }
    private var pairingURL: URL { supportDir.appendingPathComponent("pairing.json") }
    private var cacheURL: URL { cacheDir.appendingPathComponent("brain-cache.json") }

    public func loadMarkers() -> SyncMarkers { read(SyncMarkers.self, markersURL) ?? SyncMarkers() }
    public func saveMarkers(_ markers: SyncMarkers) { write(markers, markersURL) }

    public func loadCache() -> CacheSnapshot? { read(CacheSnapshot.self, cacheURL) }
    public func saveCache(_ snapshot: CacheSnapshot) {
        var trimmed = snapshot
        let grouped = Dictionary(grouping: snapshot.messages, by: \.sessionId)
        trimmed.messages = grouped.values.flatMap { $0.sorted { $0.seq < $1.seq }.suffix(messagesPerSession) }
        write(trimmed, cacheURL)
    }

    public func loadPairing() -> PairingRecord? { read(PairingRecord.self, pairingURL) }
    public func savePairing(_ record: PairingRecord?) {
        if let record { write(record, pairingURL) } else { remove(pairingURL) }
    }

    public func wipe() {
        queue.sync {
            for url in [markersURL, pairingURL, cacheURL] {
                try? FileManager.default.removeItem(at: url)
            }
        }
    }

    private func read<T: Decodable>(_ type: T.Type, _ url: URL) -> T? {
        queue.sync {
            guard let data = try? Data(contentsOf: url) else { return nil }
            return try? JSONDecoder().decode(T.self, from: data)
        }
    }

    private func write<T: Encodable>(_ value: T, _ url: URL) {
        guard let data = try? JSONEncoder().encode(value) else { return }
        queue.async {
            try? FileManager.default.createDirectory(at: url.deletingLastPathComponent(), withIntermediateDirectories: true)
            try? data.write(to: url, options: .atomic)
        }
    }

    private func remove(_ url: URL) {
        queue.async { try? FileManager.default.removeItem(at: url) }
    }
}

/// Keeps everything in memory. For tests and screenshot mode.
public final class MemoryLocalStore: LocalStore, @unchecked Sendable {
    private let lock = NSLock()
    private var markers = SyncMarkers()
    private var cache: CacheSnapshot?
    private var pairing: PairingRecord?

    public init(markers: SyncMarkers = SyncMarkers(), cache: CacheSnapshot? = nil, pairing: PairingRecord? = nil) {
        self.markers = markers
        self.cache = cache
        self.pairing = pairing
    }

    private func locked<T>(_ body: () -> T) -> T {
        lock.lock()
        defer { lock.unlock() }
        return body()
    }

    public func loadMarkers() -> SyncMarkers { locked { markers } }
    public func saveMarkers(_ markers: SyncMarkers) { locked { self.markers = markers } }
    public func loadCache() -> CacheSnapshot? { locked { cache } }
    public func saveCache(_ snapshot: CacheSnapshot) { locked { cache = snapshot } }
    public func loadPairing() -> PairingRecord? { locked { pairing } }
    public func savePairing(_ record: PairingRecord?) { locked { pairing = record } }
    public func wipe() { locked { markers = SyncMarkers(); cache = nil; pairing = nil } }
}
