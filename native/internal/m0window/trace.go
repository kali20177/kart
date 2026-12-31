package m0window

import (
	"bufio"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/kali20177/kart/native/internal/m0probe"
)

// TraceSummary is what VIVA_TRACE=1 reported for the probe window. paint and
// publish are window-thread work; present is time from handover to the
// platform acknowledging presentation and includes waiting for the display,
// so it is reported separately and never counted as window-thread block.
type TraceSummary struct {
	Available        bool                    `json:"available"`
	Lines            int                     `json:"lines"`
	Frames           int                     `json:"frames"`
	Events           int                     `json:"events"`
	Opened           bool                    `json:"opened"`
	Closed           bool                    `json:"closed"`
	Paint            m0probe.DurationSummary `json:"paint"`
	Publish          m0probe.DurationSummary `json:"publish"`
	FrameWork        m0probe.DurationSummary `json:"frame_work_paint_plus_publish"`
	Present          m0probe.DurationSummary `json:"present"`
	PresentInterval  m0probe.DurationSummary `json:"present_interval"`
	InputToPresent   m0probe.DurationSummary `json:"input_to_present"`
	MissingPresent   int                     `json:"missing_present"`
	PassesMax        int                     `json:"passes_max"`
	FirstFrameReason string                  `json:"first_frame_reason"`
}

// ParseTrace reads VIVA_TRACE=1 lines from r (one window is expected; lines
// from additional windows are aggregated) and summarizes frame work.
func ParseTrace(r io.Reader) TraceSummary {
	var sum TraceSummary
	paint := make([]time.Duration, 0, 1024)
	publish := make([]time.Duration, 0, 1024)
	work := make([]time.Duration, 0, 1024)
	present := make([]time.Duration, 0, 1024)
	interval := make([]time.Duration, 0, 1024)
	inputToPresent := make([]time.Duration, 0, 1024)
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "viva trace: ") {
			continue
		}
		sum.Lines++
		sum.Available = true
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		switch fields[3] {
		case "open":
			sum.Opened = true
		case "close":
			sum.Closed = true
		case "event":
			sum.Events++
		case "frame":
			if len(fields) < 5 {
				continue
			}
			sum.Frames++
			var paintMs, publishMs float64
			var havePresent bool
			for _, tok := range fields[5:] {
				key, value, ok := strings.Cut(tok, "=")
				if !ok {
					continue
				}
				switch key {
				case "reason":
					if sum.FirstFrameReason == "" {
						sum.FirstFrameReason = value
					}
				case "passes":
					if n, err := strconv.Atoi(value); err == nil && n > sum.PassesMax {
						sum.PassesMax = n
					}
				case "paint":
					if v, ok := parseMs(value); ok {
						paintMs = v
						paint = append(paint, msDuration(v))
					}
				case "publish":
					if v, ok := parseMs(value); ok {
						publishMs = v
						publish = append(publish, msDuration(v))
					}
				case "present":
					if v, ok := parseMs(value); ok {
						havePresent = true
						present = append(present, msDuration(v))
					}
				case "present-interval":
					if v, ok := parseMs(value); ok {
						interval = append(interval, msDuration(v))
					}
				case "input-to-present":
					if v, ok := parseMs(value); ok {
						inputToPresent = append(inputToPresent, msDuration(v))
					}
				}
			}
			if !havePresent {
				sum.MissingPresent++
			}
			work = append(work, msDuration(paintMs+publishMs))
		}
	}
	sum.Paint = m0probe.SummarizeDurations(paint)
	sum.Publish = m0probe.SummarizeDurations(publish)
	sum.FrameWork = m0probe.SummarizeDurations(work)
	sum.Present = m0probe.SummarizeDurations(present)
	sum.PresentInterval = m0probe.SummarizeDurations(interval)
	sum.InputToPresent = m0probe.SummarizeDurations(inputToPresent)
	return sum
}

func parseMs(value string) (float64, bool) {
	value = strings.TrimSuffix(value, "ms")
	v, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func msDuration(ms float64) time.Duration {
	return time.Duration(ms * float64(time.Millisecond))
}
