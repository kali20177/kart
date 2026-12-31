// Package tilingui is the Viva page of the ticket-02 tiling prototype. It draws
// three views (messages, waveform, terminal) from one recursive binary layout
// tree, owns divider dragging, close/reopen, active-block focus and modal
// focus behaviour, and persists the tree through internal/tiling.
//
// It is deliberately separate from internal/ui (the ticket-01 shell) and from
// cmd/kart, so the shell and its tests are untouched.
package tilingui

import (
	"fmt"
	"os"
	"path/filepath"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	vui "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"github.com/kali20177/kart/native/internal/theme"
	"github.com/kali20177/kart/native/internal/tiling"
	kartui "github.com/kali20177/kart/native/internal/ui"
)

// Window geometry shared by the real prototype window and the headless tests.
const (
	WindowTitle  = "KART 平铺容器原型"
	WindowWidth  = 960
	WindowHeight = 640
	MinWidth     = 720
	MinHeight    = 500

	// ToolbarHeight is the fixed height of the header row. The tiling area is
	// everything below it; the layout needs its exact height to place panels,
	// so the toolbar has a fixed, testable height instead of growing with its
	// contents.
	ToolbarHeight = 52.0

	// TitleBarHeight is the height of each block's title bar, which carries
	// the block's name and its close button.
	TitleBarHeight = 34.0

	// keyStep is how far an arrow key moves a focused divider.
	keyStep = 16.0
)

// StatePathEnv overrides where the prototype stores its one global layout.
// Tests and the e2e runner point it at a throwaway HOME/file so they never
// read or write a real user profile.
const StatePathEnv = "KART_TILING_STATE"

// StatePath returns the file holding the one global layout tree. When
// KART_TILING_STATE is set it is used verbatim; otherwise the layout lives
// under the user's config directory for this application. There is exactly one
// file: layouts are not per port or per session.
func StatePath() string {
	if path := os.Getenv(StatePathEnv); path != "" {
		return path
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "kart", "proto-tiling-layout.json")
}

// focusTarget names the element that holds (or is asked to hold) keyboard
// focus. The values are the field bound through ui.FocusBind: unique per
// element, comparable, and carrying enough meaning for the page to map focus
// back to the active block and to the owning view.
type focusTarget string

const (
	focusBodyPrefix   = "body:"
	focusClosePrefix  = "close:"
	focusWritePrefix  = "write:"
	focusDividerPref  = "divider:"
	focusReopenPrefix = "reopen:"
)

func focusBody(panel tiling.PanelID) focusTarget { return focusTarget(focusBodyPrefix + string(panel)) }
func focusClose(panel tiling.PanelID) focusTarget {
	return focusTarget(focusClosePrefix + string(panel))
}
func focusWrite(panel tiling.PanelID) focusTarget {
	return focusTarget(focusWritePrefix + string(panel))
}
func focusDivider(id string) focusTarget { return focusTarget(focusDividerPref + id) }
func focusReopen(panel tiling.PanelID) focusTarget {
	return focusTarget(focusReopenPrefix + string(panel))
}

// panelFromFocus maps focus on a block's body, its close button or its
// "write data" button to that block. Focus on a divider, reopen button or
// toolbar control is not a block.
func panelFromFocus(f focusTarget) (tiling.PanelID, bool) {
	s := string(f)
	for _, prefix := range []string{focusBodyPrefix, focusClosePrefix, focusWritePrefix} {
		if len(s) > len(prefix) && s[:len(prefix)] == prefix {
			panel := tiling.PanelID(s[len(prefix):])
			if panel.Known() {
				return panel, true
			}
		}
	}
	return "", false
}

// dividerState is the per-divider control state that must survive paints: the
// handlers, the drawing callback and the split it moves. Handlers are kept in
// the model (not built in each paint) as Viva recommends.
type dividerState struct {
	id       string
	axis     tiling.Axis
	handlers vui.Handlers
}

