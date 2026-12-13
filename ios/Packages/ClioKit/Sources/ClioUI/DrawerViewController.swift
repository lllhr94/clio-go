import UIKit

/// The phone sidebar as a push-aside drawer (DESIGN.md §4.5): the conversation
/// becomes a card that slides right, shrinks to 0.94 and gets rounded corners
/// and a scrim; the sidebar slides in from -30% with a reverse scrim.
/// Swipe right anywhere on plain content opens it; vertical drags scroll.
final class DrawerViewController: UIViewController, UIGestureRecognizerDelegate {
    let sidebar: UIViewController
    let content: UIViewController

    private let sidebarScrim = UIView()
    private let card = UIView()
    private let cardScrim = UIView()
    private lazy var pan = UIPanGestureRecognizer(target: self, action: #selector(onPan(_:)))
    private lazy var tapToClose = UITapGestureRecognizer(target: self, action: #selector(onTapCard))

    private(set) var progress: CGFloat = 0
    private var panStartProgress: CGFloat = 0
    private var lastSideOfMidpoint: Bool?
    private var animator: UIViewPropertyAnimator?

    var isOpen: Bool { progress > 0.5 }
    private var reduceMotion: Bool { UIAccessibility.isReduceMotionEnabled }

    init(sidebar: UIViewController, content: UIViewController) {
        self.sidebar = sidebar
        self.content = content
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    private var drawerWidth: CGFloat {
        min(view.bounds.width * Metrics.drawerWidthRatio, Metrics.drawerMaxWidth)
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = Palette.canvas

        addChild(sidebar)
        view.addSubview(sidebar.view)
        sidebar.didMove(toParent: self)

        sidebarScrim.backgroundColor = Palette.scrimDrawerReveal
        sidebarScrim.isUserInteractionEnabled = false
        view.addSubview(sidebarScrim)

        card.backgroundColor = Palette.canvas
        card.layer.cornerCurve = .continuous
        card.layer.shadowColor = UIColor.black.cgColor
        card.layer.shadowOpacity = 0
        card.layer.shadowRadius = 24
        card.layer.shadowOffset = CGSize(width: -4, height: 0)
        view.addSubview(card)

        addChild(content)
        card.addSubview(content.view)
        content.didMove(toParent: self)
        content.view.layer.cornerCurve = .continuous
        content.view.clipsToBounds = true

        cardScrim.backgroundColor = Palette.scrimDrawer
        cardScrim.isUserInteractionEnabled = false
        card.addSubview(cardScrim)

        pan.delegate = self
        view.addGestureRecognizer(pan)
        tapToClose.isEnabled = false
        card.addGestureRecognizer(tapToClose)
        apply(progress: 0)
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        let b = view.bounds
        sidebar.view.bounds = CGRect(origin: .zero, size: CGSize(width: drawerWidth, height: b.height))
        sidebar.view.center = CGPoint(x: drawerWidth / 2, y: b.midY)
        sidebarScrim.frame = b
        card.bounds = CGRect(origin: .zero, size: b.size)
        card.center = CGPoint(x: b.midX, y: b.midY)
        content.view.frame = card.bounds
        cardScrim.frame = card.bounds
        apply(progress: progress)
    }

    // MARK: - Progress

    private func apply(progress p: CGFloat) {
        progress = p
        let w = drawerWidth
        let clamped = min(max(p, 0), 1)
        if reduceMotion {
            sidebar.view.transform = .identity
            sidebar.view.alpha = clamped
            card.transform = clamped > 0.5 ? CGAffineTransform(translationX: w, y: 0) : .identity
            card.alpha = 1
        } else {
            sidebar.view.alpha = 1
            sidebar.view.transform = CGAffineTransform(translationX: -0.3 * w * (1 - clamped), y: 0)
            let scale = 1 - (1 - Metrics.drawerCardScale) * clamped
            // The card's left edge lands at the drawer's right edge.
            let tx = p * w - (1 - scale) * view.bounds.width / 2
            card.transform = CGAffineTransform(translationX: tx, y: 0).scaledBy(x: scale, y: scale)
        }
        sidebarScrim.alpha = 1 - clamped
        cardScrim.alpha = clamped
        let radius = Metrics.drawerCardRadius * clamped
        content.view.layer.cornerRadius = radius
        card.layer.cornerRadius = radius
        card.layer.shadowOpacity = Float(0.18 * clamped)
        tapToClose.isEnabled = clamped > 0.99
        content.view.isUserInteractionEnabled = clamped < 0.01
    }

    func setOpen(_ open: Bool, animated: Bool = true, velocity: CGFloat = 0) {
        animator?.stopAnimation(true)
        let target: CGFloat = open ? 1 : 0
        if open { view.endEditing(true) }
        guard animated else {
            apply(progress: target)
            return
        }
        let duration = reduceMotion ? 0.2 : 0.28
        let a = UIViewPropertyAnimator(duration: duration, dampingRatio: reduceMotion ? 1 : 0.98) {
            self.apply(progress: target)
        }
        a.addCompletion { [weak self] _ in
            Haptics.light()
            self?.animator = nil
        }
        animator = a
        a.startAnimation()
    }

    func toggle() { setOpen(!isOpen) }

    @objc private func onTapCard() { setOpen(false) }

    // MARK: - Gesture

    @objc private func onPan(_ g: UIPanGestureRecognizer) {
        let w = max(drawerWidth, 1)
        switch g.state {
        case .began:
            animator?.stopAnimation(true)
            animator = nil
            panStartProgress = progress
            lastSideOfMidpoint = progress > 0.5
            cancelOtherScrolling(g)
        case .changed:
            var p = panStartProgress + g.translation(in: view).x / w
            if p > 1 { p = 1 + (p - 1) * 0.15 } // rubber band past fully open
            p = max(0, p)
            let side = p > 0.5
            if side != lastSideOfMidpoint { Haptics.selection() }
            lastSideOfMidpoint = side
            apply(progress: p)
        case .ended, .cancelled:
            let v = g.velocity(in: view).x
            let open: Bool = abs(v) > 500 ? v > 0 : progress > 0.5
            setOpen(open, velocity: v)
        default:
            break
        }
    }

    private func cancelOtherScrolling(_ g: UIGestureRecognizer) {
        guard let location = g.view.map({ g.location(in: $0) }),
              let hit = view.hitTest(location, with: nil) else { return }
        var v: UIView? = hit
        while let current = v {
            if let scroll = current as? UIScrollView {
                scroll.panGestureRecognizer.isEnabled = false
                scroll.panGestureRecognizer.isEnabled = true
            }
            v = current.superview
        }
    }

    func gestureRecognizerShouldBegin(_ g: UIGestureRecognizer) -> Bool {
        guard g === pan else { return true }
        let v = pan.velocity(in: view)
        guard abs(v.x) > abs(v.y) * 1.2 else { return false } // vertical drags scroll the list
        if progress < 0.01 { return v.x > 0 }
        return true
    }

    func gestureRecognizer(_ g: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
        guard g === pan, progress < 0.01 else { return true }
        // Never start from controls, text input or horizontally scrollable content.
        var v: UIView? = touch.view
        while let current = v, current !== view {
            if current is UIControl || current is UITextView || current is UITextField { return false }
            if let scroll = current as? UIScrollView, scroll.contentSize.width > scroll.bounds.width + 1 { return false }
            if current.accessibilityIdentifier == "drawer.blocker" { return false }
            v = current.superview
        }
        return true
    }

    func gestureRecognizer(_ g: UIGestureRecognizer, shouldRecognizeSimultaneouslyWith other: UIGestureRecognizer) -> Bool {
        other.view is UIScrollView
    }
}
