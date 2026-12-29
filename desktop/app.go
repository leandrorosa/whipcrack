package main

import (
	"fmt"
	"image"
	"log"
	"path/filepath"
	"strconv"
	"time"

	"github.com/Zyko0/go-sdl3/sdl"
)

// screen shows a canvas in a window, with sharp pixels.
type screen struct {
	window   *sdl.Window
	renderer *sdl.Renderer
	texture  *sdl.Texture
}

func newScreen(window *sdl.Window, width, height int) (*screen, error) {
	renderer, err := window.CreateRenderer("")
	if err != nil {
		return nil, err
	}
	texture, err := renderer.CreateTexture(sdl.PIXELFORMAT_RGBA32, sdl.TEXTUREACCESS_STREAMING, width, height)
	if err != nil {
		return nil, err
	}
	return &screen{window, renderer, texture}, texture.SetScaleMode(sdl.SCALEMODE_NEAREST)
}

func (s *screen) show(c canvas) error {
	if err := s.texture.Update(nil, c.Pix, int32(c.Stride)); err != nil {
		return err
	}
	if err := s.renderer.RenderTexture(s.texture, nil, nil); err != nil {
		return err
	}
	return s.renderer.Present()
}

func (s *screen) destroy() {
	s.texture.Destroy()
	s.renderer.Destroy()
	s.window.Destroy()
}

type app struct {
	player   *player
	dir      string
	settings settings
	screen   *screen
	builtin  *skin
	skin     *skin
	menu     *menu

	pressed    string
	active     *control
	seekTarget *float64
	volumeDrag bool
	focused    bool
	quit       bool
	ticks      int
	nextFrame  time.Time
	bars       [19]float64
	peaks      [19]float64

	// popup opens a menu window. Tests replace it, because SDL's dummy driver has no popups.
	popup func(x, y, width, height int32) (*sdl.Window, error)

	// Other threads leave work for the window thread here.
	skins  chan string
	raises chan struct{}
}

func newApp(p *player, dir string) (*app, error) {
	builtin, err := loadBuiltin()
	if err != nil {
		return nil, fmt.Errorf("built-in skin: %w", err)
	}
	a := &app{player: p, dir: dir, builtin: builtin, skin: builtin, focused: true,
		skins: make(chan string, 4), raises: make(chan struct{}, 4)}
	// A missing or damaged file only means default settings.
	_ = loadJSON(a.settingsFile(), &a.settings)
	if a.settings.Visual < 0 || a.settings.Visual >= visualCount {
		a.settings.Visual = showBars
	}
	if a.settings.Skin != "" {
		a.useSkin(a.settings.Skin)
	}

	zoom := a.settings.Zoom
	if zoom < 1 || zoom > 4 {
		zoom = 1
	}
	window, err := sdl.CreateWindow("AppleAmp", int(mainWidth*zoom), int(mainHeight*zoom),
		sdl.WINDOW_BORDERLESS|sdl.WINDOW_HIGH_PIXEL_DENSITY)
	if err != nil {
		return nil, fmt.Errorf("window: %w", err)
	}
	if a.screen, err = newScreen(window, mainWidth, mainHeight); err != nil {
		return nil, fmt.Errorf("window: %w", err)
	}
	a.popup = func(x, y, width, height int32) (*sdl.Window, error) {
		return window.CreatePopup(x, y, width, height, sdl.WINDOW_POPUP_MENU|sdl.WINDOW_HIGH_PIXEL_DENSITY)
	}
	if density, err := window.PixelDensity(); a.settings.Zoom != zoom && err == nil && density >= 2 {
		// 1.5 is sharp on a dense display, and 1 is small.
		zoom = 1.5
	}
	a.setZoom(zoom)
	if a.settings.Placed {
		a.place()
	}
	err = window.SetHitTest(sdl.NewHitTest(func(_ *sdl.Window, at *sdl.Point) sdl.HitTestResult {
		if a.menu != nil || a.controlAt(float32(at.X), float32(at.Y)) != nil {
			return sdl.HITTEST_NORMAL
		}
		return sdl.HITTEST_DRAGGABLE
	}))
	if err != nil {
		log.Print("the window cannot be dragged here: ", err)
	}
	return a, nil
}

func (a *app) settingsFile() string { return filepath.Join(a.dir, "settings.json") }

// place restores the last position, if that spot is still on a display.
func (a *app) place() {
	displays, err := sdl.GetDisplays()
	if err != nil {
		return
	}
	corner := image.Pt(int(a.settings.X)+20, int(a.settings.Y)+5)
	for _, display := range displays {
		if r, err := display.UsableBounds(); err == nil && corner.In(box(int(r.X), int(r.Y), int(r.W), int(r.H))) {
			if err := a.screen.window.SetPosition(a.settings.X, a.settings.Y); err != nil {
				log.Print("place window: ", err)
			}
			return
		}
	}
}

