package terminal

import (
	"fmt"
	"strconv"

	"github.com/kali20177/kart/native/internal/theme"
)

// DefaultScrollback is the KART default scrollback limit (spec: 5000 lines).
const DefaultScrollback = 5000

// Palette carries the resolved viewport and 16 ANSI colors. It mirrors
// theme.Terminal with 0xRRGGBB values so the kernel stays independent of Viva.
type Palette struct {
	Foreground uint32
	Background uint32
	Indexed    [16]uint32
}

// DefaultPalette is a neutral dark terminal palette used when none is given.
func DefaultPalette() Palette {
	p := Palette{Foreground: 0xe6edf3, Background: 0x111318}
	p.Indexed = [16]uint32{
		0x484f58, 0xff7b72, 0x3fb950, 0xd29922, 0x58a6ff, 0xbc8cff, 0x39c5cf, 0xb1bac4,
		0x6e7681, 0xffa198, 0x56d364, 0xe3b341, 0x79c0ff, 0xd2a8ff, 0x56d4dd, 0xf0f6fc,
	}
	return p
}

func (p Palette) normalized() Palette {
	if p == (Palette{}) {
		return DefaultPalette()
	}
	return p
}

// PaletteFromTheme converts the KART theme's terminal token set into a
// resolved Palette. It panics on malformed built-in theme values (they are
// compile-time data covered by theme tests).
func PaletteFromTheme(t theme.Terminal) Palette {
	p := Palette{
		Foreground: mustHex(t.Foreground),
		Background: mustHex(t.Background),
	}
	values := [16]string{
		t.Black, t.Red, t.Green, t.Yellow, t.Blue, t.Magenta, t.Cyan, t.White,
		t.BrightBlack, t.BrightRed, t.BrightGreen, t.BrightYellow, t.BrightBlue, t.BrightMagenta, t.BrightCyan, t.BrightWhite,
	}
	for i, value := range values {
		p.Indexed[i] = mustHex(value)
	}
	return p
}

// ParseHex parses "#rrggbb" into 0xRRGGBB.
func ParseHex(value string) (uint32, error) {
	if len(value) != 7 || value[0] != '#' {
		return 0, fmt.Errorf("terminal: colour %q is not #rrggbb", value)
	}
	parsed, err := strconv.ParseUint(value[1:], 16, 32)
	if err != nil {
		return 0, fmt.Errorf("terminal: colour %q: %w", value, err)
	}
	return uint32(parsed), nil
}

// MustHex is ParseHex for compile-time theme data; it panics on malformed
// values (covered by the theme package tests).
func MustHex(value string) uint32 {
	parsed, err := ParseHex(value)
	if err != nil {
		panic(err)
	}
	return parsed
}

func mustHex(value string) uint32 { return MustHex(value) }
