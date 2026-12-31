// Command kart is the KART native desktop application entry point.
package main

import (
	"log"
	"os"
	"runtime"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	kartapp "github.com/kali20177/kart/native/internal/app"
	kartui "github.com/kali20177/kart/native/internal/ui"
)

func main() {
	// macOS window backends need the main goroutine on the main thread.
	runtime.LockOSThread()

	shell := kartui.NewShell()
	defer shell.Close()

	var canvas gfx.Canvas
	if err := vivaapp.RunCanvas(kartapp.NewConfig(shell), &canvas); err != nil {
		log.Printf("kart: %v", err)
		os.Exit(1)
	}
}
