package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/chromedp/cdproto/browser"
	cdpruntime "github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

//go:embed page.js
var pageJS string

// chrome plays Apple Music in the web player of a hidden Chrome window.
type chrome struct {
	player *player
	dir    string
	// raise brings our window back after Chrome took the focus.
	raise func()
	ctx   context.Context
}

// run returns when parent ends or Chrome closes.
func (c *chrome) run(parent context.Context) error {
	profile := filepath.Join(c.dir, "chrome")
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return err
	}
	options := []chromedp.ExecAllocatorOption{
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.UserDataDir(profile),
		chromedp.WindowSize(1000, 700),
		chromedp.Flag("window-position", "-32000,-32000"),
		chromedp.Flag("autoplay-policy", "no-user-gesture-required"),
		chromedp.Flag("hide-crash-restore-bubble", true),
		// The page must keep running at full speed behind other windows.
		chromedp.Flag("disable-background-timer-throttling", true),
		chromedp.Flag("disable-backgrounding-occluded-windows", true),
		chromedp.Flag("disable-renderer-backgrounding", true),
	}
	if path := os.Getenv("WHIPCRACK_CHROME"); path != "" {
		options = append(options, chromedp.ExecPath(path))
	}
	// Chrome outlives parent for a moment, so that it can save the sign-in.
	allocator, cancelAllocator := chromedp.NewExecAllocator(context.Background(), options...)
	defer cancelAllocator()
	// chromedp logs newer Chrome events that it does not know as errors.
	ctx, cancel := chromedp.NewContext(allocator, chromedp.WithErrorf(func(string, ...any) {}))
	defer cancel()
	c.ctx = ctx
	if err := chromedp.Run(ctx, chromedp.Navigate("https://music.apple.com/")); err != nil {
		return fmt.Errorf("Chrome did not start: %w", err)
	}
	defer c.close()
	if err := c.move(false); err != nil {
		return err
	}
	c.raise()

	for {
		if err := c.signIn(parent); err != nil {
			return err
		}
		if err := c.serve(parent); err != nil {
			return err
		}
	}
}

func (c *chrome) close() {
	ctx, cancel := context.WithTimeout(c.ctx, 3*time.Second)
	defer cancel()
	if err := chromedp.Cancel(ctx); err != nil {
		log.Print("close Chrome: ", err)
	}
}

// signIn waits for a session and shows the Chrome window when there is none.
func (c *chrome) signIn(parent context.Context) error {
	c.player.say("Connecting to Apple Music...")
	started, shown := time.Now(), false
	for {
		var authorized bool
		// The page reloads during sign-in, so an error only means "not yet".
		err := chromedp.Run(c.ctx, chromedp.Evaluate(
			`!!window.MusicKit && (() => { try { return MusicKit.getInstance().isAuthorized } catch { return false } })()`, &authorized))
		if err == nil && authorized {
			break
		}
		if !shown && time.Since(started) > 12*time.Second {
			shown = true
			c.player.say("Sign in to Apple Music in the Chrome window")
			if err := c.move(true); err != nil {
				return err
			}
		}
		if err := c.sleep(parent, 500*time.Millisecond); err != nil {
			return err
		}
	}
	if shown {
		if err := c.move(false); err != nil {
			return err
		}
		c.raise()
	}
	return nil
}

// serve runs commands and polls until the session ends.
func (c *chrome) serve(parent context.Context) error {
	if err := c.call(10*time.Second, "prepare()", nil); err != nil {
		return fmt.Errorf("prepare the player: %w", err)
	}
	c.player.say("")
	c.player.setReady(true)
	defer c.player.setReady(false)
	c.execute(c.player.currentTone().command())
	session, end := context.WithCancel(parent)
	defer end()
	go c.loadLibrary()
	go c.listen(session)

	signedOut, version := 0, 0
	for {
		c.runCommands()
		var s status
		changes := c.player.changeCount()
		if err := c.call(5*time.Second, "state()", &s); err != nil {
			log.Print("state: ", err)
		} else {
			if s.Version != version {
				var tracks []track
				if err := c.call(10*time.Second, "queue()", &tracks); err != nil {
					log.Print("queue: ", err)
				} else {
					version = s.Version
					c.player.setTracks(tracks)
				}
			}
			c.player.polled(s, changes)
			if s.Authorized {
				signedOut = 0
			} else if signedOut++; signedOut > 8 {
				return nil
			}
		}
		select {
		case command := <-c.player.commands:
			c.execute(command)
		case <-time.After(250 * time.Millisecond):
		case <-parent.Done():
			return parent.Err()
		case <-c.ctx.Done():
			return fmt.Errorf("Chrome closed. Start Whipcrack again")
		}
	}
}