// dragState is one in-flight divider drag. ratio is the split's ratio when the
// press landed, so pointer movement maps to a delta from the start position
// instead of accumulating rounding errors.
type dragState struct {
	splitID    string
	startRatio float64
	startCoord float64
}

// Proto is the page model of the tiling prototype. Every field is read and
// written on the window thread only, as Viva requires of page state.
type Proto struct {
	layout    *tiling.Layout
	data      *tiling.Data
	statePath string

	themeDef theme.Definition
	theme    gfx.Theme

	// focus is bound to block bodies, close buttons, write buttons, dividers
	// and reopen buttons through ui.FocusBind. Settling focus writes the
	// focused element's value here; assigning a value asks Viva to move focus
	// there in the next paint.
	focus focusTarget
	// pendingFocus is a focus request that must wait one paint: element
	// identities are positional, so a request issued in the paint where a
	// panel's declarations disappear would name the wrong control in the new
	// tree. requestFocus clears focus, stores the target here and asks Viva
	// for one more paint; the next paint assigns it so the request resolves
	// against the new, stable identities.
	pendingFocus focusTarget

	dividers map[string]*dividerState
	spans    map[string]float64 // current axis span of each visible split
	drag     *dragState

	modalOpen bool

	notice     string // short user-facing status (load/save problems)
	noticeFull string // diagnostic detail kept for tests and logs
}

// New builds the prototype page. A non-empty statePath makes the layout
// persistent: the file is loaded now (missing = default, corrupt/invalid =
// default plus a visible notice that the layout was reset) and saved after
// every layout change. An empty statePath keeps the layout in memory only.
func New(statePath string) *Proto {
	p := &Proto{
		data:      tiling.NewData(),
		statePath: statePath,
		dividers:  map[string]*dividerState{},
		spans:     map[string]float64{},
	}
	p.setTheme(theme.All()[0])
	p.layout = tiling.Default()
	if statePath != "" {
		loaded, err := tiling.LoadFile(statePath)
		p.layout = loaded
		if err != nil {
			p.notice = "状态文件无效，已恢复默认布局"
			p.noticeFull = err.Error()
		}
	}
	// Start with keyboard focus on the active block so Tab and the keyboard
	// work immediately; with every view closed, the first reopen button is
	// the natural first stop.
	if active := p.layout.Active(); active != "" {
		p.focus = focusBody(active)
	} else {
		p.focus = focusReopen(tiling.Messages)
	}
	return p
}

// Layout returns a snapshot of the current layout tree (safe to inspect in
// tests without handing out the live pointer).
func (p *Proto) Layout() *tiling.Layout { return p.layout.Clone() }

// Notice returns the short user-facing status message, empty when all is well.
func (p *Proto) Notice() string { return p.notice }

// NoticeDetail returns the full diagnostic behind Notice (for logs/tests).
func (p *Proto) NoticeDetail() string { return p.noticeFull }

// Theme returns the pointer handed to ui.PageConfig.Theme.
func (p *Proto) Theme() *gfx.Theme { return &p.theme }

func (p *Proto) setTheme(def theme.Definition) {
	p.themeDef = def
	p.theme = kartui.VivaTheme(def)
}

// NewConfig builds the Viva window configuration for p. cmd/proto-tiling and
// the headless tests share it, so the tested page and the shipped window are
// the same page. No startup trace instrumentation is added: this prototype is
// measured for drag/layout cost, not cold start.
func NewConfig(p *Proto) vivaapp.Config {
	page := vui.NewPage(vui.PageConfig{View: p.Page, Theme: p.Theme()})
	return desktop.Configure(page, vivaapp.Config{
		Title:     WindowTitle,
		Width:     WindowWidth,
		Height:    WindowHeight,
		MinWidth:  MinWidth,
		MinHeight: MinHeight,
	})
}

