package terminal

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gopty "github.com/aymanbagabas/go-pty"
)

// SessionOptions configures StartSession.
type SessionOptions struct {
	Cols, Rows int
	Scrollback int
	Palette    Palette
	// OnUpdate runs on the PTY reader goroutine after output was parsed (and
	// after resize/scroll/selection). A Viva shell wires it to an Invalidator.
	OnUpdate func()
	// Shell is the executable to run; empty uses DefaultShell. Args are its
	// arguments. Env nil means the current process environment plus TERM/LANG
	// defaults; Dir empty means the current directory.
	Shell string
	Args  []string
	Env   []string
	Dir   string
}

// DefaultShell returns the platform shell for a local PTY: PowerShell on
// Windows (ConPTY, uncertified here), $SHELL on Unix, /bin/sh as fallback.
func DefaultShell() string {
	if runtime.GOOS == "windows" {
		return "powershell.exe"
	}
	if shell := os.Getenv("SHELL"); shell != "" {
		return shell
	}
	return "/bin/sh"
}

// Session pairs a Kernel with a real PTY. The PTY reader feeds output to the
// kernel; cvt's replies (CPR/DA/...) are forwarded back to the child. The UI
// reads immutable Snapshots; all writes to the kernel are serialized inside
// Kernel.
type Session struct {
	kernel *Kernel
	pty    gopty.Pty
	cmd    *gopty.Cmd

	writeMu sync.Mutex
	closed  atomic.Bool

	readDone chan struct{}
	exitCh   chan struct{}
	exitCode int
	waitErr  error

	closeOnce    sync.Once
	ptyCloseOnce sync.Once
	closeErr     error
}

// closePty closes the go-pty instance at most once. go-pty's unixPty.Close is
// not safe for concurrent callers (its closed flag is a plain bool), so the
// reader/wait/Close paths must funnel through this once.
func (s *Session) closePty() error {
	var err error
	s.ptyCloseOnce.Do(func() {
		if s.pty != nil {
			err = s.pty.Close()
		}
	})
	return err
}

// StartSession starts shell in a new PTY (cols x rows) and returns a running
// session. Call Close to release the child and kernel.
func StartSession(opts SessionOptions) (*Session, error) {
	cols, rows := opts.Cols, opts.Rows
	if cols < 1 {
		cols = 80
	}
	if rows < 1 {
		rows = 24
	}
	shell := opts.Shell
	if shell == "" {
		shell = DefaultShell()
	}
	args := opts.Args
	if args == nil && runtime.GOOS != "windows" {
		args = nil
	}
	env := buildEnv(opts.Env)

	p, err := gopty.New()
	if err != nil {
		return nil, fmt.Errorf("terminal: open pty: %w", err)
	}
	if err := p.Resize(cols, rows); err != nil {
		_ = p.Close()
		return nil, fmt.Errorf("terminal: initial pty resize %dx%d: %w", cols, rows, err)
	}

	s := &Session{
		pty:      p,
		readDone: make(chan struct{}),
		exitCh:   make(chan struct{}),
	}
	s.kernel = NewKernel(KernelOptions{
		Cols:       cols,
		Rows:       rows,
		Scrollback: opts.Scrollback,
		Palette:    opts.Palette,
		OnUpdate:   opts.OnUpdate,
		OnResponse: s.writePTY,
	})

	cmd := p.Command(shell, args...)
	cmd.Env = env
	cmd.Dir = opts.Dir
	if err := cmd.Start(); err != nil {
		_ = p.Close()
		_ = s.kernel.Close()
		return nil, fmt.Errorf("terminal: start %s: %w", shell, err)
	}
	s.cmd = cmd
	go s.readLoop()
	go s.waitLoop()
	return s, nil
}

// buildEnv keeps the caller's environment, adding TERM/COLORTERM and a UTF-8
// locale when absent (PTY encoding is fixed UTF-8).
func buildEnv(values []string) []string {
	base := values
	if base == nil {
		base = os.Environ()
	}
	env := append([]string(nil), base...)
	get := func(key string) (string, bool) {
		prefix := key + "="
		for _, item := range env {
			if strings.HasPrefix(item, prefix) {
				return strings.TrimPrefix(item, prefix), true
			}
		}
		return "", false
	}
	set := func(key, value string) {
		prefix := key + "="
		for i, item := range env {
			if strings.HasPrefix(item, prefix) {
				env[i] = prefix + value
				return
			}
		}
		env = append(env, prefix+value)
	}
	// A PTY shell launched from a GUI (or from a non-interactive test runner)
	// often inherits TERM=dumb or no TERM. vim/nano then cannot use smcup/rmcup
	// or colors, so give the child a real xterm-256color terminal unless the
	// caller explicitly supplied one. Tests that pass an explicit Env keep it.
	if term, ok := get("TERM"); !ok || term == "" || term == "dumb" || term == "unknown" {
		set("TERM", "xterm-256color")
	}
	if color, ok := get("COLORTERM"); !ok || color == "" {
		set("COLORTERM", "truecolor")
	}
	if runtime.GOOS != "windows" {
		lang, hasLang := get("LANG")
		_, hasLC := get("LC_ALL")
		if (!hasLang && !hasLC) || (hasLang && !strings.Contains(strings.ToUpper(lang), "UTF-8") && !hasLC) {
			set("LANG", "en_US.UTF-8")
		}
	}
	return env
}

