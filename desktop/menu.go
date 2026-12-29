package main

import (
	"strings"
	"unicode/utf8"

	"github.com/Zyko0/go-sdl3/sdl"
	"golang.org/x/text/unicode/norm"
)

const (
	menuRow  = 10
	menuRows = 24
)

type item struct {
	label  string
	marked bool
	choose func()
}

// menu is a list in its own window. Typing filters it.
type menu struct {
	screen  *screen
	items   []item
	shown   []item
	filter  string
	top     int
	hovered int
	width   int
}

func newMenu(items []item) *menu {
	m := &menu{items: items, hovered: -1, width: 100}
	for _, i := range items {
		m.width = min(max(m.width, utf8.RuneCountInString(i.label)*5+20), 320)
	}
	m.setFilter("")
	return m
}

func (m *menu) height() int { return (min(len(m.items), menuRows)+1)*menuRow + 4 }

func (m *menu) setFilter(filter string) {
	m.filter, m.top, m.hovered, m.shown = filter, 0, -1, nil
	for _, i := range m.items {
		if strings.Contains(plain(i.label), plain(filter)) {
			m.shown = append(m.shown, i)
		}
	}
	if filter != "" && len(m.shown) > 0 {
		m.hovered = 0
	}
}

// plain drops case and accents, so "construcao" finds "Construção".
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0x300 && r < 0x370 {
			return -1
		}
		return r
	}, norm.NFD.String(strings.ToLower(s)))
}

func (m *menu) scroll(rows int) {
	m.top = min(max(m.top+rows, 0), max(len(m.shown)-menuRows, 0))
}

func (m *menu) hover(y float32) {
	m.hovered = -1
	if row := int(y-2)/menuRow - 1; y >= menuRow+2 && row < menuRows && m.top+row < len(m.shown) {
		m.hovered = m.top + row
	}
}

func (m *menu) move(offset int) {
	if len(m.shown) == 0 {
		return
	}
	m.hovered = min(max(m.hovered+offset, 0), len(m.shown)-1)
	m.top = min(max(m.top, m.hovered-menuRows+1), m.hovered)
}

func (m *menu) paint(a *app) canvas {
	s, letters := a.skin, a.builtin.sheets["text"]
	c := newCanvas(m.width, m.height(), s)
	c.fill(c.Bounds(), s.normal)
	c.fill(c.Bounds().Inset(1), s.background)
	header := "Type to filter"
	if m.filter != "" {
		header = "Filter: " + m.filter + "_"
	}
	c.label(letters, header, 10, 4, s.current)
	for row, i := range m.shown[m.top:min(m.top+menuRows, len(m.shown))] {
		y := 2 + (row+1)*menuRow
		if m.top+row == m.hovered {
			c.fill(box(1, y, m.width-2, menuRow), s.selected)
		}
		if i.marked {
			c.label(letters, "*", 3, y+2, s.current)
		}
		c.clip(box(0, 0, m.width-4, m.height())).label(letters, i.label, 10, y+2, s.normal)
	}
	if extra := len(m.shown) - menuRows; extra > 0 {
		track := m.height() - menuRow - 4 - 12
		c.fill(box(m.width-3, 2+menuRow+track*m.top/extra, 2, 12), s.current)
	}
	return c
}

func (a *app) openMenu(items []item, x, y int) {
	a.closeMenu()
	m := newMenu(items)
	zoom := a.settings.Zoom
	window, err := a.popup(int32(float32(x)*zoom), int32(float32(y)*zoom),
		int32(float32(m.width)*zoom), int32(float32(m.height())*zoom))
	if err != nil {
		a.player.say("Menu: " + err.Error())
		return
	}
	m.screen, err = newScreen(window, m.width, m.height())
	if err != nil {
		a.player.say("Menu: " + err.Error())
		return
	}
	a.menu = m
}

func (a *app) closeMenu() {
	if a.menu != nil {
		a.menu.screen.destroy()
		a.menu = nil
	}
}

func (a *app) chooseHovered() {
	m := a.menu
	if m.hovered < 0 {
		return
	}
	chosen := m.shown[m.hovered]
	a.closeMenu()
	chosen.choose()
}

func (a *app) menuKey(key sdl.Keycode) {
	m := a.menu
	switch {
	case key == sdl.K_ESCAPE:
		a.closeMenu()
	case key == sdl.K_RETURN:
		a.chooseHovered()
	case key == sdl.K_UP:
		m.move(-1)
	case key == sdl.K_DOWN:
		m.move(1)
	case key == sdl.K_BACKSPACE && m.filter != "":
		m.setFilter(m.filter[:len(m.filter)-1])
	case key >= sdl.K_SPACE && key < 127:
		m.setFilter(m.filter + string(rune(key)))
	}
}

func (a *app) openFavorites() {
	a.openMenu(a.albumMenu(true), 136, 105)
}

func (a *app) albumMenu(favorites bool) []item {
	var items []item
	for _, album := range a.player.currentAlbums() {
		if album.Favorite || !favorites {
			items = append(items, item{label: album.Artist + " - " + album.Title, choose: func() { a.player.playAlbum(album) }})
		}
	}
	if len(items) == 0 {
		items = append(items, item{label: "No albums yet. Try again when the list has loaded.", choose: func() {}})
	}
	return items
}

func (a *app) mainMenu() []item {
	items := []item{
		{label: "Favorite albums", choose: a.openFavorites},
		{label: "All albums", choose: func() { a.openMenu(a.albumMenu(false), 136, 105) }},
		{label: "Open skin...", choose: a.chooseSkin},
		{label: "Built-in skin", marked: a.settings.Skin == "", choose: func() { a.useSkin("") }},
	}
	for _, size := range []float32{1, 1.5, 2, 3, 4} {
		items = append(items, item{label: "Size " + strings.TrimSuffix(sizeName(size), ".0") + "x",
			marked: size == a.settings.Zoom, choose: func() { a.setZoom(size) }})
	}
	return append(items, item{label: "Quit", choose: func() { a.quit = true }})
}
