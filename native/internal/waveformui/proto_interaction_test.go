package waveformui_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"github.com/kali20177/kart/native/internal/waveform"
	"github.com/kali20177/kart/native/internal/waveformui"
)

func setupData(t *testing.T) (*waveformui.Proto, *headless.Session, gfx.Rect) {
	t.Helper()
	proto, session := openProto(t)
	ingestDemo(t, proto, 12000)
	frame(t, session)
	plot := proto.PlotRect()
	if plot.Width < 100 || plot.Height < 100 {
		t.Fatalf("plot rect not painted: %+v", plot)
	}
	return proto, session, plot
}

func checkViewInvariants(t *testing.T, v waveform.View, histLen int) {
	t.Helper()
	if v.Size < 2 || v.Size > v.MaxPoints {
		t.Fatalf("view size %d outside [2,%d]", v.Size, v.MaxPoints)
	}
	maxOffset := histLen - v.Size
	if maxOffset < 0 {
		maxOffset = 0
	}
	if v.Offset < 0 || v.Offset > maxOffset {
		t.Fatalf("view offset %d outside [0,%d] (hist=%d size=%d)", v.Offset, maxOffset, histLen, v.Size)
	}
	if !v.Paused && v.Offset != 0 {
		t.Fatalf("running view has non-zero offset %d", v.Offset)
	}
}

func TestWheelZoomFollowsLatestAndResets(t *testing.T) {
	proto, session, plot := setupData(t)
	if got := proto.View(); got.Size != 5000 || got.Offset != 0 || got.Zoomed || got.Paused {
		t.Fatalf("initial view=%+v", got)
	}
	cx, cy := plot.X+plot.Width/2, plot.Y+plot.Height/2

	// Dragging while live does not pan (pan is a paused review gesture).
	driver := session.Driver()
	_ = driver.Press(cx, cy, gfx.PointerButtonPrimary)
	_ = driver.Move(cx+50, cy)
	_ = driver.Move(cx+100, cy)
	_ = driver.Release(cx+100, cy, gfx.PointerButtonPrimary)
	frame(t, session)
	if proto.View().Offset != 0 {
		t.Fatalf("live drag panned the view: %+v", proto.View())
	}

	// Wheel up zooms in, still following the newest sample.
	if err := session.Scroll(gfx.ScrollEvent{X: cx, Y: cy, DeltaY: -200}); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	v := proto.View()
	if !v.Zoomed || v.Size >= 5000 || v.Offset != 0 {
		t.Fatalf("after wheel zoom view=%+v, want zoomed/offset0/smaller", v)
	}
	checkViewInvariants(t, v, proto.Buffer().Len())
	_, end := v.Window(proto.Buffer().Len())
	if end != proto.Buffer().Len() {
		t.Fatalf("zoomed live window end=%d, want latest %d", end, proto.Buffer().Len())
	}
	if _, ok := session.AccessByName("重置缩放"); !ok {
		t.Fatal("重置缩放 button missing while zoomed")
	}

	// New data keeps following the latest sample and keeps the zoom size.
	beforeSize := v.Size
	ingestDemo(t, proto, 100)
	// ingestDemo restarts sample values at 0, but only the count/time matters here.
	frame(t, session)
	v = proto.View()
	if v.Size != beforeSize || v.Offset != 0 || !v.Zoomed {
		t.Fatalf("view after live data=%+v, want size %d offset 0 zoomed", v, beforeSize)
	}
	_, end = v.Window(proto.Buffer().Len())
	if end != proto.Buffer().Len() {
		t.Fatalf("live window end=%d, want latest %d", end, proto.Buffer().Len())
	}

	clickControl(t, session, "重置缩放")
	v = proto.View()
	if v.Size != 5000 || v.Zoomed || v.Offset != 0 {
		t.Fatalf("after reset zoom view=%+v", v)
	}
	if _, ok := session.AccessByName("重置缩放"); ok {
		t.Fatal("重置缩放 button still present after reset")
	}

	// Zooming deeper clamps at MinViewPoints; zooming out past maxPoints
	// clamps to maxPoints and clears Zoomed.
	if err := session.Scroll(gfx.ScrollEvent{X: cx, Y: cy, DeltaY: -100000}); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if v := proto.View(); v.Size != 2 || !v.Zoomed {
		t.Fatalf("deep zoom view=%+v, want size 2", v)
	}
	if err := session.Scroll(gfx.ScrollEvent{X: cx, Y: cy, DeltaY: -100000}); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if v := proto.View(); v.Size != 2 {
		t.Fatalf("deep zoom below minimum changed size to %d", v.Size)
	}
	if err := session.Scroll(gfx.ScrollEvent{X: cx, Y: cy, DeltaY: 100000}); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if v := proto.View(); v.Size != 5000 || v.Zoomed || v.Offset != 0 {
		t.Fatalf("zoom out view=%+v, want default size and not zoomed", v)
	}
	checkClean(t, session)
}

