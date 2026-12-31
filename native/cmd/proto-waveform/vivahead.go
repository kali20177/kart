//go:build vivahead

package main

// Importing headless/auto makes VIVA_HEADLESS non-empty take over the window
// runner with the line protocol. It lives behind the vivahead build tag only:
// release builds built by `go tool viva build` must never contain it.
import _ "github.com/vivaui/viva/headless/auto"
