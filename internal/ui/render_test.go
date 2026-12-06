package ui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tvtray/internal/config"
	"tvtray/internal/i18n"
)

// renderOffscreen draws f into a w×h image the way a window would, on a
// GPU context of its own: nothing appears on the desktop. Two frames,
// because a box is painted from the previous frame's size (boxPainter).
func renderOffscreen(t testing.TB, w, h int, scale float32, f func(gtx layout.Context) layout.Dimensions) *image.RGBA {
	t.Helper()
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skipf("no offscreen GPU context: %v", err)
	}
	defer win.Release()
	if textMaterial == nil {
		loadFonts()
		textMaterial = newMaterialTheme()
	}
	var router input.Router
	var ops op.Ops
	for frame := 0; frame < 2; frame++ {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
		gtx.Constraints = layout.Exact(image.Pt(w, h))
		f(gtx)
		router.Frame(&ops)
		if err := win.Frame(&ops); err != nil {
			t.Fatal(err)
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	return img
}

func is(c color.Color, want color.NRGBA) bool {
	r, g, b, a := c.RGBA()
	wr, wg, wb, wa := want.RGBA()
	return r == wr && g == wg && b == wb && a == wa
}

// TestSliderLooksLikeWebRange draws a slider at 50 % and checks it against
// the web's <input type=range> (docs/screenshots/panel.png): an 8px pill
// track with a 1px outline, the fill inside it, and a 15px round thumb on
// the line's middle. The track is 3b3b3b inside an 858585 outline — the
// browser's compositing of white at 8 % and 42 % over the card. The first
// port drew the track from the line's top down to its middle, a 13dp bar.
func TestSliderLooksLikeWebRange(t *testing.T) {
	const w = 392 // the panel's slider column at 175 %
	surface := nrgba(0x2b, 0x2b, 0x2b)
	rest := nrgba(0x3b, 0x3b, 0x3b)
	outline := nrgba(0x85, 0x85, 0x85)
	white := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	if got := over(white, trackRestA, surface); !is(got, rest) {
		t.Fatalf("track color = %v, want %v", got, rest)
	}
	if got := over(white, trackOutlineA, surface); !is(got, outline) {
		t.Fatalf("outline color = %v, want %v", got, outline)
	}

	for _, c := range []struct {
		scale float32
		line  int // the 30dp .ctl line, in pixels
		track int // track height, outline included
		thumb int // thumb diameter
	}{
		{1, 30, 8, 15},
		{1.75, 53, 14, 26},
	} {
		for _, disabled := range []bool{false, true} {
			s := newSlider(0, 100, 50, nil)
			s.disabled, s.under = disabled, surface
			img := renderOffscreen(t, w, c.line, c.scale, func(gtx layout.Context) layout.Dimensions {
				fill(gtx, surface)
				return s.layout(gtx)
			})
			wantRest, wantOutline, wantFill := rest, outline, darkPal.accent
			if disabled {
				// .tv.offline .ctl { opacity: .4 }
				wantRest, wantOutline, wantFill = dimmed(rest), dimmed(outline), dimmed(darkPal.accent)
			}
			bad := func(what string, at image.Point, want color.NRGBA) {
				t.Fatalf("scale %v disabled %v: %s at %v = %v, want %v",
					c.scale, disabled, what, at, img.RGBAAt(at.X, at.Y), want)
			}
			mid := c.line / 2
			inner := c.track/2 - 1
			top, bot := mid-inner, mid+inner-1
			for _, x := range []int{w / 8, w * 3 / 4} { // the filled part, then the rest of the track
				wantInner := wantFill
				if x > w/2 {
					wantInner = wantRest
				}
				for y := top; y <= bot; y++ {
					if p := img.RGBAAt(x, y); !is(p, wantInner) {
						bad("track pixel", image.Pt(x, y), wantInner)
					}
				}
				for _, y := range []int{top - 1, bot + 1} {
					if p := img.RGBAAt(x, y); !is(p, wantOutline) {
						bad("outline pixel", image.Pt(x, y), wantOutline)
					}
				}
				for _, y := range []int{top - 2, bot + 2} {
					if p := img.RGBAAt(x, y); !is(p, surface) {
						bad("pixel outside the track", image.Pt(x, y), surface)
					}
				}
			}
			// the thumb sits on the line's middle, centred at 50 %
			// well inside the thumb's top and bottom the column is solid
			// (the rim itself is anti-aliased)
			r := c.thumb/2 - 2
			for _, y := range []int{mid - r, mid + r} {
				if p := img.RGBAAt(w/2, y); !is(p, wantFill) {
					bad("thumb pixel", image.Pt(w/2, y), wantFill)
				}
			}
			rad := c.thumb / 2
			for _, y := range []int{mid - rad - 1, mid + rad} {
				if p := img.RGBAAt(w/2, y); !is(p, surface) {
					bad("pixel outside the thumb", image.Pt(w/2, y), surface)
				}
			}
		}
	}
}

// webPanelTV is the TV of docs/screenshots/panel.png: online, volume 50,
// backlight level unknown ("?"), so both thumbs sit in the middle.
func webPanelTV() panelTV {
	return panelTV{
		MAC: "AA:AA:AA:AA:AA:01", Name: "Samsung 6 Series (49)", Model: "Samsung 6 Series (49)",
		Online: true, VolumeMode: config.VolumeUPnP, Volume: 50,
		BacklightOn: true, Backlight: -1, BacklightMax: 20,
	}
}

// renderPanel draws the panel for one TV the way the app does: Russian,
// 595×370 like the screenshot (scale 1.75), the UPnP volume already read.
func renderPanel(t testing.TB, tv panelTV, pal palette) *image.RGBA {
	t.Helper()
	return renderPanelAt(t, []panelTV{tv}, pal, 595, 370, 1.75)
}

// renderPanelAt draws the panel for the given TVs in a w×h pixel window.
func renderPanelAt(t testing.TB, tvs []panelTV, pal palette, w, h int, scale float32) *image.RGBA {
	t.Helper()
	oldLang := i18n.Get()
	i18n.Set("ru")
	t.Cleanup(func() { i18n.Set(oldLang) })
	oldPal := currentPal
	currentPal = pal
	t.Cleanup(func() { currentPal = oldPal })

	u := quietUI(t)
	state := &panelState{rows: map[string]*panelRow{}, gear: newPanelIconButton(nil), openSettingsLink: newAccentLink("", nil)}
	for _, tv := range tvs {
		row := state.row(tv)
		row.mu.Lock()
		row.volCache = tv.Volume
		row.mu.Unlock()
	}
	return renderOffscreen(t, w, h, scale, func(gtx layout.Context) layout.Dimensions {
		u.drawPanelList(gtx, state, tvs)
		return layout.Dimensions{Size: gtx.Constraints.Min}
	})
}

// TestPanelWindowFitsContent draws the panel in a window of exactly the
// height panelHeightPx asks for, at several scales, and checks the fit: the
// bar ends exactly 8px above the bottom border (.bar padding), so nothing
// is cut off and no blank strip is left under the bar. An estimate in dp
// can't hold this — at 175 % the widgets round a 29.6dp button to 51
// pixels —, which is why the widgets pin every text line to its CSS height.
func TestPanelWindowFitsContent(t *testing.T) {
	a := webPanelTV()
	b := webPanelTV()
	b.MAC, b.Name, b.BacklightOn = "AA:AA:AA:AA:AA:02", "yana", false
	cases := []struct {
		name string
		tvs  []panelTV
	}{
		{"empty", nil}, {"backlight", []panelTV{a}}, {"hint", []panelTV{b}}, {"two", []panelTV{a, b}},
	}
	bg := darkPal.bg
	// the height a window opens with, in dp, is the content at scale 1
	one := unit.Metric{PxPerDp: 1, PxPerSp: 1}
	for _, c := range cases {
		if got, want := panelHeight(c.tvs), float64(panelHeightPx(c.tvs, one)); got != want {
			t.Errorf("%s: panelHeight = %v dp, want %v (the pixel height at scale 1)", c.name, got, want)
		}
	}
	for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2, 2.5} {
		m := unit.Metric{PxPerDp: scale, PxPerSp: scale}
		for _, c := range cases {
			w, h := m.Dp(unit.Dp(panelWidth)), panelHeightPx(c.tvs, m)
			img := renderPanelAt(t, c.tvs, darkPal, w, h, scale)
			// the last row above the bottom border with something drawn on
			// it (between the border's side strips): the bar's lower edge
			last := -1
			for y := 0; y < h-1; y++ {
				for x := 1; x < w-1; x++ {
					if !is(img.RGBAAt(x, y), bg) {
						last = y
						break
					}
				}
			}
			blank := h - 1 - (last + 1) // rows left empty under the bar
			if blank != m.Dp(unit.Dp(barPadB)) {
				t.Errorf("scale %v, %s: %d px left under the bar (window %d×%d), want exactly the .bar padding, %d",
					scale, c.name, blank, w, h, m.Dp(unit.Dp(barPadB)))
			}
		}
	}
}

