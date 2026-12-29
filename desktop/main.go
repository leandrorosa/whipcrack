// Whipcrack plays Apple Music in a Winamp 2 window on macOS, Linux and Windows.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Zyko0/go-sdl3/bin/binsdl"
	"github.com/Zyko0/go-sdl3/sdl"
)

// GoReleaser sets the version of a release.
var version = "dev"

func init() {
	// SDL must stay on the first thread.
	runtime.LockOSThread()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(config, "whipcrack")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	defer binsdl.Load().Unload()
	if err := sdl.SetAppMetadata("Whipcrack", version, "com.github.leandrorosa.whipcrack"); err != nil {
		return err
	}
	// Clicking a button should work even when another app has the focus.
	if err := sdl.SetHint("SDL_MOUSE_FOCUS_CLICKTHROUGH", "1"); err != nil {
		return err
	}
	if err := sdl.Init(sdl.INIT_VIDEO); err != nil {
		return fmt.Errorf("start SDL: %w", err)
	}
	defer sdl.Quit()

	p := newPlayer()
	var albums []album
	if loadJSON(filepath.Join(dir, "albums.json"), &albums) == nil {
		p.setAlbums(albums)
	}
	var playlists []playlist
	if loadJSON(filepath.Join(dir, "playlists.json"), &playlists) == nil {
		p.setPlaylists(playlists)
	}
	a, err := newApp(p, dir)
	if err != nil {
		return err
	}
	defer a.close()

	// Without a clean end, Chrome would keep running without a window.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	backend := &chrome{player: p, dir: dir, raise: func() { a.raises <- struct{}{} }}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := backend.run(ctx); err != nil && !errors.Is(err, context.Canceled) {
			log.Print(err)
			reason, _, _ := strings.Cut(err.Error(), "\n")
			p.say(reason)
		}
	}()

	for !a.quit && ctx.Err() == nil {
		if err = a.frame(); err != nil {
			break
		}
	}
	stop()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		log.Print("Chrome did not close in time")
	}
	return err
}
