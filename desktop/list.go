package main

import (
	"fmt"
	"image"
	"log"
)

const (
	rowHeight = 13
	// The playlist window grows in steps, because the skin tiles its frame.
	columnStep = 25
	rowStep    = 29
)

// list is the content of the playlist window.
type list struct {
	top, selected int
	letters       *typeface
	shown         listState
}

// listState is everything that the picture depends on.
type listState struct {
	skin                           *skin
	state, pressed, message        string
	width, height                  int
	top, selected, index, version  int
	position, duration, trackCount int
	focused                        bool
	scale                          float32
}

func (a *app) listArea() image.Rectangle { return box(12, 22, a.list.width-32, a.list.height-62) }
func (a *app) listRows() int             { return (a.list.height - 62) / rowHeight }

func (a *app) scrollList(top int) {
	a.rows.top = min(max(top, 0), max(len(a.player.currentTracks())-a.listRows(), 0))
}

func (a *app) reveal(index int) {
	a.scrollList(min(max(a.rows.top, index-a.listRows()+1), index))
}

func (a *app) moveSelection(offset int) {
	count := len(a.player.currentTracks())
	if count == 0 {
		return
	}
	a.rows.selected = min(max(a.rows.selected+offset, 0), count-1)
	a.reveal(a.rows.selected)
}

func (a *app) listControls() []control {
	width, height := a.list.width, a.list.height
	bottom, right := height-38, width-150
	sources := func(x int) func() {
		return func() { a.openMenu(a.list, x, height-12, a.sourceMenu()) }
	}
	list := []control{
		{id: "list-close", area: box(width-11, 3, 9, 9), click: a.toggleList},
		{id: "list-scroll", area: box(width-16, 20, 10, height-58), dragY: func(y float32) {
			extra := len(a.player.currentTracks()) - a.listRows()
			a.scrollList(int((y - 20 - 9) / float32(height-76) * float32(extra)))
		}},
		{id: "list-add", area: box(12, bottom+8, 25, 18), click: sources(12)},
		{id: "list-find", area: box(70, bottom+8, 25, 18), click: func() { a.openMenu(a.list, 70, height-12, a.trackMenu()) }},
		{id: "list-skin", area: box(99, bottom+8, 25, 18), click: func() { a.openMenu(a.list, 99, height-12, a.skinMenu()) }},
		{id: "list-options", area: box(width-46, bottom+8, 25, 18), click: sources(width - 46)},
	}
	for i, action := range []func(){a.player.previous, a.play, a.pause, a.player.stop, a.player.next, sources(right + 49)} {
		list = append(list, control{id: fmt.Sprint("list-mini-", i), area: box(right+4+i*9, bottom+21, 9, 10), click: action})
	}
	return list
}

func (a *app) inGrip(at image.Point) bool {
	return at.In(box(a.list.width-20, a.list.height-20, 20, 20))
}

// clickList handles a click on the tracks and reports whether it hit them.
func (a *app) clickList(at image.Point, clicks uint8) bool {
	area := a.listArea()
	if !at.In(area) {
		return false
	}
	index := a.rows.top + (at.Y-area.Min.Y)/rowHeight
	if index >= len(a.player.currentTracks()) {
		index = -1
	}
	a.rows.selected = index
	if clicks == 2 {
		a.player.jump(index)
	}
	return true
}

func (a *app) toggleList() {
	a.settings.HideList = !a.settings.HideList
	var err error
	if a.settings.HideList {
		err = a.list.screen.window.Hide()
	} else {
		a.rows.shown = listState{}
		err = a.list.screen.window.Show()
	}
	if err != nil {
		log.Print("playlist window: ", err)
	}
}

// followQueue starts over for a new queue, and scrolls to a song when it starts.
func (a *app) followQueue(s status) {
	if s.Version != a.rows.shown.version {
		a.rows.top, a.rows.selected = 0, -1
	}
	if s.Version != a.rows.shown.version || s.Index != a.rows.shown.index {
		a.reveal(max(s.Index, 0))
	}
}

