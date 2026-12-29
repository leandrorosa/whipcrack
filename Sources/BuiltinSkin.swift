import AppKit

private func rgb(_ hex: Int) -> CGColor {
    CGColor(srgbRed: CGFloat(hex >> 16) / 255, green: CGFloat(hex >> 8 & 255) / 255, blue: CGFloat(hex & 255) / 255, alpha: 1)
}

private let body = rgb(0x34373F), light = rgb(0x6B707C), dark = rgb(0x17181C)
private let screen = rgb(0x0B1012), dim = rgb(0x1E2A2C), ink = rgb(0xFFB454), label = rgb(0xAEB4C0)
private let face = rgb(0x4A4E59), facePressed = rgb(0x2A2C33)

/// Paints one sprite sheet, with the origin at the top left.
private struct Painter {
    let context: CGContext
    let height: Int

    init(_ width: Int, _ height: Int) {
        self.height = height
        context = CGContext(
            data: nil, width: width, height: height, bitsPerComponent: 8, bytesPerRow: 0,
            space: CGColorSpace(name: CGColorSpace.sRGB)!, bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)!
        fill(0, 0, width, height, body)
    }

    var image: CGImage { context.makeImage()! }

    func fill(_ x: Int, _ y: Int, _ w: Int, _ h: Int, _ color: CGColor) {
        context.setFillColor(color)
        context.fill(CGRect(x: x, y: height - y - h, width: w, height: h))
    }

    func raised(_ x: Int, _ y: Int, _ w: Int, _ h: Int, _ color: CGColor = face) {
        fill(x, y, w, h, dark)
        fill(x, y, w - 1, h - 1, light)
        fill(x + 1, y + 1, w - 2, h - 2, color)
    }

    func sunken(_ x: Int, _ y: Int, _ w: Int, _ h: Int, _ color: CGColor = screen) {
        fill(x, y, w, h, light)
        fill(x, y, w - 1, h - 1, dark)
        fill(x + 1, y + 1, w - 2, h - 2, color)
    }

    func button(_ x: Int, _ y: Int, _ w: Int, _ h: Int, pressed: Bool) {
        if pressed { sunken(x, y, w, h, facePressed) } else { raised(x, y, w, h) }
    }

    /// Each string is a row; # sets a pixel.
    func icon(_ rows: [String], _ x: Int, _ y: Int, _ color: CGColor) {
        for (dy, row) in rows.enumerated() {
            for (dx, mark) in row.enumerated() where mark == "#" { fill(x + dx, y + dy, 1, 1, color) }
        }
    }

    func text(_ string: String, _ x: Int, _ y: Int, _ color: CGColor) {
        for (index, character) in string.enumerated() {
            guard let glyph = glyphs[character] else { continue }
            for (dy, digit) in glyph.enumerated() {
                let bits = digit.hexDigitValue!
                for dx in 0..<4 where bits & (8 >> dx) != 0 { fill(x + index * 5 + dx, y + dy, 1, 1, color) }
            }
        }
    }

    func title(_ string: String, _ x: Int, _ y: Int, _ w: Int, _ h: Int, active: Bool) {
        fill(x, y, w, h, active ? face : body)
        let middle = y + h / 2
        for line in [middle - 2, middle, middle + 2] { fill(x + 18, line, w - 52, 1, active ? ink : light) }
        let width = string.count * 5
        fill(x + (w - width) / 2 - 4, y, width + 7, h, active ? face : body)
        text(string, x + (w - width) / 2, middle - 2, active ? ink : label)
    }
}

/// 4 by 5 pixel letters, one hex digit for each row.
private let glyphs: [Character: String] = [
    "A": "69F99", "B": "E9E9E", "C": "78887", "D": "E999E", "E": "F8E8F", "F": "F8E88", "G": "78B97", "H": "99F99",
    "I": "72227", "J": "11196", "K": "9ACA9", "L": "8888F", "M": "9FF99", "N": "9DB99", "O": "69996", "P": "E9E88",
    "Q": "699B7", "R": "E9EA9", "S": "7861E", "T": "72222", "U": "99996", "V": "99966", "W": "99FF9", "X": "99699",
    "Y": "55222", "Z": "F168F", "0": "6BD96", "1": "26227", "2": "E168F", "3": "E161E", "4": "99F11", "5": "F8E1E",
    "6": "68E96", "7": "F1244", "8": "69696", "9": "69716", "\"": "55000", "@": "69B87", "…": "0000A", ".": "00002",
    ":": "02020", "(": "24442", ")": "42224", "-": "00700", "'": "22000", "!": "22202", "_": "0000F", "+": "02720",
    "\\": "84421", "/": "12248", "[": "64446", "]": "62226", "^": "25000", "&": "4A4A5", "%": "91249", ",": "00024",
    "=": "07070", "$": "7A65E", "#": "5F5F5", "Å": "69F99", "Ö": "96996", "Ä": "96F99", "?": "E1602", "*": "05250",
]

