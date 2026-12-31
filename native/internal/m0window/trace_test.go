package m0window

import (
	"strings"
	"testing"
)

const sampleTrace = `viva trace: w1 open "KART G9" 1280x800
viva trace: w1 event pointer down
viva trace: w1 frame 1 reason=open passes=1 retries=0 paint=4.500ms publish=1.000ms instances=100 changed=100 labels=10 present=2.000ms input-to-present=3.000ms
viva trace: w1 frame 2 reason=timer passes=1 retries=0 paint=1.250ms publish=0.750ms instances=100 changed=1 labels=10 present=0.500ms present-interval=16.900ms
viva trace: w1 frame 3 reason=timer passes=2 retries=0 paint=20.000ms publish=2.000ms instances=100 changed=1 labels=10 present=0.400ms present-interval=18.000ms
viva trace: w1 event scroll up
viva trace: w1 frame 4 reason=invalidate passes=1 retries=0 paint=0.500ms publish=0.500ms instances=100 changed=1
viva trace: w1 close
`

func TestParseTraceSummarizesFrameWork(t *testing.T) {
	summary := ParseTrace(strings.NewReader(sampleTrace))
	if !summary.Available || summary.Frames != 4 {
		t.Fatalf("available=%v frames=%d", summary.Available, summary.Frames)
	}
	if !summary.Opened || !summary.Closed {
		t.Fatalf("opened=%v closed=%v", summary.Opened, summary.Closed)
	}
	if summary.Events != 2 {
		t.Fatalf("events = %d, want 2", summary.Events)
	}
	if summary.Paint.MaxMs < 19.99 || summary.Paint.MaxMs > 20.01 {
		t.Fatalf("paint max = %.4f, want 20", summary.Paint.MaxMs)
	}
	if summary.Publish.MaxMs < 1.99 || summary.Publish.MaxMs > 2.01 {
		t.Fatalf("publish max = %.4f, want 2", summary.Publish.MaxMs)
	}
	if summary.FrameWork.MaxMs < 21.99 || summary.FrameWork.MaxMs > 22.01 {
		t.Fatalf("frame work max = %.4f, want 22", summary.FrameWork.MaxMs)
	}
	if summary.FrameWork.MedianMs < 5.4 || summary.FrameWork.MedianMs > 5.6 {
		t.Fatalf("frame work median = %.4f, want 5.5 (nearest-rank n*50/100 of [1,2,5.5,22])", summary.FrameWork.MedianMs)
	}
	if summary.Present.MaxMs < 1.99 || summary.Present.MaxMs > 2.01 {
		t.Fatalf("present max = %.4f, want 2", summary.Present.MaxMs)
	}
	if summary.PresentInterval.MaxMs < 17.99 || summary.PresentInterval.MaxMs > 18.01 {
		t.Fatalf("present interval max = %.4f, want 18", summary.PresentInterval.MaxMs)
	}
	if summary.MissingPresent != 1 {
		t.Fatalf("missing present = %d, want 1", summary.MissingPresent)
	}
	if summary.PassesMax != 2 {
		t.Fatalf("passes max = %d, want 2", summary.PassesMax)
	}
}

func TestParseTraceEmptyAndMissingPresent(t *testing.T) {
	empty := ParseTrace(strings.NewReader(""))
	if empty.Available || empty.Frames != 0 {
		t.Fatalf("empty trace available=%v frames=%d", empty.Available, empty.Frames)
	}
	withoutPresent := ParseTrace(strings.NewReader(sampleTrace))
	if withoutPresent.Frames != 4 || withoutPresent.Present.Trials != 3 {
		t.Fatalf("present trials = %d, frames = %d", withoutPresent.Present.Trials, withoutPresent.Frames)
	}
}
