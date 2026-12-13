import Foundation

/// Applies `delta` fragments to a message's text. Offsets are UTF-16 code units.
public enum StreamText {
    /// Returns the merged text, or `nil` when the offset does not match the
    /// local length. The protocol asks the client to reconnect from its last
    /// applied seq then, which brings a `snapshot` with the full text.
    public static func merge(current: String, offset: Int, fragment: String) -> String? {
        guard offset == current.utf16.count else { return nil }
        return current + fragment
    }
}
