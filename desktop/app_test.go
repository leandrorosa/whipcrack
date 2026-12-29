package main

import (
	"archive/zip"
	"bytes"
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
	a.popup = func(_, _, width, height int32) (*sdl.Window, error) {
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
	} {
		t.Run(name, func(t *testing.T) {
			a := testApp(t, song())
			click(t, a, a.screen.window, c.x, c.y)
			if got := sent(a.player); !slices.Equal(got, []string{c.want}) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestMenuPlaysFilteredAlbum(t *testing.T) {
	a := testApp(t, song())
	a.player.setAlbums([]album{{"l.1", "Abbey Road", "The Beatles", true}, {"l.2", "Construção", "Chico Buarque", true}, {"l.3", "Other", "X", false}})
	click(t, a, a.screen.window, 145, 95)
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
	id, _ := a.screen.window.ID()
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
	a.close()
	b, err := newApp(newPlayer(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer b.close()
	if b.settings.Zoom != 3 || b.settings.Visual != showWave {
		t.Fatalf("got %+v", b.settings)
	}
}