// save persists the layout after a change. Save errors are shown in the
// notice line and kept in NoticeDetail instead of panicking or failing the
// paint; the in-memory layout stays authoritative for the running window.
func (p *Proto) save() {
	if p.statePath == "" {
		return
	}
	if err := p.layout.SaveFile(p.statePath); err != nil {
		p.notice = "保存失败"
		p.noticeFull = err.Error()
		return
	}
	p.notice = ""
	p.noticeFull = ""
}

// applyFocusToActive moves the active block along with committed focus.
func (p *Proto) applyFocusToActive() {
	if panel, ok := panelFromFocus(p.focus); ok {
		if p.layout.SetActive(panel) {
			p.save()
		}
	}
}

// Page declares the window content. Viva calls it on every frame.
func (p *Proto) Page() {
	if p.pendingFocus != "" {
		p.focus = p.pendingFocus
		p.pendingFocus = ""
	}
	// Focus is written back into p.focus when the keyboard moves to a bound
	// element; applying it before declaring the toolbar means a focus change
	// and the active-block highlight appear in the same paint.
	p.applyFocusToActive()

	bounds := vui.PageBounds()
	area := tiling.Rect{
		X: float64(bounds.X),
		Y: float64(bounds.Y) + ToolbarHeight,
		W: float64(bounds.Width),
		H: float64(bounds.Height) - ToolbarHeight,
	}
	if area.H < 0 {
		area.H = 0
	}
	geo := p.layout.Geometry(area, tiling.DividerThickness)

	// Remember each visible split's span so pointer and key handlers can clamp
	// against the exact container size the user sees.
	clear(p.spans)
	for _, d := range geo.Dividers {
		p.spans[d.NodeID] = d.Span
	}

	vui.Column().Fill().Children(func() {
		p.toolbar()
		active := p.layout.Active()
		for _, pr := range geo.Panels {
			p.panelView(pr.Panel, pr.Rect, pr.Panel == active)
		}
		for _, d := range geo.Dividers {
			p.dividerView(d)
		}
		if len(geo.Panels) == 0 {
			p.emptyState(area)
		}
		p.modal()
	})
}

func (p *Proto) statusText() string {
	if active := p.layout.Active(); active != "" {
		return "活动块：" + active.Title()
	}
	return "活动块：无"
}

// toolbar declares the fixed header: product label, active block (or notice),
// reopen entries for hidden views (only while something is still visible, so
// labels never duplicate the empty state's buttons), reset and modal opener.
func (p *Proto) toolbar() {
	th := &p.theme
	visible := p.layout.VisiblePanels()
	closed := p.layout.ClosedPanels()
	vui.Row().FillWidth().Height(ToolbarHeight).PadX(12).Gap(8).Items(vui.Center).
		Background(th.Card).Children(func() {
		vui.Text("KART 平铺容器原型").Bold().FontSize(16).Color(th.Foreground)
		vui.Text(p.statusText()).FontSize(13).Color(th.MutedForeground)
		if p.notice != "" {
			vui.Text(p.notice).FontSize(13).Color(th.Danger)
		}
		vui.Slot().Grow(1)
		if len(visible) > 0 {
			for _, panel := range closed {
				panel := panel
				btn := vui.Button("重开" + panel.Title())
				btn = vui.FocusBind(btn, &p.focus, focusReopen(panel))
				if btn.Clicked() {
					p.reopen(panel)
				}
			}
		}
		if vui.Button("重置布局").Clicked() {
			p.resetLayout()
		}
		if vui.Button("关于平铺").Clicked() {
			p.modalOpen = true
		}
	})
}

