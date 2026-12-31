package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	vui "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/window"

	"github.com/kali20177/kart/native/internal/terminal"
	"github.com/kali20177/kart/native/internal/theme"
)

// TerminalStyle holds the resolved terminal palette and Canvas metrics used to
// paint a TerminalView. It is derived from a KART theme definition so the
// terminal uses the same 16 colors and viewport tokens as the rest of KART.
type TerminalStyle struct {
	Palette      terminal.Palette
	Background   gfx.Color
	Foreground   gfx.Color
	Cursor       gfx.Color
	CursorAccent gfx.Color
	Selection    gfx.Color
	FontSize     float32
	MonoFace     gfx.MonoFace
}

// TerminalStyleFor maps a KART built-in theme's Terminal tokens into Viva
// colors for the Canvas renderer.
func TerminalStyleFor(def theme.Definition) TerminalStyle {
	bg, fg, cursor, accent := terminal.MustHex(def.Terminal.Background), terminal.MustHex(def.Terminal.Foreground), terminal.MustHex(def.Terminal.Cursor), terminal.MustHex(def.Terminal.CursorAccent)
	return TerminalStyle{
		Palette:      terminal.PaletteFromTheme(def.Terminal),
		Background:   gfx.RGB24(bg),
		Foreground:   gfx.RGB24(fg),
		Cursor:       gfx.RGB24(cursor),
		CursorAccent: gfx.RGB24(accent),
		Selection:    parseRGBA(def.Terminal.Selection, gfx.RGBA(88, 166, 255, 0.30)),
		FontSize:     14,
		MonoFace:     gfx.MonoSystem,
	}
}

// parseRGBA parses "rgba(r,g,b,a)" from the theme tokens. A malformed value
// falls back to def so a theme typo cannot blank the selection.
func parseRGBA(value string, def gfx.Color) gfx.Color {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "rgba(") || !strings.HasSuffix(value, ")") {
		return def
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(value, "rgba("), ")"), ",")
	if len(parts) != 4 {
		return def
	}
	r, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	g, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	b, err3 := strconv.Atoi(strings.TrimSpace(parts[2]))
	a, err4 := strconv.ParseFloat(strings.TrimSpace(parts[3]), 32)
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
		return def
	}
	clamp := func(v, lo, hi int) uint8 {
		if v < lo {
			v = lo
		}
		if v > hi {
			v = hi
		}
		return uint8(v)
	}
	alpha := float32(a)
	if alpha < 0 {
		alpha = 0
	}
	if alpha > 1 {
		alpha = 1
	}
	return gfx.RGBA(clamp(r, 0, 255), clamp(g, 0, 255), clamp(b, 0, 255), alpha)
}

// TerminalView is the Viva Canvas terminal control: it owns the terminal
// handlers (keyboard, IME preedit, pointer selection, wheel scroll, clipboard)
// and paints the cvt grid as background fills plus fixed-pitch LabelRuns rows.
//
// All fields are window-thread state, except the immutable terminal.Snapshot
// obtained from the session on each paint.
type TerminalView struct {
	session  *terminal.Session
	style    TerminalStyle
	handlers vui.Handlers
	input    window.TextInput

	state    window.TextState
	preedit  string
	onAction func(string)

	rect     gfx.Rect
	hasRect  bool
	cellW    float32
	cellH    float32
	dragging bool
	dragged  bool
	anchor   terminal.Point
}

// NewTerminalView builds the control around a running terminal session.
func NewTerminalView(session *terminal.Session, style TerminalStyle) *TerminalView {
	if style.FontSize <= 0 {
		style.FontSize = 14
	}
	v := &TerminalView{session: session, style: style}
	v.handlers = vui.Handlers{
		Role:    gfx.RoleTerminal,
		Cursor:  gfx.PointerCursorText,
		Key:     v.onKey,
		Pointer: v.onPointer,
		Scroll:  v.onScroll,
		Text:    v.textInput,
	}
	return v
}

// Handlers returns the Viva control handlers for ui.Control.
func (v *TerminalView) Handlers() *vui.Handlers { return &v.handlers }

// SetActionReporter receives one-line status strings for clipboard actions
// (shown by the prototype toolbar) so copy/paste shortcuts have feedback.
func (v *TerminalView) SetActionReporter(fn func(string)) { v.onAction = fn }

// Bounds returns the terminal control's rectangle from the last paint.
func (v *TerminalView) Bounds() gfx.Rect { return v.rect }

// CellSize returns the measured cell width and height from the last paint.
func (v *TerminalView) CellSize() (float32, float32) { return v.cellW, v.cellH }

