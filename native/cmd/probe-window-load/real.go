package main

import (
	"fmt"
	"sync"
	"time"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"github.com/kali20177/kart/native/internal/m0window"
)

// runReal opens one native Viva window and feeds from a background goroutine.
// The window closes itself when the feed ends (Application.Quit is safe from
// any goroutine), so the command exits and writes its result without user
// interaction.
func runReal(probe *m0window.Probe, cfg config) feedOutcome {
	resultCh := make(chan feedOutcome, 1)
	cancel := make(chan struct{})
	var cancelOnce sync.Once
	stop := func() { cancelOnce.Do(func() { close(cancel) }) }

	runErr := vivaapp.RunApplication(func(application *vivaapp.Application) error {
		var canvas gfx.Canvas
		if _, err := application.OpenWindow(m0window.NewConfig(probe), &canvas); err != nil {
			return err
		}
		go func() {
			out := runFeed(probe, cfg, cancel)
			resultCh <- out
			application.Quit()
		}()
		return nil
	})
	stop()
	if runErr != nil {
		select {
		case out := <-resultCh:
			if out.Err == nil {
				out.Err = runErr
			}
			return out
		default:
			return feedOutcome{Err: runErr}
		}
	}
	select {
	case out := <-resultCh:
		return out
	case <-time.After(10 * time.Second):
		return feedOutcome{Err: fmt.Errorf("feed goroutine did not finish after the application loop exited")}
	}
}
