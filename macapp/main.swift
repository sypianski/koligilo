// koligilo.app — native wrapper around the koligilo panel for macOS.
//
// Launches the embedded Go binary (Contents/Resources/koligilo --no-browser),
// shows the panel in a WKWebView window and stays in the menu bar after the window is closed:
// the computer keeps answering readers then ("computer as server" mode,
// UDP discovery). The panel logic lives in Go and web/ -- this file only handles the window and the process.
//
// Build: scripts/mac-app.sh (on a Mac).

import AppKit
import ServiceManagement
import WebKit
#if SPARKLE
import Sparkle // scripts/mac-app.sh adds -DSPARKLE and the framework from scripts/sparkle-fetch.sh (TASK-76, stage 2)
#endif

let panelPort = 47471
let panelURL = URL(string: "http://127.0.0.1:\(panelPort)/")!

/// Whether Sparkle handles updates: the framework is in the program AND the plist has the feed URL and the public
/// key (added by mac-app.sh only for a release or an explicit test build). Without them the app
/// works as before, and the banner from the panel (Go) remains the only path.
func sparkleConfigured() -> Bool {
    #if SPARKLE
    func has(_ k: String) -> Bool {
        ((Bundle.main.object(forInfoDictionaryKey: k) as? String) ?? "").isEmpty == false
    }
    return has("SUFeedURL") && has("SUPublicEDKey")
    #else
    return false
    #endif
}

/// Whether the user chose the beta channel in the panel (TASK-98). The panel (Go) stores the choice in config.json as
/// "update_channel": "beta" (no field = stable); Go computes the path from os.UserConfigDir(), i.e. on macOS
/// ~/Library/Application Support/koligilo/config.json. We read the file on EVERY update check,
/// because the choice changes while the app is running. Reading is tolerant: missing file, bad JSON
/// or any other value = stable channel (the safer one).
func updateChannelIsBeta() -> Bool {
    guard let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first,
          let data = try? Data(contentsOf: base.appendingPathComponent("koligilo/config.json")),
          let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
    else { return false }
    return (obj["update_channel"] as? String) == "beta"
}

// MARK: - panel process

final class PanelProcess: @unchecked Sendable { // used only from the main thread
    private var proc: Process?
    private(set) var ownsProcess = false
    var onExit: ((Int32) -> Void)?

    var logURL: URL {
        let dir = FileManager.default.homeDirectoryForCurrentUser
            .appendingPathComponent("Library/Logs/koligilo", isDirectory: true)
        try? FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        return dir.appendingPathComponent("panel.log")
    }

    /// Whether the panel already responds (e.g. started from a terminal) -- then we do not duplicate it.
    static func isUp() async -> Bool {
        var req = URLRequest(url: panelURL.appendingPathComponent("api/local/config"), timeoutInterval: 1)
        req.setValue("1", forHTTPHeaderField: "X-Koligilo") // requirement of guard() in desktop.go
        guard let (_, resp) = try? await URLSession.shared.data(for: req) else { return false }
        return (resp as? HTTPURLResponse)?.statusCode == 200
    }

    /// Whether the Go process should know that Sparkle handles updates (KOLIGILO_UPDATES=sparkle):
    /// set only when Sparkle actually started (see AppDelegate.setupUpdater).
    var sparkleManaged = false

    func start() async throws {
        if await Self.isUp() { return }
        guard let bin = Bundle.main.url(forResource: "koligilo", withExtension: nil) else {
            throw NSError(domain: "koligilo", code: 1, userInfo: [NSLocalizedDescriptionKey: "Brak binarki koligilo w pakiecie aplikacji."])
        }
        let p = Process()
        p.executableURL = bin
        p.arguments = ["--no-browser", "--port", String(panelPort)]
        var env = ProcessInfo.processInfo.environment
        env.removeValue(forKey: "KOLIGILO_UPDATES") // a variable from the environment must not pose as Sparkle
        if sparkleManaged { env["KOLIGILO_UPDATES"] = "sparkle" }
        p.environment = env
        FileManager.default.createFile(atPath: logURL.path, contents: nil)
        let log = try FileHandle(forWritingTo: logURL)
        log.seekToEndOfFile()
        p.standardOutput = log
        p.standardError = log
        p.terminationHandler = { [weak self] pr in
            DispatchQueue.main.async { self?.ownsProcess = false; self?.onExit?(pr.terminationStatus) }
        }
        try p.run()
        proc = p
        ownsProcess = true
        for _ in 0..<60 { // the first launch can be slow (Gatekeeper)
            if await Self.isUp() { return }
            if !p.isRunning { break }
            try await Task.sleep(nanoseconds: 250_000_000)
        }
        if await Self.isUp() { return }
        throw NSError(domain: "koligilo", code: 2, userInfo: [NSLocalizedDescriptionKey:
            "Panel koligilo nie wystartował. Szczegóły w \(logURL.path)."])
    }

