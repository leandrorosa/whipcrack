package main

import (
	"fmt"
	"image"
	"slices"
	"unicode/utf8"
)

const (
	mainWidth  = 275
	mainHeight = 116
)

const (
	showBars = iota
	showWave
	showNothing
	visualCount
)

type control struct {
	id      string
	area    image.Rectangle
	click   func()
	drag    func(x float32)
	dragY   func(y float32)
	release func()
}

// follow passes the mouse to a slider and reports whether there is one.
func (c *control) follow(x, y float32) bool {
	if c.drag != nil {
		c.drag(x)
	}
	if c.dragY != nil {
		c.dragY(y)
	}
	return c.drag != nil || c.dragY != nil
}

var transport = []struct {
	id       string
	x, width int
}{{"previous", 16, 23}, {"play", 39, 23}, {"pause", 62, 23}, {"stop", 85, 23}, {"next", 108, 22}}

func (a *app) mainControls() []control {
	s := a.player.snapshot()
	list := []control{
		{id: "menu", area: box(6, 3, 9, 9), click: func() { a.openMenu(a.main, 6, 12, a.mainMenu()) }},
		{id: "minimize", area: box(244, 3, 9, 9), click: a.minimize},
		{id: "close", area: box(264, 3, 9, 9), click: func() { a.quit = true }},
		{id: "time", area: box(36, 26, 63, 13), click: func() { a.settings.Remaining = !a.settings.Remaining }},
		{id: "visual", area: box(24, 43, 76, 16), click: func() { a.settings.Visual = (a.settings.Visual + 1) % visualCount }},
		{id: "volume", area: box(107, 57, 68, 13), drag: func(x float32) {
			a.volumeDrag = true
			a.player.setVolume(int((x - 107 - 7) / 51 * 100))
		}, release: func() { a.volumeDrag = false }},
		{id: "balance", area: box(177, 57, 38, 13), drag: func(x float32) {
			balance := min(max(int((x-177-7)/24*200)-100, -100), 100)
			if max(balance, -balance) < 12 {
				// The middle is hard to hit by hand.
				balance = 0
			}
			a.player.changeTone(func(t *tone) { t.Balance = balance })
		}},
		{id: "eq", area: box(219, 58, 23, 12), click: func() { a.toggle(a.equalizer) }},
		{id: "eject", area: box(136, 89, 22, 16), click: func() { a.openMenu(a.main, 136, 105, a.albumMenu(true)) }},
		{id: "shuffle", area: box(164, 89, 47, 15), click: a.player.toggleShuffle},
		{id: "repeat", area: box(211, 89, 28, 15), click: a.player.cycleRepeat},
		{id: "pl", area: box(242, 58, 23, 12), click: func() { a.toggle(a.list) }},
	}
	actions := map[string]func(){
		"previous": a.player.previous, "play": a.play, "pause": a.pause, "stop": a.player.stop, "next": a.player.next,
	}
	for _, b := range transport {
		list = append(list, control{id: b.id, area: box(b.x, 88, b.width, 18), click: actions[b.id]})
	}
	if s.State != stopped && s.Duration > 0 {
		list = append(list, control{id: "seek", area: box(16, 72, 248, 10), drag: func(x float32) {
			target := float64(min(max((x-16-14)/219, 0), 1)) * s.Duration
			a.seekTarget = &target
		}, release: func() {
			if a.seekTarget != nil {
				a.player.seek(*a.seekTarget)
				a.seekTarget = nil
			}
		}})
	}
	return list
}

func (a *app) play() {
	if a.player.snapshot().Queued == 0 {
		a.openMenu(a.main, 136, 105, a.albumMenu(true))
		return
	}
	a.player.play()
}

func (a *app) pause() {
	if a.player.snapshot().State == paused {
		a.player.play()
		return
	}
	a.player.pause()
}

func (a *app) paintMain() canvas {
	s := a.player.snapshot()
	c := newCanvas(mainWidth, mainHeight, a.skin)

	c.sprite("main", box(0, 0, 275, 116), 0, 0)
	c.sprite("titlebar", box(27, pick(a.focus == a.main, 0, 15), 275, 14), 0, 0)
	c.sprite("titlebar", box(304, 0, 8, 43), 10, 22)
	for _, b := range []struct {
		id        string
		x, source int
	}{{"menu", 6, 0}, {"minimize", 244, 9}, {"close", 264, 18}} {
		if a.pressed == b.id {
			c.sprite("titlebar", box(b.source, 9, 9, 9), b.x, 3)
		}
	}

	c.sprite("playpaus", box(map[string]int{playing: 0, paused: 9, stopped: 18}[s.State], 0, 9, 9), 26, 28)
	if s.State != stopped {
		a.paintTime(c, s)
	}
	a.paintVisual(c.clip(box(24, 43, 76, 16)))
	a.paintMarquee(c.clip(box(111, 27, 154, 6)), s)
	if s.State != stopped && s.Bitrate > 0 {
		c.text(fmt.Sprintf("%3d", s.Bitrate), 111, 43)
	}
	c.sprite("monoster", box(29, 12, 27, 12), 212, 41)
	c.sprite("monoster", box(0, pick(s.State == stopped, 12, 0), 29, 12), 239, 41)

	c.sprite("volume", box(0, s.Volume*27/100*15, 68, 13), 107, 57)
	c.sprite("volume", box(pick(a.pressed == "volume", 0, 15), 422, 14, 11), 107+s.Volume*51/100, 58)
	balance := a.player.currentTone().Balance
	c.sprite("balance", box(9, max(balance, -balance)*27/100*15, 38, 13), 177, 57)
	c.sprite("balance", box(pick(a.pressed == "balance", 0, 15), 422, 14, 11), 177+(balance+100)*24/200, 58)

	c.sprite("posbar", box(0, 0, 248, 10), 16, 72)
	if s.State != stopped && s.Duration > 0 {
		position := s.Position
		if a.seekTarget != nil {
			position = *a.seekTarget
		}
		c.sprite("posbar", box(pick(a.pressed == "seek", 278, 248), 0, 29, 10), 16+int(219*min(position/s.Duration, 1)), 72)
	}

	for i, b := range transport {
		c.sprite("cbuttons", box(i*23, pick(a.pressed == b.id, 18, 0), b.width, 18), b.x, 88)
	}
	c.sprite("cbuttons", box(114, pick(a.pressed == "eject", 16, 0), 22, 16), 136, 89)
	c.sprite("shufrep", box(28, pick(s.Shuffle, 30, 0)+pick(a.pressed == "shuffle", 15, 0), 47, 15), 164, 89)
	c.sprite("shufrep", box(0, pick(s.Repeat > 0, 30, 0)+pick(a.pressed == "repeat", 15, 0), 28, 15), 211, 89)
	c.sprite("shufrep", box(pick(a.pressed == "eq", 46, 0), pick(a.settings.HideEqualizer, 61, 73), 23, 12), 219, 58)
	c.sprite("shufrep", box(pick(a.pressed == "pl", 69, 23), pick(a.settings.HideList, 61, 73), 23, 12), 242, 58)
	return c
}

