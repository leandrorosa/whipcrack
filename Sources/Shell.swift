import AppKit
import UniformTypeIdentifiers

final class SkinWindow: NSWindow {
    override var canBecomeKey: Bool { true }
    override var canBecomeMain: Bool { true }
}

private final class ActionItem: NSMenuItem {
    private let run: () -> Void

    init(_ title: String, key: String = "", checked: Bool = false, run: @escaping () -> Void) {
        self.run = run
        super.init(title: title, action: #selector(fire), keyEquivalent: key)
        target = self
        state = checked ? .on : .off
    }

    required init(coder: NSCoder) { fatalError("not used") }

    @objc private func fire() { run() }
}

/// Owns the windows, the menus and the current skin.
@MainActor
final class Shell: NSObject, NSApplicationDelegate, NSWindowDelegate, NSMenuDelegate {
    let player: Player
    let dock = Dock()
    var skin = Skin.builtin
    private(set) var zoom: CGFloat = 2
    private var mainWindow: SkinWindow!
    private(set) var equalizerWindow: SkinWindow!
    private(set) var playlistWindow: SkinWindow!
    private var mainView: MainView!
    private var playlistView: PlaylistView!
    private var ticks = 0

    init(player: Player) {
        self.player = player
        super.init()
    }

    private var windows: [SkinWindow] { [mainWindow, equalizerWindow, playlistWindow].compactMap { $0 } }
    private var skinPath: String? { UserDefaults.standard.string(forKey: "skin") }

