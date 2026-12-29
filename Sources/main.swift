import AppKit

let source = try String(contentsOf: Bundle.main.url(forResource: "Music", withExtension: "applescript")!, encoding: .utf8)
let shell = MainActor.assumeIsolated { Shell(player: Player(music: MusicClient(source: source), library: MusicClient(source: source))) }
MainActor.assumeIsolated {
    NSApplication.shared.delegate = shell
    NSApplication.shared.setActivationPolicy(.regular)
    NSApplication.shared.run()
}
