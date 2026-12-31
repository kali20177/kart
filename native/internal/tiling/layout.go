// Package tiling is the pure model behind KART's light tiling container: a
// recursive binary tree of left/right or top/bottom splits over three fixed
// views (messages, waveform, terminal). It owns no Viva types so the layout
// rules, minimum sizes, closing/reopening and persistence can be tested without
// a window.
package tiling

import "fmt"

// PanelID identifies one of the three views. IDs are stable strings, never
// slice indexes, so persisted layouts and global actions survive reordering.
type PanelID string

const (
	Messages PanelID = "messages"
	Waveform PanelID = "waveform"
	Terminal PanelID = "terminal"

	// Unknown is not a real view; it names lookups that never match so tests
	// and callers can prove unknown IDs are refused.
	Unknown PanelID = "unknown"
)

// Panels returns the three view IDs in their agreed order: the order of the
// default layout and the Tab/reading order of the tree.
func Panels() []PanelID { return []PanelID{Messages, Waveform, Terminal} }

// Title is the user-facing name of the view, used in accessible names too.
func (p PanelID) Title() string {
	switch p {
	case Messages:
		return "消息"
	case Waveform:
		return "波形"
	case Terminal:
		return "终端"
	default:
		return string(p)
	}
}

// Known reports whether p is one of the three views of the prototype.
func (p PanelID) Known() bool {
	return p == Messages || p == Waveform || p == Terminal
}

// Axis is the direction in which a split divides its area. AxisHorizontal puts
// the first child on the left and the second on the right (a vertical divider);
// AxisVertical stacks the first child above the second (a horizontal divider).
type Axis string

const (
	AxisHorizontal Axis = "horizontal"
	AxisVertical   Axis = "vertical"
)

// Minimum sizes and the divider thickness, all in logical pixels. The minima
// apply to every visible panel; a split whose two sides cannot both reach their
// minimum shares the room in proportion to those minima instead of overflowing.
const (
	MinPanelWidth    = 180.0
	MinPanelHeight   = 140.0
	DividerThickness = 8.0
)

// Kind distinguishes a leaf (one view) from a split (two children).
type Kind string

const (
	KindLeaf  Kind = "leaf"
	KindSplit Kind = "split"
)

// Node is a node of the layout tree. A leaf has Panel and Closed; a split has
// ID, Axis, Ratio, First and Second. Closed leaves stay in the tree so closing
// only hides a view: reopening restores its agreed structural slot instead of
// guessing where it used to be.
type Node struct {
	Kind   Kind    `json:"kind"`
	Panel  PanelID `json:"panel,omitempty"`
	Closed bool    `json:"closed,omitempty"`

	ID     string  `json:"id,omitempty"`
	Axis   Axis    `json:"axis,omitempty"`
	Ratio  float64 `json:"ratio,omitempty"`
	First  *Node   `json:"first,omitempty"`
	Second *Node   `json:"second,omitempty"`
}

// Rect is a rectangle in logical pixels, relative to the tiling area.
type Rect struct {
	X, Y, W, H float64
}

// PanelRect is the area left for one visible panel.
type PanelRect struct {
	Panel PanelID
	Rect  Rect
}

// Divider is the draggable strip between the two children of one visible split.
type Divider struct {
	NodeID string
	Axis   Axis
	Rect   Rect
	// Ratio is the preference stored on the node; Rect reflects the clamped
	// share at the current size.
	Ratio float64
	// Span is the extent of the split's container along its axis (the room
	// the two children and the divider share). Drag and keyboard moves clamp
	// against it.
	Span float64
}

// Geometry is the result of laying a layout out in an area: the visible panels
// and the dividers between them, in tree order.
type Geometry struct {
	Area     Rect
	Panels   []PanelRect
	Dividers []Divider
}

// Layout is the whole tiling state: one tree plus the active block. There is
// exactly one Layout for the application (one global set of three views).
type Layout struct {
	root   *Node
	active PanelID
}