    func applicationDidFinishLaunching(_ notification: Notification) {
        let defaults = UserDefaults.standard
        defaults.register(defaults: ["zoom": 2, "showEqualizer": true, "showPlaylist": true])
        zoom = CGFloat(min(max(defaults.integer(forKey: "zoom"), 1), 3))
        if let skinPath, let saved = try? Skin(contentsOf: URL(fileURLWithPath: skinPath)) { skin = saved }

        mainView = MainView(player: player, shell: self)
        playlistView = PlaylistView(player: player, shell: self)
        mainWindow = makeWindow(mainView, title: "AppleAmp")
        equalizerWindow = makeWindow(EqualizerView(player: player, shell: self), title: "Equalizer")
        playlistWindow = makeWindow(playlistView, title: "Playlist")
        dock.windows = windows
        placeWindows()
        installMenuBar()

        if defaults.bool(forKey: "showEqualizer") { equalizerWindow.orderFront(nil) }
        if defaults.bool(forKey: "showPlaylist") { playlistWindow.orderFront(nil) }
        mainWindow.makeKeyAndOrderFront(nil)
        NSApp.activate()

        player.onChange = { [weak self] in self?.windows.forEach { $0.contentView?.needsDisplay = true } }
        NSEvent.addLocalMonitorForEvents(matching: .keyDown) { [weak self] event in
            self?.handleKey(event) == true ? nil : event
        }
        DistributedNotificationCenter.default().addObserver(
            self, selector: #selector(musicChanged), name: Notification.Name("com.apple.Music.playerInfo"), object: nil)
        openMusic()

        let timer = Timer(timeInterval: 1.0 / 30, repeats: true) { [weak self] _ in
            MainActor.assumeIsolated { self?.tick() }
        }
        RunLoop.main.add(timer, forMode: .common)
    }

    func applicationWillTerminate(_ notification: Notification) {
        mainView.tap.stop()
        let defaults = UserDefaults.standard
        defaults.set(equalizerWindow.isVisible, forKey: "showEqualizer")
        defaults.set(playlistWindow.isVisible, forKey: "showPlaylist")
        for window in windows { defaults.set(NSStringFromPoint(topLeft(window)), forKey: "corner\(window.title)") }
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
        mainWindow.makeKeyAndOrderFront(nil)
        return false
    }

    private func tick() {
        ticks += 1
        mainView.tick()
        if ticks % 15 == 1 {
            player.poll()
            playlistView.needsDisplay = true
        }
    }

    @objc private func musicChanged() { player.poll() }

    private func openMusic() {
        guard NSRunningApplication.runningApplications(withBundleIdentifier: "com.apple.Music").isEmpty,
              let url = NSWorkspace.shared.urlForApplication(withBundleIdentifier: "com.apple.Music") else { return }
        let configuration = NSWorkspace.OpenConfiguration()
        configuration.activates = false
        configuration.hides = true
        NSWorkspace.shared.openApplication(at: url, configuration: configuration)
    }

    // MARK: Windows

    private func makeWindow(_ view: SkinView, title: String) -> SkinWindow {
        let window = SkinWindow(contentRect: scaled(view), styleMask: .borderless, backing: .buffered, defer: false)
        window.title = title
        window.contentView = view
        window.isReleasedWhenClosed = false
        window.hasShadow = true
        window.delegate = self
        return window
    }

    private func scaled(_ view: SkinView) -> CGRect {
        CGRect(x: 0, y: 0, width: view.nativeSize.width * zoom, height: view.nativeSize.height * zoom)
    }

    private func topLeft(_ window: NSWindow) -> CGPoint {
        CGPoint(x: window.frame.minX, y: window.frame.maxY)
    }

    private func placeWindows() {
        let area = NSScreen.main?.visibleFrame ?? .zero
        var corner = CGPoint(x: area.minX + 80, y: area.maxY - 40)
        for window in windows {
            let saved = UserDefaults.standard.string(forKey: "corner\(window.title)").map(NSPointFromString)
            let visible = saved.map { point in NSScreen.screens.contains { $0.frame.contains(CGPoint(x: point.x + 20, y: point.y - 5)) } }
            window.setFrameTopLeftPoint(visible == true ? saved! : corner)
            corner.y -= window.frame.height
        }
    }

    func toggle(_ window: NSWindow) {
        if window.isVisible {
            window.orderOut(nil)
            mainWindow.makeKey()
        } else {
            window.orderFront(nil)
            if window === equalizerWindow { player.loadEqualizer() }
        }
        mainView.needsDisplay = true
    }

    private func setZoom(_ value: CGFloat) {
        let anchor = topLeft(mainWindow)
        let ratio = value / zoom
        let corners = windows.map(topLeft)
        zoom = value
        UserDefaults.standard.set(Int(value), forKey: "zoom")
        for (window, corner) in zip(windows, corners) {
            window.setContentSize(scaled(window.contentView as! SkinView).size)
            window.setFrameTopLeftPoint(CGPoint(
                x: anchor.x + (corner.x - anchor.x) * ratio, y: anchor.y + (corner.y - anchor.y) * ratio))
        }
        repaint()
    }

    private func repaint() { windows.forEach { $0.contentView?.needsDisplay = true } }

    /// App switchers can raise a single window, so bring the others along.
    private func raiseWindows() {
        guard NSApp.isActive, let key = windows.first(where: \.isKeyWindow) else { return }
        for window in windows where window.isVisible && window !== key { window.orderFront(nil) }
        key.orderFront(nil)
    }

    func applicationDidBecomeActive(_ notification: Notification) { raiseWindows() }

    func windowDidBecomeKey(_ notification: Notification) {
        raiseWindows()
        repaint()
    }

    func windowDidResignKey(_ notification: Notification) { repaint() }
    func windowDidChangeBackingProperties(_ notification: Notification) { repaint() }

    // MARK: Skins

    func loadSkin(_ file: URL) {
        do {
            skin = try Skin(contentsOf: file)
            UserDefaults.standard.set(file.path, forKey: "skin")
            repaint()
        } catch {
            NSAlert(error: error).runModal()
        }
    }

    private func chooseSkin() {
        let panel = NSOpenPanel()
        panel.allowedContentTypes = [UTType(filenameExtension: "wsz")!, .zip]
        if panel.runModal() == .OK, let file = panel.url { loadSkin(file) }
    }

    private func useBuiltinSkin() {
        skin = .builtin
        UserDefaults.standard.removeObject(forKey: "skin")
        repaint()
    }

    // MARK: Menus

    func playlistMenu() -> NSMenu { fill(NSMenu(title: "Playlists")) }
    func skinMenu() -> NSMenu { fill(NSMenu(title: "Skin")) }
    func presetMenu() -> NSMenu { fill(NSMenu(title: "Presets")) }
    func mainMenu() -> NSMenu { fill(NSMenu(title: "AppleAmp")) }

    private func submenu(_ menu: NSMenu) -> NSMenuItem {
        let item = NSMenuItem(title: menu.title, action: nil, keyEquivalent: "")
        item.submenu = menu
        return item
    }

    @discardableResult
    private func fill(_ menu: NSMenu) -> NSMenu {
        switch menu.title {
        case "Playlists":
            menu.addItem(submenu(fill(NSMenu(title: "Favorite Albums"))))
            menu.addItem(submenu(fill(NSMenu(title: "Albums"))))
            menu.addItem(.separator())
            for playlist in player.playlists {
                menu.addItem(ActionItem(playlist.name, checked: playlist.id == player.playlist?.id) { [self] in player.open(playlist) })
            }
            menu.addItem(.separator())
            menu.addItem(ActionItem("Reload Library") { [self] in
                player.loadPlaylists()
                player.loadAlbums()
            })
        case "Favorite Albums":
            let favorites = player.albums.filter(\.favorite)
            for album in favorites { menu.addItem(albumItem(album, title: "\(album.artist) - \(album.title)")) }
            if favorites.isEmpty { menu.addItem(emptyAlbumsItem("No favorite albums in your library")) }
        case "Albums":
            for artist in Dictionary(grouping: player.albums, by: \.artist).sorted(by: {
                $0.key.localizedStandardCompare($1.key) == .orderedAscending
            }) {
                let list = NSMenu(title: artist.key)
                for album in artist.value { list.addItem(albumItem(album, title: album.title)) }
                menu.addItem(submenu(list))
            }
            if player.albums.isEmpty { menu.addItem(emptyAlbumsItem("No albums in your library")) }
        case "Skin":
            menu.addItem(ActionItem("Open Skin…", key: "o") { [self] in chooseSkin() })
            menu.addItem(ActionItem("Built-in Skin", checked: skinPath == nil) { [self] in useBuiltinSkin() })
        case "Presets":
            for name in player.presets { menu.addItem(ActionItem(name) { [self] in player.selectPreset(name) }) }
        case "View":
            for size in 1...3 {
                menu.addItem(ActionItem("\(size)×", key: "\(size)", checked: zoom == CGFloat(size)) { [self] in setZoom(CGFloat(size)) })
            }
            menu.addItem(.separator())
            menu.addItem(ActionItem("Equalizer", key: "e", checked: equalizerWindow.isVisible) { [self] in toggle(equalizerWindow) })
            menu.addItem(ActionItem("Playlist", key: "l", checked: playlistWindow.isVisible) { [self] in toggle(playlistWindow) })
        default:
            for title in ["Playlists", "Skin", "View"] { menu.addItem(submenu(fill(NSMenu(title: title)))) }
            menu.addItem(.separator())
            menu.addItem(ActionItem("Quit AppleAmp") { NSApp.terminate(nil) })
        }
        return menu
    }

    private func albumItem(_ album: Album, title: String) -> NSMenuItem {
        ActionItem(title, checked: album.isSame(as: player.album)) { [self] in player.open(album) }
    }

    private func emptyAlbumsItem(_ title: String) -> NSMenuItem {
        NSMenuItem(title: player.loadingAlbums ? "Loading…" : title, action: nil, keyEquivalent: "")
    }

    private func installMenuBar() {
        let app = NSMenu(title: "AppleAmp")
        app.addItem(NSMenuItem(title: "Hide AppleAmp", action: #selector(NSApplication.hide(_:)), keyEquivalent: "h"))
        app.addItem(NSMenuItem(title: "Quit AppleAmp", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q"))
        let edit = NSMenu(title: "Edit")
        edit.addItem(NSMenuItem(title: "Cut", action: #selector(NSText.cut(_:)), keyEquivalent: "x"))
        edit.addItem(NSMenuItem(title: "Copy", action: #selector(NSText.copy(_:)), keyEquivalent: "c"))
        edit.addItem(NSMenuItem(title: "Paste", action: #selector(NSText.paste(_:)), keyEquivalent: "v"))
        let bar = NSMenu()
        bar.addItem(submenu(app))
        bar.addItem(submenu(edit))
        for title in ["Playlists", "Skin", "View"] {
            let menu = fill(NSMenu(title: title))
            menu.delegate = self
            bar.addItem(submenu(menu))
        }
        NSApp.mainMenu = bar
    }

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        fill(menu)
    }

    // MARK: Keyboard

    private func handleKey(_ event: NSEvent) -> Bool {
        guard event.window is SkinWindow, event.modifierFlags.isDisjoint(with: [.command, .control, .option]) else { return false }
        let inPlaylist = event.window === playlistWindow
        switch event.specialKey {
        case .upArrow: inPlaylist ? playlistView.moveSelection(by: -1) : player.setVolume(player.status.volume + 2)
        case .downArrow: inPlaylist ? playlistView.moveSelection(by: 1) : player.setVolume(player.status.volume - 2)
        case .leftArrow: player.seek(to: max(player.position - 5, 0))
        case .rightArrow: player.seek(to: min(player.position + 5, player.status.duration))
        case .carriageReturn, .enter:
            if let selected = player.selectedTrack { player.playTrack(at: selected) }
        default:
            switch event.charactersIgnoringModifiers?.lowercased() {
            case "z": player.transport("previous")
            case "x": player.play()
            case "c", " ": player.transport("pause")
            case "v": player.transport("stop")
            case "b": player.transport("next")
            case "s": player.toggleShuffle()
            case "r": player.cycleRepeat()
            case "j": playlistView.find()
            default: return false
            }
        }
        return true
    }
}
