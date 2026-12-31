package proto_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	vivaapp "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/window"

	"github.com/kali20177/kart/native/internal/proto"
	"github.com/kali20177/kart/native/internal/terminal"
)

func requireUnix(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Unix /bin/sh PTY prototype tests; Windows PowerShell/ConPTY is uncertified")
	}
	if _, err := exec.LookPath("/bin/sh"); err != nil {
		t.Skip("/bin/sh not available")
	}
}

func openProto(t *testing.T, opts proto.Options) (*proto.Model, *headless.Session) {
	t.Helper()
	if opts.Shell == "" {
		opts.Shell = "/bin/sh"
	}
	if opts.Args == nil {
		opts.Args = []string{"-i"}
	}
	if opts.Env == nil {
		opts.Env = []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + t.TempDir(),
			"TERM=xterm-256color",
			"LANG=en_US.UTF-8",
			"PS1=KART$ ",
		}
	}
	model, err := proto.New(opts)
	if err != nil {
		t.Fatalf("proto.New: %v", err)
	}
	t.Cleanup(func() { _ = model.Close() })
	session, err := headless.Open(proto.NewConfig(model), nil, headless.Options{})
	if err != nil {
		t.Fatalf("headless.Open: %v", err)
	}
	t.Cleanup(func() { session.Close() })
	if err := session.Frame(); err != nil {
		t.Fatalf("initial frame: %v", err)
	}
	return model, session
}

func waitPainted(t *testing.T, session *headless.Session, substr string, timeout time.Duration) {
	t.Helper()
	err := session.WaitFor(func(snap vivaapp.Snapshot) bool {
		for _, text := range snap.Texts {
			if strings.Contains(text.Value, substr) {
				return true
			}
		}
		return false
	}, timeout)
	if err != nil {
		t.Fatalf("timed out waiting for painted %q: %v\ntexts=%q", substr, err, session.Texts())
	}
}

