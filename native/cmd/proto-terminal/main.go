// Command proto-terminal is the M0 ticket 03 prototype: a Viva window with a
// real PTY shell (go-pty), the cvt terminal emulator and a self-drawn Canvas
// grid. It is independent from cmd/kart (ticket 01's shell).
package main

import (
	"log"
	"os"
	"runtime"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"github.com/kali20177/kart/native/internal/proto"
)

func main() {
	runtime.LockOSThread()

	model, err := proto.New(proto.OptionsFromEnv())
	if err != nil {
		log.Printf("proto-terminal: %v", err)
		os.Exit(1)
	}
	defer func() { _ = model.Close() }()

	var canvas gfx.Canvas
	if err := vivaapp.RunCanvas(proto.NewConfig(model), &canvas); err != nil {
		log.Printf("proto-terminal: %v", err)
		os.Exit(1)
	}
}
