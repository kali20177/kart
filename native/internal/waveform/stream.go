package waveform

import "sync"

// Stream is the container that joins a TextLineParser to a Buffer: it ingests
// bytes, appends the resulting samples and keeps channel labels in sync. It is
// the data-plane entry point a session or the prototype page uses.
type Stream struct {
	mu     sync.Mutex
	buf    *Buffer
	parser *TextLineParser
	labels []string
}

// NewStream creates a stream with a buffer of maxHistory samples per channel
// (non-positive selects DefaultMaxHistoryPoints). clock and linePrefix are
// read at every ingest and may be nil.
func NewStream(maxHistory int, clock func() WireClockConfig, linePrefix func() string) *Stream {
	return &Stream{
		buf:    NewBuffer(maxHistory),
		parser: NewTextLineParser(clock, linePrefix),
	}
}

// Buffer returns the underlying ring buffer for queries (its methods are safe
// for concurrent use).
func (s *Stream) Buffer() *Buffer { return s.buf }

// Ingest parses bytes at arrival time now (epoch ms), appends samples to the
// buffer and updates labels. It returns the parser result.
func (s *Stream) Ingest(bytes []byte, now float64) IngestResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := s.parser.Ingest(bytes, now)
	if len(result.Xs) > 0 {
		s.buf.Append(result.Xs, result.PerChannel)
	}
	labels := s.parser.Labels()
	if len(labels) != len(s.labels) {
		s.labels = labels
	}
	return result
}

// Issues returns the parser's health counters.
func (s *Stream) Issues() Issues {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.parser.Issues()
}

// ChannelCount is max(buffer channels, labelled channels), i.e. the number of
// channels auto-detected from data and labels.
func (s *Stream) ChannelCount() int {
	s.mu.Lock()
	labelled := len(s.labels)
	s.mu.Unlock()
	channels := s.buf.Channels()
	if labelled > channels {
		channels = labelled
	}
	return channels
}

// Labels returns channel labels padded to ChannelCount; missing names are "".
func (s *Stream) Labels() []string {
	s.mu.Lock()
	labels := append([]string(nil), s.labels...)
	s.mu.Unlock()
	channels := s.buf.Channels()
	if len(labels) < channels {
		labels = append(labels, make([]string, channels-len(labels))...)
	}
	return labels
}

// Reset clears parser state (carryover, labels, X anchor, issues) and the
// buffer (samples, channels, dropped count).
func (s *Stream) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.parser.Reset()
	s.labels = nil
	s.buf.Reset()
}
