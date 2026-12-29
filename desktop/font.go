package main

import (
	"image"
	"image/color"
	"os"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/norm"
)

// typeface draws track names, because the letters of a skin have no lower case.
type typeface struct {
	font  *opentype.Font
	scale float32
	face  font.Face
}

// Winamp's playlist uses Arial. Its license does not let us ship it, so look for
// it here. Liberation Sans has the same widths.
var fontFiles = []string{
	"/System/Library/Fonts/Supplemental/Arial.ttf",
	`C:\Windows\Fonts\arial.ttf`,
	"/usr/share/fonts/truetype/msttcorefonts/Arial.ttf",
	"/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
	"/usr/share/fonts/liberation-sans-fonts/LiberationSans-Regular.ttf",
	"/usr/share/fonts/liberation-sans/LiberationSans-Regular.ttf",
	"/usr/share/fonts/liberation/LiberationSans-Regular.ttf",
}

func newTypeface() (*typeface, error) {
	for _, file := range fontFiles {
		content, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		if parsed, err := opentype.Parse(content); err == nil {
			return &typeface{font: parsed}, nil
		}
	}
	parsed, err := opentype.Parse(goregular.TTF)
	return &typeface{font: parsed}, err
}

// use prepares the letters for a number of screen pixels per skin pixel.
func (t *typeface) use(scale float32) error {
	if t.face != nil && t.scale == scale {
		return nil
	}
	hinting := font.HintingNone
	if scale < 2 {
		hinting = font.HintingFull
	}
	face, err := opentype.NewFace(t.font, &opentype.FaceOptions{Size: float64(10 * scale), DPI: 72, Hinting: hinting})
	if err != nil {
		return err
	}
	t.face, t.scale = face, scale
	return nil
}

func (t *typeface) width(s string) int { return font.MeasureString(t.face, norm.NFC.String(s)).Ceil() }

// draw puts text at a place in screen pixels and shortens it to fit.
func (t *typeface) draw(target *image.RGBA, s string, x, baseline, limit int, shade color.RGBA) {
	s = norm.NFC.String(s)
	if t.width(s) > limit {
		letters := []rune(s)
		for len(letters) > 0 && t.width(string(letters)+"…") > limit {
			letters = letters[:len(letters)-1]
		}
		s = string(letters) + "…"
	}
	drawer := font.Drawer{Dst: target, Src: image.NewUniform(shade), Face: t.face, Dot: fixed.P(x, baseline)}
	drawer.DrawString(s)
}
