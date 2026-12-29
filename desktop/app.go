package main

import (
	"fmt"
	"image"
	"log"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
)

type app struct {
	player    *player
	dir       string
	settings  settings
	builtin   *skin
	skin      *skin
	main      *pane
	list      *pane
	equalizer *pane
	rows      list

	menu     *menu
	menuPane *pane
	menuAt   image.Point

	// focus is the window with the keyboard, or nil while another app has it.
	focus      *pane
	pressed    string
	active     *control
	activePane *pane
	drag       *dragging
	seekTarget *float64
	volumeDrag bool
	quit       bool
	ticks      int
	nextFrame  time.Time
	bars       [19]float64
	peaks      [19]float64

	// popup opens a menu window. Tests replace it, because SDL's dummy driver has no popups.
	popup func(parent *sdl.Window, x, y, width, height int32) (*sdl.Window, error)

	// Other threads leave work for the window thread here.
	skins  chan string
	raises chan struct{}
}

func newApp(p *player, dir string) (*app, error) {
	builtin, err := loadBuiltin()
	if err != nil {
		return nil, fmt.Errorf("built-in skin: %w", err)
	}
	letters, err := newTypeface()
	if err != nil {
		return nil, fmt.Errorf("font: %w", err)
	}
	a := &app{player: p, dir: dir, builtin: builtin, skin: builtin, rows: list{selected: -1, letters: letters},
		skins: make(chan string, 4), raises: make(chan struct{}, 4)}
	// A missing or damaged file only means default settings.
	_ = loadJSON(a.settingsFile(), &a.settings)
	if a.settings.Visual < 0 || a.settings.Visual >= visualCount {
		a.settings.Visual = showBars
	}
	if a.settings.Skin != "" {
		a.useSkin(a.settings.Skin)
	}
	firstRun := a.settings.Zoom < 1 || a.settings.Zoom > 4
	if firstRun {
		a.settings.Zoom = 1
	}
	if a.settings.ListWidth < mainWidth || a.settings.ListHeight < mainHeight {
		a.settings.ListWidth, a.settings.ListHeight = mainWidth, mainHeight+4*rowStep
	}

	if a.main, err = a.newPane("Whipcrack", mainWidth, mainHeight, a.mainControls, nil); err != nil {
		return nil, err
	}
	a.focus = a.main
	if a.equalizer, err = a.newPane("Equalizer", mainWidth, mainHeight, a.equalizerControls, &a.settings.HideEqualizer); err != nil {
		return nil, err
	}
	if a.list, err = a.newPane("Playlist", a.settings.ListWidth, a.settings.ListHeight, a.listControls, &a.settings.HideList); err != nil {
		return nil, err
	}
	p.tone = a.settings.Tone // Chrome does not run yet, so this needs no lock.
	a.popup = func(parent *sdl.Window, x, y, width, height int32) (*sdl.Window, error) {
		return parent.CreatePopup(x, y, width, height, sdl.WINDOW_POPUP_MENU|sdl.WINDOW_HIGH_PIXEL_DENSITY)
	}
	if firstRun && a.main.screen.scale(1) >= 2 {
		// 1.5 is sharp on a dense display, and 1 is small.
		a.setZoom(1.5)
	}
	a.placeAll()
	a.showExtras()
	return a, nil
}

func (a *app) newPane(title string, width, height int, controls func() []control, hidden *bool) (*pane, error) {
	flags := sdl.WINDOW_BORDERLESS | sdl.WINDOW_HIGH_PIXEL_DENSITY
	if hidden != nil {
		flags |= sdl.WINDOW_HIDDEN
	}
	zoom := a.settings.Zoom
	window, err := sdl.CreateWindow(title, int(float32(width)*zoom), int(float32(height)*zoom), flags)
	if err != nil {
		return nil, fmt.Errorf("%s window: %w", title, err)
	}
	if err := setIcon(window); err != nil {
		log.Print("icon: ", err)
	}
	p := &pane{width: width, height: height, controls: controls, hidden: hidden}
	if p.id, err = window.ID(); err != nil {
		return nil, err
	}
	if p.screen, err = newScreen(window, width, height); err != nil {
		return nil, fmt.Errorf("%s window: %w", title, err)
	}
	if sdl.GetCurrentVideoDriver() == "wayland" {
		// Wayland apps cannot move their own windows, so the desktop drags them, without snapping.
		err = window.SetHitTest(sdl.NewHitTest(func(_ *sdl.Window, at *sdl.Point) sdl.HitTestResult {
			spot := a.skinPoint(float32(at.X), float32(at.Y))
			inList := p == a.list && (spot.In(a.listArea()) || a.inGrip(spot))
			if a.menu != nil || inList || p.controlAt(spot) != nil {
				return sdl.HITTEST_NORMAL
			}
			return sdl.HITTEST_DRAGGABLE
		}))
	}
	return p, err
}