// panelView draws one visible block at its computed rectangle: a title bar
// with the block name and a close button, and an interactive body that makes
// the block active when focused or pressed.
func (p *Proto) panelView(panel tiling.PanelID, r tiling.Rect, active bool) {
	th := &p.theme
	title := panel.Title()
	border := th.Border
	headerBg := th.CardElevated
	headerFg := th.Foreground
	if active {
		border = th.Primary
		headerBg = th.Primary
		headerFg = th.PrimaryForeground
	}
	vui.Column().Absolute().Left(float32(r.X)).Top(float32(r.Y)).
		Width(float32(r.W)).Height(float32(r.H)).
		Background(th.Card).Border(1, border).Clip().Children(func() {
		vui.Row().FillWidth().Height(TitleBarHeight).Background(headerBg).
			PadX(8).Gap(6).Items(vui.Center).Children(func() {
			vui.Text(title).Bold().FontSize(14).Color(headerFg)
			vui.Slot().Grow(1)
			closeBtn := vui.Button("关闭" + title)
			closeBtn = vui.FocusBind(closeBtn, &p.focus, focusClose(panel))
			if closeBtn.Clicked() {
				p.closePanel(panel)
			}
		})
		p.panelBody(panel, title)
	})
}

// panelBody is the focusable body of a block. The mock business data lives in
// p.data, outside the layout tree; hiding the block only removes this view, so
// the count shown here survives close and reopen.
func (p *Proto) panelBody(panel tiling.PanelID, title string) {
	th := &p.theme
	count := p.data.Get(panel).Count
	body := vui.Column().FillWidth().Grow(1).Pad(10).Gap(6).
		HitWith(vui.ID(), title+"内容", gfx.HitOptions{Role: gfx.RoleGroup}).
		Children(func() {
			vui.Text(fmt.Sprintf("业务数据：%d 条", count)).FontSize(13).Color(th.Foreground)
			writeBtn := vui.FocusBind(vui.Button("写入"+title+"数据"), &p.focus, focusWrite(panel))
			if writeBtn.Clicked() {
				p.data.Record(panel)
			}
			vui.Text("关闭不丢数据").FontSize(12).Color(th.MutedForeground)
		})
	body = vui.FocusBind(body, &p.focus, focusBody(panel))
	if body.Clicked() {
		p.activate(panel)
	}
}

// emptyState appears when every view is closed: an explanation and the three
// reopen buttons (label 重开消息 / 重开波形 / 重开终端).
func (p *Proto) emptyState(area tiling.Rect) {
	th := &p.theme
	vui.Column().Absolute().Left(float32(area.X)).Top(float32(area.Y)).
		Width(float32(area.W)).Height(float32(area.H)).
		Pad(32).Gap(12).Children(func() {
		vui.Text("当前没有打开的视图").FontSize(20).Bold().Color(th.Foreground)
		vui.Text("消息、波形与终端均已关闭；业务数据仍保留在会话运行时。").FontSize(13).Color(th.MutedForeground)
		vui.Row().Gap(8).Children(func() {
			for _, panel := range tiling.Panels() {
				panel := panel
				btn := vui.Button("重开" + panel.Title())
				btn = vui.FocusBind(btn, &p.focus, focusReopen(panel))
				if btn.Clicked() {
					p.reopen(panel)
				}
			}
		})
	})
}

// dividerView declares the draggable strip between the children of a visible
// split as a focusable separator control. It is positioned absolutely over the
// divider rectangle from the geometry; the layout itself is computed by the
// pure tiling package.
func (p *Proto) dividerView(d tiling.Divider) {
	ds := p.divider(d.NodeID, d.Axis)
	ctrl := vui.Control(dividerLabel(d.NodeID), &ds.handlers).
		Absolute().Left(float32(d.Rect.X)).Top(float32(d.Rect.Y)).
		Width(float32(d.Rect.W)).Height(float32(d.Rect.H)).
		Draw(p.paintDivider)
	ctrl = vui.FocusBind(ctrl, &p.focus, focusDivider(d.NodeID))
}

