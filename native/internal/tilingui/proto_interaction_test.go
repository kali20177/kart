package tilingui_test

import (
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
)

func focusedLabel(t *testing.T, session *headless.Session) string {
	t.Helper()
	found := ""
	for _, n := range session.Access() {
		if n.Focused {
			if found != "" {
				t.Fatalf("two accessibility nodes report focus: %q and %q", found, n.Label)
			}
			found = n.Label
		}
	}
	return found
}

func near(t *testing.T, what string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 1.0 {
		t.Fatalf("%s = %.2f, want %.2f (±1)", what, got, want)
	}
}

func click(t *testing.T, session *headless.Session, label string) {
	t.Helper()
	if err := session.ClickLabel(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	// Two frames: a click that changes which controls are declared asks Viva
	// for one extra paint before issuing its pending focus request.
	for i := 0; i < 2; i++ {
		if err := session.Frame(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestClosingHidesViewKeepsItsDataAndReopenRestoresTheSlot(t *testing.T) {
	proto, session := openProto(t, "")

	// Write business data into two views before hiding one of them.
	click(t, session, "写入消息数据")
	click(t, session, "写入消息数据")
	click(t, session, "写入波形数据")
	if !session.HasText("业务数据：2 条") || !session.HasText("业务数据：1 条") {
		t.Fatalf("mock data was not painted; texts=%v", session.Texts())
	}
	waveBefore, _ := mustAccess(t, session, "波形内容")
	termBefore, _ := mustAccess(t, session, "终端内容")

	// Close waveform: its view disappears, but its data stays in p.data.
	click(t, session, "关闭波形")
	mustNotAccess(t, session, "波形内容")
	mustNotAccess(t, session, "关闭波形")
	if session.HasText("业务数据：1 条") {
		t.Fatalf("the closed waveform's data is still painted; texts=%v", session.Texts())
	}
	if got := proto.Layout().VisiblePanels(); len(got) != 2 || got[0] != "messages" || got[1] != "terminal" {
		t.Fatalf("visible panels after closing waveform = %v", got)
	}
	if !proto.Layout().IsClosed("waveform") {
		t.Fatal("layout does not record waveform as closed")
	}

	// Terminal takes over the whole right column: it moves up to where
	// waveform started and becomes taller by waveform's height plus divider.
	termAfter, _ := mustAccess(t, session, "终端内容")
	near(t, "terminal top after close", termAfter.Y, waveBefore.Y)
	if termAfter.Height <= termBefore.Height+100 {
		t.Fatalf("terminal did not expand into the collapsed column: before h=%.1f after h=%.1f", termBefore.Height, termAfter.Height)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems after closing waveform: %+v", problems)
	}

	// The hidden view is listed for reopening in the toolbar.
	if node, ok := session.AccessByRole(gfx.RoleButton, "重开波形"); !ok || !node.Focusable {
		t.Fatalf("toolbar reopen button 重开波形 missing or not focusable: %+v ok=%v", node, ok)
	}
	if err := session.CheckStrict(); err != nil {
		t.Fatal(err)
	}

	// Reopen: waveform returns to its agreed right-top slot, the terminal goes
	// back below it, and the previously written data is still there.
	click(t, session, "重开波形")
	waveAfter, waveFocused := mustAccess(t, session, "波形内容")
	if !waveFocused {
		t.Fatal("reopened waveform body did not take keyboard focus")
	}
	termFinal, _ := mustAccess(t, session, "终端内容")
	near(t, "waveform x after reopen", waveAfter.X, waveBefore.X)
	near(t, "waveform y after reopen", waveAfter.Y, waveBefore.Y)
	near(t, "waveform w after reopen", waveAfter.Width, waveBefore.Width)
	near(t, "waveform h after reopen", waveAfter.Height, waveBefore.Height)
	near(t, "terminal x after reopen", termFinal.X, termBefore.X)
	near(t, "terminal y after reopen", termFinal.Y, termBefore.Y)
	near(t, "terminal h after reopen", termFinal.Height, termBefore.Height)
	if !session.HasText("业务数据：1 条") {
		t.Fatalf("reopened waveform lost its business data; texts=%v", session.Texts())
	}
	if !session.HasText("活动块：波形") {
		t.Fatalf("reopened waveform did not become active; texts=%v", session.Texts())
	}
	if got := focusedLabel(t, session); got != "波形内容" {
		t.Fatalf("focus after reopen = %q, want 波形内容", got)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems after reopen: %+v", problems)
	}
}

func TestClosingEveryViewShowsEmptyStateWithThreeReopenButtons(t *testing.T) {
	proto, session := openProto(t, "")

	// Closing the active block moves the active block and keyboard focus to
	// the next visible panel; closing the last one empties the tiling area.
	click(t, session, "关闭消息")
	if !session.HasText("活动块：波形") {
		t.Fatalf("closing the active messages block did not move active to waveform; texts=%v", session.Texts())
	}
	if got := focusedLabel(t, session); got != "波形内容" {
		t.Fatalf("focus after closing active messages = %q, want 波形内容", got)
	}
	click(t, session, "关闭波形")
	if !session.HasText("活动块：终端") || focusedLabel(t, session) != "终端内容" {
		t.Fatalf("after closing waveform: active texts=%v focus=%q", session.Texts(), focusedLabel(t, session))
	}
	click(t, session, "关闭终端")

	// Empty state: explanation, three reopen buttons, no panels or dividers.
	if !session.HasText("当前没有打开的视图") {
		t.Fatalf("empty-state explanation not painted; texts=%v", session.Texts())
	}
	if !session.HasText("活动块：无") {
		t.Fatalf("active label not cleared in the empty state; texts=%v", session.Texts())
	}
	for _, title := range []string{"消息", "波形", "终端"} {
		if node, ok := session.AccessByRole(gfx.RoleButton, "重开"+title); !ok || !node.Focusable {
			t.Fatalf("empty-state button 重开%s missing or not focusable: %+v ok=%v", title, node, ok)
		}
	}
	mustNotAccess(t, session, "消息内容")
	mustNotAccess(t, session, "波形内容")
	mustNotAccess(t, session, "终端内容")
	if proto.Layout().Active() != "" || len(proto.Layout().VisiblePanels()) != 0 {
		t.Fatalf("layout not empty after closing all: active=%q", proto.Layout().Active())
	}
	// Focus lands on the first reopen button so keyboard users can recover.
	if got := focusedLabel(t, session); got != "重开消息" {
		t.Fatalf("focus in the empty state = %q, want 重开消息", got)
	}
	if err := session.CheckStrict(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems in the empty state: %+v", problems)
	}

	// Reopening terminal from the empty state gives it the whole tiling area.
	click(t, session, "重开终端")
	term, focused := mustAccess(t, session, "终端内容")
	if !focused {
		t.Fatal("reopened terminal did not take focus")
	}
	if !session.HasText("活动块：终端") {
		t.Fatalf("reopened terminal is not active; texts=%v", session.Texts())
	}
	if session.HasText("当前没有打开的视图") {
		t.Fatal("empty state still painted after reopening a view")
	}
	if term.X > 2 || term.Width < 940 {
		t.Fatalf("sole visible terminal does not fill the tiling area: %+v", term)
	}
}

func TestResetRestoresDefaultLayoutFromClosedAndResizedState(t *testing.T) {
	proto, session := openProto(t, "")
	root, _ := mustAccess(t, session, "调整消息与右侧分区的大小")
	x, y := center(root)
	drag(t, session, x, y, 120, 0)
	click(t, session, "关闭波形")
	click(t, session, "关闭终端")
	if len(proto.Layout().VisiblePanels()) != 1 {
		t.Fatalf("precondition: visible = %v", proto.Layout().VisiblePanels())
	}

	click(t, session, "重置布局")
	if got := proto.Layout().String(); got != "root(horizontal 0.55):[messages | right(vertical 0.50):[waveform | terminal]]" {
		t.Fatalf("layout after reset = %s", got)
	}
	if !session.HasText("活动块：消息") || focusedLabel(t, session) != "消息内容" {
		t.Fatalf("after reset: texts=%v focus=%q", session.Texts(), focusedLabel(t, session))
	}
	mustAccess(t, session, "消息内容")
	mustAccess(t, session, "波形内容")
	mustAccess(t, session, "终端内容")
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems after reset: %+v", problems)
	}
}

func TestClickingBlockBodyAndTabMoveTheActiveBlock(t *testing.T) {
	_, session := openProto(t, "")

	// Pressing a block's body focuses it and makes it the active block.
	click(t, session, "波形内容")
	if !session.HasText("活动块：波形") || focusedLabel(t, session) != "波形内容" {
		t.Fatalf("after clicking waveform body: texts=%v focus=%q", session.Texts(), focusedLabel(t, session))
	}

	// Tab walks the controls in declaration order: a block's own write button,
	// the next block's close button and body, its write button, then the two
	// dividers, the toolbar, and around again. Whenever focus lands inside a
	// block, that block becomes active; dividers and toolbar controls leave
	// the active block alone.
	tab := func() string {
		t.Helper()
		if err := session.Keys("tab"); err != nil {
			t.Fatal(err)
		}
		if err := session.Frame(); err != nil {
			t.Fatal(err)
		}
		return focusedLabel(t, session)
	}
	steps := []struct {
		focus  string
		active string
	}{
		{"写入波形数据", "活动块：波形"},
		{"关闭终端", "活动块：终端"},
		{"终端内容", "活动块：终端"},
		{"写入终端数据", "活动块：终端"},
		{"调整消息与右侧分区的大小", "活动块：终端"},
		{"调整波形与终端的大小", "活动块：终端"},
		{"重置布局", "活动块：终端"},
		{"关于平铺", "活动块：终端"},
		{"关闭消息", "活动块：消息"},
		{"消息内容", "活动块：消息"},
		{"写入消息数据", "活动块：消息"},
		{"关闭波形", "活动块：波形"},
		{"波形内容", "活动块：波形"},
	}
	for i, step := range steps {
		if got := tab(); got != step.focus {
			t.Fatalf("Tab %d focused %q, want %q", i+1, got, step.focus)
		}
		if !session.HasText(step.active) {
			t.Fatalf("after Tab %d (%s): active text %q not painted; texts=%v", i+1, step.focus, step.active, session.Texts())
		}
	}
	// Shift-Tab walks back through the same order.
	if err := session.Keys("shift+tab"); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := focusedLabel(t, session); got != "关闭波形" {
		t.Fatalf("shift+tab from 波形内容 = %q, want 关闭波形", got)
	}
	if !session.HasText("活动块：波形") {
		t.Fatalf("active block after shift+tab = %v", session.Texts())
	}

	// Closing the active block moves focus to the next active visible block
	// (after terminal there is none later, so it falls back to waveform).
	click(t, session, "终端内容")
	if !session.HasText("活动块：终端") {
		t.Fatalf("clicking terminal body did not activate it; texts=%v", session.Texts())
	}
	click(t, session, "关闭终端")
	if !session.HasText("活动块：波形") {
		t.Fatalf("active after closing active terminal = %v", session.Texts())
	}
	if got := focusedLabel(t, session); got != "波形内容" {
		t.Fatalf("focus after closing active terminal = %q, want 波形内容", got)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems after focus moves: %+v", problems)
	}
}

func modalButtonLabels(session *headless.Session) map[string]bool {
	labels := map[string]bool{}
	for _, n := range session.Access() {
		if n.Label == "关闭弹窗" || n.Label == "Close dialog" || n.Label == "Close" || n.Label == "关闭" {
			labels[n.Label] = true
		}
	}
	return labels
}

func TestModalTrapsFocusAndReturnsItToTheOpenerOnEscapeAndButton(t *testing.T) {
	proto, session := openProto(t, "")
	// Make waveform active first so we can prove modal focus return does not
	// disturb the active block.
	click(t, session, "波形内容")
	if !session.HasText("活动块：波形") {
		t.Fatalf("precondition: waveform not active; texts=%v", session.Texts())
	}

	click(t, session, "关于平铺")
	if !session.HasText("拖动分割线调整比例；关闭只隐藏视图，不销毁数据。") {
		t.Fatalf("modal body text not painted; texts=%v", session.Texts())
	}
	modalBtn, ok := session.AccessByRole(gfx.RoleButton, "关闭弹窗")
	if !ok {
		t.Fatalf("modal button 关闭弹窗 missing; access=%+v", session.Access())
	}
	if !modalBtn.Focused {
		t.Fatalf("modal did not take initial focus; focused=%q", focusedLabel(t, session))
	}
	// Tab stays inside the modal and never reaches the page behind it.
	inside := modalButtonLabels(session)
	for i := 0; i < 3; i++ {
		if err := session.Keys("tab"); err != nil {
			t.Fatal(err)
		}
		if err := session.Frame(); err != nil {
			t.Fatal(err)
		}
		got := focusedLabel(t, session)
		if !inside[got] {
			t.Fatalf("Tab %d escaped the modal to %q; modal buttons=%v", i+1, got, inside)
		}
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems with the modal open: %+v", problems)
	}

	// Escape closes the modal and returns focus to the opener button.
	if err := session.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	mustNotAccess(t, session, "关闭弹窗")
	if got := focusedLabel(t, session); got != "关于平铺" {
		t.Fatalf("focus after Escape = %q, want the opener 关于平铺", got)
	}
	if !session.HasText("活动块：波形") {
		t.Fatalf("closing the modal changed the active block; texts=%v", session.Texts())
	}
	if proto.Layout().Active() != "waveform" {
		t.Fatalf("layout active after modal = %q, want waveform", proto.Layout().Active())
	}

	// Opening again and pressing the modal's button returns focus the same way.
	click(t, session, "关于平铺")
	if got := focusedLabel(t, session); !modalButtonLabels(session)[got] {
		t.Fatalf("second modal open did not take focus inside the modal: %q", got)
	}
	click(t, session, "关闭弹窗")
	mustNotAccess(t, session, "关闭弹窗")
	if got := focusedLabel(t, session); got != "关于平铺" {
		t.Fatalf("focus after closing via button = %q, want 关于平铺", got)
	}
	if !session.HasText("活动块：波形") {
		t.Fatalf("active block after closing modal = %v", session.Texts())
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems after closing the modal: %+v", problems)
	}
	if err := session.CheckStrict(); err != nil {
		t.Fatal(err)
	}
}
