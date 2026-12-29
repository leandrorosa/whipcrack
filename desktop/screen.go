package main

import (
	"bytes"
	"image"
	"image/png"

	"github.com/Zyko0/go-sdl3/sdl"
)

// screen shows a canvas in a window, with sharp pixels.
type screen struct {
	window   *sdl.Window
	renderer *sdl.Renderer
	pixels   layer
	overlay  layer
}

// layer is a texture that grows and shrinks with its picture.
type layer struct {
	texture *sdl.Texture
	size    image.Point
}

func newScreen(window *sdl.Window, width, height int) (*screen, error) {
	renderer, err := window.CreateRenderer("")
	if err != nil {
		return nil, err
	}
	s := &screen{window: window, renderer: renderer}
	return s, s.pixels.fit(renderer, image.Pt(width, height))
}

func (l *layer) fit(renderer *sdl.Renderer, size image.Point) error {
	if l.size == size {
		return nil
	}
	if l.texture != nil {
		l.texture.Destroy()
	}
	texture, err := renderer.CreateTexture(sdl.PIXELFORMAT_RGBA32, sdl.TEXTUREACCESS_STREAMING, size.X, size.Y)
	if err != nil {
		return err
	}
	l.texture, l.size = texture, size
	if err := texture.SetBlendMode(sdl.BLENDMODE_BLEND_PREMULTIPLIED); err != nil {
		return err
	}
	return texture.SetScaleMode(sdl.SCALEMODE_NEAREST)
}

func (l *layer) draw(renderer *sdl.Renderer, picture *image.RGBA) error {
	if err := l.fit(renderer, picture.Bounds().Size()); err != nil {
		return err
	}
	if err := l.texture.Update(nil, picture.Pix, int32(picture.Stride)); err != nil {
		return err
	}
	return renderer.RenderTexture(l.texture, nil, nil)
}

// show draws the skin pixels, and over them an optional picture in screen pixels.
func (s *screen) show(c canvas, overlay *image.RGBA) error {
	if err := s.pixels.draw(s.renderer, c.RGBA); err != nil {
		return err
	}
	if overlay != nil {
		if err := s.overlay.draw(s.renderer, overlay); err != nil {
			return err
		}
	}
	return s.renderer.Present()
}

// scale is the number of screen pixels in a skin pixel.
func (s *screen) scale(zoom float32) float32 {
	density, err := s.window.PixelDensity()
	if err != nil {
		return zoom
	}
	return zoom * density
}

// setIcon also gives the app its icon in the Dock when it runs without a bundle.
func setIcon(window *sdl.Window) error {
	decoded, err := png.Decode(bytes.NewReader(iconPNG))
	if err != nil {
		return err
	}
	picture := decoded.(*image.NRGBA)
	size := picture.Bounds().Size()
	icon, err := sdl.CreateSurfaceFrom(size.X, size.Y, sdl.PIXELFORMAT_RGBA32, picture.Pix, picture.Stride)
	if err != nil {
		return err
	}
	defer icon.Destroy()
	return window.SetIcon(icon)
}

func (s *screen) destroy() {
	s.renderer.Destroy() // This also frees the textures.
	s.window.Destroy()
}
