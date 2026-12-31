package tilingui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"github.com/kali20177/kart/native/internal/tiling"
	"github.com/kali20177/kart/native/internal/tilingui"
)

// openProto loads the real prototype page through Viva's headless driver.
// statePath == "" keeps the layout in memory; a path turns on persistence.
func openProto(t *testing.T, statePath string) (*tilingui.Proto, *headless.Session) {
	t.Helper()
	proto := tilingui.New(statePath)
	session, err := headless.Open(tilingui.NewConfig(proto), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return proto, session
}

func mustNode(t *testing.T, session *headless.Session, name string) (bounds gfx.Rect, focused, focusable bool) {
	t.Helper()
	for _, n := range session.Access() {
		if n.Label == name {
			return n.Bounds, n.Focused, n.Focusable
		}
	}
	var labels []string
	for _, n := range session.Access() {
		labels = append(labels, string(n.Role)+":"+n.Label)
	}
	t.Fatalf("accessibility node %q not found; have %v", name, labels)
	return
}

func TestPrototypeShowsThreeBlocksFromRecursiveSplits(t *testing.T) {
	proto, session := openProto(t, "")

	// The painted page names the three blocks and the active one.
	for _, want := range []string{"消息", "波形", "终端", "活动块：消息", "业务数据：0 条"} {
		if !session.HasText(want) {
			t.Fatalf("painted text %q missing; texts=%v", want, session.Texts())
		}
	}
	// Every block's title bar carries its own close button, named for the view.
	for _, title := range []string{"消息", "波形", "终端"} {
		node, ok := session.AccessByRole(gfx.RoleButton, "关闭"+title)
		if !ok {
			t.Fatalf("close button 关闭%s missing from the accessibility tree", title)
		}
		if !node.Focusable {
			t.Fatalf("close button 关闭%s is not focusable: %+v", title, node)
		}
	}
	// Each block body is a focusable region carrying its view name.
	msg, msgFocused, msgFocusable := mustNode(t, session, "消息内容")
	wave, _, waveFocusable := mustNode(t, session, "波形内容")
	term, _, termFocusable := mustNode(t, session, "终端内容")
	if !msgFocusable || !waveFocusable || !termFocusable {
		t.Fatalf("block bodies not focusable: messages=%v waveform=%v terminal=%v", msgFocusable, waveFocusable, termFocusable)
	}
	if !msgFocused {
		t.Fatalf("the active block's body should start with keyboard focus; focused=%v", session.Access())
	}

	// Geometry: messages on the left, waveform above terminal on the right, all
	// three from the recursive split tree computed by tiling.Geometry.
	if !(msg.X < wave.X && wave.X == term.X && wave.Y < term.Y) {
		t.Fatalf("block geometry is not the default recursive split: messages=%+v waveform=%+v terminal=%+v", msg, wave, term)
	}
	if msg.X < 0 || msg.Y < tilingui.ToolbarHeight || msg.Width <= 0 || msg.Height <= 0 {
		t.Fatalf("messages block is outside the tiling area: %+v", msg)
	}
	// The divider controls exist as focusable separators.
	rootDiv, ok := session.AccessByRole(gfx.RoleSeparator, "调整消息与右侧分区的大小")
	if !ok || !rootDiv.Focusable {
		t.Fatalf("root divider missing or not focusable: %+v ok=%v", rootDiv, ok)
	}
	rightDiv, ok := session.AccessByRole(gfx.RoleSeparator, "调整波形与终端的大小")
	if !ok || !rightDiv.Focusable {
		t.Fatalf("right divider missing or not focusable: %+v ok=%v", rightDiv, ok)
	}

	if err := session.CheckStrict(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems on the initial frame: %+v", problems)
	}
	if got := proto.Layout().VisiblePanels(); len(got) != 3 {
		t.Fatalf("proto visible panels = %v, want 3", got)
	}
}

func mustAccess(t *testing.T, session *headless.Session, name string) (nodeBounds gfx.Rect, focused bool) {
	t.Helper()
	for _, n := range session.Access() {
		if n.Label == name {
			return n.Bounds, n.Focused
		}
	}
	var labels []string
	for _, n := range session.Access() {
		labels = append(labels, string(n.Role)+":"+n.Label)
	}
	t.Fatalf("accessibility node %q not found; have %v", name, labels)
	return
}

func mustNotAccess(t *testing.T, session *headless.Session, name string) {
	t.Helper()
	for _, n := range session.Access() {
		if n.Label == name {
			t.Fatalf("accessibility node %q should be absent, got %+v", name, n)
		}
	}
}

func center(r gfx.Rect) (float32, float32) { return r.X + r.Width/2, r.Y + r.Height/2 }

// drag moves the pointer from (x, y) by (dx, dy) while holding the primary
// button, through the same driver calls a real mouse drag produces.
func drag(t *testing.T, session *headless.Session, x, y, dx, dy float32) {
	t.Helper()
	driver := session.Driver()
	if err := driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(x+dx/2, y+dy/2); err != nil {
		t.Fatal(err)
	}
	if err := driver.Move(x+dx, y+dy); err != nil {
		t.Fatal(err)
	}
	if err := driver.Release(x+dx, y+dy, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
}

func TestDraggingRootDividerResizesBothSidesAndPersistsRatio(t *testing.T) {
	proto, session := openProto(t, "")
	before, _ := mustAccess(t, session, "调整消息与右侧分区的大小")
	msgBefore, _ := mustAccess(t, session, "消息内容")
	waveBefore, _ := mustAccess(t, session, "波形内容")
	x, y := center(before)

	// Drag the left/right divider 100px to the right: messages grows, the
	// right column shrinks by the same amount.
	drag(t, session, x, y, 100, 0)

	after, _ := mustAccess(t, session, "调整消息与右侧分区的大小")
	if diff := after.X - before.X; diff < 99 || diff > 101 {
		t.Fatalf("root divider moved %.2fpx, want 100px", diff)
	}
	msgAfter, _ := mustAccess(t, session, "消息内容")
	waveAfter, _ := mustAccess(t, session, "波形内容")
	if got := msgAfter.Width - msgBefore.Width; got < 99 || got > 101 {
		t.Fatalf("messages content grew %.2fpx, want 100px", got)
	}
	if got := waveBefore.Width - waveAfter.Width; got < 99 || got > 101 {
		t.Fatalf("waveform content shrank %.2fpx, want 100px", got)
	}
	if msgAfter.Y < tilingui.ToolbarHeight || waveAfter.Y < tilingui.ToolbarHeight {
		t.Fatalf("blocks overlap the toolbar after drag: messages=%+v waveform=%+v", msgAfter, waveAfter)
	}
	// The ratio is the pointer delta over the container's share (960-8=952).
	ratio, _ := proto.Layout().SplitRatio("root")
	wantRatio := 0.55 + 100.0/952.0
	if diff := ratio - wantRatio; diff > 0.001 || diff < -0.001 {
		t.Fatalf("root ratio = %.5f, want %.5f", ratio, wantRatio)
	}
	// Dragging a divider does not change which block is active.
	if !session.HasText("活动块：消息") {
		t.Fatalf("active block changed while dragging a divider; texts=%v", session.Texts())
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems after drag: %+v", problems)
	}
	if err := session.CheckStrict(); err != nil {
		t.Fatal(err)
	}
}

func TestDraggingDividerClampsAtMinimumSizes(t *testing.T) {
	proto, session := openProto(t, "")

	// Drag the root divider far past both ends: it must stop at the minimum
	// width of the messages panel on the left and of the right column on the
	// right, with the window's other content unchanged.
	root, _ := mustAccess(t, session, "调整消息与右侧分区的大小")
	x, y := center(root)
	drag(t, session, x, y, -3000, 0)
	geo := proto.Layout().Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	if got := geo.Panels[0].Rect.W; got < tiling.MinPanelWidth-0.01 || got > tiling.MinPanelWidth+0.01 {
		t.Fatalf("messages width at left clamp = %.2f, want the %.2f minimum", got, tiling.MinPanelWidth)
	}
	root, _ = mustAccess(t, session, "调整消息与右侧分区的大小")
	x, y = center(root)
	drag(t, session, x, y, 3000, 0)
	geo = proto.Layout().Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	right := 960 - tiling.DividerThickness - geo.Panels[0].Rect.W
	if right < tiling.MinPanelWidth-0.01 || right > tiling.MinPanelWidth+0.01 {
		t.Fatalf("right column width at right clamp = %.2f, want the %.2f minimum", right, tiling.MinPanelWidth)
	}
	// Reset so the vertical divider is back in its default place, then drag it
	// to both height limits.
	if err := session.ClickLabel("重置布局"); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	rightDiv, _ := mustAccess(t, session, "调整波形与终端的大小")
	x, y = center(rightDiv)
	drag(t, session, x, y, 0, -3000)
	geo = proto.Layout().Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	if got := geo.Panels[1].Rect.H; got < tiling.MinPanelHeight-0.01 || got > tiling.MinPanelHeight+0.01 {
		t.Fatalf("waveform height at top clamp = %.2f, want the %.2f minimum", got, tiling.MinPanelHeight)
	}
	rightDiv, _ = mustAccess(t, session, "调整波形与终端的大小")
	x, y = center(rightDiv)
	drag(t, session, x, y, 0, 3000)
	geo = proto.Layout().Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	term := geo.Panels[2].Rect.H
	if term < tiling.MinPanelHeight-0.01 || term > tiling.MinPanelHeight+0.01 {
		t.Fatalf("terminal height at bottom clamp = %.2f, want the %.2f minimum", term, tiling.MinPanelHeight)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems after clamped drags: %+v", problems)
	}
}

func TestKeyboardMovesFocusedDividerAndKeepsActiveBlock(t *testing.T) {
	proto, session := openProto(t, "")
	root, _ := mustAccess(t, session, "调整消息与右侧分区的大小")
	x, y := center(root)
	if err := session.Driver().Click(x, y); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	// The pressed divider takes keyboard focus; active block is unchanged.
	for _, n := range session.Access() {
		if n.Focused && n.Label != "调整消息与右侧分区的大小" {
			t.Fatalf("clicking the divider focused %q instead of the divider", n.Label)
		}
	}
	before, _ := proto.Layout().SplitRatio("root")
	if err := session.Keys("right"); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	after, _ := proto.Layout().SplitRatio("root")
	if want := before + 16.0/952.0; after < want-0.0005 || after > want+0.0005 {
		t.Fatalf("Right key ratio = %.5f, want %.5f", after, want)
	}
	if !session.HasText("活动块：消息") {
		t.Fatalf("keyboard divider move changed active block; texts=%v", session.Texts())
	}
	if err := session.Keys("home"); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	geo := proto.Layout().Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	if got := geo.Panels[0].Rect.W; got < tiling.MinPanelWidth-0.01 || got > tiling.MinPanelWidth+0.01 {
		t.Fatalf("Home did not take the divider to the minimum: %.2f", got)
	}
	if err := session.Keys("end"); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	geo = proto.Layout().Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	if right := 952 - geo.Panels[0].Rect.W; right < tiling.MinPanelWidth-0.01 || right > tiling.MinPanelWidth+0.01 {
		t.Fatalf("End did not take the divider to the maximum: right width %.2f", right)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems after keyboard divider moves: %+v", problems)
	}
}
