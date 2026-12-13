import ClioCore
import ClioNet
import SwiftUI
import UIKit

/// The app's scene delegate. The App target only points iOS at this class.
@MainActor
public final class ClioSceneDelegate: UIResponder, UIWindowSceneDelegate {
    public var window: UIWindow?
    private var model: AppModel?
    private var backgroundTask: UIBackgroundTaskIdentifier = .invalid

    public func scene(_ scene: UIScene, willConnectTo session: UISceneSession, options: UIScene.ConnectionOptions) {
        guard let windowScene = scene as? UIWindowScene else { return }
        let page = DemoMode.page
        let runtime = page.map { DemoMode.runtime(page: $0) } ?? ClioRuntime.standard()
        let model = AppModel(runtime: runtime)
        self.model = model
        let window = UIWindow(windowScene: windowScene)
        window.rootViewController = RootViewController(model: model, demoPage: page)
        window.tintColor = Palette.textProse
        window.makeKeyAndVisible()
        self.window = window
        Task {
            if page == nil { await runtime.checkTailscaleState() }
            runtime.enterForeground()
        }
    }

    public func sceneWillEnterForeground(_ scene: UIScene) {
        endBackgroundTask()
        model?.runtime.enterForeground()
    }

    public func sceneDidEnterBackground(_ scene: UIScene) {
        // Leave the tailnet while iOS still gives us a few seconds (ADR-0006).
        backgroundTask = UIApplication.shared.beginBackgroundTask(withName: "clio.disconnect") { [weak self] in
            self?.endBackgroundTask()
        }
        model?.runtime.enterBackground()
        Task { [weak self] in
            try? await Task.sleep(for: .seconds(3))
            self?.endBackgroundTask()
        }
    }

    private func endBackgroundTask() {
        guard backgroundTask != .invalid else { return }
        UIApplication.shared.endBackgroundTask(backgroundTask)
        backgroundTask = .invalid
    }
}

/// Shows pairing until the phone is paired, then the sidebar + conversation.
final class RootViewController: UIViewController {
    private let model: AppModel
    private let demoPage: String?
    private var current: UIViewController?

    init(model: AppModel, demoPage: String?) {
        self.model = model
        self.demoPage = demoPage
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = Palette.canvas
        model.onPhaseChange = { [weak self] _ in self?.showPhase() }
        showPhase()
    }

    private func showPhase() {
        let next: UIViewController
        switch model.phase {
        case .needsPairing:
            let host = UIHostingController(rootView: PairingView(model: model))
            host.view.backgroundColor = Palette.canvas
            next = host
        case .paired:
            next = MainViewController(model: model, demoPage: demoPage)
        }
        swap(to: next)
    }

    private func swap(to next: UIViewController) {
        let old = current
        addChild(next)
        next.view.frame = view.bounds
        next.view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(next.view)
        next.didMove(toParent: self)
        current = next
        guard let old else { return }
        old.willMove(toParent: nil)
        next.view.alpha = 0
        UIView.animate(withDuration: 0.25, animations: {
            next.view.alpha = 1
            old.view.alpha = 0
        }, completion: { _ in
            old.view.removeFromSuperview()
            old.removeFromParent()
        })
    }
}

/// Sidebar drawer + conversation.
final class MainViewController: UIViewController {
    private let model: AppModel
    private let demoPage: String?
    private let sidebar: SidebarViewController
    private let chat: ChatViewController
    private let drawer: DrawerViewController

    init(model: AppModel, demoPage: String?) {
        self.model = model
        self.demoPage = demoPage
        sidebar = SidebarViewController(model: model)
        chat = ChatViewController(model: model)
        drawer = DrawerViewController(sidebar: sidebar, content: chat)
        super.init(nibName: nil, bundle: nil)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

    override func viewDidLoad() {
        super.viewDidLoad()
        addChild(drawer)
        drawer.view.frame = view.bounds
        drawer.view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        view.addSubview(drawer.view)
        drawer.didMove(toParent: self)

        sidebar.onSelect = { [weak self] id in self?.open(session: id) }
        sidebar.onOpenSettings = { [weak self] in self?.presentSettings() }
        chat.onMenu = { [weak self] in self?.drawer.toggle() }
        chat.onNewChat = { [weak self] in self?.open(session: nil) }
        chat.onSessionCreated = { [weak self] id in
            self?.model.currentSessionId = id
            self?.chat.showSession(id)
            self?.sidebar.refreshSelection()
        }
    }

    override func viewDidAppear(_ animated: Bool) {
        super.viewDidAppear(animated)
        guard let page = demoPage else { return }
        runDemo(page)
    }

    private var demoDone = false

    private func runDemo(_ page: String) {
        guard !demoDone else { return }
        demoDone = true
        switch page {
        case "sidebar":
            model.currentSessionId = "s1"
            chat.showSession("s1")
            drawer.setOpen(true, animated: false)
        case "chat", "chat-stream", "undelivered", "readonly", "offline":
            open(session: "s1")
        case "memory":
            presentMemory()
        case "settings":
            presentSettings()
        case "models", "models-login":
            presentSettings(route: .models)
        case "new-chat":
            open(session: nil)
        default:
            break
        }
    }

    private func open(session id: String?) {
        model.currentSessionId = id
        chat.showSession(id)
        sidebar.refreshSelection()
        drawer.setOpen(false)
        if id == nil { chat.focusComposer() }
    }

    private func presentSettings(route: SettingsRoute? = nil) {
        var host: UIHostingController<SettingsView>!
        host = UIHostingController(rootView: SettingsView(model: model, initialRoute: route) { host?.dismiss(animated: true) })
        host.view.backgroundColor = Palette.canvas
        present(host, animated: true)
    }

    private func presentMemory() {
        var host: UIHostingController<AnyView>!
        host = UIHostingController(rootView: AnyView(
            NavigationStack {
                MemoryView(model: model).toolbar {
                    ToolbarItem(placement: .confirmationAction) { Button("完成") { host?.dismiss(animated: true) } }
                }
            }.tint(Color.clioProse)))
        present(host, animated: true)
    }
}