// dividerLabel is the accessible name of a divider. The default tree's two
// splits get names describing what they separate; any other split ID from a
// persisted tree still gets a stable unique name.
func dividerLabel(id string) string {
	switch id {
	case "root":
		return "调整消息与右侧分区的大小"
	case "right":
		return "调整波形与终端的大小"
	default:
		return "调整分区大小 " + id
	}
}

// divider returns the retained state for split id, creating its handlers and
// mouse cursor once. Handlers are kept in the model, not in the paint.
func (p *Proto) divider(id string, axis tiling.Axis) *dividerState {
	ds := p.dividers[id]
	if ds != nil {
		return ds
	}
	ds = &dividerState{id: id, axis: axis}
	cursor := gfx.PointerCursorResizeHorizontal
	if axis == tiling.AxisVertical {
		cursor = gfx.PointerCursorResizeVertical
	}
	ds.handlers = vui.Handlers{
		Role:    gfx.RoleSeparator,
		Cursor:  cursor,
		Pointer: p.dividerPointer(ds),
		Key:     p.dividerKey(ds),
	}
	p.dividers[id] = ds
	return ds
}

func dividerCoord(ev gfx.PointerEvent, axis tiling.Axis) float64 {
	if axis == tiling.AxisHorizontal {
		return float64(ev.X)
	}
	return float64(ev.Y)
}

