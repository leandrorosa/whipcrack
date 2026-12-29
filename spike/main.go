// Spike: can Apple Music's web player in Chrome be the backend of AppleAmp?
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/chromedp/cdproto/browser"
	cdpruntime "github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

//go:embed page.js
var pageJS string

type album struct {
	ID, Title, Artist string
	Tracks            int
	Favorite          bool
}

type library struct {
	Total  int
	Albums []album
}

type state struct {
	Problem, Title   string
	Playing, Visible bool
	Position         float64
	Index            int
	Queue            []string
}

type spectrum struct {
	Found     bool
	Peak      float64
	LoudestHz int
}

func main() {
	log.SetFlags(0)
	interrupt, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(interrupt, strings.Join(os.Args[1:], " ")); err != nil {
		log.Fatal("FAIL  ", err)
	}
}

func run(parent context.Context, search string) error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	profile := filepath.Join(config, "appleamp", "chrome")
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return err
	}
	fmt.Println("Chrome profile:", profile)

	options := []chromedp.ExecAllocatorOption{
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.UserDataDir(profile),
		chromedp.WindowSize(1000, 700),
		chromedp.Flag("autoplay-policy", "no-user-gesture-required"),
		chromedp.Flag("hide-crash-restore-bubble", true),
		// The page must keep running at full speed behind other windows.
		chromedp.Flag("disable-background-timer-throttling", true),
		chromedp.Flag("disable-backgrounding-occluded-windows", true),
		chromedp.Flag("disable-renderer-backgrounding", true),
	}
	if path := os.Getenv("APPLEAMP_CHROME"); path != "" {
		options = append(options, chromedp.ExecPath(path))
	}
	allocator, cancelAllocator := chromedp.NewExecAllocator(parent, options...)
	defer cancelAllocator()
	// chromedp logs newer Chrome events that it does not know as errors.
	ctx, cancel := chromedp.NewContext(allocator, chromedp.WithErrorf(func(string, ...any) {}))
	defer cancel()
	if err := chromedp.Run(ctx, chromedp.Navigate("https://music.apple.com/")); err != nil {
		return fmt.Errorf("start Chrome: %w", err)
	}
	// A clean exit lets Chrome save the sign-in.
	defer chromedp.Cancel(ctx)

	fmt.Println("If the Chrome window asks, sign in to Apple Music there. Waiting up to 5 minutes.")
	if err := waitFor(ctx, 5*time.Minute, "sign-in", func() (bool, error) {
		var authorized bool
		// The page reloads during sign-in, so an error only means "not yet".
		err := chromedp.Run(ctx, chromedp.Evaluate(
			`!!window.MusicKit && (() => { try { return MusicKit.getInstance().isAuthorized } catch { return false } })()`, &authorized))
		return err == nil && authorized, nil
	}); err != nil {
		return err
	}
	fmt.Println("ok    signed in")

	chosen, err := pickAlbum(ctx, search)
	if err != nil {
		return err
	}
	if err := park(ctx); err != nil {
		return fmt.Errorf("move the window away: %w", err)
	}
	fmt.Println("ok    Chrome window moved off screen")
	return checkPlayback(ctx, chosen)
}

func pickAlbum(ctx context.Context, search string) (album, error) {
	started := time.Now()
	var found library
	if err := call(ctx, 2*time.Minute, "albums()", &found); err != nil {
		return album{}, fmt.Errorf("list albums: %w", err)
	}
	fmt.Printf("ok    %d library albums in %.1fs\n", len(found.Albums), time.Since(started).Seconds())
	if len(found.Albums) != found.Total {
		return album{}, fmt.Errorf("Apple reports %d albums, but %d arrived", found.Total, len(found.Albums))
	}

	var favorites []album
	for _, a := range found.Albums {
		if a.Favorite {
			favorites = append(favorites, a)
		}
	}
	fmt.Printf("info  %d favorites\n", len(favorites))
	for _, a := range favorites[:min(len(favorites), 10)] {
		fmt.Printf("        %s - %s\n", a.Artist, a.Title)
	}

	for _, a := range append(favorites, found.Albums...) {
		name := strings.ToLower(a.Artist + " " + a.Title)
		if a.Tracks > 1 && strings.Contains(name, strings.ToLower(search)) {
			return a, nil
		}
	}
	return album{}, fmt.Errorf("no album with two or more tracks matches %q", search)
}

