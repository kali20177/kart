package m0probeui_test

import (
	"testing"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"github.com/kali20177/kart/native/internal/m0probeui"
)

func TestNewLoadsCombinedM0Workloads(t *testing.T) {
	p := m0probeui.New()
	defer p.Close()
	if p.Messages() == nil || p.Messages().Len() != 5000 {
		t.Fatalf("messages = %v", p.Messages())
	}
	if p.Waveform() == nil || p.Waveform().Len() != 200000 || p.Waveform().Channels() != 3 {
		t.Fatalf("waveform = %v", p.Waveform())
	}
	snap := p.Terminal().Snapshot()
	if snap.ScrollbackLen != 5000 {
		t.Fatalf("terminal scrollback = %d, want 5000", snap.ScrollbackLen)
	}
}

func TestDriverPaintsThreePanesAndVirtualScrollsFiveThousandMessages(t *testing.T) {
	p := m0probeui.New()
	defer p.Close()
	driver, err := vivaapp.NewDriver(m0probeui.NewConfig(p), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	for i := 0; i < 3; i++ {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	hitRect := func(label string) gfx.Rect {
		t.Helper()
		for _, h := range driver.Snapshot().Hits {
			if h.Label == label && !h.IsLabel {
				return h.Bounds
			}
		}
		t.Fatalf("no painted hit labelled %q", label)
		return gfx.Rect{}
	}
	msg := hitRect("消息列表")
	wave := hitRect("波形图")
	term := hitRect("终端")
	for name, r := range map[string]gfx.Rect{"消息列表": msg, "波形图": wave, "终端": term} {
		if r.Width < 200 || r.Height < 100 {
			t.Fatalf("%s bounds too small: %+v", name, r)
		}
	}

	// The list draws only the visible rows, not all 5000 messages.
	p.ScrollTo(0)
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	first, count := p.VisibleRange()
	if first != 0 || count < 5 || count > 60 {
		t.Fatalf("VisibleRange at top = (%d,%d), want first 0 and a virtualized count", first, count)
	}
	if p.DrawnRows() != count {
		t.Fatalf("DrawnRows = %d, visible count = %d", p.DrawnRows(), count)
	}

	// A wheel notch over the message pane scrolls the list and repaints it.
	if err := driver.Scroll(gfx.ScrollEvent{
		X: msg.X + msg.Width/2, Y: msg.Y + msg.Height/2, DeltaY: 240,
	}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if p.ScrollRow() <= 0 {
		t.Fatalf("ScrollRow after wheel = %d, want > 0", p.ScrollRow())
	}
	first, count = p.VisibleRange()
	if first != p.ScrollRow() || count > 60 {
		t.Fatalf("after scroll VisibleRange=(%d,%d), ScrollRow=%d", first, count, p.ScrollRow())
	}

	// A huge wheel delta clamps to the end, where the last message is visible.
	if err := driver.Scroll(gfx.ScrollEvent{
		X: msg.X + msg.Width/2, Y: msg.Y + msg.Height/2, DeltaY: 10_000_000,
	}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	first, count = p.VisibleRange()
	if first != p.MaxScroll() || first+count != 5000 {
		t.Fatalf("at end: first=%d count=%d maxScroll=%d, want first+count=5000", first, count, p.MaxScroll())
	}
	if p.DrawnRows() > 60 {
		t.Fatalf("DrawnRows at end = %d, virtual list drew too many rows", p.DrawnRows())
	}
}

func TestScrollToClampsAndRendersLastMessage(t *testing.T) {
	p := m0probeui.New()
	defer p.Close()
	driver, err := vivaapp.NewDriver(m0probeui.NewConfig(p), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	p.ScrollTo(-10)
	if p.ScrollRow() != 0 {
		t.Fatalf("ScrollTo(-10) -> %d, want 0", p.ScrollRow())
	}
	p.ScrollTo(999999)
	if p.ScrollRow() != p.MaxScroll() {
		t.Fatalf("ScrollTo(999999) -> %d, want MaxScroll=%d", p.ScrollRow(), p.MaxScroll())
	}
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	first, count := p.VisibleRange()
	if first != p.MaxScroll() || first+count != 5000 {
		t.Fatalf("VisibleRange = (%d,%d), maxScroll=%d", first, count, p.MaxScroll())
	}

}
