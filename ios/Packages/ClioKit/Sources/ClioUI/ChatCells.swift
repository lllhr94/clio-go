import ClioCore
import UIKit

/// Paragraph style for assistant prose (DESIGN.md §3.3 `type.prose.body`, 1.65 line height).
enum ProseStyle {
    static func attributed(_ text: String) -> NSAttributedString {
        let font = Fonts.prose()
        let p = NSMutableParagraphStyle()
        p.lineHeightMultiple = 1.3
        p.paragraphSpacing = font.pointSize * 0.6
        p.lineBreakStrategy = .pushOut
        return NSAttributedString(string: text, attributes: [
            .font: font, .foregroundColor: Palette.textProse, .paragraphStyle: p, .kern: 0.1,
        ])
    }
}

/// Lays content out in a centred column no wider than the prose measure.
class ColumnCell: UICollectionViewCell {
    let column = UIView()

    override init(frame: CGRect) {
        super.init(frame: frame)
        column.translatesAutoresizingMaskIntoConstraints = false
        contentView.addSubview(column)
        let leading = column.leadingAnchor.constraint(equalTo: contentView.leadingAnchor, constant: Metrics.gutter)
        leading.priority = .defaultHigh
        let trailing = column.trailingAnchor.constraint(equalTo: contentView.trailingAnchor, constant: -Metrics.gutter)
        trailing.priority = .defaultHigh
        NSLayoutConstraint.activate([
            leading, trailing,
            column.leadingAnchor.constraint(greaterThanOrEqualTo: contentView.leadingAnchor, constant: Metrics.gutter),
            column.widthAnchor.constraint(lessThanOrEqualToConstant: Metrics.proseMaxWidth),
            column.centerXAnchor.constraint(equalTo: contentView.centerXAnchor),
            column.topAnchor.constraint(equalTo: contentView.topAnchor),
            column.bottomAnchor.constraint(equalTo: contentView.bottomAnchor),
        ])
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }
}

/// Assistant answers sit on the paper, no bubble.
final class AssistantCell: ColumnCell {
    private let body = UILabel()
    private let status = UILabel()
    private(set) var messageId: String?

    override init(frame: CGRect) {
        super.init(frame: frame)
        body.numberOfLines = 0
        status.font = Fonts.ui(13)
        status.textColor = Palette.textMuted
        status.numberOfLines = 0
        let stack = UIStackView(arrangedSubviews: [body, status])
        stack.axis = .vertical
        stack.spacing = 6
        stack.translatesAutoresizingMaskIntoConstraints = false
        column.addSubview(stack)
        NSLayoutConstraint.activate([
            stack.leadingAnchor.constraint(equalTo: column.leadingAnchor),
            stack.trailingAnchor.constraint(equalTo: column.trailingAnchor),
            stack.topAnchor.constraint(equalTo: column.topAnchor, constant: 10),
            stack.bottomAnchor.constraint(equalTo: column.bottomAnchor, constant: -14),
        ])
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    func configure(_ m: Message, visibleText: String) {
        messageId = m.id
        setVisibleText(visibleText, streaming: m.status == .generating)
        switch m.status {
        case .generating:
            status.text = visibleText.isEmpty ? "正在想…" : nil
        case .completed:
            status.text = nil
        case .stopped:
            status.text = "已停止"
        case .failed:
            status.text = "没答完：\(m.failureReason ?? "大脑那边出错了")"
        }
        status.isHidden = status.text == nil
    }

    func setVisibleText(_ text: String, streaming: Bool) {
        body.attributedText = ProseStyle.attributed(text)
        body.isHidden = text.isEmpty
        if streaming, !text.isEmpty { status.isHidden = true }
        accessibilityLabel = text
    }
}

/// The user's own message, right aligned in a sunk bubble, with its delivery state.
final class UserCell: ColumnCell {
    private let bubble = UIView()
    private let body = UILabel()
    private let status = UIButton(type: .system)
    var onStatusTap: (() -> Void)?

