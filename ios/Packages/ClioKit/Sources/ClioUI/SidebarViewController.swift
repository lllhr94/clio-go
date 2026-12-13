import ClioCore
import UIKit

/// The conversation list (DESIGN.md §4.5, docs/research/taotu/sidebar.html):
/// serif wordmark, glass search button, assistant filter capsule, a collapsible
/// 「进行中」 group, time groups, airy 50 pt rows without separators, and a
/// paper fade under the avatar and 「新对话」 capsule.
final class SidebarViewController: UIViewController, UICollectionViewDelegate, UISearchTextFieldDelegate {
    enum Section: Hashable {
        case inProgress
        case group(String)
    }

    private let model: AppModel
    var onSelect: ((String?) -> Void)?
    var onOpenSettings: (() -> Void)?

    private var collectionView: UICollectionView!
    private var dataSource: UICollectionViewDiffableDataSource<Section, String>!
    private var sessions: [String: Session] = [:]
    private var inProgressCollapsed = false
    private var filterText = ""
    private var assistantFilter: String?
    private let searchField = UISearchTextField()
    private let searchButton = GlassButton(symbol: "magnifyingglass", label: "搜索会话")
    private let filterButton = UIButton(type: .system)
    private var listenToken: UUID?

    init(model: AppModel) {
        self.model = model
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = Palette.canvas
        buildHeader()
        buildList()
        buildFooter()
        listenToken = model.listen { [weak self] state in self?.reload(state) }
    }

    // MARK: - Header

    private let header = UIStackView()

