// Package terminal adapts charm.land/cvt and go-pty into the KART terminal
// prototype. The kernel is Viva-free: it owns the cvt emulator behind a
// read/write lock, resolves styled cells against a KART palette, and exposes
// immutable snapshots for the Canvas renderer. The PTY session pairs the kernel
// with a real Unix PTY (ConPTY on Windows, uncertified).
package terminal

import (
	"errors"
	"image/color"
	"io"
	"sync"
	"sync/atomic"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// CursorStyle is the shape a terminal asks the host to draw.
type CursorStyle int

const (
	CursorBlock CursorStyle = iota
	CursorUnderline
	CursorBar
)

// KeyMod is the subset of terminal modifiers the prototype encodes.
type KeyMod uint8

const (
	ModShift KeyMod = 1 << iota
	ModAlt
	ModCtrl
	ModMeta
)

// KeyEvent is a Viva-independent key press. Code uses the cvt/uv key constants
// (or a printable rune); Text carries printable text when Code is not a
// dedicated named key.
type KeyEvent struct {
	Code rune
	Mod  KeyMod
	Text string
}

// Key codes re-exported from cvt (aliases of ultraviolet's key constants).
const (
	KeyUp        = cvt.KeyUp
	KeyDown      = cvt.KeyDown
	KeyLeft      = cvt.KeyLeft
	KeyRight     = cvt.KeyRight
	KeyHome      = cvt.KeyHome
	KeyEnd       = cvt.KeyEnd
	KeyInsert    = cvt.KeyInsert
	KeyDelete    = cvt.KeyDelete
	KeyPageUp    = cvt.KeyPgUp
	KeyPageDown  = cvt.KeyPgDown
	KeyTab       = cvt.KeyTab
	KeyEnter     = cvt.KeyEnter
	KeyBackspace = cvt.KeyBackspace
	KeyEscape    = cvt.KeyEscape
	KeySpace     = cvt.KeySpace
	KeyF1        = cvt.KeyF1
	KeyF2        = cvt.KeyF2
	KeyF3        = cvt.KeyF3
	KeyF4        = cvt.KeyF4
	KeyF5        = cvt.KeyF5
	KeyF6        = cvt.KeyF6
	KeyF7        = cvt.KeyF7
	KeyF8        = cvt.KeyF8
	KeyF9        = cvt.KeyF9
	KeyF10       = cvt.KeyF10
	KeyF11       = cvt.KeyF11
	KeyF12       = cvt.KeyF12
)

// Point is a cell coordinate. Y in [0, Rows) addresses a screen row; a negative
// Y addresses the main screen's scrollback (-1 is the newest line), matching
// cvt.Text/Emulator.CellAt.
type Point struct {
	X, Y int
}

// Selection is a reading-order selection anchor and moving end.
type Selection struct {
	Start, End Point
}

// Cell is one immutable resolved grid cell. Text is a single grapheme cluster
// (or " " for a blank); Width 0 marks the continuation column of a wide cell.
// FG and BG are resolved 0xRRGGBB colours with Reverse already applied.
type Cell struct {
	Text       string
	Width      int
	FG, BG     uint32
	Selected   bool
	Bold       bool
	Faint      bool
	Italic     bool
	Underline  bool
	UnderlineN int
	Blink      bool
	Reverse    bool
	Conceal    bool
	Strike     bool
	Link       string
}

// Cursor is the snapshot cursor in live-screen coordinates. To place it in a
// scrolled view add ScrollOffset to Y; hide it when that falls outside Rows.
type Cursor struct {
	X, Y     int
	Hidden   bool
	Style    CursorStyle
	Blinking bool
}

// Snapshot is an immutable copy of the visible viewport (scrollback rows plus
// live screen rows) plus the metadata the renderer and tests need.
type Snapshot struct {
	Cols, Rows    int
	Cells         [][]Cell
	Cursor        Cursor
	ScrollOffset  int
	ScrollbackLen int
	AltScreen     bool
	Title         string
	DefaultFG     uint32
	DefaultBG     uint32
	Selection     *Selection
}

// Line returns the text of row y without the zero-width placeholders of wide
// characters and without trailing blanks.
func (s Snapshot) Line(y int) string {
	if y < 0 || y >= len(s.Cells) {
		return ""
	}
	buf := make([]byte, 0, len(s.Cells[y])*2)
	for _, c := range s.Cells[y] {
		if c.Width == 0 {
			continue
		}
		if c.Text == "" {
			buf = append(buf, ' ')
		} else {
			buf = append(buf, c.Text...)
		}
	}
	for len(buf) > 0 && buf[len(buf)-1] == ' ' {
		buf = buf[:len(buf)-1]
	}
	return string(buf)
}

// KernelOptions configures NewKernel.
type KernelOptions struct {
	Cols, Rows int
	Scrollback int
	Palette    Palette
	// OnUpdate runs after new output, a resize, a scroll or a selection
	// change. It may be called from a PTY reader goroutine.
	OnUpdate func()
	// OnResponse receives bytes the emulator sends back to the program (CPR,
	// DA, OSC 52 replies, ...). A PTY session forwards them to the child.
	OnResponse func([]byte)
}

// Kernel owns a cvt emulator. All emulator access is serialized by mu; the
// OnUpdate callback is invoked after releasing it. The zero value is not
// usable; call NewKernel.
type Kernel struct {
	mu         sync.RWMutex
	emu        *cvt.Emulator
	palette    Palette
	title      string
	selection  *Selection
	onUpdate   func()
	onResponse func([]byte)
	closed     atomic.Bool
	closeOnce  sync.Once
}

// NewKernel creates a terminal of Cols x Rows with a 5000-line scrollback by
// default. The returned kernel starts a response-pump goroutine that drains
// cvt's input pipe (so SendText/SendKey never block even without a reader);
// Close stops it.
func NewKernel(opts KernelOptions) *Kernel {
	cols, rows := opts.Cols, opts.Rows
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	scrollback := opts.Scrollback
	if scrollback <= 0 {
		scrollback = DefaultScrollback
	}
	k := &Kernel{
		emu:        cvt.NewEmulator(cols, rows),
		palette:    opts.Palette.normalized(),
		onUpdate:   opts.OnUpdate,
		onResponse: opts.OnResponse,
	}
	k.emu.SetScrollbackSize(scrollback)
	// Title has no getter in cvt v1.1.0; the callback is the only route. It
	// runs while Write holds mu, so writing k.title directly is safe.
	k.emu.SetCallbacks(cvt.Callbacks{
		Title: func(name string) { k.title = name },
	})
	go k.pumpResponses()
	return k
}

func (k *Kernel) pumpResponses() {
	buf := make([]byte, 4096)
	for {
		n, err := k.emu.Read(buf)
		if n > 0 && k.onResponse != nil {
			chunk := make([]byte, n)
			copy(chunk, buf[:n])
			k.onResponse(chunk)
		}
		if err != nil {
			return
		}
	}
}

// Feed writes program output into the emulator. It satisfies io.Writer.
func (k *Kernel) Feed(p []byte) (int, error) {
	if k.closed.Load() {
		return 0, io.ErrClosedPipe
	}
	k.mu.Lock()
	n, err := k.emu.Write(p)
	k.mu.Unlock()
	if n > 0 || err != nil {
		k.notify()
	}
	return n, err
}

// Resize resizes the emulator. The main screen reflows its text and
// scrollback; the alternate screen is resized without reflow.
func (k *Kernel) Resize(cols, rows int) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	k.mu.Lock()
	k.emu.Resize(cols, rows)
	k.mu.Unlock()
	k.notify()
}

