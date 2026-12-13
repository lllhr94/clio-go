import Foundation

/// What the phone remembers between connections: the newest event it has
/// applied and the largest epoch it has ever seen (ADR-0021, ADR-0022).
///
/// `maxEpoch` survives a cache wipe: forgetting it would let a stale primary
/// that came back look current again.
public struct SyncMarkers: Sendable, Equatable, Codable {
    public var maxEpoch: Int64
    /// Newest applied event seq within `maxEpoch`. Reset when the epoch changes.
    public var lastSeq: Int64?
    public var nodeId: String?

    public init(maxEpoch: Int64 = 0, lastSeq: Int64? = nil, nodeId: String? = nil) {
        self.maxEpoch = maxEpoch
        self.lastSeq = lastSeq
        self.nodeId = nodeId
    }
}

/// How the client may use a node after its `welcome`.
public enum WriteAccess: Sendable, Equatable {
    /// Primary on the newest epoch: may send, stop and edit memories.
    case writable
    /// Not the primary (standby or unknown role): read only, say so.
    case readOnlyNotPrimary(NodeRole)
    /// Epoch older than one this phone has already seen: stale, never write.
    case stale(nodeEpoch: Int64, knownEpoch: Int64)

    public var canWrite: Bool { self == .writable }
}

/// The decision taken on a `welcome`.
public struct WelcomeDecision: Sendable, Equatable {
    public var access: WriteAccess
    /// Drop the disposable cache (new epoch, or the brain's history went backwards).
    public var dropCache: Bool
    /// The `hello` to send; `nil` for a stale node, whose data the client ignores.
    /// A hello with `nil` lastSeq asks for no replay: the client reloads by listing.
    public var hello: ClientCommand?
    public var markers: SyncMarkers
}

public enum SyncRules {
    /// Applies the seq and epoch rules to a `welcome`.
    ///
    /// - A smaller epoch than one seen before is stale: read only, keep the cache
    ///   (it belongs to the newer primary) and do not move the markers.
    /// - A larger epoch means a switchover: the cache is dropped and the client
    ///   starts from the new primary's current seq.
    /// - Same epoch: replay from `lastSeq`. If the brain's seq is behind what the
    ///   phone already applied, its history went backwards (restored backup), so
    ///   the cache is dropped like on an epoch change.
    public static func onWelcome(_ w: Welcome, markers m: SyncMarkers) -> WelcomeDecision {
        let roleAccess: WriteAccess = w.role == .primary ? .writable : .readOnlyNotPrimary(w.role)

        if w.epoch < m.maxEpoch {
            return WelcomeDecision(
                access: .stale(nodeEpoch: w.epoch, knownEpoch: m.maxEpoch),
                dropCache: false,
                hello: nil,
                markers: m)
        }

        if w.epoch > m.maxEpoch || m.lastSeq == nil {
            let fresh = SyncMarkers(maxEpoch: w.epoch, lastSeq: w.seq, nodeId: w.nodeId)
            return WelcomeDecision(
                access: roleAccess,
                dropCache: w.epoch > m.maxEpoch && m.lastSeq != nil,
                hello: .hello(lastSeq: nil),
                markers: fresh)
        }

        let last = m.lastSeq ?? 0
        if w.seq < last {
            return WelcomeDecision(
                access: roleAccess,
                dropCache: true,
                hello: .hello(lastSeq: nil),
                markers: SyncMarkers(maxEpoch: w.epoch, lastSeq: w.seq, nodeId: w.nodeId))
        }

        var next = m
        next.nodeId = w.nodeId
        return WelcomeDecision(access: roleAccess, dropCache: false, hello: .hello(lastSeq: last), markers: next)
    }

    /// Events at or below `lastSeq` were already applied (replay overlap) and are skipped.
    /// Gaps are not treated as errors: the brain's sequence may skip numbers.
    public static func shouldApply(eventSeq: Int64, lastSeq: Int64?) -> Bool {
        guard let lastSeq else { return true }
        return eventSeq > lastSeq
    }
}