func checkPlayback(ctx context.Context, chosen album) error {
	fmt.Printf("info  playing %s - %s\n", chosen.Artist, chosen.Title)
	started := time.Now()
	if err := call(ctx, 10*time.Second, fmt.Sprintf("play(%q)", chosen.ID), nil); err != nil {
		return err
	}
	defer call(ctx, 5*time.Second, "stop()", nil)
	first, err := waitForTrack(ctx, func(s state) bool { return s.Index == 0 })
	if err != nil {
		return fmt.Errorf("play album: %w", err)
	}
	fmt.Printf("ok    track 1 of %d, %q, started in %.1fs, page visible: %t\n",
		len(first.Queue), first.Title, time.Since(started).Seconds(), first.Visible)
	checkSpectrum(ctx)

	started = time.Now()
	if err := call(ctx, 10*time.Second, "next()", nil); err != nil {
		return err
	}
	second, err := waitForTrack(ctx, func(s state) bool {
		// The queue moves before the song does.
		return s.Index != first.Index && s.Index < len(s.Queue) && s.Title == s.Queue[s.Index]
	})
	if err != nil {
		return fmt.Errorf("next track: %w (now %q at place %d)", err, second.Title, second.Index+1)
	}
	if second.Index != 1 {
		return fmt.Errorf("next went to %q at place %d, not to %q", second.Title, second.Index+1, first.Queue[1])
	}
	fmt.Printf("ok    next went to %q in %.1fs\n", second.Title, time.Since(started).Seconds())
	checkSpectrum(ctx)
	return nil
}

// checkSpectrum reads 5 seconds at 30 fps, as the real analyzer would.
func checkSpectrum(ctx context.Context) {
	var loud int
	var slowest time.Duration
	var last spectrum
	ticker := time.NewTicker(time.Second / 30)
	defer ticker.Stop()
	const reads = 150
	for range reads {
		<-ticker.C
		started := time.Now()
		if err := call(ctx, 5*time.Second, "spectrum()", &last); err != nil {
			fmt.Println("FAIL  spectrum:", err)
			return
		}
		slowest = max(slowest, time.Since(started))
		if last.Peak > 0.001 {
			loud++
		}
	}
	verdict := "ok   "
	if loud == 0 {
		verdict = "FAIL "
	}
	fmt.Printf("%s spectrum: sound in %d of %d reads, last peak %.2f near %d Hz, slowest read %s, audio element: %t\n",
		verdict, loud, reads, last.Peak, last.LoudestHz, slowest.Round(time.Millisecond), last.Found)
}

func waitForTrack(ctx context.Context, ready func(state) bool) (state, error) {
	var now state
	err := waitFor(ctx, 45*time.Second, "playback", func() (bool, error) {
		if err := call(ctx, 5*time.Second, "state()", &now); err != nil {
			return false, err
		}
		if now.Problem != "" {
			return false, errors.New(now.Problem)
		}
		return now.Playing && now.Position > 0 && ready(now), nil
	})
	return now, err
}

func waitFor(ctx context.Context, limit time.Duration, what string, done func() (bool, error)) error {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if ok, err := done(); ok || err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("Chrome closed or interrupted while waiting for %s", what)
		case <-time.After(250 * time.Millisecond):
		}
	}
	return fmt.Errorf("no %s after %s", what, limit)
}

// call runs one function of page.js. The script comes along each time, because a page reload drops it.
func call(ctx context.Context, limit time.Duration, function string, answer any) error {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	var text string
	script := fmt.Sprintf("%s\n(async () => JSON.stringify(await appleamp.%s ?? null))()", pageJS, function)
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

// park moves the window away but keeps it "visible": Apple's player does not load tracks in a hidden page.
func park(ctx context.Context) error {
	bounds := &browser.Bounds{Left: -32000, Top: -32000, Width: 1000, Height: 700, WindowState: browser.WindowStateNormal}
	if runtime.GOOS == "darwin" {
		// macOS keeps a corner on screen. The bottom left shows the least.
		bounds.Top = 32000
	}
	return chromedp.Run(ctx, chromedp.ActionFunc(func(ctx context.Context) error {
		id, _, err := browser.GetWindowForTarget().Do(ctx)
		if err != nil {
			return err
		}
		return browser.SetWindowBounds(id, bounds).Do(ctx)
	}))
}
