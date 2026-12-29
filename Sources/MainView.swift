import AppKit

final class MainView: SkinView {
    enum Visual: Int { case bars, wave, off }

    let tap = AudioTap()
    private let spectrum = Spectrum()
    private var visual = Visual(rawValue: UserDefaults.standard.integer(forKey: "visual")) ?? .bars
    private var showsRemaining = UserDefaults.standard.bool(forKey: "remaining")
    private var seekTarget: Double?
    private var volumeDrag = false
    private var ticks = 0

    init(player: Player, shell: Shell) {
        super.init(player: player, shell: shell, size: CGSize(width: 275, height: 116))
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    /// Runs 30 times a second.
    func tick() {
        ticks += 1
        if visual != .off && player.status.state == .playing { tap.start() } else { tap.stop() }
        guard window?.occlusionState.contains(.visible) == true else { return }
        if visual == .bars { spectrum.update(tap.samples, sampleRate: tap.sampleRate) }
        needsDisplay = true
    }

    private static let transport: [(verb: String, x: Int, width: Int)] = [
        ("previous", 16, 23), ("play", 39, 23), ("pause", 62, 23), ("stop", 85, 23), ("next", 108, 22),
    ]

    override var controls: [Control] {
        let status = player.status
        var list = [
            Control(id: "menu", rect: box(6, 3, 9, 9), click: { [self] in popUp(shell.mainMenu(), at: 6, 12) }),
            Control(id: "minimize", rect: box(244, 3, 9, 9), click: { NSApp.hide(nil) }),
            Control(id: "close", rect: box(264, 3, 9, 9), click: { NSApp.terminate(nil) }),
            Control(id: "time", rect: box(36, 26, 63, 13), click: { [self] in
                showsRemaining.toggle()
                UserDefaults.standard.set(showsRemaining, forKey: "remaining")
            }),
            Control(id: "visual", rect: box(24, 43, 76, 16), click: { [self] in
                visual = Visual(rawValue: visual.rawValue + 1) ?? .bars
                UserDefaults.standard.set(visual.rawValue, forKey: "visual")
            }),
            Control(id: "volume", rect: box(107, 57, 68, 13), drag: { [self] point in
                volumeDrag = true
                player.setVolume(Int((point.x - 107 - 7) / 51 * 100))
            }, release: { [self] in volumeDrag = false }),
            Control(id: "eject", rect: box(136, 89, 22, 16), click: { [self] in popUp(shell.playlistMenu(), at: 136, 105) }),
            Control(id: "shuffle", rect: box(164, 89, 47, 15), click: player.toggleShuffle),
            Control(id: "repeat", rect: box(211, 89, 28, 15), click: player.cycleRepeat),
            Control(id: "eq", rect: box(219, 58, 23, 12), click: { [self] in shell.toggle(shell.equalizerWindow) }),
            Control(id: "pl", rect: box(242, 58, 23, 12), click: { [self] in shell.toggle(shell.playlistWindow) }),
        ]
        for button in Self.transport {
            list.append(Control(id: button.verb, rect: box(button.x, 88, button.width, 18), click: { [self] in
                button.verb == "play" ? player.play() : player.transport(button.verb)
            }))
        }
        if status.state != .stopped && status.duration > 0 {
            list.append(Control(id: "seek", rect: box(16, 72, 248, 10), drag: { [self] point in
                seekTarget = min(max((point.x - 16 - 14) / 219, 0), 1) * status.duration
            }, release: { [self] in
                if let seekTarget { player.seek(to: seekTarget) }
                seekTarget = nil
            }))
        }
        return list
    }

    override func paint(_ c: Canvas) {
        let status = player.status
        c.draw(.main, box(0, 0, 275, 116), at: 0, 0)
        c.draw(.titlebar, box(27, isActive ? 0 : 15, 275, 14), at: 0, 0)
        c.draw(.titlebar, box(304, 0, 8, 43), at: 10, 22)
        for (id, x, source) in [("menu", 6, 0), ("minimize", 244, 9), ("close", 264, 18)] where pressed == id {
            c.draw(.titlebar, box(source, 9, 9, 9), at: x, 3)
        }

        c.draw(.playpaus, box([.playing: 0, .paused: 9, .stopped: 18][status.state]!, 0, 9, 9), at: 26, 28)
        if status.state != .stopped { paintTime(c) }
        c.clipped(to: box(24, 43, 76, 16)) { paintVisual(c) }
        c.clipped(to: box(111, 27, 154, 6)) { paintMarquee(c) }
        if status.bitRate > 0 { c.text(padded(status.bitRate, 3), at: 111, 43) }
        if status.sampleRate > 0 { c.text(padded(status.sampleRate / 1000, 2), at: 156, 43) }
        c.draw(.monoster, box(29, 12, 27, 12), at: 212, 41)
        c.draw(.monoster, box(0, status.state == .stopped ? 12 : 0, 29, 12), at: 239, 41)

        c.draw(.volume, box(0, status.volume * 27 / 100 * 15, 68, 13), at: 107, 57)
        c.draw(.volume, box(pressed == "volume" ? 0 : 15, 422, 14, 11), at: 107 + status.volume * 51 / 100, 58)
        c.draw(.balance, box(9, 0, 38, 13), at: 177, 57)
        c.draw(.balance, box(15, 422, 14, 11), at: 177 + 12, 58)

        c.draw(.posbar, box(0, 0, 248, 10), at: 16, 72)
        if status.state != .stopped && status.duration > 0 {
            let fraction = min((seekTarget ?? player.position) / status.duration, 1)
            c.draw(.posbar, box(pressed == "seek" ? 278 : 248, 0, 29, 10), at: 16 + Int(219 * fraction), 72)
        }

        for (index, button) in Self.transport.enumerated() {
            c.draw(.cbuttons, box(index * 23, pressed == button.verb ? 18 : 0, button.width, 18), at: button.x, 88)
        }
        c.draw(.cbuttons, box(114, pressed == "eject" ? 16 : 0, 22, 16), at: 136, 89)

        func row(_ id: String, on: Bool) -> Int { (on ? 30 : 0) + (pressed == id ? 15 : 0) }
        c.draw(.shufrep, box(28, row("shuffle", on: status.shuffle), 47, 15), at: 164, 89)
        c.draw(.shufrep, box(0, row("repeat", on: status.repeatMode > 0), 28, 15), at: 211, 89)
        for (id, x, window) in [("eq", 0, shell.equalizerWindow), ("pl", 23, shell.playlistWindow)] {
            c.draw(.shufrep, box(x + (pressed == id ? 46 : 0), window?.isVisible == true ? 73 : 61, 23, 12), at: 219 + x, 58)
        }
    }

    private func paintTime(_ c: Canvas) {
        // The time blinks while paused.
        if player.status.state == .paused && ticks / 30 % 2 == 1 { return }
        let position = seekTarget ?? player.position
        let seconds = Int(showsRemaining ? max(player.status.duration - position, 0) : position)
        let minutes = min(seconds / 60, 99)
        for (x, digit) in [(48, minutes / 10), (60, minutes % 10), (78, seconds % 60 / 10), (90, seconds % 10)] {
            c.draw(.numbers, box(digit * 9, 0, 9, 13), at: x, 26)
        }
        guard showsRemaining else { return }
        if c.skin.hasMinusDigit {
            c.draw(.numbers, box(99, 0, 9, 13), at: 36, 26)
        } else {
            c.draw(.numbers, box(20, 6, 5, 1), at: 40, 32)
        }
    }

    private func paintMarquee(_ c: Canvas) {
        let status = player.status
        var text = "AppleAmp"
        if let seekTarget {
            text = "Seek to: \(clock(seekTarget))/\(clock(status.duration)) (\(Int(seekTarget / status.duration * 100))%)"
        } else if volumeDrag {
            text = "Volume: \(status.volume)%"
        } else if let problem = player.problem {
            text = problem
        } else if status.state != .stopped && !status.title.isEmpty {
            text = "\(player.trackLabel) (\(clock(status.duration)))"
        }
        guard text.count > 30 else { return c.text(text, at: 111, 27) }
        text += "  ***  "
        let offset = ticks / 6 * 5 % (text.count * 5)
        c.text(text + text, at: 111 - offset, 27)
    }

    private func paintVisual(_ c: Canvas) {
        let colors = c.skin.visColors
        switch visual {
        case .off:
            break
        case .bars:
            for bar in 0..<Spectrum.barCount {
                let height = Int(spectrum.bars[bar])
                for level in 0..<height { c.fill(box(24 + bar * 4, 58 - level, 3, 1), colors[17 - level]) }
                let peak = Int(spectrum.peaks[bar])
                if peak > 0 { c.fill(box(24 + bar * 4, 59 - peak, 3, 1), colors[23]) }
            }
        case .wave:
            let samples = tap.samples
            for x in 0..<76 {
                let sample = samples[x * samples.count / 76]
                let y = min(max(Int(8 - sample * 16), 0), 15)
                c.fill(box(24 + x, 43 + y, 1, 1), colors[18 + min(abs(y - 8) / 2, 4)])
            }
        }
    }

    private func padded(_ number: Int, _ width: Int) -> String {
        String(repeating: " ", count: max(0, width - String(number).count)) + String(number)
    }
}

func clock(_ seconds: Double) -> String {
    let total = Int(seconds)
    return "\(total / 60):" + String(format: "%02d", total % 60)
}
