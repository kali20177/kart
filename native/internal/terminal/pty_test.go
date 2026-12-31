package terminal_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kali20177/kart/native/internal/terminal"
)

func startShell(t *testing.T, cols, rows int) *terminal.Session {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Unix PTY tests; Windows PowerShell/ConPTY is uncertified")
	}
	opts := terminal.SessionOptions{
		Cols:    cols,
		Rows:    rows,
		Palette: testPalette(),
		Shell:   "/bin/sh",
		Args:    []string{"-i"},
		Env: []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + t.TempDir(),
			"TERM=xterm-256color",
			"LANG=en_US.UTF-8",
			"PS1=KART$ ",
		},
	}
	s, err := terminal.StartSession(opts)
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func waitSession(t *testing.T, s *terminal.Session, what string, timeout time.Duration, cond func(terminal.Snapshot) bool) terminal.Snapshot {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		snap := s.Snapshot()
		if cond(snap) {
			return snap
		}
		if time.Now().After(deadline) {
			var rows []string
			for y := 0; y < snap.Rows; y++ {
				rows = append(rows, snap.Line(y))
			}
			t.Fatalf("timed out waiting for %s (alt=%v cursor=%d,%d scroll=%d/%d title=%q):\n%s",
				what, snap.AltScreen, snap.Cursor.X, snap.Cursor.Y, snap.ScrollOffset, snap.ScrollbackLen, snap.Title, strings.Join(rows, "\n"))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func snapshotText(s terminal.Snapshot) string {
	var b strings.Builder
	for y := 0; y < s.Rows; y++ {
		b.WriteString(s.Line(y))
		b.WriteByte('\n')
	}
	return b.String()
}

func sendLine(t *testing.T, s *terminal.Session, line string) {
	t.Helper()
	s.SendText(line + "\n")
}

func TestPTYRealShellInputOutputAndExitCode(t *testing.T) {
	s := startShell(t, 40, 10)
	sendLine(t, s, "printf 'READY-%s\\n' 42")
	waitSession(t, s, "READY-42", 5*time.Second, func(snap terminal.Snapshot) bool {
		return strings.Contains(snapshotText(snap), "READY-42")
	})
	sendLine(t, s, "echo 中文-$((6*7))")
	waitSession(t, s, "中文-42", 5*time.Second, func(snap terminal.Snapshot) bool {
		return strings.Contains(snapshotText(snap), "中文-42")
	})
	sendLine(t, s, "exit 7")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	code, err := s.WaitExit(ctx)
	if err != nil {
		t.Fatalf("WaitExit: %v", err)
	}
	if code != 7 {
		t.Fatalf("shell exit code = %d, want 7", code)
	}
}

func TestPTYResizeSendsColsAndRows(t *testing.T) {
	s := startShell(t, 20, 6)
	sendLine(t, s, "stty size")
	// stty size prints "rows cols"; the PTY was created with cols=20 rows=6.
	waitSession(t, s, "stty size 6 20", 5*time.Second, func(snap terminal.Snapshot) bool {
		for y := 0; y < snap.Rows; y++ {
			if strings.TrimSpace(snap.Line(y)) == "6 20" {
				return true
			}
		}
		return false
	})
	if err := s.Resize(37, 11); err != nil {
		t.Fatalf("Resize: %v", err)
	}
	snap := waitSession(t, s, "kernel dims 37x11", 2*time.Second, func(snap terminal.Snapshot) bool {
		return snap.Cols == 37 && snap.Rows == 11
	})
	if snap.Cols != 37 || snap.Rows != 11 {
		t.Fatalf("snapshot dims = %dx%d", snap.Cols, snap.Rows)
	}
	// The child must observe the new window size through the PTY (SIGWINCH).
	sendLine(t, s, "stty size")
	waitSession(t, s, "stty size 11 37", 5*time.Second, func(snap terminal.Snapshot) bool {
		for y := 0; y < snap.Rows; y++ {
			if strings.TrimSpace(snap.Line(y)) == "11 37" {
				return true
			}
		}
		return false
	})
}

func TestPTYStreams5000LinesIntoScrollbackAndSelectsChinese(t *testing.T) {
	s := startShell(t, 40, 8)
	sendLine(t, s, "i=0; while [ $i -lt 5100 ]; do printf 'L%04d\n' $i; i=$((i+1)); done")
	snap := waitSession(t, s, "5000-line scrollback", 15*time.Second, func(snap terminal.Snapshot) bool {
		return snap.ScrollbackLen == 5000
	})
	off := s.ScrollBy(1000000)
	if off != 5000 {
		t.Fatalf("scroll to top offset = %d, want 5000", off)
	}
	snap = s.Snapshot()
	if snap.ScrollOffset != 5000 {
		t.Fatalf("snapshot offset = %d, want 5000", snap.ScrollOffset)
	}
	top := snap.Line(0)
	if !strings.HasPrefix(top, "L") {
		t.Fatalf("top scrolled line = %q, want an L-numbered line", top)
	}
	s.ScrollToBottom()
	// Wide-character selection over real PTY output keeps whole characters.
	sendLine(t, s, "printf '你A好\n'")
	waitSession(t, s, "Chinese output", 5*time.Second, func(snap terminal.Snapshot) bool {
		return strings.Contains(snapshotText(snap), "你A好")
	})
	snap = s.Snapshot()
	for row := 0; row < snap.Rows; row++ {
		for col := 0; col < snap.Cols-4; col++ {
			if snap.Cells[row][col].Text == "你" && snap.Cells[row][col+2].Text == "A" && snap.Cells[row][col+3].Text == "好" {
				s.SetSelection(terminal.Point{X: col, Y: row}, terminal.Point{X: col + 3, Y: row})
				if got := s.SelectionText(); got != "你A好" {
					t.Fatalf("wide selection = %q, want 你A好", got)
				}
				s.ClearSelection()
				return
			}
		}
	}
	t.Fatalf("did not find 你A好 with expected cell widths in snapshot:\n%s", snapshotText(snap))
}

func requireBinary(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s not installed: %v", name, err)
	}
}

func TestPTYVimEntersLeavesAltScreenAndRestoresMain(t *testing.T) {
	requireBinary(t, "vim")
	s := startShell(t, 70, 16)
	file := filepath.Join(t.TempDir(), "vimtest.txt")
	if err := os.WriteFile(file, []byte("VIM-FILE-CONTENT\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sendLine(t, s, "printf 'MAIN-BEFORE-VIM\\n'")
	waitSession(t, s, "main marker", 5*time.Second, func(snap terminal.Snapshot) bool {
		return strings.Contains(snapshotText(snap), "MAIN-BEFORE-VIM")
	})
	sendLine(t, s, "vim -u NONE -N -n -i NONE "+file)
	snap := waitSession(t, s, "vim alt-screen with file content", 8*time.Second, func(snap terminal.Snapshot) bool {
		return snap.AltScreen && strings.Contains(snapshotText(snap), "VIM-FILE-CONTENT")
	})
	if !snap.AltScreen {
		t.Fatal("vim did not enter alt-screen")
	}
	// Edit in insert mode so the alternate screen visibly changes.
	s.SendText("i")
	s.SendText("KART-VIM-中文")
	waitSession(t, s, "vim insert text", 5*time.Second, func(snap terminal.Snapshot) bool {
		return snap.AltScreen && strings.Contains(snapshotText(snap), "KART-VIM-中文")
	})
	time.Sleep(100 * time.Millisecond)
	s.SendText("\x1b")
	time.Sleep(100 * time.Millisecond)
	s.SendText(":q!\n")
	snap = waitSession(t, s, "vim leaves alt-screen and restores main", 8*time.Second, func(snap terminal.Snapshot) bool {
		return !snap.AltScreen && strings.Contains(snapshotText(snap), "MAIN-BEFORE-VIM")
	})
	if snap.AltScreen {
		t.Fatal("still on alt-screen after vim quit")
	}
	// The shell is usable again after vim exits.
	sendLine(t, s, "echo AFTER-VIM")
	waitSession(t, s, "shell after vim", 5*time.Second, func(snap terminal.Snapshot) bool {
		return strings.Contains(snapshotText(snap), "AFTER-VIM")
	})
	sendLine(t, s, "exit")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if code, err := s.WaitExit(ctx); err != nil || code != 0 {
		t.Fatalf("shell exit after vim = %d, %v; want 0", code, err)
	}
}

func TestPTYNanoEntersLeavesAltScreenAndRestoresMain(t *testing.T) {
	requireBinary(t, "nano")
	s := startShell(t, 70, 16)
	file := filepath.Join(t.TempDir(), "nanotest.txt")
	if err := os.WriteFile(file, []byte("NANO-FILE-CONTENT\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sendLine(t, s, "printf 'MAIN-BEFORE-NANO\\n'")
	waitSession(t, s, "main marker", 5*time.Second, func(snap terminal.Snapshot) bool {
		return strings.Contains(snapshotText(snap), "MAIN-BEFORE-NANO")
	})
	sendLine(t, s, "nano "+file)
	snap := waitSession(t, s, "nano alt-screen with file content", 8*time.Second, func(snap terminal.Snapshot) bool {
		return snap.AltScreen && strings.Contains(snapshotText(snap), "NANO-FILE-CONTENT")
	})
	if !snap.AltScreen {
		t.Fatal("nano did not enter alt-screen")
	}
	// Ctrl+X exits this (unmodified) buffer. macOS /usr/bin/nano is a symlink
	// to UW PICO 5.09; it uses the same alt-screen protocol.
	s.SendText("\x18")
	snap = waitSession(t, s, "nano leaves alt-screen and restores main", 8*time.Second, func(snap terminal.Snapshot) bool {
		return !snap.AltScreen && strings.Contains(snapshotText(snap), "MAIN-BEFORE-NANO")
	})
	if snap.AltScreen {
		t.Fatal("still on alt-screen after nano exit")
	}
	sendLine(t, s, "echo AFTER-NANO")
	waitSession(t, s, "shell after nano", 5*time.Second, func(snap terminal.Snapshot) bool {
		return strings.Contains(snapshotText(snap), "AFTER-NANO")
	})
}
