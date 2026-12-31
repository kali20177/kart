package m0window

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	vui "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"github.com/kali20177/kart/native/internal/m0probe"
	"github.com/kali20177/kart/native/internal/terminal"
	"github.com/kali20177/kart/native/internal/theme"
	kartui "github.com/kali20177/kart/native/internal/ui"
	"github.com/kali20177/kart/native/internal/waveform"
)

const (
	WindowTitle  = "KART G9 窗口线程探针"
	WindowWidth  = 1280
	WindowHeight = 800
	MinWidth     = 960
	MinHeight    = 640

	toolbarHeight  = 44.0
	messageHeader  = 28.0
	messageRowH    = 24.0
	waveHeader     = 28.0
	termHeader     = 28.0
	waveWindow     = 5000
	maxMessageRows = 64

	defaultWaveSamplesPerBatch = 32
	terminalLineEveryBatch     = 1
)

// PaintStats describes what the last page paints drew.
type PaintStats struct {
	Paints        int `json:"paints"`
	MessagesDrawn int `json:"messages_drawn"`
	WaveBuckets   int `json:"wave_buckets"`
	TerminalRows  int `json:"terminal_rows"`
}

// Conservation is a snapshot of the byte accounting of the input path.
type Conservation struct {
	FedBytes            int64 `json:"fed_bytes"`
	FramedBytes         int64 `json:"framed_bytes"`
	PendingBytes        int64 `json:"pending_bytes"`
	RetainedBytes       int64 `json:"retained_bytes"`
	EvictedBytes        int64 `json:"evicted_bytes"`
	OverlongDropBytes   int64 `json:"overlong_drop_bytes"`
	PolicyDroppedBytes  int64 `json:"policy_dropped_bytes"`
	Frames              int64 `json:"frames"`
	RetainedFrames      int64 `json:"retained_frames"`
	EvictedFrames       int64 `json:"evicted_frames"`
	OverlongDrops       int64 `json:"overlong_drops"`
	UnexpectedLostBytes int64 `json:"unexpected_lost_bytes"`
	ConservationOK      bool  `json:"conservation_ok"`
}

// Probe is the G9 live page model and its feed paths. The feed goroutine owns
// Feed; the window thread owns Page. InputPath is guarded by mu, waveform and
// terminal have their own locks, and the heartbeat recorder has its own lock.
type Probe struct {
	input     *m0probe.InputPath
	wave      *waveform.Buffer
	term      *terminal.Kernel
	hb        *Heartbeat
	ready     chan struct{}
	readyOnce sync.Once

	mu     sync.Mutex // guards input (its store and counters)
	closed sync.Once

	// Feed-side state (feed goroutine only).
	waveSeq     int64
	waveSamples int
	waveX       []float64
	waveCols    [][]float64
	termSeq     int64
	termBuf     []byte
	feedMu      sync.Mutex
	feedTimes   []time.Duration

	// Window-thread snapshot state.
	uiMessages      []m0probe.Message
	uiFed           int64
	uiFrames        int64
	uiRetained      int64
	uiRetainedBytes int64
	uiEvicted       int64
	uiOverlong      int64
	uiPending       int64
	uiOK            bool

	themeDef     theme.Definition
	theme        gfx.Theme
	msgHandlers  vui.Handlers
	waveHandlers vui.Handlers
	termHandlers vui.Handlers
	env          waveform.Envelope
	waveX0       float64
	waveX1       float64
	termValue    strings.Builder
	termRuns     []gfx.TextRun

	paintMsgs int
	paintWave int
	paintTerm int
	statsMu   sync.Mutex
	stats     PaintStats
}

