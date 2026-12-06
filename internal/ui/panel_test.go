package ui

import (
	"image"
	"image/color"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"

	"tvtray/internal/config"
	"tvtray/internal/controller"
)

// quietUI is a UI whose TVs don't exist: every controller call fails at
// once with "TV not found", nothing reaches the network.
func quietUI(t testing.TB) *UI {
	t.Helper()
	store, err := config.Load(filepath.Join(t.TempDir(), "TvTray.ini"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &UI{log: log, ctrl: controller.New(store, log)}
}

// TestVolumeUpnpFirstSendReturns: the first value of a burst is dispatched
// at once. That used to happen under the rate-limit lock, which the send
// takes again — and the panel window froze for good on the first touch.
func TestVolumeUpnpFirstSendReturns(t *testing.T) {
	u := quietUI(t)
	sent := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		u.sendVolumeUpnp("AA:AA:AA:AA:AA:01", 40, func() { sent <- struct{}{} })
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("sendVolumeUpnp did not return: deadlock on the first send")
	}
	select {
	case <-sent:
	case <-time.After(5 * time.Second):
		t.Fatal("the first send's done never ran")
	}
}

// TestVolumeUpnpBurstIsThrottled: a value within 150 ms of a send doesn't
// go out at once — one timer carries it and fires, with its own done.
func TestVolumeUpnpBurstIsThrottled(t *testing.T) {
	u := quietUI(t)
	mac := "AA:AA:AA:AA:AA:02"
	sent := make(chan struct{}, 2)
	u.sendVolumeUpnp(mac, 40, func() { sent <- struct{}{} })
	<-sent
	u.sendVolumeUpnp(mac, 50, func() { sent <- struct{}{} })
	u.sendVolumeUpnp(mac, 60, func() { sent <- struct{}{} })

	volSendMu.Lock()
	armed := volSendTimer[mac] != nil
	volSendMu.Unlock()
	if !armed {
		t.Fatal("a value within 150 ms of a send must wait for a timer")
	}
	select {
	case <-sent:
	case <-time.After(3 * time.Second):
		t.Fatal("the delayed send never fired")
	}
	if len(sent) != 0 {
		t.Fatal("the middle value of a burst must not be sent on its own")
	}
}

// TestVolumeText is the web panel's volume value: a number when known,
// "…" until an UPnP TV has answered, "?" when it can't be read, and "?" in
// keys mode while the value is unknown.
func TestVolumeText(t *testing.T) {
	for _, c := range []struct {
		v    int
		mode string
		want string
	}{
		{41, config.VolumeUPnP, "41"},
		{volUnknown, config.VolumeUPnP, "…"},
		{volUnreadable, config.VolumeUPnP, "?"},
		{-1, config.VolumeKeys, "?"},
	} {
		if got := volText(c.v, c.mode); got != c.want {
			t.Errorf("volText(%d, %s) = %q, want %q", c.v, c.mode, got, c.want)
		}
	}
}

// TestSliderDisabledTakesNoInput: the .ctl of an offline TV is inert — a
// press on its slider neither moves the value nor reports one.
func TestSliderDisabledTakesNoInput(t *testing.T) {
	s := newSlider(0, 100, 10, nil)
	s.disabled = true
	calls := 0
	s.onChange = func(float64) { calls++ }

	driveSlider(s, 22)
	driveSlider(s, 22, press(150, 11))
	driveSlider(s, 22, move(180, 11))
	driveSlider(s, 22, release(180, 11))
	driveSlider(s, 22)

	if calls != 0 || s.f.Value != 0.1 {
		t.Fatalf("a disabled slider reacted: onChange %d times, value %v", calls, s.f.Value)
	}
}

// TestSliderClaimsLineHeight: laid out with no height at all, the slider
// still claims its line (and reports it, so the row keeps its height).
func TestSliderClaimsLineHeight(t *testing.T) {
	s := newSlider(0, 100, 10, nil)
	gtx := layout.Context{Ops: &sliderOps, Source: sliderRouter.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	gtx.Constraints.Min = image.Pt(200, 0)
	gtx.Constraints.Max = image.Pt(200, 0)
	if dims := s.layout(gtx); dims.Size.Y != 30 {
		t.Fatalf("height = %d, want the 30dp .ctl line even under zero Max.Y", dims.Size.Y)
	}
}

// TestBacklightShown: the backlight line shows the dragged level from the
// first change until the macro is over, then what the TV has — "?" and the
// middle while the level is unknown.
func TestBacklightShown(t *testing.T) {
	u := quietUI(t)
	row := &panelRow{}
	tv := panelTV{MAC: "AA:AA:AA:AA:AA:03", Backlight: 7, BacklightMax: 20}

	if v, s := u.backlightShown(row, tv); v != 7 || s != "7" {
		t.Fatalf("idle: got (%d, %q), want (7, \"7\")", v, s)
	}
	row.mu.Lock()
	row.blPhase, row.blDrag = blDebouncing, 15
	row.mu.Unlock()
	if v, s := u.backlightShown(row, tv); v != 15 || s != "15" {
		t.Fatalf("dragged: got (%d, %q), want (15, \"15\")", v, s)
	}
	// handed to the controller and already over (no macro is running):
	// the line goes back to the TV's level
	row.mu.Lock()
	row.blPhase = blRunning
	row.mu.Unlock()
	if v, s := u.backlightShown(row, tv); v != 7 || s != "7" {
		t.Fatalf("after the macro: got (%d, %q), want (7, \"7\")", v, s)
	}
	row.mu.Lock()
	phase := row.blPhase
	row.mu.Unlock()
	if phase != blNone {
		t.Fatalf("phase = %d after the macro, want %d", phase, blNone)
	}
	tv.Backlight = -1
	if v, s := u.backlightShown(row, tv); v != 10 || s != "?" {
		t.Fatalf("unknown: got (%d, %q), want (10, \"?\")", v, s)
	}
}

// TestVolumeSettled: the read after an UPnP set shows what the TV has, but
// a read belonging to an older drag never overwrites a newer one.
func TestVolumeSettled(t *testing.T) {
	u := quietUI(t)
	mac := "AA:AA:AA:AA:AA:04"
	row := &panelRow{volCache: 60}
	row.mu.Lock()
	row.volSeq = 3
	row.mu.Unlock()

	u.volumeSettled(row, mac, 2) // stale: drag 2 was superseded
	row.mu.Lock()
	got := row.volCache
	row.mu.Unlock()
	if got != 60 {
		t.Fatalf("a stale read overwrote a newer drag: cache = %d", got)
	}
	u.volumeSettled(row, mac, 3) // current, and the TV can't be read
	row.mu.Lock()
	got = row.volCache
	row.mu.Unlock()
	if got != volUnreadable {
		t.Fatalf("cache = %d after an unreadable TV, want %d (\"?\")", got, volUnreadable)
	}
}

// TestButtonShade: style.css brightens a hovered button and darkens a
// pressed one; the port had the two swapped.
func TestButtonShade(t *testing.T) {
	bg := color.NRGBA{R: 100, G: 100, B: 100, A: 255}
	if h := shade(bg, true, false); h.R <= bg.R {
		t.Fatalf("hover must brighten: %v -> %v", bg, h)
	}
	if p := shade(bg, false, true); p.R >= bg.R {
		t.Fatalf("pressed must darken: %v -> %v", bg, p)
	}
	if same := shade(bg, false, false); same != bg {
		t.Fatalf("idle button must keep its color: %v -> %v", bg, same)
	}
}