func pick(condition bool, yes, no int) int {
	if condition {
		return yes
	}
	return no
}

func (a *app) paintTime(c canvas, s status) {
	// The time blinks while paused.
	if s.State == paused && a.ticks/30%2 == 1 {
		return
	}
	position := s.Position
	if a.seekTarget != nil {
		position = *a.seekTarget
	}
	if a.settings.Remaining {
		position = max(s.Duration-position, 0)
		if c.skin.hasMinus {
			c.sprite("numbers", box(99, 0, 9, 13), 36, 26)
		} else {
			c.sprite("numbers", box(20, 6, 5, 1), 40, 32)
		}
	}
	seconds := int(position)
	minutes := min(seconds/60, 99)
	for i, digit := range []int{minutes / 10, minutes % 10, seconds % 60 / 10, seconds % 10} {
		c.sprite("numbers", box(digit*9, 0, 9, 13), []int{48, 60, 78, 90}[i], 26)
	}
}

func (a *app) paintMarquee(c canvas, s status) {
	text := a.marquee(s)
	length := utf8.RuneCountInString(text)
	if length <= 30 {
		c.text(text, 111, 27)
		return
	}
	text += "  ***  "
	offset := a.ticks / 6 * 5 % ((length + 7) * 5)
	c.text(text+text, 111-offset, 27)
}

func (a *app) marquee(s status) string {
	name := track{Title: s.Title, Artist: s.Artist}.name()
	t, level := a.player.currentTone(), slices.Index(levelIDs[:], a.pressed)
	switch message := a.player.currentMessage(); {
	case a.seekTarget != nil:
		return fmt.Sprintf("Seek to: %s/%s (%d%%)", clock(*a.seekTarget), clock(s.Duration), int(*a.seekTarget/s.Duration*100))
	case a.volumeDrag:
		return fmt.Sprintf("Volume: %d%%", s.Volume)
	case a.pressed == "balance":
		return balanceName(t.Balance)
	case level >= 0:
		return fmt.Sprintf("EQ: %s %+.1f dB", levelNames[level], t.Levels[level])
	case message != "":
		return message
	case s.Loading:
		return "Loading " + name
	case s.State != stopped && s.Title != "":
		return fmt.Sprintf("%s (%s)", name, clock(s.Duration))
	default:
		return "Whipcrack"
	}
}

func balanceName(balance int) string {
	switch {
	case balance < 0:
		return fmt.Sprintf("Balance: %d%% left", -balance)
	case balance > 0:
		return fmt.Sprintf("Balance: %d%% right", balance)
	default:
		return "Balance: center"
	}
}

func clock(seconds float64) string {
	return fmt.Sprintf("%d:%02d", int(seconds)/60, int(seconds)%60)
}

func (a *app) paintVisual(c canvas) {
	heard := a.player.currentSound()
	for i := range a.bars {
		level := 0.0
		if i < len(heard.Bars) {
			level = heard.Bars[i]
		}
		a.bars[i] = max(level, a.bars[i]-1, 0)
		a.peaks[i] = max(a.bars[i], a.peaks[i]-0.25)
	}
	colors := c.skin.vis
	switch a.settings.Visual {
	case showBars:
		for i, bar := range a.bars {
			x := 24 + i*4
			for level := range int(bar) {
				c.fill(box(x, 58-level, 3, 1), colors[17-level])
			}
			if peak := int(a.peaks[i]); peak > 0 {
				c.fill(box(x, 59-peak, 3, 1), colors[23])
			}
		}
	case showWave:
		for x := range 76 {
			sample := 0.0
			if x < len(heard.Wave) {
				sample = heard.Wave[x]
			}
			y := min(max(int(8-sample*16), 0), 15)
			c.fill(box(24+x, 43+y, 1, 1), colors[18+min(max(y-8, 8-y)/2, 4)])
		}
	}
}
