package terminal_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kali20177/kart/native/internal/terminal"
)

const coloredLine = "\x1b[1;31mERROR\x1b[0m \x1b[38;5;46mindex=42\x1b[0m \x1b[38;2;250;100;20mvalue=true\x1b[0m 中文状态 こんにちは \x1b[48;5;24mbackground\x1b[0m\r\n"

func benchKernel(b *testing.B) *terminal.Kernel {
	b.Helper()
	k := terminal.NewKernel(terminal.KernelOptions{Cols: 120, Rows: 40, Palette: testPalette(), Scrollback: 5000})
	b.Cleanup(func() { _ = k.Close() })
	return k
}

// BenchmarkKernelFeedColored measures parsing colored ASCII + wide CJK output
// through cvt and the kernel lock.
func BenchmarkKernelFeedColored(b *testing.B) {
	k := benchKernel(b)
	line := []byte(coloredLine)
	b.SetBytes(int64(len(line)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := k.Feed(line); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkKernelFeedChinese measures wide-character grapheme parsing.
func BenchmarkKernelFeedChinese(b *testing.B) {
	k := benchKernel(b)
	line := []byte(strings.Repeat("中文终端测试你好世界こんにちは", 4) + "\r\n")
	b.SetBytes(int64(len(line)))
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := k.Feed(line); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkKernelSnapshot measures building an immutable 120x40 snapshot
// (colour resolution, styles, selection flags) for the Canvas renderer.
func BenchmarkKernelSnapshot(b *testing.B) {
	k := benchKernel(b)
	if _, err := k.Feed([]byte(strings.Repeat(coloredLine, 60))); err != nil {
		b.Fatal(err)
	}
	k.SetSelection(terminal.Point{X: 0, Y: 0}, terminal.Point{X: 20, Y: 10})
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		snap := k.Snapshot()
		if snap.Cols != 120 || len(snap.Cells) != 40 {
			b.Fatal("bad snapshot")
		}
	}
}

// BenchmarkKernelScroll5000Snapshot measures a snapshot while scrolled into a
// full 5000-line scrollback (scrollback rows plus live screen).
func BenchmarkKernelScroll5000Snapshot(b *testing.B) {
	k := benchKernel(b)
	var payload strings.Builder
	for i := 0; i < 5050; i++ {
		fmt.Fprintf(&payload, "\x1b[38;5;46mline-%04d\x1b[0m 中文数据\r\n", i)
	}
	if _, err := k.Feed([]byte(payload.String())); err != nil {
		b.Fatal(err)
	}
	if got := k.ScrollbackLen(); got != 5000 {
		b.Fatalf("scrollback len = %d, want 5000", got)
	}
	k.SetScrollOffset(2500)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		snap := k.Snapshot()
		if snap.ScrollOffset != 2500 {
			b.Fatal("scroll offset changed")
		}
	}
}
