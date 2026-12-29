import AppKit

final class EqualizerView: SkinView {
    init(player: Player, shell: Shell) {
        super.init(player: player, shell: shell, size: CGSize(width: 275, height: 116))
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    private func sliderX(_ index: Int) -> Int { index == 0 ? 21 : 60 + index * 18 }

    override var controls: [Control] {
        var list = [
            Control(id: "close", rect: box(264, 3, 9, 9), click: { [self] in shell.toggle(shell.equalizerWindow) }),
            Control(id: "on", rect: box(14, 18, 26, 12), click: player.toggleEqualizer),
            Control(id: "presets", rect: box(217, 18, 44, 12), click: { [self] in popUp(shell.presetMenu(), at: 217, 30) }),
        ]
        for index in 0..<11 {
            list.append(Control(id: "slider\(index)", rect: box(sliderX(index), 38, 14, 63), drag: { [self] point in
                let level = 12 - (point.y - 38 - 5) / 51 * 24
                // Zero is hard to hit by hand, so pull towards it.
                player.setLevel(index, to: abs(level) < 0.7 ? 0 : level)
            }))
        }
        return list
    }

    override func paint(_ c: Canvas) {
        c.draw(.eqmain, box(0, 0, 275, 116), at: 0, 0)
        c.draw(.eqmain, box(0, isActive ? 134 : 149, 275, 14), at: 0, 0)
        c.draw(.eqmain, box(0, pressed == "close" ? 125 : 116, 9, 9), at: 264, 3)
        c.draw(.eqmain, box(10 + (player.status.eqEnabled ? 59 : 0) + (pressed == "on" ? 118 : 0), 119, 26, 12), at: 14, 18)
        c.draw(.eqmain, box(36, 119, 32, 12), at: 40, 18)
        c.draw(.eqmain, box(224, pressed == "presets" ? 176 : 164, 44, 12), at: 217, 18)

        for (index, level) in player.levels.enumerated() {
            let fraction = min(max((level + 12) / 24, 0), 1)
            let frame = Int((fraction * 27).rounded())
            let x = sliderX(index)
            c.draw(.eqmain, box(13 + frame % 14 * 15, 164 + frame / 14 * 65, 14, 63), at: x, 38)
            c.draw(.eqmain, box(0, pressed == "slider\(index)" ? 176 : 164, 11, 11), at: x + 1, 38 + Int((1 - fraction) * 51))
        }
        paintGraph(c)
    }

    private func paintGraph(_ c: Canvas) {
        c.draw(.eqmain, box(0, 294, 113, 19), at: 86, 17)
        func row(_ level: Double) -> Int { min(max(Int((9 - level / 12 * 9).rounded()), 0), 18) }
        c.draw(.eqmain, box(0, 314, 113, 1), at: 86, 17 + row(player.levels[0]))

        let bands = Array(player.levels.dropFirst())
        var previous: Int?
        for x in 0..<109 {
            let place = Double(x) / 108 * 9
            let left = min(Int(place), 8)
            let blend = (1 - cos((place - Double(left)) * .pi)) / 2
            let y = row(bands[left] * (1 - blend) + bands[left + 1] * blend)
            let from = previous ?? y
            for dot in min(from, y)...max(from, y) { c.draw(.eqmain, box(115, 294 + dot, 1, 1), at: 88 + x, 17 + dot) }
            previous = y
        }
    }
}
