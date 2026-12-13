import ClioCore
import QuartzCore
import UIKit

/// One conversation: UICollectionView transcript, smooth streamed reveal, stop
/// button, undelivered messages, and a plain-words banner when disconnected.
final class ChatViewController: UIViewController, UICollectionViewDelegate {
    enum Item: Hashable {
        case greeting
        case message(String)
        case outgoing(String)
    }

    private let model: AppModel
    var onMenu: (() -> Void)?
    var onNewChat: (() -> Void)?
    var onSessionCreated: ((String) -> Void)?

    private var collectionView: UICollectionView!
    private var dataSource: UICollectionViewDiffableDataSource<Int, Item>!
    private let composer = ComposerView()
    private let banner = BannerView()
    private let titleButton = UIButton(type: .system)
    private var listenToken: UUID?

    private var messages: [String: Message] = [:]
    private var outgoing: [String: OutgoingMessage] = [:]
    private var lastItems: [Item] = []
    private var pendingNewSessionSendId: String?
    private let reveal = RevealDriver()
    private var flick = ClioFlickAccelerator()
    private var errorClearTask: Task<Void, Never>?

    init(model: AppModel) {
        self.model = model
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = Palette.canvas
        buildList()
        buildChrome()
        reveal.onTick = { [weak self] id, text in self?.revealTick(messageId: id, text: text) }
        listenToken = model.listen { [weak self] state in self?.render(state) }
    }

    // MARK: - Layout

    private func buildList() {
        let size = NSCollectionLayoutSize(widthDimension: .fractionalWidth(1), heightDimension: .estimated(80))
        let item = NSCollectionLayoutItem(layoutSize: size)
        let group = NSCollectionLayoutGroup.vertical(layoutSize: size, subitems: [item])
        let section = NSCollectionLayoutSection(group: group)
        let layout = UICollectionViewCompositionalLayout(section: section)

        collectionView = UICollectionView(frame: .zero, collectionViewLayout: layout)
        collectionView.backgroundColor = .clear
        collectionView.delegate = self
        collectionView.keyboardDismissMode = .interactive
        collectionView.alwaysBounceVertical = true
        collectionView.selfSizingInvalidation = .enabledIncludingConstraints
        collectionView.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(collectionView)
        NSLayoutConstraint.activate([
            collectionView.topAnchor.constraint(equalTo: view.topAnchor),
            collectionView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            collectionView.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            collectionView.bottomAnchor.constraint(equalTo: view.bottomAnchor),
        ])

        let assistant = UICollectionView.CellRegistration<AssistantCell, String> { [weak self] cell, _, id in
            guard let self, let m = self.messages[id] else { return }
            cell.configure(m, visibleText: self.visibleText(for: m))
        }
        let user = UICollectionView.CellRegistration<UserCell, Item> { [weak self] cell, _, item in
            guard let self else { return }
            switch item {
            case .message(let id):
                cell.configure(text: self.messages[id]?.text ?? "", state: nil)
                cell.onStatusTap = nil
            case .outgoing(let id):
                guard let o = self.outgoing[id] else { return }
                cell.configure(text: o.text, state: o.state)
                cell.onStatusTap = { [weak self] in self?.tapOutgoing(id) }
            case .greeting:
                break
            }
        }
        let greeting = UICollectionView.CellRegistration<GreetingCell, Item> { cell, _, _ in
            cell.configure(Greeting.line())
        }
        dataSource = UICollectionViewDiffableDataSource(collectionView: collectionView) { [weak self] cv, ip, item in
            switch item {
            case .greeting:
                return cv.dequeueConfiguredReusableCell(using: greeting, for: ip, item: item)
            case .message(let id):
                if self?.messages[id]?.role == .assistant {
                    return cv.dequeueConfiguredReusableCell(using: assistant, for: ip, item: id)
                }
                return cv.dequeueConfiguredReusableCell(using: user, for: ip, item: item)
            case .outgoing:
                return cv.dequeueConfiguredReusableCell(using: user, for: ip, item: item)
            }
        }
    }

