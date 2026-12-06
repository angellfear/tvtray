package ui

import (
	"image"
	"log/slog"
	"os"
	"runtime"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"tvtray/internal/i18n"
)

// i18nSet rebinds the dictionary (used by LanguageChanged).
func i18nSet(lang string) { i18n.Set(lang) }

// exitLog is set by New so a tray-initiated exit leaves a trace in the log
// instead of the process just vanishing.
var exitLog *slog.Logger

// exitProcess ends the whole process after the tray loop is gone (gio's
// Main blocks forever on Windows).
func exitProcess() {
	if exitLog != nil {
		buf := make([]byte, 4096)
		n := runtime.Stack(buf, false)
		exitLog.Info("exit", "reason", "tray loop ended", "stack", string(buf[:n]))
	}
	os.Exit(0)
}

// popupHost manages one modal-ish overlay per window: a fullscreen click
// catcher (blocks the content under it) plus the popup itself drawn on top.
// It mirrors the .keyseq popover / select dropdown behavior of the web UI.
type popupHost struct {
	open    bool
	catcher widget.Clickable
	anchor  image.Point
	draw    func(gtx layout.Context) layout.Dimensions
}

func (h *popupHost) openAt(anchor image.Point, draw func(gtx layout.Context) layout.Dimensions) {
	h.open = true
	h.anchor = anchor
	h.draw = draw
}

func (h *popupHost) close() {
	h.open = false
	h.draw = nil
}

// overlay is called at the very end of a frame, after the main content:
// the catcher is added above the content, the popup above the catcher.
func (h *popupHost) overlay(gtx layout.Context) {
	if !h.open || h.draw == nil {
		return
	}
	if h.catcher.Clicked(gtx) {
		h.close()
		return
	}
	h.catcher.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		// transparent fullscreen catcher; blocks clicks below
		gtx.Constraints.Min = gtx.Constraints.Max
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	// Draw the popup once into a macro, then place it: flipped up when it
	// would overflow the bottom edge, shifted left near the right edge —
	// like the web popover. The recorded ops replay at the final position,
	// so input areas land where the popup is painted.
	rec := op.Record(gtx.Ops)
	g2 := gtx
	// Popovers size to content: drop the Exact window minimums, otherwise
	// Flex-constrained popovers stretch to the full window.
	g2.Constraints = layout.Constraints{Max: gtx.Constraints.Max}
	dims := h.draw(g2)
	popOps := rec.Stop()
	pt := h.anchor
	if pt.Y+dims.Size.Y > gtx.Constraints.Max.Y {
		pt.Y = max(8, gtx.Constraints.Max.Y-dims.Size.Y-8)
	}
	if pt.X+dims.Size.X > gtx.Constraints.Max.X {
		pt.X = max(8, gtx.Constraints.Max.X-dims.Size.X-8)
	}
	trans := op.Offset(pt).Push(gtx.Ops)
	popOps.Add(gtx.Ops)
	trans.Pop()
}