func (a *app) settingsFile() string { return filepath.Join(a.dir, "settings.json") }

func (a *app) panes() []*pane { return []*pane{a.main, a.equalizer, a.list} }

func (a *app) visiblePanes() []*pane {
	return slices.DeleteFunc(a.panes(), func(p *pane) bool { return p.hidden != nil && *p.hidden })
}

func (a *app) paneOf(id sdl.WindowID) *pane {
	for _, p := range a.panes() {
		if p.id == id {
			return p
		}
	}
	return nil
}

// placeAll restores the last positions. A window that would be off screen goes to its default place.
func (a *app) placeAll() {
	saved := func(x, y int32) bool {
		at := image.Pt(int(x), int(y))
		return a.settings.Placed && at != (image.Point{}) && onDisplay(at)
	}
	corner := a.main.frame().Min
	if saved(a.settings.X, a.settings.Y) {
		corner = image.Pt(int(a.settings.X), int(a.settings.Y))
		a.main.place(corner)
	}
	step := int(mainHeight * a.settings.Zoom)
	equalizer, list := corner.Add(image.Pt(0, step)), corner.Add(image.Pt(0, 2*step))
	if saved(a.settings.ListX, a.settings.ListY) {
		list = image.Pt(int(a.settings.ListX), int(a.settings.ListY))
	}
	if saved(a.settings.EqualizerX, a.settings.EqualizerY) {
		equalizer = image.Pt(int(a.settings.EqualizerX), int(a.settings.EqualizerY))
	} else if list == equalizer {
		// Settings from before the equalizer have the playlist in its place.
		list = list.Add(image.Pt(0, step))
	}
	a.equalizer.place(equalizer)
	a.list.place(list)
}

func onDisplay(corner image.Point) bool {
	displays, err := sdl.GetDisplays()
	if err != nil {
		return false
	}
	for _, display := range displays {
		if r, err := display.UsableBounds(); err == nil && corner.Add(image.Pt(20, 5)).In(box(int(r.X), int(r.Y), int(r.W), int(r.H))) {
			return true
		}
	}
	return false
}

func (a *app) close() {
	a.closeMenu()
	corner, equalizerCorner, listCorner := a.main.frame().Min, a.equalizer.frame().Min, a.list.frame().Min
	a.settings.Placed = true
	a.settings.X, a.settings.Y = int32(corner.X), int32(corner.Y)
	a.settings.EqualizerX, a.settings.EqualizerY = int32(equalizerCorner.X), int32(equalizerCorner.Y)
	a.settings.Tone = a.player.currentTone()
	a.settings.ListX, a.settings.ListY = int32(listCorner.X), int32(listCorner.Y)
	if err := saveJSON(a.settingsFile(), a.settings); err != nil {
		log.Print("save settings: ", err)
	}
	for _, p := range a.panes() {
		p.screen.destroy()
	}
}

func sizeName(zoom float32) string { return strconv.FormatFloat(float64(zoom), 'f', 1, 32) }

func (a *app) setZoom(zoom float32) {
	ratio := zoom / a.settings.Zoom
	anchor := a.main.frame().Min
	a.settings.Zoom = zoom
	a.fit(a.main)
	for _, p := range a.panes()[1:] {
		offset := p.frame().Min.Sub(anchor)
		a.fit(p)
		p.place(anchor.Add(image.Pt(int(float32(offset.X)*ratio), int(float32(offset.Y)*ratio))))
	}
}

// fit gives a window the size of its content.
func (a *app) fit(p *pane) {
	zoom := a.settings.Zoom
	if err := p.screen.window.SetSize(int32(float32(p.width)*zoom), int32(float32(p.height)*zoom)); err != nil {
		log.Print("resize window: ", err)
	}
	a.rows.shown.scale = 0
}

// toggle shows or hides the equalizer or the playlist.
func (a *app) toggle(p *pane) {
	*p.hidden = !*p.hidden
	if !*p.hidden {
		a.showExtras()
	} else if err := p.screen.window.Hide(); err != nil {
		log.Print("hide window: ", err)
	}
}

// minimize leaves one icon: the other windows hide and come back with the main window.
func (a *app) minimize() {
	for _, p := range a.panes()[1:] {
		if err := p.screen.window.Hide(); err != nil {
			log.Print("minimize: ", err)
		}
	}
	if err := a.main.screen.window.Minimize(); err != nil {
		log.Print("minimize: ", err)
	}
}

// showExtras shows the equalizer and the playlist, unless the user hid them.
func (a *app) showExtras() {
	for _, p := range a.visiblePanes()[1:] {
		if err := p.screen.window.Show(); err != nil {
			log.Print("show window: ", err)
		}
	}
	a.rows.shown = listState{}
}