// showList draws the playlist window, but only when something in it changed.
func (a *app) showList() error {
	s := a.player.snapshot()
	tracks := a.player.currentTracks()
	a.followQueue(s)
	now := listState{
		skin: a.skin, state: s.State, pressed: a.pressed, message: a.player.currentMessage(),
		width: a.list.width, height: a.list.height, top: a.rows.top, selected: a.rows.selected,
		index: s.Index, version: s.Version, position: int(s.Position), duration: int(s.Duration), trackCount: len(tracks),
		focused: a.focus == a.list, scale: a.list.screen.scale(a.settings.Zoom),
	}
	if now == a.rows.shown {
		return nil
	}
	names, err := a.paintNames(tracks, now)
	if err != nil {
		return err
	}
	if err := a.list.screen.show(a.paintList(now), names); err != nil {
		return err
	}
	a.rows.shown = now
	return nil
}

func (a *app) paintList(s listState) canvas {
	width, height := s.width, s.height
	c := newCanvas(width, height, a.skin)
	row := pick(s.focused, 0, 21)
	for x := 25; x < width-25; x += columnStep {
		c.sprite("pledit", box(127, row, 25, 20), x, 0)
	}
	c.sprite("pledit", box(0, row, 25, 20), 0, 0)
	c.sprite("pledit", box(26, row, 100, 20), (width-100)/2, 0)
	c.sprite("pledit", box(153, row, 25, 20), width-25, 0)
	if s.pressed == "list-close" {
		c.sprite("pledit", box(52, 42, 9, 9), width-11, 3)
	}

	bottom := height - 38
	c.fill(box(12, 20, width-32, bottom-20), a.skin.background)
	sides := c.clip(box(0, 20, width, bottom-20))
	for y := 20; y < bottom; y += rowStep {
		sides.sprite("pledit", box(0, 42, 12, 29), 0, y)
		sides.sprite("pledit", box(31, 42, 20, 29), width-20, y)
	}
	area := a.listArea()
	if s.selected >= s.top && s.selected < s.top+a.listRows() {
		c.fill(box(area.Min.X, area.Min.Y+(s.selected-s.top)*rowHeight, area.Dx(), rowHeight), a.skin.selected)
	}
	handle := 20
	if extra := s.trackCount - a.listRows(); extra > 0 {
		handle += (bottom - 20 - 18) * s.top / extra
	}
	c.sprite("pledit", box(pick(s.pressed == "list-scroll", 61, 52), 53, 8, 18), width-15, handle)

	for x := 125; x < width-150; x += columnStep {
		c.sprite("pledit", box(179, 0, 25, 38), x, bottom)
	}
	c.sprite("pledit", box(0, 72, 125, 38), 0, bottom)
	c.sprite("pledit", box(126, 72, 150, 38), width-150, bottom)
	if s.state != stopped {
		c.text(clock(float64(s.position))+"/"+clock(float64(s.duration)), width-143, bottom+10)
		c.text(fmt.Sprintf("%02d", min(s.position/60, 99)), width-84, bottom+23)
		c.text(fmt.Sprintf("%02d", s.position%60), width-71, bottom+23)
	}
	return c
}

// paintNames draws the tracks in screen pixels, so the letters stay sharp at every size.
func (a *app) paintNames(tracks []track, s listState) (*image.RGBA, error) {
	if err := a.rows.letters.use(s.scale); err != nil {
		return nil, fmt.Errorf("font: %w", err)
	}
	pixels := func(value int) int { return int(float32(value) * s.scale) }
	names := image.NewRGBA(image.Rect(0, 0, pixels(s.width), pixels(s.height)))
	area := a.listArea()
	left, right, gap := pixels(area.Min.X+3), pixels(area.Max.X-3), pixels(6)
	if len(tracks) == 0 {
		text := s.message
		if text == "" {
			text = "Nothing is queued. Click LIST or right-click to pick music."
		}
		a.rows.letters.draw(names, text, left, pixels(area.Min.Y+10), right-left, a.skin.normal)
		return names, nil
	}
	for index := s.top; index < min(s.top+a.listRows(), len(tracks)); index++ {
		t, shade := tracks[index], a.skin.normal
		if index == s.index {
			shade = a.skin.current
		}
		baseline := pixels(area.Min.Y + (index-s.top)*rowHeight + 10)
		length := ""
		if t.Seconds > 0 {
			length = clock(t.Seconds)
		}
		start := right - a.rows.letters.width(length)
		a.rows.letters.draw(names, length, start, baseline, right-start, shade)
		a.rows.letters.draw(names, fmt.Sprintf("%d. %s", index+1, t.name()), left, baseline, start-gap-left, shade)
	}
	return names, nil
}
