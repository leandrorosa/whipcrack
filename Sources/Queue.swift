/// The list that is playing, which may differ from the list on screen.
struct Queue {
    let playlist: Playlist?
    let album: Album?
    let tracks: [Track]
    private(set) var current: Int
    private var order: [Int]
    private var shuffled = false

    init(playlist: Playlist?, album: Album?, tracks: [Track], current: Int) {
        self.playlist = playlist
        self.album = album
        self.tracks = tracks
        self.current = current
        order = Array(tracks.indices)
    }

    /// Follows Music when it moves on by itself. Returns false for a track from somewhere else.
    mutating func follow(_ trackID: String) -> Bool {
        // A playlist can hold a track twice, so keep our place when it already matches.
        if tracks[current].id == trackID { return true }
        guard let index = tracks.firstIndex(where: { $0.id == trackID }) else { return false }
        current = index
        return true
    }

    /// Returns the new index, or nil at either end of the list.
    mutating func step(_ offset: Int, shuffle: Bool, wraps: Bool) -> Int? {
        if shuffle != shuffled {
            shuffled = shuffle
            order = Array(tracks.indices)
            if shuffle { order = [current] + order.filter { $0 != current }.shuffled() }
        }
        var place = order.firstIndex(of: current)! + offset
        if wraps { place = (place + order.count) % order.count }
        guard order.indices.contains(place) else { return nil }
        current = order[place]
        return current
    }
}
