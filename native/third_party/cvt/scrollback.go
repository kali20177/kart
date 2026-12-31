package cvt

import (
	"slices"

	uv "github.com/charmbracelet/ultraviolet"
)

// DefaultScrollbackSize is the default maximum number of lines in the scrollback buffer.
const DefaultScrollbackSize = 10000

// Scrollback represents a scrollback buffer that stores lines scrolled off the screen.
//
// It is a ring buffer: once full, each new line replaces the oldest one in
// place, so adding a line costs the same however many lines are kept.
type Scrollback struct {
	// lines holds the lines, oldest at head once the buffer is full. Until
	// then head is 0 and new lines are appended.
	lines []uv.Line
	// wrapped holds, for each line, whether it continues on the next one, and
	// its marks.
	wrapped  []wrapKind
	head     int
	maxLines int
	sink     func(uv.Line)
	// offset is how many lines the view is scrolled back, at most len(lines).
	offset int
}

// NewScrollback creates a new scrollback buffer with the given maximum number of lines.
func NewScrollback(maxLines int) *Scrollback {
	if maxLines <= 0 {
		maxLines = DefaultScrollbackSize
	}
	return &Scrollback{
		lines:    make([]uv.Line, 0, min(maxLines, 1000)), // Pre-allocate reasonable capacity
		wrapped:  make([]wrapKind, 0, min(maxLines, 1000)),
		maxLines: maxLines,
	}
}

// Push adds a line to the scrollback buffer.
// If the buffer is full, the oldest line is removed.
//
// The line is copied, so the caller may reuse it.
func (s *Scrollback) Push(line uv.Line) {
	s.pushRow(line, len(line), noWrap)
}

// pushRow is Push for a line that is known to be blank from column used on,
// which saves looking at the blank cells to trim them. wrapped tells whether the
// line continues on the next one, and has its marks.
func (s *Scrollback) pushRow(line uv.Line, used int, wrapped wrapKind) {
	if s == nil || s.maxLines <= 0 {
		return
	}

	// Trim trailing empty cells. This helps with wrapping and window
	// resizing. A wrapped line keeps them, since they are part of the text
	// that goes on in the next line, unless a sink takes it, which doesn't
	// get to know that. The blank cell that a wide character left at the end
	// of a line is not part of the text.
	n := len(line)
	switch {
	case wrapped.wrap() == noWrap || s.sink != nil:
		n = trimmed(line, used)
	case wrapped.wrap() == wideWrap && n > 0 && isBlank(&line[n-1]):
		n--
	}

	if s.sink != nil {
		s.sink(line[:n])
		return
	}

	if s.offset > 0 {
		s.offset = min(s.offset+1, s.maxLines)
	}
	if len(s.lines) < s.maxLines {
		s.lines = append(s.lines, slices.Clone(line[:n]))
		s.wrapped = append(s.wrapped, wrapped)
		return
	}

	// Replace the oldest line, reusing its memory when it is large enough.
	old := s.lines[s.head]
	if cap(old) >= n {
		old = old[:n]
		copy(old, line[:n])
		// Drop what the rest of the old line referenced.
		clear(old[n:cap(old)])
	} else {
		old = slices.Clone(line[:n])
	}
	s.lines[s.head] = old
	s.wrapped[s.head] = wrapped
	s.head++
	if s.head == len(s.lines) {
		s.head = 0
	}
}

// SetSink makes Push hand each line to fn instead of keeping a copy of it,
// for a caller that stores scrolled-off lines its own way. fn gets the line
// without its trailing blank cells, and may only read it during the call: the
// cells are the screen's. A nil fn keeps lines in the buffer again.
//
// fn runs while the emulator is writing, so it must not call back into the
// emulator. With a [SafeEmulator], set it through
// [SafeEmulator.SetScrollbackSink] instead.
func (s *Scrollback) SetSink(fn func(uv.Line)) {
	if s != nil {
		s.sink = fn
	}
}

// trimmed returns the length of the line up to column n, less its trailing
// blank cells.
func trimmed(line uv.Line, n int) int {
	n = min(n, len(line))
	for n > 0 && isBlank(&line[n-1]) {
		n--
	}
	return keepWide(line, n)
}

// textLen is trimmed for the text of a line that is rewrapped, which does not
// count the blank cells that only have a background color, since they are what
// erasing leaves.
func textLen(line uv.Line, n int) int {
	n = min(n, len(line))
	for n > 0 && isErased(&line[n-1]) {
		n--
	}
	return keepWide(line, n)
}