func (s *Session) writePTY(p []byte) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if s.pty != nil {
		_, _ = s.pty.Write(p)
	}
}

func (s *Session) readLoop() {
	defer close(s.readDone)
	buf := make([]byte, 32*1024)
	for {
		n, err := s.pty.Read(buf)
		if n > 0 {
			if _, werr := s.kernel.Feed(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (s *Session) waitLoop() {
	err := s.cmd.Wait()
	code := -1
	var waitErr error
	if s.cmd.ProcessState != nil {
		code = s.cmd.ProcessState.ExitCode()
	} else if err != nil {
		waitErr = err
	}
	// Let the reader drain the child's last bytes; close the PTY to unblock a
	// reader that a surviving descendant keeps open.
	select {
	case <-s.readDone:
	case <-time.After(250 * time.Millisecond):
		_ = s.closePty()
		<-s.readDone
	}
	_ = s.closePty()
	s.exitCode = code
	s.waitErr = waitErr
	close(s.exitCh)
}

// Kernel returns the session's terminal kernel (tests and advanced callers).
func (s *Session) Kernel() *Kernel { return s.kernel }

// Snapshot returns the current immutable terminal view.
func (s *Session) Snapshot() Snapshot { return s.kernel.Snapshot() }

// ScrollBy scrolls the viewport lines back (negative toward live output).
func (s *Session) ScrollBy(lines int) int { return s.kernel.ScrollBy(lines) }

// ScrollToBottom returns the viewport to live output.
func (s *Session) ScrollToBottom() { s.kernel.ScrollToBottom() }

// SetSelection updates the selection in logical coordinates.
func (s *Session) SetSelection(start, end Point) { s.kernel.SetSelection(start, end) }

// ClearSelection clears the selection.
func (s *Session) ClearSelection() { s.kernel.ClearSelection() }

// SelectionText returns the selected text.
func (s *Session) SelectionText() string { return s.kernel.SelectionText() }

// AllText returns the scrollback plus live screen as text.
func (s *Session) AllText() string { return s.kernel.AllText() }

// SendKey encodes and sends a key press to the child.
func (s *Session) SendKey(ev KeyEvent) {
	if s.closed.Load() {
		return
	}
	s.kernel.SendKey(ev)
}

// SendText sends committed text to the child.
func (s *Session) SendText(text string) {
	if s.closed.Load() {
		return
	}
	s.kernel.SendText(text)
}

// Paste sends a paste (bracketed when the child enabled mode 2004).
func (s *Session) Paste(text string) {
	if s.closed.Load() {
		return
	}
	s.kernel.Paste(text)
}

// Resize changes the kernel grid and the PTY window size (cols/rows). The
// child receives SIGWINCH on Unix.
func (s *Session) Resize(cols, rows int) error {
	if s.closed.Load() {
		return ErrClosed
	}
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	resizeErr := s.pty.Resize(cols, rows)
	s.kernel.Resize(cols, rows)
	if resizeErr != nil {
		return fmt.Errorf("terminal: pty resize %dx%d: %w", cols, rows, resizeErr)
	}
	return nil
}

// WaitExit waits for the child to exit and returns its exit code. Non-zero
// exits are returned as a code with a nil error; a killed-by-signal process
// reports -1.
func (s *Session) WaitExit(ctx context.Context) (int, error) {
	select {
	case <-s.exitCh:
		return s.exitCode, s.waitErr
	case <-ctx.Done():
		return -1, ctx.Err()
	}
}

// Close kills the child (if still running), closes the PTY and the kernel.
// It is idempotent.
func (s *Session) Close() error {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		if s.cmd != nil && s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		_ = s.closePty()
		select {
		case <-s.exitCh:
		case <-time.After(2 * time.Second):
		}
		s.closeErr = s.kernel.Close()
	})
	return s.closeErr
}
