package e2e

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// buildProtoHeadless builds cmd/proto-tiling with the vivahead tag. On macOS
// the offscreen renderer behind shot exists only in that build.
func buildProtoHeadless(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("e2e builds the vivahead binary")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("go tool not on PATH: %v", err)
	}
	output := filepath.Join(t.TempDir(), "proto-tiling-vivahead")
	if runtime.GOOS == "windows" {
		output += ".exe"
	}
	build := exec.Command(goTool, "build", "-tags", "vivahead", "-o", output, "./cmd/proto-tiling")
	build.Dir = moduleRoot(t)
	if combined, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build -tags vivahead ./cmd/proto-tiling failed: %v\n%s", err, combined)
	}
	return output
}

func protoScript(t *testing.T, name, artifacts string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(moduleRoot(t), "testdata", "proto-tiling", name))
	if err != nil {
		t.Fatalf("protocol script %s: %v", name, err)
	}
	return strings.ReplaceAll(string(data), "@OUT@", artifacts)
}

// runProtoSession runs one proto-tiling process against a caller-chosen HOME,
// so a second run shares the same profile directory and proves persistence
// across a real process restart. The transcript is archived in the artifacts
// directory as evidence.
func runProtoSession(t *testing.T, binary, home, artifacts, script, logName string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary)
	command.Env = append(os.Environ(),
		"HOME="+home,
		"VIVA_HEADLESS=1",
		"VIVA_HEADLESS_SCALE=1",
	)
	command.Stdin = strings.NewReader(script)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("proto vivahead session failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	if ctx.Err() != nil {
		t.Fatalf("proto vivahead session timed out: %v\nstdout:\n%s", ctx.Err(), stdout.String())
	}
	if stderr.Len() > 0 {
		t.Logf("proto vivahead stderr: %s", strings.TrimSpace(stderr.String()))
	}
	if logName != "" {
		if err := os.WriteFile(filepath.Join(artifacts, logName), stdout.Bytes(), 0o644); err != nil {
			t.Logf("could not archive %s: %v", logName, err)
		}
	}
	return strings.Split(strings.TrimRight(stdout.String(), "\n"), "\n")
}

// replies groups the line protocol output into one block per command. The
// first line is the startup "ok ready ..." announcement and is skipped. Every
// command produces zero or more data lines followed by one "ok ..." line.
func replies(t *testing.T, lines []string) [][]string {
	t.Helper()
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "ok ready ") {
		t.Fatalf("protocol output does not start with ok ready: %v", lines)
	}
	var blocks [][]string
	var cur []string
	for _, line := range lines[1:] {
		cur = append(cur, line)
		if line == "ok" || strings.HasPrefix(line, "ok ") {
			blocks = append(blocks, cur)
			cur = nil
		}
	}
	if len(cur) != 0 {
		t.Fatalf("protocol output ended with an unterminated reply: %v", cur)
	}
	return blocks
}

func blockHas(block []string, needle string) bool {
	for _, line := range block {
		if strings.Contains(line, needle) {
			return true
		}
	}
	return false
}

func blockLine(block []string, needle string) string {
	for _, line := range block {
		if strings.Contains(line, needle) {
			return line
		}
	}
	return ""
}

var xCoord = regexp.MustCompile(` x=([0-9.]+)`)

func xOf(t *testing.T, line string) float64 {
	t.Helper()
	m := xCoord.FindStringSubmatch(line)
	if m == nil {
		t.Fatalf("no x coordinate in %q", line)
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatalf("bad x in %q: %v", line, err)
	}
	return v
}

