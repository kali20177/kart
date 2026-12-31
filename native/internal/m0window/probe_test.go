package m0window_test

import (
	"sync"
	"testing"

	vivaapp "github.com/vivaui/viva/app"

	"github.com/kali20177/kart/native/internal/m0probe"
	"github.com/kali20177/kart/native/internal/m0window"
)

func TestNewLoadsResidentWaveformAndTerminal(t *testing.T) {
	p := m0window.New()
	defer p.Close()
	if got := p.Waveform().Len(); got != 200000 {
		t.Fatalf("waveform len = %d, want 200000", got)
	}
	if got := p.Waveform().Channels(); got != 3 {
		t.Fatalf("waveform channels = %d, want 3", got)
	}
	snap := p.Terminal().Snapshot()
	if snap.ScrollbackLen != 5000 {
		t.Fatalf("terminal scrollback = %d, want 5000", snap.ScrollbackLen)
	}
	if c := p.Conservation(); c.FedBytes != 0 || c.Frames != 0 || !c.ConservationOK {
		t.Fatalf("initial conservation = %+v", c)
	}
}

func TestFeedAccountsEveryByteAndPolicyDrops(t *testing.T) {
	p := m0window.New()
	defer p.Close()
	gen := m0probe.NewLineStream(1)
	waveTotalBefore := p.Waveform().Total()
	var total int64
	for i := 0; i < 50; i++ {
		batch := make([]byte, 20971)
		gen.Fill(batch)
		p.Feed(batch, m0probe.SyntheticEpochMs+int64(i)*20)
		total += int64(len(batch))
	}
	c := p.Conservation()
	if c.FedBytes != total {
		t.Fatalf("fed = %d, want %d", c.FedBytes, total)
	}
	if !c.ConservationOK {
		t.Fatalf("conservation not ok: %+v", c)
	}
	if c.UnexpectedLostBytes != 0 {
		t.Fatalf("unexpected lost = %d, want 0", c.UnexpectedLostBytes)
	}
	if c.Frames == 0 || c.RetainedFrames != 5000 {
		t.Fatalf("frames=%d retained=%d, want >0 and 5000", c.Frames, c.RetainedFrames)
	}
	if c.EvictedBytes <= 0 || c.EvictedFrames <= 0 {
		t.Fatalf("expected declared ring evictions, got evicted bytes=%d frames=%d", c.EvictedBytes, c.EvictedFrames)
	}
	if c.PolicyDroppedBytes != c.EvictedBytes+c.OverlongDropBytes {
		t.Fatalf("policy dropped = %d, want %d", c.PolicyDroppedBytes, c.EvictedBytes+c.OverlongDropBytes)
	}
	if p.Waveform().Total() <= waveTotalBefore {
		t.Fatalf("waveform total did not grow: %d", p.Waveform().Total())
	}
	if got := p.Terminal().Snapshot().ScrollbackLen; got != 5000 {
		t.Fatalf("terminal scrollback after feed = %d, want 5000", got)
	}
	if h := p.FeedHandlerSummary(); h.Trials != 50 {
		t.Fatalf("feed handler trials = %d, want 50", h.Trials)
	}
}

func TestOverlongFrameIsCountedNotLost(t *testing.T) {
	p := m0window.New()
	defer p.Close()
	raw := make([]byte, 70001)
	for i := range raw[:70000] {
		raw[i] = 'a'
	}
	raw[70000] = '\n'
	p.Feed(raw, m0probe.SyntheticEpochMs)
	c := p.Conservation()
	if c.OverlongDrops != 1 || c.OverlongDropBytes != int64(len(raw)) {
		t.Fatalf("overlong drops=%d bytes=%d, want 1/%d", c.OverlongDrops, c.OverlongDropBytes, len(raw))
	}
	if !c.ConservationOK || c.UnexpectedLostBytes != 0 {
		t.Fatalf("conservation = %+v", c)
	}
}

func TestHeadlessDriverPaintsLiveProbeAndHeartbeats(t *testing.T) {
	p := m0window.New()
	defer p.Close()
	gen := m0probe.NewLineStream(7)
	batch := make([]byte, 20971)
	gen.Fill(batch)
	p.Feed(batch, m0probe.SyntheticEpochMs)

	driver, err := vivaapp.NewDriver(m0window.NewConfig(p), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	for i := 0; i < 3; i++ {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	stats := p.PaintStats()
	if stats.Paints < 3 {
		t.Fatalf("paints = %d, want >= 3", stats.Paints)
	}
	if stats.MessagesDrawn < 5 || stats.MessagesDrawn > 40 {
		t.Fatalf("messages drawn = %d, want a virtualized window (stats=%+v)", stats.MessagesDrawn, stats)
	}
	if stats.WaveBuckets == 0 {
		t.Fatal("waveform drew no buckets")
	}
	if stats.TerminalRows == 0 {
		t.Fatal("terminal drew no rows")
	}
	samples := p.HeartbeatSamples()
	if len(samples) < 3 {
		t.Fatalf("heartbeat samples = %d, want >= 3", len(samples))
	}
	if samples[len(samples)-1].PageMs <= 0 {
		t.Fatalf("last page duration = %v", samples[len(samples)-1].PageMs)
	}
	hit := func(label string) bool {
		for _, h := range driver.Snapshot().Hits {
			if h.Label == label && !h.IsLabel {
				return true
			}
		}
		return false
	}
	for _, label := range []string{"消息列表", "波形图", "终端"} {
		if !hit(label) {
			t.Fatalf("missing painted control %q", label)
		}
	}
	if !p.ReadyClosed() {
		t.Fatal("ready channel should be closed after the first paint")
	}
}

func TestConcurrentFeedAndPaintKeepsConservation(t *testing.T) {
	p := m0window.New()
	defer p.Close()
	driver, err := vivaapp.NewDriver(m0window.NewConfig(p), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		gen := m0probe.NewLineStream(3)
		for i := 0; i < 100; i++ {
			batch := make([]byte, 20971)
			gen.Fill(batch)
			p.Feed(batch, m0probe.SyntheticEpochMs+int64(i)*20)
		}
	}()
	for i := 0; i < 30; i++ {
		if err := driver.Paint(); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
	c := p.Conservation()
	if !c.ConservationOK || c.UnexpectedLostBytes != 0 {
		t.Fatalf("conservation = %+v", c)
	}
	if c.FedBytes != 100*20971 {
		t.Fatalf("fed = %d, want %d", c.FedBytes, 100*20971)
	}
}
