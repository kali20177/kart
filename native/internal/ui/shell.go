// Package ui holds the KART Viva pages and the adapter from KART's theme tokens
// to Viva's gfx.Theme. This is the M0 shell: a native window with a text field,
// a send control, theme switching and interface-font switching, built to prove
// the Viva foundations before any product feature is written on top.
package ui

import (
	"fmt"
	"strings"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	vui "github.com/vivaui/viva/ui"

	"github.com/kali20177/kart/native/internal/theme"
)

// maxEchoRunes bounds the echoed last message so a long draft cannot make the
// status line overflow the window.
const maxEchoRunes = 32

// shellFocus names the fields bound to keyboard focus so the shell can tell
// when the keyboard leaves 输入消息 for 备注.
type shellFocus uint8

const (
	focusNone shellFocus = iota
	focusMessage
	focusNote
)

// Shell is the M0 window model. Every field except the font cache is read and
// written on the window thread only, as Viva requires of page state.
type Shell struct {
	// Message is the draft bound to the "输入消息" field; Note is the second
	// field used to check that an input-method composition never leaks across
	// a focus change. Both mirror the fields' visible text on every paint,
	// including an input method's marked preedit. Sent/LastSent report the
	// "发送" control's effect.
	Message  string
	Note     string
	Sent     int
	LastSent string

	// The editors behind the fields. ui.Field hides its editor, and the shell
	// needs it to tell a confirmed draft from an input method's unconfirmed
	// composition: only committed text is ever sent.
	messageField  vui.Field
	messageEditor *text.Editor
	noteField     vui.Field
	noteEditor    *text.Editor
	focus         shellFocus

	themeDef theme.Definition
	theme    gfx.Theme

	fonts       []string // "" (system default) first; filled on the first switch
	fontsReady  bool
	fontIndex   int
	fontFailed  bool
	fontApplied string
}

// NewShell returns the shell in its initial state: first theme, system font,
// empty fields.
func NewShell() *Shell {
	shell := &Shell{}
	shell.messageEditor = text.NewEditor("")
	shell.messageField.Bind(shell.messageEditor)
	shell.noteEditor = text.NewEditor("")
	shell.noteField.Bind(shell.noteEditor)
	shell.setTheme(theme.All()[0])
	return shell
}

// Theme returns the pointer handed to ui.PageConfig.Theme. The shell mutates
// the value in place on a switch, so the page paints with the new tokens on
// the next frame.
func (shell *Shell) Theme() *gfx.Theme { return &shell.theme }

// ThemeID is the stable ID of the theme currently applied.
func (shell *Shell) ThemeID() string { return shell.themeDef.ID }

// ThemeName is the display name of the theme currently applied.
func (shell *Shell) ThemeName() string { return shell.themeDef.Name }

// FontFamily is the interface font family the shell has applied; "" means the
// platform's own interface font.
func (shell *Shell) FontFamily() string { return shell.fontApplied }

// Page declares the window content. Viva calls it on every frame; the
// transient "Clicked" handlers below therefore register once per paint.
func (shell *Shell) Page() {
	// The editor owns the visible draft (preedit included); publish it before
	// anything reads Message or Note in this paint.
	shell.Message = shell.messageField.Text()
	shell.Note = shell.noteField.Text()

	vui.Column().Fill().Pad(24).Gap(12).Children(func() {
		vui.Text("KART").FontSize(28).Bold()
		vui.Text("Viva 原生外壳验证 · M0").FontSize(13)

		vui.Row().Gap(8).Children(func() {
			if vui.Button("切换主题").Clicked() {
				shell.setTheme(theme.Next(shell.themeDef.ID))
			}
			if vui.Button("切换字体").Clicked() {
				shell.cycleFont()
			}
		})
		vui.Text("主题：" + shell.themeDef.Name)
		vui.Text("字体：" + shell.fontLabel())

		vui.FocusBind(vui.TextField(&shell.messageField, "输入消息", "输入中文或日文，例如：你好 / こんにちは").Width(440), &shell.focus, focusMessage)
		vui.Row().Gap(12).Children(func() {
			if vui.Button("发送").Clicked() {
				shell.send()
			}
			vui.Text(shell.statusText())
		})
		vui.FocusBind(vui.TextField(&shell.noteField, "备注", "用于焦点切换验证").Width(440), &shell.focus, focusNote)

		vui.Text("中文 · 日本語 · 한국어 · AaBbCc 0123456789").FontSize(13)

		// A composition belongs to the field that owns the keyboard. Moving
		// the keyboard from 输入消息 to the other text field commits the
		// visible preedit as ordinary text, as a native focus change does,
		// and ends the composition. Moving to 发送 deliberately does not:
		// send() refuses that click and leaves the composition active.
		if vui.FocusedValue(&shell.focus) == focusNote {
			shell.commitMessageComposition()
		}
	})
}

