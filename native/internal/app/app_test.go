package app_test

import (
	"testing"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	kartapp "github.com/kali20177/kart/native/internal/app"
	kartui "github.com/kali20177/kart/native/internal/ui"
)

// openShell loads the real page through the Viva headless driver. The window
// configuration is the same one cmd/kart hands to app.RunCanvas.
func openShell(t *testing.T) (*kartui.Shell, *headless.Session) {
	t.Helper()
	shell := kartui.NewShell()
	session, err := headless.Open(kartapp.NewConfig(shell), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		session.Close()
		shell.Close()
		// The interface font is process-global in Viva; never leak a test's
		// choice into the next test or into a later run in the same binary.
		vivaapp.SetInterfaceFontFamily("")
	})
	return shell, session
}

func TestShellShowsAccessibleInputAndControl(t *testing.T) {
	_, session := openShell(t)

	if !session.HasText("KART") {
		t.Fatal("heading KART was not painted")
	}
	if !session.HasText("主题：Glass Industrial 暗色") {
		t.Fatalf("initial theme name was not painted; texts=%v", session.Texts())
	}

	field, ok := session.AccessByRole(gfx.RoleTextField, "输入消息")
	if !ok {
		t.Fatalf("text field 输入消息 not in accessibility tree: %+v", session.Access())
	}
	if !field.Focusable {
		t.Fatalf("text field 输入消息 is not focusable: %+v", field)
	}

	button, ok := session.AccessByRole(gfx.RoleButton, "发送")
	if !ok {
		t.Fatalf("button 发送 not in accessibility tree: %+v", session.Access())
	}
	if !button.Focusable {
		t.Fatalf("button 发送 is not focusable: %+v", button)
	}

	if err := session.CheckStrict(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems on the initial frame: %+v", problems)
	}
}