// New loads the resident M0 waveform and terminal workloads and builds a live
// message ring fed by the caller at the target rate.
func New() *Probe {
	p := &Probe{
		input:       m0probe.NewInputPath(m0probe.InputOptions{}),
		wave:        m0probe.LoadWaveform(),
		term:        m0probe.LoadTerminal(),
		hb:          NewHeartbeat(time.Second / 60),
		ready:       make(chan struct{}),
		waveSamples: defaultWaveSamplesPerBatch,
	}
	p.waveX = make([]float64, p.waveSamples)
	p.waveCols = make([][]float64, 3)
	for c := range p.waveCols {
		p.waveCols[c] = make([]float64, p.waveSamples)
	}
	def := theme.All()[0]
	p.themeDef = def
	p.theme = kartui.VivaTheme(def)
	p.msgHandlers = vui.Handlers{Role: gfx.RoleGroup}
	p.waveHandlers = vui.Handlers{Role: gfx.RoleGroup}
	p.termHandlers = vui.Handlers{Role: gfx.RoleGroup}
	if total := p.wave.Total(); total > 0 {
		p.waveX1 = float64(total - 1)
		p.waveX0 = p.waveX1 - float64(waveWindow-1)
		if p.waveX0 < 0 {
			p.waveX0 = 0
		}
	}
	return p
}

// NewConfig is the one window configuration shared by the real probe and the
// headless tests.
func NewConfig(p *Probe) vivaapp.Config {
	page := vui.NewPage(vui.PageConfig{View: p.Page, Theme: &p.theme})
	return desktop.Configure(page, vivaapp.Config{
		Title:     WindowTitle,
		Width:     WindowWidth,
		Height:    WindowHeight,
		MinWidth:  MinWidth,
		MinHeight: MinHeight,
	})
}

// Close releases the terminal kernel. It is safe to call once after the window
// or driver is closed.
func (p *Probe) Close() {
	p.closed.Do(func() { _ = p.term.Close() })
}

// Ready is closed by the first page paint, so the feeder starts only once the
// page has actually been laid out and painted.
func (p *Probe) Ready() <-chan struct{} { return p.ready }

// ReadyClosed reports whether the first paint has happened.
func (p *Probe) ReadyClosed() bool {
	select {
	case <-p.ready:
		return true
	default:
		return false
	}
}

// Feed takes one arriving batch. It runs on the feeder goroutine: InputPath
// (framing + message ring) is the accounted path; waveform samples and one
// terminal status line per batch are the resident load's update cost. The
// waveform/terminal append happen outside the input lock.
func (p *Probe) Feed(batch []byte, tsMs int64) {
	start := time.Now()
	p.mu.Lock()
	p.input.Feed(batch, tsMs)
	p.mu.Unlock()
	p.appendWave()
	if terminalLineEveryBatch > 0 {
		p.appendTerminalLine()
	}
	d := time.Since(start)
	p.feedMu.Lock()
	p.feedTimes = append(p.feedTimes, d)
	p.feedMu.Unlock()
}

func (p *Probe) appendWave() {
	base := p.waveSeq
	for i := 0; i < p.waveSamples; i++ {
		sample := base + int64(i)
		phase := float64(sample) * 0.01
		p.waveX[i] = float64(sample)
		p.waveCols[0][i] = math.Sin(phase)
		p.waveCols[1][i] = math.Cos(phase)
		p.waveCols[2][i] = 100 + 10*math.Sin(phase*0.25)
	}
	p.waveSeq += int64(p.waveSamples)
	p.wave.Append(p.waveX, p.waveCols)
}

func (p *Probe) appendTerminalLine() {
	b := p.termBuf[:0]
	b = append(b, "\x1b[38;5;46mg9 "...)
	b = strconv.AppendInt(b, p.termSeq, 10)
	b = append(b, " 中文数据 こんにちは 😀 ok\r\n"...)
	p.termSeq++
	p.termBuf = b
	_, _ = p.term.Feed(b)
}

// Waveform and Terminal expose the resident loads to tests and the
// command-line probe.
func (p *Probe) Waveform() *waveform.Buffer { return p.wave }
func (p *Probe) Terminal() *terminal.Kernel { return p.term }

