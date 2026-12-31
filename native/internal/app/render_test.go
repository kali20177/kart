//go:build vivahead

package app_test

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"

	kartapp "github.com/kali20177/kart/native/internal/app"
	kartui "github.com/kali20177/kart/native/internal/ui"
)

// openOffscreen opens the same page as openShell at a chosen render scale. On
// macOS the offscreen renderer exists only in a vivahead build, hence the file
// build tag.
func openOffscreen(t *testing.T, scale int) (*kartui.Shell, *headless.Session) {
	t.Helper()
	shell := kartui.NewShell()
	session, err := headless.Open(kartapp.NewConfig(shell), nil, headless.Options{Scale: float64(scale)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		session.Close()
		shell.Close()
		vivaapp.SetInterfaceFontFamily("")
	})
	return shell, session
}

// artifactPath returns where a verification screenshot belongs. Scripts set
// KART_ARTIFACT_DIR (native/build/verification, git-ignored) so the evidence
// survives the test run; a plain `go test` keeps it in the test's temp dir.
func artifactPath(t *testing.T, name string) string {
	t.Helper()
	dir := os.Getenv("KART_ARTIFACT_DIR")
	if dir == "" {
		dir = t.TempDir()
	} else if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, name)
}

func rgbAt(img *image.RGBA, x, y int) (int, int, int) {
	r, g, b, _ := img.At(x, y).RGBA()
	return int(r >> 8), int(g >> 8), int(b >> 8)
}

func within(t *testing.T, what string, gotR, gotG, gotB, wantR, wantG, wantB int) {
	t.Helper()
	delta := func(a, b int) int {
		if a > b {
			return a - b
		}
		return b - a
	}
	if delta(gotR, wantR) > 2 || delta(gotG, wantG) > 2 || delta(gotB, wantB) > 2 {
		t.Fatalf("%s = (%d,%d,%d), want (%d,%d,%d) ±2", what, gotR, gotG, gotB, wantR, wantG, wantB)
	}
}

func TestThemeSwitchRepaintsTheRenderedBackground(t *testing.T) {
	shell, session := openOffscreen(t, 1)

	// Expected sRGB backgrounds are the tokens in internal/theme: a switched
	// theme has to reach the pixels, not only the model.
	want := []struct {
		name    string
		r, g, b int
		file    string
	}{
		{"Glass Industrial 暗色", 13, 17, 23, "theme-0-glass-industrial-dark.png"},
		{"Glass Industrial 亮色", 244, 246, 250, "theme-1-glass-industrial-light.png"},
		{"Mondrian 构成", 247, 245, 240, "theme-2-mondrian.png"},
		{"OLED HUD", 5, 5, 8, "theme-3-oled-hud.png"},
		{"Retro Console 像素", 13, 16, 36, "theme-4-retro-console.png"},
	}
	for step, expected := range want {
		if step > 0 {
			if err := session.ClickLabel("切换主题"); err != nil {
				t.Fatal(err)
			}
			if err := session.Frame(); err != nil {
				t.Fatal(err)
			}
		}
		if !session.HasText("主题：" + expected.name) {
			t.Fatalf("step %d: theme name %q not painted; texts=%v", step, expected.name, session.Texts())
		}
		img, err := session.Image()
		if err != nil {
			t.Fatal(err)
		}
		if got := img.Bounds().Size(); got.X != kartapp.WindowWidth || got.Y != kartapp.WindowHeight {
			t.Fatalf("step %d: offscreen image is %v, want %dx%d at scale 1", step, got, kartapp.WindowWidth, kartapp.WindowHeight)
		}
		r, g, b := rgbAt(img, 4, 4)
		within(t, "step "+expected.name+" background", r, g, b, expected.r, expected.g, expected.b)
		if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
			t.Fatalf("step %d: layout problems in theme %s: %+v", step, expected.name, problems)
		}
		if err := session.Screenshot(artifactPath(t, expected.file)); err != nil {
			t.Fatal(err)
		}
	}
	// One more click walks off the last theme and back to the first.
	if err := session.ClickLabel("切换主题"); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if shell.ThemeID() != "glass-industrial-dark" || !session.HasText("主题：Glass Industrial 暗色") {
		t.Fatalf("theme cycle did not wrap back to the first theme: %q", shell.ThemeID())
	}
}

func TestFontSwitchChangesRenderedPixels(t *testing.T) {
	shell, session := openOffscreen(t, 1)
	choices := shell.FontChoices()
	if len(choices) < 2 {
		t.Skip("this platform reports no switchable interface fonts")
	}

	// Put Latin, digits and CJK into the field and the sample line so the
	// interface-font change has glyphs to redraw in every script.
	if err := session.ClickLabel("输入消息"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("Hamburgefonstiv 0123456789 中文 日本語"); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	before, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Screenshot(artifactPath(t, "font-0-system-default.png")); err != nil {
		t.Fatal(err)
	}

	if err := session.ClickLabel("切换字体"); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := shell.FontFamily(); got != choices[1] {
		t.Fatalf("FontFamily = %q, want %q", got, choices[1])
	}
	if !session.HasText("字体：" + choices[1]) {
		t.Fatalf("font label for %q not painted; texts=%v", choices[1], session.Texts())
	}
	after, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Screenshot(artifactPath(t, "font-1-family.png")); err != nil {
		t.Fatal(err)
	}

	// Counting differing pixels proves the new family was shaped and drawn
	// again; the model/label checks alone would not show a visual change.
	changed, differing := 0, 0
	for y := 0; y < before.Bounds().Dy(); y++ {
		for x := 0; x < before.Bounds().Dx(); x++ {
			r1, g1, b1 := rgbAt(before, x, y)
			r2, g2, b2 := rgbAt(after, x, y)
			if r1 != r2 || g1 != g2 || b1 != b2 {
				changed++
			}
			differing++
		}
	}
	if changed < 200 {
		t.Fatalf("font switch changed only %d of %d pixels; the new family was not visibly redrawn", changed, differing)
	}
	t.Logf("font switch %q -> %q changed %d pixels", "system default", choices[1], changed)

	// Every theme still lays out cleanly while the chosen font is active.
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems with font %q: %+v", choices[1], problems)
	}
}
