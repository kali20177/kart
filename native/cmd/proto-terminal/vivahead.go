//go:build vivahead

package main

// Importing headless/auto makes VIVA_HEADLESS non-empty take over the window
// runner with the line protocol. It is compiled only with -tags vivahead, so
// the release binary never contains the scripting entry point.
import _ "github.com/vivaui/viva/headless/auto"