// commitMessageComposition turns the visible preedit into ordinary text and
// ends the composition, keeping what the user sees in the field.
func (shell *Shell) commitMessageComposition() {
	if _, composing := shell.messageEditor.Composition(); composing {
		shell.messageEditor.Unmark()
		shell.Message = shell.messageField.Text()
	}
}

// MessageComposing reports whether an input method currently has an
// unconfirmed composition in the 输入消息 field. A draft is only sent while
// this is false.
func (shell *Shell) MessageComposing() bool {
	_, composing := shell.messageEditor.Composition()
	return composing
}

// CancelComposition drops any unconfirmed input-method composition in either
// field without keeping its raw preedit as text. The window uses it when it
// loses the keyboard or activation, so a stale composition cannot be drawn
// again or confirmed together with the next input. It reports whether there
// was a composition to drop.
func (shell *Shell) CancelComposition() bool {
	message := shell.messageEditor.CancelComposition()
	note := shell.noteEditor.CancelComposition()
	if message || note {
		shell.Message = shell.messageField.Text()
		shell.Note = shell.noteField.Text()
	}
	return message || note
}

func (shell *Shell) setTheme(def theme.Definition) {
	shell.themeDef = def
	shell.theme = VivaTheme(def)
}

func (shell *Shell) send() {
	// A marked preedit is not confirmed text. Refuse the send and leave the
	// composition in place for the user to confirm or cancel, instead of
	// committing raw pinyin into the draft and sending it.
	if shell.MessageComposing() {
		return
	}
	draft := shell.messageEditor.CommittedString()
	if strings.TrimSpace(draft) == "" {
		return
	}
	shell.Sent++
	shell.LastSent = draft
}

func (shell *Shell) statusText() string {
	if shell.Sent == 0 {
		return "已发送 0 次"
	}
	echo := shell.LastSent
	if runes := []rune(echo); len(runes) > maxEchoRunes {
		echo = string(runes[:maxEchoRunes]) + "…"
	}
	return fmt.Sprintf("已发送 %d 次：%s", shell.Sent, echo)
}

// preferredFonts is the short list tried first when cycling interface fonts.
// A family is only offered when the platform reports it installed; the
// fallback takes the first few reported families.
var preferredFonts = []string{
	"PingFang SC", "Songti SC", "Hiragino Sans GB", "Kaiti SC",
	"Helvetica Neue", "Arial",
}

// ensureFonts fills the font cycle once, on the first "切换字体" click, so
// startup never pays for enumerating every installed family.
func (shell *Shell) ensureFonts() {
	if shell.fontsReady {
		return
	}
	shell.fontsReady = true
	shell.fonts = []string{""}
	installed := vivaapp.FontFamilies()
	if len(installed) == 0 {
		return
	}
	present := make(map[string]bool, len(installed))
	for _, family := range installed {
		present[family] = true
	}
	for _, family := range preferredFonts {
		if present[family] {
			shell.fonts = append(shell.fonts, family)
		}
	}
	if len(shell.fonts) > 1 {
		return
	}
	for _, family := range installed {
		if family != "" {
			shell.fonts = append(shell.fonts, family)
		}
		if len(shell.fonts) >= 4 {
			break
		}
	}
}

// FontChoices is the cycle of interface font families: "" (system default)
// followed by installed families. It triggers the one-time enumeration.
func (shell *Shell) FontChoices() []string {
	shell.ensureFonts()
	return append([]string(nil), shell.fonts...)
}

func (shell *Shell) cycleFont() {
	shell.ensureFonts()
	if len(shell.fonts) < 2 {
		shell.fontFailed = true
		return
	}
	index := (shell.fontIndex + 1) % len(shell.fonts)
	family := shell.fonts[index]
	if !vivaapp.SetInterfaceFontFamily(family) {
		// The platform cannot follow an interface family (unsupported
		// target): restore the system font and say so instead of pretending.
		shell.fontIndex = 0
		shell.fontApplied = ""
		shell.fontFailed = true
		vivaapp.SetInterfaceFontFamily("")
		return
	}
	shell.fontIndex = index
	shell.fontApplied = family
	shell.fontFailed = false
}

func (shell *Shell) fontLabel() string {
	if shell.fontFailed {
		return "系统默认（此平台不支持切换字体）"
	}
	if shell.fontApplied == "" {
		return "系统默认"
	}
	return shell.fontApplied
}

// Close restores the process-global interface font to the platform default.
// Viva's interface font belongs to the process, not to a window; callers
// (tests, embedded runners) use Close so a choice does not outlive the shell.
func (shell *Shell) Close() {
	if shell.fontApplied != "" {
		vivaapp.SetInterfaceFontFamily("")
		shell.fontApplied = ""
	}
}