func waitKernel(t *testing.T, model *proto.Model, what string, timeout time.Duration, cond func(terminal.Snapshot) bool) terminal.Snapshot {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		snap := model.Session().Snapshot()
		if cond(snap) {
			return snap
		}
		if time.Now().After(deadline) {
			var rows []string
			for y := 0; y < snap.Rows; y++ {
				rows = append(rows, snap.Line(y))
			}
			t.Fatalf("timed out waiting for %s:\n%s", what, strings.Join(rows, "\n"))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func containsKernel(snap terminal.Snapshot, substr string) bool {
	for y := 0; y < snap.Rows; y++ {
		if strings.Contains(snap.Line(y), substr) {
			return true
		}
	}
	return false
}

func typeLine(t *testing.T, session *headless.Session, line string) {
	t.Helper()
	if err := session.Type(line); err != nil {
		t.Fatalf("Type(%q): %v", line, err)
	}
	if err := session.Keys("enter"); err != nil {
		t.Fatalf("Keys(enter): %v", err)
	}
}

func TestTerminalControlIsFocusableAndShowsRealShellOutput(t *testing.T) {
	requireUnix(t)
	model, session := openProto(t, proto.Options{})
	// Viva publishes a RoleTerminal control to assistive technology through
	// the textfield access role; its Hit still carries RoleTerminal.
	node, ok := session.AccessByName("终端")
	if !ok {
		t.Fatalf("terminal control missing from accessibility tree: %+v", session.Access())
	}
	if !node.Focusable {
		t.Fatalf("terminal control is not focusable: %+v", node)
	}
	hitRole := gfx.Role(0)
	for _, hit := range session.Snapshot().Hits {
		if hit.Label == "终端" {
			hitRole = hit.Role
		}
	}
	if hitRole != gfx.RoleTerminal {
		t.Fatalf("terminal hit role = %v, want RoleTerminal", hitRole)
	}
	if !session.HasText("主屏") || !session.HasText("标题：—") {
		t.Fatalf("initial status not painted: %q", session.Texts())
	}
	if err := session.ClickLabel("终端"); err != nil {
		t.Fatalf("click terminal: %v", err)
	}
	session.Frame()
	node, ok = session.AccessByName("终端")
	if !ok || !node.Focused {
		t.Fatalf("terminal not focused after clicking it: %+v ok=%v", node, ok)
	}
	typeLine(t, session, `printf 'READY-%s-中文\n' 42`)
	waitKernel(t, model, "shell output in kernel", 5*time.Second, func(snap terminal.Snapshot) bool {
		return containsKernel(snap, "READY-42-中文")
	})
	waitPainted(t, session, "READY-42-中文", 5*time.Second)
	snap := model.Session().Snapshot()
	if snap.Cols < 20 || snap.Rows < 5 {
		t.Fatalf("terminal resized to implausible %dx%d", snap.Cols, snap.Rows)
	}
	// OSC title updates both the kernel and the painted status line.
	typeLine(t, session, `printf '\033]2;KART 标题\007'`)
	waitKernel(t, model, "OSC title", 5*time.Second, func(snap terminal.Snapshot) bool {
		return snap.Title == "KART 标题"
	})
	waitPainted(t, session, "标题：KART 标题", 5*time.Second)

	// Ctrl+C reaches the foreground process as SIGINT through cvt key encoding.
	typeLine(t, session, `sh -c 'trap "echo GOT-CTRL-C; exit 0" INT; while :; do sleep 1; done'`)
	time.Sleep(150 * time.Millisecond)
	if err := session.Keys("ctrl+c"); err != nil {
		t.Fatalf("Keys(ctrl+c): %v", err)
	}
	waitKernel(t, model, "Ctrl+C SIGINT", 5*time.Second, func(snap terminal.Snapshot) bool {
		return containsKernel(snap, "GOT-CTRL-C")
	})
	waitPainted(t, session, "GOT-CTRL-C", 5*time.Second)
}

func cellPoint(rect gfx.Rect, cw, ch float32, col, row int) (float32, float32) {
	return rect.X + (float32(col)+0.5)*cw, rect.Y + (float32(row)+0.5)*ch
}

func TestSelectionDragCopyShortcutRightClickPasteAndToolbarButtons(t *testing.T) {
	requireUnix(t)
	model, session := openProto(t, proto.Options{})
	if err := session.ClickLabel("终端"); err != nil {
		t.Fatal(err)
	}
	typeLine(t, session, `printf 'COPY-中文-123\n'`)
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	// Wait for the printed line itself at column 0 (the typed command echoes
	// the same text indented after the prompt).
	snap := waitKernel(t, model, "printed copy line", 5*time.Second, func(snap terminal.Snapshot) bool {
		for y := 0; y < snap.Rows; y++ {
			if strings.HasPrefix(snap.Line(y), "COPY-中文-123") {
				return true
			}
		}
		return false
	})
	row, endCol := -1, -1
	for y := 0; y < snap.Rows && row < 0; y++ {
		if !strings.HasPrefix(snap.Line(y), "COPY-中文-123") {
			continue
		}
		row = y
		for x := 0; x < snap.Cols; x++ {
			if snap.Cells[y][x].Text == "3" && x < len(snap.Cells[y]) {
				endCol = x
				break
			}
		}
	}
	if row < 0 || endCol < 0 {
		t.Fatalf("could not locate COPY-中文-123 cells (row=%d endCol=%d)", row, endCol)
	}
	// Repaint once so Bounds/CellSize are current, then drag-select the line.
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	rect := model.View().Bounds()
	cw, ch := model.View().CellSize()
	if cw <= 0 || ch <= 0 || rect.Width <= 0 {
		t.Fatalf("terminal geometry not measured: rect=%+v cell=%.2fx%.2f", rect, cw, ch)
	}
	startX, startY := cellPoint(rect, cw, ch, 0, row)
	endX, endY := cellPoint(rect, cw, ch, endCol, row)
	if err := session.Press(startX, startY); err != nil {
		t.Fatal(err)
	}
	if err := session.Driver().Move(endX, endY); err != nil {
		t.Fatal(err)
	}
	if err := session.Release(endX, endY); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := model.Session().SelectionText(); got != "COPY-中文-123" {
		t.Fatalf("drag selection = %q, want COPY-中文-123 (rect=%+v cell=%.2fx%.2f row=%d)", got, rect, cw, ch, row)
	}
	waitPainted(t, session, "选中 11 字符", 2*time.Second)

	// Cmd+C uses the Viva clipboard interface (headless private clipboard).
	if err := session.Keys("cmd+c"); err != nil {
		t.Fatalf("Keys(cmd+c): %v", err)
	}
	if got := session.Driver().Clipboard(); got != "COPY-中文-123" {
		t.Fatalf("clipboard after cmd+c = %q, want COPY-中文-123", got)
	}
	waitPainted(t, session, "已复制选中 11 字符", 2*time.Second)

	// Cmd+V arrives as a Viva TextPaste event and is forwarded through the
	// terminal's bracketed-paste aware Paste path.
	session.Driver().SetClipboard("PASTED-中文")
	if err := session.Keys("cmd+v"); err != nil {
		t.Fatalf("Keys(cmd+v): %v", err)
	}
	waitKernel(t, model, "pasted text echoed", 5*time.Second, func(snap terminal.Snapshot) bool {
		return containsKernel(snap, "PASTED-中文")
	})
	if err := session.Keys("enter"); err != nil {
		t.Fatal(err)
	}

	// Right click pastes the clipboard (Viva app.ClipboardText path).
	session.Driver().SetClipboard("RIGHT-CLICK-中文")
	if err := session.RightClick(rect.X+rect.Width/2, rect.Y+rect.Height/2); err != nil {
		t.Fatalf("right click: %v", err)
	}
	waitKernel(t, model, "right-click paste echoed", 5*time.Second, func(snap terminal.Snapshot) bool {
		return containsKernel(snap, "RIGHT-CLICK-中文")
	})
	if err := session.Keys("enter"); err != nil {
		t.Fatal(err)
	}

	// Toolbar "复制全部" puts the whole scrollback+screen on the clipboard.
	if err := session.ClickLabel("复制全部"); err != nil {
		t.Fatalf("click 复制全部: %v", err)
	}
	all := session.Driver().Clipboard()
	if !strings.Contains(all, "COPY-中文-123") || !strings.Contains(all, "PASTED-中文") || !strings.Contains(all, "RIGHT-CLICK-中文") {
		t.Fatalf("copy-all clipboard missing content: %q", all)
	}
	if !session.HasText("已复制全部") {
		t.Fatalf("copy-all action status not painted: %q", session.Texts())
	}

	// Toolbar "粘贴" reads the Viva clipboard and pastes into the terminal; the
	// terminal must be focused again for further typing.
	session.Driver().SetClipboard("BUTTON-PASTE")
	if err := session.ClickLabel("粘贴"); err != nil {
		t.Fatalf("click 粘贴: %v", err)
	}
	waitKernel(t, model, "toolbar paste echoed", 5*time.Second, func(snap terminal.Snapshot) bool {
		return containsKernel(snap, "BUTTON-PASTE")
	})
}

func TestIMECompositionKeysDoNotReachPTYAndCommitDoes(t *testing.T) {
	requireUnix(t)
	model, session := openProto(t, proto.Options{})
	if err := session.ClickLabel("终端"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "ime-raw.txt")
	// Raw, no-echo cat records exactly the bytes the PTY receives. The marker is
	// computed so the echoed command line does not contain the marker itself.
	typeLine(t, session, `stty raw -echo; echo KART-RAW-$((40+2)); cat > `+out)
	waitKernel(t, model, "raw recorder ready", 5*time.Second, func(snap terminal.Snapshot) bool {
		return containsKernel(snap, "KART-RAW-42")
	})
	time.Sleep(120 * time.Millisecond)
	readOut := func() string {
		data, err := os.ReadFile(out)
		if err != nil {
			return ""
		}
		return string(data)
	}

	// Chinese preedit: nihao, then keys that a real IME would consume. None of
	// them may reach the PTY.
	if err := session.Compose("nihao"); err != nil {
		t.Fatalf("Compose(nihao): %v", err)
	}
	if got := model.View().Preedit(); got != "nihao" {
		t.Fatalf("preedit after Compose = %q, want nihao", got)
	}
	for _, key := range []string{"backspace", "left", "right", "enter", "esc"} {
		if err := session.Keys(key); err != nil {
			t.Fatalf("Keys(%s) during composition: %v", key, err)
		}
	}
	time.Sleep(100 * time.Millisecond)
	if got := readOut(); got != "" {
		t.Fatalf("PTY received %q while input-method composition keys were pressed", got)
	}
	// Ending the composition without committing (empty Compose -> TextUnmark)
	// discards the preedit and still sends nothing.
	if err := session.Compose(""); err != nil {
		t.Fatalf("Compose(\"\"): %v", err)
	}
	if got := model.View().Preedit(); got != "" {
		t.Fatalf("preedit after ending composition = %q, want empty", got)
	}
	time.Sleep(80 * time.Millisecond)
	if got := readOut(); got != "" {
		t.Fatalf("PTY received %q after ending composition without commit", got)
	}

	// Japanese composition: keys during composition stay out, Type commits.
	if err := session.Compose("にほん"); err != nil {
		t.Fatal(err)
	}
	if err := session.Keys("left"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("日本語"); err != nil {
		t.Fatalf("Type(日本語): %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for readOut() != "日本語" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := readOut(); got != "日本語" {
		t.Fatalf("PTY file after Japanese commit = %q, want 日本語", got)
	}
	if got := model.View().Preedit(); got != "" {
		t.Fatalf("preedit after commit = %q, want empty", got)
	}

	// Chinese composition commit appends to the same PTY stream.
	if err := session.Compose("ni"); err != nil {
		t.Fatal(err)
	}
	if err := session.Type("你好"); err != nil {
		t.Fatalf("Type(你好): %v", err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for readOut() != "日本語你好" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := readOut(); got != "日本語你好" {
		t.Fatalf("PTY file after both commits = %q, want 日本語你好 (no preedit/control bytes)", got)
	}
}

// TestTerminalPreeditSurfaceCoversTheCursorRow guards the inline preedit
// clipping seen with a real macOS IME: Viva v0.7.3 rasterizes the native
// composition into a texture exactly as wide as TextInput.Bounds, so a
// one-cell Bounds shows only the first character of "ni hao". The surface must
// start at the cursor cell and span the rest of the terminal row, without
// leaving the terminal control.
func TestTerminalPreeditSurfaceCoversTheCursorRow(t *testing.T) {
	requireUnix(t)
	model, session := openProto(t, proto.Options{})
	if err := session.ClickLabel("终端"); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("ni hao"); err != nil {
		t.Fatalf("Compose(ni hao): %v", err)
	}
	view := model.View()
	cw, ch := view.CellSize()
	if cw <= 0 || ch <= 0 {
		t.Fatalf("cell size not measured: %v x %v", cw, ch)
	}
	rect := view.Bounds()
	snap := model.Session().Snapshot()
	viewY := snap.Cursor.Y + snap.ScrollOffset
	if viewY < 0 || viewY >= snap.Rows {
		t.Fatalf("cursor row %d outside the visible rows %d", viewY, snap.Rows)
	}
	input := view.Handlers().Text(window.TextInputContext{Bounds: rect})
	if input == nil {
		t.Fatal("terminal text input provider returned nil")
	}
	wantX := rect.X + float32(snap.Cursor.X)*cw
	wantY := rect.Y + float32(viewY)*ch
	if diff := float64(input.Bounds.X - wantX); diff < -0.01 || diff > 0.01 {
		t.Fatalf("preedit Bounds.X = %v, want cursor cell X %v", input.Bounds.X, wantX)
	}
	if diff := float64(input.Bounds.Y - wantY); diff < -0.01 || diff > 0.01 {
		t.Fatalf("preedit Bounds.Y = %v, want cursor cell Y %v", input.Bounds.Y, wantY)
	}
	if input.Bounds.Width <= 2*cw {
		t.Fatalf("preedit Bounds width = %v, only a cursor cell (cell width %v); the composition would be clipped to one character", input.Bounds.Width, cw)
	}
	if right := input.Bounds.X + input.Bounds.Width; right > rect.X+rect.Width+0.01 {
		t.Fatalf("preedit Bounds right edge %v leaves the terminal control (right edge %v)", right, rect.X+rect.Width)
	}
	if got := view.Preedit(); got != "ni hao" {
		t.Fatalf("preedit = %q, want ni hao", got)
	}
}

// TestIMECompositionIsDroppedWhenFocusLeaves covers the residue seen on a real
// macOS IME: switching to another application left the old composition alive,
// and the next confirmation committed the stale candidate together with the
// new one. Losing the keyboard, deactivating the window, or moving focus to
// another control must discard the unconfirmed composition; the next clean
// composition and commit then reach the PTY alone.
func TestIMECompositionIsDroppedWhenFocusLeaves(t *testing.T) {
	requireUnix(t)
	model, session := openProto(t, proto.Options{})
	if err := session.ClickLabel("终端"); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "ime-focus-raw.txt")
	typeLine(t, session, `stty raw -echo; echo KART-RAW-$((40+2)); cat > `+out)
	waitKernel(t, model, "raw recorder ready", 5*time.Second, func(snap terminal.Snapshot) bool {
		return containsKernel(snap, "KART-RAW-42")
	})
	time.Sleep(120 * time.Millisecond)
	readOut := func() string {
		data, err := os.ReadFile(out)
		if err != nil {
			return ""
		}
		return string(data)
	}

	if err := session.Compose("ceshi"); err != nil {
		t.Fatalf("Compose(ceshi): %v", err)
	}
	if got := model.View().Preedit(); got != "ceshi" {
		t.Fatalf("preedit before focus loss = %q, want ceshi", got)
	}
	// 1. The window loses the keyboard (blur / switching applications).
	if err := session.LoseFocus(); err != nil {
		t.Fatalf("LoseFocus: %v", err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := model.View().Preedit(); got != "" {
		t.Fatalf("preedit after losing the keyboard = %q, want cleared", got)
	}
	if got := readOut(); got != "" {
		t.Fatalf("PTY received %q when the composition was dropped", got)
	}
	// A new composition must start clean and commit only its own text.
	if err := session.Compose("nihao"); err != nil {
		t.Fatalf("Compose(nihao) after focus loss: %v", err)
	}
	if got := model.View().Preedit(); got != "nihao" {
		t.Fatalf("preedit after focus loss and new compose = %q, want nihao only", got)
	}
	if err := session.Type("你好"); err != nil {
		t.Fatalf("Type(你好): %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for readOut() != "你好" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := readOut(); got != "你好" {
		t.Fatalf("PTY after committing the new composition = %q, want only 你好", got)
	}

	// 2. Window deactivation is the app-switch path on macOS.
	if err := session.Compose("shijie"); err != nil {
		t.Fatalf("Compose(shijie): %v", err)
	}
	if err := session.Driver().DeactivateWindow(); err != nil {
		t.Fatalf("DeactivateWindow: %v", err)
	}
	if got := model.View().Preedit(); got != "" {
		t.Fatalf("preedit after window deactivation = %q, want cleared", got)
	}
	if got := readOut(); got != "你好" {
		t.Fatalf("PTY changed when the window was deactivated: %q", got)
	}
	if err := session.Driver().ActivateWindow(); err != nil {
		t.Fatalf("ActivateWindow: %v", err)
	}

	// 3. Moving focus to another control in the same window (toolbar button).
	if err := session.ClickLabel("终端"); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("ceshi"); err != nil {
		t.Fatalf("Compose(ceshi) before toolbar click: %v", err)
	}
	if err := session.ClickLabel("回到底部"); err != nil {
		t.Fatal(err)
	}
	if got := model.View().Preedit(); got != "" {
		t.Fatalf("preedit after moving focus to the toolbar = %q, want cleared", got)
	}
	if got := readOut(); got != "你好" {
		t.Fatalf("PTY received %q from the dropped composition", got)
	}

	// Back in the terminal, the next composition is independent.
	if err := session.ClickLabel("终端"); err != nil {
		t.Fatal(err)
	}
	if err := session.Compose("nihao"); err != nil {
		t.Fatalf("Compose(nihao) after returning: %v", err)
	}
	if got := model.View().Preedit(); got != "nihao" {
		t.Fatalf("preedit after returning to the terminal = %q, want nihao only", got)
	}
	if err := session.Type("你好"); err != nil {
		t.Fatalf("Type(你好) after returning: %v", err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for readOut() != "你好你好" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := readOut(); got != "你好你好" {
		t.Fatalf("PTY after the second clean commit = %q, want 你好你好", got)
	}
	if got := model.View().Preedit(); got != "" {
		t.Fatalf("preedit after commit = %q, want empty", got)
	}
}

func TestResizeReachesKernelAndPTY(t *testing.T) {
	requireUnix(t)
	model, session := openProto(t, proto.Options{})
	if err := session.ClickLabel("终端"); err != nil {
		t.Fatal(err)
	}
	snap := model.Session().Snapshot()
	if err := session.Resize(1000, 700); err != nil {
		t.Fatalf("resize window: %v", err)
	}
	// The next paints reconcile the grid with the new container size.
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	waitKernel(t, model, "kernel resized wider", 3*time.Second, func(s terminal.Snapshot) bool {
		return s.Cols > snap.Cols
	})
	// stty size prints rows then cols for the PTY's real window size.
	typeLine(t, session, "stty size")
	snap = waitKernel(t, model, "stty size output", 5*time.Second, func(s terminal.Snapshot) bool {
		return containsKernel(s, fmt.Sprintf("%d %d", s.Rows, s.Cols))
	})
	// The printed line matches the kernel's current dimensions.
	found := false
	for y := 0; y < snap.Rows; y++ {
		if strings.TrimSpace(snap.Line(y)) == fmt.Sprintf("%d %d", snap.Rows, snap.Cols) {
			found = true
		}
	}
	if !found {
		t.Fatalf("stty size did not match kernel %dx%d", snap.Cols, snap.Rows)
	}
}