// Default returns the agreed default layout: messages occupies the left main
// area; the right column is split top/bottom into waveform and terminal. Both
// levels are ordinary recursive splits, so three blocks already demonstrate the
// binary tree.
func Default() *Layout {
	return &Layout{
		active: Messages,
		root: &Node{
			Kind:  KindSplit,
			ID:    "root",
			Axis:  AxisHorizontal,
			Ratio: 0.55,
			First: &Node{Kind: KindLeaf, Panel: Messages},
			Second: &Node{
				Kind:   KindSplit,
				ID:     "right",
				Axis:   AxisVertical,
				Ratio:  0.5,
				First:  &Node{Kind: KindLeaf, Panel: Waveform},
				Second: &Node{Kind: KindLeaf, Panel: Terminal},
			},
		},
	}
}

// Root returns the tree root. Callers must not mutate it; use the Layout
// methods for every change so invariants and the active block stay right.
func (l *Layout) Root() *Node { return l.root }

// Clone returns a deep copy of the layout.
func (l *Layout) Clone() *Layout {
	if l == nil {
		return nil
	}
	return &Layout{root: cloneNode(l.root), active: l.active}
}

func cloneNode(n *Node) *Node {
	if n == nil {
		return nil
	}
	c := *n
	c.First = cloneNode(n.First)
	c.Second = cloneNode(n.Second)
	return &c
}

// Active returns the active block's panel ID, or "" when every view is closed.
func (l *Layout) Active() PanelID { return l.active }

// leaf finds the leaf for panel in tree order.
func (l *Layout) leaf(panel PanelID) *Node {
	var found *Node
	l.walk(func(n *Node) {
		if found == nil && n.Kind == KindLeaf && n.Panel == panel {
			found = n
		}
	})
	return found
}

// walk visits nodes in tree order (first child before second).
func (l *Layout) walk(visit func(*Node)) {
	var walk func(*Node)
	walk = func(n *Node) {
		if n == nil {
			return
		}
		visit(n)
		walk(n.First)
		walk(n.Second)
	}
	walk(l.root)
}

// split finds a split node by its stable ID.
func (l *Layout) split(id string) *Node {
	var found *Node
	l.walk(func(n *Node) {
		if found == nil && n.Kind == KindSplit && n.ID == id {
			found = n
		}
	})
	return found
}

// panelOrder returns all panels of the tree in tree order.
func (l *Layout) panelOrder() []PanelID {
	var out []PanelID
	l.walk(func(n *Node) {
		if n.Kind == KindLeaf && n.Panel.Known() {
			out = append(out, n.Panel)
		}
	})
	return out
}

// VisiblePanels returns the open panels in tree order.
func (l *Layout) VisiblePanels() []PanelID {
	var out []PanelID
	l.walk(func(n *Node) {
		if n.Kind == KindLeaf && n.Panel.Known() && !n.Closed {
			out = append(out, n.Panel)
		}
	})
	return out
}

// ClosedPanels returns the hidden panels in tree order.
func (l *Layout) ClosedPanels() []PanelID {
	var out []PanelID
	l.walk(func(n *Node) {
		if n.Kind == KindLeaf && n.Panel.Known() && n.Closed {
			out = append(out, n.Panel)
		}
	})
	return out
}

// IsClosed reports whether panel is hidden. An unknown panel counts as closed.
func (l *Layout) IsClosed(panel PanelID) bool {
	n := l.leaf(panel)
	return n == nil || n.Closed
}

// visible reports whether n contributes any visible leaf.
func visible(n *Node) bool {
	if n == nil {
		return false
	}
	if n.Kind == KindLeaf {
		return !n.Closed
	}
	return visible(n.First) || visible(n.Second)
}

// minExtent is the least room a visible subtree needs along axis. A closed
// leaf needs nothing; a split along axis adds its divider and both minima; a
// split across axis needs the larger of its children's minima.
func minExtent(n *Node, axis Axis, thickness float64) float64 {
	if n == nil || !visible(n) {
		return 0
	}
	if n.Kind == KindLeaf {
		if axis == AxisHorizontal {
			return MinPanelWidth
		}
		return MinPanelHeight
	}
	a := minExtent(n.First, axis, thickness)
	b := minExtent(n.Second, axis, thickness)
	if n.Axis == axis {
		if a == 0 {
			return b
		}
		if b == 0 {
			return a
		}
		return a + thickness + b
	}
	return max(a, b)
}