private let closeIcon = ["#   #", " # # ", "  #  ", " # # ", "#   #"]
private let playIcon = ["#    ", "###  ", "#####", "###  ", "#    "]

extension Skin {
    static let builtin = Skin(
        sheets: [
            .main: mainSheet, .titlebar: titlebarSheet, .cbuttons: buttonSheet, .numbers: numberSheet,
            .playpaus: stateSheet, .posbar: positionSheet, .monoster: channelSheet, .shufrep: toggleSheet,
            .text: textSheet, .volume: sliderSheet(width: 68, x: 0, centered: false),
            .balance: sliderSheet(width: 38, x: 9, centered: true), .eqmain: equalizerSheet, .pledit: playlistSheet,
        ],
        visColors: [screen, dim] + (0..<16).map { row in
            CGColor(srgbRed: 1, green: 0.35 + 0.045 * CGFloat(row), blue: 0.2 + 0.02 * CGFloat(row), alpha: 1)
        } + [CGColor](repeating: ink, count: 5) + [label],
        listText: NSColor(cgColor: label)!, listCurrent: NSColor(cgColor: ink)!,
        listBackground: NSColor(cgColor: screen)!, listSelected: NSColor(hex: "3A4A55")!)

    private static var mainSheet: CGImage {
        let p = Painter(275, 116)
        p.raised(0, 0, 275, 116, body)
        p.sunken(9, 21, 94, 45)
        p.fill(73, 29, 2, 2, ink)
        p.fill(73, 34, 2, 2, ink)
        p.sunken(108, 23, 160, 14)
        p.sunken(108, 40, 19, 12)
        p.text("KBPS", 129, 43, label)
        p.sunken(153, 40, 14, 12)
        p.text("KHZ", 169, 43, label)
        return p.image
    }

    private static var titlebarSheet: CGImage {
        let p = Painter(344, 87)
        for (y, active) in [(0, true), (15, false)] {
            p.title("APPLEAMP", 27, y, 275, 14, active: active)
            windowButton(p, 27 + 6, y + 3, ["#####", "     ", "#####", "     ", "#####"], pressed: false)
            windowButton(p, 27 + 244, y + 3, ["     ", "     ", "     ", "     ", "#####"], pressed: false)
            windowButton(p, 27 + 254, y + 3, ["#####", "#####", "     ", "     ", "     "], pressed: false)
            windowButton(p, 27 + 264, y + 3, closeIcon, pressed: false)
        }
        for (y, pressed) in [(0, false), (9, true)] {
            windowButton(p, 0, y, ["#####", "     ", "#####", "     ", "#####"], pressed: pressed)
            windowButton(p, 9, y, ["     ", "     ", "     ", "     ", "#####"], pressed: pressed)
            windowButton(p, 18, y, closeIcon, pressed: pressed)
        }
        p.fill(304, 0, 8, 43, screen)
        return p.image
    }

    private static func windowButton(_ p: Painter, _ x: Int, _ y: Int, _ icon: [String], pressed: Bool) {
        p.button(x, y, 9, 9, pressed: pressed)
        p.icon(icon, x + 2, y + 2, pressed ? ink : label)
    }

    private static var buttonSheet: CGImage {
        let p = Painter(136, 36)
        let icons: [(x: Int, width: Int, rows: [String])] = [
            (0, 23, ["#     #", "#   ###", "# #####", "#   ###", "#     #"]),
            (23, 23, ["##     ", "####   ", "###### ", "####   ", "##     "]),
            (46, 23, ["## ##", "## ##", "## ##", "## ##", "## ##"]),
            (69, 23, ["#####", "#####", "#####", "#####", "#####"]),
            (92, 22, ["#     #", "###   #", "##### #", "###   #", "#     #"]),
            (114, 22, ["   #   ", "  ###  ", " ##### ", "       ", "#######"]),
        ]
        for icon in icons {
            let height = icon.x == 114 ? 16 : 18
            for (row, pressed) in [false, true].enumerated() {
                p.button(icon.x, row * height, icon.width, height, pressed: pressed)
                p.icon(icon.rows, icon.x + (icon.width - icon.rows[0].count) / 2, row * height + (height - 5) / 2,
                       pressed ? ink : label)
            }
        }
        return p.image
    }

