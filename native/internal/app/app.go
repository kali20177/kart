// Package app is the only package that wires the KART shell to a Viva window.
// cmd/kart starts it; tests open the same configuration through Viva's
// headless driver, so the tested page and the shipped window cannot drift.
package app

import (
	"fmt"
	"os"
	"sync"
	"time"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	vui "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	kartui "github.com/kali20177/kart/native/internal/ui"
)

// Window geometry shared by the real window and the headless tests.
const (
	WindowTitle  = "KART"
	WindowWidth  = 720
	WindowHeight = 560
	MinWidth     = 520
	MinHeight    = 420
)

// startedAt approximates process start for the KART_TRACE_STARTUP first-paint
// trace. It is package initialisation time, not the kernel's exec instant;
// measure.sh subtracts the difference by also timing from the parent.
var startedAt = time.Now()

// NewConfig builds the Viva configuration for shell. It is the single window
// configuration entry point: cmd/kart and the headless tests both call it.
//
// Setting KART_TRACE_STARTUP=1 prints "first-paint <duration>" to stderr from
// the first Paint callback. This is KART's own instrumentation (Viva has no
// first-frame callback) and records the render callback, not the instant the
// compositor puts the window on screen.
func NewConfig(shell *kartui.Shell) vivaapp.Config {
	page := vui.NewPage(vui.PageConfig{View: shell.Page, Theme: shell.Theme()})
	config := desktop.Configure(page, vivaapp.Config{
		Title:     WindowTitle,
		Width:     WindowWidth,
		Height:    WindowHeight,
		MinWidth:  MinWidth,
		MinHeight: MinHeight,
	})
	// Losing the keyboard or the window activation drops an unconfirmed
	// input-method composition: the raw preedit must not stay behind to be
	// drawn again or confirmed together with the next input.
	dropComposition := func() gfx.EventResult {
		if shell.CancelComposition() {
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{}
	}
	config.OnFocusLost = dropComposition
	config.OnDeactivate = dropComposition
	if os.Getenv("KART_TRACE_STARTUP") != "" {
		paint := config.Paint
		var once sync.Once
		config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
			once.Do(func() {
				fmt.Fprintf(os.Stderr, "first-paint %v\n", time.Since(startedAt))
			})
			paint(canvas, size)
		}
	}
	return config
}