// Conservation returns the current byte-accounting snapshot. It is read after
// the feed has stopped for the final report.
func (p *Probe) Conservation() Conservation {
	p.mu.Lock()
	defer p.mu.Unlock()
	in := p.input
	st := in.Store()
	return Conservation{
		FedBytes:            in.FedBytes(),
		FramedBytes:         in.FramedBytes(),
		PendingBytes:        in.PendingBytes(),
		RetainedBytes:       in.RetainedBytes(),
		EvictedBytes:        in.EvictedBytes(),
		OverlongDropBytes:   in.OverlongDropBytes(),
		PolicyDroppedBytes:  in.PolicyDroppedBytes(),
		Frames:              in.Frames(),
		RetainedFrames:      int64(st.Len()),
		EvictedFrames:       st.Evicted(),
		OverlongDrops:       in.OverlongDrops(),
		UnexpectedLostBytes: in.UnexpectedLostBytes(),
		ConservationOK:      in.ConservationOK(),
	}
}

// HeartbeatSamples returns every recorded heartbeat sample.
func (p *Probe) HeartbeatSamples() []HeartbeatSample { return p.hb.Samples() }

// HeartbeatSummary summarizes the heartbeat samples inside [start, end].
func (p *Probe) HeartbeatSummary(start, end time.Time) HeartbeatSummary {
	return SummarizeHeartbeat(p.hb.Samples(), p.hb.Target(), start, end)
}

// FeedHandlerSummary summarizes how long the feeder goroutine spent in Feed.
// It is a feeder-side diagnostic, not the window-thread block measurement.
func (p *Probe) FeedHandlerSummary() m0probe.DurationSummary {
	p.feedMu.Lock()
	samples := append([]time.Duration(nil), p.feedTimes...)
	p.feedMu.Unlock()
	return m0probe.SummarizeDurations(samples)
}

// PaintStats returns what the last paints drew.
func (p *Probe) PaintStats() PaintStats {
	p.statsMu.Lock()
	defer p.statsMu.Unlock()
	return p.stats
}

// Page declares the probe page. Every paint records a heartbeat sample, asks
// Viva for the next frame in one 60 Hz target, and returns.
func (p *Probe) Page() {
	start := time.Now()
	p.hb.beginPaint(start)
	p.readyOnce.Do(func() { close(p.ready) })

	lockStart := time.Now()
	p.mu.Lock()
	total := p.input.Store().Len()
	rows := p.uiMessages[:0]
	from := total - maxMessageRows
	if from < 0 {
		from = 0
	}
	for i := from; i < total; i++ {
		if m, ok := p.input.Store().At(i); ok {
			rows = append(rows, m)
		}
	}
	p.uiMessages = rows
	p.uiFed = p.input.FedBytes()
	p.uiFrames = p.input.Frames()
	p.uiRetained = int64(p.input.Store().Len())
	p.uiRetainedBytes = p.input.RetainedBytes()
	p.uiEvicted = p.input.EvictedBytes()
	p.uiOverlong = p.input.OverlongDropBytes()
	p.uiPending = p.input.PendingBytes()
	p.uiOK = p.input.ConservationOK()
	p.mu.Unlock()
	lockWait := time.Since(lockStart)

	if total := p.wave.Total(); total > 0 {
		p.waveX1 = float64(total - 1)
		p.waveX0 = p.waveX1 - float64(waveWindow-1)
		if p.waveX0 < 0 {
			p.waveX0 = 0
		}
	}
	th := &p.theme
	vui.Column().Fill().Background(th.Background).Children(func() {
		p.toolbar()
		vui.Row().FillWidth().Grow(1).Children(func() {
			vui.Control("消息列表", &p.msgHandlers).Grow(1).FillHeight().Draw(p.drawMessages)
			vui.Column().Grow(1).FillHeight().Children(func() {
				vui.Control("波形图", &p.waveHandlers).Grow(1).FillWidth().Draw(p.drawWaveform)
				vui.Control("终端", &p.termHandlers).Grow(1).FillWidth().Draw(p.drawTerminal)
			})
		})
	})
	p.hb.endPaint(time.Now(), lockWait)
	vui.Canvas().RequestFrameIn(p.hb.Target())

	p.statsMu.Lock()
	p.stats.Paints++
	p.statsMu.Unlock()
}

