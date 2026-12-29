package main

import (
	"image"
	"log"
	"slices"

	"github.com/Zyko0/go-sdl3/sdl"
)

// Windows snap when their edges come this close.
const reach = 10

// dragging moves or resizes windows with the mouse.
type dragging struct {
	mouse   image.Point
	start   image.Rectangle
	group   []*pane
	origins []image.Point
	others  []image.Rectangle
	area    image.Rectangle
	// resize is the size of the playlist window at the start, or zero for a move.
	resize image.Point
}

func (a *app) startDrag(p *pane, mouse image.Point, resize bool) {
	d := &dragging{mouse: mouse, start: p.frame(), group: []*pane{p}}
	if resize {
		d.resize = image.Pt(p.width, p.height)
	}
	visible := a.visiblePanes()
	if p == a.main {
		// The main window carries every window attached to it, also through another one.
		for i := 0; i < len(d.group); i++ {
			for _, other := range visible {
				if !slices.Contains(d.group, other) && touches(other.frame(), d.group[i].frame()) {
					d.group = append(d.group, other)
				}
			}
		}
	}
	for _, member := range d.group {
		d.origins = append(d.origins, member.frame().Min)
	}
	for _, other := range visible {
		if !slices.Contains(d.group, other) {
			d.others = append(d.others, other.frame())
		}
	}
	if r, err := sdl.GetDisplayForWindow(p.screen.window).UsableBounds(); err == nil {
		d.area = box(int(r.X), int(r.Y), int(r.W), int(r.H))
	}
	a.drag = d
}

func (a *app) moveDrag(mouse image.Point) {
	d := a.drag
	moved := mouse.Sub(d.mouse)
	if d.resize != (image.Point{}) {
		zoom := a.settings.Zoom
		steps := func(distance int, step float32) int {
			return int(float32(distance)/zoom/step+100.5) - 100
		}
		a.resizeList(d.resize.X+steps(moved.X, columnStep)*columnStep, d.resize.Y+steps(moved.Y, rowStep)*rowStep)
		return
	}
	shift := snap(d.start.Add(moved), d.others, d.area).Sub(d.start.Min)
	for i, member := range d.group {
		member.place(d.origins[i].Add(shift))
	}
}

func (a *app) resizeList(width, height int) {
	width, height = max(width, mainWidth), max(height, mainHeight)
	if width == a.list.width && height == a.list.height {
		return
	}
	a.list.width, a.list.height = width, height
	a.settings.ListWidth, a.settings.ListHeight = width, height
	a.fit(a.list)
	a.scrollList(a.rows.top)
}

func touches(a, b image.Rectangle) bool { return a.Inset(-1).Overlaps(b) }

// snap returns the corner for a window near other windows or the edge of the display.
func snap(frame image.Rectangle, others []image.Rectangle, area image.Rectangle) image.Point {
	var xs, ys []int
	near := frame.Inset(-reach)
	for _, other := range others {
		if near.Overlaps(other) {
			xs = append(xs, other.Min.X, other.Max.X, other.Min.X-frame.Dx(), other.Max.X-frame.Dx())
			ys = append(ys, other.Min.Y, other.Max.Y, other.Min.Y-frame.Dy(), other.Max.Y-frame.Dy())
		}
	}
	if !area.Empty() {
		xs = append(xs, area.Min.X, area.Max.X-frame.Dx())
		ys = append(ys, area.Min.Y, area.Max.Y-frame.Dy())
	}
	return image.Pt(closest(frame.Min.X, xs), closest(frame.Min.Y, ys))
}

func closest(value int, edges []int) int {
	best, distance := value, reach+1
	for _, edge := range edges {
		if d := max(edge-value, value-edge); d < distance {
			best, distance = edge, d
		}
	}
	return best
}

// pane is one of the skinned windows.
type pane struct {
	id            sdl.WindowID
	screen        *screen
	width, height int
	controls      func() []control
	// hidden is the setting that hides this window. The main window has none.
	hidden *bool
}

func (p *pane) frame() image.Rectangle {
	x, y, err := p.screen.window.Position()
	if err != nil {
		log.Print("window position: ", err)
	}
	width, height, err := p.screen.window.Size()
	if err != nil {
		log.Print("window size: ", err)
	}
	return box(int(x), int(y), int(width), int(height))
}

func (p *pane) place(at image.Point) {
	if err := p.screen.window.SetPosition(int32(at.X), int32(at.Y)); err != nil {
		log.Print("move window: ", err)
	}
}
