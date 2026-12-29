package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"unsafe"

	"github.com/Zyko0/go-sdl3/bin/binsdl"
	"github.com/Zyko0/go-sdl3/sdl"
)

func TestMain(m *testing.M) {
	os.Setenv("SDL_VIDEODRIVER", "dummy")
	library := binsdl.Load()
	if err := sdl.Init(sdl.INIT_VIDEO); err != nil {
		panic(err)
	}
	code := m.Run()
	sdl.Quit()
	library.Unload()
	os.Exit(code)
}

func testApp(t *testing.T, s status) *app {
	t.Helper()
	p := newPlayer()
	p.say("")
	p.setReady(true)
	p.polled(s, 0)
	a, err := newApp(p, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.close)
	a.setZoom(1.5)
	a.popup = func(_ *sdl.Window, _, _, width, height int32) (*sdl.Window, error) {
		return sdl.CreateWindow("menu", int(width), int(height), sdl.WINDOW_BORDERLESS)
	}
	return a
}

// click sends real SDL events, at a place in skin pixels.
func click(t *testing.T, a *app, window *sdl.Window, x, y float32) {
	t.Helper()
	id, err := window.ID()
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []sdl.EventType{sdl.EVENT_MOUSE_BUTTON_DOWN, sdl.EVENT_MOUSE_BUTTON_UP} {
		var event sdl.Event
		// The accessors of the binding return copies, so write the event in place.
		*(*sdl.MouseButtonEvent)(unsafe.Pointer(&event)) = sdl.MouseButtonEvent{
			Type: kind, WindowID: id, Button: uint8(sdl.BUTTON_LEFT), X: x * a.settings.Zoom, Y: y * a.settings.Zoom}
		if err := sdl.PushEvent(&event); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.frame(); err != nil {
		t.Fatal(err)
	}
}

func sent(p *player) []string {
	var commands []string
	for {
		select {
		case c := <-p.commands:
			commands = append(commands, c)
		default:
			return commands
		}
	}
}

func song() status {
	return status{State: playing, Title: "Construção", Artist: "Chico Buarque", Position: 83, Duration: 383,
		Volume: 70, Repeat: 2, Bitrate: 256, Queued: 9}
}

func TestButtons(t *testing.T) {
	for name, c := range map[string]struct {
		x, y float32
		want string
	}{
		"previous": {20, 95, "previous()"}, "play": {45, 95, "play()"}, "pause": {70, 95, "pause()"},
		"stop": {90, 95, "stop()"}, "next": {115, 95, "next()"}, "shuffle": {180, 95, "shuffle(true)"},
		"repeat": {220, 95, "repeat(1)"}, "seek": {16 + 14 + 109.5, 77, "seek(191.50)"}, "volume": {107 + 7 + 25.5, 62, "volume(50)"},
		"balance": {177 + 7 + 18, 62, "tone([0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0],50)"},
	} {
		t.Run(name, func(t *testing.T) {
			a := testApp(t, song())
			click(t, a, a.main.screen.window, c.x, c.y)
			if got := sent(a.player); !slices.Equal(got, []string{c.want}) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestMenuPlaysFilteredAlbum(t *testing.T) {
	a := testApp(t, song())
	a.player.setAlbums([]album{{"l.1", "Abbey Road", "The Beatles", true}, {"l.2", "Construção", "Chico Buarque", true}, {"l.3", "Other", "X", false}})
	click(t, a, a.main.screen.window, 145, 95)
	if a.menu == nil || len(a.menu.shown) != 2 {
		t.Fatal("eject must list the two favorites")
	}
	for _, key := range "construcao" {
		a.menuKey(sdl.Keycode(key))
	}
	if len(a.menu.shown) != 1 {
		t.Fatalf("filter left %d albums", len(a.menu.shown))
	}
	click(t, a, a.menu.screen.window, 20, 17)
	if got := sent(a.player); !slices.Equal(got, []string{`playAlbum("l.2")`}) || a.menu != nil {
		t.Fatalf("got %q, menu open: %t", got, a.menu != nil)
	}
}

func TestPlayWithoutQueueOpensAlbums(t *testing.T) {
	a := testApp(t, status{State: stopped})
	a.play()
	if a.menu == nil || len(sent(a.player)) != 0 {
		t.Fatal("play must offer albums when nothing is queued")
	}
}

func TestStalePollDoesNotMoveVolumeBack(t *testing.T) {
	p := newPlayer()
	p.setReady(true)
	before := p.changeCount()
	p.setVolume(80)
	p.polled(status{Volume: 30}, before)
	if got := p.snapshot().Volume; got != 80 {
		t.Fatalf("volume is %d", got)
	}
	p.polled(status{Volume: 30}, p.changeCount())
	if got := p.snapshot().Volume; got != 30 {
		t.Fatalf("a fresh poll must win, volume is %d", got)
	}
}

func TestFramesKeepPace(t *testing.T) {
	a := testApp(t, song())
	id, _ := a.main.screen.window.ID()
	started := time.Now()
	for range 15 {
		for range 20 {
			var event sdl.Event
			*(*sdl.MouseMotionEvent)(unsafe.Pointer(&event)) = sdl.MouseMotionEvent{Type: sdl.EVENT_MOUSE_MOTION, WindowID: id}
			if err := sdl.PushEvent(&event); err != nil {
				t.Fatal(err)
			}
		}
		if err := a.frame(); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(started); took < 400*time.Millisecond {
		t.Fatalf("15 frames took %s", took)
	}
}

func TestSkins(t *testing.T) {
	builtin, err := loadBuiltin()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range sheetNames {
		if builtin.sheets[name] == nil {
			t.Errorf("the built-in skin has no %s", name)
		}
	}
	if builtin.vis[23] == (color.RGBA{}) || builtin.normal == (color.RGBA{}) {
		t.Error("the built-in skin has no colors")
	}

	pack := func(files map[string]string) string {
		var content bytes.Buffer
		archive := zip.NewWriter(&content)
		for name, from := range files {
			w, _ := archive.Create(name)
			if from == "" {
				w.Write([]byte("[Text]\r\nNormal=#00FF00\r\n"))
				continue
			}
			source, _ := zip.NewReader(bytes.NewReader(builtinSkin), int64(len(builtinSkin)))
			for _, entry := range source.File {
				if entry.Name == from {
					sheet, _ := readEntry(entry)
					w.Write(sheet)
				}
			}
		}
		archive.Close()
		file := filepath.Join(t.TempDir(), "test.wsz")
		if err := os.WriteFile(file, content.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	loaded, err := loadSkin(pack(map[string]string{"Skin [1]/MAIN.BMP": "main.bmp", `Skin\Volume.bmp`: "volume.bmp", "PLEDIT.TXT": ""}), builtin)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.normal != (color.RGBA{0, 255, 0, 255}) {
		t.Error("pledit.txt must set colors")
	}
	if loaded.sheets["balance"] != loaded.sheets["volume"] || loaded.sheets["text"] != builtin.sheets["text"] {
		t.Error("missing sheets must fall back")
	}
	if builtin.normal == loaded.normal {
		t.Error("loading a skin must not change the built-in one")
	}
	if _, err := loadSkin(pack(map[string]string{"pledit.txt": ""}), builtin); err == nil {
		t.Error("a file without main.bmp must be rejected")
	}
}

func TestText(t *testing.T) {
	for text, want := range map[string]string{"ã": "A", "é": "E", "e\u0301": "E", "音": "?", "’": "'"} {
		if got := cells(text); len(got) != 1 || got[0] != cells(want)[0] {
			t.Errorf("%q must look like %q", text, want)
		}
	}
	if cells("ä")[0] == cells("a")[0] {
		t.Error("ä has its own letter")
	}
}

func TestSettingsSurvive(t *testing.T) {
	dir := t.TempDir()
	a, err := newApp(newPlayer(), dir)
	if err != nil {
		t.Fatal(err)
	}
	a.setZoom(3)
	a.settings.Visual = showWave
	a.player.changeTone(func(t *tone) { t.Balance, t.Levels[3] = -40, 6 })
	a.close()
	b, err := newApp(newPlayer(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.close()
	if b.settings.Zoom != 3 || b.settings.Visual != showWave || b.player.currentTone() != a.player.currentTone() {
		t.Fatalf("got %+v", b.settings)
	}
}

func TestAlbumsSortByArtistThenTitle(t *testing.T) {
	a := testApp(t, song())
	a.player.setAlbums([]album{
		{"1", "Arise", "Sepultura", true}, {"2", "Vivo", "Élis", true}, {"3", "Zebra", "ana", true},
		{"4", "Against", "Sepultura", true}, {"5", "Ten", "Foo", true},
	})
	var labels []string
	for _, i := range a.albumMenu(true) {
		labels = append(labels, i.label)
	}
	want := []string{"ana - Zebra", "Élis - Vivo", "Foo - Ten", "Sepultura - Against", "Sepultura - Arise"}
	if !slices.Equal(labels, want) {
		t.Fatalf("got %q", labels)
	}
}

func queued(t *testing.T, count int) *app {
	t.Helper()
	s := song()
	s.Version, s.Queued = 1, count
	a := testApp(t, s)
	tracks := make([]track, count)
	for i := range tracks {
		tracks[i] = track{Title: fmt.Sprint("Song ", i+1), Artist: "Artist", Seconds: 200}
	}
	a.player.setTracks(tracks)
	if err := a.frame(); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestDoubleClickJumpsToTrack(t *testing.T) {
	a := queued(t, 50)
	a.scrollList(10)
	a.mouseDown(a.list, uint8(sdl.BUTTON_LEFT), 40, 22+2*rowHeight+3, 1)
	if a.rows.selected != 12 || len(sent(a.player)) != 0 {
		t.Fatalf("one click must only select, selected %d", a.rows.selected)
	}
	a.mouseDown(a.list, uint8(sdl.BUTTON_LEFT), 40, 22+2*rowHeight+3, 2)
	if got := sent(a.player); !slices.Equal(got, []string{"jump(12)"}) {
		t.Fatalf("got %q", got)
	}
}

func TestListScrollsToTheSongThatStarts(t *testing.T) {
	a := queued(t, 50)
	s := song()
	s.Version, s.Queued, s.Index = 1, 50, 30
	a.player.polled(s, a.player.changeCount())
	if err := a.frame(); err != nil {
		t.Fatal(err)
	}
	if a.rows.top > 30 || a.rows.top+a.listRows() <= 30 {
		t.Fatalf("rows %d to %d", a.rows.top, a.rows.top+a.listRows())
	}
	a.scrollList(0)
	if err := a.frame(); err != nil {
		t.Fatal(err)
	}
	if a.rows.top != 0 {
		t.Fatal("the user must be able to scroll away")
	}
	a.scrollList(1000)
	if a.rows.top != 50-a.listRows() {
		t.Fatalf("scrolled to %d", a.rows.top)
	}
}

func TestSnap(t *testing.T) {
	anchor, display := box(100, 100, 275, 116), box(0, 0, 1000, 800)
	for name, c := range map[string]struct {
		frame, area image.Rectangle
		want        image.Point
	}{
		"below":   {box(104, 221, 275, 232), image.Rectangle{}, image.Pt(100, 216)},
		"beside":  {box(369, 93, 275, 232), image.Rectangle{}, image.Pt(375, 100)},
		"far":     {box(500, 500, 275, 232), image.Rectangle{}, image.Pt(500, 500)},
		"display": {box(720, 400, 275, 232), display, image.Pt(725, 400)},
	} {
		if got := snap(c.frame, []image.Rectangle{anchor}, c.area); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}

func TestMainWindowCarriesAttachedWindows(t *testing.T) {
	a := testApp(t, song())
	a.main.place(image.Pt(100, 100))
	a.equalizer.place(image.Pt(100, a.main.frame().Max.Y))
	a.list.place(image.Pt(100, a.equalizer.frame().Max.Y))
	a.startDrag(a.main, image.Pt(0, 0), false)
	if len(a.drag.group) != 3 {
		t.Fatal("the list must move along, because the equalizer connects it")
	}
	a.toggle(a.equalizer)
	a.startDrag(a.main, image.Pt(0, 0), false)
	if len(a.drag.group) != 1 {
		t.Fatal("a hidden window must not connect the list")
	}
	a.toggle(a.equalizer)
	a.startDrag(a.list, image.Pt(0, 0), false)
	if len(a.drag.group) != 1 {
		t.Fatal("the list must move alone")
	}
	a.list.place(image.Pt(700, 500))
	a.startDrag(a.main, image.Pt(0, 0), false)
	if len(a.drag.group) != 2 {
		t.Fatal("a detached list must stay")
	}
}

func TestListResizesInSteps(t *testing.T) {
	a := testApp(t, song())
	a.startDrag(a.list, image.Pt(0, 0), true)
	a.moveDrag(image.Pt(int(60*a.settings.Zoom), int(-40*a.settings.Zoom)))
	if got, want := image.Pt(a.list.width, a.list.height), image.Pt(275+50, 232-29); got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
	a.moveDrag(image.Pt(-5000, -5000))
	if a.list.width != mainWidth || a.list.height != mainHeight {
		t.Fatal("the list must keep its smallest size")
	}
	if err := a.frame(); err != nil {
		t.Fatal(err)
	}
}

func TestPlaylistMenu(t *testing.T) {
	a := testApp(t, song())
	a.player.setPlaylists([]playlist{{"p.2", "Work"}, {"p.1", "Água"}})
	items := a.playlistMenu()
	if len(items) != 2 || items[0].label != "Água" {
		t.Fatalf("got %d items, first %q", len(items), items[0].label)
	}
	items[0].choose()
	if got := sent(a.player); !slices.Equal(got, []string{`playPlaylist("p.1")`}) {
		t.Fatalf("got %q", got)
	}
}

func TestEqualizer(t *testing.T) {
	a := testApp(t, song())
	window := a.equalizer.screen.window
	// The top of the 60 Hz slider, then nearly the middle of the preamp.
	click(t, a, window, float32(levelX(1)+5), 40)
	click(t, a, window, float32(levelX(0)+5), 69)
	click(t, a, window, 20, 22)
	want := []string{
		"tone([0.0,12.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0],0)",
		"tone([0.0,12.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0],0)",
		"tone([0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0,0.0],0)",
	}
	if got := sent(a.player); !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	if now := a.player.currentTone(); !now.Off || now.Levels[1] != 12 {
		t.Fatal("switching off must keep the sliders")
	}
	for _, i := range a.presetMenu() {
		if i.label == "Rock" {
			i.choose()
		}
	}
	if now := a.player.currentTone(); now.Off || now.Levels[0] != -11.2 || now.Levels[1] != 8 || now.Levels[10] != 11.2 {
		t.Fatalf("got %+v", now)
	}
}

func TestExtrasComeBackAfterMinimize(t *testing.T) {
	a := testApp(t, song())
	hidden := func(p *pane) bool { return p.screen.window.Flags()&sdl.WINDOW_HIDDEN != 0 }
	a.toggle(a.list)
	a.minimize()
	if !hidden(a.equalizer) {
		t.Fatal("the equalizer must hide")
	}
	a.showExtras()
	if hidden(a.equalizer) || !hidden(a.list) {
		t.Fatal("only the windows that were open must come back")
	}
}
