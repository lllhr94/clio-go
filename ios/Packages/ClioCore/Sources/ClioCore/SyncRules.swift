import Foundation

/// What the phone remembers between connections: the newest event it has
/// applied, which node and epoch that cursor belongs to, and the largest epoch
/// it has ever seen (ADR-0021, ADR-0022).
///
/// `maxEpoch` survives a cache wipe: forgetting it would let a stale primary
/// that came back look current again.
public struct SyncMarkers: Sendable, Equatable, Codable {
    public var maxEpoch: Int64
    /// Newest applied event seq on `nodeId` within `maxEpoch`.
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
    /// Throw away the disposable cache before applying anything.
    public var dropCache: Bool
    /// Close and reconnect at once with an empty cursor: the hello we sent
    /// carried a cursor that means nothing on this node or epoch.
    public var reconnectFresh: Bool
    /// A stale node: show it read only and apply none of its events.
    public var ignoreData: Bool
    public var markers: SyncMarkers
}

public enum SyncRules {
    /// The first frame on every connection. The cursor only means something on
    /// the node and epoch it came from; `onWelcome` checks that afterwards.
    public static func hello(for m: SyncMarkers) -> ClientCommand {
        .hello(lastSeq: m.lastSeq)
    }

    /// Applies the seq and epoch rules to the `welcome` that answers our hello.
    ///
    /// - A smaller epoch than one seen before is stale: read only, keep the cache
    ///   (it belongs to the newer primary) and do not move the markers.
    /// - A larger epoch or another node: the cache is dropped. If our hello
    ///   carried a cursor, reconnect without one so the node replays from 0.
    /// - Same node and epoch but the node's seq is behind our cursor (restored
    ///   backup): drop the cache and reconnect without a cursor. The node
    ///   would refuse with `cursor_ahead` anyway.
    public static func onWelcome(_ w: Welcome, markers m: SyncMarkers, sentLastSeq: Int64?) -> WelcomeDecision {
        let roleAccess: WriteAccess = w.role == .primary ? .writable : .readOnlyNotPrimary(w.role)

        if w.epoch < m.maxEpoch {
            return WelcomeDecision(
                access: .stale(nodeEpoch: w.epoch, knownEpoch: m.maxEpoch),
                dropCache: false, reconnectFresh: false, ignoreData: true, markers: m)
        }

        let fresh = SyncMarkers(maxEpoch: w.epoch, lastSeq: nil, nodeId: w.nodeId)
        let moved = w.epoch > m.maxEpoch || (m.nodeId != nil && m.nodeId != w.nodeId)
        if moved {
            return WelcomeDecision(
                access: roleAccess, dropCache: true, reconnectFresh: sentLastSeq != nil,
                ignoreData: false, markers: fresh)
        }

        if let sent = sentLastSeq, sent > w.seq {
            return WelcomeDecision(
                access: roleAccess, dropCache: true, reconnectFresh: true, ignoreData: false, markers: fresh)
        }

        var next = m
        next.nodeId = w.nodeId
        return WelcomeDecision(access: roleAccess, dropCache: false, reconnectFresh: false,
                               ignoreData: false, markers: next)
    }

    /// Events at or below `lastSeq` were already applied (replay overlap) and are skipped.
    /// Gaps are not treated as errors: the brain's sequence may skip numbers.
    public static func shouldApply(eventSeq: Int64, lastSeq: Int64?) -> Bool {
        guard let lastSeq else { return true }
        return eventSeq > lastSeq
    }
}
