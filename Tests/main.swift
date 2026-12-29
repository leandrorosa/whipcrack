import AppKit
import ImageIO

var failures = 0
func expect(_ condition: Bool, _ name: String) {
    print(condition ? "ok   " : "FAIL ", name)
    if !condition { failures += 1 }
}

@MainActor func render(_ shell: Shell, _ player: Player, into folder: URL, prefix: String) {
    let views: [(String, SkinView)] = [
        ("main", MainView(player: player, shell: shell)), ("equalizer", EqualizerView(player: player, shell: shell)),
        ("playlist", PlaylistView(player: player, shell: shell)),
    ]
    for (name, view) in views {
        write(view.image(scale: 3), folder.appendingPathComponent("\(prefix)-\(name).png"), "public.png")
    }
}

func write(_ image: CGImage, _ url: URL, _ type: String) {
    let destination = CGImageDestinationCreateWithURL(url as CFURL, type as CFString, 1, nil)!
    CGImageDestinationAddImage(destination, image, nil)
    CGImageDestinationFinalize(destination)
}

func pack(_ files: [URL], into archive: URL) throws {
    let zip = Process()
    zip.executableURL = URL(fileURLWithPath: "/usr/bin/zip")
    zip.arguments = ["-q", "-j", archive.path] + files.map(\.path)
    try zip.run()
    zip.waitUntilExit()
}