// Preedit returns the input-method preedit text currently shown at the cursor
// cell. It is updated by TextSetMarked and cleared on commit/unmark/cancel.
func (v *TerminalView) Preedit() string { return v.preedit }

// Draw paints the visible snapshot. It also reconciles the kernel grid and the
// PTY size with the container's measured cols/rows, so window or pane resizes
// reach the child (SIGWINCH on Unix).
func (v *TerminalView) Draw(d *vui.DrawContext) {
	canvas := d.Canvas
	rect := d.Rect
	v.rect, v.hasRect = rect, true
	// The keyboard left the terminal (another control took it): an in-flight
	// composition must not survive, or its preedit would draw again and its
	// stale candidates would commit together with the next input.
	if !d.State.Focused {
		v.CancelComposition()
	}
	cw, ch := canvas.MonoCellSize(v.style.FontSize, v.style.MonoFace)
	if cw <= 0 {
		cw = v.style.FontSize * 0.6
	}
	if ch <= 0 {
		ch = v.style.FontSize * 1.18
	}
	v.cellW, v.cellH = cw, ch
	cols := int(math.Floor(float64(rect.Width / cw)))
	rows := int(math.Floor(float64(rect.Height / ch)))
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	snap := v.session.Snapshot()
	if snap.Cols != cols || snap.Rows != rows {
		_ = v.session.Resize(cols, rows)
		snap = v.session.Snapshot()
	}
	canvas.Fill(rect, v.style.Background)
	canvas.Clip(rect)
	defer canvas.Unclip()

	// Backgrounds and selection tints first, so glyphs paint on top.
	for y := 0; y < snap.Rows; y++ {
		row := snap.Cells[y]
		top := rect.Y + float32(y)*ch
		for x := 0; x < snap.Cols; {
			cell := row[x]
			span := cell.Width
			if span < 1 {
				span = 1
			}
			start := x
			if cell.BG != snap.DefaultBG {
				bg := cell.BG
				for x < snap.Cols {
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
					X: rect.X + float32(start)*cw, Y: top,
					Width: float32(x-start) * cw, Height: ch,
				}, gfx.RGB24(bg))
			} else {
				x += span
			}
		}
		// Selection highlight over the cell backgrounds.
		for x := 0; x < snap.Cols; {
			if !row[x].Selected {
				x++
				continue
			}
			start := x
			for x < snap.Cols && row[x].Selected {
				w := row[x].Width
				if w < 1 {
					w = 1
				}
				x += w
			}
			canvas.Fill(gfx.Rect{
				X: rect.X + float32(start)*cw, Y: top,
				Width: float32(x-start) * cw, Height: ch,
			}, v.style.Selection)
		}
	}

	// Text rows: one fixed-pitch LabelRuns line per non-blank row, grouped by
	// style for ASCII and split per character for non-ASCII (Viva grid rule).
	rowStyle := gfx.TextStyle{Size: v.style.FontSize, Color: v.style.Foreground, Mono: true, MonoFace: v.style.MonoFace}
	var value strings.Builder
	runs := make([]gfx.TextRun, 0, 64)
	for y := 0; y < snap.Rows; y++ {
		row := snap.Cells[y]
		last := -1
		for x := 0; x < snap.Cols; x++ {
			c := row[x]
			if c.Width != 0 && c.Text != "" && c.Text != " " {
				last = x
			}
		}
		if last < 0 {
			continue
		}
		value.Reset()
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
				color = blend(color, gfx.RGB24(c.BG), 0.55)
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
					value.WriteString(text)
					continue
				}
			}
			runs = append(runs, gfx.TextRun{
				Column: int32(x), Bytes: int32(len(text)), Cells: int32(cells),
				Color: color, Weight: weight, Italic: c.Italic,
				Underline: c.Underline, Strike: c.Strike,
			})
			value.WriteString(text)
		}
		if len(runs) == 0 {
			continue
		}
		canvas.LabelRuns(value.String(), gfx.Rect{
			X: rect.X, Y: rect.Y + float32(y)*ch,
			Width: float32(snap.Cols) * cw, Height: ch,
		}, rowStyle, cw, runs)
	}

	// Cursor: draw only when the live cursor is inside the current viewport
	// (a view scrolled back past the cursor hides it, as cvt documents).
	viewY := snap.Cursor.Y + snap.ScrollOffset
	if !snap.Cursor.Hidden && viewY >= 0 && viewY < snap.Rows && snap.Cursor.X >= 0 && snap.Cursor.X < snap.Cols {
		cx := snap.Cursor.X
		cell := snap.Cells[viewY][cx]
		if cell.Width == 0 && cx > 0 {
			cx--
			cell = snap.Cells[viewY][cx]
		}
		w := cell.Width
		if w < 1 {
			w = 1
		}
		left := rect.X + float32(cx)*cw
		top := rect.Y + float32(viewY)*ch
		cellRect := gfx.Rect{X: left, Y: top, Width: float32(w) * cw, Height: ch}
		switch snap.Cursor.Style {
		case terminal.CursorUnderline:
			h := ch * 0.12
			if h < 2 {
				h = 2
			}
			canvas.Fill(gfx.Rect{X: left, Y: top + ch - h, Width: float32(w) * cw, Height: h}, v.style.Cursor)
		case terminal.CursorBar:
			sw := cw * 0.14
			if sw < 2 {
				sw = 2
			}
			canvas.Fill(gfx.Rect{X: left, Y: top, Width: sw, Height: ch}, v.style.Cursor)
		default:
			canvas.Fill(cellRect, v.style.Cursor)
			if cell.Width != 0 && cell.Text != "" && cell.Text != " " {
				canvas.Label(cell.Text, cellRect, gfx.TextStyle{
					Size: v.style.FontSize, Color: v.style.CursorAccent,
					Mono: true, MonoFace: v.style.MonoFace,
				})
			}
		}
	}
}