func (a *app) close() {
	a.closeMenu()
	if x, y, err := a.screen.window.Position(); err == nil {
		a.settings.X, a.settings.Y, a.settings.Placed = x, y, true
	}
	if err := saveJSON(a.settingsFile(), a.settings); err != nil {
		log.Print("save settings: ", err)
	}
	a.screen.destroy()
}

func sizeName(zoom float32) string { return strconv.FormatFloat(float64(zoom), 'f', 1, 32) }

func (a *app) setZoom(zoom float32) {
	a.settings.Zoom = zoom
	if err := a.screen.window.SetSize(int32(mainWidth*zoom), int32(mainHeight*zoom)); err != nil {
		log.Print("resize window: ", err)
	}
}

func (a *app) minimize() {
	if err := a.screen.window.Minimize(); err != nil {
		log.Print("minimize: ", err)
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
	}), a.screen.window, nil, "", false)
}

func (a *app) controlAt(x, y float32) *control {
	at := image.Pt(int(x/a.settings.Zoom), int(y/a.settings.Zoom))
	for _, c := range a.controls() {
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
		a.focused = true
	case sdl.EVENT_WINDOW_FOCUS_LOST:
		if a.isMain(event.WindowEvent().WindowID) {
			a.focused = false
		}
		if sdl.GetKeyboardFocus() == nil {
			a.closeMenu() // Another app has the focus now.
		}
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
		a.mouseDown(a.isMain(b.WindowID), b.Button, b.X, b.Y)
	case sdl.EVENT_MOUSE_MOTION:
		m := event.MouseMotionEvent()
		a.mouseMove(a.isMain(m.WindowID), m.X, m.Y)
	case sdl.EVENT_MOUSE_BUTTON_UP:
		b := event.MouseButtonEvent()
		a.mouseUp(a.isMain(b.WindowID), b.X, b.Y)
	case sdl.EVENT_MOUSE_WHEEL:
		w := event.MouseWheelEvent()
		if a.menu != nil {
			a.menu.scroll(-int(w.IntegerY) * 3)
		} else {
			a.player.setVolume(a.player.snapshot().Volume + int(w.IntegerY)*2)
		}
	}
}

func (a *app) isMain(id sdl.WindowID) bool {
	own, err := a.screen.window.ID()
	return err == nil && own == id
}

func (a *app) mouseDown(inMain bool, button uint8, x, y float32) {
	if !inMain {
		return
	}
	if a.menu != nil {
		a.closeMenu()
		return
	}
	if button == uint8(sdl.BUTTON_RIGHT) {
		a.openMenu(a.mainMenu(), int(x/a.settings.Zoom), int(y/a.settings.Zoom))
		return
	}
	if a.active = a.controlAt(x, y); a.active != nil {
		a.pressed = a.active.id
		if a.active.drag != nil {
			a.active.drag(x / a.settings.Zoom)
		}
	}
}

func (a *app) mouseMove(inMain bool, x, y float32) {
	if !inMain {
		if a.menu != nil {
			a.menu.hover(y / a.settings.Zoom)
		}
		return
	}
	if a.active == nil {
		return
	}
	if a.active.drag != nil {
		a.active.drag(x / a.settings.Zoom)
		return
	}
	a.pressed = ""
	if c := a.controlAt(x, y); c != nil && c.id == a.active.id {
		a.pressed = c.id
	}
}

func (a *app) mouseUp(inMain bool, x, y float32) {
	if a.active == nil {
		if !inMain && a.menu != nil {
			a.menu.hover(y / a.settings.Zoom)
			a.chooseHovered()
		}
		return
	}
	active, c := a.active, a.controlAt(x, y)
	a.active, a.pressed = nil, ""
	if active.release != nil {
		active.release()
	}
	if active.click != nil && c != nil && c.id == active.id {
		active.click()
	}
}

func (a *app) key(key sdl.Keycode) {
	s := a.player.snapshot()
	switch key {
	case sdl.K_UP:
		a.player.setVolume(s.Volume + 2)
	case sdl.K_DOWN:
		a.player.setVolume(s.Volume - 2)
	case sdl.K_LEFT:
		a.player.seek(max(s.Position-5, 0))
	case sdl.K_RIGHT:
		a.player.seek(min(s.Position+5, s.Duration))
	case 'z':
		a.player.previous()
	case 'x':
		a.play()
	case 'c', sdl.K_SPACE:
		a.pause()
	case 'v':
		a.player.stop()
	case 'b':
		a.player.next()
	case 's':
		a.player.toggleShuffle()
	case 'r':
		a.player.cycleRepeat()
	case 'l':
		a.openFavorites()
	case 'j':
		a.openMenu(a.albumMenu(false), 136, 105)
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
		if err := a.screen.window.Raise(); err != nil {
			log.Print("raise window: ", err)
		}
	default:
	}
	a.ticks++
	if err := a.screen.show(a.paint()); err != nil {
		return fmt.Errorf("draw window: %w", err)
	}
	if a.menu != nil {
		if err := a.menu.screen.show(a.menu.paint(a)); err != nil {
			return fmt.Errorf("draw menu: %w", err)
		}
	}
	return nil
}
