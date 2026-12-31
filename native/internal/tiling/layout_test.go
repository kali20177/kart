package tiling_test

import (
	"testing"

	"github.com/kali20177/kart/native/internal/tiling"
)

// closeEnough compares geometry with a tolerance far below one logical pixel.
func closeEnough(t *testing.T, what string, got, want float64) {
	t.Helper()
	const eps = 0.01
	if diff := got - want; diff > eps || diff < -eps {
		t.Fatalf("%s = %.3f, want %.3f", what, got, want)
	}
}

func TestDefaultLayoutIsRecursiveBinarySplitWithThreePanels(t *testing.T) {
	l := tiling.Default()

	if got := l.VisiblePanels(); len(got) != 3 || got[0] != tiling.Messages || got[1] != tiling.Waveform || got[2] != tiling.Terminal {
		t.Fatalf("default visible panels = %v, want [messages waveform terminal]", got)
	}

	// Default: messages takes the left main area; waveform sits top-right and
	// terminal bottom-right, produced by two recursive splits (left/right then
	// top/bottom inside the right child).
	geo := l.Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	if len(geo.Panels) != 3 || len(geo.Dividers) != 2 {
		t.Fatalf("geometry has %d panels and %d dividers, want 3 and 2", len(geo.Panels), len(geo.Dividers))
	}
	msg := geo.Panels[0]
	if msg.Panel != tiling.Messages {
		t.Fatalf("first panel = %s, want messages", msg.Panel)
	}
	// left width = 0.55 * (960 - 8) = 523.6; full height 588.
	closeEnough(t, "messages x", msg.Rect.X, 0)
	closeEnough(t, "messages y", msg.Rect.Y, 0)
	closeEnough(t, "messages w", msg.Rect.W, 523.6)
	closeEnough(t, "messages h", msg.Rect.H, 588)

	wave := geo.Panels[1]
	term := geo.Panels[2]
	if wave.Panel != tiling.Waveform || term.Panel != tiling.Terminal {
		t.Fatalf("right column panels = %s, %s; want waveform, terminal", wave.Panel, term.Panel)
	}
	// right column starts at 523.6 + 8 = 531.6, width 428.4; top height 0.5*(588-8)=290.
	closeEnough(t, "waveform x", wave.Rect.X, 531.6)
	closeEnough(t, "waveform y", wave.Rect.Y, 0)
	closeEnough(t, "waveform w", wave.Rect.W, 428.4)
	closeEnough(t, "waveform h", wave.Rect.H, 290)
	closeEnough(t, "terminal x", term.Rect.X, 531.6)
	closeEnough(t, "terminal y", term.Rect.Y, 298)
	closeEnough(t, "terminal w", term.Rect.W, 428.4)
	closeEnough(t, "terminal h", term.Rect.H, 290)

	// Dividers: the left/right one is a vertical bar spanning the area; the
	// top/bottom one is a horizontal bar inside the right column.
	d0, d1 := geo.Dividers[0], geo.Dividers[1]
	if d0.Axis != tiling.AxisHorizontal || d1.Axis != tiling.AxisVertical {
		t.Fatalf("divider axes = %s, %s; want horizontal, vertical", d0.Axis, d1.Axis)
	}
	closeEnough(t, "root divider x", d0.Rect.X, 523.6)
	closeEnough(t, "root divider y", d0.Rect.Y, 0)
	closeEnough(t, "root divider w", d0.Rect.W, 8)
	closeEnough(t, "root divider h", d0.Rect.H, 588)
	closeEnough(t, "right divider x", d1.Rect.X, 531.6)
	closeEnough(t, "right divider y", d1.Rect.Y, 290)
	closeEnough(t, "right divider w", d1.Rect.W, 428.4)
	closeEnough(t, "right divider h", d1.Rect.H, 8)
}