// Snapshot returns an immutable copy of the viewport. It is safe to call from
// the window thread while a PTY reader feeds output.
func (k *Kernel) Snapshot() Snapshot {
	k.mu.RLock()
	defer k.mu.RUnlock()
	cols, rows := k.emu.Width(), k.emu.Height()
	offset := k.emu.ScrollOffset()
	sbLen := k.emu.ScrollbackLen()
	sb := k.emu.Scrollback()
	snap := Snapshot{
		Cols:          cols,
		Rows:          rows,
		Cells:         make([][]Cell, rows),
		ScrollOffset:  offset,
		ScrollbackLen: sbLen,
		AltScreen:     k.emu.IsAltScreen(),
		Title:         k.title,
		DefaultFG:     k.palette.Foreground,
		DefaultBG:     k.palette.Background,
	}
	if k.selection != nil {
		sel := *k.selection
		snap.Selection = &sel
	}
	for y := 0; y < rows; y++ {
		logicalY := y - offset
		row := make([]Cell, cols)
		var sbLine uv.Line
		if logicalY < 0 {
			sbLine = sb.Line(sbLen + logicalY)
		}
		for x := 0; x < cols; x++ {
			var cell *uv.Cell
			if logicalY < 0 {
				if x < len(sbLine) {
					cell = &sbLine[x]
				}
			} else {
				cell = k.emu.CellAt(x, logicalY)
			}
			row[x] = k.resolveCell(cell, logicalY, x)
		}
		// The continuation column of a wide cell carries its base cell's
		// background/attributes (cvt stores a zero cell there) so backgrounds
		// and selection highlights cover both columns.
		for x := 1; x < cols; x++ {
			if row[x].Width != 0 {
				continue
			}
			prev := &row[x-1]
			row[x].FG = prev.FG
			row[x].BG = prev.BG
			row[x].Selected = prev.Selected
			row[x].Bold = prev.Bold
			row[x].Faint = prev.Faint
			row[x].Italic = prev.Italic
			row[x].Underline = prev.Underline
			row[x].UnderlineN = prev.UnderlineN
			row[x].Blink = prev.Blink
			row[x].Reverse = prev.Reverse
			row[x].Conceal = prev.Conceal
			row[x].Strike = prev.Strike
		}
		snap.Cells[y] = row
	}
	pos := k.emu.CursorPosition()
	style, blink := k.emu.CursorStyle()
	snap.Cursor = Cursor{
		X:        pos.X,
		Y:        pos.Y,
		Hidden:   k.emu.CursorHidden(),
		Style:    cursorStyle(style),
		Blinking: blink,
	}
	return snap
}

