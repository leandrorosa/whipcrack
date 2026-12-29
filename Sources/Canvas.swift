import AppKit

func box(_ x: Int, _ y: Int, _ width: Int, _ height: Int) -> CGRect {
    CGRect(x: x, y: y, width: width, height: height)
}

/// Draws skin sprites in skin pixels, with the origin at the top left.
struct Canvas {
    let context: CGContext
    let skin: Skin

    init(size: CGSize, scale: CGFloat, skin: Skin) {
        self.skin = skin
        context = CGContext(
            data: nil, width: Int(size.width * scale), height: Int(size.height * scale), bitsPerComponent: 8,
            bytesPerRow: 0, space: CGColorSpace(name: CGColorSpace.sRGB)!,
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
        context.interpolationQuality = .none
        context.setShouldAntialias(true)
        context.scaleBy(x: scale, y: -scale)
        context.translateBy(x: 0, y: -size.height)
    }

    func draw(_ sheet: Sheet, _ source: CGRect, at x: Int, _ y: Int) {
        guard let sprite = skin.sheets[sheet]?.cropping(to: source) else { return }
        context.saveGState()
        context.translateBy(x: CGFloat(x), y: CGFloat(y + sprite.height))
        context.scaleBy(x: 1, y: -1)
        context.draw(sprite, in: CGRect(x: 0, y: 0, width: sprite.width, height: sprite.height))
        context.restoreGState()
    }

    func fill(_ rect: CGRect, _ color: CGColor) {
        context.setFillColor(color)
        context.fill(rect)
    }

    func clipped(to rect: CGRect, _ body: () -> Void) {
        context.saveGState()
        context.clip(to: rect)
        body()
        context.restoreGState()
    }

    func text(_ string: String, at x: Int, _ y: Int) {
        for (index, cell) in PixelFont.cells(string).enumerated() {
            draw(.text, box(cell.column * 5, cell.row * 6, 5, 6), at: x + index * 5, y)
        }
    }

    func label(_ string: String, in rect: CGRect, font: NSFont, color: NSColor, alignment: NSTextAlignment = .left) {
        let style = NSMutableParagraphStyle()
        style.lineBreakMode = .byTruncatingTail
        style.alignment = alignment
        let previous = NSGraphicsContext.current
        NSGraphicsContext.current = NSGraphicsContext(cgContext: context, flipped: true)
        NSAttributedString(string: string, attributes: [.font: font, .foregroundColor: color, .paragraphStyle: style])
            .draw(with: rect, options: [.usesLineFragmentOrigin, .truncatesLastVisibleLine])
        NSGraphicsContext.current = previous
    }
}

/// The character layout of text.bmp.
enum PixelFont {
    static let rows = [
        "ABCDEFGHIJKLMNOPQRSTUVWXYZ\"@   ",
        "0123456789….:()-'!_+\\/[]^&%,=$#",
        "ÅÖÄ?*",
    ]

    private static let positions: [Character: (column: Int, row: Int)] = {
        var map: [Character: (column: Int, row: Int)] = [:]
        for (row, characters) in rows.enumerated() {
            for (column, character) in characters.enumerated() { map[character] = (column, row) }
        }
        return map
    }()

    static func cells(_ string: String) -> [(column: Int, row: Int)] {
        string.uppercased().map { character in
            positions[character]
                ?? positions[Character(String(character).folding(options: .diacriticInsensitive, locale: nil))]
                ?? positions["?"]!
        }
    }
}
