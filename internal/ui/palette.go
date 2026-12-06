// Package ui draws the tray and all windows with Gio — no WebView, no
// browser, everything rendered by the app itself. The layout, colors and
// controls mirror the original web UI (frontend/*.html + style.css) that
// was removed with the WebView dependency.
package ui

import (
	"image/color"
	"os"
	"path/filepath"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"

	"tvtray/internal/platform"
)

// palette is style.css :root, dark and light variants.
type palette struct {
	bg, surface, surface2, border, text, muted,
	accent, accentText, ok, off, danger color.NRGBA

	// dark tells the two themes apart where a color is derived rather than
	// taken from style.css (the native range track is white over a dark
	// surface and black over a light one).
	dark bool
}

var darkPal = palette{
	dark:       true,
	bg:         nrgba(0x20, 0x20, 0x20),
	surface:    nrgba(0x2b, 0x2b, 0x2b),
	surface2:   nrgba(0x36, 0x36, 0x36),
	border:     nrgba(0x40, 0x40, 0x40),
	text:       nrgba(0xf0, 0xf0, 0xf0),
	muted:      nrgba(0xa0, 0xa0, 0xa0),
	accent:     nrgba(0x4c, 0xa2, 0xff),
	accentText: nrgba(0x0b, 0x1a, 0x2b),
	ok:         nrgba(0x4c, 0xc2, 0x6a),
	off:        nrgba(0x6e, 0x6e, 0x6e),
	danger:     nrgba(0xff, 0x6b, 0x5e),
}

var lightPal = palette{
	bg:         nrgba(0xf3, 0xf3, 0xf3),
	surface:    nrgba(0xff, 0xff, 0xff),
	surface2:   nrgba(0xeb, 0xeb, 0xeb),
	border:     nrgba(0xd6, 0xd6, 0xd6),
	text:       nrgba(0x1b, 0x1b, 0x1b),
	muted:      nrgba(0x6b, 0x6b, 0x6b),
	accent:     nrgba(0x0a, 0x64, 0xc8),
	accentText: nrgba(0xff, 0xff, 0xff),
	ok:         nrgba(0x1a, 0x8a, 0x3a),
	off:        nrgba(0x9a, 0x9a, 0x9a),
	danger:     nrgba(0xc4, 0x2b, 0x1c),
}

func nrgba(r, g, b byte) color.NRGBA {
	return color.NRGBA{R: r, G: g, B: b, A: 0xff}
}

func nalpha(base color.NRGBA, a uint8) color.NRGBA {
	return color.NRGBA{R: base.R, G: base.G, B: base.B, A: a}
}

// over is fg at alpha a on bg, mixed the way a browser composites: in
// sRGB space. gio blends translucent colors in linear light, where the
// same layers come out lighter — a 42 % white over #2b2b2b is 177 instead
// of 133 —, so a layer on a known background is mixed here and painted
// opaque.
func over(fg color.NRGBA, a uint8, bg color.NRGBA) color.NRGBA {
	return color.NRGBA{
		R: lerp(bg.R, fg.R, a),
		G: lerp(bg.G, fg.G, a),
		B: lerp(bg.B, fg.B, a),
		A: 0xff,
	}
}

func lerp(from, to byte, a uint8) byte {
	return byte((int(from)*255 + (int(to)-int(from))*int(a) + 127) / 255)
}

// mix brightens (w>0) or darkens (w<0) a color, like CSS filter brightness.
func mix(c color.NRGBA, other color.NRGBA, w float64) color.NRGBA {
	ch := func(x, y uint8) uint8 {
		v := float64(x)*(1-w) + float64(y)*w
		if v < 0 {
			v = 0
		}
		if v > 255 {
			v = 255
		}
		return uint8(v)
	}
	return color.NRGBA{R: ch(c.R, other.R), G: ch(c.G, other.G), B: ch(c.B, other.B), A: c.A}
}

var currentPal = darkPal

func loadPalette() {
	if platform.SystemDark() {
		currentPal = darkPal
	} else {
		currentPal = lightPal
	}
}

// fontFaces backs the text shaper: Segoe UI like the web UI, with the
// symbol face for arrows and glyphs, falling back to Go fonts.
var fontFaces []text.FontFace

func loadFonts() {
	dir := filepath.Join(os.Getenv("WINDIR"), "Fonts")
	add := func(file string, f font.Font) {
		b, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return
		}
		face, err := opentype.Parse(b)
		if err != nil {
			return
		}
		fontFaces = append(fontFaces, text.FontFace{Font: f, Face: face})
	}
	segoe := font.Typeface("Segoe UI")
	add("segoeui.ttf", font.Font{Typeface: segoe})
	add("seguisb.ttf", font.Font{Typeface: segoe, Weight: font.SemiBold}) // font-weight: 600
	add("segoeuib.ttf", font.Font{Typeface: segoe, Weight: font.Bold})
	add("segoeuii.ttf", font.Font{Typeface: segoe, Style: font.Italic})
	add("segoeuibi.ttf", font.Font{Typeface: segoe, Style: font.Italic, Weight: font.Bold})
	add("seguisym.ttf", font.Font{Typeface: "Segoe UI Symbol"})
}