func (p *Probe) toolbar() {
	th := &p.theme
	ok := "OK"
	if !p.uiOK {
		ok = "FAIL"
	}
	status := fmt.Sprintf("1 MiB/s · 已喂 %.1f MiB · 帧 %d · 保留 %d 条/%.0f KiB · 策略逐出 %.1f MiB · 超长 %d B · 待定帧 %d B · 守恒 %s",
		float64(p.uiFed)/(1<<20), p.uiFrames, p.uiRetained, float64(p.uiRetainedBytes)/1024,
		float64(p.uiEvicted)/(1<<20), p.uiOverlong, p.uiPending, ok)
	vui.Row().FillWidth().Height(toolbarHeight).PadX(12).Gap(10).Items(vui.Center).
		Background(th.Card).Children(func() {
		vui.Text(WindowTitle).Bold().FontSize(15).Color(th.Foreground)
		vui.Text(status).FontSize(11).Color(th.MutedForeground)
	})
}

func (p *Probe) drawMessages(d *vui.DrawContext) {
	rect := d.Rect
	canvas := d.Canvas
	th := d.Theme
	canvas.Fill(rect, th.Card)
	canvas.Clip(rect)
	defer canvas.Unclip()

	areaH := rect.Height - float32(messageHeader)
	rows := int(areaH / float32(messageRowH))
	if rows < 1 {
		rows = 1
	}
	total := len(p.uiMessages)
	start := total - rows
	if start < 0 {
		start = 0
	}
	canvas.Label(fmt.Sprintf("消息列表 · 环内 %d 条 · 仅绘制最新 %d 条", p.uiRetained, total-start),
		gfx.Rect{X: rect.X + 10, Y: rect.Y + 5, Width: rect.Width - 20, Height: 18}, gfx.TextStyle{Size: 12, Color: th.Foreground})
	canvas.Fill(gfx.Rect{X: rect.X, Y: rect.Y + float32(messageHeader) - 1, Width: rect.Width, Height: 1}, th.Border)

	rowStyle := gfx.TextStyle{Size: 11, Color: th.Foreground, Mono: true, MonoFace: gfx.MonoSystem}
	areaY := rect.Y + float32(messageHeader)
	drawn := 0
	for r, m := range p.uiMessages[start:] {
		idx := start + r
		y := areaY + float32(r)*float32(messageRowH)
		rowBg := th.Background
		rowBg.Alpha = 0.35
		if r%2 == 1 {
			canvas.Fill(gfx.Rect{X: rect.X + 1, Y: y, Width: rect.Width - 12, Height: float32(messageRowH) - 2}, rowBg)
		}
		line := fmt.Sprintf("%s %06d  %3dB  %s", m.Direction.String(), idx, len(m.Raw), m0probe.ASCIIView(m.DisplayBytes()))
		if len(line) > 110 {
			line = line[:110] + "…"
		}
		canvas.Label(line, gfx.Rect{X: rect.X + 10, Y: y + 3, Width: rect.Width - 24, Height: float32(messageRowH) - 4}, rowStyle)
		drawn++
	}
	p.statsMu.Lock()
	p.stats.MessagesDrawn = drawn
	p.statsMu.Unlock()
}

