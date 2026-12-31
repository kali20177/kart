package cvt

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// writeAsync writes s from another goroutine, since replies block until read.
func writeAsync(t *testing.T, e *Emulator, s string) {
	t.Helper()
	go func() {
		if _, err := e.WriteString(s); err != nil {
			t.Error(err)
		}
	}()
}

func TestWindowOpReports(t *testing.T) {
	tests := []struct {
		name  string
		w, h  int
		cell  [2]int // set if non-zero
		input string
		want  string
	}{
		{"window state", 80, 24, [2]int{}, "\x1b[11t", "\x1b[1t"},
		{"window position", 80, 24, [2]int{}, "\x1b[13t", "\x1b[3;0;0t"},
		{"window position text area", 80, 24, [2]int{}, "\x1b[13;2t", "\x1b[3;0;0t"},
		{"text area pixels", 80, 24, [2]int{}, "\x1b[14t", "\x1b[4;480;800t"},
		{"text area pixels window", 80, 24, [2]int{}, "\x1b[14;2t", "\x1b[4;480;800t"},
		{"screen pixels", 80, 24, [2]int{}, "\x1b[15t", "\x1b[5;480;800t"},
		{"cell pixels", 80, 24, [2]int{}, "\x1b[16t", "\x1b[6;20;10t"},
		{"text area cells", 80, 24, [2]int{}, "\x1b[18t", "\x1b[8;24;80t"},
		{"screen cells", 80, 24, [2]int{}, "\x1b[19t", "\x1b[9;24;80t"},
		{"custom text area pixels", 30, 10, [2]int{7, 15}, "\x1b[14t", "\x1b[4;150;210t"},
		{"custom screen pixels", 30, 10, [2]int{7, 15}, "\x1b[15t", "\x1b[5;150;210t"},
		{"custom cell pixels", 30, 10, [2]int{7, 15}, "\x1b[16t", "\x1b[6;15;7t"},
		{"cells unaffected by cell size", 30, 10, [2]int{7, 15}, "\x1b[18t", "\x1b[8;10;30t"},
		{"in-band resize on enable", 30, 10, [2]int{}, "\x1b[?2048h", "\x1b[48;10;30;200;300t"},
		{"in-band resize on enable, custom", 30, 10, [2]int{7, 15}, "\x1b[?2048h", "\x1b[48;10;30;150;210t"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, tt.w, tt.h)
			if tt.cell != [2]int{} {
				e.SetCellSize(tt.cell[0], tt.cell[1])
			}
			writeAsync(t, e, tt.input)
			if got := readInputs(t, e, len(tt.want)); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInBandResizeOnResize(t *testing.T) {
	e := newTestTerminal(t, 30, 10)
	e.SetCellSize(7, 15)
	writeAsync(t, e, "\x1b[?2048h")
	readInputs(t, e, len("\x1b[48;10;30;150;210t"))

	go e.Resize(40, 12)
	want := "\x1b[48;12;40;180;280t"
	if got := readInputs(t, e, len(want)); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestInBandResizeOnCellSize(t *testing.T) {
	e := newTestTerminal(t, 30, 10)
	writeAsync(t, e, "\x1b[?2048h")
	readInputs(t, e, len("\x1b[48;10;30;200;300t"))

	// Setting the same size again reports nothing.
	go func() {
		e.SetCellSize(10, 20)
		e.SetCellSize(7, 15)
	}()
	want := "\x1b[48;10;30;150;210t"
	if got := readInputs(t, e, len(want)); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWindowOpIgnored(t *testing.T) {
	// Every one of these must produce no reply, which the report that follows
	// would otherwise come after.
	for _, op := range []string{
		"\x1b[t", "\x1b[0t", "\x1b[1t", "\x1b[2t", "\x1b[3;10;10t", "\x1b[4;100;100t",
		"\x1b[5t", "\x1b[6t", "\x1b[7t", "\x1b[8;30;100t", "\x1b[9;1t", "\x1b[10;1t",
		"\x1b[12t", "\x1b[17t", "\x1b[20t", "\x1b[21t", "\x1b[24t", "\x1b[48t", "\x1b[999t",
		"\x1b[22;3t", "\x1b[23;3t", "\x1b[22;9t",
	} {
		t.Run(fmt.Sprintf("%q", op), func(t *testing.T) {
			e := newTestTerminal(t, 80, 24)
			e.SetCallbacks(Callbacks{
				Title:    func(s string) { t.Errorf("unexpected title %q", s) },
				IconName: func(s string) { t.Errorf("unexpected icon name %q", s) },
			})
			writeAsync(t, e, op+"\x1b[5n")
			if got, want := readInputs(t, e, 5), "\x1b[?0n"; got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
			if size := e.Width() * e.Height(); size != 80*24 {
				t.Fatalf("window was resized to %d cells", size)
			}
		})
	}
}

func TestTitleStack(t *testing.T) {
	const push2, pop2 = "\x1b[22;2t", "\x1b[23;2t"
	tests := []struct {
		name  string
		input string
		icon  string
		title string
		// The callbacks fired, in order.
		calls []string
	}{
		{
			name:  "push and pop both",
			input: "\x1b]0;a\x07\x1b[22t\x1b]0;b\x07\x1b[23t",
			icon:  "a", title: "a",
			calls: []string{"title:a", "icon:a", "title:b", "icon:b", "title:a", "icon:a"},
		},
		{
			name:  "ps2 0 is both",
			input: "\x1b]0;a\x07\x1b[22;0t\x1b]0;b\x07\x1b[23;0t",
			icon:  "a", title: "a",
			calls: []string{"title:a", "icon:a", "title:b", "icon:b", "title:a", "icon:a"},
		},
		{
			name:  "icon name only",
			input: "\x1b]0;a\x07\x1b[22;1t\x1b]0;b\x07\x1b[23;1t",
			icon:  "a", title: "b",
			calls: []string{"title:a", "icon:a", "title:b", "icon:b", "icon:a"},
		},
		{
			name:  "title only",
			input: "\x1b]0;a\x07" + push2 + "\x1b]0;b\x07" + pop2,
			icon:  "b", title: "a",
			calls: []string{"title:a", "icon:a", "title:b", "icon:b", "title:a"},
		},
		{
			name:  "pop restores only what was pushed",
			input: "\x1b]0;a\x07" + push2 + "\x1b]0;b\x07\x1b[23t",
			icon:  "b", title: "a",
			calls: []string{"title:a", "icon:a", "title:b", "icon:b", "title:a"},
		},
		{
			name:  "pop of the other part restores nothing",
			input: "\x1b]0;a\x07" + push2 + "\x1b]0;b\x07\x1b[23;1t",
			icon:  "b", title: "b",
			calls: []string{"title:a", "icon:a", "title:b", "icon:b"},
		},
		{
			name:  "last in first out",
			input: "\x1b]2;a\x07" + push2 + "\x1b]2;b\x07" + push2 + "\x1b]2;c\x07" + pop2 + pop2,
			title: "a",
			calls: []string{"title:a", "title:b", "title:c", "title:b", "title:a"},
		},
		{
			name:  "pop empty stack",
			input: "\x1b]0;a\x07\x1b[23t\x1b[23;1t" + pop2,
			icon:  "a", title: "a",
			calls: []string{"title:a", "icon:a"},
		},
		{
			name:  "pop past the bottom",
			input: "\x1b]2;a\x07" + push2 + "\x1b]2;b\x07" + pop2 + pop2,
			title: "a",
			calls: []string{"title:a", "title:b", "title:a"},
		},
		{
			name: "oldest dropped when full",
			input: func() string {
				var sb strings.Builder
				for i := 1; i <= 11; i++ {
					fmt.Fprintf(&sb, "\x1b]2;t%d\x07%s", i, push2)
				}
				sb.WriteString("\x1b]2;cur\x07")
				for range 11 {
					sb.WriteString(pop2)
				}
				return sb.String()
			}(),
			title: "t2",
			calls: func() []string {
				calls := []string{}
				for i := 1; i <= 11; i++ {
					calls = append(calls, fmt.Sprintf("title:t%d", i))
				}
				calls = append(calls, "title:cur")
				for i := 11; i >= 2; i-- {
					calls = append(calls, fmt.Sprintf("title:t%d", i))
				}
				return calls
			}(),
		},
		{
			name:  "full reset clears the stack",
			input: "\x1b]2;a\x07" + push2 + "\x1b]2;b\x07\x1bc" + pop2,
			title: "b",
			calls: []string{"title:a", "title:b"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestTerminal(t, 80, 24)
			var calls []string
			e.SetCallbacks(Callbacks{
				Title:    func(s string) { calls = append(calls, "title:"+s) },
				IconName: func(s string) { calls = append(calls, "icon:"+s) },
			})
			if _, err := e.WriteString(tt.input); err != nil {
				t.Fatal(err)
			}
			if e.iconName != tt.icon || e.title != tt.title {
				t.Errorf("icon name %q, title %q, want %q, %q", e.iconName, e.title, tt.icon, tt.title)
			}
			if !slices.Equal(calls, tt.calls) {
				t.Errorf("callbacks %q, want %q", calls, tt.calls)
			}
		})
	}
}