func cursorStyle(style cvt.CursorStyle) CursorStyle {
	switch style {
	case cvt.CursorUnderline:
		return CursorUnderline
	case cvt.CursorBar:
		return CursorBar
	default:
		return CursorBlock
	}
}

func (k *Kernel) resolveCell(c *uv.Cell, rowX, col int) Cell {
	out := Cell{
		Text:  " ",
		Width: 1,
		FG:    k.palette.Foreground,
		BG:    k.palette.Background,
	}
	if c == nil {
		return out
	}
	out.Text = c.Content
	if c.Content == "" && c.Width == 0 {
		out.Text = ""
	}
	out.Width = c.Width
	if out.Width == 0 && c.Content == "" {
		// continuation cell of a wide grapheme; keep width 0 and empty text
	} else if out.Text == "" {
		out.Text = " "
	}
	st := c.Style
	fg := k.palette.Foreground
	bg := k.palette.Background
	if st.Fg != nil {
		fg = k.color(st.Fg)
	}
	if st.Bg != nil {
		bg = k.color(st.Bg)
	}
	if st.Attrs&uv.AttrReverse != 0 {
		out.Reverse = true
		fg, bg = bg, fg
	}
	out.FG, out.BG = fg, bg
	out.Bold = st.Attrs&uv.AttrBold != 0
	out.Faint = st.Attrs&uv.AttrFaint != 0
	out.Italic = st.Attrs&uv.AttrItalic != 0
	out.Blink = st.Attrs&(uv.AttrBlink|uv.AttrRapidBlink) != 0
	out.Conceal = st.Attrs&uv.AttrConceal != 0
	out.Strike = st.Attrs&uv.AttrStrikethrough != 0
	out.Underline = st.Underline != uv.UnderlineNone
	out.UnderlineN = int(st.Underline)
	out.Link = c.Link.URL
	if k.selection != nil && k.isSelected(rowX, col) {
		out.Selected = true
	} else if k.selection != nil && out.Width > 1 && k.isSelected(rowX, col+out.Width-1) {
		out.Selected = true
	} else if k.selection != nil && out.Width == 0 && col > 0 && k.isSelected(rowX, col-1) {
		// The continuation column of a wide cell follows its base cell's
		// selection highlight.
		out.Selected = true
	}
	return out
}

// isSelected reports whether cell (row, col) falls in the reading-order range
// between the selection's endpoints (inclusive).
func (k *Kernel) isSelected(row, col int) bool {
	if k.selection == nil {
		return false
	}
	start, end := k.selection.Start, k.selection.End
	if end.Y < start.Y || (end.Y == start.Y && end.X < start.X) {
		start, end = end, start
	}
	if row < start.Y || row > end.Y {
		return false
	}
	if row == start.Y && col < start.X {
		return false
	}
	if row == end.Y && col > end.X {
		return false
	}
	return true
}

// color resolves a cvt/uv style colour. Indexed 0-15 use the KART palette; 16+
// consult cvt's indexed colour (including OSC 4 overrides); RGB passes through.
func (k *Kernel) color(c color.Color) uint32 {
	switch v := c.(type) {
	case ansi.BasicColor:
		idx := int(v)
		if idx >= 0 && idx < len(k.palette.Indexed) {
			return k.palette.Indexed[idx]
		}
	case ansi.IndexedColor:
		idx := int(v)
		if idx >= 0 && idx < len(k.palette.Indexed) {
			return k.palette.Indexed[idx]
		}
		if idx >= 0 && idx <= 255 {
			return rgbaHex(k.emu.IndexedColor(idx))
		}
	}
	return rgbaHex(c)
}

func rgbaHex(c color.Color) uint32 {
	if c == nil {
		return 0
	}
	r, g, b, _ := c.RGBA()
	return (uint32(r>>8) << 16) | (uint32(g>>8) << 8) | uint32(b>>8)
}