@MainActor func runTests() throws {
    let output = URL(fileURLWithPath: "build/render")
    let scratch = URL(fileURLWithPath: "build/scratch-\(UUID().uuidString)")
    for folder in [output, scratch] { try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true) }
    defer { try? FileManager.default.removeItem(at: scratch) }

    // Text
    expect(PixelFont.cells("a").first! == (0, 0), "text maps letters")
    expect(PixelFont.cells("ã").first! == (0, 0), "text folds accents")
    expect(PixelFont.cells("ä").first! == (2, 2), "text keeps its own umlauts")
    expect(PixelFont.cells("音").first! == (3, 2), "text shows ? for unknown characters")
    expect(clock(125.9) == "2:05", "clock pads seconds")

    // Docking
    let anchor = CGRect(x: 100, y: 100, width: 275, height: 116)
    let below = CGRect(x: 104, y: -21, width: 275, height: 116)
    expect(Dock.snap(below, to: [anchor], screen: nil) == CGPoint(x: 100, y: -16), "windows snap edge to edge")
    let far = CGRect(x: 500, y: 500, width: 275, height: 116)
    expect(Dock.snap(far, to: [anchor], screen: nil) == far.origin, "distant windows do not snap")

    // Spectrum
    let spectrum = Spectrum()
    let tone = (0..<AudioTap.sampleCount).map { Float(sin(2 * .pi * 1000 * Double($0) / 48000)) }
    spectrum.update(tone, sampleRate: 48000)
    let loudest = spectrum.bars.indices.max { spectrum.bars[$0] < spectrum.bars[$1] }!
    expect(Spectrum.edge(loudest)...Spectrum.edge(loudest + 1) ~= 1000, "a 1 kHz tone lights the 1 kHz bar")
    expect(spectrum.bars[0] < 1 && spectrum.bars[18] < 1, "a 1 kHz tone leaves the outer bars dark")
    let quiet = Spectrum()
    quiet.update([Float](repeating: 0, count: AudioTap.sampleCount), sampleRate: 48000)
    expect(quiet.bars.allSatisfy { $0 == 0 }, "silence shows no bars")

    // Skins
    var bitmaps: [URL] = []
    for (sheet, image) in Skin.builtin.sheets where sheet != .balance {
        bitmaps.append(scratch.appendingPathComponent("\(sheet.rawValue.uppercased()).BMP"))
        write(image, bitmaps.last!, "com.microsoft.bmp")
    }
    let style = scratch.appendingPathComponent("PLEDIT.TXT")
    try "[Text]\r\nNormal=#00FF00\r\nCurrent=FFFFFF\r\nFont=Verdana\r\n".write(to: style, atomically: false, encoding: .utf8)
    let vis = scratch.appendingPathComponent("viscolor.txt")
    try "1,2,3, // background\r\n255,0,0,\r\n".write(to: vis, atomically: false, encoding: .utf8)
    let archive = scratch.appendingPathComponent("test.wsz")
    try pack(bitmaps + [style, vis], into: archive)
    let loaded = try Skin(contentsOf: archive)
    expect(loaded.sheets.count == Sheet.allCases.count, "a .wsz file loads every sheet")
    expect(loaded.sheets[.balance]!.height == 433, "a missing balance.bmp uses volume.bmp")
    expect(loaded.listText == NSColor(hex: "00FF00") && loaded.listCurrent == NSColor(hex: "FFFFFF"), "pledit.txt sets colors")
    expect(loaded.listFont == "Verdana", "pledit.txt sets the font")
    expect(loaded.visColors.count == 24 && loaded.visColors[1].components! == [1, 0, 0, 1], "viscolor.txt sets colors")
    let junk = scratch.appendingPathComponent("junk.wsz")
    try pack([style], into: junk)
    expect((try? Skin(contentsOf: junk)) == nil, "a file without main.bmp is rejected")

    // AppleScript
    let source = try String(contentsOfFile: "Resources/Music.applescript", encoding: .utf8)
    let probe = source + "\non echo(a, b, c)\nreturn {a, b, joined(c), joined({true, false})}\nend echo\n"
    let client = MusicClient(source: probe)
    var echoed: Result<NSAppleEventDescriptor, MusicError>?
    client.call("echo", [42, "O'Brien \"live\"", [1.5, -12.0]]) { echoed = $0 }
    let deadline = Date().addingTimeInterval(20)
    while echoed == nil && Date() < deadline { RunLoop.main.run(until: Date().addingTimeInterval(0.05)) }
    switch echoed {
    case .success(let answer):
        expect(answer.items.first?.int32Value == 42, "script handlers take numbers")
        expect(answer.items.dropFirst().first?.stringValue == "O'Brien \"live\"", "script handlers take quoted text")
        expect(answer.items[2].lines.count == 2, "script handlers take lists")
        expect(answer.items.last?.lines == ["true", "false"], "script flags arrive as true and false")
    case .failure(let error): expect(false, "script runs: \(error)")
    case nil: expect(false, "script answers in time")
    }

    // Player answers
    func list(_ values: [NSAppleEventDescriptor]) -> NSAppleEventDescriptor {
        let answer = NSAppleEventDescriptor.list()
        for (index, value) in values.enumerated() { answer.insert(value, at: index + 1) }
        return answer
    }
    func text(_ string: String) -> NSAppleEventDescriptor { NSAppleEventDescriptor(string: string) }
    func number(_ value: Int32) -> NSAppleEventDescriptor { NSAppleEventDescriptor(int32: value) }
    let status = Status(list([
        number(1), number(70), NSAppleEventDescriptor(boolean: true), number(2), NSAppleEventDescriptor(boolean: true),
        NSAppleEventDescriptor(double: 83.5), text("Construção"), text("Chico Buarque"), NSAppleEventDescriptor(double: 383),
        text("T2"), number(256), number(44100),
    ]))
    expect(status.state == .playing && status.shuffle && status.trackID == "T2" && status.sampleRate == 44100, "status parses")
    expect(Status(list([])).state == .stopped, "an empty status means stopped")
    let tracks = Player.tracks(from: list([
        text("T1\u{1F}T2\u{1F}T3"), text("Águas de Março\u{1F}Construção\u{1F}Radio"),
        text("Elis Regina & Tom Jobim\u{1F}Chico Buarque\u{1F}"), text("3:32\u{1F}6:23\u{1F}missing value"),
    ]))
    expect(tracks.count == 3 && tracks[1].title == "Construção" && tracks[2].time == "", "track columns parse")

    let rows = [
        // id, title, artist, time, album, album artist, compilation, favorite, disc, track
        ["A3", "Ten", "Zed", "1:00", "Long", "Zed", "false", "true", "1", "10"],
        ["A2", "Two", "Zed feat. Al", "1:00", "Long", "Zed", "false", "true", "1", "2"],
        ["A4", "Disc two", "Zed", "1:00", "Long", "Zed", "false", "true", "2", "1"],
        ["B1", "One", "Ana", "1:00", "Mix", "", "true", "false", "1", "1"],
        ["B2", "Two", "Bob", "1:00", "Mix", "", "true", "false", "1", "2"],
        ["C1", "Loose", "Cid", "1:00", "", "", "false", "false", "0", "0"],
        ["D1", "Other", "Ana", "1:00", "Long", "Ana", "false", "false", "1", "1"],
    ]
    let columns = (0..<10).map { column in text(rows.map { $0[column] }.joined(separator: "\u{1F}")) }
    let albums = Player.albums(from: list(columns))
    expect(albums.map(\.artist) == ["Ana", "Various Artists", "Zed"], "albums group by album artist and sort")
    expect(albums.last?.tracks.map(\.id) == ["A2", "A3", "A4"], "album tracks follow disc and track number")
    expect(albums.map(\.favorite) == [false, false, true], "favorite albums are marked")
    expect(Player.albums(from: list(Array(columns.dropLast()))).isEmpty, "a short album answer is ignored")

    var queue = Queue(playlist: nil, album: nil, tracks: tracks, current: 0)
    expect(queue.step(1, shuffle: false, wraps: false) == 1 && queue.step(1, shuffle: false, wraps: false) == 2, "next follows the list")
    expect(queue.step(1, shuffle: false, wraps: false) == nil && queue.current == 2, "next stops at the end")
    expect(queue.step(1, shuffle: false, wraps: true) == 0 && queue.step(-1, shuffle: false, wraps: true) == 2, "repeat wraps both ways")
    expect(queue.follow("T2") && queue.current == 1 && !queue.follow("elsewhere"), "the queue follows Music")
    let visited = [queue.current] + (0..<2).compactMap { _ in queue.step(1, shuffle: true, wraps: false) }
    expect(Set(visited) == [0, 1, 2], "shuffle plays every track once")
    expect(queue.step(-1, shuffle: true, wraps: false) == visited[1], "previous goes back in shuffle order")

    // Pictures to look at
    let player = Player(music: client, library: client)
    player.preview(status: status, tracks: tracks, levels: [3, 8, 6, 3, 0, -4, -4, 0, 4, 7, 9])
    player.selectedTrack = 0
    let shell = Shell(player: player)
    render(shell, player, into: output, prefix: "builtin")
    for path in CommandLine.arguments.dropFirst() {
        let file = URL(fileURLWithPath: path)
        shell.skin = try Skin(contentsOf: file)
        render(shell, player, into: output, prefix: file.deletingPathExtension().lastPathComponent)
    }
}

try MainActor.assumeIsolated { try runTests() }
print(failures == 0 ? "all passed" : "\(failures) failed")
exit(failures == 0 ? 0 : 1)
