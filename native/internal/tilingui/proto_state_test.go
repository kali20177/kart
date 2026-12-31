package tilingui_test

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"github.com/kali20177/kart/native/internal/tiling"
)

func headlessLayoutProblems(session *headless.Session) []headless.LayoutProblem {
	return headless.CheckLayout(session.Snapshot())
}

func TestLayoutTreeClosedStateAndRatioSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layout.json")
	proto1, session1 := openProto(t, path)

	// A fresh install does not write state until the user changes the layout.
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state file exists before any layout change: %v", err)
	}

	// Move the root divider, write data into waveform, hide it, and leave
	// terminal active.
	root, _ := mustAccess(t, session1, "调整消息与右侧分区的大小")
	x, y := center(root)
	drag(t, session1, x, y, 100, 0)
	click(t, session1, "写入波形数据")
	click(t, session1, "关闭波形")
	click(t, session1, "终端内容")
	if !session1.HasText("活动块：终端") {
		t.Fatalf("precondition: terminal not active; texts=%v", session1.Texts())
	}
	saved := proto1.Layout()
	ratio, _ := saved.SplitRatio("root")
	wantRatio := 0.55 + 100.0/952.0
	if math.Abs(ratio-wantRatio) > 0.001 {
		t.Fatalf("saved root ratio = %.5f, want %.5f", ratio, wantRatio)
	}
	// Business data is not layout state and must not be written to the file.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("state file was not written after layout changes: %v", err)
	}
	if strings.Contains(string(raw), "业务数据") || strings.Contains(string(raw), "波形数据") {
		t.Fatalf("state file contains business data instead of layout only:\n%s", raw)
	}
	session1.Close()

	// Restart: a brand-new Proto reads the same single global state file.
	proto2, session2 := openProto(t, path)
	if proto2.Notice() != "" {
		t.Fatalf("valid persisted state produced notice %q (%s)", proto2.Notice(), proto2.NoticeDetail())
	}
	restored := proto2.Layout()
	if got, want := restored.String(), saved.String(); got != want {
		t.Fatalf("restored tree = %s, want %s", got, want)
	}
	if restored.Active() != tiling.Terminal {
		t.Fatalf("restored active = %q, want terminal", restored.Active())
	}
	if got, _ := restored.SplitRatio("root"); math.Abs(got-wantRatio) > 0.001 {
		t.Fatalf("restored root ratio = %.5f, want %.5f", got, wantRatio)
	}
	if !restored.IsClosed(tiling.Waveform) || restored.IsClosed(tiling.Terminal) {
		t.Fatalf("restored closed state wrong: %s", restored.String())
	}

	// The restored UI reflects the closed state, the active block and the
	// ratio: waveform is hidden, terminal is focused/active and the root
	// divider sits where it was dragged to.
	mustNotAccess(t, session2, "波形内容")
	if !session2.HasText("业务数据：0 条") {
		t.Fatalf("fresh runtime should start with empty business data; texts=%v", session2.Texts())
	}
	if session2.HasText("业务数据：1 条") {
		t.Fatalf("business data leaked across the restart; texts=%v", session2.Texts())
	}
	if !session2.HasText("活动块：终端") {
		t.Fatalf("restored active block not painted; texts=%v", session2.Texts())
	}
	if got := focusedLabel(t, session2); got != "终端内容" {
		t.Fatalf("restored keyboard focus = %q, want the restored active block 终端内容", got)
	}
	restoredRoot, _ := mustAccess(t, session2, "调整消息与右侧分区的大小")
	if diff := restoredRoot.X - 523.6; diff < 99 || diff > 101 {
		t.Fatalf("restored root divider x = %.2f, want about 623.6 (was 523.6 + 100)", restoredRoot.X)
	}
	if node, ok := session2.AccessByRole(gfx.RoleButton, "重开波形"); !ok || !node.Focusable {
		t.Fatalf("restored page lacks the 重开波形 toolbar button: %+v ok=%v", node, ok)
	}

	// Reopening the hidden waveform puts it back in its agreed right-top
	// slot below the divider's new ratio, without reviving the old data.
	click(t, session2, "重开波形")
	wave, focused := mustAccess(t, session2, "波形内容")
	term, _ := mustAccess(t, session2, "终端内容")
	if !focused || !session2.HasText("活动块：波形") {
		t.Fatalf("reopened waveform not focused/active after restart: focused=%v texts=%v", focused, session2.Texts())
	}
	// The retained ratio gives messages ~623.6px, so the right column starts
	// at 631.6 and is 328.4 wide; waveform sits above terminal there.
	leftWidth := float32(wantRatio * 952)
	rightStart := leftWidth + 8
	near(t, "restored waveform x", wave.X, rightStart+1)
	near(t, "restored waveform w", wave.Width, 960-rightStart-2)
	if !(wave.Y < term.Y) {
		t.Fatalf("reopened waveform is not above terminal: wave=%+v term=%+v", wave, term)
	}
	if problems := headlessLayoutProblems(session2); len(problems) > 0 {
		t.Fatalf("layout problems after restart: %+v", problems)
	}
}

func TestAllClosedEmptyStateSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layout.json")
	proto1, session1 := openProto(t, path)
	if proto1.Notice() != "" {
		t.Fatalf("missing state file must not warn: %q", proto1.Notice())
	}
	click(t, session1, "关闭消息")
	click(t, session1, "关闭波形")
	click(t, session1, "关闭终端")
	if !session1.HasText("当前没有打开的视图") {
		t.Fatalf("precondition: empty state not shown; texts=%v", session1.Texts())
	}
	session1.Close()

	proto2, session2 := openProto(t, path)
	if got := proto2.Layout().VisiblePanels(); len(got) != 0 {
		t.Fatalf("restored visible panels = %v, want none", got)
	}
	if proto2.Layout().Active() != "" {
		t.Fatalf("restored active = %q, want empty", proto2.Layout().Active())
	}
	if !session2.HasText("当前没有打开的视图") || !session2.HasText("活动块：无") {
		t.Fatalf("restored empty state not painted; texts=%v", session2.Texts())
	}
	for _, title := range []string{"消息", "波形", "终端"} {
		if _, ok := session2.AccessByRole(gfx.RoleButton, "重开"+title); !ok {
			t.Fatalf("restored empty state lacks reopen button 重开%s", title)
		}
	}
	if got := focusedLabel(t, session2); got != "重开消息" {
		t.Fatalf("restored empty-state focus = %q, want 重开消息", got)
	}
	// Reopen one view: only it is visible, the other two stay closed.
	click(t, session2, "重开消息")
	mustAccess(t, session2, "消息内容")
	mustNotAccess(t, session2, "波形内容")
	mustNotAccess(t, session2, "终端内容")
}

func TestResetLayoutPersistsAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layout.json")
	_, session := openProto(t, path)
	root, _ := mustAccess(t, session, "调整消息与右侧分区的大小")
	x, y := center(root)
	drag(t, session, x, y, 140, 0)
	click(t, session, "关闭终端")
	if !session.HasText("业务数据：0 条") {
		t.Fatalf("precondition failed: %v", session.Texts())
	}
	click(t, session, "重置布局")
	session.Close()

	proto2, session2 := openProto(t, path)
	if got := proto2.Layout().String(); got != tiling.Default().String() {
		t.Fatalf("layout after reset + restart = %s, want default", got)
	}
	if !session2.HasText("活动块：消息") || focusedLabel(t, session2) != "消息内容" {
		t.Fatalf("after reset + restart: texts=%v focus=%q", session2.Texts(), focusedLabel(t, session2))
	}
	mustAccess(t, session2, "波形内容")
	mustAccess(t, session2, "终端内容")
}

func TestCorruptStateFallsBackToDefaultWithNoticeAndIsRepairedByNextSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layout.json")
	if err := os.WriteFile(path, []byte(`{"schemaVersion":1,"tree":{"kind":"split"`), 0o644); err != nil {
		t.Fatal(err)
	}
	proto, session := openProto(t, path)
	if proto.Notice() == "" {
		t.Fatal("corrupt state file produced no notice")
	}
	if proto.NoticeDetail() == "" {
		t.Fatal("corrupt state file produced no diagnostic detail")
	}
	if !session.HasText("状态文件无效，已恢复默认布局") {
		t.Fatalf("fallback notice not painted; texts=%v", session.Texts())
	}
	if got := proto.Layout().String(); got != tiling.Default().String() {
		t.Fatalf("fallback layout = %s, want default", got)
	}
	if !session.HasText("活动块：消息") {
		t.Fatalf("fallback did not restore default active block; texts=%v", session.Texts())
	}
	// The fallback page must still lay out cleanly.
	if problems := headlessLayoutProblems(session); len(problems) > 0 {
		t.Fatalf("layout problems in fallback page: %+v", problems)
	}

	// The next layout change rewrites a valid file and clears the notice.
	click(t, session, "关闭终端")
	if proto.Notice() != "" {
		t.Fatalf("notice still present after successful save: %q", proto.Notice())
	}
	loaded, err := tiling.LoadFile(path)
	if err != nil {
		t.Fatalf("state file was not repaired by the next save: %v", err)
	}
	if !loaded.IsClosed(tiling.Terminal) || loaded.IsClosed(tiling.Messages) {
		t.Fatalf("repaired state has wrong closed set: %s", loaded.String())
	}
}
