// Package e2e drives the built kart binary through Viva's vivahead line
// protocol. It complements the in-process headless tests in internal/app: the
// protocol test proves the shipped cmd/kart can be scripted from stdin with
// VIVA_HEADLESS=1 and a -tags vivahead build, and that screenshots written by
// the binary are real, non-blank PNGs of the expected size.
package e2e

import (
	"bytes"
	"context"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func moduleRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate e2e test file")
	}
	return filepath.Dir(filepath.Dir(file))
}

// buildHeadless builds cmd/kart with the vivahead tag. On macOS the offscreen
// renderer behind shot/record exists only in that build.
func buildHeadless(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("e2e builds the vivahead binary")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("go tool not on PATH: %v", err)
	}
	output := filepath.Join(t.TempDir(), "kart-vivahead")
	if runtime.GOOS == "windows" {
		output += ".exe"
	}
	build := exec.Command(goTool, "build", "-tags", "vivahead", "-o", output, "./cmd/kart")
	build.Dir = moduleRoot(t)
	if combined, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build -tags vivahead ./cmd/kart failed: %v\n%s", err, combined)
	}
	return output
}

func artifactDir(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("KART_ARTIFACT_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	return t.TempDir()
}

// protocolScript reads a committed protocol script and fills @OUT@ with the
// artifact directory. Keeping the scripts in testdata lets people replay the
// same sequence by hand (scripts/verify-headless.sh does exactly that).
func protocolScript(t *testing.T, name, artifacts string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(moduleRoot(t), "testdata", "headless", name))
	if err != nil {
		t.Fatalf("protocol script %s: %v", name, err)
	}
	return strings.ReplaceAll(string(data), "@OUT@", artifacts)
}

// runProtocol feeds script to the vivahead binary as one headless session and
// returns stdout split into lines. VIVA_HEADLESS=1 makes headless/auto take
// over the window runner; HOME points at a throwaway directory so a run never
// reads or writes a real user profile.
func runProtocol(t *testing.T, binary string, extraEnv []string, script string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary)
	command.Env = append(os.Environ(),
		"HOME="+t.TempDir(),
		"VIVA_HEADLESS=1",
	)
	command.Env = append(command.Env, extraEnv...)
	command.Stdin = strings.NewReader(script)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("vivahead session failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	if ctx.Err() != nil {
		t.Fatalf("vivahead session timed out: %v\nstdout:\n%s", ctx.Err(), stdout.String())
	}
	if stderr.Len() > 0 {
		t.Logf("vivahead stderr: %s", strings.TrimSpace(stderr.String()))
	}
	return strings.Split(strings.TrimRight(stdout.String(), "\n"), "\n")
}

func requireNoProtocolErrors(t *testing.T, lines []string) {
	t.Helper()
	for _, line := range lines {
		if strings.HasPrefix(line, "error") {
			t.Fatalf("line protocol reported an error: %q", line)
		}
	}
}

func findLine(t *testing.T, lines []string, contains ...string) string {
	t.Helper()
	for _, line := range lines {
		matches := true
		for _, part := range contains {
			if !strings.Contains(line, part) {
				matches = false
				break
			}
		}
		if matches {
			return line
		}
	}
	t.Fatalf("no line containing %q in:\n%s", contains, strings.Join(lines, "\n"))
	return ""
}

// checkPNG verifies the screenshot is a real PNG with the expected pixel size
// and enough distinct colours not to be a blank frame.
func checkPNG(t *testing.T, path string, width, height int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("screenshot %s: %v", path, err)
	}
	if len(data) < 10_000 {
		t.Fatalf("screenshot %s is only %d bytes; expected a painted window", path, len(data))
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("screenshot %s is not a PNG: %v", path, err)
	}
	if config.Width != width || config.Height != height {
		t.Fatalf("screenshot %s is %dx%d, want %dx%d", path, config.Width, config.Height, width, height)
	}
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("screenshot %s cannot be decoded: %v", path, err)
	}
	colours := map[uint32]struct{}{}
	bounds := picture.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y && len(colours) < 16; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := picture.At(x, y).RGBA()
			colours[uint32(r)<<16|uint32(g)<<8|uint32(b)^uint32(a)] = struct{}{}
		}
	}
	if len(colours) < 4 {
		t.Fatalf("screenshot %s has only %d distinct colours; it looks blank", path, len(colours))
	}
	t.Logf("screenshot %s: %dx%d, %d bytes, >=%d distinct colours", path, width, height, len(data), len(colours))
}

