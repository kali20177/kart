package theme_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/kali20177/kart/native/internal/theme"
)

var hexColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func TestBuiltInThemesKeepTheLegacyIDsAndCycleOrder(t *testing.T) {
	want := []struct {
		id   string
		name string
		dark bool
	}{
		{"glass-industrial-dark", "Glass Industrial 暗色", true},
		{"glass-industrial-light", "Glass Industrial 亮色", false},
		{"mondrian", "Mondrian 构成", false},
		{"oled-hud", "OLED HUD", true},
		{"retro-console", "Retro Console 像素", true},
	}
	got := theme.All()
	if len(got) != len(want) {
		t.Fatalf("All() returned %d themes, want %d", len(got), len(want))
	}
	for index, expected := range want {
		if got[index].ID != expected.id || got[index].Name != expected.name || got[index].Dark != expected.dark {
			t.Fatalf("theme %d = %s/%q dark=%v, want %s/%q dark=%v",
				index, got[index].ID, got[index].Name, got[index].Dark, expected.id, expected.name, expected.dark)
		}
	}
}

func TestBuiltInThemeTokensAreComplete(t *testing.T) {
	for _, definition := range theme.All() {
		named := map[string]string{
			"Background": definition.Background, "Panel": definition.Panel, "Elevated": definition.Elevated,
			"Border": definition.Border, "Foreground": definition.Foreground,
			"MutedForeground": definition.MutedForeground, "Accent": definition.Accent,
			"AccentAlt": definition.AccentAlt, "Success": definition.Success,
			"Warning": definition.Warning, "Danger": definition.Danger,
		}
		for field, value := range named {
			if !hexColour.MatchString(value) {
				t.Errorf("%s: %s = %q, want #rrggbb", definition.ID, field, value)
			}
		}
		if definition.Radius < 0 {
			t.Errorf("%s: Radius = %v, must not be negative", definition.ID, definition.Radius)
		}

		terminal := map[string]string{
			"Background": terminalPalette(definition)[0], "Foreground": terminalPalette(definition)[1],
			"Cursor": terminalPalette(definition)[2], "CursorAccent": terminalPalette(definition)[3],
			"Black": terminalPalette(definition)[4], "Red": terminalPalette(definition)[5],
			"Green": terminalPalette(definition)[6], "Yellow": terminalPalette(definition)[7],
			"Blue": terminalPalette(definition)[8], "Magenta": terminalPalette(definition)[9],
			"Cyan": terminalPalette(definition)[10], "White": terminalPalette(definition)[11],
			"BrightBlack": terminalPalette(definition)[12], "BrightRed": terminalPalette(definition)[13],
			"BrightGreen": terminalPalette(definition)[14], "BrightYellow": terminalPalette(definition)[15],
			"BrightBlue": terminalPalette(definition)[16], "BrightMagenta": terminalPalette(definition)[17],
			"BrightCyan": terminalPalette(definition)[18], "BrightWhite": terminalPalette(definition)[19],
		}
		for field, value := range terminal {
			if !hexColour.MatchString(value) {
				t.Errorf("%s: terminal %s = %q, want #rrggbb", definition.ID, field, value)
			}
		}
		if !strings.HasPrefix(definition.Terminal.Selection, "rgba(") {
			t.Errorf("%s: terminal Selection = %q, want rgba(...)", definition.ID, definition.Terminal.Selection)
		}
	}
}

func terminalPalette(definition theme.Definition) [20]string {
	t := definition.Terminal
	return [20]string{
		t.Background, t.Foreground, t.Cursor, t.CursorAccent,
		t.Black, t.Red, t.Green, t.Yellow, t.Blue, t.Magenta, t.Cyan, t.White,
		t.BrightBlack, t.BrightRed, t.BrightGreen, t.BrightYellow,
		t.BrightBlue, t.BrightMagenta, t.BrightCyan, t.BrightWhite,
	}
}

func TestBuiltInThemeGoldTokens(t *testing.T) {
	// Gold values copied from src/themes/builtin/*.ts in the Electron/Vue
	// application at the integration base commit.
	gold := []struct {
		id                                                       string
		background, foreground, accent, success, warning, danger string
	}{
		{"glass-industrial-dark", "#0d1117", "#e6edf3", "#58a6ff", "#50c878", "#f0a850", "#ec5b5b"},
		{"glass-industrial-light", "#f4f6fa", "#0f172a", "#2563eb", "#16a34a", "#d97706", "#dc2626"},
		{"mondrian", "#F7F5F0", "#0F0F0F", "#225095", "#225095", "#9A6700", "#DD0100"},
		{"oled-hud", "#050508", "#E0E0E8", "#00E676", "#00E676", "#FFB000", "#FF3366"},
		{"retro-console", "#0D1024", "#E8F0FF", "#00E5FF", "#3DFF8F", "#FFB627", "#FF4D6D"},
	}
	for _, expected := range gold {
		definition, ok := theme.ByID(expected.id)
		if !ok {
			t.Fatalf("ByID(%q) not found", expected.id)
		}
		if definition.Background != expected.background || definition.Foreground != expected.foreground ||
			definition.Accent != expected.accent || definition.Success != expected.success ||
			definition.Warning != expected.warning || definition.Danger != expected.danger {
			t.Errorf("%s gold tokens drifted: %+v", expected.id, definition)
		}
		if _, ok := theme.ByID("no-such-theme"); ok {
			t.Error("ByID accepted an unknown id")
		}
	}
}

func TestNextCyclesThroughEveryThemeAndWraps(t *testing.T) {
	all := theme.All()
	for index, definition := range all {
		next := theme.Next(definition.ID)
		if want := all[(index+1)%len(all)].ID; next.ID != want {
			t.Fatalf("Next(%q) = %q, want %q", definition.ID, next.ID, want)
		}
	}
	if got := theme.Next("unknown").ID; got != all[0].ID {
		t.Fatalf("Next(unknown) = %q, want the first theme %q", got, all[0].ID)
	}
}

func TestAllReturnsAnIndependentCopy(t *testing.T) {
	first := theme.All()
	first[0].Name = "mutated"
	first[0].Terminal.Red = "#000000"
	if second := theme.All(); second[0].Name == "mutated" || second[0].Terminal.Red == "#000000" {
		t.Fatal("All() exposes the package's built-in slice")
	}
}