func (c *chrome) runCommands() {
	for {
		select {
		case command := <-c.player.commands:
			c.execute(command)
		default:
			return
		}
	}
}

func (c *chrome) execute(command string) {
	if err := c.call(5*time.Second, command, nil); err != nil {
		log.Printf("%s: %v", command, err)
	}
}

// listen reads the sound for the analyzer 30 times a second while music plays.
func (c *chrome) listen(ctx context.Context) {
	ticker := time.NewTicker(time.Second / 30)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		var heard sound
		if c.player.snapshot().State == playing {
			if err := c.call(time.Second, "sound()", &heard); err != nil {
				heard = sound{}
			}
		}
		c.player.setSound(heard)
	}
}

func (c *chrome) loadLibrary() {
	var playlists []playlist
	if c.load("playlists", &playlists) {
		c.player.setPlaylists(playlists)
	}
	var albums []album
	if c.load("albums", &albums) {
		c.player.setAlbums(albums)
	}
}

// load reads one kind of library list and saves it for the next start.
func (c *chrome) load(kind string, list any) bool {
	if err := c.call(2*time.Minute, kind+"()", list); err != nil {
		log.Printf("load %s: %v", kind, err)
		return false
	}
	if err := saveJSON(filepath.Join(c.dir, kind+".json"), list); err != nil {
		log.Printf("save %s: %v", kind, err)
	}
	return true
}

func (c *chrome) sleep(parent context.Context, pause time.Duration) error {
	select {
	case <-parent.Done():
		return parent.Err()
	case <-c.ctx.Done():
		return fmt.Errorf("Chrome closed. Start Whipcrack again")
	case <-time.After(pause):
		return nil
	}
}

// call runs one function of page.js. The script comes along each time, because a page reload drops it.
func (c *chrome) call(limit time.Duration, function string, answer any) error {
	ctx, cancel := context.WithTimeout(c.ctx, limit)
	defer cancel()
	var text string
	script := fmt.Sprintf("%s\n(async () => JSON.stringify(await whipcrack.%s ?? null))()", pageJS, function)
	if err := chromedp.Run(ctx, chromedp.Evaluate(script, &text, func(p *cdpruntime.EvaluateParams) *cdpruntime.EvaluateParams {
		return p.WithAwaitPromise(true)
	})); err != nil {
		return err
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal([]byte(text), answer)
}

// move shows the Chrome window or puts it off screen. It never minimizes the
// window, because Apple's player does not load tracks in a hidden page.
func (c *chrome) move(visible bool) error {
	bounds := &browser.Bounds{Left: -32000, Top: -32000, Width: 1000, Height: 700, WindowState: browser.WindowStateNormal}
	if visible {
		bounds.Left, bounds.Top = 80, 80
	} else if runtime.GOOS == "darwin" {
		// macOS keeps a corner on screen. The bottom left shows the least.
		bounds.Top = 32000
	}
	ctx, cancel := context.WithTimeout(c.ctx, 5*time.Second)
	defer cancel()
	err := chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		id, _, err := browser.GetWindowForTarget().Do(ctx)
		if err != nil {
			return err
		}
		return browser.SetWindowBounds(id, bounds).Do(ctx)
	}))
	if err != nil {
		return fmt.Errorf("move the Chrome window: %w", err)
	}
	return nil
}
