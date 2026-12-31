package waveform

import "math"

// Issues is the parse health snapshot shown to the user. Rejected, truncated
// and unmarked lines are counted separately so a missed marker is not mistaken
// for a malformed marked line.
type Issues struct {
	// Rejected counts marked lines discarded for an invalid token. It is
	// always zero in loose mode.
	Rejected int
	// Truncated counts unterminated lines dropped at MaxRemainder.
	Truncated int
	// UnmarkedLines counts non-empty lines skipped as text in marker mode.
	UnmarkedLines int
	// LastRejected is the most recently rejected marked line, empty if none.
	LastRejected string
}

// IngestResult is the samples produced by one batch. Xs and each channel of
// PerChannel have the same length n; missing values are NaN.
type IngestResult struct {
	Xs         []float64
	PerChannel [][]float64
}

// TextLineParser is the stateful text-line waveform parser. It owns carryover,
// label mapping, the monotonic X anchor and parse issue counters. Clock and
// line prefix are read through callbacks at every Ingest, so runtime setting
// changes take effect on the next batch without rebuilding the parser.
type TextLineParser struct {
	carryover      string
	remainderBytes int
	labelIndex     map[string]int
	labels         []string
	lastSampleX    float64
	clock          func() WireClockConfig
	linePrefix     func() string
	issues         Issues
}

// NewTextLineParser creates a parser. clock may be nil (then time is the
// caller's now timestamp with +1ms per sample, the arrival-domain rule).
// linePrefix may be nil or return "" for loose mode.
func NewTextLineParser(clock func() WireClockConfig, linePrefix func() string) *TextLineParser {
	return &TextLineParser{
		labelIndex:  map[string]int{},
		lastSampleX: math.Inf(-1),
		clock:       clock,
		linePrefix:  linePrefix,
	}
}

// Ingest parses one batch of bytes at arrival time now (epoch milliseconds)
// and returns the new samples with their X timestamps.
func (p *TextLineParser) Ingest(bytes []byte, now float64) IngestResult {
	prefix := ""
	if p.linePrefix != nil {
		prefix = p.linePrefix()
	}
	parsed := ParseTextSamples(bytes, p.carryover, p.labelIndex, ParseOptions{LinePrefix: prefix})
	p.carryover = parsed.Remainder
	if len(parsed.Rejected) > 0 {
		p.issues.Rejected += len(parsed.Rejected)
		p.issues.LastRejected = parsed.Rejected[len(parsed.Rejected)-1]
	}
	p.issues.UnmarkedLines += parsed.UnmarkedLines
	if parsed.RemainderTruncated {
		p.issues.Truncated++
	}
	if len(p.labelIndex) != len(p.labels) {
		arr := make([]string, len(p.labelIndex))
		for label, idx := range p.labelIndex {
			if idx >= 0 && idx < len(arr) {
				arr[idx] = label
			}
		}
		p.labels = arr
	}

	n := 0
	if len(parsed.PerChannel) > 0 {
		n = len(parsed.PerChannel[0])
	}
	xs := p.makeXs(len(bytes), parsed.Remainder, n, now)
	if n > 0 && len(xs) > 0 {
		p.lastSampleX = xs[len(xs)-1]
	}
	return IngestResult{Xs: xs, PerChannel: parsed.PerChannel}
}

// makeXs computes this batch's X timestamps. The byte accounting for the
// half-line carryover is updated even when the batch yields no samples.
func (p *TextLineParser) makeXs(byteCount int, remainder string, n int, now float64) []float64 {
	newRemainderBytes := len(remainder)
	carriedBytes := p.remainderBytes
	p.remainderBytes = newRemainderBytes

	if n == 0 {
		return nil
	}

	var cfg WireClockConfig
	hasClock := p.clock != nil
	if hasClock {
		cfg = p.clock()
	}
	if !hasClock || cfg.Domain != ClockDomainWire {
		// Arrival domain: first sample = max(now, previous+1), then +1ms per
		// row so the axis stays strictly increasing even when batches share a
		// millisecond or an arriving timestamp steps backwards.
		xs := make([]float64, n)
		x := math.Max(now, p.lastSampleX+1)
		for s := 0; s < n; s++ {
			xs[s] = x
			x++
		}
		return xs
	}

	// Wire domain: bytes consumed by complete lines = this batch + prior
	// carryover - new carryover, so a line split across batches is charged
	// for both halves exactly once.
	payloadBytes := byteCount + carriedBytes - newRemainderBytes
	if payloadBytes < 0 {
		payloadBytes = 0
	}
	bits := BitsPerByte(cfg.DataBits, cfg.Parity, cfg.StopBits)
	step := float64(payloadBytes) * ByteTimeMs(cfg.BaudRate, bits) / float64(n)
	return WireBatchXs(now, n, step, p.lastSampleX).Xs
}

// adoptSamples records the channel labels and the X anchor of samples appended
// without a text parse, so later text batches keep the same label mapping and
// monotonic timestamps.
func (p *TextLineParser) adoptSamples(labels []string, lastX float64) {
	p.labelIndex = make(map[string]int, len(labels))
	for i, name := range labels {
		if name != "" {
			p.labelIndex[name] = i
		}
	}
	p.labels = append([]string(nil), labels...)
	if !math.IsNaN(lastX) {
		p.lastSampleX = lastX
	}
}

// Labels returns a copy of the current channel labels.
func (p *TextLineParser) Labels() []string {
	return append([]string(nil), p.labels...)
}

// Issues returns the current parse health counters.
func (p *TextLineParser) Issues() Issues { return p.issues }

// Reset clears carryover, label mapping, X anchor and parse issue counters.
func (p *TextLineParser) Reset() {
	p.carryover = ""
	p.remainderBytes = 0
	p.labelIndex = map[string]int{}
	p.labels = nil
	p.lastSampleX = math.Inf(-1)
	p.issues = Issues{}
}
