import AppKit

enum PlayState: Int { case stopped, playing, paused }

struct Status {
    var state = PlayState.stopped
    var volume = 0
    var shuffle = false
    var repeatMode = 0
    var eqEnabled = false
    var position = 0.0
    var title = ""
    var artist = ""
    var duration = 0.0
    var trackID = ""
    var bitRate = 0
    var sampleRate = 0

    init() {}

    init(_ answer: NSAppleEventDescriptor) {
        let items = answer.items
        guard items.count >= 5 else { return }
        state = PlayState(rawValue: Int(items[0].int32Value)) ?? .stopped
        volume = Int(items[1].int32Value)
        shuffle = items[2].booleanValue
        repeatMode = Int(items[3].int32Value)
        eqEnabled = items[4].booleanValue
        guard items.count >= 10 else { return }
        position = items[5].doubleValue
        title = items[6].stringValue ?? ""
        artist = items[7].stringValue ?? ""
        duration = items[8].doubleValue
        trackID = items[9].stringValue ?? ""
        guard items.count >= 12 else { return }
        bitRate = Int(items[10].int32Value)
        sampleRate = Int(items[11].int32Value)
    }
}

struct Playlist { let id, name: String }
struct Track { let id, title, artist, time: String }

struct Album {
    let title, artist: String
    let favorite: Bool
    let tracks: [Track]

    func isSame(as other: Album?) -> Bool { title == other?.title && artist == other?.artist }
}

@MainActor
final class Player {
    private let music: MusicClient
    /// Reading a big library is slow, so it must not hold up the transport.
    private let library: MusicClient
    private var polling = false
    private var changes = 0
    private var polledAt = Date()

    private(set) var status = Status()
    private(set) var problem: String?
    private(set) var playlists: [Playlist] = []
    private(set) var playlist: Playlist?
    private(set) var albums: [Album] = []
    private(set) var album: Album?
    private(set) var loadingAlbums = false
    private var queue: Queue?
    private var startedAt = Date.distantPast
    private var queuedAlbum: Album?
    private var waitingAlbum: (Album, Int)?
    private var buildingAlbum = false
    private(set) var tracks: [Track] = []
    private(set) var loadingTracks = false
    private(set) var levels = [Double](repeating: 0, count: 11)
    private(set) var presets: [String] = []
    var selectedTrack: Int?
    var onChange: () -> Void = {}

    init(music: MusicClient, library: MusicClient) {
        self.music = music
        self.library = library
    }

    var position: Double {
        guard status.state == .playing else { return status.position }
        return min(status.position + Date().timeIntervalSince(polledAt), max(status.duration, status.position))
    }

    var trackLabel: String {
        status.artist.isEmpty ? status.title : "\(status.artist) - \(status.title)"
    }

    func poll() {
        guard !polling else { return }
        polling = true
        let changesAtStart = changes
        music.call("playerstatus") { [self] outcome in
            polling = false
            switch outcome {
            case .success(let answer):
                problem = nil
                // The user moved something after this poll was queued, so its answer is old.
                guard changes == changesAtStart else { return }
                let wasConnected = !playlists.isEmpty
                status = Status(answer)
                polledAt = Date()
                followMusic()
                if !wasConnected && answer.numberOfItems > 0 { connect() }
            case .failure(let error):
                problem = error.code == -1743
                    ? "Allow AppleAmp to control Music in System Settings > Privacy & Security > Automation"
                    : error.message
            }
            onChange()
        }
    }

    private func connect() {
        loadPlaylists()
        loadAlbums()
        loadEqualizer()
    }

    // MARK: Transport

    func play() {
        if status.state == .stopped, let selectedTrack {
            playTrack(at: selectedTrack)
        } else {
            transport("play")
        }
    }

    func transport(_ verb: String) {
        if let offset = ["next": 1, "previous": -1][verb], queue != nil { return skip(offset) }
        changes += 1
        music.call("transport", [verb]) { [self] _ in poll() }
    }

    private func skip(_ offset: Int) {
        if let index = queue!.step(offset, shuffle: status.shuffle, wraps: status.repeatMode == 2) { start(index) }
    }

    private func followMusic() {
        guard !status.trackID.isEmpty, queue?.follow(status.trackID) == false else { return }
        // Music can report the old track for a moment after we start a new one.
        if !buildingAlbum && Date().timeIntervalSince(startedAt) > 3 { queue = nil }
    }

    func seek(to seconds: Double) {
        change { $0.position = seconds }
        polledAt = Date()
        music.callLatest("seek", [seconds])
    }

    func setVolume(_ volume: Int) {
        let level = min(max(volume, 0), 100)
        change { $0.volume = level }
        music.callLatest("setvolume", [level])
    }

    func toggleShuffle() {
        change { $0.shuffle.toggle() }
        music.call("setshuffle", [status.shuffle])
    }

    func cycleRepeat() {
        change { $0.repeatMode = [0: 2, 2: 1, 1: 0][$0.repeatMode]! }
        music.call("setrepeat", [status.repeatMode])
    }

    private func change(_ edit: (inout Status) -> Void) {
        changes += 1
        status.position = position
        polledAt = Date()
        edit(&status)
        onChange()
    }

    // MARK: Playlists

    func loadPlaylists() {
        music.call("listplaylists") { [self] outcome in
            guard case .success(let answer) = outcome, answer.numberOfItems == 2 else { return }
            playlists = zip(answer.items[0].lines, answer.items[1].lines).map { Playlist(id: $0, name: $1) }
                .filter { $0.id != albumPlaylistID }
            if playlist == nil && album == nil {
                let saved = UserDefaults.standard.string(forKey: "playlist")
                if let first = playlists.first(where: { $0.id == saved }) ?? playlists.first { open(first) }
            }
            onChange()
        }
    }

