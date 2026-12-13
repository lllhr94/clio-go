import SwiftUI
import UIKit

/// Taotu theme tokens (DESIGN.md §0, §2.2, §3.3). Views use these names only.
/// Values marked 待校准 in DESIGN.md are first guesses here too.
enum Palette {
    private static func dynamic(_ light: UInt32, _ dark: UInt32, alphaLight: CGFloat = 1, alphaDark: CGFloat = 1) -> UIColor {
        UIColor { traits in
            traits.userInterfaceStyle == .dark ? UIColor(hex: dark, alpha: alphaDark) : UIColor(hex: light, alpha: alphaLight)
        }
    }

    static let canvas = dynamic(0xF9F7F1, 0x1F1D1A)
    static let elevated = dynamic(0xFFFEFB, 0x2A2723)
    static let sunk = dynamic(0xF1EEE5, 0x292621)
    static let bubbleUser = dynamic(0xF1EEE5, 0x2F2C27)
    static let hairline = dynamic(0xE4DFD4, 0x36322C)
    static let borderStrong = dynamic(0xD0C9BC, 0x4A443C)
    static let textProse = dynamic(0x1C1A17, 0xF2EDE4)
    static let textUI = dynamic(0x24211D, 0xE3DDD2)
    static let textSecondary = dynamic(0x57524B, 0xB5ADA1)
    static let textMuted = dynamic(0x676158, 0x9D9589)
    static let accentMark = dynamic(0xDE7040, 0xF08752)
    static let accentText = dynamic(0xB44A22, 0xF69A6A)
    static let primaryBG = dynamic(0x1C1A17, 0xEFEAE0)
    static let primaryFG = dynamic(0xFCFBF7, 0x1C1A17)
    static let stopBG = dynamic(0xEFECE3, 0x35312B)
    static let stopBorder = dynamic(0xD0C9BC, 0x504A41)
    static let stopFG = dynamic(0x1C1A17, 0xF2EDE4)
    static let disabledBG = dynamic(0xE8E4D8, 0x322E29)
    static let disabledFG = dynamic(0x676158, 0x9D9589)
    static let glass = dynamic(0xFFFEFB, 0x2A2723, alphaLight: 0.72, alphaDark: 0.74)
    static let scrimDrawer = dynamic(0x000000, 0x000000, alphaLight: 0.32, alphaDark: 0.44)
    static let scrimDrawerReveal = dynamic(0x000000, 0x000000, alphaLight: 0.25, alphaDark: 0.32)
}

enum Metrics {
    static let controlFloat: CGFloat = 46
    static let controlInline: CGFloat = 36
    static let controlChip: CGFloat = 28
    static let iconFloat: CGFloat = 20
    static let iconInline: CGFloat = 18
    static let iconChip: CGFloat = 14
    static let gutter: CGFloat = 20
    static let radiusBubble: CGFloat = 20
    static let radiusCard: CGFloat = 24
    static let drawerWidthRatio: CGFloat = 0.816
    static let drawerMaxWidth: CGFloat = 360
    static let drawerCardScale: CGFloat = 0.94
    static let drawerCardRadius: CGFloat = 40
    static let sidebarRow: CGFloat = 50
    static let proseMaxWidth: CGFloat = 680
}

enum Fonts {
    /// 衬线为「言」：助手正文。Source Serif 4 + 思源宋体 are not bundled yet;
    /// the system serif (New York + Songti) stands in.
    static func prose(_ size: CGFloat = 16.5, weight: UIFont.Weight = .regular) -> UIFont {
        let base = UIFont.systemFont(ofSize: size, weight: weight)
        let desc = base.fontDescriptor.withDesign(.serif) ?? base.fontDescriptor
        return UIFontMetrics(forTextStyle: .body).scaledFont(for: UIFont(descriptor: desc, size: size))
    }

    /// 系统黑体为「器」。
    static func ui(_ size: CGFloat, weight: UIFont.Weight = .regular, style: UIFont.TextStyle = .body) -> UIFont {
        UIFontMetrics(forTextStyle: style).scaledFont(for: .systemFont(ofSize: size, weight: weight))
    }

    static func mono(_ size: CGFloat = 12.5) -> UIFont {
        UIFontMetrics(forTextStyle: .body).scaledFont(for: .monospacedSystemFont(ofSize: size, weight: .regular))
    }

    static func brand() -> UIFont {
        let base = UIFont.systemFont(ofSize: 30, weight: .medium)
        let desc = base.fontDescriptor.withDesign(.serif)?.withSymbolicTraits(.traitItalic) ?? base.fontDescriptor
        return UIFont(descriptor: desc, size: 30)
    }
}

extension UIColor {
    convenience init(hex: UInt32, alpha: CGFloat = 1) {
        self.init(red: CGFloat((hex >> 16) & 0xFF) / 255, green: CGFloat((hex >> 8) & 0xFF) / 255,
                  blue: CGFloat(hex & 0xFF) / 255, alpha: alpha)
    }
}

extension Color {
    static let clioCanvas = Color(uiColor: Palette.canvas)
    static let clioElevated = Color(uiColor: Palette.elevated)
    static let clioSunk = Color(uiColor: Palette.sunk)
    static let clioProse = Color(uiColor: Palette.textProse)
    static let clioUI = Color(uiColor: Palette.textUI)
    static let clioSecondary = Color(uiColor: Palette.textSecondary)
    static let clioMuted = Color(uiColor: Palette.textMuted)
    static let clioAccentText = Color(uiColor: Palette.accentText)
    static let clioPrimaryBG = Color(uiColor: Palette.primaryBG)
    static let clioPrimaryFG = Color(uiColor: Palette.primaryFG)
}

/// A round 46/36 pt glass button with an SF Symbol, used for floating controls.
final class GlassButton: UIButton {
    init(symbol: String, size: CGFloat = Metrics.controlFloat, iconSize: CGFloat = Metrics.iconFloat, label: String) {
        super.init(frame: .zero)
        var config = UIButton.Configuration.glass()
        config.image = UIImage(systemName: symbol, withConfiguration: UIImage.SymbolConfiguration(pointSize: iconSize, weight: .regular))
        config.baseForegroundColor = Palette.textProse
        config.cornerStyle = .capsule
        configuration = config
        accessibilityLabel = label
        translatesAutoresizingMaskIntoConstraints = false
        NSLayoutConstraint.activate([
            widthAnchor.constraint(equalToConstant: size),
            heightAnchor.constraint(equalToConstant: size),
        ])
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }
}

@MainActor
enum Haptics {
    static func light() { UIImpactFeedbackGenerator(style: .light).impactOccurred() }
    static func selection() { UISelectionFeedbackGenerator().selectionChanged() }
}