    private func buildChrome() {
        let menu = GlassButton(symbol: "line.3.horizontal", label: "会话列表")
        menu.addAction(UIAction { [weak self] _ in self?.onMenu?() }, for: .touchUpInside)
        let newChat = GlassButton(symbol: "square.and.pencil", label: "新对话")
        newChat.addAction(UIAction { [weak self] _ in self?.onNewChat?() }, for: .touchUpInside)

        var tc = UIButton.Configuration.glass()
        tc.cornerStyle = .capsule
        tc.baseForegroundColor = Palette.textProse
        tc.titleLineBreakMode = .byTruncatingTail
        tc.contentInsets = NSDirectionalEdgeInsets(top: 0, leading: 16, bottom: 0, trailing: 16)
        tc.titleTextAttributesTransformer = UIConfigurationTextAttributesTransformer {
            var a = $0
            a.font = Fonts.ui(15.5, weight: .medium)
            return a
        }
        titleButton.configuration = tc
        titleButton.isUserInteractionEnabled = false
        titleButton.translatesAutoresizingMaskIntoConstraints = false

        let edge = TopEdgeFade()
        edge.isUserInteractionEnabled = false
        edge.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(edge)

        for v in [menu, newChat, titleButton] as [UIView] {
            v.accessibilityIdentifier = "drawer.blocker"
            view.addSubview(v)
        }
        banner.translatesAutoresizingMaskIntoConstraints = false
        banner.isHidden = true
        view.addSubview(banner)

        composer.translatesAutoresizingMaskIntoConstraints = false
        composer.accessibilityIdentifier = "drawer.blocker"
        composer.onSend = { [weak self] text in self?.send(text) }
        composer.onStop = { [weak self] in self?.stop() }
        view.addSubview(composer)

        let safe = view.safeAreaLayoutGuide
        NSLayoutConstraint.activate([
            edge.topAnchor.constraint(equalTo: view.topAnchor),
            edge.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            edge.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            edge.bottomAnchor.constraint(equalTo: menu.bottomAnchor, constant: 16),

            menu.topAnchor.constraint(equalTo: safe.topAnchor, constant: 4),
            menu.leadingAnchor.constraint(equalTo: view.leadingAnchor, constant: 16),
            newChat.centerYAnchor.constraint(equalTo: menu.centerYAnchor),
            newChat.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -16),
            titleButton.centerYAnchor.constraint(equalTo: menu.centerYAnchor),
            titleButton.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            titleButton.heightAnchor.constraint(equalToConstant: Metrics.controlFloat),
            titleButton.leadingAnchor.constraint(greaterThanOrEqualTo: menu.trailingAnchor, constant: 10),

            banner.topAnchor.constraint(equalTo: menu.bottomAnchor, constant: 10),
            banner.leadingAnchor.constraint(equalTo: view.leadingAnchor, constant: 16),
            banner.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -16),

            composer.leadingAnchor.constraint(equalTo: view.leadingAnchor, constant: 12),
            composer.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -12),
            composer.bottomAnchor.constraint(equalTo: view.keyboardLayoutGuide.topAnchor, constant: -8),
        ])
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let top = (banner.isHidden ? 0 : banner.frame.height + 10) + view.safeAreaInsets.top + Metrics.controlFloat + 12
        let bottom = max(0, view.bounds.height - composer.frame.minY) + 12 - view.safeAreaInsets.bottom
        let insets = UIEdgeInsets(top: top - view.safeAreaInsets.top, left: 0, bottom: bottom, right: 0)
        if collectionView.contentInset != insets {
            let pinned = isNearBottom
            collectionView.contentInset = insets
            collectionView.verticalScrollIndicatorInsets = insets
            if pinned { scrollToBottom(animated: false) }
        }
    }

    // MARK: - Rendering

    private func render(_ state: ClientState) {
        guard dataSource != nil else { return }
        let sessionId = model.currentSessionId

        // A new conversation picks up its id once the brain echoes our first message.
        if sessionId == nil, let pending = pendingNewSessionSendId,
           let echo = state.messages.values.lazy.flatMap({ $0 }).first(where: { $0.clientId == pending }) {
            pendingNewSessionSendId = nil
            onSessionCreated?(echo.sessionId)
            return
        }

        let list = sessionId.flatMap { state.messages[$0] } ?? []
        let out = state.outbox(for: sessionId)
        let oldMessages = messages
        let oldOutgoing = outgoing
        messages = Dictionary(list.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
        outgoing = Dictionary(out.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })

        for m in list where m.role == .assistant {
            reveal.update(messageId: m.id, text: m.text, streaming: m.status == .streaming,
                          isNew: oldMessages[m.id] == nil && m.status == .streaming)
        }

        var items: [Item] = list.map { .message($0.id) } + out.map { .outgoing($0.id) }
        if items.isEmpty { items = [.greeting] }

        let changed = items.filter { item in
            switch item {
            case .message(let id): oldMessages[id] != nil && oldMessages[id] != messages[id]
            case .outgoing(let id): oldOutgoing[id] != nil && oldOutgoing[id] != outgoing[id]
            case .greeting: false
            }
        }
        let pinned = isNearBottom
        var snap = NSDiffableDataSourceSnapshot<Int, Item>()
        snap.appendSections([0])
        snap.appendItems(items)
        snap.reconfigureItems(changed.filter { items.contains($0) })
        let firstLoad = lastItems.isEmpty || lastItems == [.greeting]
        lastItems = items
        dataSource.apply(snap, animatingDifferences: !firstLoad && view.window != nil) { [weak self] in
            if pinned || firstLoad { self?.scrollToBottom(animated: false) }
        }

        // Chrome
        let title = sessionId.flatMap { state.sessions[$0]?.title }
        titleButton.configuration?.title = (title?.isEmpty == false ? title : nil) ?? "新对话"
        let working = sessionId.map { id in
            state.sessions[id]?.state == "working" || list.contains { $0.role == .assistant && $0.status == .streaming }
        } ?? false
        composer.action = working ? .stop : .send(enabled: state.canWrite)

        let notice = state.lastError ?? model.connectionNotice
        let wasHidden = banner.isHidden
        banner.isHidden = notice == nil
        banner.text = notice
        if wasHidden != banner.isHidden { view.setNeedsLayout() }
        if state.lastError != nil { scheduleErrorClear() }
    }

    private func visibleText(for m: Message) -> String {
        reveal.visibleText(messageId: m.id) ?? m.text
    }

    private func revealTick(messageId: String, text: String) {
        guard let ip = dataSource.indexPath(for: .message(messageId)),
              let cell = collectionView.cellForItem(at: ip) as? AssistantCell,
              cell.messageId == messageId
        else { return }
        let pinned = isNearBottom
        cell.setVisibleText(text, streaming: messages[messageId]?.status == .streaming)
        if pinned {
            collectionView.layoutIfNeeded()
            scrollToBottom(animated: false)
        }
    }

    private func scheduleErrorClear() {
        errorClearTask?.cancel()
        errorClearTask = Task { [weak self] in
            try? await Task.sleep(for: .seconds(4))
            guard !Task.isCancelled else { return }
            self?.model.client?.clearError()
        }
    }

    // MARK: - Scrolling

    private var isNearBottom: Bool {
        guard let cv = collectionView else { return true }
        let visibleBottom = cv.contentOffset.y + cv.bounds.height - cv.adjustedContentInset.bottom
        return visibleBottom >= cv.contentSize.height - 48
    }

    private func scrollToBottom(animated: Bool) {
        guard let cv = collectionView, !cv.isTracking else { return }
        let y = max(-cv.adjustedContentInset.top,
                    cv.contentSize.height - cv.bounds.height + cv.adjustedContentInset.bottom)
        cv.setContentOffset(CGPoint(x: 0, y: y), animated: animated)
    }

    func scrollViewWillBeginDragging(_ scrollView: UIScrollView) {
        flick.beginTouchTracking(at: CACurrentMediaTime())
        flick.beginGesture()
    }

    func scrollViewDidScroll(_ scrollView: UIScrollView) {
        guard scrollView.isTracking else { return }
        let pan = scrollView.panGestureRecognizer
        flick.notePanSample(recognizerVelocityPtPerSec: pan.velocity(in: scrollView),
                            cumulativeTranslation: pan.translation(in: scrollView))
    }

    func scrollViewWillEndDragging(_ scrollView: UIScrollView, withVelocity velocity: CGPoint,
                                   targetContentOffset: UnsafeMutablePointer<CGPoint>) {
        let outcome = flick.release(recognizerVelocityPtPerSec: scrollView.panGestureRecognizer.velocity(in: scrollView),
                                    at: CACurrentMediaTime())
        let inset = scrollView.adjustedContentInset
        if let y = ClioFlickAccelerator.boostedTargetOffsetY(
            outcome: outcome,
            currentOffsetY: scrollView.contentOffset.y,
            defaultTargetOffsetY: targetContentOffset.pointee.y,
            minOffsetY: -inset.top,
            maxOffsetY: scrollView.contentSize.height - scrollView.bounds.height + inset.bottom,
            reduceMotion: UIAccessibility.isReduceMotionEnabled) {
            targetContentOffset.pointee.y = y
        }
    }

    func scrollViewDidEndDragging(_ scrollView: UIScrollView, willDecelerate decelerate: Bool) {
        if !decelerate { flick.resetAfterDecelerationEnded() }
    }

    func scrollViewDidEndDecelerating(_ scrollView: UIScrollView) {
        flick.resetAfterDecelerationEnded()
    }

    // MARK: - Actions

    private func send(_ text: String) {
        guard let client = model.client else { return show("还没配对") }
        do {
            let id = try client.send(text: text, sessionId: model.currentSessionId)
            if model.currentSessionId == nil { pendingNewSessionSendId = id }
            composer.text = ""
        } catch let e as PlainWordsError {
            show(e.plainWords)
        } catch {
            show(error.localizedDescription)
        }
    }

    private func stop() {
        guard let id = model.currentSessionId, let client = model.client else { return }
        do { try client.stopTurn(sessionId: id) } catch let e as PlainWordsError { show(e.plainWords) } catch {}
    }

    private func tapOutgoing(_ id: String) {
        guard let o = outgoing[id], let client = model.client else { return }
        switch o.state {
        case .undelivered:
            let sheet = UIAlertController(title: "这条没送达", message: "大脑没有确认收到。重发会用同一个编号，大脑不会做两遍。", preferredStyle: .actionSheet)
            sheet.addAction(UIAlertAction(title: "重发", style: .default) { [weak self] _ in
                do { try client.resend(id: id) } catch let e as PlainWordsError { self?.show(e.plainWords) } catch {}
            })
            sheet.addAction(UIAlertAction(title: "不要了", style: .default) { _ in client.discard(id: id) })
            sheet.addAction(UIAlertAction(title: "取消", style: .cancel))
            present(sheet, animated: true)
        case .rejected:
            client.discard(id: id)
        default:
            break
        }
    }

    private func show(_ message: String) {
        banner.text = message
        banner.isHidden = false
        view.setNeedsLayout()
        errorClearTask?.cancel()
        errorClearTask = Task { [weak self] in
            try? await Task.sleep(for: .seconds(4))
            guard let self, !Task.isCancelled else { return }
            self.render(self.model.state)
        }
    }

    /// Switches to another conversation (or a new one with `nil`).
    func showSession(_ id: String?) {
        pendingNewSessionSendId = nil
        lastItems = []
        reveal.reset()
        render(model.state)
    }

    func focusComposer() { composer.textView.becomeFirstResponder() }
}

