// Package m0probeui is the M0 headless page probe: one Viva page that holds
// the 5000-message store, the 200000-point three-channel waveform ring and the
// 5000-line terminal kernel in the same process and paints all three panes.
// The message pane is a Canvas virtual list: only the visible rows are drawn,
// so painting cost does not scale with the 5000 retained messages.
//
// It is measurement scaffolding for docs/m0/m0-load-probe.md, not a P0
// product view, and does not touch cmd/kart or any existing prototype.
package m0probeui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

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
	WindowTitle  = "KART M0 负载探针"
	WindowWidth  = 1280
	WindowHeight = 800
	MinWidth     = 960
	MinHeight    = 640

	toolbarHeight = 44.0
	messageHeader = 28.0
	messageRowH   = 24.0
	waveHeader    = 28.0
	termHeader    = 28.0
	waveWindow    = 5000
)

// Proto is the page model. Every field is touched on the window thread.
type Proto struct {
	messages *m0probe.Store
	wave     *waveform.Buffer
	term     *terminal.Kernel
	closed   bool

	themeDef theme.Definition
	theme    gfx.Theme

	msgHandlers  vui.Handlers
	waveHandlers vui.Handlers
	termHandlers vui.Handlers

	msgRect gfx.Rect
	msgTop  int

	// Last-paint observations for tests and the page probe.
	msgVisible int
	msgDrawn   int

	env    waveform.Envelope
	waveX0 float64
	waveX1 float64

	termValue strings.Builder
	termRuns  []gfx.TextRun
}

// New loads the three M0 workloads into one page and process. The caller owns
// Close, which releases the terminal kernel (its response-pump goroutine).
func New() *Proto {
	messages := m0probe.NewStore(m0probe.DefaultMessageLimit)
	m0probe.LoadMessages(messages)
	wave := m0probe.LoadWaveform()
	term := m0probe.LoadTerminal()

	p := &Proto{
		messages: messages,
		wave:     wave,
		term:     term,
		msgTop:   0,
	}
	def := theme.All()[0]
	p.themeDef = def
	p.theme = kartui.VivaTheme(def)
	if total := wave.Total(); total > 0 {
		p.waveX1 = float64(total - 1)
		p.waveX0 = p.waveX1 - float64(waveWindow-1)
		if p.waveX0 < 0 {
			p.waveX0 = 0
		}
	}
	p.msgHandlers = vui.Handlers{
		Role:   gfx.RoleGroup,
		Scroll: p.onMessageScroll,
	}
	p.waveHandlers = vui.Handlers{Role: gfx.RoleGroup}
	p.termHandlers = vui.Handlers{Role: gfx.RoleGroup}
	return p
}

// NewConfig is the one configuration shared by the real entry point and the
// headless tests.
func NewConfig(p *Proto) vivaapp.Config {
	page := vui.NewPage(vui.PageConfig{View: p.Page, Theme: &p.theme})
	return desktop.Configure(page, vivaapp.Config{
		Title:     WindowTitle,
		Width:     WindowWidth,
		Height:    WindowHeight,
		MinWidth:  MinWidth,
		MinHeight: MinHeight,
	})
}

func (p *Proto) Close() {
	if p.closed {
		return
	}
	p.closed = true
	_ = p.term.Close()
}

// Messages, Waveform and Terminal expose the three workloads to tests and the
// command-line probe (they are the probe's data, not a product API).
func (p *Proto) Messages() *m0probe.Store   { return p.messages }
func (p *Proto) Waveform() *waveform.Buffer { return p.wave }
func (p *Proto) Terminal() *terminal.Kernel { return p.term }

func (p *Proto) Page() {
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
}

func (p *Proto) toolbar() {
	th := &p.theme
	vui.Row().FillWidth().Height(toolbarHeight).PadX(12).Gap(10).Items(vui.Center).
		Background(th.Card).Children(func() {
		vui.Text(WindowTitle).Bold().FontSize(15).Color(th.Foreground)
		vui.Text("消息 5000（含 8192 B 折叠帧）· 波形 200k×3 · 终端 5000 行").
			FontSize(11).Color(th.MutedForeground)
		vui.Slot().Grow(1)
		vui.Text(fmt.Sprintf("消息滚动行 %d", p.msgTop)).FontSize(11).Color(th.MutedForeground)
	})
}

// ---- message list (virtual) ------------------------------------------------