// keepWide extends the first n cells of the line to the blank cells that go
// with a wide character at their end.
func keepWide(line uv.Line, n int) int {
	if n > 0 && line[n-1].Width > 1 {
		n = min(n-1+line[n-1].Width, len(line))
	}
	return n
}

// isBlank reports whether c is a zero cell or equal to [uv.EmptyCell]. It is
// the same as checking c.IsZero() || c.Equal(&uv.EmptyCell), without
// comparing colors.
func isBlank(c *uv.Cell) bool {
	return c.Style.Bg == nil && isErased(c)
}

// isErased is isBlank for a cell that may have a background color, which is
// what erasing with a color leaves.
func isErased(c *uv.Cell) bool {
	switch c.Width {
	case 1:
		if len(c.Content) != 1 || c.Content[0] != ' ' {
			return false
		}
	case 0:
		if len(c.Content) != 0 {
			return false
		}
	default:
		return false
	}
	return c.Style.Fg == nil && c.Style.UnderlineColor == nil &&
		c.Style.Attrs == 0 && c.Style.Underline == uv.UnderlineNone &&
		len(c.Link.URL) == 0 && len(c.Link.Params) == 0
}

// PushN adds n lines from the buffer starting at line y to the scrollback.
func (s *Scrollback) PushN(buf *uv.RenderBuffer, y, n int) {
	if s == nil || buf == nil || n <= 0 {
		return
	}

	for i := range min(n, buf.Height()-y) {
		if line := buf.Line(y + i); line != nil {
			s.Push(line)
		}
	}
}

// Len returns the number of lines in the scrollback buffer.
func (s *Scrollback) Len() int {
	if s == nil {
		return 0
	}
	return len(s.lines)
}

// MaxLines returns the maximum number of lines the scrollback buffer can hold.
func (s *Scrollback) MaxLines() int {
	if s == nil {
		return 0
	}
	return s.maxLines
}

// SetMaxLines sets the maximum number of lines in the scrollback buffer.
// If the current number of lines exceeds the new maximum, oldest lines are removed.
func (s *Scrollback) SetMaxLines(maxLines int) {
	if s == nil || maxLines <= 0 {
		return
	}

	s.unroll()
	// Remove the oldest lines, and copy the others into a new buffer, which
	// lets go of the lines that were removed.
	keep := min(len(s.lines), maxLines)
	size := max(keep, min(maxLines, 1000))
	s.lines = append(make([]uv.Line, 0, size), s.lines[len(s.lines)-keep:]...)
	s.wrapped = append(make([]wrapKind, 0, size), s.wrapped[len(s.wrapped)-keep:]...)
	s.maxLines = maxLines
	s.offset = min(s.offset, keep)
}

// setOffset scrolls the view n lines back, limited to the lines there are.
func (s *Scrollback) setOffset(n int) {
	if s != nil {
		s.offset = max(min(n, len(s.lines)), 0)
	}
}

// unroll moves the oldest line to the start of the buffer.
func (s *Scrollback) unroll() {
	if s != nil && s.head != 0 {
		slices.Reverse(s.lines[:s.head])
		slices.Reverse(s.lines[s.head:])
		slices.Reverse(s.lines)
		slices.Reverse(s.wrapped[:s.head])
		slices.Reverse(s.wrapped[s.head:])
		slices.Reverse(s.wrapped)
		s.head = 0
	}
}

// newest returns the index in lines of the newest line, if there is one.
func (s *Scrollback) newest() int {
	return (s.head + len(s.lines) - 1) % len(s.lines)
}

// endLine marks the newest line as not continuing on the next one, for what
// the screen puts after it that is not what it went on in.
func (s *Scrollback) endLine() {
	if s != nil && len(s.lines) > 0 {
		i := s.newest()
		s.wrapped[i] = s.wrapped[i].marks()
	}
}

// adopt is pushRow for a line that is trimmed already, which the scrollback
// keeps as it is.
func (s *Scrollback) adopt(line uv.Line, wrapped wrapKind) {
	if s == nil || s.maxLines <= 0 {
		return
	}
	if s.sink != nil {
		s.sink(line[:trimmed(line, len(line))])
		return
	}
	if len(s.lines) < s.maxLines {
		s.lines = append(s.lines, line)
		s.wrapped = append(s.wrapped, wrapped)
		return
	}
	s.lines[s.head], s.wrapped[s.head] = line, wrapped
	s.head++
	if s.head == len(s.lines) {
		s.head = 0
	}
}

