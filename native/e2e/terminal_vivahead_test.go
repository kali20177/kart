package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// buildTerminalHeadless builds cmd/proto-terminal with the vivahead tag. On
// macOS shot/record need that tag (offscreen renderer build constraint).
func buildTerminalHeadless(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("e2e builds the vivahead binary")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("go tool not on PATH: %v", err)
	}
	output := filepath.Join(t.TempDir(), "proto-terminal-vivahead")
	if runtime.GOOS == "windows" {
		output += ".exe"
	}
	build := exec.Command(goTool, "build", "-tags", "vivahead", "-o", output, "./cmd/proto-terminal")
	build.Dir = moduleRoot(t)
	if combined, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build -tags vivahead ./cmd/proto-terminal failed: %v\n%s", err, combined)
	}
	return output
}

// TestVivaheadTerminalPrototype drives cmd/proto-terminal through a real PTY
// shell: colored output, wide Chinese, vim and nano alt-screen enter/exit with
// main-screen restore, OSC title, IME compose/keys not leaking to the PTY, and
// PNG screenshots at scale 1. The PTY bytes for the IME section are recorded by
// the child (stty raw -echo; cat > ime-raw.txt) and checked after the process
// exits.
func TestVivaheadTerminalPrototype(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix PTY vivahead script; Windows PowerShell/ConPTY is uncertified")
	}
	for _, bin := range []string{"vim", "nano", "/bin/sh"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s not installed: %v", bin, err)
		}
	}
	binary := buildTerminalHeadless(t)
	artifacts := artifactDir(t)
	script := protocolScript(t, "terminal.txt", artifacts)
	extraEnv := []string{
		"VIVA_HEADLESS_SCALE=1",
		"KART_PROTO_SHELL=/bin/sh",
		"KART_PROTO_ARGS=-i",
	}
	lines := runProtocol(t, binary, extraEnv, script)
	requireNoProtocolErrors(t, lines)

	if len(lines) == 0 || lines[0] != "ok ready 900x640 scale=1" {
		t.Fatalf("first reply = %q, want ok ready 900x640 scale=1", firstLine(lines))
	}
	findLine(t, lines, "role=terminal", `label="终端"`, "state=focused,focusable")
	findLine(t, lines, "label=\"复制选中\"")
	findLine(t, lines, "label=\"复制全部\"")
	findLine(t, lines, "label=\"粘贴\"")
	findLine(t, lines, "label=\"回到底部\"")

	// layout checks (initial, after IME) must both report zero problems.
	layoutChecks := 0
	for _, line := range lines {
		if strings.HasSuffix(line, "problems") {
			layoutChecks++
			if line != "ok 0 problems" {
				t.Fatalf("layout reported problems: %q", line)
			}
		}
	}
	if layoutChecks < 2 {
		t.Fatalf("expected at least 2 layout checks, got %d", layoutChecks)
	}

	// IME editor state: marked preedit visible, then still marked after keys
	// that belong to the input method, then empty after commits.
	findLine(t, lines, `ok value="nihao"`)
	findLine(t, lines, `ok value="にほん"`)
	// A composition dropped by losing keyboard focus is gone from the editor
	// state, and the next composition commits only its own text.
	findLine(t, lines, `ok value="ceshi" selection=5,5`)
	findLine(t, lines, `ok value="" selection=0,0`)
	findLine(t, lines, `"alt-screen · `)
	findLine(t, lines, `"主屏 · `)
	findLine(t, lines, `标题：KART 标题`)
	findLine(t, lines, `"AFTER-VIM-E2E"`)
	findLine(t, lines, `"KART-VIM-中文"`)

	// The PTY raw recorder received only committed text: no preedit, no
	// composition keys (backspace/left/enter) as bytes.
	rawPath := filepath.Join(artifacts, "ime-raw.txt")
	raw, err := os.ReadFile(rawPath)
	if err != nil {
		t.Fatalf("read %s: %v", rawPath, err)
	}
	if string(raw) != "你好日本語你好" {
		t.Fatalf("PTY received %q, want only committed 你好日本語你好", string(raw))
	}

	// Screenshots are real PNGs at scale 1 (900x640): colored output, vim,
	// vim insert, after-vim shell, nano, IME preedit.
	for _, name := range []string{
		"vivahead-terminal-color.png",
		"vivahead-terminal-vim.png",
		"vivahead-terminal-vim-insert.png",
		"vivahead-terminal-after-vim.png",
		"vivahead-terminal-nano.png",
		"vivahead-terminal-ime-compose.png",
	} {
		checkPNG(t, filepath.Join(artifacts, name), 900, 640)
	}
}

func firstLine(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}