    private func buildHeader() {
        let brand = UILabel()
        brand.text = "Clio"
        brand.font = Fonts.brand()
        brand.textColor = Palette.textProse
        brand.accessibilityTraits = .header

        searchButton.addAction(UIAction { [weak self] _ in self?.toggleSearch() }, for: .touchUpInside)

        let top = UIStackView(arrangedSubviews: [brand, UIView(), searchButton])
        top.alignment = .center

        searchField.placeholder = "搜索会话"
        searchField.font = Fonts.ui(14)
        searchField.delegate = self
        searchField.isHidden = true
        searchField.backgroundColor = Palette.sunk
        searchField.layer.cornerRadius = Metrics.controlInline / 2
        searchField.clipsToBounds = true
        searchField.addAction(UIAction { [weak self] _ in
            self?.filterText = self?.searchField.text ?? ""
            self?.reload(self?.model.state ?? ClientState())
        }, for: .editingChanged)
        searchField.heightAnchor.constraint(equalToConstant: Metrics.controlInline).isActive = true

        var fc = UIButton.Configuration.glass()
        fc.title = "全部助手"
        fc.image = UIImage(systemName: "chevron.down", withConfiguration: UIImage.SymbolConfiguration(pointSize: Metrics.iconChip))
        fc.imagePlacement = .trailing
        fc.imagePadding = 6
        fc.baseForegroundColor = Palette.textUI
        fc.cornerStyle = .capsule
        fc.titleTextAttributesTransformer = UIConfigurationTextAttributesTransformer {
            var a = $0
            a.font = Fonts.ui(13)
            return a
        }
        filterButton.configuration = fc
        filterButton.showsMenuAsPrimaryAction = true
        filterButton.heightAnchor.constraint(equalToConstant: Metrics.controlInline).isActive = true
        let filterRow = UIStackView(arrangedSubviews: [filterButton, UIView()])

        header.axis = .vertical
        header.spacing = 12
        header.addArrangedSubview(top)
        header.addArrangedSubview(searchField)
        header.addArrangedSubview(filterRow)
        header.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(header)
        NSLayoutConstraint.activate([
            header.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor, constant: 8),
            header.leadingAnchor.constraint(equalTo: view.leadingAnchor, constant: Metrics.gutter),
            header.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -16),
        ])
    }

    private func toggleSearch() {
        let show = searchField.isHidden
        UIView.animate(withDuration: 0.25) {
            self.searchField.isHidden = !show
            self.header.layoutIfNeeded()
        }
        if show {
            searchField.becomeFirstResponder()
        } else {
            searchField.text = ""
            filterText = ""
            searchField.resignFirstResponder()
            reload(model.state)
        }
    }

    func textFieldShouldReturn(_ textField: UITextField) -> Bool {
        textField.resignFirstResponder()
        return true
    }

    private func updateFilterMenu() {
        let ids = Set(sessions.values.compactMap(\.assistantId)).sorted()
        var actions = [UIAction(title: "全部助手", state: assistantFilter == nil ? .on : .off) { [weak self] _ in
            self?.assistantFilter = nil
            self?.reload(self?.model.state ?? ClientState())
        }]
        for id in ids {
            actions.append(UIAction(title: id, state: assistantFilter == id ? .on : .off) { [weak self] _ in
                self?.assistantFilter = id
                self?.reload(self?.model.state ?? ClientState())
            })
        }
        filterButton.menu = UIMenu(children: actions)
        filterButton.configuration?.title = assistantFilter ?? "全部助手"
    }

    // MARK: - List

    private func buildList() {
        var config = UICollectionLayoutListConfiguration(appearance: .plain)
        config.showsSeparators = false
        config.backgroundColor = .clear
        config.headerMode = .supplementary
        config.headerTopPadding = 24
        let layout = UICollectionViewCompositionalLayout.list(using: config)
        collectionView = UICollectionView(frame: .zero, collectionViewLayout: layout)
        collectionView.backgroundColor = .clear
        collectionView.delegate = self
        collectionView.contentInset.bottom = 120
        collectionView.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(collectionView)
        NSLayoutConstraint.activate([
            collectionView.topAnchor.constraint(equalTo: header.bottomAnchor, constant: 4),
            collectionView.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            collectionView.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            collectionView.bottomAnchor.constraint(equalTo: view.bottomAnchor),
        ])

        let cell = UICollectionView.CellRegistration<SessionRowCell, String> { [weak self] cell, _, id in
            guard let self, let s = self.sessions[id] else { return }
            cell.configure(session: s, selected: s.id == self.model.currentSessionId)
        }
        dataSource = UICollectionViewDiffableDataSource(collectionView: collectionView) { cv, ip, id in
            cv.dequeueConfiguredReusableCell(using: cell, for: ip, item: id)
        }
        let headerReg = UICollectionView.SupplementaryRegistration<GroupHeaderView>(
            elementKind: UICollectionView.elementKindSectionHeader
        ) { [weak self] view, _, ip in
            guard let self, let section = self.dataSource.sectionIdentifier(for: ip.section) else { return }
            switch section {
            case .inProgress:
                view.configure(title: "进行中", collapsible: true, collapsed: self.inProgressCollapsed) { [weak self] in
                    guard let self else { return }
                    self.inProgressCollapsed.toggle()
                    self.reload(self.model.state)
                }
            case .group(let title):
                view.configure(title: title, collapsible: false, collapsed: false, onTap: nil)
            }
        }
        dataSource.supplementaryViewProvider = { cv, kind, ip in
            cv.dequeueConfiguredReusableSupplementary(using: headerReg, for: ip)
        }
    }

    private func reload(_ state: ClientState) {
        guard dataSource != nil else { return }
        sessions = state.sessions
        updateFilterMenu()
        var list = state.sortedSessions
        if let a = assistantFilter { list = list.filter { $0.assistantId == a } }
        if !filterText.isEmpty { list = list.filter { $0.title.localizedCaseInsensitiveContains(filterText) } }

        var snap = NSDiffableDataSourceSnapshot<Section, String>()
        let working = list.filter(\.isInProgress)
        if !working.isEmpty {
            snap.appendSections([.inProgress])
            if !inProgressCollapsed { snap.appendItems(working.map(\.id), toSection: .inProgress) }
        }
        var groups: [(String, [String])] = []
        for s in list where !s.isInProgress {
            let g = TimeLabels.group(forMillis: s.updatedAt)
            if groups.last?.0 == g { groups[groups.count - 1].1.append(s.id) } else { groups.append((g, [s.id])) }
        }
        for (title, ids) in groups {
            snap.appendSections([.group(title)])
            snap.appendItems(ids, toSection: .group(title))
        }
        snap.reconfigureItems(snap.itemIdentifiers)
        dataSource.apply(snap, animatingDifferences: view.window != nil)
    }

    func collectionView(_ collectionView: UICollectionView, didSelectItemAt indexPath: IndexPath) {
        collectionView.deselectItem(at: indexPath, animated: false)
        guard let id = dataSource.itemIdentifier(for: indexPath) else { return }
        onSelect?(id)
    }

    func refreshSelection() { reload(model.state) }

    // MARK: - Footer

    private func buildFooter() {
        let fade = PaperFadeView()
        fade.isUserInteractionEnabled = false
        fade.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(fade)

        let avatar = GlassButton(symbol: "person.crop.circle", label: "设置")
        avatar.addAction(UIAction { [weak self] _ in self?.onOpenSettings?() }, for: .touchUpInside)

        var nc = UIButton.Configuration.filled()
        nc.title = "新对话"
        nc.image = UIImage(systemName: "plus", withConfiguration: UIImage.SymbolConfiguration(pointSize: Metrics.iconFloat - 4, weight: .medium))
        nc.imagePadding = 6
        nc.baseBackgroundColor = Palette.primaryBG
        nc.baseForegroundColor = Palette.primaryFG
        nc.cornerStyle = .capsule
        nc.contentInsets = NSDirectionalEdgeInsets(top: 0, leading: 18, bottom: 0, trailing: 20)
        nc.titleTextAttributesTransformer = UIConfigurationTextAttributesTransformer {
            var a = $0
            a.font = Fonts.ui(14, weight: .semibold)
            return a
        }
        let newChat = UIButton(configuration: nc)
        newChat.addAction(UIAction { [weak self] _ in self?.onSelect?(nil) }, for: .touchUpInside)

        let bar = UIStackView(arrangedSubviews: [avatar, UIView(), newChat])
        bar.alignment = .center
        bar.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(bar)
        NSLayoutConstraint.activate([
            newChat.heightAnchor.constraint(equalToConstant: Metrics.controlFloat),
            bar.leadingAnchor.constraint(equalTo: view.leadingAnchor, constant: 16),
            bar.trailingAnchor.constraint(equalTo: view.trailingAnchor, constant: -16),
            bar.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.bottomAnchor, constant: -8),
            fade.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            fade.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            fade.bottomAnchor.constraint(equalTo: view.bottomAnchor),
            fade.topAnchor.constraint(equalTo: bar.topAnchor, constant: -56),
        ])
    }
}