// ScrollbackLen returns the current number of lines in the main-screen
// scrollback (bounded by the configured limit, 5000 by default).
func (k *Kernel) ScrollbackLen() int {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.emu.ScrollbackLen()
}

// ScrollOffset returns how many lines the view is scrolled back (0 = live).
func (k *Kernel) ScrollOffset() int {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.emu.ScrollOffset()
}

// ScrollBy scrolls lines lines back into the scrollback (negative moves
// toward live output) and returns the new offset. It never scrolls the
// alternate screen.
func (k *Kernel) ScrollBy(lines int) int {
	k.mu.Lock()
	if k.emu.IsAltScreen() {
		k.mu.Unlock()
		return 0
	}
	cur := k.emu.ScrollOffset()
	maxLines := k.emu.ScrollbackLen()
	target := cur + lines
	if target < 0 {
		target = 0
	}
	if target > maxLines {
		target = maxLines
	}
	if target != cur {
		k.emu.SetScrollOffset(target)
	}
	k.mu.Unlock()
	if target != cur {
		k.notify()
	}
	return target
}

// SetScrollOffset scrolls the main-screen view to offset lines back, clamped
// to the scrollback length. The alternate screen ignores it.
func (k *Kernel) SetScrollOffset(offset int) {
	k.mu.Lock()
	if offset < 0 {
		offset = 0
	}
	if maxLines := k.emu.ScrollbackLen(); offset > maxLines {
		offset = maxLines
	}
	cur := k.emu.ScrollOffset()
	if !k.emu.IsAltScreen() && offset != cur {
		k.emu.SetScrollOffset(offset)
	}
	k.mu.Unlock()
	if offset != cur {
		k.notify()
	}
}

// ScrollToBottom returns the view to live output.
func (k *Kernel) ScrollToBottom() { k.SetScrollOffset(0) }

// SetSelection sets the selection endpoints in logical coordinates (screen rows
// 0..Rows-1, or negative Y for scrollback). It does not modify the emulator.
func (k *Kernel) SetSelection(start, end Point) {
	k.mu.Lock()
	k.selection = &Selection{Start: start, End: end}
	k.mu.Unlock()
	k.notify()
}

// ClearSelection removes the selection.
func (k *Kernel) ClearSelection() {
	k.mu.Lock()
	had := k.selection != nil
	k.selection = nil
	k.mu.Unlock()
	if had {
		k.notify()
	}
}

// SelectedText returns the text of the current selection; wide characters are
// included whole and soft-wrapped rows are joined, as cvt.Text specifies.
func (k *Kernel) SelectionText() string {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if k.selection == nil {
		return ""
	}
	return k.emu.Text(uv.Pos(k.selection.Start.X, k.selection.Start.Y), uv.Pos(k.selection.End.X, k.selection.End.Y))
}

// AllText returns the scrollback plus the live screen as text (the "复制全部"
// path).
func (k *Kernel) AllText() string {
	k.mu.RLock()
	defer k.mu.RUnlock()
	start := uv.Pos(0, -k.emu.ScrollbackLen())
	end := uv.Pos(k.emu.Width()-1, k.emu.Height()-1)
	return k.emu.Text(start, end)
}

// SendKey encodes a key press using the terminal's current modes and sends it
// to the input pipe (which a PTY session forwards to the child).
func (k *Kernel) SendKey(ev KeyEvent) {
	k.mu.RLock()
	k.emu.SendKey(uv.KeyPressEvent{Code: ev.Code, Mod: uv.KeyMod(ev.Mod), Text: ev.Text})
	k.mu.RUnlock()
}

// SendText sends committed text to the program without terminal encoding.
func (k *Kernel) SendText(text string) {
	if text == "" {
		return
	}
	k.mu.RLock()
	k.emu.SendText(text)
	k.mu.RUnlock()
}

// Paste sends text as a paste; bracketed-paste markers are added when the
// program enabled mode 2004.
func (k *Kernel) Paste(text string) {
	if text == "" {
		return
	}
	k.mu.RLock()
	k.emu.Paste(text)
	k.mu.RUnlock()
}

// Close closes the emulator and stops the response pump. It is idempotent.
func (k *Kernel) Close() error {
	var err error
	k.closeOnce.Do(func() {
		k.closed.Store(true)
		k.mu.Lock()
		err = k.emu.Close()
		k.mu.Unlock()
	})
	return err
}

func (k *Kernel) notify() {
	if k.onUpdate != nil {
		k.onUpdate()
	}
}

// ErrClosed reports use of a closed session.
var ErrClosed = errors.New("terminal: session closed")