// MinExtent exposes the minimum extent of a subtree along axis, counting only
// visible panels. It is useful to prove the clamping rules and to size the
// window's lower bound.
func MinExtent(n *Node, axis Axis, thickness float64) float64 {
	return minExtent(n, axis, thickness)
}

// clampRatio limits ratio so both visible children of the split keep their
// minimum extent inside span. If span cannot satisfy both minima, the room is
// shared in proportion to them. It does not mutate the node: a ratio chosen in
// a small window returns unchanged when the window grows again.
func clampRatio(ratio, minFirst, minSecond, span, thickness float64) float64 {
	avail := span - thickness
	if avail <= 0 {
		return 0.5
	}
	if minFirst+minSecond >= avail {
		if minFirst+minSecond <= 0 {
			return 0.5
		}
		return minFirst / (minFirst + minSecond)
	}
	lo := minFirst / avail
	hi := 1 - minSecond/avail
	if ratio < lo {
		return lo
	}
	if ratio > hi {
		return hi
	}
	return ratio
}

// Geometry lays the visible tree out in area. Splits with a closed side
// collapse so the remaining side takes the whole area; closed panels disappear
// and a split with no visible side contributes nothing.
func (l *Layout) Geometry(area Rect, thickness float64) Geometry {
	g := Geometry{Area: area, Panels: []PanelRect{}, Dividers: []Divider{}}
	var place func(n *Node, r Rect)
	place = func(n *Node, r Rect) {
		if n == nil {
			return
		}
		if n.Kind == KindLeaf {
			if n.Closed {
				return
			}
			g.Panels = append(g.Panels, PanelRect{Panel: n.Panel, Rect: r})
			return
		}
		firstVisible, secondVisible := visible(n.First), visible(n.Second)
		if !firstVisible && !secondVisible {
			return
		}
		if !firstVisible {
			place(n.Second, r)
			return
		}
		if !secondVisible {
			place(n.First, r)
			return
		}
		if n.Axis == AxisHorizontal {
			avail := r.W - thickness
			minFirst := minExtent(n.First, AxisHorizontal, thickness)
			minSecond := minExtent(n.Second, AxisHorizontal, thickness)
			first := clampRatio(n.Ratio, minFirst, minSecond, r.W, thickness)
			w := first * avail
			place(n.First, Rect{X: r.X, Y: r.Y, W: w, H: r.H})
			g.Dividers = append(g.Dividers, Divider{
				NodeID: n.ID, Axis: n.Axis,
				Rect:  Rect{X: r.X + w, Y: r.Y, W: thickness, H: r.H},
				Ratio: n.Ratio, Span: r.W,
			})
			place(n.Second, Rect{X: r.X + w + thickness, Y: r.Y, W: avail - w, H: r.H})
			return
		}
		avail := r.H - thickness
		minFirst := minExtent(n.First, AxisVertical, thickness)
		minSecond := minExtent(n.Second, AxisVertical, thickness)
		first := clampRatio(n.Ratio, minFirst, minSecond, r.H, thickness)
		h := first * avail
		place(n.First, Rect{X: r.X, Y: r.Y, W: r.W, H: h})
		g.Dividers = append(g.Dividers, Divider{
			NodeID: n.ID, Axis: n.Axis,
			Rect:  Rect{X: r.X, Y: r.Y + h, W: r.W, H: thickness},
			Ratio: n.Ratio, Span: r.H,
		})
		place(n.Second, Rect{X: r.X, Y: r.Y + h + thickness, W: r.W, H: avail - h})
	}
	place(l.root, area)
	return g
}