// raise brings the windows forward. Only one of them can take the keyboard.
func (a *app) raise(top *pane, takeFocus bool) {
	for _, p := range a.visiblePanes() {
		if p != top {
			raiseWindow(p.screen.window, false)
		}
	}
	raiseWindow(top.screen.window, takeFocus)
}

func raiseWindow(window *sdl.Window, takeFocus bool) {
	value := "0"
	if takeFocus {
		value = "1"
	}
	if err := sdl.SetHint("SDL_WINDOW_ACTIVATE_WHEN_RAISED", value); err != nil {
		log.Print("raise window: ", err)
	}
	if err := window.Raise(); err != nil {
		log.Print("raise window: ", err)
	}
}

// useSkin loads a skin file. An empty name means the built-in skin.
func (a *app) useSkin(file string) {
	if file == "" {
		a.skin, a.settings.Skin = a.builtin, ""
		return
	}
	loaded, err := loadSkin(file, a.builtin)
	if err != nil {
		log.Print("skin: ", err)
		a.player.polled(status{Problem: filepath.Base(file) + ": " + err.Error()}, -1)
		return
	}
	a.skin, a.settings.Skin = loaded, file
}

func (a *app) chooseSkin() {
	sdl.ShowOpenFileDialog(sdl.NewDialogFileCallback(func(files []string, _ int32) {
		if len(files) > 0 {
			a.skins <- files[0]
		}
	}), a.main.screen.window, nil, "", false)
}

// skinPoint turns a place in a window into skin pixels.
func (a *app) skinPoint(x, y float32) image.Point {
	return image.Pt(int(x/a.settings.Zoom), int(y/a.settings.Zoom))
}

func (p *pane) controlAt(at image.Point) *control {
	for _, c := range p.controls() {
		if at.In(c.area) {
			return &c
		}
	}
	return nil
}

func (a *app) handle(event *sdl.Event) {
	switch event.Type {
	case sdl.EVENT_QUIT, sdl.EVENT_WINDOW_CLOSE_REQUESTED:
		a.quit = true
	case sdl.EVENT_WINDOW_FOCUS_GAINED:
		if p := a.paneOf(event.WindowEvent().WindowID); p != nil {
			fromOtherApp := a.focus == nil
			a.focus = p
			if fromOtherApp {
				// App switchers can raise a single window, so bring the others along.
				a.raise(p, false)
			}
		}
	case sdl.EVENT_WINDOW_FOCUS_LOST:
		if sdl.GetKeyboardFocus() == nil {
			a.focus = nil
			a.closeMenu()
		}
	case sdl.EVENT_WINDOW_RESTORED:
		if a.paneOf(event.WindowEvent().WindowID) == a.main {
			a.showExtras()
		}
	case sdl.EVENT_WINDOW_EXPOSED, sdl.EVENT_WINDOW_PIXEL_SIZE_CHANGED:
		a.rows.shown.scale = 0
	case sdl.EVENT_DROP_FILE:
		a.useSkin(event.DropEvent().Data)
	case sdl.EVENT_KEY_DOWN:
		key := event.KeyboardEvent()
		if key.Mod&(sdl.KMOD_CTRL|sdl.KMOD_GUI|sdl.KMOD_ALT) != 0 {
			return
		}
		if a.menu != nil {
			a.menuKey(key.Key)
		} else {
			a.key(key.Key)
		}
	case sdl.EVENT_MOUSE_BUTTON_DOWN:
		b := event.MouseButtonEvent()
		if p := a.paneOf(b.WindowID); p != nil {
			a.mouseDown(p, b.Button, b.X/a.settings.Zoom, b.Y/a.settings.Zoom, b.Clicks)
		}
	case sdl.EVENT_MOUSE_MOTION:
		m := event.MouseMotionEvent()
		a.mouseMove(a.paneOf(m.WindowID), m.X/a.settings.Zoom, m.Y/a.settings.Zoom)
	case sdl.EVENT_MOUSE_BUTTON_UP:
		b := event.MouseButtonEvent()
		a.mouseUp(a.paneOf(b.WindowID), b.X/a.settings.Zoom, b.Y/a.settings.Zoom)
	case sdl.EVENT_MOUSE_WHEEL:
		w := event.MouseWheelEvent()
		switch {
		case a.menu != nil:
			a.menu.scroll(-int(w.IntegerY) * 3)
		case a.paneOf(w.WindowID) == a.list:
			a.scrollList(a.rows.top - int(w.IntegerY)*3)
		default:
			a.player.setVolume(a.player.snapshot().Volume + int(w.IntegerY)*2)
		}
	}
}

func globalMouse() image.Point {
	_, x, y := sdl.GetGlobalMouseState()
	return image.Pt(int(x), int(y))
}