    func open(_ chosen: Playlist) {
        UserDefaults.standard.set(chosen.id, forKey: "playlist")
        playlist = chosen
        album = nil
        tracks = []
        selectedTrack = nil
        loadingTracks = true
        onChange()
        music.call("listtracks", [chosen.id]) { [self] outcome in
            guard playlist?.id == chosen.id else { return }
            loadingTracks = false
            if case .success(let answer) = outcome { tracks = Self.tracks(from: answer) }
            onChange()
        }
    }

    static func tracks(from answer: NSAppleEventDescriptor) -> [Track] {
        let columns = answer.items.map(\.lines)
        guard columns.count == 4, Set(columns.map(\.count)).count == 1 else { return [] }
        return tracks(from: columns)
    }

    private static func tracks(from columns: [[String]]) -> [Track] {
        columns[0].indices.map {
            Track(id: columns[0][$0], title: columns[1][$0], artist: columns[2][$0],
                  time: columns[3][$0] == "missing value" ? "" : columns[3][$0])
        }
    }

    func playTrack(at index: Int) {
        guard tracks.indices.contains(index) else { return }
        queue = Queue(playlist: playlist, album: album, tracks: tracks, current: index)
        start(index)
    }

    private func start(_ index: Int) {
        guard let queue else { return }
        startedAt = Date()
        if let album = queue.album { return play(album, from: index) }
        waitingAlbum = nil
        changes += 1
        music.call("playtrack", [queue.playlist!.id, queue.tracks[index].id]) { [self] _ in poll() }
    }

    // MARK: Albums

    private var albumPlaylistID: String { UserDefaults.standard.string(forKey: "albumPlaylist") ?? "" }

    func loadAlbums() {
        guard !loadingAlbums else { return }
        loadingAlbums = true
        library.call("listalbumtracks") { [self] outcome in
            loadingAlbums = false
            if case .success(let answer) = outcome { albums = Self.albums(from: answer) }
            onChange()
        }
    }

    static func albums(from answer: NSAppleEventDescriptor) -> [Album] {
        let columns = answer.items.map(\.lines)
        guard columns.count == 10, Set(columns.map(\.count)).count == 1 else { return [] }
        let tracks = tracks(from: columns)
        var groups: [[String]: [Int]] = [:]
        for row in tracks.indices where !columns[4][row].isEmpty {
            let artist = !columns[5][row].isEmpty ? columns[5][row]
                : columns[6][row] == "true" ? "Various Artists" : columns[2][row]
            groups[[artist, columns[4][row]], default: []].append(row)
        }
        func place(_ row: Int) -> (Int, Int) { (Int(columns[8][row]) ?? 0, Int(columns[9][row]) ?? 0) }
        return groups.map { key, rows in
            Album(title: key[1], artist: key[0], favorite: rows.contains { columns[7][$0] == "true" },
                  tracks: rows.sorted { place($0) < place($1) }.map { tracks[$0] })
        }
        .sorted {
            let order = $0.artist.localizedStandardCompare($1.artist)
            return order == .orderedSame ? $0.title.localizedStandardCompare($1.title) == .orderedAscending : order == .orderedAscending
        }
    }

    func open(_ chosen: Album) {
        playlist = nil
        album = chosen
        tracks = chosen.tracks
        loadingTracks = false
        selectedTrack = 0
        onChange()
        playTrack(at: 0)
    }

    private func play(_ album: Album, from index: Int) {
        // Each build replaces the playlist of the one before, so they must not overlap.
        guard !buildingAlbum else {
            waitingAlbum = (album, index)
            return
        }
        changes += 1
        if album.isSame(as: queuedAlbum) {
            music.call("playtrack", [albumPlaylistID, album.tracks[index].id]) { [self] outcome in
                // Someone changed or deleted the playlist, so build it again.
                if case .failure = outcome {
                    queuedAlbum = nil
                    play(album, from: index)
                }
                poll()
            }
            return
        }
        buildingAlbum = true
        music.call("playalbum", [albumPlaylistID, album.tracks.map(\.id), index + 1]) { [self] outcome in
            buildingAlbum = false
            startedAt = Date()
            if case .success(let answer) = outcome {
                UserDefaults.standard.set(answer.stringValue, forKey: "albumPlaylist")
                queuedAlbum = album
            }
            if let (next, start) = waitingAlbum {
                waitingAlbum = nil
                play(next, from: start)
            }
            poll()
        }
    }

    // MARK: Equalizer

    func loadEqualizer() {
        music.call("eqstate") { [self] outcome in
            guard case .success(let answer) = outcome, answer.numberOfItems == 12 else { return }
            levels = answer.items.prefix(11).map(\.doubleValue)
            presets = answer.items[11].lines
            onChange()
        }
    }

    func toggleEqualizer() {
        change { $0.eqEnabled.toggle() }
        music.call("seteqenabled", [status.eqEnabled])
    }

    func setLevel(_ index: Int, to decibels: Double) {
        levels[index] = min(max(decibels, -12), 12)
        onChange()
        music.callLatest("setlevels", [levels])
    }

    func selectPreset(_ name: String) {
        music.call("selectpreset", [name]) { [self] _ in loadEqualizer() }
    }

    /// Fills the player without Music, for rendering tests.
    func preview(status: Status, tracks: [Track], levels: [Double]) {
        self.status = status
        self.tracks = tracks
        self.levels = levels
    }
}