    func stop() {
        guard let p = proc, p.isRunning else { return }
        p.terminationHandler = nil
        p.terminate() // SIGTERM -- the Go server saves state atomically, so this is safe
        p.waitUntilExit()
    }
}

// MARK: - window dragging (TASK-17)
//
// WebKit on macOS does not know -webkit-app-region, so WKWebView (as the contentView
// over the whole area, via fullSizeContentView) swallows all mouse events --
// the window cannot be dragged by what looks like a title bar.
// Two complementary mechanisms:
//  1. a narrow, transparent strip above the WKWebView (handles dragging itself via
//     mouseDownCanMoveWindow -- the most reliable way, with no JS at all);
//  2. WKScriptMessageHandler: the page reports mousedown on [data-drag] elements
//     via JS (see web/app.js), and Swift calls performDrag on the current
//     event -- covers empty spots in the sidebar/header outside the strip.
// A double click in both paths goes to the shared function below.

/// Mirrors the system behavior of a double click on the window title (Settings > Desktop & Dock).
func performTitlebarDoubleClickAction(_ window: NSWindow) {
    switch UserDefaults.standard.string(forKey: "AppleActionOnDoubleClick") {
    case "Minimize": window.performMiniaturize(nil)
    case "None": break
    default: window.performZoom(nil) // macOS default: "Zoom"
    }
}

/// A transparent strip at the top of the window -- its only job is dragging/zoom; the rest (drawing,
/// content) stays in the WKWebView underneath. Height chosen to fit the row of traffic-light buttons.
final class DragStripView: NSView {
    override var mouseDownCanMoveWindow: Bool { true }

    override func mouseDown(with event: NSEvent) {
        if event.clickCount >= 2, let win = window {
            performTitlebarDoubleClickAction(win)
        } else {
            super.mouseDown(with: event) // mouseDownCanMoveWindow == true => AppKit moves the window itself
        }
    }
}

let dragStripHeight: CGFloat = 28

// MARK: - panel window