// dividerPointer drags the split's ratio. The press records where it started,
// moves map the pointer delta from there onto the split container's span, and
// the release commits the preference to disk. Viva captures the pointer for
// the duration of the press, so drags keep working outside the 8px strip.
func (p *Proto) dividerPointer(ds *dividerState) func(gfx.PointerEvent) gfx.EventResult {
	return func(ev gfx.PointerEvent) gfx.EventResult {
		switch ev.Kind {
		case gfx.PointerDown:
			if ev.Button != gfx.PointerButtonPrimary {
				return gfx.EventResult{}
			}
			ratio, ok := p.layout.SplitRatio(ds.id)
			if !ok {
				return gfx.EventResult{}
			}
			p.drag = &dragState{
				splitID:    ds.id,
				startRatio: ratio,
				startCoord: dividerCoord(ev, ds.axis),
			}
			return gfx.EventResult{Handled: true}
		case gfx.PointerMove:
			if p.drag == nil || p.drag.splitID != ds.id || !ev.Captured {
				return gfx.EventResult{}
			}
			span := p.spans[ds.id]
			delta := dividerCoord(ev, ds.axis) - p.drag.startCoord
			ratio := p.layout.DragRatio(ds.id, p.drag.startRatio, delta, span, tiling.DividerThickness)
			if p.layout.SetRatio(ds.id, ratio) {
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{Handled: true}
		case gfx.PointerUp:
			if p.drag != nil && p.drag.splitID == ds.id {
				p.drag = nil
				p.save()
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		return gfx.EventResult{}
	}
}

// dividerKey moves a focused divider with the arrow keys (16px per press) and
// jumps to the minimum or maximum with Home/End, using the same clamp as drag.
// The key event is consumed so the page does not also scroll or move focus.
func (p *Proto) dividerKey(ds *dividerState) func(gfx.KeyEvent) gfx.EventResult {
	return func(ev gfx.KeyEvent) gfx.EventResult {
		if ev.Release {
			return gfx.EventResult{}
		}
		var delta float64
		switch ev.Key {
		case gfx.KeyLeft, gfx.KeyUp:
			delta = -keyStep
		case gfx.KeyRight, gfx.KeyDown:
			delta = keyStep
		case gfx.KeyHome:
			delta = -1e9
		case gfx.KeyEnd:
			delta = 1e9
		default:
			return gfx.EventResult{}
		}
		ratio, ok := p.layout.SplitRatio(ds.id)
		if !ok {
			return gfx.EventResult{}
		}
		span := p.spans[ds.id]
		next := p.layout.DragRatio(ds.id, ratio, delta, span, tiling.DividerThickness)
		if p.layout.SetRatio(ds.id, next) {
			p.save()
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{Handled: true}
	}
}

// paintDivider draws the grab strip: a faint line in the theme border colour,
// thicker and in the primary colour while hovered, pressed or keyboard
// focused. It paints inside the divider rectangle only, so it never overlaps
// panel content.
func (p *Proto) paintDivider(d *vui.DrawContext) {
	th := d.Theme
	accent := d.State.Hovered || d.State.Pressed || d.State.Focused
	line := th.Border
	width := float32(1)
	if accent {
		line = th.Primary
		width = 3
	}
	if d.State.Pressed {
		line = th.Primary
		width = 4
	}
	d.Canvas.Fill(d.Rect, th.Background)
	if d.Rect.Width >= d.Rect.Height {
		y := d.Rect.Y + (d.Rect.Height-width)/2
		d.Canvas.Fill(gfx.Rect{X: d.Rect.X, Y: y, Width: d.Rect.Width, Height: width}, line)
	} else {
		x := d.Rect.X + (d.Rect.Width-width)/2
		d.Canvas.Fill(gfx.Rect{X: x, Y: d.Rect.Y, Width: width, Height: d.Rect.Height}, line)
	}
}

// modal declares the focus-trapping modal used to verify focus return. Viva's
// Modal takes the keyboard when it opens (the footer button "关闭弹窗") and
// gives it back to the opener ("关于平铺") when Escape, the backdrop or the
// button closes it.
func (p *Proto) modal() {
	th := &p.theme
	vui.Modal(&p.modalOpen, "关于平铺容器", vui.ModalSpec{Width: 520}, func() {
		vui.Column().Gap(8).Children(func() {
			vui.Text("平铺容器原型 · 递归二分、分割线、关闭与重开").FontSize(14).Color(th.Foreground)
			vui.Text("拖动分割线调整比例；关闭只隐藏视图，不销毁数据。").FontSize(13).Color(th.MutedForeground)
			vui.Text("布局树与关闭状态在应用重启后恢复。").FontSize(13).Color(th.MutedForeground)
		})
	}, func() {
		if vui.Button("关闭弹窗").Clicked() {
			p.modalOpen = false
		}
	})
}

// ---- state transitions -------------------------------------------------

// requestFocus asks Viva to move keyboard focus to target on the paint after
// this one. See pendingFocus for why one paint of delay is needed whenever the
// same action changes which panels or toolbar buttons are declared.
func (p *Proto) requestFocus(target focusTarget) {
	p.focus = ""
	p.pendingFocus = target
	vui.After(func() {})
}

func (p *Proto) activate(panel tiling.PanelID) {
	if p.layout.SetActive(panel) {
		p.save()
	}
}

// closePanel hides a view without touching p.data. Keyboard focus moves to
// the next active block's body, or to the first reopen button when the last
// view closes and the empty state appears.
func (p *Proto) closePanel(panel tiling.PanelID) {
	if p.drag != nil && p.drag.splitID != "" {
		// Closing mid-drag cannot happen through the UI, but never leave a
		// stale drag behind if it does.
		p.drag = nil
	}
	if !p.layout.Close(panel) {
		return
	}
	p.save()
	if active := p.layout.Active(); active != "" {
		p.requestFocus(focusBody(active))
	} else {
		p.requestFocus(focusReopen(tiling.Messages))
	}
}

// reopen shows a hidden view at its retained slot, makes it active and moves
// focus to its body so the keyboard follows the reopened block.
func (p *Proto) reopen(panel tiling.PanelID) {
	if !p.layout.Reopen(panel) {
		return
	}
	p.save()
	p.requestFocus(focusBody(panel))
}

// resetLayout restores the default tree (all views, default ratios, messages
// active) and asks for focus on the messages body.
func (p *Proto) resetLayout() {
	p.drag = nil
	p.layout.Reset()
	p.save()
	p.requestFocus(focusBody(tiling.Messages))
}
