import AppKit

enum Sheet: String, CaseIterable {
    case main, titlebar, cbuttons, numbers, playpaus, posbar, monoster, shufrep, text, volume, balance, eqmain, pledit
}

struct SkinError: LocalizedError {
    let errorDescription: String?
}

struct Skin {
    var sheets: [Sheet: CGImage]
    /// nums_ex.bmp has its own minus sign; numbers.bmp borrows a line from the digit 2.
    var hasMinusDigit = false
    var visColors: [CGColor]
    var listText: NSColor
    var listCurrent: NSColor
    var listBackground: NSColor
    var listSelected: NSColor
    var listFont = "Arial"

    /// Reads a classic .wsz file. Anything the skin leaves out comes from the built-in skin.
    init(contentsOf file: URL) throws {
        var files: [String: Data] = [:]
        let listing = String(decoding: try Self.unzip(["-Z1", file.path]), as: UTF8.self)
        for entry in listing.split(separator: "\n") {
            let name = entry.split(separator: "/").last!.lowercased()
            guard name.hasSuffix(".bmp") || name.hasSuffix(".txt") else { continue }
            // unzip reads entry names as patterns.
            let pattern = entry.map { "[]*?\\".contains($0) ? "\\\($0)" : "\($0)" }.joined()
            files[name] = try Self.unzip(["-p", file.path, pattern])
        }
        guard let main = files["main.bmp"].flatMap(Self.bitmap) else {
            throw SkinError(errorDescription: "\(file.lastPathComponent) is not a Winamp 2 skin: it has no readable main.bmp.")
        }

        self = .builtin
        for sheet in Sheet.allCases {
            if let image = files["\(sheet.rawValue).bmp"].flatMap(Self.bitmap) { sheets[sheet] = image }
        }
        sheets[.main] = main
        if let image = files["nums_ex.bmp"].flatMap(Self.bitmap) {
            sheets[.numbers] = image
            hasMinusDigit = true
        } else {
            hasMinusDigit = files["numbers.bmp"] == nil
        }
        if files["balance.bmp"] == nil, files["volume.bmp"] != nil { sheets[.balance] = sheets[.volume] }
        if let text = files["viscolor.txt"].flatMap(Self.text) { readVisColors(text) }
        if let text = files["pledit.txt"].flatMap(Self.text) { readListStyle(text) }
    }

    init(sheets: [Sheet: CGImage], visColors: [CGColor], listText: NSColor, listCurrent: NSColor,
         listBackground: NSColor, listSelected: NSColor) {
        self.sheets = sheets
        self.visColors = visColors
        self.listText = listText
        self.listCurrent = listCurrent
        self.listBackground = listBackground
        self.listSelected = listSelected
        hasMinusDigit = true
    }

    mutating func readVisColors(_ text: String) {
        let colors = text.split(whereSeparator: \.isNewline).compactMap { line -> CGColor? in
            let parts = line.split(whereSeparator: { !$0.isNumber }).prefix(3).compactMap { Double($0) }
            guard parts.count == 3 else { return nil }
            return CGColor(srgbRed: parts[0] / 255, green: parts[1] / 255, blue: parts[2] / 255, alpha: 1)
        }
        for (index, color) in colors.prefix(visColors.count).enumerated() { visColors[index] = color }
    }

    mutating func readListStyle(_ text: String) {
        for line in text.split(whereSeparator: \.isNewline) {
            let parts = line.split(separator: "=", maxSplits: 1).map { $0.trimmingCharacters(in: .whitespaces) }
            guard parts.count == 2 else { continue }
            let key = parts[0].lowercased()
            if key == "font" { listFont = parts[1] }
            guard let color = NSColor(hex: parts[1]) else { continue }
            switch key {
            case "normal": listText = color
            case "current": listCurrent = color
            case "normalbg": listBackground = color
            case "selectedbg": listSelected = color
            default: break
            }
        }
    }

    private static func unzip(_ arguments: [String]) throws -> Data {
        let unzip = Process()
        let output = Pipe()
        unzip.executableURL = URL(fileURLWithPath: "/usr/bin/unzip")
        unzip.arguments = arguments
        unzip.standardInput = FileHandle.nullDevice
        unzip.standardOutput = output
        unzip.standardError = FileHandle.nullDevice
        try unzip.run()
        let bytes = output.fileHandleForReading.readDataToEndOfFile()
        unzip.waitUntilExit()
        return bytes
    }

    private static func text(_ bytes: Data) -> String? {
        String(data: bytes, encoding: .isoLatin1)
    }

    /// Decodes once into plain pixels. ImageIO would decode again on every draw.
    private static func bitmap(_ bytes: Data) -> CGImage? {
        guard let source = CGImageSourceCreateWithData(bytes as CFData, nil),
              let image = CGImageSourceCreateImageAtIndex(source, 0, nil),
              let context = CGContext(
                  data: nil, width: image.width, height: image.height, bitsPerComponent: 8, bytesPerRow: 0,
                  space: CGColorSpace(name: CGColorSpace.sRGB)!, bitmapInfo: CGImageAlphaInfo.noneSkipLast.rawValue)
        else { return nil }
        context.draw(image, in: CGRect(x: 0, y: 0, width: image.width, height: image.height))
        return context.makeImage()
    }
}

extension NSColor {
    convenience init?(hex: String) {
        let digits = hex.drop { $0 == "#" }.prefix(6)
        guard digits.count == 6, let value = Int(digits, radix: 16) else { return nil }
        self.init(srgbRed: CGFloat(value >> 16) / 255, green: CGFloat(value >> 8 & 255) / 255,
                  blue: CGFloat(value & 255) / 255, alpha: 1)
    }
}