func (p *Probe) drawWaveform(d *vui.DrawContext) {
	rect := d.Rect
	canvas := d.Canvas
	th := d.Theme
	canvas.Fill(rect, th.Card)
	canvas.Clip(rect)
	defer canvas.Unclip()

	canvas.Label(fmt.Sprintf("波形 200k×3 常驻 · 窗口 %d 点 · X %.0f–%.0f", waveWindow, p.waveX0, p.waveX1),
		gfx.Rect{X: rect.X + 10, Y: rect.Y + 5, Width: rect.Width - 20, Height: 18}, gfx.TextStyle{Size: 12, Color: th.Foreground})
	canvas.Fill(gfx.Rect{X: rect.X, Y: rect.Y + float32(waveHeader) - 1, Width: rect.Width, Height: 1}, th.Border)

	plot := gfx.Rect{
		X:      rect.X + 52,
		Y:      rect.Y + float32(waveHeader) + 6,
		Width:  rect.Width - 64,
		Height: rect.Height - float32(waveHeader) - 26,
	}
	if plot.Width < 1 {
		plot.Width = 1
	}
	if plot.Height < 1 {
		plot.Height = 1
	}
	canvas.Fill(plot, th.Background)
	width := int(plot.Width)
	if width < 1 {
		width = 1
	}
	p.env.Run(p.wave, p.waveX0, p.waveX1, width)
	env := &p.env
	yMin, yMax := math.Inf(1), math.Inf(-1)
	any := false
	channels := p.wave.Channels()
	for c := 0; c < channels; c++ {
		if c >= len(env.ChannelValid) || !env.ChannelValid[c] {
			continue
		}
		any = true
		if env.YMin[c] < yMin {
			yMin = env.YMin[c]
		}
		if env.YMax[c] > yMax {
			yMax = env.YMax[c]
		}
	}
	if !any {
		return
	}
	if yMax == yMin {
		pad := math.Abs(yMax) * 0.1
		if pad == 0 {
			pad = 1
		}
		yMin -= pad
		yMax += pad
	} else {
		pad := (yMax - yMin) * 0.05
		yMin -= pad
		yMax += pad
	}

	grid := th.Border
	grid.Alpha = th.Border.Alpha * 0.55
	for i := 0; i <= 4; i++ {
		f := float64(i) / 4
		y := float32(float64(plot.Y) + f*float64(plot.Height))
		canvas.Fill(gfx.Rect{X: plot.X, Y: y, Width: plot.Width, Height: 1}, grid)
	}
	labels := p.wave.Labels()
	chart := th.Chart
	channelColor := func(c int) gfx.Color {
		if len(chart) == 0 {
			return th.Primary
		}
		return chart[c%len(chart)]
	}
	legendX := plot.X
	for c := 0; c < len(labels); c++ {
		name := labels[c]
		color := channelColor(c)
		canvas.Fill(gfx.Rect{X: legendX, Y: rect.Y + 15, Width: 14, Height: 3}, color)
		lw := canvas.TextWidth(name, 11)
		canvas.Label(name, gfx.Rect{X: legendX + 18, Y: rect.Y + 8, Width: lw + 4, Height: 16}, gfx.TextStyle{Size: 11, Color: color})
		legendX += 18 + lw + 14
	}
	yFor := func(v float64) float64 {
		f := (v - yMin) / (yMax - yMin)
		return float64(plot.Y) + (1-f)*float64(plot.Height)
	}
	for c := 0; c < channels && c < len(env.Buckets); c++ {
		buckets := env.Buckets[c]
		if len(buckets) == 0 {
			continue
		}
		builder := canvas.PathBuilder()
		started := false
		for b := range buckets {
			bk := buckets[b]
			if !bk.Valid {
				started = false
				continue
			}
			localX := float32((float64(b) + 0.5) / float64(len(buckets)) * float64(plot.Width))
			top := float32(yFor(bk.Max) - float64(plot.Y))
			bottom := float32(yFor(bk.Min) - float64(plot.Y))
			if !started {
				builder.MoveTo(localX, top)
				started = true
			} else {
				builder.LineTo(localX, top)
			}
			builder.LineTo(localX, bottom)
		}
		if builder.Len() > 0 {
			canvas.DrawPath(builder.Path(plot.Width, plot.Height), plot, gfx.PathStyle{
				Stroke:      channelColor(c),
				StrokeWidth: 1.25,
				Join:        gfx.JoinRound,
				Cap:         gfx.CapRound,
			})
		}
	}
	bucketsTotal := 0
	for c := 0; c < channels && c < len(env.Buckets); c++ {
		bucketsTotal += len(env.Buckets[c])
	}
	p.statsMu.Lock()
	p.stats.WaveBuckets = bucketsTotal
	p.statsMu.Unlock()
}