func TestVivaheadLineProtocolFullPath(t *testing.T) {
	binary := buildHeadless(t)
	artifacts := artifactDir(t)

	script := protocolScript(t, "full-protocol.txt", artifacts)

	lines := runProtocol(t, binary, nil, script)
	requireNoProtocolErrors(t, lines)

	if lines[0] != "ok ready 720x560 scale=2" {
		t.Fatalf("first reply = %q, want ok ready 720x560 scale=2", lines[0])
	}
	sizeReply := ""
	for _, line := range lines {
		if line == "ok 720x560 scale=2" {
			sizeReply = line
		}
	}
	if sizeReply == "" {
		t.Fatalf("size reply ok 720x560 scale=2 not found in:\n%s", strings.Join(lines, "\n"))
	}

	// The accessibility tree names the controls the script acts on.
	field := findLine(t, lines, "role=textfield", `label="输入消息"`)
	if !strings.Contains(field, "state=focusable") {
		t.Fatalf("tree line for the text field is not focusable: %q", field)
	}
	button := findLine(t, lines, "role=button", `label="发送"`)
	if !strings.Contains(button, "state=focusable") {
		t.Fatalf("tree line for the send button is not focusable: %q", button)
	}
	findLine(t, lines, "role=textfield", `label="备注"`)
	findLine(t, lines, "role=button", `label="切换主题"`)
	findLine(t, lines, "role=button", `label="切换字体"`)

	// find answers with the control's identity and bounds.
	found := findLine(t, lines, "ok id=", `label="发送"`)
	if !strings.Contains(found, "x=") || !strings.Contains(found, "w=") {
		t.Fatalf("find reply is not a control identity with bounds: %q", found)
	}

	// Texts were painted with the heading, theme, font and send status.
	findLine(t, lines, `"KART"`)
	findLine(t, lines, `"主题：Glass Industrial 暗色"`)
	findLine(t, lines, `"字体：系统默认"`)
	findLine(t, lines, `"已发送 0 次"`)

	// compose + key enter committed the kana as ordinary text; the next
	// compose + type replaced the marked composition with 日本語.
	findLine(t, lines, `ok value="你好世界にほん" selection=7,7`)
	findLine(t, lines, `ok value="你好世界にほん日本語" selection=10,10`)
	findLine(t, lines, `"已发送 1 次：你好世界にほん日本語"`)
	// Clicking 发送 while an input method still owns the composition ("nihao")
	// did not send the raw pinyin: the status stayed at one send, and only the
	// confirmed 你好 was sent once the composition was committed.
	findLine(t, lines, `"已发送 2 次：你好世界にほん日本語你好"`)
	// Losing keyboard focus drops the unconfirmed "nihao": the editor keeps
	// only the committed draft instead of the raw pinyin.
	findLine(t, lines, `ok value="你好世界にほん日本語你好" selection=12,12`)
	findLine(t, lines, "ok id=", `label="发送"`) // focus reply after clicking 发送
	findLine(t, lines, `"主题：Glass Industrial 亮色"`)

	// The last painted font label is a real family, not the default.
	lastFont := ""
	for _, line := range lines {
		if strings.Contains(line, `"字体：`) {
			lastFont = line
		}
	}
	if lastFont == "" || strings.Contains(lastFont, "系统默认") {
		t.Fatalf("clicking 切换字体 did not change the painted font label: %q", lastFont)
	}

	// layout never fails; both checks must find zero suspicious spots.
	layoutChecks := 0
	for _, line := range lines {
		if strings.HasSuffix(line, "problems") {
			layoutChecks++
			if line != "ok 0 problems" {
				t.Fatalf("layout reported %q", line)
			}
		}
	}
	if layoutChecks != 2 {
		t.Fatalf("layout ran %d times, want 2", layoutChecks)
	}

	checkPNG(t, filepath.Join(artifacts, "vivahead-light-dark.png"), 1440, 1120) // window 720x560 at the default scale 2
	checkPNG(t, filepath.Join(artifacts, "vivahead-light-cycle.png"), 1440, 1120)

	if last := lines[len(lines)-1]; last != "ok bye" {
		t.Fatalf("quit reply = %q, want ok bye", last)
	}
}

func TestVivaheadLineProtocolOnCPURasterizer(t *testing.T) {
	binary := buildHeadless(t)
	artifacts := artifactDir(t)
	shot := filepath.Join(artifacts, "vivahead-cpu-raster.png")
	script := protocolScript(t, "cpu-raster.txt", artifacts)

	// VIVA_SOFTWARE_RENDERING=1 forces the CPU raster path both for the
	// window and for the offscreen renderer; VIVA_HEADLESS_SCALE=1 checks the
	// documented scale override (720x560 PNG instead of 1440x1120).
	lines := runProtocol(t, binary, []string{
		"VIVA_SOFTWARE_RENDERING=1",
		"VIVA_HEADLESS_SCALE=1",
	}, script)
	requireNoProtocolErrors(t, lines)

	if lines[0] != "ok ready 720x560 scale=1" {
		t.Fatalf("first reply under CPU raster = %q, want ok ready 720x560 scale=1", lines[0])
	}
	findLine(t, lines, "role=textfield", `label="输入消息"`)
	findLine(t, lines, "role=button", `label="发送"`)
	findLine(t, lines, `"已发送 1 次：CPU 光栅回退"`)
	findLine(t, lines, "ok 0 problems")
	checkPNG(t, shot, 720, 560)
	if last := lines[len(lines)-1]; last != "ok bye" {
		t.Fatalf("quit reply = %q, want ok bye", last)
	}
}