func TestDraggingDividerUpdatesRatioAndClampsToMinimumSizes(t *testing.T) {
	l := tiling.Default()
	const span, th = 960.0, tiling.DividerThickness
	const avail = span - th // 952

	// Dragging the root (left/right) divider right by 100px grows messages.
	got := l.DragRatio("root", 0.55, 100, span, th)
	closeEnough(t, "ratio after +100px", got, 0.55+100/avail)

	// Dragging far left stops where the messages panel reaches its minimum
	// width; the waveform/terminal column keeps the rest (>= its minimum).
	got = l.DragRatio("root", 0.55, -10000, span, th)
	closeEnough(t, "ratio at left minimum", got, tiling.MinPanelWidth/avail)
	got = l.DragRatio("root", 0.55, 10000, span, th)
	closeEnough(t, "ratio at right minimum", got, (avail-tiling.MinPanelWidth)/avail)

	// The vertical divider inside the right column: drag down grows waveform,
	// and stops when terminal reaches its minimum height.
	got = l.DragRatio("right", 0.5, 100, 588, th)
	closeEnough(t, "ratio after +100px down", got, 0.5+100/(588-th))
	got = l.DragRatio("right", 0.5, -10000, 588, th)
	closeEnough(t, "ratio at top minimum", got, tiling.MinPanelHeight/(588-th))
	got = l.DragRatio("right", 0.5, 10000, 588, th)
	closeEnough(t, "ratio at bottom minimum", got, (588-th-tiling.MinPanelHeight)/(588-th))

	// Unknown split IDs leave the ratio alone.
	if got := l.DragRatio("missing", 0.4, 50, span, th); got != 0.4 {
		t.Fatalf("unknown split ratio = %v, want unchanged 0.4", got)
	}
}

func TestSetRatioStoresPreferenceAndGeometryClampsWithoutForgettingIt(t *testing.T) {
	l := tiling.Default()
	if !l.SetRatio("root", 0.7) {
		t.Fatal("SetRatio(root, 0.7) = false, want true")
	}
	r, ok := l.SplitRatio("root")
	if !ok || r != 0.7 {
		t.Fatalf("SplitRatio(root) = %v, %v; want 0.7, true", r, ok)
	}
	if l.SetRatio("root", 0) || l.SetRatio("root", 1) || l.SetRatio("root", -1) || l.SetRatio("nope", 0.5) {
		t.Fatal("SetRatio accepted a non-ratio or unknown split")
	}

	// In a 960px area the preference 0.7 gives messages 0.7*952=666.4px.
	geo := l.Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	closeEnough(t, "messages width at 960", geo.Panels[0].Rect.W, 0.7*952)

	// In a 400px area the right side must keep its 180px minimum, so the
	// drawn split clamps to 392-180=212px...
	geo = l.Geometry(tiling.Rect{X: 0, Y: 0, W: 400, H: 588}, tiling.DividerThickness)
	closeEnough(t, "messages width at 400", geo.Panels[0].Rect.W, 400-tiling.DividerThickness-tiling.MinPanelWidth)
	if r, _ := l.SplitRatio("root"); r != 0.7 {
		t.Fatalf("drawing in a narrow area mutated the preference to %v", r)
	}
	// ...and the preferred 0.7 comes back when the area grows again.
	geo = l.Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	closeEnough(t, "messages width back at 960", geo.Panels[0].Rect.W, 0.7*952)
}

