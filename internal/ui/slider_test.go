package ui

import (
	"image"
	"math"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

var (
	sliderRouter input.Router
	sliderOps    op.Ops
)

// The test slider is 200px long; its thumb (r=7) travels from x=7 to x=193.
const (
	sliderLen   = 200
	sliderStart = 7
)

// valueAt is the value a press at window x reports, rounded to the step
// like onChange does; the thumb travels inside the track.
func valueAt(min, max, x float64) float64 {
	frac := (x - sliderStart) / (sliderLen - 2*sliderStart)
	if frac < 0 {
		frac = 0
	} else if frac > 1 {
		frac = 1
	}
	return math.Round(min + frac*(max-min))
}

// driveSlider lays a 200px slider out through gio's event router and feeds
// it pointer events the way a window does: events queued in one frame reach
// the widget on the next. Each call is one frame. height is the height the
// parent hands the slider (0 = a Flexed child in a row).
func driveSlider(s *slider, height int, events ...pointer.Event) layout.Dimensions {
	r := &sliderRouter
	ops := &sliderOps
	evs := make([]event.Event, len(events))
	for i, e := range events {
		evs[i] = e
	}
	r.Queue(evs...)
	ops.Reset()
	gtx := layout.Context{Ops: ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	gtx.Constraints.Min = image.Pt(sliderLen, height)
	gtx.Constraints.Max = image.Pt(sliderLen, 2000)
	dims := s.layout(gtx)
	r.Frame(ops)
	return dims
}

func press(x, y float32) pointer.Event {
	return pointer.Event{Kind: pointer.Press, Position: f32.Pt(x, y), Buttons: pointer.ButtonPrimary}
}

func move(x, y float32) pointer.Event {
	return pointer.Event{Kind: pointer.Move, Position: f32.Pt(x, y), Buttons: pointer.ButtonPrimary}
}

func release(x, y float32) pointer.Event {
	return pointer.Event{Kind: pointer.Release, Position: f32.Pt(x, y)}
}

// TestSliderDragFiresOnChange: a press on the track jumps the value there,
// the drag follows, and every change is reported once. Float.Layout drains
// the drag events itself, so a second Update after Layout never sees one —
// onChange stayed silent and the panel sliders never sent anything.
func TestSliderDragFiresOnChange(t *testing.T) {
	s := newSlider(0, 100, 10, nil)
	var got []float64
	s.onChange = func(v float64) { got = append(got, v) }

	driveSlider(s, 0) // a Flexed child: handed zero height
	driveSlider(s, 0, press(100, 11))
	driveSlider(s, 0, move(150, 11))
	driveSlider(s, 0, release(150, 11))
	driveSlider(s, 0)

	want := []float64{valueAt(0, 100, 100), valueAt(0, 100, 150)}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("onChange calls = %v, want %v", got, want)
	}
}

// TestSliderRoundsSteps: 19/20 as a float32 fraction stores just under,
// and truncation reported 18.
func TestSliderRoundsSteps(t *testing.T) {
	s := newSlider(0, 20, 0, nil)
	s.f.Value = float32(0.95)
	if got := s.value(); got != 19 {
		t.Fatalf("value() = %v, want 19", got)
	}
}

// TestSliderSilentWhenUnchanged: pressing the thumb where it already is
// reports nothing, like a native range input.
func TestSliderSilentWhenUnchanged(t *testing.T) {
	s := newSlider(0, 100, 50, nil)
	calls := 0
	s.onChange = func(float64) { calls++ }

	driveSlider(s, 22)
	driveSlider(s, 22, press(100, 11))
	driveSlider(s, 22, release(100, 11))
	driveSlider(s, 22)

	if calls != 0 {
		t.Fatalf("onChange called %d times for an unchanged value", calls)
	}
}

// TestSliderWholeLineIsDraggable: handed zero height, the slider still
// claims its line — a press near the line's edge, outside the ±8dp band a
// zero-height box would get, moves the value.
func TestSliderWholeLineIsDraggable(t *testing.T) {
	s := newSlider(0, 100, 10, nil)
	var got []float64
	s.onChange = func(v float64) { got = append(got, v) }

	dims := driveSlider(s, 0)
	if dims.Size.Y != 30 {
		t.Fatalf("slider height = %d, want the 30dp .ctl line", dims.Size.Y)
	}
	driveSlider(s, 0, press(100, 1))
	driveSlider(s, 0, release(100, 1))
	driveSlider(s, 0)

	if len(got) != 1 || got[0] != 50 {
		t.Fatalf("onChange calls = %v, want [50] for a press at the line's top edge", got)
	}
}

// TestSliderEnds: a press past either end of the track clamps to min/max.
func TestSliderEnds(t *testing.T) {
	for _, c := range []struct {
		x, want float64
	}{
		{0, 0}, {sliderStart, 0}, {sliderLen - 1, 20}, {sliderLen - sliderStart, 20},
	} {
		s := newSlider(0, 20, 10, nil)
		var got []float64
		s.onChange = func(v float64) { got = append(got, v) }
		driveSlider(s, 22)
		driveSlider(s, 22, press(float32(c.x), 11))
		driveSlider(s, 22, release(float32(c.x), 11))
		driveSlider(s, 22)
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("press at x=%v: onChange calls = %v, want [%v]", c.x, got, c.want)
		}
	}
}
