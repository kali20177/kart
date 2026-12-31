// Command proto-tiling is the standalone M0 prototype of KART's light tiling
// container: three views in a recursive binary layout, draggable dividers,
// close/reopen, persisted layout and focus behaviour. It is deliberately a
// separate entry point from cmd/kart so the ticket-01 shell and its tests are
// untouched.
package main

import (
	"log"
	"os"
	"runtime"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"github.com/kali20177/kart/native/internal/tilingui"
)

func main() {
	// macOS window backends need the main goroutine on the main thread.
	runtime.LockOSThread()

	proto := tilingui.New(tilingui.StatePath())

	var canvas gfx.Canvas
	if err := vivaapp.RunCanvas(tilingui.NewConfig(proto), &canvas); err != nil {
		log.Printf("proto-tiling: %v", err)
		os.Exit(1)
	}
}
