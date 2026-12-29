import AppKit

final class PlaylistView: SkinView {
    private static let rowHeight = 13
    private var top = 0
    private var wheel: CGFloat = 0
    private var search = ""

    init(player: Player, shell: Shell) {
        let saved = UserDefaults.standard
        let size = CGSize(width: max(275, saved.integer(forKey: "listWidth")), height: max(116, saved.integer(forKey: "listHeight")))
        super.init(player: player, shell: shell, size: saved.integer(forKey: "listHeight") == 0 ? CGSize(width: 275, height: 232) : size)
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    private var width: Int { Int(nativeSize.width) }
    private var height: Int { Int(nativeSize.height) }
    private var listRect: CGRect { box(12, 22, width - 32, height - 62) }
    private var rowCount: Int { (height - 62) / Self.rowHeight }
    private var maxTop: Int { max(0, player.tracks.count - rowCount) }

    override var controls: [Control] {
        let right = width - 150, bottom = height - 38
        var list = [
            Control(id: "close", rect: box(width - 11, 3, 9, 9), click: { [self] in shell.toggle(shell.playlistWindow) }),
            Control(id: "scroll", rect: box(width - 16, 20, 10, height - 58), drag: { [self] point in
                top = min(max(Int((point.y - 20 - 9) / CGFloat(height - 76) * CGFloat(maxTop)), 0), maxTop)
            }),
            Control(id: "add", rect: box(12, bottom + 8, 25, 18), click: { [self] in popUp(shell.playlistMenu(), at: 12, height - 12) }),
            Control(id: "find", rect: box(70, bottom + 8, 25, 18), click: find),
            Control(id: "skin", rect: box(99, bottom + 8, 25, 18), click: { [self] in popUp(shell.skinMenu(), at: 99, height - 12) }),
            Control(id: "list", rect: box(width - 46, bottom + 8, 25, 18), click: { [self] in
                popUp(shell.playlistMenu(), at: width - 46, height - 12)
            }),
        ]
        for (index, verb) in ["previous", "play", "pause", "stop", "next", "eject"].enumerated() {
            list.append(Control(id: "mini-\(verb)", rect: box(right + 4 + index * 9, bottom + 21, 9, 10), click: { [self] in
                switch verb {
                case "play": player.play()
                case "eject": popUp(shell.playlistMenu(), at: right + 49, height - 6)
                default: player.transport(verb)
                }
            }))
        }
        return list
    }

    override func pressedOutsideControls(at point: CGPoint, event: NSEvent) {
        if point.x > nativeSize.width - 20 && point.y > nativeSize.height - 20 { return resize(from: event) }
        guard listRect.contains(point) else { return super.pressedOutsideControls(at: point, event: event) }
        let index = top + Int(point.y - listRect.minY) / Self.rowHeight
        player.selectedTrack = player.tracks.indices.contains(index) ? index : nil
        if event.clickCount == 2, let selected = player.selectedTrack { player.playTrack(at: selected) }
        needsDisplay = true
    }

    private func resize(from event: NSEvent) {
        guard let window else { return }
        let start = nativeSize, frame = window.frame, mouse = NSEvent.mouseLocation, zoom = shell.zoom
        while let next = window.nextEvent(matching: [.leftMouseDragged, .leftMouseUp]), next.type != .leftMouseUp {
            let now = NSEvent.mouseLocation
            let columns = ((now.x - mouse.x) / zoom / 25).rounded(), rows = ((mouse.y - now.y) / zoom / 29).rounded()
            nativeSize = CGSize(width: max(275, start.width + columns * 25), height: max(116, start.height + rows * 29))
            let size = CGSize(width: nativeSize.width * zoom, height: nativeSize.height * zoom)
            window.setFrame(CGRect(x: frame.minX, y: frame.maxY - size.height, width: size.width, height: size.height), display: true)
            needsDisplay = true
        }
        UserDefaults.standard.set(width, forKey: "listWidth")
        UserDefaults.standard.set(height, forKey: "listHeight")
    }

    override func scrollWheel(with event: NSEvent) {
        wheel -= event.scrollingDeltaY / (event.hasPreciseScrollingDeltas ? CGFloat(Self.rowHeight) : 1)
        let rows = Int(wheel)
        wheel -= CGFloat(rows)
        top = min(max(top + rows, 0), maxTop)
        needsDisplay = true
    }

    func moveSelection(by offset: Int) {
        guard !player.tracks.isEmpty else { return }
        select(min(max((player.selectedTrack ?? -offset) + offset, 0), player.tracks.count - 1))
    }

    private func select(_ index: Int) {
        player.selectedTrack = index
        if index < top { top = index }
        if index >= top + rowCount { top = index - rowCount + 1 }
        needsDisplay = true
    }

    func find() {
        let field = NSTextField(frame: CGRect(x: 0, y: 0, width: 240, height: 24))
        field.stringValue = search
        let alert = NSAlert()
        alert.messageText = "Find a track"
        alert.accessoryView = field
        alert.addButton(withTitle: "Find Next")
        alert.addButton(withTitle: "Cancel")
        alert.window.initialFirstResponder = field
        guard alert.runModal() == .alertFirstButtonReturn, !field.stringValue.isEmpty else { return }
        search = field.stringValue
        let count = player.tracks.count
        let start = (player.selectedTrack ?? -1) + 1
        let match = (0..<count).lazy.map { ($0 + start) % count }.first { [self] index in
            let track = player.tracks[index]
            return "\(track.artist) \(track.title)".localizedStandardContains(search)
        }
        if let match { select(match) } else { NSSound.beep() }
    }

    override func paint(_ c: Canvas) {
        top = min(top, maxTop)
        paintFrame(c)
        paintTracks(c)

        let bottom = height - 38
        if player.status.state != .stopped {
            c.text("\(clock(player.position))/\(clock(player.status.duration))", at: width - 143, bottom + 10)
            let position = Int(player.position)
            c.text(String(format: "%02d", min(position / 60, 99)), at: width - 84, bottom + 23)
            c.text(String(format: "%02d", position % 60), at: width - 71, bottom + 23)
        }
    }

    private func paintFrame(_ c: Canvas) {
        let row = isActive ? 0 : 21
        for x in stride(from: 25, to: width - 25, by: 25) { c.draw(.pledit, box(127, row, 25, 20), at: x, 0) }
        c.draw(.pledit, box(0, row, 25, 20), at: 0, 0)
        c.draw(.pledit, box(26, row, 100, 20), at: (width - 100) / 2, 0)
        c.draw(.pledit, box(153, row, 25, 20), at: width - 25, 0)
        if pressed == "close" { c.draw(.pledit, box(52, 42, 9, 9), at: width - 11, 3) }

        let bottom = height - 38
        c.clipped(to: box(0, 20, width, bottom - 20)) {
            c.fill(box(12, 20, width - 32, bottom - 20), c.skin.listBackground.cgColor)
            for y in stride(from: 20, to: bottom, by: 29) {
                c.draw(.pledit, box(0, 42, 12, 29), at: 0, y)
                c.draw(.pledit, box(31, 42, 20, 29), at: width - 20, y)
            }
        }
        let travel = bottom - 20 - 18
        c.draw(.pledit, box(pressed == "scroll" ? 61 : 52, 53, 8, 18), at: width - 15, 20 + (maxTop == 0 ? 0 : travel * top / maxTop))

        for x in stride(from: 125, to: width - 150, by: 25) { c.draw(.pledit, box(179, 0, 25, 38), at: x, bottom) }
        c.draw(.pledit, box(0, 72, 125, 38), at: 0, bottom)
        c.draw(.pledit, box(126, 72, 150, 38), at: width - 150, bottom)
    }

    private func paintTracks(_ c: Canvas) {
        let skin = c.skin
        let font = NSFont(name: skin.listFont, size: 9) ?? .systemFont(ofSize: 9)
        let area = listRect
        guard !player.tracks.isEmpty else {
            let message = player.loadingTracks ? "Loading \(player.playlist?.name ?? "")…"
                : player.playlist == nil ? "Waiting for Music…" : "\(player.playlist!.name) has no tracks"
            return c.label(message, in: area, font: font, color: skin.listText)
        }
        for index in top..<min(top + rowCount, player.tracks.count) {
            let track = player.tracks[index]
            let y = area.minY + CGFloat((index - top) * Self.rowHeight)
            if index == player.selectedTrack {
                c.fill(CGRect(x: area.minX, y: y, width: area.width, height: CGFloat(Self.rowHeight)), skin.listSelected.cgColor)
            }
            let color = track.id == player.status.trackID ? skin.listCurrent : skin.listText
            let name = track.artist.isEmpty ? track.title : "\(track.artist) - \(track.title)"
            let row = CGRect(x: area.minX + 2, y: y + 1, width: area.width - 4, height: CGFloat(Self.rowHeight - 1))
            c.label("\(index + 1). \(name)", in: row.insetBy(dx: 17, dy: 0).offsetBy(dx: -17, dy: 0), font: font, color: color)
            c.label(track.time, in: row, font: font, color: color, alignment: .right)
        }
    }
}
