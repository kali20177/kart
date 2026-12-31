package ui

import (
	"fmt"
	"math"
	"strconv"

	"github.com/vivaui/viva/gfx"

	"github.com/kali20177/kart/native/internal/theme"
)

// VivaTheme adapts a KART theme definition to the gfx.Theme a Viva page paints
// with. Viva ships only its own light/dark/blue themes; the five KART palettes
// are application data (internal/theme) mapped onto the semantic tokens here.
func VivaTheme(def theme.Definition) gfx.Theme {
	base := gfx.LightTheme()
	if def.Dark {
		base = gfx.DarkTheme()
	}
	foreground := mustHex(def.Foreground)
	accent := mustHex(def.Accent)
	accentAlt := mustHex(def.AccentAlt)
	success := mustHex(def.Success)
	warning := mustHex(def.Warning)
	danger := mustHex(def.Danger)

	base.Background = mustHex(def.Background)
	base.Foreground = foreground
	base.Card = mustHex(def.Panel)
	base.CardForeground = foreground
	base.CardElevated = mustHex(def.Elevated)
	base.Popover = mustHex(def.Panel)
	base.PopoverForeground = foreground
	base.Muted = mustHex(def.Elevated)
	base.MutedForeground = mustHex(def.MutedForeground)
	base.Border = mustHex(def.Border)
	base.Hover = mustHex(def.Elevated)
	base.Input = mustHex(def.Elevated)
	base.Primary = accent
	base.PrimaryForeground = readableOn(accent)
	base.Selection = gfx.Color{Red: accent.Red, Green: accent.Green, Blue: accent.Blue, Alpha: 0.30}
	base.SelectionForeground = foreground
	base.Secondary = mustHex(def.Elevated)
	base.SecondaryForeground = foreground
	base.Accent = accentAlt
	base.AccentForeground = readableOn(accentAlt)
	base.Ring = accent
	base.Success = success
	base.Danger = danger
	base.DangerForeground = readableOn(danger)
	base.Warning = warning
	base.Info = accentAlt
	base.Chart = [5]gfx.Color{accent, accentAlt, success, warning, danger}
	base.Metrics.RadiusControl = def.Radius
	if def.Radius == 0 {
		base.Metrics.RadiusSurface = 0
	} else {
		base.Metrics.RadiusSurface = def.Radius + 4
	}
	return base
}

// readableOn picks a near-black or near-white foreground for text drawn on the
// given opaque background, using the WCAG relative-luminance crossover so the
// brighter of the two candidate contrasts wins.
func readableOn(background gfx.Color) gfx.Color {
	if relativeLuminance(background) > 0.179 {
		return gfx.RGB(11, 13, 18)
	}
	return gfx.RGB(255, 255, 255)
}

func relativeLuminance(color gfx.Color) float64 {
	channel := func(value float32) float64 {
		if value <= 0.03928 {
			return float64(value) / 12.92
		}
		return math.Pow((float64(value)+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(color.Red) + 0.7152*channel(color.Green) + 0.0722*channel(color.Blue)
}

func mustHex(value string) gfx.Color {
	if len(value) != 7 || value[0] != '#' {
		panic(fmt.Sprintf("ui: colour %q is not #rrggbb", value))
	}
	channel := func(at int) float32 {
		parsed, err := strconv.ParseUint(value[at:at+2], 16, 8)
		if err != nil {
			panic(fmt.Sprintf("ui: colour %q is not #rrggbb", value))
		}
		return float32(parsed) / 255
	}
	return gfx.Color{Red: channel(1), Green: channel(3), Blue: channel(5), Alpha: 1}
}
