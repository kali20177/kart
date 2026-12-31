package cvt

import "testing"

// TestDamage checks that every cell a write changes is touched, on both the
// fast emulator and the reference one.
func TestDamage(t *testing.T) {
	tests := []struct {
		name  string
		setup string
		input string
	}{
		{
			name:  "full reset",
			setup: "abc\r\ndef",
			input: "\x1bc",
		},
		{
			name:  "alternate screen entered again",
			setup: "\x1b[?1049habc",
			input: "\x1b[?1049l\x1b[?1049h",
		},
		{
			name:  "print over second half of wide character",
			setup: "a世b\x1b[3G",
			input: "x",
		},
		{
			name:  "erase first half of wide character",
			setup: "a世b\x1b[2G",
			input: "\x1b[X",
		},
		{
			name:  "insert before wide character",
			setup: "a世b\x1b[2G",
			input: "\x1b[@",
		},
		{
			name:  "delete inside wide character",
			setup: "a世b\x1b[3G",
			input: "\x1b[P",
		},
		{
			name:  "scroll wide character across left margin",
			setup: "\x1b[3Ha世bcd\x1b[?69h\x1b[3;6s",
			input: "\x1b[S",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, e := range []*Emulator{newTestTerminal(t, 6, 3), newReferenceEmulator(6, 3)} {
				_, _ = e.WriteString(tt.setup)
				before := snapshotScreen(e)
				e.scr.ClearTouched()
				_, _ = e.WriteString(tt.input)
				if missed := untouchedChanges(e, before); len(missed) > 0 {
					t.Errorf("reference %v: cells %v changed but were not touched", e.scr.reference, missed)
				}
			}
		})
	}
}
