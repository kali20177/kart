package main

import (
	"time"

	vivaapp "github.com/vivaui/viva/app"

	"github.com/kali20177/kart/native/internal/m0window"
)

// runHeadless drives the same page through app.Driver on the calling
// goroutine at the heartbeat cadence. It is only a CPU-side smoke check of the
// page, feed and heartbeat plumbing; it does not open a window or exercise
// real presentation, and the result is never a G9 certification.
func runHeadless(probe *m0window.Probe, cfg config) feedOutcome {
	driver, err := vivaapp.NewDriver(m0window.NewConfig(probe), nil)
	if err != nil {
		return feedOutcome{Err: err}
	}
	defer driver.Close()

	feedCh := make(chan feedOutcome, 1)
	cancel := make(chan struct{})
	go func() { feedCh <- runFeed(probe, cfg, cancel) }()

	next := time.Now()
	for {
		select {
		case out := <-feedCh:
			close(cancel)
			return out
		default:
		}
		if wait := time.Until(next); wait > 0 {
			time.Sleep(wait)
		}
		if err := driver.Paint(); err != nil {
			close(cancel)
			select {
			case out := <-feedCh:
				if out.Err == nil {
					out.Err = err
				}
				return out
			case <-time.After(5 * time.Second):
				return feedOutcome{Err: err}
			}
		}
		next = next.Add(cfg.heartbeat)
		if next.Before(time.Now()) {
			next = time.Now()
		}
	}
}