// TestPanelRender checks the panel's sliders where the screenshot has
// them: both tracks start at x=95 and end at x=486 (487 at most), each
// the thin outlined pill of the web range, not a bar. With TVTRAY_RENDER_OUT=<dir> the panel is also
// written there as PNG (online, offline and light theme), to look at next
// to the screenshot.
func TestPanelRender(t *testing.T) {
	img := renderPanel(t, webPanelTV(), darkPal)
	surface := nrgba(0x2b, 0x2b, 0x2b)
	outline := nrgba(0x85, 0x85, 0x85)
	accent := darkPal.accent

	// the fill rows of each slider: rows carrying the fill across the
	// thumb-free stretch before the thumb
	var bands [][2]int
	for y := 100; y < 210; y++ {
		n := 0
		for x := 120; x < 270; x++ {
			if is(img.RGBAAt(x, y), accent) {
				n++
			}
		}
		if n == 150 {
			if len(bands) > 0 && bands[len(bands)-1][1] == y-1 {
				bands[len(bands)-1][1] = y
			} else {
				bands = append(bands, [2]int{y, y})
			}
		}
	}
	if len(bands) != 2 {
		t.Fatalf("found %d slider fills, want 2", len(bands))
	}
	for i, b := range bands {
		mid := b[0] + (b[1]-b[0])/2 // a centre row of the track
		if got := b[1] - b[0] + 1; got != 12 {
			t.Errorf("slider %d: the fill is %d rows tall, want 12 (the 8px track inside its outline)", i, got)
		}
		for _, y := range []int{b[0] - 1, b[1] + 1} {
			if p := img.RGBAAt(400, y); !is(p, outline) {
				t.Errorf("slider %d: pixel at (400,%d) = %v, want the outline", i, y, p)
			}
		}
		for _, y := range []int{b[0] - 2, b[1] + 2} {
			if p := img.RGBAAt(400, y); !is(p, surface) {
				t.Errorf("slider %d: pixel at (400,%d) = %v, want the card: the track must not bleed upward", i, y, p)
			}
		}
		// the track's ends on a centre row: the first and the last pixel
		// that is not the card. The screenshot has 95 and 486; the dp
		// rounding of the columns around it shifts each end by a pixel.
		start, end := 80, 520
		for is(img.RGBAAt(start, mid), surface) {
			start++
		}
		for is(img.RGBAAt(end, mid), surface) {
			end--
		}
		if start < 94 || start > 95 || end < 486 || end > 487 {
			t.Errorf("slider %d: the track runs from x=%d to x=%d, want 95 to 486 give or take a pixel at each end", i, start, end)
		}
	}

	dir := os.Getenv("TVTRAY_RENDER_OUT")
	if dir == "" {
		return
	}
	offline := webPanelTV()
	offline.Online = false
	for name, im := range map[string]*image.RGBA{
		"panel.png":         img,
		"panel-offline.png": renderPanel(t, offline, darkPal),
		"panel-light.png":   renderPanel(t, webPanelTV(), lightPal),
	} {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, im); err != nil {
			t.Fatal(err)
		}
	}
}