func TestTypingAndSendingUpdatesAccessibleStateAndTexts(t *testing.T) {
	shell, session := openShell(t)

	if !session.HasText("已发送 0 次") {
		t.Fatalf("initial send status not painted; texts=%v", session.Texts())
	}
	// Sending with an empty draft is a no-op and never invents an entry.
	if err := session.ClickLabel("发送"); err != nil {
		t.Fatal(err)
	}
	if shell.Sent != 0 || !session.HasText("已发送 0 次") {
		t.Fatalf("empty send changed state: sent=%d texts=%v", shell.Sent, session.Texts())
	}

	if err := session.ClickLabel("输入消息"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("你好，KART"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "你好，KART" {
		t.Fatalf("Message = %q after typing", shell.Message)
	}
	node, ok := session.AccessByRole(gfx.RoleTextField, "输入消息")
	if !ok {
		t.Fatal("field 输入消息 missing from accessibility tree after typing")
	}
	if node.Value != "你好，KART" || !node.Focused {
		t.Fatalf("accessibility node after typing = %+v; want value 你好，KART and focused", node)
	}

	if err := session.ClickLabel("发送"); err != nil {
		t.Fatal(err)
	}
	if shell.Sent != 1 || shell.LastSent != "你好，KART" {
		t.Fatalf("send state: sent=%d last=%q", shell.Sent, shell.LastSent)
	}
	if !session.HasText("已发送 1 次：你好，KART") {
		t.Fatalf("send status not repainted; texts=%v", session.Texts())
	}

	// The second field is independently editable and has its own accessible name.
	if err := session.ClickLabel("备注"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("备注内容"); err != nil {
		t.Fatal(err)
	}
	if shell.Note != "备注内容" || shell.Message != "你好，KART" {
		t.Fatalf("note=%q message=%q after editing the second field", shell.Note, shell.Message)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems after typing: %+v", problems)
	}
}

func TestThemeButtonCyclesThroughAllFiveBuiltInThemes(t *testing.T) {
	shell, session := openShell(t)
	want := []string{
		"Glass Industrial 暗色", "Glass Industrial 亮色", "Mondrian 构成",
		"OLED HUD", "Retro Console 像素",
	}
	if shell.ThemeID() != "glass-industrial-dark" {
		t.Fatalf("initial ThemeID = %q", shell.ThemeID())
	}
	for step := 1; step <= len(want); step++ {
		if err := session.ClickLabel("切换主题"); err != nil {
			t.Fatal(err)
		}
		if err := session.Frame(); err != nil {
			t.Fatal(err)
		}
		expected := want[step%len(want)]
		if !session.HasText("主题：" + expected) {
			t.Fatalf("step %d: theme label %q not painted; texts=%v", step, expected, session.Texts())
		}
		if got := shell.ThemeName(); got != expected {
			t.Fatalf("step %d: ThemeName = %q, want %q", step, got, expected)
		}
	}
	if shell.ThemeID() != "glass-industrial-dark" {
		t.Fatalf("theme cycle did not wrap: %q", shell.ThemeID())
	}
}

func TestFontButtonAppliesEveryOfferedFamilyAndRestoresDefault(t *testing.T) {
	shell, session := openShell(t)
	choices := shell.FontChoices()
	if len(choices) < 2 {
		t.Skip("this platform reports no switchable interface fonts")
	}
	if choices[0] != "" {
		t.Fatalf("font cycle must start with the system default, got %q", choices[0])
	}
	if !session.HasText("字体：系统默认") {
		t.Fatalf("initial font label not painted; texts=%v", session.Texts())
	}
	for step := 1; step <= len(choices); step++ {
		if err := session.ClickLabel("切换字体"); err != nil {
			t.Fatal(err)
		}
		if err := session.Frame(); err != nil {
			t.Fatal(err)
		}
		family := choices[step%len(choices)]
		if got := shell.FontFamily(); got != family {
			t.Fatalf("step %d: FontFamily = %q, want %q", step, got, family)
		}
		label := "字体：系统默认"
		if family != "" {
			label = "字体：" + family
		}
		if !session.HasText(label) {
			t.Fatalf("step %d: font label %q not painted; texts=%v", step, label, session.Texts())
		}
	}
	if shell.FontFamily() != "" {
		t.Fatalf("font cycle did not return to the system default: %q", shell.FontFamily())
	}
}

func TestImeChineseCompositionCommitReplacesPreedit(t *testing.T) {
	shell, session := openShell(t)
	if err := session.ClickLabel("输入消息"); err != nil {
		t.Fatal(err)
	}
	// The input method marks "ni hao" while the user picks a candidate. The
	// marked preedit is the field's visible text and is exposed to the
	// accessibility tree, but nothing has been sent yet.
	if err := session.Compose("ni hao"); err != nil {
		t.Fatal(err)
	}
	node, ok := session.AccessByRole(gfx.RoleTextField, "输入消息")
	if !ok || node.Value != "ni hao" || !node.Focused {
		t.Fatalf("field during composition = %+v, ok=%v; want value \"ni hao\" and focused", node, ok)
	}
	if shell.Message != "ni hao" {
		t.Fatalf("Message during composition = %q, want the visible preedit", shell.Message)
	}
	if !session.HasText("已发送 0 次") {
		t.Fatalf("composition alone changed the send status; texts=%v", session.Texts())
	}

	// Committing the candidate replaces the marked preedit with the chosen text.
	if err := session.Type("你好"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "你好" {
		t.Fatalf("Message after commit = %q, want 你好", shell.Message)
	}
	node, ok = session.AccessByRole(gfx.RoleTextField, "输入消息")
	if !ok || node.Value != "你好" {
		t.Fatalf("accessibility value after commit = %+v, ok=%v", node, ok)
	}
	if shell.Sent != 0 {
		t.Fatalf("committing text sent a message: sent=%d", shell.Sent)
	}

	if err := session.ClickLabel("发送"); err != nil {
		t.Fatal(err)
	}
	if shell.Sent != 1 || shell.LastSent != "你好" {
		t.Fatalf("send after commit: sent=%d last=%q", shell.Sent, shell.LastSent)
	}
	if !session.HasText("已发送 1 次：你好") {
		t.Fatalf("send status after IME commit not painted; texts=%v", session.Texts())
	}
}

func TestImeJapaneseCompositionCommitWithEnterAndType(t *testing.T) {
	shell, session := openShell(t)
	if err := session.ClickLabel("输入消息"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("前"); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("にほん"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前にほん" {
		t.Fatalf("Message while composing Japanese = %q", shell.Message)
	}
	// Enter belongs to the input method while composing: it commits the
	// candidate and must not activate anything or insert a newline.
	if err := session.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前にほん" || shell.Sent != 0 {
		t.Fatalf("after Enter commit: message=%q sent=%d", shell.Message, shell.Sent)
	}
	if !session.HasText("已发送 0 次") {
		t.Fatalf("Enter commit sent a message; texts=%v", session.Texts())
	}

	// The native commit path: a candidate replaces the marked composition.
	if err := session.Compose("にほんご"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("日本語"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前にほん日本語" {
		t.Fatalf("Message after Japanese candidate = %q, want 前にほん日本語", shell.Message)
	}
	node, ok := session.AccessByRole(gfx.RoleTextField, "输入消息")
	if !ok || node.Value != "前にほん日本語" {
		t.Fatalf("accessibility value after Japanese commit = %+v, ok=%v", node, ok)
	}
	if shell.Sent != 0 {
		t.Fatalf("Japanese composition commit sent a message: sent=%d", shell.Sent)
	}
}

func TestImeDeletingTheCompositionLeavesTheDraftUntouched(t *testing.T) {
	shell, session := openShell(t)
	if err := session.ClickLabel("输入消息"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("前"); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("ni"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前ni" {
		t.Fatalf("Message while composing = %q", shell.Message)
	}

	// Headless backspace deletes the whole marked composition (the cancel-
	// equivalent reachable without a real input method); the committed draft
	// before it stays, and nothing is sent.
	if err := session.Keys("backspace"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前" {
		t.Fatalf("Message after deleting the composition = %q, want 前", shell.Message)
	}
	if shell.Sent != 0 || !session.HasText("已发送 0 次") {
		t.Fatalf("deleting the composition sent something: sent=%d texts=%v", shell.Sent, session.Texts())
	}
	if err := session.Type("後"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前後" {
		t.Fatalf("Message after continuing to type = %q, want 前後", shell.Message)
	}
}

func TestImeComposeEmptyEndsCompositionAndKeepsTheText(t *testing.T) {
	shell, session := openShell(t)
	if err := session.ClickLabel("输入消息"); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("abc"); err != nil {
		t.Fatal(err)
	}
	// vivahead/headless cannot send an input method's cancel event to Viva's
	// own TextField: ending a composition with an empty compose (TextUnmark)
	// keeps the visible preedit as ordinary text. Recorded as a limitation in
	// docs/m0/ticket-01-viva-shell.md.
	if err := session.Compose(""); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "abc" || shell.Sent != 0 {
		t.Fatalf("after ending composition: message=%q sent=%d", shell.Message, shell.Sent)
	}
	if err := session.Type("A"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "abcA" {
		t.Fatalf("composition was still marked after compose empty: %q", shell.Message)
	}
}

func TestImeEscapeIsNotAnImeCancelThroughTheHeadlessDriver(t *testing.T) {
	shell, session := openShell(t)
	if err := session.ClickLabel("输入消息"); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("xyz"); err != nil {
		t.Fatal(err)
	}
	// A real macOS input method owns Escape while composing. The headless
	// driver has no input context and delivers Escape to the page, which does
	// not cancel Viva's own TextField composition; the next commit therefore
	// still replaces the marked text. Real IME cancel is uncertified.
	if err := session.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "xyz" {
		t.Fatalf("Message after headless Escape = %q, want the composition kept", shell.Message)
	}
	if err := session.Type("A"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "A" {
		t.Fatalf("Message after committing over the composition = %q, want A (composition still marked)", shell.Message)
	}
}

func TestImeFocusSwitchCommitsToSourceFieldAndNeverLeaks(t *testing.T) {
	shell, session := openShell(t)
	if err := session.ClickLabel("输入消息"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("前"); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("ni"); err != nil {
		t.Fatal(err)
	}

	// Clicking the other field while composing hands the composition off:
	// the visible preedit stays in the source field (documents keep visible
	// text), the target field receives none of it, and no send happens.
	if err := session.ClickLabel("备注"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前ni" || shell.Note != "" || shell.Sent != 0 {
		t.Fatalf("after focus switch: message=%q note=%q sent=%d", shell.Message, shell.Note, shell.Sent)
	}
	message, ok := session.AccessByRole(gfx.RoleTextField, "输入消息")
	if !ok || message.Value != "前ni" || message.Focused {
		t.Fatalf("source field after focus switch = %+v, ok=%v", message, ok)
	}
	note, ok := session.AccessByRole(gfx.RoleTextField, "备注")
	if !ok || note.Value != "" || !note.Focused {
		t.Fatalf("target field after focus switch = %+v, ok=%v", note, ok)
	}
	if !session.HasText("已发送 0 次") {
		t.Fatalf("focus switch sent a message; texts=%v", session.Texts())
	}

	if err := session.Type("あと"); err != nil {
		t.Fatal(err)
	}
	if shell.Note != "あと" || shell.Message != "前ni" {
		t.Fatalf("after typing in the target field: note=%q message=%q", shell.Note, shell.Message)
	}
	if err := session.ClickLabel("发送"); err != nil {
		t.Fatal(err)
	}
	if shell.Sent != 1 || shell.LastSent != "前ni" {
		t.Fatalf("send after focus switch: sent=%d last=%q", shell.Sent, shell.LastSent)
	}
	if !session.HasText("已发送 1 次：前ni") {
		t.Fatalf("send status after focus-switch test not painted; texts=%v", session.Texts())
	}
}

func TestImeTabDuringCompositionMovesFocusWithoutSending(t *testing.T) {
	shell, session := openShell(t)
	if err := session.ClickLabel("输入消息"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("前"); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("ni"); err != nil {
		t.Fatal(err)
	}
	if err := session.Keys("tab"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前ni" || shell.Note != "" || shell.Sent != 0 {
		t.Fatalf("after Tab: message=%q note=%q sent=%d", shell.Message, shell.Note, shell.Sent)
	}
	message, ok := session.AccessByRole(gfx.RoleTextField, "输入消息")
	if !ok || message.Focused {
		t.Fatalf("Tab did not move focus away from 输入消息: %+v, ok=%v", message, ok)
	}
	if !session.HasText("已发送 0 次") {
		t.Fatalf("Tab during composition sent a message; texts=%v", session.Texts())
	}
	// Keyboard activation of the 发送 button (Enter on the focused button)
	// goes through the same guard as the click: an unconfirmed composition is
	// never sent, whichever way the send control is activated.
	if err := session.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if shell.Sent != 0 || shell.Message != "前ni" || !shell.MessageComposing() {
		t.Fatalf("Enter on 发送 during composition: sent=%d message=%q composing=%v", shell.Sent, shell.Message, shell.MessageComposing())
	}
	if !session.HasText("已发送 0 次") {
		t.Fatalf("Enter on 发送 during composition sent a message; texts=%v", session.Texts())
	}
}

func TestImeClickingSendWhileComposingNeverSendsRawPreedit(t *testing.T) {
	shell, session := openShell(t)
	if err := session.ClickLabel("输入消息"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("前"); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("ni"); err != nil {
		t.Fatal(err)
	}
	// The input method still owns "ni": the visible pinyin is not confirmed
	// text. A click (or keyboard activation) of 发送 must not send it and must
	// leave the composition in place instead of committing the raw pinyin.
	if err := session.ClickLabel("发送"); err != nil {
		t.Fatal(err)
	}
	if shell.Sent != 0 {
		t.Fatalf("clicking 发送 during composition sent %d message(s), last=%q; unconfirmed preedit must never be sent", shell.Sent, shell.LastSent)
	}
	if !session.HasText("已发送 0 次") {
		t.Fatalf("send status changed while composing; texts=%v", session.Texts())
	}
	if shell.Message != "前ni" || !shell.MessageComposing() {
		t.Fatalf("after ignored send click: message=%q composing=%v; want the composition kept", shell.Message, shell.MessageComposing())
	}

	// Returning keyboard focus to the field without clicking inside it keeps
	// the composition; confirming the candidate then replaces "ni" with 你好
	// and only the confirmed draft may be sent.
	field, ok := session.AccessByRole(gfx.RoleTextField, "输入消息")
	if !ok {
		t.Fatal("text field 输入消息 missing from accessibility tree")
	}
	if handled, err := session.PerformAccess(vivaapp.AccessRequest{Node: field.ID, Action: vivaapp.AccessFocus}); err != nil || !handled {
		t.Fatalf("focus 输入消息: handled=%v err=%v", handled, err)
	}
	if err := session.Type("你好"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前你好" || shell.MessageComposing() {
		t.Fatalf("after confirming the candidate: message=%q composing=%v", shell.Message, shell.MessageComposing())
	}
	if err := session.ClickLabel("发送"); err != nil {
		t.Fatal(err)
	}
	if shell.Sent != 1 || shell.LastSent != "前你好" {
		t.Fatalf("send after confirming the candidate: sent=%d last=%q", shell.Sent, shell.LastSent)
	}
	if !session.HasText("已发送 1 次：前你好") {
		t.Fatalf("send status after confirmed composition not painted; texts=%v", session.Texts())
	}
}

func TestImeWindowFocusLossCancelsUnconfirmedComposition(t *testing.T) {
	shell, session := openShell(t)
	if err := session.ClickLabel("输入消息"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("前"); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("ni"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前ni" || !shell.MessageComposing() {
		t.Fatalf("before focus loss: message=%q composing=%v", shell.Message, shell.MessageComposing())
	}
	// The window loses the keyboard (switching applications): the unconfirmed
	// pinyin is dropped, not kept as text, and committed text stays.
	if err := session.LoseFocus(); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前" || shell.MessageComposing() {
		t.Fatalf("after losing the keyboard: message=%q composing=%v; want only the committed 前", shell.Message, shell.MessageComposing())
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	// The next composition starts clean and commits only its own candidate.
	if err := session.Compose("hao"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前hao" {
		t.Fatalf("new composition after focus loss = %q, want 前hao", shell.Message)
	}
	if err := session.Type("好"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前好" || shell.MessageComposing() {
		t.Fatalf("after confirming the new candidate: message=%q composing=%v", shell.Message, shell.MessageComposing())
	}

	// Window deactivation is the app-switch path on macOS.
	if err := session.Compose("shi jie"); err != nil {
		t.Fatal(err)
	}
	if err := session.Driver().DeactivateWindow(); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前好" || shell.MessageComposing() {
		t.Fatalf("after window deactivation: message=%q composing=%v; want only the committed 前好", shell.Message, shell.MessageComposing())
	}
	if err := session.Driver().ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("ma"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前好ma" {
		t.Fatalf("composition after reactivation = %q, want 前好ma", shell.Message)
	}
	if err := session.Type("吗"); err != nil {
		t.Fatal(err)
	}
	if shell.Message != "前好吗" || shell.Sent != 0 {
		t.Fatalf("after reactivation commit: message=%q sent=%d", shell.Message, shell.Sent)
	}
}
