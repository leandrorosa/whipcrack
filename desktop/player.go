package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	playing = "playing"
	paused  = "paused"
	stopped = "stopped"
)

type album struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Favorite bool   `json:"favorite"`
}

type playlist struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type track struct {
	Title, Artist string
	Seconds       float64
}

func (t track) name() string { return strings.TrimPrefix(t.Artist+" - "+t.Title, " - ") }

type status struct {
	Authorized, Loading, Shuffle    bool
	Problem, State, Title, Artist   string
	Position, Duration              float64
	Volume, Repeat, Bitrate, Queued int
	// Index is the place in the queue. Version changes when the queue does.
	Index, Version int
}

type sound struct {
	Bars, Wave []float64
}

// player is the state that the window and the Chrome connection share.
type player struct {
	// Each command is a call to a function of page.js.
	commands chan string

	mu       sync.Mutex
	status   status
	polledAt time.Time
	changes  int
	ready    bool
	message  string
	expires  time.Time
	sound    sound
	albums   []album

	playlists []playlist
	tracks    []track
	tone      tone
}

func newPlayer() *player {
	return &player{commands: make(chan string, 64), status: status{State: stopped}, message: "Starting Chrome..."}
}

func (p *player) snapshot() status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.now()
}

// now moves the position forward since the last poll. The caller holds the lock.
func (p *player) now() status {
	s := p.status
	if s.State == playing && !s.Loading {
		s.Position = min(s.Position+time.Since(p.polledAt).Seconds(), max(s.Duration, s.Position))
	}
	return s
}

// change sends a command and shows its effect at once, without waiting for Chrome.
func (p *player) change(command string, edit func(*status)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.ready {
		return
	}
	select {
	case p.commands <- command:
	default:
		return // Chrome hangs. Dropping clicks beats freezing the window.
	}
	p.status = p.now()
	p.polledAt = time.Now()
	p.changes++
	if edit != nil {
		edit(&p.status)
	}
}

func (p *player) play()     { p.change("play()", nil) }
func (p *player) pause()    { p.change("pause()", nil) }
func (p *player) stop()     { p.change("stop()", func(s *status) { s.State = stopped }) }
func (p *player) next()     { p.change("next()", func(s *status) { s.Loading = true }) }
func (p *player) previous() { p.change("previous()", func(s *status) { s.Loading = true }) }

func (p *player) playAlbum(a album) {
	p.change(fmt.Sprintf("playAlbum(%q)", a.ID), func(s *status) {
		s.Loading, s.Title, s.Artist = true, a.Title, a.Artist
	})
}

func (p *player) playPlaylist(l playlist) {
	p.change(fmt.Sprintf("playPlaylist(%q)", l.ID), func(s *status) { s.Loading, s.Title, s.Artist = true, l.Title, "" })
}

func (p *player) jump(index int) {
	tracks := p.currentTracks()
	if index < 0 || index >= len(tracks) {
		return
	}
	p.change(fmt.Sprintf("jump(%d)", index), func(s *status) {
		s.Loading, s.Index, s.Title, s.Artist = true, index, tracks[index].Title, tracks[index].Artist
	})
}

func (p *player) seek(seconds float64) {
	p.change(fmt.Sprintf("seek(%.2f)", seconds), func(s *status) { s.Position = seconds })
}

func (p *player) setVolume(percent int) {
	percent = min(max(percent, 0), 100)
	p.change(fmt.Sprintf("volume(%d)", percent), func(s *status) { s.Volume = percent })
}

func (p *player) toggleShuffle() {
	on := !p.snapshot().Shuffle
	p.change(fmt.Sprintf("shuffle(%t)", on), func(s *status) { s.Shuffle = on })
}

// cycleRepeat goes from off to all to one.
func (p *player) cycleRepeat() {
	mode := map[int]int{0: 2, 2: 1, 1: 0}[p.snapshot().Repeat]
	p.change(fmt.Sprintf("repeat(%d)", mode), func(s *status) { s.Repeat = mode })
}

func (p *player) currentTone() tone {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tone
}

// changeTone also works before Chrome is ready, because serve sends the tone at the start.
func (p *player) changeTone(edit func(*tone)) {
	p.mu.Lock()
	edit(&p.tone)
	command := p.tone.command()
	p.mu.Unlock()
	p.change(command, nil)
}

func (p *player) changeCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.changes
}

// polled takes an answer from Chrome, unless the user did something since the poll began.
func (p *player) polled(s status, changesBefore int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s.Problem != "" {
		p.message, p.expires = s.Problem, time.Now().Add(8*time.Second)
	}
	if p.changes == changesBefore {
		p.status, p.polledAt = s, time.Now()
	}
}

// say shows a message until the next one. An empty message clears it.
func (p *player) say(message string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.message, p.expires = message, time.Time{}
}

func (p *player) currentMessage() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.expires.IsZero() && time.Now().After(p.expires) {
		p.message, p.expires = "", time.Time{}
	}
	return p.message
}

func (p *player) setReady(ready bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ready = ready
}

func (p *player) setSound(s sound) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sound = s
}

func (p *player) currentSound() sound {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.sound
}

func (p *player) setAlbums(albums []album) {
	slices.SortStableFunc(albums, func(a, b album) int {
		return cmp.Or(cmp.Compare(plain(a.Artist), plain(b.Artist)), cmp.Compare(plain(a.Title), plain(b.Title)))
	})
	p.mu.Lock()
	defer p.mu.Unlock()
	p.albums = albums
}

func (p *player) currentAlbums() []album {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.albums
}

func (p *player) setPlaylists(playlists []playlist) {
	slices.SortStableFunc(playlists, func(a, b playlist) int { return cmp.Compare(plain(a.Title), plain(b.Title)) })
	p.mu.Lock()
	defer p.mu.Unlock()
	p.playlists = playlists
}

func (p *player) currentPlaylists() []playlist {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.playlists
}

func (p *player) setTracks(tracks []track) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tracks = tracks
}

func (p *player) currentTracks() []track {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.tracks
}