    override init(frame: CGRect) {
        super.init(frame: frame)
        bubble.backgroundColor = Palette.bubbleUser
        bubble.layer.cornerRadius = Metrics.radiusBubble
        bubble.layer.cornerCurve = .continuous
        bubble.translatesAutoresizingMaskIntoConstraints = false
        body.numberOfLines = 0
        body.font = Fonts.ui(16)
        body.textColor = Palette.textUI
        body.translatesAutoresizingMaskIntoConstraints = false
        bubble.addSubview(body)

        var sc = UIButton.Configuration.plain()
        sc.imagePadding = 4
        sc.contentInsets = .zero
        sc.baseForegroundColor = Palette.textSecondary
        sc.titleTextAttributesTransformer = UIConfigurationTextAttributesTransformer {
            var a = $0
            a.font = Fonts.ui(13)
            return a
        }
        status.configuration = sc
        status.translatesAutoresizingMaskIntoConstraints = false
        status.addAction(UIAction { [weak self] _ in self?.onStatusTap?() }, for: .touchUpInside)

        column.addSubview(bubble)
        column.addSubview(status)
        NSLayoutConstraint.activate([
            bubble.topAnchor.constraint(equalTo: column.topAnchor, constant: 8),
            bubble.trailingAnchor.constraint(equalTo: column.trailingAnchor),
            bubble.leadingAnchor.constraint(greaterThanOrEqualTo: column.leadingAnchor, constant: 48),
            body.topAnchor.constraint(equalTo: bubble.topAnchor, constant: 10),
            body.bottomAnchor.constraint(equalTo: bubble.bottomAnchor, constant: -10),
            body.leadingAnchor.constraint(equalTo: bubble.leadingAnchor, constant: 14),
            body.trailingAnchor.constraint(equalTo: bubble.trailingAnchor, constant: -14),
            status.topAnchor.constraint(equalTo: bubble.bottomAnchor, constant: 4),
            status.trailingAnchor.constraint(equalTo: column.trailingAnchor, constant: -4),
            status.bottomAnchor.constraint(equalTo: column.bottomAnchor, constant: -8),
        ])
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    func configure(text: String, state: OutgoingMessage.State?) {
        body.text = text
        var c = status.configuration
        switch state {
        case nil, .delivered?:
            c?.title = nil
            c?.image = nil
        case .sending?:
            c?.title = "发送中…"
            c?.image = nil
        case .undelivered?:
            c?.title = "未送达 · 点按重发"
            c?.image = UIImage(systemName: "exclamationmark.circle", withConfiguration: UIImage.SymbolConfiguration(pointSize: Metrics.iconChip))
        case .rejected(let reason)?:
            c?.title = "没发出去：\(reason ?? "大脑拒绝了") · 点按删除"
            c?.image = UIImage(systemName: "exclamationmark.circle", withConfiguration: UIImage.SymbolConfiguration(pointSize: Metrics.iconChip))
        }
        status.configuration = c
        let hasStatus = c?.title != nil
        status.isHidden = !hasStatus
        status.isUserInteractionEnabled = state == .undelivered || { if case .rejected = state { return true }; return false }()
        accessibilityLabel = hasStatus ? "\(text)，\(c?.title ?? "")" : text
    }
}

/// The empty new-conversation page.
final class GreetingCell: ColumnCell {
    private let label = UILabel()

    override init(frame: CGRect) {
        super.init(frame: frame)
        label.font = Fonts.prose(23)
        label.textColor = Palette.textProse
        label.textAlignment = .center
        label.numberOfLines = 0
        label.translatesAutoresizingMaskIntoConstraints = false
        column.addSubview(label)
        NSLayoutConstraint.activate([
            label.leadingAnchor.constraint(equalTo: column.leadingAnchor),
            label.trailingAnchor.constraint(equalTo: column.trailingAnchor),
            label.topAnchor.constraint(equalTo: column.topAnchor, constant: 160),
            label.bottomAnchor.constraint(equalTo: column.bottomAnchor, constant: -40),
        ])
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    func configure(_ text: String) { label.text = text }
}