func (p *Proto) visibleMessageRows() int {
	areaH := p.msgRect.Height - float32(messageHeader)
	if areaH <= 0 {
		return 20
	}
	rows := int(areaH / float32(messageRowH))
	if rows < 1 {
		rows = 1
	}
	return rows
}

// MaxScroll is the largest first-visible row for the current painted height.
func (p *Proto) MaxScroll() int {
	rows := p.visibleMessageRows()
	maxScroll := p.messages.Len() - rows
	if maxScroll < 0 {
		maxScroll = 0
	}
	return maxScroll
}

// ScrollTo moves the virtual list to the given first-visible row, clamped to
// [0, MaxScroll]. It does not paint by itself.
func (p *Proto) ScrollTo(row int) {
	if row < 0 {
		row = 0
	}
	if max := p.MaxScroll(); row > max {
		row = max
	}
	p.msgTop = row
}

// ScrollRow is the first visible message index of the virtual list.
func (p *Proto) ScrollRow() int { return p.msgTop }

// VisibleRange returns the first row and the number of rows drawn by the last
// message-list paint.
func (p *Proto) VisibleRange() (first, count int) { return p.msgTop, p.msgVisible }

// DrawnRows is the number of message rows painted in the last message-list
// paint (the virtual list draws only the visible window, not 5000 rows).
func (p *Proto) DrawnRows() int { return p.msgDrawn }

