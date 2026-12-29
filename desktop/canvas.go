package main

import (
	"image"
	"image/color"
	"image/draw"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func box(x, y, width, height int) image.Rectangle { return image.Rect(x, y, x+width, y+height) }

// canvas draws in skin pixels.
type canvas struct {
	*image.RGBA
	skin *skin
}

func newCanvas(width, height int, s *skin) canvas {
	return canvas{image.NewRGBA(image.Rect(0, 0, width, height)), s}
}

func (c canvas) sprite(sheet string, source image.Rectangle, x, y int) {
	draw.Draw(c, source.Sub(source.Min).Add(image.Pt(x, y)), c.skin.sheets[sheet], source.Min, draw.Over)
}

func (c canvas) fill(r image.Rectangle, shade color.RGBA) {
	draw.Draw(c, r, image.NewUniform(shade), image.Point{}, draw.Src)
}

func (c canvas) clip(r image.Rectangle) canvas {
	return canvas{c.SubImage(r).(*image.RGBA), c.skin}
}

// text uses the letters of the skin, with their own colors.
func (c canvas) text(s string, x, y int) {
	for _, cell := range cells(s) {
		c.sprite("text", box(cell.X*5, cell.Y*6, 5, 6), x, y)
		x += 5
	}
}

// label uses the letters of the built-in skin as a stencil for one color.
func (c canvas) label(letters *image.RGBA, s string, x, y int, shade color.RGBA) {
	for _, cell := range cells(s) {
		for dy := range 6 {
			for dx := range 5 {
				if letters.RGBAAt(cell.X*5+dx, cell.Y*6+dy).R > 128 {
					c.Set(x+dx, y+dy, shade)
				}
			}
		}
		x += 5
	}
}

// The character layout of text.bmp.
var fontCells = func() map[rune]image.Point {
	layout := map[rune]image.Point{}
	for y, row := range []string{"ABCDEFGHIJKLMNOPQRSTUVWXYZ\"@   ", "0123456789….:()-'!_+\\/[]^&%,=$#", "ÅÖÄ?*"} {
		for x, letter := range []rune(row) {
			layout[letter] = image.Pt(x, y)
		}
	}
	layout['’'], layout['‘'], layout['–'] = layout['\''], layout['\''], layout['-']
	return layout
}()

func cells(s string) []image.Point {
	var found []image.Point
	for _, letter := range norm.NFC.String(s) {
		letter = unicode.ToUpper(letter)
		cell, ok := fontCells[letter]
		if !ok {
			// Ã becomes A and a separate accent. Keep the A.
			cell, ok = fontCells[[]rune(norm.NFD.String(string(letter)))[0]]
		}
		if !ok {
			cell = fontCells['?']
		}
		found = append(found, cell)
	}
	return found
}