    private static var numberSheet: CGImage {
        let p = Painter(108, 13)
        p.fill(0, 0, 108, 13, screen)
        // Segments a to g, one bit each from the lowest.
        let digits = [0x3F, 0x06, 0x5B, 0x4F, 0x66, 0x6D, 0x7D, 0x07, 0x7F, 0x6F, 0x00, 0x40]
        let segments = [(1, 0, 6, 2), (6, 1, 2, 5), (6, 7, 2, 5), (1, 11, 6, 2), (0, 7, 2, 5), (0, 1, 2, 5), (1, 5, 6, 2)]
        for (digit, bits) in digits.enumerated() {
            for (bit, s) in segments.enumerated() where bits & (1 << bit) != 0 {
                p.fill(digit * 9 + s.0, s.1, s.2, s.3, ink)
            }
        }
        return p.image
    }

    private static var stateSheet: CGImage {
        let p = Painter(42, 9)
        p.fill(0, 0, 42, 9, screen)
        p.icon(playIcon, 2, 2, ink)
        p.icon(["## ##", "## ##", "## ##", "## ##", "## ##"], 11, 2, ink)
        p.icon(["#####", "#####", "#####", "#####", "#####"], 20, 2, label)
        return p.image
    }

    private static var positionSheet: CGImage {
        let p = Painter(307, 10)
        p.sunken(0, 0, 248, 10)
        for (x, pressed) in [(248, false), (278, true)] {
            p.raised(x, 0, 29, 10, pressed ? ink : face)
            p.fill(x + 14, 2, 1, 6, pressed ? dark : ink)
        }
        return p.image
    }

    private static var channelSheet: CGImage {
        let p = Painter(56, 24)
        for (y, color) in [(0, ink), (12, light)] {
            p.text("STEREO", 0, y + 3, color)
            p.text("MONO", 33, y + 3, color)
        }
        return p.image
    }

    private static var toggleSheet: CGImage {
        let p = Painter(92, 85)
        for (row, look) in [(false, false), (true, false), (false, true), (true, true)].enumerated() {
            p.button(0, row * 15, 28, 15, pressed: look.0)
            p.text("REP", 7, row * 15 + 5, look.1 ? ink : label)
            p.button(28, row * 15, 47, 15, pressed: look.0)
            p.text("SHUFFLE", 34, row * 15 + 5, look.1 ? ink : label)
        }
        for (x, pressed) in [(0, false), (46, true)] {
            for (y, on) in [(61, false), (73, true)] {
                p.button(x, y, 23, 12, pressed: pressed)
                p.text("EQ", x + 7, y + 4, on ? ink : label)
                p.button(x + 23, y, 23, 12, pressed: pressed)
                p.text("PL", x + 30, y + 4, on ? ink : label)
            }
        }
        return p.image
    }

    private static var textSheet: CGImage {
        let p = Painter(155, 18)
        p.fill(0, 0, 155, 18, screen)
        for (row, characters) in PixelFont.rows.enumerated() { p.text(characters, 0, row * 6, ink) }
        return p.image
    }

    private static func sliderSheet(width: Int, x: Int, centered: Bool) -> CGImage {
        let p = Painter(68, 433)
        for frame in 0..<28 {
            p.sunken(x, frame * 15 + 3, width, 7)
            let length = (width - 4) * frame / 27
            p.fill(x + 2 + (centered ? (width - 4 - length) / 2 : 0), frame * 15 + 5, length, 3, ink)
        }
        for (x, pressed) in [(0, true), (15, false)] {
            p.raised(x, 422, 14, 11, pressed ? ink : face)
            p.fill(x + 6, 424, 2, 7, pressed ? dark : label)
        }
        return p.image
    }

