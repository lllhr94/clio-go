import UIKit

/// Bottom glass input (DESIGN.md §6.1): grows to five lines, 36 pt send / stop
/// button. Text stays here until it is actually handed to the brain.
final class ComposerView: UIView, UITextViewDelegate {
    enum Action: Equatable {
        case send(enabled: Bool)
        case stop
    }

    let textView = UITextView()
    private let placeholder = UILabel()
    private let button = UIButton(type: .system)
    private let glass = UIVisualEffectView(effect: UIGlassEffect())
    private var heightConstraint: NSLayoutConstraint!

    var onSend: ((String) -> Void)?
    var onStop: (() -> Void)?
    var action: Action = .send(enabled: true) { didSet { updateButton() } }

    override init(frame: CGRect) {
        super.init(frame: frame)
        glass.layer.cornerRadius = 24
        glass.layer.cornerCurve = .continuous
        glass.clipsToBounds = true
        glass.translatesAutoresizingMaskIntoConstraints = false
        addSubview(glass)

        textView.font = Fonts.ui(17)
        textView.textColor = Palette.textUI
        textView.backgroundColor = .clear
        textView.delegate = self
        textView.isScrollEnabled = false
        textView.textContainerInset = UIEdgeInsets(top: 12, left: 4, bottom: 12, right: 4)
        textView.translatesAutoresizingMaskIntoConstraints = false
        textView.accessibilityLabel = "输入框"

        placeholder.text = "说点什么"
        placeholder.font = Fonts.ui(17)
        placeholder.textColor = Palette.textMuted
        placeholder.translatesAutoresizingMaskIntoConstraints = false
        placeholder.isAccessibilityElement = false

        button.translatesAutoresizingMaskIntoConstraints = false
        button.addAction(UIAction { [weak self] _ in self?.tapped() }, for: .touchUpInside)

        glass.contentView.addSubview(textView)
        glass.contentView.addSubview(placeholder)
        glass.contentView.addSubview(button)

        heightConstraint = textView.heightAnchor.constraint(equalToConstant: 46)
        NSLayoutConstraint.activate([
            glass.topAnchor.constraint(equalTo: topAnchor),
            glass.bottomAnchor.constraint(equalTo: bottomAnchor),
            glass.leadingAnchor.constraint(equalTo: leadingAnchor),
            glass.trailingAnchor.constraint(equalTo: trailingAnchor),
            textView.leadingAnchor.constraint(equalTo: glass.contentView.leadingAnchor, constant: 14),
            textView.topAnchor.constraint(equalTo: glass.contentView.topAnchor, constant: 1),
            textView.bottomAnchor.constraint(equalTo: glass.contentView.bottomAnchor, constant: -1),
            heightConstraint,
            button.leadingAnchor.constraint(equalTo: textView.trailingAnchor, constant: 6),
            button.trailingAnchor.constraint(equalTo: glass.contentView.trailingAnchor, constant: -6),
            button.bottomAnchor.constraint(equalTo: glass.contentView.bottomAnchor, constant: -6),
            button.widthAnchor.constraint(equalToConstant: Metrics.controlInline),
            button.heightAnchor.constraint(equalToConstant: Metrics.controlInline),
            placeholder.leadingAnchor.constraint(equalTo: textView.leadingAnchor, constant: 9),
            placeholder.centerYAnchor.constraint(equalTo: textView.centerYAnchor),
        ])
        updateButton()
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    var text: String {
        get { textView.text ?? "" }
        set {
            textView.text = newValue
            textViewDidChange(textView)
        }
    }

    func textViewDidChange(_ textView: UITextView) {
        placeholder.isHidden = !textView.text.isEmpty
        let line = textView.font?.lineHeight ?? 20
        let maxHeight = line * 5 + 24
        let fitting = textView.sizeThatFits(CGSize(width: textView.bounds.width, height: .greatestFiniteMagnitude)).height
        let h = min(max(46, fitting), maxHeight)
        textView.isScrollEnabled = fitting > maxHeight
        if abs(heightConstraint.constant - h) > 0.5 {
            heightConstraint.constant = h
            superview?.layoutIfNeeded()
        }
        updateButton()
    }

    private var hasText: Bool { !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }

    private func updateButton() {
        var c = UIButton.Configuration.filled()
        c.cornerStyle = .capsule
        switch action {
        case .stop:
            c.image = UIImage(systemName: "stop.fill", withConfiguration: UIImage.SymbolConfiguration(pointSize: Metrics.iconInline - 6))
            c.baseBackgroundColor = Palette.stopBG
            c.baseForegroundColor = Palette.stopFG
            c.background.strokeColor = Palette.stopBorder
            c.background.strokeWidth = 1
            button.accessibilityLabel = "停止"
        case .send(let enabled):
            let ready = enabled && hasText
            c.image = UIImage(systemName: "arrow.up", withConfiguration: UIImage.SymbolConfiguration(pointSize: Metrics.iconInline - 2, weight: .semibold))
            c.baseBackgroundColor = ready ? Palette.primaryBG : Palette.disabledBG
            c.baseForegroundColor = ready ? Palette.primaryFG : Palette.disabledFG
            button.accessibilityLabel = "发送"
        }
        button.configuration = c
    }

    private func tapped() {
        switch action {
        case .stop: onStop?()
        case .send: if hasText { onSend?(text) }
        }
    }
}