// String prints the layout shape for test failures and diagnostics.
func (l *Layout) String() string {
	var describe func(n *Node) string
	describe = func(n *Node) string {
		if n == nil {
			return "<nil>"
		}
		if n.Kind == KindLeaf {
			state := ""
			if n.Closed {
				state = ",closed"
			}
			return fmt.Sprintf("%s%s", n.Panel, state)
		}
		return fmt.Sprintf("%s(%s %.2f):[%s | %s]", n.ID, n.Axis, n.Ratio, describe(n.First), describe(n.Second))
	}
	return describe(l.root)
}

// SplitRatio returns the preferred ratio stored on split id.
func (l *Layout) SplitRatio(id string) (float64, bool) {
	n := l.split(id)
	if n == nil {
		return 0, false
	}
	return n.Ratio, true
}

// SetRatio stores a new preferred ratio on split id. Only a finite ratio
// strictly between 0 and 1 is accepted, so both sides always hold a share. The
// ratio is a preference: drawing clamps it to the visible minimum sizes, and a
// window that grows again returns to the chosen share.
func (l *Layout) SetRatio(id string, ratio float64) bool {
	n := l.split(id)
	if n == nil {
		return false
	}
	if !(ratio > 0 && ratio < 1) { // also rejects NaN
		return false
	}
	if n.Ratio == ratio {
		return false
	}
	n.Ratio = ratio
	return true
}

// DragRatio computes the ratio a split takes when its divider is dragged
// deltaPx along its axis from startRatio inside span. It clamps against the
// minimum extents of the two visible children along the split axis, so neither
// side is dragged below its minimum. deltaPx is positive right/down. A split
// that is unknown, hidden, or has a hidden child has no draggable divider and
// keeps startRatio.
func (l *Layout) DragRatio(id string, startRatio, deltaPx, span, thickness float64) float64 {
	n := l.split(id)
	if n == nil || !visible(n) || !visible(n.First) || !visible(n.Second) {
		return startRatio
	}
	avail := span - thickness
	if avail <= 0 {
		return clampRatio(startRatio, minExtent(n.First, n.Axis, thickness), minExtent(n.Second, n.Axis, thickness), span, thickness)
	}
	minFirst := minExtent(n.First, n.Axis, thickness)
	minSecond := minExtent(n.Second, n.Axis, thickness)
	return clampRatio(startRatio+deltaPx/avail, minFirst, minSecond, span, thickness)
}

// SetActive marks panel as the active block. Hidden and unknown panels are
// refused: the active block is always one of the visible views.
func (l *Layout) SetActive(panel PanelID) bool {
	n := l.leaf(panel)
	if n == nil || n.Closed || l.active == panel {
		return false
	}
	l.active = panel
	return true
}

// Close hides panel without removing it from the tree. Closing the active
// panel moves the active block to the next visible panel in tree order, or
// the previous one when there is no later visible panel. A closed panel keeps
// its slot: Reopen returns it there.
func (l *Layout) Close(panel PanelID) bool {
	n := l.leaf(panel)
	if n == nil || n.Closed {
		return false
	}
	n.Closed = true
	if l.active == panel {
		l.active = l.neighbour(panel)
	}
	return true
}

// neighbour picks the panel that becomes active when panel closes.
func (l *Layout) neighbour(panel PanelID) PanelID {
	order := l.panelOrder()
	idx := -1
	for i, p := range order {
		if p == panel {
			idx = i
			break
		}
	}
	for i := idx + 1; i < len(order); i++ {
		if !l.IsClosed(order[i]) {
			return order[i]
		}
	}
	for i := idx - 1; i >= 0; i-- {
		if !l.IsClosed(order[i]) {
			return order[i]
		}
	}
	return ""
}

// Reopen shows a closed panel again at its retained tree slot and makes it the
// active block. Opening an already visible or unknown panel is refused.
func (l *Layout) Reopen(panel PanelID) bool {
	n := l.leaf(panel)
	if n == nil || !n.Closed {
		return false
	}
	n.Closed = false
	l.active = panel
	return true
}

// Reset restores the agreed default layout: all three panels visible, default
// ratios, messages active.
func (l *Layout) Reset() {
	def := Default()
	l.root = def.root
	l.active = def.active
}