func (p *Proto) onMessageScroll(ev gfx.ScrollEvent) gfx.EventResult {
	if p.msgRect.Height <= 0 {
		return gfx.EventResult{}
	}
	dy := ev.StepYIn(float32(messageRowH), p.msgRect.Height-float32(messageHeader))
	lines := int(math.Round(float64(dy) / float64(messageRowH)))
	if lines == 0 && dy != 0 {
		if dy > 0 {
			lines = 1
		} else {
			lines = -1
		}
	}
	if lines == 0 {
		return gfx.EventResult{Handled: true}
	}
	next := p.msgTop + lines
	if next < 0 {
		next = 0
	}
	if max := p.MaxScroll(); next > max {
		next = max
	}
	if next == p.msgTop {
		return gfx.EventResult{Handled: true}
	}
	p.msgTop = next
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (p *Proto) drawMessages(d *vui.DrawContext) {
	rect := d.Rect
	p.msgRect = rect
	canvas := d.Canvas
	th := d.Theme
	canvas.Fill(rect, th.Card)
	canvas.Clip(rect)
	defer canvas.Unclip()

	// Header.
	headerStyle := gfx.TextStyle{Size: 12, Color: th.Foreground}
	canvas.Label(fmt.Sprintf("消息列表 · %d 条 · 仅绘制可见行 %d–%d", p.messages.Len(), p.msgTop+1, min(p.messages.Len(), p.msgTop+p.visibleMessageRows())),
		gfx.Rect{X: rect.X + 10, Y: rect.Y + 5, Width: rect.Width - 20, Height: 18}, headerStyle)
	canvas.Fill(gfx.Rect{X: rect.X, Y: rect.Y + float32(messageHeader) - 1, Width: rect.Width, Height: 1}, th.Border)

	areaY := rect.Y + float32(messageHeader)
	areaH := rect.Height - float32(messageHeader)
	rows := p.visibleMessageRows()
	p.ScrollTo(p.msgTop)
	start := p.msgTop
	total := p.messages.Len()
	p.msgVisible = 0
	p.msgDrawn = 0
	rowStyle := gfx.TextStyle{Size: 11, Color: th.Foreground, Mono: true, MonoFace: gfx.MonoSystem}
	foldedStyle := gfx.TextStyle{Size: 11, Color: th.Warning, Mono: true, MonoFace: gfx.MonoSystem}
	for r := 0; r < rows; r++ {
		idx := start + r
		if idx >= total {
			break
		}
		m, _ := p.messages.At(idx)
		y := areaY + float32(r)*float32(messageRowH)
		rowBg := th.Background
		rowBg.Alpha = 0.35
		if r%2 == 1 {
			canvas.Fill(gfx.Rect{X: rect.X + 1, Y: y, Width: rect.Width - 12, Height: float32(messageRowH) - 2}, rowBg)
		}
		preview := m.DisplayBytes()
		line := fmt.Sprintf("%s %06d  %3dB  %s", m.Direction.String(), idx, len(m.Raw), m0probe.ASCIIView(preview))
		style := rowStyle
		if m.Collapsed() {
			line += fmt.Sprintf("  …[折叠 %dB]", len(m.Raw))
			style = foldedStyle
		}
		if len(line) > 110 {
			line = line[:110] + "…"
		}
		canvas.Label(line, gfx.Rect{X: rect.X + 10, Y: y + 3, Width: rect.Width - 24, Height: float32(messageRowH) - 4}, style)
		p.msgVisible++
		p.msgDrawn++
	}

	// Thin scrollbar track and thumb.
	maxScroll := p.MaxScroll()
	trackX := rect.X + rect.Width - 7
	canvas.Fill(gfx.Rect{X: trackX, Y: areaY, Width: 3, Height: areaH}, th.Border)
	if total > 0 && maxScroll > 0 {
		thumbH := areaH * float32(rows) / float32(total)
		if thumbH < 18 {
			thumbH = 18
		}
		thumbY := areaY + (areaH-thumbH)*float32(p.msgTop)/float32(maxScroll)
		accent := th.MutedForeground
		canvas.Fill(gfx.Rect{X: trackX, Y: thumbY, Width: 3, Height: thumbH}, accent)
	}
}

// ---- waveform pane ---------------------------------------------------------

func (p *Proto) drawWaveform(d *vui.DrawContext) {
	rect := d.Rect
	canvas := d.Canvas
	th := d.Theme
	canvas.Fill(rect, th.Card)
	canvas.Clip(rect)
	defer canvas.Unclip()

	canvas.Label(fmt.Sprintf("波形 200k×3 · 窗口 %d 点 · X %.0f–%.0f", waveWindow, p.waveX0, p.waveX1),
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
	axis := gfx.TextStyle{Size: 10, Color: th.MutedForeground}
	for i := 0; i <= 4; i++ {
		f := float64(i) / 4
		y := float32(float64(plot.Y) + f*float64(plot.Height))
		canvas.Fill(gfx.Rect{X: plot.X, Y: y, Width: plot.Width, Height: 1}, grid)
		label := strconv.FormatFloat(yMax-f*(yMax-yMin), 'g', 4, 64)
		canvas.LabelAligned(label, gfx.Rect{X: rect.X + 4, Y: y - 7, Width: 44, Height: 14}, axis, gfx.AlignEnd)
	}
	for i := 0; i <= 4; i++ {
		x := plot.X + float32(float64(i)/4)*plot.Width
		canvas.Fill(gfx.Rect{X: x, Y: plot.Y, Width: 1, Height: plot.Height}, grid)
	}

	// Legend in the top margin.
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
}

// ---- terminal pane ---------------------------------------------------------

func (p *Proto) drawTerminal(d *vui.DrawContext) {
	rect := d.Rect
	canvas := d.Canvas
	th := d.Theme
	canvas.Fill(rect, th.Card)
	canvas.Clip(rect)
	defer canvas.Unclip()

	canvas.Label("终端 98×34 · scrollback 5000 行（彩色中文/emoji）",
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

	for y := 0; y < rows; y++ {
		row := snap.Cells[y]
		top := areaY + float32(y)*ch
		for x := 0; x < maxCols; {
			cell := row[x]
			span := cell.Width
			if span < 1 {
				span = 1
			}
			if cell.BG != snap.DefaultBG {
				bg := cell.BG
				start := x
				for x < maxCols {
					c := row[x]
					w := c.Width
					if w < 1 {
						w = 1
					}
					if c.BG != bg {
						break
					}
					x += w
				}
				canvas.Fill(gfx.Rect{
					X: areaX + float32(start)*cw, Y: top,
					Width: float32(x-start) * cw, Height: ch,
				}, gfx.RGB24(bg))
			} else {
				x += span
			}
		}
	}

	rowStyle := gfx.TextStyle{Size: fontSize, Color: th.Foreground, Mono: true, MonoFace: face}
	p.termValue.Reset()
	runs := p.termRuns[:0]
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
			if c.Conceal {
				text = " "
			}
			color := gfx.RGB24(c.FG)
			if c.Faint {
				bg := gfx.RGB24(c.BG)
				color = gfx.Color{
					Red:   color.Red + (bg.Red-color.Red)*0.55,
					Green: color.Green + (bg.Green-color.Green)*0.55,
					Blue:  color.Blue + (bg.Blue-color.Blue)*0.55,
					Alpha: 1,
				}
			}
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
	}
	p.termRuns = runs
}