func (a *app) mouseDown(p *pane, button uint8, x, y float32, clicks uint8) {
	at := image.Pt(int(x), int(y))
	if a.menu != nil {
		a.closeMenu()
		return
	}
	if button == uint8(sdl.BUTTON_RIGHT) {
		a.openMenu(p, at.X, at.Y, a.mainMenu())
		return
	}
	if a.active = p.controlAt(at); a.active != nil {
		a.activePane, a.pressed = p, a.active.id
		a.active.follow(x, y)
		return
	}
	grip := p == a.list && a.inGrip(at)
	if p == a.list && !grip && a.clickList(at, clicks) {
		return
	}
	a.startDrag(p, globalMouse(), grip)
}

func (a *app) mouseMove(p *pane, x, y float32) {
	switch {
	case a.drag != nil:
		a.moveDrag(globalMouse())
	case a.active != nil:
		if a.active.follow(x, y) {
			return
		}
		a.pressed = ""
		if a.stillOn(p, x, y) {
			a.pressed = a.active.id
		}
	case p == nil && a.menu != nil:
		a.menu.hover(y)
	}
}

// stillOn reports whether the mouse is on the control that it pressed.
func (a *app) stillOn(p *pane, x, y float32) bool {
	return p == a.activePane && image.Pt(int(x), int(y)).In(a.active.area)
}

func (a *app) mouseUp(p *pane, x, y float32) {
	if a.drag != nil {
		a.drag = nil
		return
	}
	if a.active == nil {
		if p == nil && a.menu != nil {
			a.menu.hover(y)
			a.chooseHovered()
		}
		return
	}
	active, hit := a.active, a.stillOn(p, x, y)
	a.active, a.pressed = nil, ""
	if active.release != nil {
		active.release()
	}
	if active.click != nil && hit {
		active.click()
	}
}

func (a *app) key(key sdl.Keycode) {
	s := a.player.snapshot()
	inList := a.focus == a.list
	switch {
	case key == sdl.K_UP && inList:
		a.moveSelection(-1)
	case key == sdl.K_DOWN && inList:
		a.moveSelection(1)
	case key == sdl.K_UP:
		a.player.setVolume(s.Volume + 2)
	case key == sdl.K_DOWN:
		a.player.setVolume(s.Volume - 2)
	case key == sdl.K_RETURN:
		a.player.jump(a.rows.selected)
	case key == sdl.K_LEFT:
		a.player.seek(max(s.Position-5, 0))
	case key == sdl.K_RIGHT:
		a.player.seek(min(s.Position+5, s.Duration))
	case key == 'z':
		a.player.previous()
	case key == 'x':
		a.play()
	case key == 'c', key == sdl.K_SPACE:
		a.pause()
	case key == 'v':
		a.player.stop()
	case key == 'b':
		a.player.next()
	case key == 's':
		a.player.toggleShuffle()
	case key == 'r':
		a.player.cycleRepeat()
	case key == 'l':
		a.openMenu(a.main, 136, 105, a.albumMenu(true))
	case key == 'a':
		a.openMenu(a.main, 136, 105, a.albumMenu(false))
	case key == 'p':
		a.openMenu(a.main, 136, 105, a.playlistMenu())
	case key == 'e':
		a.toggle(a.equalizer)
	case key == 'j':
		a.openMenu(a.main, 136, 105, a.trackMenu())
	}
}

// frame handles events until the next frame is due, then draws it.
func (a *app) frame() error {
	var event sdl.Event
	for sdl.PollEvent(&event) {
		a.handle(&event)
	}
	// Keep a steady pace, so that mouse movement does not speed up the animation.
	for wait := time.Until(a.nextFrame); wait > 0; wait = time.Until(a.nextFrame) {
		if sdl.WaitEventTimeout(&event, int32(wait.Milliseconds())+1) {
			a.handle(&event)
		}
	}
	a.nextFrame = time.Now().Add(time.Second / 30)
	select {
	case file := <-a.skins:
		a.useSkin(file)
	case <-a.raises:
		a.raise(a.main, true)
	default:
	}
	a.ticks++
	if err := a.main.screen.show(a.paintMain(), nil); err != nil {
		return fmt.Errorf("draw main window: %w", err)
	}
	if !a.settings.HideEqualizer {
		if err := a.equalizer.screen.show(a.paintEqualizer(), nil); err != nil {
			return fmt.Errorf("draw equalizer window: %w", err)
		}
	}
	if !a.settings.HideList {
		if err := a.showList(); err != nil {
			return fmt.Errorf("draw playlist window: %w", err)
		}
	}
	if a.menu != nil {
		if err := a.menu.screen.show(a.menu.paint(a), nil); err != nil {
			return fmt.Errorf("draw menu: %w", err)
		}
	}
	return nil
}
