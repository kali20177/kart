package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/kali20177/kart/native/internal/m0soak"
)

func readFinalForTest(t *testing.T, dir string) m0soak.Final {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, m0soak.FinalFile))
	if err != nil {
		t.Fatalf("read final: %v", err)
	}
	var f m0soak.Final
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("parse final: %v", err)
	}
	return f
}

func TestSoakShortRunWritesSamplesAndFinal(t *testing.T) {
	dir := t.TempDir()
	err := runSoak([]string{
		"-duration", "600ms",
		"-interval", "10ms",
		"-rate", "1048576",
		"-sample-every", "100ms",
		"-out-dir", dir,
		"-load-terminal", "false",
		"-waveform-churn", "50",
		"-progress-every", "0",
		"-heap-profile-every", "0",
	})
	if err != nil {
		t.Fatalf("runSoak: %v", err)
	}
	final := readFinalForTest(t, dir)
	if final.Status != "complete" {
		t.Fatalf("final status = %q, want complete (error=%q)", final.Status, final.Error)
	}
	if final.TicksCompleted != 60 || final.ScheduledTicks != 60 {
		t.Fatalf("ticks = %d/%d, want 60/60", final.TicksCompleted, final.ScheduledTicks)
	}
	if !final.ConservationOK || final.UnexpectedLostBytes != 0 {
		t.Fatalf("conservation = %v unexpected=%d", final.ConservationOK, final.UnexpectedLostBytes)
	}
	if final.FedBytes != final.Framing.FramedBytes+final.Framing.OverlongDropBytes+final.Framing.PendingBytes {
		t.Fatalf("byte conservation broken: fed=%d framed=%d overlong=%d pending=%d",
			final.FedBytes, final.Framing.FramedBytes, final.Framing.OverlongDropBytes, final.Framing.PendingBytes)
	}
	if final.ActualSeconds < 0.55 {
		t.Fatalf("actual seconds = %v, want >= 0.55 for a 600ms real-time run", final.ActualSeconds)
	}
	if len(final.HeapProfiles) == 0 || final.HeapProfiles[len(final.HeapProfiles)-1] != m0soak.HeapProfileFile {
		t.Fatalf("heap profiles = %v, want final %s", final.HeapProfiles, m0soak.HeapProfileFile)
	}
	if info, err := os.Stat(filepath.Join(dir, m0soak.HeapProfileFile)); err != nil || info.Size() == 0 {
		t.Fatalf("heap profile stat: %v size=%v", err, info)
	}
	if final.FinalSample.Kind != "final" || final.FinalSample.Seq == 0 {
		t.Fatalf("final sample kind=%q seq=%d", final.FinalSample.Kind, final.FinalSample.Seq)
	}
	if final.FinalSample.WaveformPoints != 200000 || final.FinalSample.WaveformChannels != 3 {
		t.Fatalf("waveform resident = %d points / %d channels, want 200000/3", final.FinalSample.WaveformPoints, final.FinalSample.WaveformChannels)
	}
	if final.FinalSample.WaveformTotalAppended <= 250000 {
		t.Fatalf("waveform appended = %d, want > 250000 with churn", final.FinalSample.WaveformTotalAppended)
	}
	if final.FinalSample.FedBytes != final.FedBytes || final.FinalSample.StoreLen != 5000 {
		t.Fatalf("final sample fed=%d store=%d, want %d/5000", final.FinalSample.FedBytes, final.FinalSample.StoreLen, final.FedBytes)
	}

	summary, err := m0soak.Summarize(dir, "false")
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
	if summary.Complete8h || summary.Status != "complete_shorter_than_8h" {
		t.Fatalf("summary status=%q complete8h=%v, want complete_shorter_than_8h/false", summary.Status, summary.Complete8h)
	}
	if summary.SampleCount < 3 || summary.MalformedLines != 0 {
		t.Fatalf("samples=%d malformed=%d, want >=3/0", summary.SampleCount, summary.MalformedLines)
	}
	if !summary.Gate.ConservationOK || summary.Gate.UnexpectedLostBytes != 0 {
		t.Fatalf("summary conservation = %+v", summary.Gate)
	}
}

func TestSoakSIGTERMStopsGracefullyAndSummaryReadsPartialRun(t *testing.T) {
	dir := t.TempDir()
	done := make(chan error, 1)
	go func() {
		done <- runSoak([]string{
			"-duration", "30s",
			"-interval", "10ms",
			"-rate", "1048576",
			"-sample-every", "150ms",
			"-out-dir", dir,
			"-load-terminal", "false",
			"-waveform-churn", "10",
			"-progress-every", "0",
			"-heap-profile-every", "0",
		})
	}()
	metaPath := filepath.Join(dir, m0soak.MetaFile)
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(metaPath); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("soak-meta.json was not written within 10s")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runSoak after SIGTERM: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("runSoak did not stop within 10s of SIGTERM")
	}
	final := readFinalForTest(t, dir)
	if final.Status != "stopped" {
		t.Fatalf("final status = %q, want stopped", final.Status)
	}
	if final.ActualSeconds >= 30 || !final.ConservationOK {
		t.Fatalf("final actual=%v conservation=%v, want <30s and conserved", final.ActualSeconds, final.ConservationOK)
	}
	summary, err := m0soak.Summarize(dir, "false")
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
	if summary.Status != "stopped" || summary.Complete8h {
		t.Fatalf("summary status=%q complete8h=%v, want stopped/false", summary.Status, summary.Complete8h)
	}
	if summary.SampleCount < 2 {
		t.Fatalf("samples = %d, want >= 2", summary.SampleCount)
	}
}

func TestCumulativeBytesHandles8HoursWithoutOverflow(t *testing.T) {
	ticks := int64(8 * time.Hour / (20 * time.Millisecond))
	got := cumulativeBytes(1<<20, 20*time.Millisecond, ticks)
	want := int64(8*3600) * (1 << 20)
	if got != want {
		t.Fatalf("8h planned bytes = %d, want %d (naive rate*elapsedNs overflows int64)", got, want)
	}
	if got := cumulativeBytes(1<<20, 20*time.Millisecond, 3000); got != 60*(1<<20) {
		t.Fatalf("60s cumulative bytes = %d, want %d", got, int64(60<<20))
	}
}

func TestParsePSTimeAcceptsCommonFormats(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"0:02.22", 2.22, true},
		{"12:34.50", 754.5, true},
		{"1:02:03", 3723, true},
		{"1-02:03:04", 93784, true},
		{"", 0, false},
		{"nonsense", 0, false},
	}
	for _, c := range cases {
		got, ok := parsePSTime(c.in)
		if ok != c.ok || (ok && absFloat(got-c.want) > 1e-9) {
			t.Fatalf("parsePSTime(%q) = %v, %v; want %v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
