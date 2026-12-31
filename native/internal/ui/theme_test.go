package ui_test

import (
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"

	"github.com/kali20177/kart/native/internal/theme"
	"github.com/kali20177/kart/native/internal/ui"
)

func channel(value uint8) float32 { return float32(value) / 255 }

func sameColour(got gfx.Color, hex string) bool {
	want := []uint8{}
	for index := 1; index < 7; index += 2 {
		value := uint8(0)
		for _, digit := range hex[index : index+2] {
			value <<= 4
			switch {
			case digit >= '0' && digit <= '9':
				value |= uint8(digit - '0')
			case digit >= 'a' && digit <= 'f':
				value |= uint8(digit-'a') + 10
			case digit >= 'A' && digit <= 'F':
				value |= uint8(digit-'A') + 10
			}
		}
		want = append(want, value)
	}
	return math.Abs(float64(got.Red-channel(want[0]))) < 0.002 &&
		math.Abs(float64(got.Green-channel(want[1]))) < 0.002 &&
		math.Abs(float64(got.Blue-channel(want[2]))) < 0.002
}

func luminance(color gfx.Color) float64 {
	lin := func(value float32) float64 {
		if value <= 0.03928 {
			return float64(value) / 12.92
		}
		return math.Pow((float64(value)+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(color.Red) + 0.7152*lin(color.Green) + 0.0722*lin(color.Blue)
}

func contrast(a, b gfx.Color) float64 {
	high, low := luminance(a), luminance(b)
	if high < low {
		high, low = low, high
	}
	return (high + 0.05) / (low + 0.05)
}

func TestVivaThemeMapsBuiltInTokens(t *testing.T) {
	backgrounds := map[[3]uint8]string{}
	for _, definition := range theme.All() {
		mapped := ui.VivaTheme(definition)
		if !sameColour(mapped.Background, definition.Background) {
			t.Errorf("%s: Background not mapped from %s", definition.ID, definition.Background)
		}
		if !sameColour(mapped.Foreground, definition.Foreground) {
			t.Errorf("%s: Foreground not mapped from %s", definition.ID, definition.Foreground)
		}
		if !sameColour(mapped.Card, definition.Panel) {
			t.Errorf("%s: Card not mapped from Panel %s", definition.ID, definition.Panel)
		}
		if !sameColour(mapped.Primary, definition.Accent) {
			t.Errorf("%s: Primary not mapped from Accent %s", definition.ID, definition.Accent)
		}
		if !sameColour(mapped.Success, definition.Success) ||
			!sameColour(mapped.Warning, definition.Warning) ||
			!sameColour(mapped.Danger, definition.Danger) {
			t.Errorf("%s: status colours not mapped", definition.ID)
		}
		if mapped.Metrics.RadiusControl != definition.Radius {
			t.Errorf("%s: RadiusControl = %v, want %v", definition.ID, mapped.Metrics.RadiusControl, definition.Radius)
		}
		if definition.Radius == 0 && mapped.Metrics.RadiusSurface != 0 {
			t.Errorf("%s: square theme got a rounded surface radius %v", definition.ID, mapped.Metrics.RadiusSurface)
		}
		key := [3]uint8{
			uint8(math.Round(float64(mapped.Background.Red) * 255)),
			uint8(math.Round(float64(mapped.Background.Green) * 255)),
			uint8(math.Round(float64(mapped.Background.Blue) * 255)),
		}
		if other, dup := backgrounds[key]; dup {
			t.Errorf("%s and %s map to the same background %v", definition.ID, other, key)
		}
		backgrounds[key] = definition.ID
	}
}

func TestVivaThemeForegroundsOnAccentsAreReadable(t *testing.T) {
	for _, definition := range theme.All() {
		mapped := ui.VivaTheme(definition)
		if got := contrast(mapped.Primary, mapped.PrimaryForeground); got < 4.5 {
			t.Errorf("%s: primary text contrast %.2f < 4.5", definition.ID, got)
		}
		if got := contrast(mapped.Danger, mapped.DangerForeground); got < 4.5 {
			t.Errorf("%s: danger text contrast %.2f < 4.5", definition.ID, got)
		}
	}
}

func TestVivaThemeKeepsVDarkAndLightBaseMetrics(t *testing.T) {
	for _, definition := range theme.All() {
		mapped := ui.VivaTheme(definition)
		base := gfx.LightTheme()
		if definition.Dark {
			base = gfx.DarkTheme()
		}
		if mapped.Metrics.ControlHeight != base.Metrics.ControlHeight ||
			mapped.Metrics.FontSizeM != base.Metrics.FontSizeM ||
			mapped.Metrics.PadSurface != base.Metrics.PadSurface {
			t.Errorf("%s: non-colour metrics drifted from the Viva base theme", definition.ID)
		}
		if mapped.Transition != base.Transition {
			t.Errorf("%s: transition motion drifted from the Viva base theme", definition.ID)
		}
	}
}