final class PanelWindow: NSWindowController, WKUIDelegate, WKNavigationDelegate, WKDownloadDelegate,
                          WKScriptMessageHandler, NSWindowDelegate {
    let web: WKWebView
    var onClose: (() -> Void)?

    init() {
        let cfg = WKWebViewConfiguration()
        cfg.websiteDataStore = .default() // localStorage (theme, server-mode token) survives a restart
        web = WKWebView(frame: .zero, configuration: cfg)
        let contentSize = NSSize(width: 1180, height: 780)
        let win = NSWindow(contentRect: NSRect(origin: .zero, size: contentSize),
                           styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView],
                           backing: .buffered, defer: false)
        win.title = "koligilo" // stays for Mission Control / the Window menu
        win.titleVisibility = .hidden // ...but is not drawn in the title bar -- .brand in web/index.html shows the name once
        win.titlebarAppearsTransparent = true
        win.minSize = NSSize(width: 720, height: 480)
        win.setFrameAutosaveName("koligilo.panel")

        // WKWebView fills the window as before; the drag strip sits above it.
        let container = NSView(frame: NSRect(origin: .zero, size: contentSize))
        web.frame = container.bounds
        web.autoresizingMask = [.width, .height]
        container.addSubview(web)
        let strip = DragStripView(frame: NSRect(x: 0, y: container.bounds.height - dragStripHeight,
                                                 width: container.bounds.width, height: dragStripHeight))
        strip.autoresizingMask = [.width, .minYMargin]
        container.addSubview(strip)
        win.contentView = container
        win.center()
        super.init(window: win)
        win.delegate = self
        web.uiDelegate = self
        web.navigationDelegate = self
        web.allowsBackForwardNavigationGestures = false

        cfg.userContentController.add(self, name: "drag")
        cfg.userContentController.addUserScript(WKUserScript(
            source: Self.dragBridgeScript, injectionTime: .atDocumentStart, forMainFrameOnly: true))
    }

    required init?(coder: NSCoder) { fatalError() }

    // Marks <html> with the class "mac-app" (web/style.css adds spacing for the traffic lights above .brand)
    // and forwards mousedown on empty [data-drag] areas (web/index.html, app.js) to performDrag.
    private static let dragBridgeScript = """
    document.documentElement.classList.add('mac-app');
    document.addEventListener('mousedown', function (e) {
      if (e.button !== 0) return;
      if (!e.target.closest('[data-drag]')) return;
      if (e.target.closest('button, a, input, select, textarea, label, [contenteditable]')) return;
      window.webkit.messageHandlers.drag.postMessage(e.detail >= 2 ? 'dblclick' : 'drag');
    }, true);
    """

    func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
        guard message.name == "drag", let win = window else { return }
        if (message.body as? String) == "dblclick" {
            performTitlebarDoubleClickAction(win)
        } else if let ev = NSApp.currentEvent, ev.type == .leftMouseDown {
            win.performDrag(with: ev)
        }
    }

    func load() { web.load(URLRequest(url: panelURL)) }

    func windowWillClose(_ notification: Notification) {
        // userContentController holds self strongly (WKScriptMessageHandler) -- without this
        // PanelWindow would never be released (retain cycle: PanelWindow -> web -> ... -> self).
        web.configuration.userContentController.removeScriptMessageHandler(forName: "drag")
        onClose?()
    }

    // External links (Dropbox, GitHub): target=_blank and window.open -> browser.
    func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
                 for navigationAction: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if let u = navigationAction.request.url { NSWorkspace.shared.open(u) }
        return nil
    }

    func webView(_ webView: WKWebView, decidePolicyFor navigationAction: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        if navigationAction.shouldPerformDownload { return decisionHandler(.download) }
        if let u = navigationAction.request.url, let host = u.host,
           !["127.0.0.1", "localhost"].contains(host), u.scheme?.hasPrefix("http") == true {
            NSWorkspace.shared.open(u) // the panel does not leave the app window
            return decisionHandler(.cancel)
        }
        decisionHandler(.allow)
    }

    func webView(_ webView: WKWebView, decidePolicyFor navigationResponse: WKNavigationResponse,
                 decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
        decisionHandler(navigationResponse.canShowMIMEType ? .allow : .download)
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) { retryLater() }
    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) { retryLater() }
    private func retryLater() {
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { [weak self] in self?.load() }
    }

    // Downloads (data export: blob + <a download>).
    func webView(_ webView: WKWebView, navigationAction: WKNavigationAction, didBecome download: WKDownload) { download.delegate = self }
    func webView(_ webView: WKWebView, navigationResponse: WKNavigationResponse, didBecome download: WKDownload) { download.delegate = self }

    func download(_ download: WKDownload, decideDestinationUsing response: URLResponse,
                  suggestedFilename: String, completionHandler: @escaping (URL?) -> Void) {
        let panel = NSSavePanel()
        panel.nameFieldStringValue = suggestedFilename
        panel.directoryURL = FileManager.default.urls(for: .downloadsDirectory, in: .userDomainMask).first
        panel.beginSheetModal(for: window!) { resp in
            guard resp == .OK, let u = panel.url else { return completionHandler(nil) }
            try? FileManager.default.removeItem(at: u) // NSSavePanel already asked about overwriting
            completionHandler(u)
        }
    }

    // JS dialogs: confirm / alert / prompt (the panel uses them for deletion and renaming).
    func webView(_ webView: WKWebView, runJavaScriptAlertPanelWithMessage message: String,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping () -> Void) {
        let a = alert(message)
        a.addButton(withTitle: "OK")
        a.beginSheetModal(for: window!) { _ in completionHandler() }
    }

    func webView(_ webView: WKWebView, runJavaScriptConfirmPanelWithMessage message: String,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
        let a = alert(message)
        a.addButton(withTitle: "OK")
        a.addButton(withTitle: "Anuluj")
        a.beginSheetModal(for: window!) { completionHandler($0 == .alertFirstButtonReturn) }
    }

    func webView(_ webView: WKWebView, runJavaScriptTextInputPanelWithPrompt prompt: String, defaultText: String?,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (String?) -> Void) {
        let a = alert(prompt)
        let field = NSTextField(frame: NSRect(x: 0, y: 0, width: 320, height: 24))
        field.stringValue = defaultText ?? ""
        a.accessoryView = field
        a.addButton(withTitle: "OK")
        a.addButton(withTitle: "Anuluj")
        a.window.initialFirstResponder = field
        a.beginSheetModal(for: window!) { completionHandler($0 == .alertFirstButtonReturn ? field.stringValue : nil) }
    }

    private func alert(_ text: String) -> NSAlert {
        let a = NSAlert()
        a.messageText = "koligilo"
        a.informativeText = text
        return a
    }

    // <input type=file> (plugin ZIP, data import).
    func webView(_ webView: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = parameters.allowsMultipleSelection
        panel.canChooseDirectories = parameters.allowsDirectories
        panel.canChooseFiles = true
        panel.beginSheetModal(for: window!) { completionHandler($0 == .OK ? panel.urls : nil) }
    }
}

