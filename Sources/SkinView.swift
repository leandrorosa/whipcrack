import AppKit

struct Control {
    let id: String
    let rect: CGRect
    var click: () -> Void = {}
    var drag: ((CGPoint) -> Void)?
    var release: () -> Void = {}
}

/// A window's content: paints with skin sprites and routes the mouse to controls.
class SkinView: NSView {
    let player: Player
    let shell: Shell
    private(set) var pressed: String?
    private var active: Control?

    init(player: Player, shell: Shell, size: CGSize) {
        self.player = player
        self.shell = shell
        nativeSize = size
        super.init(frame: CGRect(origin: .zero, size: size))
        wantsLayer = true
        registerForDraggedTypes([.fileURL])
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    var nativeSize: CGSize
    var controls: [Control] { [] }
    func paint(_ canvas: Canvas) {}
    func pressedOutsideControls(at point: CGPoint, event: NSEvent) { shell.dock.drag(window!, from: event) }

    var isActive: Bool { window?.isKeyWindow ?? true }

    override var isFlipped: Bool { true }
    override var wantsUpdateLayer: Bool { true }
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }

    override func updateLayer() {
        layer?.magnificationFilter = .nearest
        layer?.contents = image(scale: shell.zoom * (window?.backingScaleFactor ?? 1))
    }

    func image(scale: CGFloat) -> CGImage {
        let canvas = Canvas(size: nativeSize, scale: scale, skin: shell.skin)
        paint(canvas)
        return canvas.context.makeImage()!
    }

    private func nativePoint(_ event: NSEvent) -> CGPoint {
        let point = convert(event.locationInWindow, from: nil)
        return CGPoint(x: point.x / shell.zoom, y: point.y / shell.zoom)
    }

    override func mouseDown(with event: NSEvent) {
        let point = nativePoint(event)
        guard let control = controls.first(where: { $0.rect.contains(point) }) else {
            return pressedOutsideControls(at: point, event: event)
        }
        active = control
        pressed = control.id
        control.drag?(point)
        needsDisplay = true
    }

    override func mouseDragged(with event: NSEvent) {
        guard let active else { return }
        let point = nativePoint(event)
        if let drag = active.drag { drag(point) } else { pressed = active.rect.contains(point) ? active.id : nil }
        needsDisplay = true
    }

    override func mouseUp(with event: NSEvent) {
        guard let control = active else { return }
        let inside = control.rect.contains(nativePoint(event))
        active = nil
        pressed = nil
        if inside && control.drag == nil { control.click() }
        control.release()
        needsDisplay = true
    }

    override func rightMouseDown(with event: NSEvent) {
        NSMenu.popUpContextMenu(shell.mainMenu(), with: event, for: self)
    }

    func popUp(_ menu: NSMenu, at x: Int, _ y: Int) {
        menu.popUp(positioning: nil, at: CGPoint(x: CGFloat(x) * shell.zoom, y: CGFloat(y) * shell.zoom), in: self)
    }

    // MARK: Skins dropped on the window

    private func skinFile(_ info: NSDraggingInfo) -> URL? {
        let urls = info.draggingPasteboard.readObjects(forClasses: [NSURL.self]) as? [URL]
        return urls?.first { ["wsz", "zip"].contains($0.pathExtension.lowercased()) }
    }

    override func draggingEntered(_ sender: NSDraggingInfo) -> NSDragOperation {
        skinFile(sender) == nil ? [] : .copy
    }

    override func performDragOperation(_ sender: NSDraggingInfo) -> Bool {
        guard let file = skinFile(sender) else { return false }
        shell.loadSkin(file)
        return true
    }
}
