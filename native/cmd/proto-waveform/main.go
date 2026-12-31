// Command proto-waveform is the standalone M0 prototype of KART's waveform
// view: serial wire-clock + arrival-clock parsing into a bounded 200000-point
// columnar ring buffer, min/max envelope queries and a Viva Canvas chart with
// zoom, paused pan, cursor, channel legend and pause breakpoint. It is a
// separate entry point from cmd/kart and cmd/proto-tiling.
package main

import (
	"log"
	"os"
	"runtime"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"github.com/kali20177/kart/native/internal/waveformui"
)

func main() {
	// macOS window backends need the main goroutine on the main thread.
	runtime.LockOSThread()

	proto := waveformui.New()

	var canvas gfx.Canvas
	if err := vivaapp.RunCanvas(waveformui.NewConfig(proto), &canvas); err != nil {
		log.Printf("proto-waveform: %v", err)
		os.Exit(1)
	}
}