// MARK: - application

final class AppDelegate: NSObject, NSApplicationDelegate, NSMenuDelegate, NSMenuItemValidation {
    let panel = PanelProcess()
    #if SPARKLE
    var updater: SPUStandardUpdaterController? // nil when Sparkle is not configured (sparkleConfigured)
    #endif
    var status: NSStatusItem!
    var window: PanelWindow?
    var stateItem: NSMenuItem!
    var loginItem: NSMenuItem!
    var failure: String?

    func applicationDidFinishLaunching(_ n: Notification) {
        setupUpdater() // before the menu (update items) and before the Go process starts (env)
        buildMainMenu()
        buildStatusItem()
        panel.onExit = { [weak self] code in
            self?.failure = "Panel zatrzymał się (kod \(code))."
            self?.refreshMenu()
        }
        Task { @MainActor in
            do { try await panel.start(); failure = nil }
            catch { failure = error.localizedDescription }
            refreshMenu()
            if let f = failure { showError(f) } else { showWindow() }
        }
    }

    func applicationWillTerminate(_ n: Notification) { panel.stop() }

    // Click on the Dock icon / reopening the app -> window.
    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        showWindow()
        return true
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }

    @objc func showWindow() {
        if window == nil {
            let w = PanelWindow()
            w.web.pageZoom = AppDelegate.savedZoom
            w.onClose = { [weak self] in
                // without a window: only the menu bar icon, no Dock icon
                NSApp.setActivationPolicy(.accessory)
                self?.window = nil
            }
            w.load()
            window = w
        }
        NSApp.setActivationPolicy(.regular)
        window?.showWindow(nil)
        window?.window?.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    // MARK: updates (Sparkle)

    private func setupUpdater() {
        #if SPARKLE
        guard sparkleConfigured() else { return }
        updater = SPUStandardUpdaterController(startingUpdater: true, updaterDelegate: self, userDriverDelegate: self)
        panel.sparkleManaged = true
        #endif
    }

    /// Update menu items (empty when Sparkle is not running).
    private func updateMenuItems() -> [NSMenuItem] {
        #if SPARKLE
        guard let u = updater else { return [] }
        let check = NSMenuItem(title: "Sprawdź aktualizacje…", action: #selector(SPUStandardUpdaterController.checkForUpdates(_:)), keyEquivalent: "")
        check.target = u
        let auto = NSMenuItem(title: "Sprawdzaj aktualizacje automatycznie", action: #selector(toggleAutoUpdates), keyEquivalent: "")
        auto.target = self
        return [check, auto]
        #else
        return []
        #endif
    }

    @objc func toggleAutoUpdates() {
        #if SPARKLE
        guard let u = updater?.updater else { return }
        u.automaticallyChecksForUpdates.toggle()
        #endif
    }

    func validateMenuItem(_ item: NSMenuItem) -> Bool {
        #if SPARKLE
        if item.action == #selector(toggleAutoUpdates) {
            item.state = (updater?.updater.automaticallyChecksForUpdates ?? false) ? .on : .off
        }
        #endif
        return true
    }

    @objc func openInBrowser() { NSWorkspace.shared.open(panelURL) }

    @objc func restartPanel() {
        panel.stop()
        Task { @MainActor in
            do { try await panel.start(); failure = nil; window?.load() }
            catch { failure = error.localizedDescription; showError(error.localizedDescription) }
            refreshMenu()
        }
    }

    @objc func showLog() { NSWorkspace.shared.open(panel.logURL) }

    @objc func toggleLogin() {
        do {
            if SMAppService.mainApp.status == .enabled { try SMAppService.mainApp.unregister() }
            else { try SMAppService.mainApp.register() }
        } catch {
            showError("Nie udało się zmienić uruchamiania przy logowaniu: \(error.localizedDescription)\n\nNajpewniej działa, gdy koligilo.app leży w folderze Aplikacje.")
        }
        refreshMenu()
    }

    private func showError(_ text: String) {
        let a = NSAlert()
        a.alertStyle = .warning
        a.messageText = "koligilo"
        a.informativeText = text
        a.addButton(withTitle: "OK")
        a.addButton(withTitle: "Pokaż log")
        NSApp.activate(ignoringOtherApps: true)
        if a.runModal() == .alertSecondButtonReturn { showLog() }
    }

    private func buildStatusItem() {
        status = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        let img = NSImage(systemSymbolName: "arrow.triangle.2.circlepath", accessibilityDescription: "koligilo")
        img?.isTemplate = true
        status.button?.image = img
        let m = NSMenu()
        m.delegate = self
        stateItem = NSMenuItem(title: "", action: nil, keyEquivalent: "")
        stateItem.isEnabled = false
        m.addItem(stateItem)
        m.addItem(.separator())
        m.addItem(withTitle: "Otwórz panel", action: #selector(showWindow), keyEquivalent: "o")
        m.addItem(withTitle: "Otwórz w przeglądarce", action: #selector(openInBrowser), keyEquivalent: "")
        m.addItem(.separator())
        loginItem = NSMenuItem(title: "Uruchamiaj przy logowaniu", action: #selector(toggleLogin), keyEquivalent: "")
        m.addItem(loginItem)
        m.addItem(withTitle: "Uruchom panel ponownie", action: #selector(restartPanel), keyEquivalent: "")
        m.addItem(withTitle: "Pokaż log", action: #selector(showLog), keyEquivalent: "")
        let upd = updateMenuItems()
        if !upd.isEmpty {
            m.addItem(.separator())
            upd.forEach { m.addItem($0) }
        }
        m.addItem(.separator())
        m.addItem(withTitle: "Zakończ koligilo", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        for i in m.items where i.action != nil && i.action != #selector(NSApplication.terminate(_:)) && i.target == nil { i.target = self }
        status.menu = m
        refreshMenu()
    }

    func menuWillOpen(_ menu: NSMenu) { refreshMenu() }

    private func refreshMenu() {
        let v = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "?"
        if let f = failure {
            stateItem?.title = "⚠︎ " + f
        } else {
            stateItem?.title = "koligilo \(v) — " + (panel.ownsProcess ? "panel działa" : "panel uruchomiony gdzie indziej")
        }
        loginItem?.state = SMAppService.mainApp.status == .enabled ? .on : .off
    }

    // App menu with Edit -- without it Cmd+C/V/A do not work in panel fields.
    private func buildMainMenu() {
        let main = NSMenu()
        let appItem = NSMenuItem()
        let app = NSMenu()
        app.addItem(withTitle: "O koligilo", action: #selector(NSApplication.orderFrontStandardAboutPanel(_:)), keyEquivalent: "")
        let upd = updateMenuItems()
        if !upd.isEmpty {
            app.addItem(.separator())
            upd.forEach { app.addItem($0) }
        }
        app.addItem(.separator())
        app.addItem(withTitle: "Ukryj koligilo", action: #selector(NSApplication.hide(_:)), keyEquivalent: "h")
        app.addItem(withTitle: "Zakończ koligilo", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        appItem.submenu = app
        main.addItem(appItem)

        let editItem = NSMenuItem()
        let edit = NSMenu(title: "Edycja")
        edit.addItem(withTitle: "Cofnij", action: Selector(("undo:")), keyEquivalent: "z")
        edit.addItem(withTitle: "Powtórz", action: Selector(("redo:")), keyEquivalent: "Z")
        edit.addItem(.separator())
        edit.addItem(withTitle: "Wytnij", action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        edit.addItem(withTitle: "Kopiuj", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        edit.addItem(withTitle: "Wklej", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        edit.addItem(withTitle: "Zaznacz wszystko", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
        editItem.submenu = edit
        main.addItem(editItem)

        let winItem = NSMenuItem()
        let win = NSMenu(title: "Okno")
        win.addItem(withTitle: "Zamknij okno", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")
        win.addItem(withTitle: "Minimalizuj", action: #selector(NSWindow.performMiniaturize(_:)), keyEquivalent: "m")
        win.addItem(withTitle: "Odśwież panel", action: #selector(reloadPanel), keyEquivalent: "r").target = self
        winItem.submenu = win

        // Panel zoom (TASK-74): low-vision users have no browser bar with Cmd+/Cmd- in the app.
        // pageZoom scales the whole page (text and spacing); the value survives a restart.
        let viewItem = NSMenuItem()
        let view = NSMenu(title: "Widok")
        view.addItem(withTitle: "Rzeczywisty rozmiar", action: #selector(zoomReset), keyEquivalent: "0").target = self
        view.addItem(withTitle: "Powiększ", action: #selector(zoomIn), keyEquivalent: "+").target = self
        let zoomInEq = NSMenuItem(title: "Powiększ", action: #selector(zoomIn), keyEquivalent: "=")
        zoomInEq.target = self
        zoomInEq.isHidden = true // Cmd= is the same key as Cmd+ without Shift on a US keyboard
        zoomInEq.allowsKeyEquivalentWhenHidden = true
        view.addItem(zoomInEq)
        view.addItem(withTitle: "Pomniejsz", action: #selector(zoomOut), keyEquivalent: "-").target = self
        viewItem.submenu = view
        main.addItem(viewItem)
        main.addItem(winItem)
        NSApp.mainMenu = main
    }

    @objc func reloadPanel() { window?.web.reload() }

    static let zoomKey = "koligilo.pageZoom"
    static let zoomSteps: [CGFloat] = [0.8, 0.9, 1.0, 1.1, 1.25, 1.5, 1.75, 2.0]
    static var savedZoom: CGFloat {
        let v = UserDefaults.standard.double(forKey: zoomKey)
        return v > 0 ? CGFloat(v) : 1.0
    }
    private func setZoom(_ z: CGFloat) {
        UserDefaults.standard.set(Double(z), forKey: AppDelegate.zoomKey)
        window?.web.pageZoom = z
    }
    @objc func zoomIn() {
        let cur = window?.web.pageZoom ?? AppDelegate.savedZoom
        setZoom(AppDelegate.zoomSteps.first(where: { $0 > cur + 0.001 }) ?? AppDelegate.zoomSteps.last!)
    }
    @objc func zoomOut() {
        let cur = window?.web.pageZoom ?? AppDelegate.savedZoom
        setZoom(AppDelegate.zoomSteps.last(where: { $0 < cur - 0.001 }) ?? AppDelegate.zoomSteps.first!)
    }
    @objc func zoomReset() { setZoom(1.0) }
}

#if SPARKLE
// MARK: - Sparkle: delegate and "gentle" reminders
//
// The app is sometimes in .accessory mode (menu bar icon only), and then the Sparkle window from a scheduled
// check could appear behind others or without focus. So we declare support for gentle
// reminders and for the duration of the Sparkle window switch to .regular, then return to .accessory
// (if the panel is closed). Installation never starts on its own: SUAutomaticallyUpdate=NO in Info.plist.
extension AppDelegate: SPUUpdaterDelegate, SPUStandardUserDriverDelegate {
    // We do not show the window behind the user's back: right before relaunch we stop the Go process
    // (ports 47471 and 7210 must be free when the new version starts; state is saved atomically).
    func updaterWillRelaunchApplication(_ updater: SPUUpdater) {
        panel.stop()
    }

    // Beta channel (TASK-98): appcast items with <sparkle:channel>beta</sparkle:channel> are seen only by updaters
    // that allow that channel; items without a channel (stable) are seen by everyone. Sparkle calls this method on
    // every check, so the switch in the panel takes effect immediately, without restarting the app.
    func allowedChannels(for updater: SPUUpdater) -> Set<String> {
        updateChannelIsBeta() ? ["beta"] : []
    }

    var supportsGentleScheduledUpdateReminders: Bool { true }

    func standardUserDriverWillHandleShowingUpdate(_ handleShowingUpdate: Bool, forUpdate update: SUAppcastItem, state: SPUUserUpdateState) {
        guard handleShowingUpdate else { return }
        NSApp.setActivationPolicy(.regular)
        NSApp.activate(ignoringOtherApps: true)
    }

    func standardUserDriverWillFinishUpdateSession() {
        if window == nil { NSApp.setActivationPolicy(.accessory) }
    }
}
#endif

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
