package main

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
)

// tone is the equalizer and the balance. Its zero value changes nothing.
type tone struct {
	Off bool
	// Levels has the preamp and then the ten bands, from -12 to 12 dB.
	Levels [11]float64
	// Balance goes from -100, left, to 100, right.
	Balance int
}

// command is the call to page.js that makes this sound.
func (t tone) command() string {
	if t.Off {
		t.Levels = [11]float64{}
	}
	levels := make([]string, len(t.Levels))
	for i, level := range t.Levels {
		levels[i] = fmt.Sprintf("%.1f", level)
	}
	return fmt.Sprintf("tone([%s],%d)", strings.Join(levels, ","), t.Balance)
}

var levelNames = [11]string{"Preamp", "60 Hz", "170 Hz", "310 Hz", "600 Hz", "1 kHz", "3 kHz", "6 kHz", "12 kHz", "14 kHz", "16 kHz"}

var levelIDs = func() (ids [11]string) {
	for i := range ids {
		ids[i] = fmt.Sprint("level-", i)
	}
	return ids
}()

// The presets of Winamp, cut to 12 dB.
var presets = []struct {
	name  string
	bands [10]float64
}{
	{"Flat", [10]float64{}},
	{"Classical", [10]float64{0, 0, 0, 0, 0, 0, -7.2, -7.2, -7.2, -9.6}},
	{"Club", [10]float64{0, 0, 8, 5.6, 5.6, 5.6, 3.2, 0, 0, 0}},
	{"Dance", [10]float64{9.6, 7.2, 2.4, 0, 0, -5.6, -7.2, -7.2, 0, 0}},
	{"Full bass", [10]float64{9.6, 9.6, 9.6, 5.6, 1.6, -4, -8, -10.4, -11.2, -11.2}},
	{"Full bass and treble", [10]float64{7.2, 5.6, 0, -7.2, -4.8, 1.6, 8, 11.2, 12, 12}},
	{"Full treble", [10]float64{-9.6, -9.6, -9.6, -4, 2.4, 11.2, 12, 12, 12, 12}},
	{"Headphones", [10]float64{4.8, 11.2, 5.6, -3.2, -2.4, 1.6, 4.8, 9.6, 12, 12}},
	{"Large hall", [10]float64{10.4, 10.4, 5.6, 5.6, 0, -4.8, -4.8, -4.8, 0, 0}},
	{"Live", [10]float64{-4.8, 0, 4, 5.6, 5.6, 5.6, 4, 2.4, 2.4, 2.4}},
	{"Party", [10]float64{7.2, 7.2, 0, 0, 0, 0, 0, 0, 7.2, 7.2}},
	{"Pop", [10]float64{-1.6, 4.8, 7.2, 8, 5.6, 0, -2.4, -2.4, -1.6, -1.6}},
	{"Reggae", [10]float64{0, 0, 0, -5.6, 0, 6.4, 6.4, 0, 0, 0}},
	{"Rock", [10]float64{8, 4.8, -5.6, -8, -3.2, 4, 8.8, 11.2, 11.2, 11.2}},
	{"Ska", [10]float64{-2.4, -4.8, -4, 0, 4, 5.6, 8.8, 9.6, 11.2, 9.6}},
	{"Soft", [10]float64{4.8, 1.6, 0, -2.4, 0, 4, 8, 9.6, 11.2, 12}},
	{"Soft rock", [10]float64{4, 4, 2.4, 0, -4, -5.6, -3.2, 0, 2.4, 8.8}},
	{"Techno", [10]float64{8, 5.6, 0, -5.6, -4.8, 0, 8, 9.6, 9.6, 8.8}},
}

func (a *app) presetMenu() []item {
	current := a.player.currentTone()
	var items []item
	for _, p := range presets {
		// Raised bands distort loud songs, so lower the preamp by the highest one.
		levels := [11]float64{-max(0, slices.Max(p.bands[:]))}
		copy(levels[1:], p.bands[:])
		items = append(items, item{label: p.name, marked: levels == current.Levels, choose: func() {
			a.player.changeTone(func(t *tone) { t.Off, t.Levels = false, levels })
		}})
	}
	return items
}

func levelX(index int) int { return pick(index == 0, 21, 60+index*18) }

func (a *app) equalizerControls() []control {
	list := []control{
		{id: "eq-close", area: box(264, 3, 9, 9), click: func() { a.toggle(a.equalizer) }},
		{id: "eq-on", area: box(14, 18, 26, 12), click: func() { a.player.changeTone(func(t *tone) { t.Off = !t.Off }) }},
		{id: "eq-presets", area: box(217, 18, 44, 12), click: func() { a.openMenu(a.equalizer, 217, 30, a.presetMenu()) }},
	}
	for i, id := range levelIDs {
		list = append(list, control{id: id, area: box(levelX(i), 38, 14, 63), dragY: func(y float32) {
			level := min(max(12-float64(y-38-5)/51*24, -12), 12)
			if math.Abs(level) < 0.7 {
				// Zero is hard to hit by hand.
				level = 0
			}
			a.player.changeTone(func(t *tone) { t.Levels[i] = level })
		}})
	}
	return list
}

func (a *app) paintEqualizer() canvas {
	t := a.player.currentTone()
	c := newCanvas(mainWidth, mainHeight, a.skin)
	c.sprite("eqmain", box(0, 0, 275, 116), 0, 0)
	c.sprite("eqmain", box(0, pick(a.focus == a.equalizer, 134, 149), 275, 14), 0, 0)
	c.sprite("eqmain", box(0, pick(a.pressed == "eq-close", 125, 116), 9, 9), 264, 3)
	c.sprite("eqmain", box(10+pick(t.Off, 0, 59)+pick(a.pressed == "eq-on", 118, 0), 119, 26, 12), 14, 18)
	c.sprite("eqmain", box(36, 119, 32, 12), 40, 18)
	c.sprite("eqmain", box(224, pick(a.pressed == "eq-presets", 176, 164), 44, 12), 217, 18)
	for i, level := range t.Levels {
		rise := (level + 12) / 24
		frame := int(math.Round(rise * 27))
		c.sprite("eqmain", box(13+frame%14*15, 164+frame/14*65, 14, 63), levelX(i), 38)
		c.sprite("eqmain", box(0, pick(a.pressed == levelIDs[i], 176, 164), 11, 11), levelX(i)+1, 38+int((1-rise)*51))
	}
	paintCurve(c, t.Levels)
	return c
}

func paintCurve(c canvas, levels [11]float64) {
	c.sprite("eqmain", box(0, 294, 113, 19), 86, 17)
	row := func(level float64) int { return int(math.Round(9 - level/12*9)) }
	c.sprite("eqmain", box(0, 314, 113, 1), 86, 17+row(levels[0]))
	bands := levels[1:]
	previous := row(bands[0])
	for x := range 109 {
		place := float64(x) / 108 * 9
		left := min(int(place), 8)
		blend := (1 - math.Cos((place-float64(left))*math.Pi)) / 2
		y := row(bands[left]*(1-blend) + bands[left+1]*blend)
		for dot := min(previous, y); dot <= max(previous, y); dot++ {
			c.sprite("eqmain", image.Rect(115, 294+dot, 116, 295+dot), 88+x, 17+dot)
		}
		previous = y
	}
}