// TestRoundButtonHasNoStrayInk draws the remote's round OK key and checks
// that nothing is painted outside its shape. The text used to be painted
// once more while it was measured for size, at the box corner, where the
// round fill didn't cover it: a white crescent on the key.
func TestRoundButtonHasNoStrayInk(t *testing.T) {
	oldPal := currentPal
	currentPal = darkPal
	t.Cleanup(func() { currentPal = oldPal })
	bg := nrgba(0x20, 0x20, 0x20)
	ok := newButton("OK", nil)
	ok.round, ok.fsize = true, 12
	ok.fixedW, ok.fixedH = 44, 34 // the key's cell in the remote
	var sz image.Point
	img := renderOffscreen(t, 200, 100, 1.75, func(gtx layout.Context) layout.Dimensions {
		fill(gtx, bg)
		gtx.Constraints.Min = image.Point{} // loose, as the remote's grid gives it
		d := ok.layout(gtx)
		sz = d.Size
		return d
	})
	// The key is a pill: round caps of radius r at its left and right. At
	// each corner, the pixels farther from the cap's centre than the cap
	// (and its anti-aliasing) are off the key and must be bare background.
	r := float64(sz.Y) / 2
	bad := 0
	for _, cap := range []image.Point{{X: 0, Y: 0}, {X: sz.X, Y: 0}, {X: 0, Y: sz.Y}, {X: sz.X, Y: sz.Y}} {
		sx, sy := 1-2*cap.X/max(sz.X, 1), 1-2*cap.Y/max(sz.Y, 1) // toward the key's centre
		cx, cy := float64(cap.X)+float64(sx)*r, float64(cap.Y)+float64(sy)*r
		for y := min(cap.Y, cap.Y+sy*int(r)); y < max(cap.Y, cap.Y+sy*int(r)); y++ {
			for x := min(cap.X, cap.X+sx*int(r)); x < max(cap.X, cap.X+sx*int(r)); x++ {
				dx := float64(x) + 0.5 - cx
				dy := float64(y) + 0.5 - cy
				if dx*dx+dy*dy <= (r+1)*(r+1) {
					continue // on the key
				}
				if p := img.RGBAAt(x, y); !is(p, bg) {
					bad++
				}
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d pixels painted outside the round key", bad)
	}
}