/// Smooths streamed text with the Telegram reveal controller: deltas arrive in
/// bursts, the visible text advances every frame at the predicted rate.
@MainActor
final class RevealDriver {
    private final class Entry {
        let controller: TextRevealController
        var text: String
        var characters: [Character]
        var revealed: Int

        init(text: String, startRevealed: Int) {
            self.text = text
            characters = Array(text)
            revealed = startRevealed
            controller = TextRevealController(initialRevealedCount: startRevealed, initialLength: characters.count)
        }
    }

    private var entries: [String: Entry] = [:]
    private var link: CADisplayLink?
    var onTick: ((String, String) -> Void)?

    func update(messageId: String, text: String, streaming: Bool, isNew: Bool) {
        if let e = entries[messageId] {
            if e.text != text {
                e.text = text
                e.characters = Array(text)
                e.controller.observeUpdate(latestLength: e.characters.count, at: CACurrentMediaTime())
            }
            if !streaming { e.controller.finalize(finalLength: e.characters.count) }
        } else if streaming, !UIAccessibility.isReduceMotionEnabled {
            // Text already on screen when we joined late shows at once.
            let e = Entry(text: text, startRevealed: isNew ? 0 : Array(text).count)
            e.controller.observeUpdate(latestLength: e.characters.count, at: CACurrentMediaTime())
            entries[messageId] = e
        }
        ensureLink()
    }