// TestProtoTilingVivaheadRestart drives the built proto-tiling binary twice
// against the same HOME. Run 1 drags the divider, writes data and hides
// waveform; run 2 is a new process that must restore the tree, the closed
// state, the dragged ratio and the active block, then exercise the empty
// state, the global reset and modal focus return. Screenshots are real PNGs.
func TestProtoTilingVivaheadRestart(t *testing.T) {
	binary := buildProtoHeadless(t)
	artifacts := artifactDir(t)
	home := t.TempDir()

	// ---- first process: drag, close waveform, reopen, close again, leave
	// terminal active. The layout change is what the second process inherits.
	lines1 := runProtoSession(t, binary, home, artifacts, protoScript(t, "session1.txt", artifacts), "proto-session1.log")
	requireNoProtocolErrors(t, lines1)
	if lines1[0] != "ok ready 960x640 scale=1" {
		t.Fatalf("first reply = %q, want ok ready 960x640 scale=1", lines1[0])
	}
	blocks1 := replies(t, lines1)
	if got := blocks1[0]; len(got) != 1 || got[0] != "ok 960x640 scale=1" {
		t.Fatalf("size reply = %v", got)
	}
	var trees1, texts1, layouts1 [][]string
	for _, b := range blocks1 {
		first := b[0]
		switch {
		case strings.HasPrefix(first, "role="):
			trees1 = append(trees1, b)
		case strings.Contains(first, " size="):
			texts1 = append(texts1, b)
		case strings.Contains(b[len(b)-1], "problems"):
			layouts1 = append(layouts1, b)
		}
	}
	if len(trees1) != 2 {
		t.Fatalf("run 1 produced %d accessibility trees, want 2 (initial and after drag)", len(trees1))
	}
	if len(texts1) != 4 {
		t.Fatalf("run 1 produced %d text dumps, want 4 (initial, closed, reopened, final)", len(texts1))
	}
	if len(layouts1) != 1 || layouts1[0][len(layouts1[0])-1] != "ok 0 problems" {
		t.Fatalf("layout after drag = %v, want ok 0 problems", layouts1)
	}

	// Initial accessibility tree: three focusable close buttons, three
	// focusable block bodies, two focusable separators with readable names.
	for _, want := range []string{`role=button`, `label="关闭消息"`, `label="关闭波形"`, `label="关闭终端"`,
		`role=group`, `label="消息内容"`, `label="波形内容"`, `label="终端内容"`,
		`role=separator`, `label="调整消息与右侧分区的大小"`, `label="调整波形与终端的大小"`} {
		if !blockHas(trees1[0], want) {
			t.Fatalf("initial tree missing %s:\n%s", want, strings.Join(trees1[0], "\n"))
		}
	}
	// The focusable state is on the controls the user can tab to.
	if line := blockLine(trees1[0], `label="关闭消息"`); !strings.Contains(line, "focusable") {
		t.Fatalf("close button is not focusable: %q", line)
	}
	rootBefore := xOf(t, blockLine(trees1[0], `label="调整消息与右侧分区的大小"`))
	if rootBefore < 523 || rootBefore > 524 {
		t.Fatalf("initial root divider x = %.2f, want 523.6", rootBefore)
	}
	// 100px pointer drag moves the separator exactly 100 logical pixels.
	rootAfter := xOf(t, blockLine(trees1[1], `label="调整消息与右侧分区的大小"`))
	if diff := rootAfter - rootBefore; diff < 99 || diff > 101 {
		t.Fatalf("drag moved the root divider %.2fpx, want 100px", diff)
	}

	// Data retention across close/reopen inside one process: hidden after
	// closing, painted again once reopened, with waveform active.
	if !blockHas(texts1[0], `"活动块：消息"`) || !blockHas(texts1[0], `"关闭波形"`) {
		t.Fatalf("initial texts missing active label or close button:\n%s", strings.Join(texts1[0], "\n"))
	}
	if !blockHas(texts1[1], `"活动块：终端"`) {
		t.Fatalf("after closing waveform, terminal should be active:\n%s", strings.Join(texts1[1], "\n"))
	}
	if blockHas(texts1[1], `"业务数据：1 条"`) || blockHas(texts1[1], `"关闭波形"`) {
		t.Fatalf("closed waveform still painted or its data still visible:\n%s", strings.Join(texts1[1], "\n"))
	}
	if !blockHas(texts1[1], `"重开波形"`) {
		t.Fatalf("toolbar reopen entry 重开波形 missing after closing:\n%s", strings.Join(texts1[1], "\n"))
	}
	if !blockHas(texts1[2], `"活动块：波形"`) || !blockHas(texts1[2], `"业务数据：1 条"`) || !blockHas(texts1[2], `"关闭波形"`) {
		t.Fatalf("reopened waveform is not active or lost its data:\n%s", strings.Join(texts1[2], "\n"))
	}
	if !blockHas(texts1[3], `"活动块：终端"`) || blockHas(texts1[3], `"业务数据：1 条"`) {
		t.Fatalf("final run-1 texts wrong (terminal hidden data should be hidden):\n%s", strings.Join(texts1[3], "\n"))
	}

	// ---- second process, same HOME: the layout must be restored.
	lines2 := runProtoSession(t, binary, home, artifacts, protoScript(t, "session2.txt", artifacts), "proto-session2.log")
	requireNoProtocolErrors(t, lines2)
	if lines2[0] != "ok ready 960x640 scale=1" {
		t.Fatalf("restart first reply = %q", lines2[0])
	}
	blocks2 := replies(t, lines2)
	var trees2, texts2, layouts2 [][]string
	var focusLines2 []string
	for _, b := range blocks2 {
		first, last := b[0], b[len(b)-1]
		switch {
		case strings.HasPrefix(first, "role="):
			trees2 = append(trees2, b)
		case strings.Contains(first, " size="):
			texts2 = append(texts2, b)
		case strings.Contains(last, "problems"):
			layouts2 = append(layouts2, b)
		case strings.HasPrefix(last, "ok id="):
			focusLines2 = append(focusLines2, last)
		}
	}
	if len(trees2) != 1 || len(texts2) != 4 || len(layouts2) != 1 {
		t.Fatalf("run 2 reply counts: trees=%d texts=%d layouts=%d, want 1/4/1", len(trees2), len(texts2), len(layouts2))
	}
	if last := blocks2[len(blocks2)-1]; len(last) != 1 || last[0] != "ok bye" {
		t.Fatalf("run 2 quit reply = %v", last)
	}

	// Restored texts: terminal active, waveform hidden and fresh runtime data
	// (the business record from run 1 is not layout state and must not leak).
	if !blockHas(texts2[0], `"活动块：终端"`) || !blockHas(texts2[0], `"重开波形"`) {
		t.Fatalf("restarted process did not restore active terminal / hidden waveform:\n%s", strings.Join(texts2[0], "\n"))
	}
	if blockHas(texts2[0], `"业务数据：1 条"`) || !blockHas(texts2[0], `"业务数据：0 条"`) {
		t.Fatalf("restarted process has wrong business data:\n%s", strings.Join(texts2[0], "\n"))
	}
	// Restored tree: waveform's body and close button are gone, terminal body
	// is focused at the dragged layout (x=632.6), root divider at x=623.6.
	restoredTree := trees2[0]
	if blockHas(restoredTree, `label="波形内容"`) || blockHas(restoredTree, `label="关闭波形"`) {
		t.Fatalf("restored tree still paints the closed waveform:\n%s", strings.Join(restoredTree, "\n"))
	}
	termLine := blockLine(restoredTree, `label="终端内容"`)
	if !strings.Contains(termLine, "role=group") || !strings.Contains(termLine, "focused") {
		t.Fatalf("restored terminal body is not a focused group: %q", termLine)
	}
	if x := xOf(t, termLine); x < 632 || x > 633 {
		t.Fatalf("restored terminal body x = %.2f, want 632.6 at the retained ratio", x)
	}
	rootRestored := xOf(t, blockLine(restoredTree, `label="调整消息与右侧分区的大小"`))
	if diff := rootRestored - 623.6; diff < -0.2 || diff > 0.2 {
		t.Fatalf("restored root divider x = %.2f, want 623.6", rootRestored)
	}
	// The vertical split is collapsed while waveform is closed, so its divider
	// is not painted; only the root divider remains.
	if blockHas(restoredTree, `label="调整波形与终端的大小"`) {
		t.Fatalf("collapsed waveform/terminal divider is still in the restored tree:\n%s", strings.Join(restoredTree, "\n"))
	}

	// Reopening after restart restores waveform's slot with fresh data and
	// makes it active.
	if !blockHas(texts2[1], `"活动块：波形"`) || !blockHas(texts2[1], `"业务数据：0 条"`) ||
		blockHas(texts2[1], `"业务数据：1 条"`) || !blockHas(texts2[1], `"关闭波形"`) {
		t.Fatalf("reopened waveform after restart is wrong:\n%s", strings.Join(texts2[1], "\n"))
	}
	// All views closed: empty state with the three reopen buttons.
	if !blockHas(texts2[2], `"当前没有打开的视图"`) || !blockHas(texts2[2], `"活动块：无"`) ||
		!blockHas(texts2[2], `"重开消息"`) || !blockHas(texts2[2], `"重开波形"`) || !blockHas(texts2[2], `"重开终端"`) {
		t.Fatalf("empty state texts wrong:\n%s", strings.Join(texts2[2], "\n"))
	}
	// Modal focus: inside on 关闭弹窗 when open, back on the opener 关于平铺
	// after Escape. A global reset was applied before opening the modal.
	if len(focusLines2) != 2 ||
		!strings.Contains(focusLines2[0], `label="关闭弹窗"`) ||
		!strings.Contains(focusLines2[1], `label="关于平铺"`) {
		t.Fatalf("focus replies = %v; want 关闭弹窗 then 关于平铺", focusLines2)
	}
	if !blockHas(texts2[3], `"活动块：消息"`) || !blockHas(texts2[3], `"关闭消息"`) ||
		!blockHas(texts2[3], `"关闭波形"`) || !blockHas(texts2[3], `"关闭终端"`) {
		t.Fatalf("after reset and modal close the default layout is not restored:\n%s", strings.Join(texts2[3], "\n"))
	}
	if line := layouts2[0][len(layouts2[0])-1]; line != "ok 0 problems" {
		t.Fatalf("layout after modal close = %q, want ok 0 problems", line)
	}
	if last := blocks1[len(blocks1)-1]; len(last) != 1 || last[0] != "ok bye" {
		t.Fatalf("run 1 quit reply = %v", last)
	}

	// Screenshots written by the binary are real non-blank PNGs at scale 1.
	for _, name := range []string{"e2e-01-initial.png", "e2e-02-dragged.png", "e2e-03-waveform-closed.png",
		"e2e-04-waveform-reopened.png", "e2e-05-restart-restored.png", "e2e-06-restart-reopened.png",
		"e2e-07-empty-state.png", "e2e-08-modal-open.png", "e2e-09-modal-closed.png"} {
		checkPNG(t, filepath.Join(artifacts, name), 960, 640)
	}
}