func (p *Probe) drawTerminal(d *vui.DrawContext) {
	rect := d.Rect
	canvas := d.Canvas
	th := d.Theme
	canvas.Fill(rect, th.Card)
	canvas.Clip(rect)
	defer canvas.Unclip()

	canvas.Label("终端 98×34 常驻 · scrollback 5000 行（彩色中文/emoji）",
		gfx.Rect{X: rect.X + 10, Y: rect.Y + 5, Width: rect.Width - 20, Height: 18}, gfx.TextStyle{Size: 12, Color: th.Foreground})
	canvas.Fill(gfx.Rect{X: rect.X, Y: rect.Y + float32(termHeader) - 1, Width: rect.Width, Height: 1}, th.Border)

	snap := p.term.Snapshot()
	const fontSize = 11.0
	face := gfx.MonoSystem
	cw, ch := canvas.MonoCellSize(fontSize, face)
	if cw <= 0 {
		cw = fontSize * 0.6
	}
	if ch <= 0 {
		ch = fontSize * 1.18
	}
	areaX := rect.X + 4
	areaY := rect.Y + float32(termHeader) + 2
	availW := rect.Width - 8
	availH := rect.Height - float32(termHeader) - 4
	maxCols := snap.Cols
	if fit := int(float64(availW / cw)); fit < maxCols {
		maxCols = fit
	}
	if maxCols < 1 {
		maxCols = 1
	}
	rows := snap.Rows
	if fit := int(float64(availH / ch)); fit < rows {
		rows = fit
	}
	if rows < 1 {
		rows = 1
	}
	canvas.Fill(gfx.Rect{X: areaX, Y: areaY, Width: float32(maxCols) * cw, Height: float32(rows) * ch}, gfx.RGB24(snap.DefaultBG))

	rowStyle := gfx.TextStyle{Size: fontSize, Color: th.Foreground, Mono: true, MonoFace: face}
	runs := p.termRuns[:0]
	drawn := 0
	for y := 0; y < rows; y++ {
		row := snap.Cells[y]
		last := -1
		for x := 0; x < maxCols; x++ {
			c := row[x]
			if c.Width != 0 && c.Text != "" && c.Text != " " {
				last = x
			}
		}
		if last < 0 {
			continue
		}
		p.termValue.Reset()
		runs = runs[:0]
		for x := 0; x <= last; x++ {
			c := row[x]
			if c.Width == 0 {
				continue
			}
			text := c.Text
			if text == "" {
				text = " "
			}
			color := gfx.RGB24(c.FG)
			weight := float32(400)
			if c.Bold {
				weight = 700
			}
			cells := c.Width
			if cells < 1 {
				cells = 1
			}
			ascii := len(text) == 1 && text[0] < 0x80
			if ascii && len(runs) > 0 {
				lastRun := &runs[len(runs)-1]
				if lastRun.Column+lastRun.Cells == int32(x) && lastRun.Color == color &&
					lastRun.Weight == weight && lastRun.Italic == c.Italic &&
					lastRun.Underline == c.Underline && lastRun.Strike == c.Strike {
					lastRun.Bytes += int32(len(text))
					lastRun.Cells++
					p.termValue.WriteString(text)
					continue
				}
			}
			runs = append(runs, gfx.TextRun{
				Column: int32(x), Bytes: int32(len(text)), Cells: int32(cells),
				Color: color, Weight: weight, Italic: c.Italic,
				Underline: c.Underline, Strike: c.Strike,
			})
			p.termValue.WriteString(text)
		}
		if len(runs) == 0 {
			continue
		}
		canvas.LabelRuns(p.termValue.String(), gfx.Rect{
			X: areaX, Y: areaY + float32(y)*ch,
			Width: float32(maxCols) * cw, Height: ch,
		}, rowStyle, cw, runs)
		drawn++
	}
	p.termRuns = runs
	p.statsMu.Lock()
	p.stats.TerminalRows = drawn
	p.statsMu.Unlock()
}