    func visibleText(messageId: String) -> String? {
        guard let e = entries[messageId] else { return nil }
        return String(e.characters.prefix(e.revealed))
    }

    func reset() {
        entries = [:]
        link?.invalidate()
        link = nil
    }

    private func ensureLink() {
        if entries.isEmpty {
            link?.invalidate()
            link = nil
        } else if link == nil {
            let l = CADisplayLink(target: self, selector: #selector(tick(_:)))
            l.preferredFrameRateRange = CAFrameRateRange(minimum: 60, maximum: 120, preferred: 120)
            l.add(to: .main, forMode: .common)
            link = l
        }
    }

    @objc private func tick(_ l: CADisplayLink) {
        let now = CACurrentMediaTime()
        for (id, e) in entries {
            let (count, done) = e.controller.tick(now: now)
            if count != e.revealed {
                e.revealed = count
                onTick?(id, String(e.characters.prefix(count)))
            }
            if done {
                entries[id] = nil
                onTick?(id, e.text)
            }
        }
        ensureLink()
    }
}

final class BannerView: UIView {
    private let label = UILabel()
    private let icon = UIImageView(image: UIImage(systemName: "exclamationmark.triangle"))

    var text: String? {
        get { label.text }
        set {
            label.text = newValue
            accessibilityLabel = newValue
        }
    }

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = Palette.elevated
        layer.cornerRadius = 16
        layer.cornerCurve = .continuous
        layer.borderWidth = 0.5
        layer.borderColor = Palette.hairline.cgColor
        label.font = Fonts.ui(14)
        label.textColor = Palette.textUI
        label.numberOfLines = 0
        icon.tintColor = Palette.textUI
        icon.preferredSymbolConfiguration = UIImage.SymbolConfiguration(pointSize: Metrics.iconChip)
        icon.setContentHuggingPriority(.required, for: .horizontal)
        let stack = UIStackView(arrangedSubviews: [icon, label])
        stack.spacing = 8
        stack.alignment = .firstBaseline
        stack.translatesAutoresizingMaskIntoConstraints = false
        addSubview(stack)
        NSLayoutConstraint.activate([
            stack.leadingAnchor.constraint(equalTo: leadingAnchor, constant: 14),
            stack.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -14),
            stack.topAnchor.constraint(equalTo: topAnchor, constant: 10),
            stack.bottomAnchor.constraint(equalTo: bottomAnchor, constant: -10),
        ])
        isAccessibilityElement = true
        accessibilityTraits = .staticText
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override func traitCollectionDidChange(_ previous: UITraitCollection?) {
        super.traitCollectionDidChange(previous)
        layer.borderColor = Palette.hairline.resolvedColor(with: traitCollection).cgColor
    }
}

/// Paper fade behind the floating top controls so scrolled text never shows through.
final class TopEdgeFade: UIView {
    override class var layerClass: AnyClass { CAGradientLayer.self }

    override init(frame: CGRect) {
        super.init(frame: frame)
        update()
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override func traitCollectionDidChange(_ previous: UITraitCollection?) {
        super.traitCollectionDidChange(previous)
        update()
    }

    private func update() {
        guard let g = layer as? CAGradientLayer else { return }
        let c = Palette.canvas.resolvedColor(with: traitCollection)
        g.colors = [c.cgColor, c.cgColor, c.withAlphaComponent(0).cgColor]
        g.locations = [0, 0.6, 1]
    }
}

/// Greeting on an empty conversation (DESIGN.md §4.7). Plain, warm, no exclamation marks.
enum Greeting {
    static func line(now: Date = Date()) -> String {
        let h = Calendar.current.component(.hour, from: now)
        switch h {
        case 5..<11: return "早上好，今天想做点什么？"
        case 11..<14: return "中午好，想聊点什么？"
        case 14..<18: return "下午好，有什么要我看的？"
        case 18..<23: return "晚上好，慢慢说。"
        default: return "夜深了，有事就说。"
        }
    }
}