/// Transparent → paper, fully solid before the footer controls' top edge.
final class PaperFadeView: UIView {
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
        g.colors = [c.withAlphaComponent(0).cgColor, c.cgColor, c.cgColor]
        g.locations = [0, 0.55, 1]
    }
}

final class GroupHeaderView: UICollectionReusableView {
    private let label = UILabel()
    private let chevron = UIImageView()
    private var onTap: (() -> Void)?

    override init(frame: CGRect) {
        super.init(frame: frame)
        label.font = Fonts.ui(13)
        label.textColor = Palette.textMuted
        chevron.tintColor = Palette.textMuted
        chevron.preferredSymbolConfiguration = UIImage.SymbolConfiguration(pointSize: Metrics.iconChip - 3, weight: .semibold)
        let stack = UIStackView(arrangedSubviews: [label, chevron, UIView()])
        stack.spacing = 4
        stack.alignment = .center
        stack.translatesAutoresizingMaskIntoConstraints = false
        addSubview(stack)
        NSLayoutConstraint.activate([
            stack.leadingAnchor.constraint(equalTo: leadingAnchor, constant: Metrics.gutter),
            stack.trailingAnchor.constraint(equalTo: trailingAnchor, constant: -Metrics.gutter),
            stack.topAnchor.constraint(equalTo: topAnchor, constant: 4),
            stack.bottomAnchor.constraint(equalTo: bottomAnchor, constant: -4),
        ])
        addGestureRecognizer(UITapGestureRecognizer(target: self, action: #selector(tapped)))
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    func configure(title: String, collapsible: Bool, collapsed: Bool, onTap: (() -> Void)?) {
        label.text = title
        chevron.isHidden = !collapsible
        chevron.image = UIImage(systemName: collapsed ? "chevron.right" : "chevron.down")
        self.onTap = onTap
        accessibilityTraits = collapsible ? [.header, .button] : .header
    }

    @objc private func tapped() { onTap?() }
}

final class SessionRowCell: UICollectionViewCell {
    private let dot = UIView()
    private let title = UILabel()
    private let trailing = UILabel()
    private let highlight = UIView()

    override init(frame: CGRect) {
        super.init(frame: frame)
        highlight.backgroundColor = Palette.sunk
        highlight.layer.cornerRadius = Metrics.radiusBubble
        highlight.layer.cornerCurve = .continuous
        highlight.translatesAutoresizingMaskIntoConstraints = false
        contentView.addSubview(highlight)

        dot.layer.cornerRadius = 12
        dot.translatesAutoresizingMaskIntoConstraints = false
        title.font = Fonts.ui(17)
        title.textColor = Palette.textProse
        title.lineBreakMode = .byTruncatingTail
        trailing.font = UIFontMetrics(forTextStyle: .footnote).scaledFont(for: .monospacedDigitSystemFont(ofSize: 13, weight: .regular))
        trailing.textColor = Palette.textMuted
        trailing.setContentCompressionResistancePriority(.required, for: .horizontal)
        title.setContentCompressionResistancePriority(.defaultLow, for: .horizontal)

        let stack = UIStackView(arrangedSubviews: [dot, title, trailing])
        stack.spacing = 12
        stack.alignment = .center
        stack.translatesAutoresizingMaskIntoConstraints = false
        contentView.addSubview(stack)
        NSLayoutConstraint.activate([
            highlight.leadingAnchor.constraint(equalTo: contentView.leadingAnchor, constant: 8),
            highlight.trailingAnchor.constraint(equalTo: contentView.trailingAnchor, constant: -8),
            highlight.topAnchor.constraint(equalTo: contentView.topAnchor),
            highlight.bottomAnchor.constraint(equalTo: contentView.bottomAnchor),
            dot.widthAnchor.constraint(equalToConstant: 24),
            dot.heightAnchor.constraint(equalToConstant: 24),
            stack.leadingAnchor.constraint(equalTo: contentView.leadingAnchor, constant: Metrics.gutter),
            stack.trailingAnchor.constraint(equalTo: contentView.trailingAnchor, constant: -Metrics.gutter),
            stack.centerYAnchor.constraint(equalTo: contentView.centerYAnchor),
            contentView.heightAnchor.constraint(greaterThanOrEqualToConstant: Metrics.sidebarRow),
        ])
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    func configure(session s: Session, selected: Bool) {
        title.text = s.title.isEmpty ? "新对话" : s.title
        dot.backgroundColor = AvatarColor.color(for: s.assistantId)
        highlight.isHidden = !selected
        switch s.state {
        case "waiting":
            trailing.text = "等你批准"
            trailing.textColor = Palette.accentText
        case "working":
            trailing.text = "●●●"
            trailing.textColor = Palette.accentMark
        default:
            trailing.text = TimeLabels.label(forMillis: s.updatedAt)
            trailing.textColor = Palette.textMuted
        }
        accessibilityLabel = "\(title.text ?? "")，\(trailing.text ?? "")"
        accessibilityTraits = selected ? [.button, .selected] : .button
        isAccessibilityElement = true
    }
}

/// A calm geometric colour per assistant until real avatars exist.
enum AvatarColor {
    static func color(for id: String?) -> UIColor {
        let hues: [CGFloat] = [0.06, 0.09, 0.12, 0.30, 0.55, 0.62, 0.95]
        let h = (id ?? "").unicodeScalars.reduce(0) { ($0 &* 31 &+ Int($1.value)) & 0xFFFF }
        return UIColor(hue: hues[h % hues.count], saturation: 0.32, brightness: 0.78, alpha: 1)
    }
}

/// Sidebar group titles and row times (DESIGN.md §4.5, same six buckets).
enum TimeLabels {
    static func group(forMillis ms: Int64, now: Date = Date(), calendar: Calendar = .current) -> String {
        bucket(Date(timeIntervalSince1970: Double(ms) / 1000), now: now, calendar: calendar).group
    }

    static func label(forMillis ms: Int64, now: Date = Date(), calendar: Calendar = .current) -> String {
        let date = Date(timeIntervalSince1970: Double(ms) / 1000)
        switch bucket(date, now: now, calendar: calendar) {
        case .today:
            let f = DateFormatter()
            f.dateFormat = "HH:mm"
            return f.string(from: date)
        case .yesterday: return "昨天"
        case .thisWeek:
            let names = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"]
            return names[calendar.component(.weekday, from: date) - 1]
        case .lastWeek: return "上周"
        case .lastMonth: return "上个月"
        case .earlier:
            let c = calendar.dateComponents([.year, .month], from: date)
            return "\(c.year ?? 0)年\(c.month ?? 0)月"
        }
    }

    enum Bucket {
        case today, yesterday, thisWeek, lastWeek, lastMonth, earlier

        var group: String {
            switch self {
            case .today: "今天"
            case .yesterday: "昨天"
            case .thisWeek: "本周"
            case .lastWeek: "上周"
            case .lastMonth: "上个月"
            case .earlier: "更早"
            }
        }
    }

    static func bucket(_ date: Date, now: Date, calendar: Calendar) -> Bucket {
        if calendar.isDate(date, inSameDayAs: now) { return .today }
        if let y = calendar.date(byAdding: .day, value: -1, to: now), calendar.isDate(date, inSameDayAs: y) { return .yesterday }
        if calendar.isDate(date, equalTo: now, toGranularity: .weekOfYear) { return .thisWeek }
        if let lw = calendar.date(byAdding: .weekOfYear, value: -1, to: now),
           calendar.isDate(date, equalTo: lw, toGranularity: .weekOfYear) { return .lastWeek }
        if let lm = calendar.date(byAdding: .month, value: -1, to: now),
           date >= calendar.startOfDay(for: lm) { return .lastMonth }
        return .earlier
    }
}