func blend(a, b gfx.Color, t float32) gfx.Color {
	return gfx.Color{
		Red:   a.Red + (b.Red-a.Red)*t,
		Green: a.Green + (b.Green-a.Green)*t,
		Blue:  a.Blue + (b.Blue-a.Blue)*t,
		Alpha: 1,
	}
}

// cellAt converts a window-space point inside the terminal rect to a logical
// cell coordinate (screen row or negative scrollback row).
func (v *TerminalView) cellAt(x, y float32) (terminal.Point, bool) {
	if !v.hasRect || v.cellW <= 0 || v.cellH <= 0 {
		return terminal.Point{}, false
	}
	if x < v.rect.X || y < v.rect.Y || x >= v.rect.X+v.rect.Width || y >= v.rect.Y+v.rect.Height {
		return terminal.Point{}, false
	}
	snap := v.session.Snapshot()
	col := int(math.Floor(float64(x-v.rect.X) / float64(v.cellW)))
	row := int(math.Floor(float64(y-v.rect.Y) / float64(v.cellH)))
	if col < 0 {
		col = 0
	}
	if col >= snap.Cols {
		col = snap.Cols - 1
	}
	if row < 0 {
		row = 0
	}
	if row >= snap.Rows {
		row = snap.Rows - 1
	}
	return terminal.Point{X: col, Y: row - snap.ScrollOffset}, true
}

