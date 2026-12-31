// Package proto is the M0 terminal prototype page: a KART Viva window running a
// real shell in a PTY (go-pty), a cvt terminal kernel and the self-drawn Canvas
// grid renderer, plus toolbar actions for copy/paste and scroll-to-bottom.
// It is deliberately separate from cmd/kart (ticket 01) so the prototype can be
// built, driven headlessly and screenshot without changing the shell.
package proto

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"unicode/utf8"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	vui "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"github.com/kali20177/kart/native/internal/terminal"
	"github.com/kali20177/kart/native/internal/theme"
	kartui "github.com/kali20177/kart/native/internal/ui"
)

// Window geometry shared by cmd/proto-terminal and the headless tests.
const (
	WindowTitle  = "KART 终端原型"
	WindowWidth  = 900
	WindowHeight = 640
	MinWidth     = 480
	MinHeight    = 320
)

// Options configures the prototype's PTY child. Empty fields use the platform
// shell ($SHELL or /bin/sh on Unix, powershell.exe on Windows).
type Options struct {
	Shell string
	Args  []string
	Env   []string
	Dir   string
}

// OptionsFromEnv reads the prototype-only environment overrides used by the
// vivahead scripts: KART_PROTO_SHELL (executable) and KART_PROTO_ARGS
// (space-separated arguments). Everything else uses the default shell.
func OptionsFromEnv() Options {
	var opts Options
	if shell := os.Getenv("KART_PROTO_SHELL"); shell != "" {
		opts.Shell = shell
	}
	if args := strings.TrimSpace(os.Getenv("KART_PROTO_ARGS")); args != "" {
		opts.Args = strings.Fields(args)
	}
	return opts
}

// Model is the prototype window state. All Viva page fields are touched on the
// window thread; the terminal session synchronizes its PTY reader separately
// and wakes the window through invalidator.
type Model struct {
	session     *terminal.Session
	view        *kartui.TerminalView
	themeDef    theme.Definition
	theme       gfx.Theme
	invalidator vivaapp.Invalidator

	action    string
	closeOnce sync.Once
	closeErr  error
}

// New starts the PTY shell and returns the prototype model. Close releases the
// child process and terminal; Config.OnClosed does so when the window closes.
func New(opts Options) (*Model, error) {
	def := theme.All()[0]
	m := &Model{
		themeDef: def,
		theme:    kartui.VivaTheme(def),
		action:   "就绪",
	}
	style := kartui.TerminalStyleFor(def)
	session, err := terminal.StartSession(terminal.SessionOptions{
		Palette:  style.Palette,
		OnUpdate: m.invalidator.Invalidate,
		Shell:    opts.Shell,
		Args:     opts.Args,
		Env:      opts.Env,
		Dir:      opts.Dir,
	})
	if err != nil {
		return nil, err
	}
	m.session = session
	m.view = kartui.NewTerminalView(session, style)
	m.view.SetActionReporter(func(msg string) {
		m.action = msg
	})
	return m, nil
}

// NewConfig builds the Viva configuration for the prototype. cmd/proto-terminal
// and the headless tests share it.
func NewConfig(m *Model) vivaapp.Config {
	page := vui.NewPage(vui.PageConfig{
		View:        m.Page,
		Theme:       &m.theme,
		Invalidator: &m.invalidator,
	})
	config := desktop.Configure(page, vivaapp.Config{
		Title:     WindowTitle,
		Width:     WindowWidth,
		Height:    WindowHeight,
		MinWidth:  MinWidth,
		MinHeight: MinHeight,
	})
	config.Invalidator = &m.invalidator
	config.OnClosed = func() { _ = m.Close() }
	// An input-method composition is unconfirmed text. When the window loses
	// the keyboard or stops being active, drop it instead of letting it
	// survive until the next confirmation. Clearing the terminal's text state
	// also makes the repaint below resend the native editor state without
	// keeping the composition, which discards the input method's marked text.
	dropComposition := func() gfx.EventResult {
		if m.view.CancelComposition() {
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{}
	}
	config.OnFocusLost = dropComposition
	config.OnDeactivate = dropComposition
	return config
}

// View returns the terminal control (tests inspect geometry and preedit).
func (m *Model) View() *kartui.TerminalView { return m.view }

// Session returns the terminal session.
func (m *Model) Session() *terminal.Session { return m.session }

// Action returns the last toolbar/clipboard status line.
func (m *Model) Action() string { return m.action }

// Close stops the PTY child and terminal kernel. It is idempotent.
func (m *Model) Close() error {
	m.closeOnce.Do(func() {
		if m.session != nil {
			m.closeErr = m.session.Close()
		}
	})
	return m.closeErr
}

// Page declares the prototype UI: a status line (mode, size, title, scroll and
// selection), a row of copy/paste/scroll actions, and the focusable terminal.
func (m *Model) Page() {
	t := &m.theme
	vui.Column().Fill().Background(t.Background).Pad(8).Gap(6).Children(func() {
		vui.Row().Gap(10).Children(func() {
			vui.Text("KART 终端原型").FontSize(15).Bold()
			vui.Text(m.statusText()).FontSize(12).Color(t.MutedForeground)
		})
		vui.Row().Gap(8).Children(func() {
			if vui.Button("复制选中").Clicked() {
				m.copySelection()
			}
			if vui.Button("复制全部").Clicked() {
				m.copyAll()
			}
			if vui.Button("粘贴").Clicked() {
				m.paste()
			}
			if vui.Button("回到底部").Clicked() {
				m.session.ScrollToBottom()
				m.action = "已回到底部"
			}
			vui.Text(m.action).FontSize(12).Color(t.MutedForeground)
		})
		vui.Control("终端", m.view.Handlers()).Grow(1).FillWidth().Draw(m.view.Draw).AutoFocus()
	})
}

func (m *Model) statusText() string {
	snap := m.session.Snapshot()
	mode := "主屏"
	if snap.AltScreen {
		mode = "alt-screen"
	}
	title := snap.Title
	if title == "" {
		title = "—"
	}
	status := fmt.Sprintf("%s · %d×%d · 标题：%s", mode, snap.Cols, snap.Rows, truncateRunes(title, 32))
	if snap.ScrollOffset > 0 {
		status += fmt.Sprintf(" · 回滚 %d/%d", snap.ScrollOffset, snap.ScrollbackLen)
	}
	if sel := m.session.SelectionText(); sel != "" {
		status += fmt.Sprintf(" · 选中 %d 字符", utf8.RuneCountInString(sel))
	}
	return status
}

func truncateRunes(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit]) + "…"
}

func (m *Model) copySelection() {
	text := m.session.SelectionText()
	if text == "" {
		m.action = "未选中文本"
		return
	}
	if err := vivaapp.SetClipboardText(text); err != nil {
		m.action = "复制失败：" + err.Error()
		return
	}
	m.action = fmt.Sprintf("已复制选中 %d 字符", utf8.RuneCountInString(text))
}

func (m *Model) copyAll() {
	text := m.session.AllText()
	if err := vivaapp.SetClipboardText(text); err != nil {
		m.action = "复制失败：" + err.Error()
		return
	}
	m.action = fmt.Sprintf("已复制全部 %d 字符", utf8.RuneCountInString(text))
}

func (m *Model) paste() {
	text, err := vivaapp.ClipboardText()
	if err != nil {
		m.action = "粘贴失败：" + err.Error()
		return
	}
	if text == "" {
		m.action = "剪贴板为空"
		return
	}
	m.session.Paste(text)
	m.action = fmt.Sprintf("已粘贴 %d 字符", utf8.RuneCountInString(text))
}