// pop removes the n newest lines and returns them with their wrap kinds.
func (s *Scrollback) pop(n int) ([]uv.Line, []wrapKind) {
	if s == nil || n <= 0 {
		return nil, nil
	}
	s.unroll()
	keep := len(s.lines) - n
	lines, kinds := slices.Clone(s.lines[keep:]), slices.Clone(s.wrapped[keep:])
	clear(s.lines[keep:])
	s.lines, s.wrapped = s.lines[:keep], s.wrapped[:keep]
	return lines, kinds
}

// popWrapped removes the newest lines that continue in the next one, which is
// not in the scrollback, and returns them with their wrap kinds.
func (s *Scrollback) popWrapped() ([]uv.Line, []wrapKind) {
	s.unroll()
	n := 0
	for s != nil && n < len(s.lines) && s.wrapped[len(s.lines)-1-n].wrap() != noWrap {
		n++
	}
	return s.pop(n)
}

// needsReflow reports whether the lines have to be joined or split to fit
// the given width.
func (s *Scrollback) needsReflow(width int) bool {
	return s != nil && (slices.ContainsFunc(s.wrapped, func(w wrapKind) bool { return w.wrap() != noWrap }) ||
		slices.ContainsFunc(s.lines, func(l uv.Line) bool { return len(l) > width }))
}

// rewrap joins the lines that wrapped, and splits them again at the given
// width. The lines that are one row and fit are kept as they are.
func (s *Scrollback) rewrap(width int) {
	if !s.needsReflow(width) {
		return
	}
	s.unroll()
	lines := make([]uv.Line, 0, len(s.lines))
	kinds := make([]wrapKind, 0, len(s.lines))
	var arena []uv.Cell
	for a := 0; a < len(s.lines); {
		b := a
		for b < len(s.lines)-1 && s.wrapped[b].wrap() != noWrap {
			b++
		}
		if last := s.lines[b]; b > a || len(last) > width {
			// What erasing left at the end is not text.
			n := textLen(last, len(last))
			s.lines[b] = last[:n:n]
		}
		lines, kinds = appendRows(lines, kinds, &arena, s.lines[a:b+1], s.wrapped[a:b+1], width, 0)
		a = b + 1
	}
	drop := max(len(lines)-s.maxLines, 0)
	clear(lines[:drop])
	s.lines, s.wrapped = lines[drop:], kinds[drop:]
}

// marked appends to rows the position of each line that has the mark bit,
// oldest first, counting from the newest line, which is -1.
func (s *Scrollback) marked(rows []int, bit wrapKind) []int {
	if s == nil {
		return rows
	}
	n := len(s.lines)
	for i := range n {
		j := s.head + i
		if j >= n {
			j -= n
		}
		if s.wrapped[j]&bit != 0 {
			rows = append(rows, i-n)
		}
	}
	return rows
}

// Line returns the line at the given index.
// Index 0 is the oldest line, Len()-1 is the most recent.
// Returns nil if index is out of bounds.
//
// The line belongs to the scrollback buffer and may be overwritten once
// another line is added.
func (s *Scrollback) Line(index int) uv.Line {
	line, _ := s.row(index)
	return line
}

// row returns the line at the given index, and whether it continues on the
// next one.
func (s *Scrollback) row(index int) (uv.Line, wrapKind) {
	if s == nil || index < 0 || index >= len(s.lines) {
		return nil, noWrap
	}
	index += s.head
	if index >= len(s.lines) {
		index -= len(s.lines)
	}
	return s.lines[index], s.wrapped[index].wrap()
}

// Lines returns all lines in the scrollback buffer.
// Index 0 is the oldest line.
//
// The lines belong to the scrollback buffer and may be overwritten once
// another line is added.
func (s *Scrollback) Lines() []uv.Line {
	if s == nil {
		return nil
	}
	if s.head == 0 {
		return s.lines
	}
	lines := make([]uv.Line, 0, len(s.lines))
	lines = append(lines, s.lines[s.head:]...)
	return append(lines, s.lines[:s.head]...)
}

// Clear removes all lines from the scrollback buffer.
func (s *Scrollback) Clear() {
	if s == nil {
		return
	}
	clear(s.lines)
	s.lines, s.wrapped = s.lines[:0], s.wrapped[:0]
	s.head = 0
	s.offset = 0
}

// CellAt returns the cell at the given position in the scrollback buffer.
// x is the column, y is the line index (0 = oldest).
// Returns nil if position is out of bounds.
func (s *Scrollback) CellAt(x, y int) *uv.Cell {
	line := s.Line(y)
	if line == nil || x < 0 || x >= len(line) {
		return nil
	}
	return &line[x]
}
