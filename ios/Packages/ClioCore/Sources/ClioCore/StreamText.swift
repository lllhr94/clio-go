import Foundation

/// Applies `delta` fragments to a message's text. Offsets are UTF-16 code units.
public enum StreamText {
    /// Returns the merged text, or `nil` when the fragment starts past the end
    /// (a gap: some deltas were lost; `message.completed` brings the full text).
    /// Fragments that only repeat known text are absorbed; overlaps keep the new tail.
    public static func merge(current: String, offset: Int, fragment: String) -> String? {
        let known = current.utf16.count
        guard offset <= known else { return nil }
        let units = Array(fragment.utf16)
        let skip = known - offset
        guard skip < units.count else { return current }
        return current + String(decoding: units[skip...], as: UTF16.self)
    }
}
