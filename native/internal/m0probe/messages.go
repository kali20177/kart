// Package m0probe holds the M0 load probes. It is measurement scaffolding, not
// a P0 product package: the message store, the bounded input path and the
// combined workload exist to record baselines for docs/m0/go-no-go.md.
package m0probe

import (
	"bytes"
	"strings"
)

const (
	// DefaultMessageLimit is the number of messages the M0 message workload
	// retains: the newest 5000 in the ring.
	DefaultMessageLimit = 5000
	// CollapseThreshold and CollapsePreviewBytes mirror the legacy message
	// bubble: frames longer than 4096 B display only their first 512 B, while
	// the store keeps the full raw frame once.
	CollapseThreshold    = 4096
	CollapsePreviewBytes = 512
)

// Direction is the transfer direction of a message.
type Direction uint8

const (
	DirectionRX Direction = iota
	DirectionTX
)

func (d Direction) String() string {
	if d == DirectionTX {
		return "TX"
	}
	return "RX"
}

// Kind distinguishes the two message shapes the probe loads. Divider/status
// rows of the legacy UI are not part of this M0 workload.
type Kind uint8

const (
	KindFrame Kind = iota
	KindLine
)

// Message is one received or sent frame. Raw is the only stored payload copy:
// ASCII/HEX views and the collapsed preview are derived on demand.
type Message struct {
	Direction   Direction
	TimestampMs int64
	Kind        Kind
	Raw         []byte
}

// Collapsed reports whether the message exceeds the legacy 4096 B collapse
// threshold and should render as a 512 B preview.
func (m Message) Collapsed() bool {
	return len(m.Raw) > CollapseThreshold
}

// DisplayBytes returns the bytes a message bubble renders: the leading 512
// bytes for a collapsed frame, otherwise the full raw frame. The result is a
// subslice of Raw, never a second stored copy.
func (m Message) DisplayBytes() []byte {
	if m.Collapsed() {
		return m.Raw[:CollapsePreviewBytes]
	}
	return m.Raw
}

// ASCIIView derives the printable ASCII rendering of raw without storing it.
// Bytes in [0x20, 0x7e] are kept; every other byte becomes '.'.
func ASCIIView(raw []byte) string {
	buf := make([]byte, len(raw))
	for i, b := range raw {
		if b >= 0x20 && b <= 0x7e {
			buf[i] = b
		} else {
			buf[i] = '.'
		}
	}
	return string(buf)
}

// HexView derives the uppercase, space-separated HEX rendering of raw.
func HexView(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	const digits = "0123456789ABCDEF"
	buf := make([]byte, 0, len(raw)*3-1)
	for i, b := range raw {
		if i > 0 {
			buf = append(buf, ' ')
		}
		buf = append(buf, digits[b>>4], digits[b&0x0f])
	}
	return string(buf)
}

// Store is a fixed-capacity ring of the newest messages. Append takes
// ownership of Raw: callers must not mutate the slice afterwards. When the
// ring is full the oldest message is evicted and its raw bytes are counted as
// policy drop.
type Store struct {
	limit         int
	ring          []Message
	head          int
	size          int
	evicted       int64
	evictedBytes  int64
	retainedBytes int64
}

// NewStore creates a ring retaining limit messages; non-positive selects
// DefaultMessageLimit (5000).
func NewStore(limit int) *Store {
	if limit <= 0 {
		limit = DefaultMessageLimit
	}
	return &Store{limit: limit, ring: make([]Message, limit)}
}

func (s *Store) Cap() int { return s.limit }

func (s *Store) Len() int { return s.size }

// Evicted is the cumulative number of messages evicted because the ring was
// full; EvictedBytes is their total raw byte length.
func (s *Store) Evicted() int64      { return s.evicted }
func (s *Store) EvictedBytes() int64 { return s.evictedBytes }

// Append stores m at the newest position, evicting the oldest message when
// the ring is full. It reports whether an eviction happened.
func (s *Store) Append(m Message) bool {
	evicted := false
	if s.size < s.limit {
		s.ring[(s.head+s.size)%s.limit] = m
		s.size++
		s.retainedBytes += int64(len(m.Raw))
		return false
	}
	old := s.ring[s.head]
	s.evicted++
	s.evictedBytes += int64(len(old.Raw))
	s.retainedBytes -= int64(len(old.Raw))
	s.ring[s.head] = m
	s.head = (s.head + 1) % s.limit
	s.retainedBytes += int64(len(m.Raw))
	evicted = true
	return evicted
}

// At returns the i-th retained message in chronological order (0 is the
// oldest).
func (s *Store) At(i int) (Message, bool) {
	if i < 0 || i >= s.size {
		return Message{}, false
	}
	return s.ring[(s.head+i)%s.limit], true
}

// Clear empties the ring, drops references to every raw payload and resets
// eviction counters. The ring storage is retained for reuse.
func (s *Store) Clear() {
	for i := range s.ring {
		s.ring[i] = Message{}
	}
	s.head = 0
	s.size = 0
	s.evicted = 0
	s.evictedBytes = 0
	s.retainedBytes = 0
}

// RetainedBytes is the total raw length of the messages currently in the ring.
func (s *Store) RetainedBytes() int64 { return s.retainedBytes }

// SearchText returns chronological indices of messages whose derived ASCII
// view contains query, case-insensitively. An empty query matches nothing.
func (s *Store) SearchText(query string) []int {
	if query == "" {
		return nil
	}
	lowerQuery := strings.ToLower(query)
	var matches []int
	for i := 0; i < s.size; i++ {
		m := s.ring[(s.head+i)%s.limit]
		if strings.Contains(strings.ToLower(ASCIIView(m.Raw)), lowerQuery) {
			matches = append(matches, i)
		}
	}
	return matches
}

// SearchBytes returns chronological indices of messages whose raw bytes
// contain pattern as a contiguous subsequence (the HEX search semantics).
func (s *Store) SearchBytes(pattern []byte) []int {
	if len(pattern) == 0 {
		return nil
	}
	var matches []int
	for i := 0; i < s.size; i++ {
		m := s.ring[(s.head+i)%s.limit]
		if bytes.Contains(m.Raw, pattern) {
			matches = append(matches, i)
		}
	}
	return matches
}
