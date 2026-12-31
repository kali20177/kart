package m0probe

import "fmt"

const (
	// DefaultMaxFrameBytes bounds a single newline-delimited frame payload.
	// A stream that goes longer without a delimiter is treated as an overlong
	// frame and dropped as counted policy drop until the next delimiter.
	DefaultMaxFrameBytes = 64 << 10

	// InputRateBytesPerSecond is 1 MiB/s, the G9 sustained input rate.
	InputRateBytesPerSecond = 1 << 20
)

// InputOptions configures the lightweight session input path probe.
type InputOptions struct {
	// StoreLimit is the newest-frames ring capacity; non-positive selects
	// DefaultMessageLimit (5000).
	StoreLimit int
	// MaxFrameBytes bounds the bytes of one frame before its newline;
	// non-positive selects DefaultMaxFrameBytes.
	MaxFrameBytes int
}

// InputPath is the M0 session input probe: a newline-delimited framer that
// turns a byte stream into frames and appends them to a bounded message ring.
// Every fed byte is accounted for as retained, evicted (declared policy drop
// when the ring is full) or overlong policy drop; bytes in an incomplete
// trailing frame stay as pending. It does not decode waveforms, write the
// terminal or persist anything: it measures the framing + ring path only.
type InputPath struct {
	store      *Store
	maxFrame   int
	carry      []byte
	discarding bool

	fedBytes          int64
	framedBytes       int64
	frames            int64
	overlongDrops     int64
	overlongDropBytes int64
}

// NewInputPath builds an input probe with a bounded message ring.
func NewInputPath(opts InputOptions) *InputPath {
	return &InputPath{
		store:    NewStore(opts.StoreLimit),
		maxFrame: opts.MaxFrameBytes,
	}
}

// Store exposes the retained newest frames for assertions and memory checks.
func (p *InputPath) Store() *Store { return p.store }

// Feed processes one arrived batch. It splits on '\n' (the delimiter belongs
// to the frame), retains complete frames and counts policy drops. Bytes may
// split anywhere across batches.
func (p *InputPath) Feed(batch []byte, nowMs int64) {
	p.fedBytes += int64(len(batch))
	if p.maxFrame <= 0 {
		p.maxFrame = DefaultMaxFrameBytes
	}
	for _, b := range batch {
		if p.discarding {
			p.overlongDropBytes++
			if b == '\n' {
				p.discarding = false
			}
			continue
		}
		if b == '\n' {
			frame := make([]byte, 0, len(p.carry)+1)
			frame = append(frame, p.carry...)
			frame = append(frame, '\n')
			p.carry = p.carry[:0]
			p.frames++
			p.framedBytes += int64(len(frame))
			p.store.Append(Message{
				Direction:   DirectionRX,
				TimestampMs: nowMs,
				Kind:        KindLine,
				Raw:         frame,
			})
			// Store evictions are the declared policy drop of the bounded
			// ring: the oldest frames are discarded to keep the newest 5000.
			continue
		}
		p.carry = append(p.carry, b)
		if len(p.carry) > p.maxFrame {
			p.overlongDrops++
			p.overlongDropBytes += int64(len(p.carry))
			p.carry = p.carry[:0]
			p.discarding = true
		}
	}
}

func (p *InputPath) FedBytes() int64    { return p.fedBytes }
func (p *InputPath) FramedBytes() int64 { return p.framedBytes }
func (p *InputPath) Frames() int64      { return p.frames }

// PendingBytes is the number of trailing bytes in an incomplete frame.
func (p *InputPath) PendingBytes() int64 { return int64(len(p.carry)) }

// RetainedBytes is the raw length of the frames in the bounded ring.
func (p *InputPath) RetainedBytes() int64 { return p.store.RetainedBytes() }

// EvictedBytes is the raw length of frames evicted because the ring was full.
func (p *InputPath) EvictedBytes() int64 { return p.store.EvictedBytes() }

// OverlongDropBytes and OverlongDrops count frames abandoned because they
// exceeded MaxFrameBytes before a delimiter arrived.
func (p *InputPath) OverlongDropBytes() int64 { return p.overlongDropBytes }
func (p *InputPath) OverlongDrops() int64     { return p.overlongDrops }

// PolicyDroppedBytes is all declared policy drop: ring evictions plus
// overlong frames. It excludes pending bytes of an incomplete frame.
func (p *InputPath) PolicyDroppedBytes() int64 {
	return p.EvictedBytes() + p.overlongDropBytes
}

// UnexpectedLostBytes is the conservation residual. It should always be 0:
// every fed byte is either in a framed frame, an overlong policy drop, or the
// pending tail of an incomplete frame.
func (p *InputPath) UnexpectedLostBytes() int64 {
	return p.fedBytes - p.framedBytes - p.overlongDropBytes - p.PendingBytes()
}

// ConservationOK checks the two byte-conservation invariants: all fed bytes
// reach a frame/drop/pending bucket, and every framed byte is retained or
// evicted from the ring.
func (p *InputPath) ConservationOK() bool {
	return p.UnexpectedLostBytes() == 0 &&
		p.framedBytes == p.RetainedBytes()+p.EvictedBytes()
}

// LineStream deterministically generates newline-delimited ASCII frames with
// sizes cycling through 32..128 B (the typical message sizes). Next(n) always
// returns exactly n bytes, splitting frames across calls as a serial stream
// would.
type LineStream struct {
	seed   int64
	index  int
	buf    []byte
	bytes  int64
	frames int64
}

var linePand = [7]int{32, 48, 64, 80, 96, 112, 128}

// NewLineStream builds a deterministic stream. seed only varies the filler
// letters so two seeds produce different byte content with the same shape.
func NewLineStream(seed int64) *LineStream {
	return &LineStream{seed: seed}
}

func (g *LineStream) Next(n int) []byte {
	out := make([]byte, n)
	g.Fill(out)
	return out
}

// Fill writes len(dst) stream bytes into dst without allocating a new batch,
// so a long-running probe can reuse one batch buffer. It returns len(dst).
func (g *LineStream) Fill(dst []byte) int {
	off := 0
	for off < len(dst) {
		if len(g.buf) == 0 {
			g.buf = streamFrame(g.seed, g.index)
			g.index++
		}
		k := copy(dst[off:], g.buf)
		g.buf = g.buf[k:]
		off += k
		g.bytes += int64(k)
		if len(g.buf) == 0 {
			g.frames++
		}
	}
	return off
}

func (g *LineStream) Bytes() int64         { return g.bytes }
func (g *LineStream) FramesEmitted() int64 { return g.frames }

func streamFrame(seed int64, idx int) []byte {
	size := linePand[idx%len(linePand)]
	frame := make([]byte, size)
	prefix := fmt.Sprintf("RX %06d ", idx)
	copy(frame, prefix)
	for j := len(prefix); j < size-1; j++ {
		frame[j] = byte('a' + (int(seed)+idx*7+j)%26)
	}
	frame[size-1] = '\n'
	return frame
}