    private static var equalizerSheet: CGImage {
        let p = Painter(275, 315)
        p.raised(0, 0, 275, 116, body)
        p.sunken(85, 16, 115, 21)
        for (text, y) in [("+12", 39), ("0", 67), ("-12", 95)] { p.text(text, 45, y, label) }
        p.text("PREAMP", 13, 105, label)
        for (band, text) in ["32", "64", "125", "250", "500", "1K", "2K", "4K", "8K", "16K"].enumerated() {
            p.text(text, 78 + band * 18 + 7 - text.count * 5 / 2, 105, label)
        }
        for (y, active) in [(134, true), (149, false)] {
            p.title("EQUALIZER", 0, y, 275, 14, active: active)
            windowButton(p, 264, y + 3, closeIcon, pressed: false)
        }
        windowButton(p, 0, 116, closeIcon, pressed: false)
        windowButton(p, 0, 125, closeIcon, pressed: true)
        for (x, on, pressed) in [(10, false, false), (69, true, false), (128, false, true), (187, true, true)] {
            p.button(x, 119, 26, 12, pressed: pressed)
            p.text("ON", x + 8, 123, on ? ink : label)
            p.button(x + 26, 119, 32, 12, pressed: pressed)
            p.text("AUTO", x + 32, 123, on ? ink : light)
        }
        for (y, pressed) in [(164, false), (176, true)] {
            p.button(224, y, 44, 12, pressed: pressed)
            p.text("PRESETS", 229, y + 4, pressed ? ink : label)
            p.raised(0, y, 11, 11, pressed ? ink : face)
            p.fill(2, y + 5, 7, 1, pressed ? dark : label)
        }
        for frame in 0..<28 {
            let x = 13 + frame % 14 * 15, y = 164 + frame / 14 * 65
            p.fill(x, y, 14, 63, body)
            p.sunken(x + 4, y, 6, 63)
            let length = 59 * frame / 27
            p.fill(x + 6, y + 61 - length, 2, length, ink)
        }
        p.fill(0, 294, 113, 19, screen)
        p.fill(0, 303, 113, 1, dim)
        p.fill(115, 294, 1, 19, ink)
        p.fill(0, 314, 113, 1, light)
        return p.image
    }

    private static var playlistSheet: CGImage {
        let p = Painter(280, 110)
        for (y, active) in [(0, true), (21, false)] {
            let color = active ? face : body
            for x in [0, 26, 51, 76, 101, 127, 153] {
                p.fill(x, y, 25, 20, color)
                for line in [7, 9, 11] { p.fill(x, y + line, 25, 1, active ? ink : light) }
            }
            p.fill(32, y, 88, 20, color)
            p.text("PLAYLIST EDITOR", 39, y + 7, active ? ink : label)
            p.fill(0, y, 8, 20, color)
            p.fill(162, y, 16, 20, color)
            windowButton(p, 153 + 14, y + 3, closeIcon, pressed: false)
            p.fill(0, y, 1, 20, light)
            p.fill(177, y, 1, 20, dark)
        }
        windowButton(p, 52, 42, closeIcon, pressed: true)
        p.fill(0, 42, 1, 29, light)
        p.fill(11, 42, 1, 29, dark)
        p.fill(31, 42, 1, 29, light)
        p.fill(35, 42, 10, 29, screen)
        p.fill(50, 42, 1, 29, dark)
        p.raised(52, 53, 8, 18)
        p.raised(61, 53, 8, 18, ink)

        p.fill(0, 72, 1, 38, light)
        for (x, text) in [(14, "LIST"), (72, "FIND"), (101, "SKIN")] {
            p.raised(x - 2, 80, 25, 18)
            p.text(text, x + 1, 86, label)
        }
        p.sunken(126 + 5, 80, 94, 10)
        p.sunken(126 + 63, 93, 30, 10)
        let icons = [
            ["#   #", "#  ##", "# ###", "#  ##", "#   #"], playIcon, ["## ##", "## ##", "## ##", "## ##", "## ##"],
            ["#####", "#####", "#####", "#####", "#####"], ["#   #", "##  #", "### #", "##  #", "#   #"],
            ["  #  ", " ### ", "#####", "     ", "#####"],
        ]
        for (index, icon) in icons.enumerated() { p.icon(icon, 126 + 6 + index * 9, 95, label) }
        p.raised(126 + 104, 80, 25, 18)
        p.text("LIST", 126 + 107, 86, label)
        p.icon(["    #", "   ##", "  ###", " ####", "#####"], 126 + 141, 101, light)
        p.fill(126 + 149, 72, 1, 38, dark)
        for x in [0, 126] { p.fill(x, 109, x == 0 ? 125 : 150, 1, dark) }
        p.fill(179, 37, 25, 1, dark)
        return p.image
    }
}