func TestPausedDragPanWheelAnchorAndResumeBreakpoint(t *testing.T) {
	proto, session, plot := setupData(t)
	history := proto.Buffer().Len()
	lastBeforePause, _ := proto.Buffer().SampleAt(history-1, nil)

	clickControl(t, session, "暂停回看")
	v := proto.View()
	if !v.Paused || v.Offset != 0 {
		t.Fatalf("view after pause=%+v", v)
	}
	if _, ok := session.AccessByName("恢复实时"); !ok {
		t.Fatal("恢复实时 button missing while paused")
	}
	if _, ok := session.AccessByName("暂停回看"); ok {
		t.Fatal("暂停回看 button still present while paused")
	}

	// Paused bytes are dropped without parsing, and the dropped count is shown.
	pausedBytes := []byte("Sin:1,Cos:2,Pressure:3\n")
	beforeLen := proto.Buffer().Len()
	result := proto.Ingest(pausedBytes, demoNow)
	frame(t, session)
	if len(result.Xs) != 0 {
		t.Fatalf("paused ingest parsed %d samples", len(result.Xs))
	}
	if proto.Buffer().Len() != beforeLen {
		t.Fatalf("paused ingest appended samples: %d -> %d", beforeLen, proto.Buffer().Len())
	}
	if proto.PausedDroppedBytes() != int64(len(pausedBytes)) {
		t.Fatalf("paused dropped bytes=%d, want %d", proto.PausedDroppedBytes(), len(pausedBytes))
	}
	if !session.HasText("状态：已暂停（回看中）") {
		t.Fatalf("paused state text missing; texts=%v", session.Texts())
	}
	if !session.HasText(fmt.Sprintf("暂停丢弃 %d 字节", len(pausedBytes))) {
		t.Fatalf("paused dropped byte text missing; texts=%v", session.Texts())
	}

	// Drag right while paused reveals older samples (1:1 with the window size).
	driver := session.Driver()
	cx, cy := plot.X+plot.Width/2, plot.Y+plot.Height/2
	drag := func(dx float32) {
		t.Helper()
		if err := driver.Press(cx, cy, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		if err := driver.Move(cx+dx/2, cy); err != nil {
			t.Fatal(err)
		}
		if err := driver.Move(cx+dx, cy); err != nil {
			t.Fatal(err)
		}
		if err := driver.Release(cx+dx, cy, gfx.PointerButtonPrimary); err != nil {
			t.Fatal(err)
		}
		frame(t, session)
	}
	drag(80)
	v = proto.View()
	wantOffset := int(math.Round(80 * float64(v.Size) / float64(plot.Width)))
	if diff := v.Offset - wantOffset; diff < -2 || diff > 2 {
		t.Fatalf("paused drag offset=%d, want ~%d (plot width %.2f)", v.Offset, wantOffset, plot.Width)
	}
	checkViewInvariants(t, v, history)
	start, end := v.Window(history)
	if start != history-v.Offset-v.Size || end != history-v.Offset {
		t.Fatalf("paused window=[%d,%d), want end=%d start=%d", start, end, history-v.Offset, history-v.Offset-v.Size)
	}

	// Dragging far right clamps at the oldest page.
	drag(4000)
	v = proto.View()
	if v.Offset != history-v.Size {
		t.Fatalf("clamped offset=%d, want %d", v.Offset, history-v.Size)
	}
	if start, end := v.Window(history); start != 0 || end != v.Size {
		t.Fatalf("oldest page window=[%d,%d), want [0,%d)", start, end, v.Size)
	}
	checkViewInvariants(t, v, history)
	if _, ok := session.AccessByName("回到最新"); !ok {
		t.Fatal("回到最新 button missing while panned")
	}
	clickControl(t, session, "回到最新")
	if proto.View().Offset != 0 {
		t.Fatalf("回到最新 did not reset offset: %+v", proto.View())
	}

	// Wheel zoom while paused anchors the sample under the pointer.
	drag(60)
	v = proto.View()
	if v.Offset == 0 {
		t.Fatal("paused drag did not move the window before anchored zoom")
	}
	start, end = v.Window(history)
	anchorIdx := float64(end) - 0.5*float64(v.Size)
	oldSize := v.Size
	if err := session.Scroll(gfx.ScrollEvent{X: plot.X + plot.Width*0.5, Y: cy, DeltaY: -200}); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	v = proto.View()
	if v.Size >= oldSize || !v.Zoomed {
		t.Fatalf("paused wheel zoom view=%+v, oldSize=%d", v, oldSize)
	}
	checkViewInvariants(t, v, history)
	newStart, newEnd := v.Window(history)
	fraction := (anchorIdx - float64(newStart)) / float64(newEnd-newStart)
	if math.Abs(fraction-0.5) > 0.02 {
		t.Fatalf("anchored sample drifted to fraction %.4f (window [%d,%d), anchor %.2f)", fraction, newStart, newEnd, anchorIdx)
	}

	// Resume returns to the latest sample and records the last pre-pause X as
	// the resume breakpoint; later data arrives live again.
	clickControl(t, session, "恢复实时")
	v = proto.View()
	if v.Paused || v.Offset != 0 {
		t.Fatalf("view after resume=%+v", v)
	}
	if v.ResumeBreakX != lastBeforePause {
		t.Fatalf("resume break X=%v, want last pre-pause sample %v", v.ResumeBreakX, lastBeforePause)
	}
	if _, ok := session.AccessByName("暂停回看"); !ok {
		t.Fatal("暂停回看 button missing after resume")
	}
	// No data arrives during pause, so the breakpoint is still the newest X;
	// appending fresh samples moves the live window past it.
	ingestDemo(t, proto, 100)
	frame(t, session)
	v = proto.View()
	if v.ResumeBreakX != lastBeforePause {
		t.Fatalf("resume break X changed after live data: %v", v.ResumeBreakX)
	}
	start, end = v.Window(proto.Buffer().Len())
	startX, _ := proto.Buffer().SampleAt(start, nil)
	endX, _ := proto.Buffer().SampleAt(end-1, nil)
	if !(v.ResumeBreakX >= startX && v.ResumeBreakX <= endX) {
		t.Fatalf("resume break X %v outside visible [%v,%v]", v.ResumeBreakX, startX, endX)
	}
	if end != proto.Buffer().Len() {
		t.Fatalf("live window end=%d after resume, want %d", end, proto.Buffer().Len())
	}
	checkClean(t, session)
}

func TestChannelVisibilityAndClearSemantics(t *testing.T) {
	proto, session, _ := setupData(t)
	for _, label := range []string{"通道 Sin", "通道 Cos", "通道 Pressure"} {
		if !mustCheckbox(t, session, label) {
			t.Fatalf("%s should start checked", label)
		}
	}
	clickControl(t, session, "通道 Cos")
	if mustCheckbox(t, session, "通道 Cos") {
		t.Fatal("clicking 通道 Cos did not uncheck it")
	}
	if proto.ChannelVisible(1) || len(proto.HiddenNames()) != 1 || proto.HiddenNames()[0] != "Cos" {
		t.Fatalf("visibility state wrong: visible=%v hidden=%v", proto.ChannelVisible(1), proto.HiddenNames())
	}
	clickControl(t, session, "通道 Cos")
	if !mustCheckbox(t, session, "通道 Cos") || !proto.ChannelVisible(1) {
		t.Fatal("clicking 通道 Cos again did not restore it")
	}

	// Hiding every channel paints an explicit message instead of lines.
	for _, label := range []string{"通道 Sin", "通道 Cos", "通道 Pressure"} {
		clickControl(t, session, label)
	}
	if len(proto.HiddenNames()) != 3 {
		t.Fatalf("hidden=%v, want all 3", proto.HiddenNames())
	}
	if !session.HasText("所有通道已隐藏") {
		t.Fatalf("all-hidden message missing; texts=%v", session.Texts())
	}

	// Clear resets samples, labels and parser issues but preserves visibility
	// by channel name and the pause state.
	clickControl(t, session, "通道 Cos") // show Cos again; Sin and Pressure stay hidden
	proto.SetLinePrefix(">")
	proto.Ingest([]byte(">Sin:1,Cos:2,Pressure:3\n>bad line\n"), demoNow+100)
	frame(t, session)
	if proto.Issues().Rejected != 1 {
		t.Fatalf("precondition: rejected=%d, want 1", proto.Issues().Rejected)
	}
	clickControl(t, session, "清空波形")
	if proto.Buffer().Len() != 0 || proto.Buffer().Channels() != 0 || proto.Buffer().Dropped() != 0 {
		t.Fatalf("after clear buffer len=%d channels=%d dropped=%d", proto.Buffer().Len(), proto.Buffer().Channels(), proto.Buffer().Dropped())
	}
	if got := proto.Issues(); got != (waveform.Issues{}) {
		t.Fatalf("after clear issues=%+v", got)
	}
	if v := proto.View(); v.Offset != 0 || v.Size != 5000 || v.Zoomed || v.ResumeBreakX != -1 {
		t.Fatalf("after clear view=%+v", v)
	}
	if len(proto.ChannelNames()) != 0 {
		t.Fatalf("after clear channels=%v", proto.ChannelNames())
	}
	if !session.HasText("空数据：尚未收到可解析的采样") {
		t.Fatalf("after clear empty state missing; texts=%v", session.Texts())
	}

	proto.SetLinePrefix("")
	proto.Ingest([]byte("Sin:4,Cos:5,Pressure:6\n"), demoNow+200)
	frame(t, session)
	names := proto.ChannelNames()
	if len(names) != 3 {
		t.Fatalf("channels after clear+data=%v", names)
	}
	// Cos was shown before clear, so all three are currently hidden except Cos.
	if proto.ChannelVisible(0) || !proto.ChannelVisible(1) || proto.ChannelVisible(2) {
		t.Fatalf("visibility not preserved by name across clear: sin=%v cos=%v pressure=%v",
			proto.ChannelVisible(0), proto.ChannelVisible(1), proto.ChannelVisible(2))
	}
	if mustCheckbox(t, session, "通道 Cos") != true || mustCheckbox(t, session, "通道 Sin") != false {
		t.Fatal("checkboxes after clear do not reflect preserved visibility")
	}

	// Pause survives clear; resuming an empty buffer has no breakpoint.
	clickControl(t, session, "暂停回看")
	clickControl(t, session, "清空波形")
	if !proto.View().Paused {
		t.Fatalf("clear reset the paused state: %+v", proto.View())
	}
	if _, ok := session.AccessByName("恢复实时"); !ok {
		t.Fatal("恢复实时 button missing after paused clear")
	}
	clickControl(t, session, "恢复实时")
	if proto.View().Paused || proto.View().ResumeBreakX != -1 {
		t.Fatalf("resume after empty clear view=%+v", proto.View())
	}
	checkClean(t, session)
}

func TestCursorReadoutMatchesActualSample(t *testing.T) {
	proto, session, plot := setupData(t)
	cx, cy := plot.X+plot.Width*0.25, plot.Y+plot.Height/2
	if err := session.Move(cx, cy); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	cursor := proto.Cursor()
	if !cursor.Active {
		t.Fatal("cursor not active after moving over the plot")
	}
	snap := proto.Snapshot()
	if cursor.Index < 0 || cursor.Index >= len(snap.X) {
		t.Fatalf("cursor index %d out of range %d", cursor.Index, len(snap.X))
	}
	if cursor.X != snap.X[cursor.Index] {
		t.Fatalf("cursor X=%v, sample X=%v", cursor.X, snap.X[cursor.Index])
	}
	if len(cursor.Values) != len(snap.Channels) {
		t.Fatalf("cursor values=%d, channels=%d", len(cursor.Values), len(snap.Channels))
	}
	for c := range snap.Channels {
		want := snap.Channels[c][cursor.Index]
		got := cursor.Values[c]
		if math.IsNaN(want) != math.IsNaN(got) || (!math.IsNaN(want) && math.Abs(got-want) > 1e-9) {
			t.Fatalf("cursor channel %d=%v, actual sample=%v", c, got, want)
		}
	}
	if !strings.Contains(cursor.Readout, "游标 ") || !strings.Contains(cursor.Readout, "Sin=") || !strings.Contains(cursor.Readout, "Cos=") || !strings.Contains(cursor.Readout, "Pressure=") {
		t.Fatalf("cursor readout=%q", cursor.Readout)
	}
	if !session.HasText(cursor.Readout) {
		t.Fatalf("cursor readout not painted accessibly: %q; texts=%v", cursor.Readout, session.Texts())
	}

	// Moving right selects a later actual sample; still a single cursor.
	firstIndex := cursor.Index
	if err := session.Move(plot.X+plot.Width*0.75, cy); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	cursor2 := proto.Cursor()
	if !cursor2.Active || cursor2.Index == firstIndex {
		t.Fatalf("cursor did not move: first=%d second=%d active=%v", firstIndex, cursor2.Index, cursor2.Active)
	}
	snap2 := proto.Snapshot()
	if cursor2.X != snap2.X[cursor2.Index] || cursor2.Values[0] != snap2.Channels[0][cursor2.Index] {
		t.Fatalf("moved cursor does not match sample: %+v", cursor2)
	}

	// Live data shifts indices but the cursor stays on the same sample time.
	oldX := cursor2.X
	oldIndex := cursor2.Index
	ingestDemo(t, proto, 100)
	frame(t, session)
	cursor3 := proto.Cursor()
	if !cursor3.Active {
		t.Fatal("cursor deactivated by live ingest")
	}
	if cursor3.X != oldX && math.Abs(cursor3.X-oldX) > 1e-6 {
		// The old sample may have fallen out of the window only after 5000 new
		// samples; with 100 it is still retained, so nearest should resolve to it.
		t.Fatalf("cursor jumped from X=%v to %v", oldX, cursor3.X)
	}
	// The ring is not full (12000 < 200000), so appending keeps the logical
	// index of the existing sample unchanged and the cursor stays on it.
	if cursor3.Index != oldIndex {
		t.Fatalf("cursor index after 100 live samples=%d, want %d", cursor3.Index, oldIndex)
	}

	// Leaving the plot deactivates the cursor and restores the idle readout.
	if err := session.Move(20, 20); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if proto.Cursor().Active {
		t.Fatal("cursor still active after leaving the plot")
	}
	if !session.HasText("游标：移动指针读取样本") {
		t.Fatalf("idle cursor readout missing; texts=%v", session.Texts())
	}
}

func TestKeyboardPausePanHomeEnd(t *testing.T) {
	proto, session, plot := setupData(t)
	cx, cy := plot.X+plot.Width/2, plot.Y+plot.Height/2
	if err := session.Click(cx, cy); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	node, ok := session.AccessByName("波形图")
	if !ok || !node.Focused {
		t.Fatalf("clicking the chart did not focus it: ok=%v focused=%v", ok, node.Focused)
	}

	if err := session.Keys("space"); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if !proto.View().Paused {
		t.Fatal("space did not pause the chart")
	}

	if err := session.Keys("left"); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if got := proto.View().Offset; got != 500 {
		t.Fatalf("left key offset=%d, want 500 (10%% of window)", got)
	}
	if err := session.Keys("left"); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if got := proto.View().Offset; got != 1000 {
		t.Fatalf("second left key offset=%d, want 1000", got)
	}
	if err := session.Keys("right"); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if got := proto.View().Offset; got != 500 {
		t.Fatalf("right key offset=%d, want 500", got)
	}
	if err := session.Keys("end"); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if got := proto.View().Offset; got != 0 {
		t.Fatalf("end key offset=%d, want 0", got)
	}

	// Zoom then Home resets both zoom and offset.
	checkViewInvariants(t, proto.View(), proto.Buffer().Len())
	if err := session.Keys("space"); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if proto.View().Paused {
		t.Fatal("space did not resume the chart")
	}
	if err := session.Scroll(gfx.ScrollEvent{X: cx, Y: cy, DeltaY: -200}); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	if !proto.View().Zoomed {
		t.Fatal("wheel zoom did not zoom before Home")
	}
	if err := session.Keys("home"); err != nil {
		t.Fatal(err)
	}
	frame(t, session)
	v := proto.View()
	if v.Zoomed || v.Size != 5000 || v.Offset != 0 {
		t.Fatalf("home did not reset zoom/offset: %+v", v)
	}
	checkClean(t, session)
}