func (v *TerminalView) onPointer(ev gfx.PointerEvent) gfx.EventResult {
	switch ev.Kind {
	case gfx.PointerDown:
		switch ev.Button {
		case gfx.PointerButtonSecondary:
			v.pasteClipboard()
			return gfx.EventResult{Handled: true, Repaint: true}
		case gfx.PointerButtonPrimary:
			pt, ok := v.cellAt(ev.X, ev.Y)
			if !ok {
				return gfx.EventResult{Handled: true}
			}
			v.dragging = true
			v.dragged = false
			v.anchor = pt
			v.session.ClearSelection()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	case gfx.PointerMove:
		if !v.dragging {
			return gfx.EventResult{}
		}
		if pt, ok := v.cellAt(ev.X, ev.Y); ok {
			if pt != v.anchor {
				v.dragged = true
			}
			v.session.SetSelection(v.anchor, pt)
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.PointerUp:
		if !v.dragging {
			return gfx.EventResult{}
		}
		v.dragging = false
		if v.dragged {
			if pt, ok := v.cellAt(ev.X, ev.Y); ok {
				v.session.SetSelection(v.anchor, pt)
			}
		} else {
			// A plain click is not a selection: it clears any previous one.
			v.session.ClearSelection()
		}
		v.dragged = false
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	return gfx.EventResult{}
}

func (v *TerminalView) onScroll(ev gfx.ScrollEvent) gfx.EventResult {
	if v.style.FontSize <= 0 || v.cellH <= 0 {
		return gfx.EventResult{}
	}
	dy := ev.StepYIn(v.cellH, v.rect.Height)
	lines := int(math.Round(float64(dy) / float64(v.cellH)))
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
	// Content moving down (positive delta) moves toward newer output, i.e. a
	// smaller scrollback offset.
	v.session.ScrollBy(-lines)
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (v *TerminalView) copyText() string { return v.session.SelectionText() }

func (v *TerminalView) copySelection() {
	text := v.session.SelectionText()
	if text == "" {
		v.report("未选中文本")
		return
	}
	if err := app.SetClipboardText(text); err != nil {
		v.report("复制失败：" + err.Error())
		return
	}
	v.report(fmt.Sprintf("已复制选中 %d 字符", utf8.RuneCountInString(text)))
}

func (v *TerminalView) pasteClipboard() {
	text, err := app.ClipboardText()
	if err != nil {
		v.report("粘贴失败：" + err.Error())
		return
	}
	if text == "" {
		v.report("剪贴板为空")
		return
	}
	v.session.Paste(text)
	v.report(fmt.Sprintf("已粘贴 %d 字符", utf8.RuneCountInString(text)))
}

func (v *TerminalView) report(msg string) {
	if v.onAction != nil {
		v.onAction(msg)
	}
}

func (v *TerminalView) onKey(ev gfx.KeyEvent) gfx.EventResult {
	if ev.Release {
		return gfx.EventResult{Handled: true}
	}
	// While an input method owns the composition (headless Compose or a native
	// preedit), arrows/Backspace/Enter/Esc belong to the input method. Swallow
	// them so they are never encoded into the PTY; Viva's native path already
	// withholds them, and this guard makes the headless protocol match.
	if v.state.Composing || v.preedit != "" {
		return gfx.EventResult{Handled: true}
	}
	mods := ev.Modifiers
	text := ev.Text
	lower := strings.ToLower(text)
	if ev.Key == gfx.KeyUnknown {
		meta := mods&gfx.ModifierMeta != 0
		ctrlShift := mods&gfx.ModifierControl != 0 && mods&gfx.ModifierShift != 0
		if meta || ctrlShift {
			switch lower {
			case "c":
				v.copySelection()
				return gfx.EventResult{Handled: true, Repaint: true}
			case "v":
				v.pasteClipboard()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			if meta {
				// Cmd chords other than copy/paste belong to the application,
				// not to the shell; do not encode them as plain characters.
				return gfx.EventResult{Handled: true}
			}
		}
	}
	if key, ok := mapGfxKey(ev.Key); ok {
		v.session.SendKey(terminal.KeyEvent{Code: key, Mod: mapMods(mods)})
		return gfx.EventResult{Handled: true}
	}
	if ev.Key == gfx.KeyUnknown && text != "" {
		if mods&(gfx.ModifierControl|gfx.ModifierAlt) == 0 {
			v.session.SendText(text)
		} else {
			r, _ := utf8.DecodeRuneInString(text)
			v.session.SendKey(terminal.KeyEvent{Code: r, Mod: mapMods(mods), Text: text})
		}
		return gfx.EventResult{Handled: true}
	}
	return gfx.EventResult{}
}

func mapMods(mods gfx.Modifiers) terminal.KeyMod {
	var out terminal.KeyMod
	if mods&gfx.ModifierShift != 0 {
		out |= terminal.ModShift
	}
	if mods&gfx.ModifierAlt != 0 {
		out |= terminal.ModAlt
	}
	if mods&gfx.ModifierControl != 0 {
		out |= terminal.ModCtrl
	}
	if mods&gfx.ModifierMeta != 0 {
		out |= terminal.ModMeta
	}
	return out
}

func mapGfxKey(key gfx.Key) (rune, bool) {
	switch key {
	case gfx.KeyUp:
		return terminal.KeyUp, true
	case gfx.KeyDown:
		return terminal.KeyDown, true
	case gfx.KeyLeft:
		return terminal.KeyLeft, true
	case gfx.KeyRight:
		return terminal.KeyRight, true
	case gfx.KeyHome:
		return terminal.KeyHome, true
	case gfx.KeyEnd:
		return terminal.KeyEnd, true
	case gfx.KeyInsert:
		return terminal.KeyInsert, true
	case gfx.KeyDelete:
		return terminal.KeyDelete, true
	case gfx.KeyPageUp:
		return terminal.KeyPageUp, true
	case gfx.KeyPageDown:
		return terminal.KeyPageDown, true
	case gfx.KeyTab:
		return terminal.KeyTab, true
	case gfx.KeyEnter:
		return terminal.KeyEnter, true
	case gfx.KeyBackspace:
		return terminal.KeyBackspace, true
	case gfx.KeyEscape:
		return terminal.KeyEscape, true
	case gfx.KeySpace:
		return terminal.KeySpace, true
	case gfx.KeyF1:
		return terminal.KeyF1, true
	case gfx.KeyF2:
		return terminal.KeyF2, true
	case gfx.KeyF3:
		return terminal.KeyF3, true
	case gfx.KeyF4:
		return terminal.KeyF4, true
	case gfx.KeyF5:
		return terminal.KeyF5, true
	case gfx.KeyF6:
		return terminal.KeyF6, true
	case gfx.KeyF7:
		return terminal.KeyF7, true
	case gfx.KeyF8:
		return terminal.KeyF8, true
	case gfx.KeyF9:
		return terminal.KeyF9, true
	case gfx.KeyF10:
		return terminal.KeyF10, true
	case gfx.KeyF11:
		return terminal.KeyF11, true
	case gfx.KeyF12:
		return terminal.KeyF12, true
	}
	return 0, false
}

// textInput hands Viva the native preedit surface for the terminal. Bounds
// starts at the cursor cell so the input method's candidate window follows the
// cursor, and spans the rest of that terminal row: Viva v0.7.3 rasterizes the
// composition into a texture exactly as wide as Bounds and clips at its edge,
// so a single cursor cell would show only the first character of the preedit.
func (v *TerminalView) textInput(ctx window.TextInputContext) *window.TextInput {
	bounds := ctx.Bounds
	if v.hasRect && v.cellW > 0 && v.cellH > 0 {
		snap := v.session.Snapshot()
		viewY := snap.Cursor.Y + snap.ScrollOffset
		if viewY >= 0 && viewY < snap.Rows && snap.Cursor.X >= 0 && snap.Cursor.X < snap.Cols {
			x := v.rect.X + float32(snap.Cursor.X)*v.cellW
			// Stay inside the terminal control; a composition longer than the
			// rest of this row still clips at the control's right edge because
			// Viva's preedit surface does not wrap.
			width := v.rect.X + v.rect.Width - x
			if width < v.cellW {
				width = v.cellW
			}
			bounds = gfx.Rect{
				X:      x,
				Y:      v.rect.Y + float32(viewY)*v.cellH,
				Width:  width,
				Height: v.cellH,
			}
		}
	}
	v.input = window.TextInput{
		Bounds:         bounds,
		FontSize:       v.style.FontSize,
		Color:          v.style.Foreground,
		MonoFace:       v.style.MonoFace,
		AltSendsEscape: true,
		CopyOverride:   true,
		CopyText:       v.copyText,
		State:          v.state,
		OnEvent:        v.onTextEvent,
	}
	return &v.input
}

// CancelComposition drops an unconfirmed input-method composition without
// sending it to the program. The native preedit surface and the application
// owned state are reset, so the next composition starts clean and nothing
// stale can be drawn or committed when focus returns. It reports whether
// there was a composition to drop.
func (v *TerminalView) CancelComposition() bool {
	if v.preedit == "" && !v.state.Composing {
		return false
	}
	v.preedit = ""
	v.state = window.TextState{Redraw: true}
	return true
}

// onTextEvent is the Viva text-service event path: committed text reaches the
// PTY; marked preedit and cancellation never do. It returns the application
// owned TextState so the runtime draws the preedit at the cursor cell.
func (v *TerminalView) onTextEvent(ev window.TextEvent) (window.TextState, error) {
	switch ev.Kind {
	case window.TextSetMarked:
		v.preedit = ev.Text
		end := utf8.RuneCountInString(ev.Text)
		v.state = window.TextState{
			Value:       ev.Text,
			Selection:   window.TextRange{Start: end, End: end},
			Composition: window.TextRange{Start: 0, End: end},
			Composing:   true,
			Redraw:      true,
		}
	case window.TextUnmark, window.TextCancelComposition:
		v.preedit = ""
		v.state = window.TextState{Redraw: true}
	case window.TextInsert:
		// A committed composition or typed text goes to the program as UTF-8.
		v.preedit = ""
		v.state = window.TextState{Redraw: true}
		if ev.Text != "" {
			v.session.SendText(ev.Text)
		}
	case window.TextPaste:
		v.preedit = ""
		v.state = window.TextState{Redraw: true}
		if ev.Text != "" {
			v.session.Paste(ev.Text)
		}
	case window.TextPasteNoText:
		v.state = window.TextState{Redraw: true}
	case window.TextCommandEvent, window.TextSetSelection:
		// A terminal owns editing itself; any command routed here (for
		// example while composing) must not become shell input.
		v.state = window.TextState{Composing: v.state.Composing, Value: v.state.Value, Selection: v.state.Selection, Composition: v.state.Composition, Redraw: true}
	}
	return v.state, nil
}
