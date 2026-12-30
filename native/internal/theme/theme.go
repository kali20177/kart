// Package theme holds KART's built-in theme tokens. It is plain data: nothing
// here imports Viva or draws. The adapter from these tokens to Viva's gfx.Theme
// lives in internal/ui so the colour table can be tested and reused (terminal
// palette, waveform, exports) without a window.
package theme

// Terminal is the 16-colour ANSI palette plus the viewport colours KART's
// terminal will consume once the terminal view exists (P0).
type Terminal struct {
	Background, Foreground, Cursor, CursorAccent, Selection string

	Black, Red, Green, Yellow, Blue, Magenta, Cyan, White         string
	BrightBlack, BrightRed, BrightGreen, BrightYellow, BrightBlue string
	BrightMagenta, BrightCyan, BrightWhite                        string
}

// Definition is one built-in KART theme. Hex strings are #rrggbb; Radius is the
// control corner radius in logical pixels (0 for the square themes).
type Definition struct {
	ID              string
	Name            string
	Dark            bool
	Background      string
	Panel           string
	Elevated        string
	Border          string
	Foreground      string
	MutedForeground string
	Accent          string
	AccentAlt       string
	Success         string
	Warning         string
	Danger          string
	Radius          float32
	Terminal        Terminal
}

// builtins mirrors the five KART themes of the Electron/Vue application
// (src/themes/builtin). IDs are kept identical so a theme choice means the same
// thing across the rewrite; colour values are copied from those files.
var builtins = []Definition{
	{
		ID: "glass-industrial-dark", Name: "Glass Industrial 暗色", Dark: true,
		Background: "#0d1117", Panel: "#161b22", Elevated: "#1c2333", Border: "#21262d",
		Foreground: "#e6edf3", MutedForeground: "#8b949e",
		Accent: "#58a6ff", AccentAlt: "#22d3ee",
		Success: "#50c878", Warning: "#f0a850", Danger: "#ec5b5b",
		Radius: 6,
		Terminal: Terminal{
			Background: "#161b22", Foreground: "#e6edf3", Cursor: "#58a6ff", CursorAccent: "#0d1117",
			Selection: "rgba(88,166,255,0.30)",
			Black:     "#484f58", Red: "#ff7b72", Green: "#3fb950", Yellow: "#d29922",
			Blue: "#58a6ff", Magenta: "#bc8cff", Cyan: "#39c5cf", White: "#b1bac4",
			BrightBlack: "#6e7681", BrightRed: "#ffa198", BrightGreen: "#56d364", BrightYellow: "#e3b341",
			BrightBlue: "#79c0ff", BrightMagenta: "#d2a8ff", BrightCyan: "#56d4dd", BrightWhite: "#f0f6fc",
		},
	},
	{
		ID: "glass-industrial-light", Name: "Glass Industrial 亮色", Dark: false,
		Background: "#f4f6fa", Panel: "#ffffff", Elevated: "#eef2f8", Border: "#d8dee6",
		Foreground: "#0f172a", MutedForeground: "#64748b",
		Accent: "#2563eb", AccentAlt: "#0891b2",
		Success: "#16a34a", Warning: "#d97706", Danger: "#dc2626",
		Radius: 6,
		Terminal: Terminal{
			Background: "#ffffff", Foreground: "#0f172a", Cursor: "#2563eb", CursorAccent: "#ffffff",
			Selection: "rgba(37,99,235,0.22)",
			Black:     "#24292f", Red: "#cf222e", Green: "#116329", Yellow: "#9a6700",
			Blue: "#0969da", Magenta: "#8250df", Cyan: "#1b7c83", White: "#6e7781",
			BrightBlack: "#57606a", BrightRed: "#a40e26", BrightGreen: "#1a7f37", BrightYellow: "#bf8700",
			BrightBlue: "#218bff", BrightMagenta: "#a475f9", BrightCyan: "#3192aa", BrightWhite: "#8c959f",
		},
	},
	{
		ID: "mondrian", Name: "Mondrian 构成", Dark: false,
		Background: "#F7F5F0", Panel: "#FFFFFF", Elevated: "#F3F0E8", Border: "#0F0F0F",
		Foreground: "#0F0F0F", MutedForeground: "#6B675F",
		Accent: "#225095", AccentAlt: "#2E63B4",
		Success: "#225095", Warning: "#9A6700", Danger: "#DD0100",
		Radius: 0,
		Terminal: Terminal{
			Background: "#FFFFFF", Foreground: "#0F0F0F", Cursor: "#DD0100", CursorAccent: "#FFFFFF",
			Selection: "rgba(34,80,149,0.22)",
			Black:     "#0F0F0F", Red: "#DD0100", Green: "#116329", Yellow: "#9A6700",
			Blue: "#225095", Magenta: "#8250DF", Cyan: "#1B7C83", White: "#6E7781",
			BrightBlack: "#57606A", BrightRed: "#B00000", BrightGreen: "#1A7F37", BrightYellow: "#B58200",
			BrightBlue: "#2E63B4", BrightMagenta: "#A475F9", BrightCyan: "#3192AA", BrightWhite: "#8C959F",
		},
	},
	{
		ID: "oled-hud", Name: "OLED HUD", Dark: true,
		Background: "#050508", Panel: "#0A0A0F", Elevated: "#12121A", Border: "#1E1E2E",
		Foreground: "#E0E0E8", MutedForeground: "#7A8A9A",
		Accent: "#00E676", AccentAlt: "#00D4FF",
		Success: "#00E676", Warning: "#FFB000", Danger: "#FF3366",
		Radius: 2,
		Terminal: Terminal{
			Background: "#0A0A0F", Foreground: "#E0E0E8", Cursor: "#00E676", CursorAccent: "#050508",
			Selection: "rgba(0,230,118,0.28)",
			Black:     "#1E1E2E", Red: "#FF3366", Green: "#00E676", Yellow: "#FFB000",
			Blue: "#3D7BFF", Magenta: "#B388FF", Cyan: "#00D4FF", White: "#9AA5B8",
			BrightBlack: "#5A6A7A", BrightRed: "#FF6690", BrightGreen: "#66FFA6", BrightYellow: "#FFC94D",
			BrightBlue: "#7DA2FF", BrightMagenta: "#D0B3FF", BrightCyan: "#66E3FF", BrightWhite: "#F0F0F8",
		},
	},
	{
		ID: "retro-console", Name: "Retro Console 像素", Dark: true,
		Background: "#0D1024", Panel: "#141837", Elevated: "#1B2145", Border: "#2E3A66",
		Foreground: "#E8F0FF", MutedForeground: "#8899C8",
		Accent: "#00E5FF", AccentAlt: "#3DFF8F",
		Success: "#3DFF8F", Warning: "#FFB627", Danger: "#FF4D6D",
		Radius: 0,
		Terminal: Terminal{
			Background: "#141837", Foreground: "#E8F0FF", Cursor: "#3DFF8F", CursorAccent: "#0D1024",
			Selection: "rgba(0,229,255,0.30)",
			Black:     "#2E3A66", Red: "#FF4D6D", Green: "#3DFF8F", Yellow: "#FFB627",
			Blue: "#5A7BFF", Magenta: "#FF6EC7", Cyan: "#00E5FF", White: "#A9B7E0",
			BrightBlack: "#55629E", BrightRed: "#FF8CA3", BrightGreen: "#8CFFBD", BrightYellow: "#FFD466",
			BrightBlue: "#93AEFF", BrightMagenta: "#FFA6DE", BrightCyan: "#7DEFFF", BrightWhite: "#EDF2FF",
		},
	},
}

// All returns a copy of the built-in themes in cycle order (the order the
// shell's "切换主题" button follows).
func All() []Definition {
	return append([]Definition(nil), builtins...)
}

// ByID looks up a built-in theme by its stable ID.
func ByID(id string) (Definition, bool) {
	for _, definition := range builtins {
		if definition.ID == id {
			return definition, true
		}
	}
	return Definition{}, false
}

// Next returns the built-in theme after the one with the given ID, wrapping
// around. An unknown ID starts the cycle at the first theme.
func Next(id string) Definition {
	for index, definition := range builtins {
		if definition.ID == id {
			return builtins[(index+1)%len(builtins)]
		}
	}
	return builtins[0]
}