func TestClosingHidesAndCollapsesButKeepsTheSlotForReopen(t *testing.T) {
	l := tiling.Default()
	// Move the root divider away from its default so we can prove reopening
	// returns to the retained slot and ratio, not to a hard-coded default.
	if !l.SetRatio("root", 0.7) {
		t.Fatal("SetRatio failed")
	}
	before := l.Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)

	if !l.Close(tiling.Waveform) || l.Close(tiling.Waveform) {
		t.Fatal("Close(waveform) should return true once and false when already closed")
	}
	if got := l.VisiblePanels(); len(got) != 2 || got[0] != tiling.Messages || got[1] != tiling.Terminal {
		t.Fatalf("visible after closing waveform = %v", got)
	}
	if got := l.ClosedPanels(); len(got) != 1 || got[0] != tiling.Waveform {
		t.Fatalf("closed after closing waveform = %v", got)
	}
	geo := l.Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	if len(geo.Panels) != 2 || len(geo.Dividers) != 1 {
		t.Fatalf("geometry with waveform closed: %d panels, %d dividers; want 2, 1", len(geo.Panels), len(geo.Dividers))
	}
	term := geo.Panels[1]
	closeEnough(t, "terminal takes the whole right column x", term.Rect.X, before.Panels[0].Rect.W+tiling.DividerThickness)
	closeEnough(t, "terminal takes the whole right column h", term.Rect.H, 588)
	// The hidden split keeps its ratio preference but has no draggable divider.
	if r, _ := l.SplitRatio("right"); r != 0.5 {
		t.Fatalf("closing changed the hidden split ratio to %v", r)
	}
	if got := l.DragRatio("right", 0.5, 100, 588, tiling.DividerThickness); got != 0.5 {
		t.Fatalf("dragging a collapsed split = %v, want unchanged 0.5", got)
	}

	// Closing the rest leaves the empty state: no panels, no dividers.
	l.Close(tiling.Messages)
	l.Close(tiling.Terminal)
	if got := l.VisiblePanels(); len(got) != 0 {
		t.Fatalf("visible after closing all = %v", got)
	}
	if l.Active() != "" {
		t.Fatalf("active after closing all = %q, want empty", l.Active())
	}
	geo = l.Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	if len(geo.Panels) != 0 || len(geo.Dividers) != 0 {
		t.Fatalf("empty geometry has %d panels, %d dividers", len(geo.Panels), len(geo.Dividers))
	}

	// Reopening waveform shows it again at its agreed tree slot (right column,
	// top) with the retained ratio: identical to the pre-close geometry once
	// all three are open again.
	if !l.Reopen(tiling.Waveform) || l.Reopen(tiling.Waveform) {
		t.Fatal("Reopen(waveform) should return true once and false when already open")
	}
	l.Reopen(tiling.Messages)
	l.Reopen(tiling.Terminal)
	after := l.Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	if len(after.Panels) != 3 || len(after.Dividers) != 2 {
		t.Fatalf("geometry after reopen: %d panels, %d dividers; want 3, 2", len(after.Panels), len(after.Dividers))
	}
	for i := range before.Panels {
		if before.Panels[i].Panel != after.Panels[i].Panel || before.Panels[i].Rect != after.Panels[i].Rect {
			t.Fatalf("panel %d changed after close/reopen: before %+v after %+v", i, before.Panels[i], after.Panels[i])
		}
	}
	for i := range before.Dividers {
		if before.Dividers[i] != after.Dividers[i] {
			t.Fatalf("divider %d changed after close/reopen: before %+v after %+v", i, before.Dividers[i], after.Dividers[i])
		}
	}

	// Only one visible panel: it takes the whole area (both splits collapse).
	l.Close(tiling.Waveform)
	l.Close(tiling.Terminal)
	geo = l.Geometry(tiling.Rect{X: 0, Y: 0, W: 960, H: 588}, tiling.DividerThickness)
	if len(geo.Panels) != 1 || geo.Panels[0].Panel != tiling.Messages {
		t.Fatalf("only messages visible: %+v", geo.Panels)
	}
	if geo.Panels[0].Rect != (tiling.Rect{X: 0, Y: 0, W: 960, H: 588}) {
		t.Fatalf("sole visible panel rect = %+v, want the whole area", geo.Panels[0].Rect)
	}
	if l.Close(tiling.Unknown) || l.Reopen(tiling.Unknown) {
		t.Fatal("unknown panel IDs must be refused")
	}
}

func TestActiveBlockFollowsVisibilityRules(t *testing.T) {
	l := tiling.Default()
	if l.Active() != tiling.Messages {
		t.Fatalf("default active = %q, want messages", l.Active())
	}
	if !l.SetActive(tiling.Waveform) || l.Active() != tiling.Waveform {
		t.Fatalf("SetActive(waveform) failed: active=%q", l.Active())
	}
	if l.SetActive(tiling.Unknown) {
		t.Fatal("SetActive accepted an unknown panel")
	}
	// Closing a panel that is not active leaves the active block alone.
	l.SetActive(tiling.Messages)
	l.Close(tiling.Terminal)
	if l.Active() != tiling.Messages {
		t.Fatalf("closing an inactive panel moved active to %q", l.Active())
	}
	// Closing the active panel moves active to the next visible panel in tree
	// order; with no later visible panel it falls back to the previous one.
	if !l.Close(tiling.Messages) || l.Active() != tiling.Waveform {
		t.Fatalf("closing active messages: active=%q, want waveform", l.Active())
	}
	if !l.Close(tiling.Waveform) || l.Active() != "" {
		t.Fatalf("closing the last visible panel: active=%q, want empty", l.Active())
	}
	if l.SetActive(tiling.Messages) {
		t.Fatal("SetActive succeeded while every panel is closed")
	}
	if !l.Reopen(tiling.Terminal) || l.Active() != tiling.Terminal {
		t.Fatalf("reopening terminal: active=%q, want terminal", l.Active())
	}
	l.SetActive(tiling.Messages) // hidden panel cannot be active
	if l.Active() != tiling.Terminal {
		t.Fatalf("SetActive on a hidden panel changed active to %q", l.Active())
	}
}

func TestResetRestoresTheDefaultLayout(t *testing.T) {
	l := tiling.Default()
	l.SetRatio("root", 0.25)
	l.Close(tiling.Waveform)
	l.SetActive(tiling.Terminal)
	l.Reset()
	if got := l.String(); got != tiling.Default().String() {
		t.Fatalf("Reset layout = %s, want default %s", got, tiling.Default().String())
	}
	if l.Active() != tiling.Messages {
		t.Fatalf("Reset active = %q, want messages", l.Active())
	}
}
