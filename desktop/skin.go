package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"maps"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/Zyko0/go-sdl3/sdl"
)

//go:embed builtin.wsz
var builtinSkin []byte

//go:embed package/icon.png
var iconPNG []byte

var sheetNames = []string{
	"main", "titlebar", "cbuttons", "numbers", "playpaus", "posbar", "monoster", "shufrep", "text", "volume", "balance", "eqmain", "pledit",
}

type skin struct {
	sheets map[string]*image.RGBA
	// nums_ex.bmp has its own minus sign; numbers.bmp borrows a line from the digit 2.
	hasMinus                              bool
	vis                                   [24]color.RGBA
	normal, current, background, selected color.RGBA
}

func loadBuiltin() (*skin, error) {
	return readSkin(builtinSkin, &skin{})
}

func loadSkin(file string, builtin *skin) (*skin, error) {
	archive, err := zip.OpenReader(file)
	if err != nil {
		return nil, fmt.Errorf("open skin: %w", err)
	}
	defer archive.Close()
	return unpackSkin(&archive.Reader, builtin)
}

func readSkin(content []byte, fallback *skin) (*skin, error) {
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, err
	}
	return unpackSkin(archive, fallback)
}

// unpackSkin reads a classic .wsz. Anything it leaves out comes from the fallback.
func unpackSkin(archive *zip.Reader, fallback *skin) (*skin, error) {
	files := map[string][]byte{}
	for _, entry := range archive.File {
		name := strings.ToLower(path.Base(strings.ReplaceAll(entry.Name, `\`, "/")))
		if !strings.HasSuffix(name, ".bmp") && !strings.HasSuffix(name, ".txt") {
			continue
		}
		content, err := readEntry(entry)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", entry.Name, err)
		}
		files[name] = content
	}

	s := *fallback
	s.sheets = maps.Clone(fallback.sheets)
	if s.sheets == nil {
		s.sheets = map[string]*image.RGBA{}
	}
	if _, err := decodeBMP(files["main.bmp"]); err != nil {
		return nil, errors.New("not a Winamp 2 skin: it has no readable main.bmp")
	}
	for _, name := range sheetNames {
		if sheet, err := decodeBMP(files[name+".bmp"]); err == nil {
			s.sheets[name] = sheet
			if name == "numbers" {
				s.hasMinus = false
			}
		}
	}
	if sheet, err := decodeBMP(files["nums_ex.bmp"]); err == nil {
		s.sheets["numbers"], s.hasMinus = sheet, true
	}
	if files["balance.bmp"] == nil && files["volume.bmp"] != nil {
		s.sheets["balance"] = s.sheets["volume"]
	}
	s.readVis(string(files["viscolor.txt"]))
	s.readList(string(files["pledit.txt"]))
	return &s, nil
}

func readEntry(entry *zip.File) ([]byte, error) {
	reader, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	// Real sheets stay far below this. A zip bomb does not.
	const limit = 16 << 20
	content, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if len(content) > limit {
		return nil, errors.New("file is too large")
	}
	return content, err
}

// decodeBMP uses SDL, because old skins use bitmap variants that Go's decoder rejects.
func decodeBMP(content []byte) (*image.RGBA, error) {
	if len(content) == 0 {
		return nil, errors.New("no bitmap")
	}
	stream, err := sdl.IOFromBytes(content)
	if err != nil {
		return nil, err
	}
	loaded, err := sdl.LoadBMP_IO(stream, true)
	if err != nil {
		return nil, err
	}
	defer loaded.Destroy()
	surface, err := loaded.Convert(sdl.PIXELFORMAT_RGBA32)
	if err != nil {
		return nil, err
	}
	defer surface.Destroy()

	sheet := image.NewRGBA(image.Rect(0, 0, int(surface.W), int(surface.H)))
	pixels, pitch := surface.Pixels(), int(surface.Pitch)
	for y := range int(surface.H) {
		copy(sheet.Pix[y*sheet.Stride:(y+1)*sheet.Stride], pixels[y*pitch:])
	}
	for i := 3; i < len(sheet.Pix); i += 4 {
		sheet.Pix[i] = 255
	}
	return sheet, nil
}

var digits = regexp.MustCompile(`\d+`)

func (s *skin) readVis(text string) {
	index := 0
	for line := range strings.Lines(text) {
		parts := digits.FindAllString(line, 3)
		if len(parts) < 3 || index == len(s.vis) {
			continue
		}
		var rgb [3]uint8
		for i, part := range parts {
			value, _ := strconv.Atoi(part)
			rgb[i] = uint8(min(value, 255))
		}
		s.vis[index] = color.RGBA{rgb[0], rgb[1], rgb[2], 255}
		index++
	}
}

func (s *skin) readList(text string) {
	targets := map[string]*color.RGBA{
		"normal": &s.normal, "current": &s.current, "normalbg": &s.background, "selectedbg": &s.selected,
	}
	for line := range strings.Lines(text) {
		key, value, _ := strings.Cut(line, "=")
		target := targets[strings.ToLower(strings.TrimSpace(key))]
		value = strings.TrimPrefix(strings.TrimSpace(value), "#")
		if target == nil || len(value) < 6 {
			continue
		}
		if hex, err := strconv.ParseUint(value[:6], 16, 32); err == nil {
			*target = color.RGBA{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 255}
		}
	}
}
