package waveform_test

import (
	"math"
	"strings"
	"testing"

	"github.com/kali20177/kart/native/internal/waveform"
)

func floats(got, want []float64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if math.IsNaN(want[i]) {
			if !math.IsNaN(got[i]) {
				return false
			}
			continue
		}
		if !almost(got[i], want[i]) {
			return false
		}
	}
	return true
}

func checkChannels(t *testing.T, got, want [][]float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("channels = %d (%v), want %d (%v)", len(got), got, len(want), want)
	}
	for i := range want {
		if !floats(got[i], want[i]) {
			t.Fatalf("channel %d = %v, want %v (all=%v)", i, got[i], want[i], got)
		}
	}
}

func nonNaN(t *testing.T, perChannel [][]float64) []float64 {
	t.Helper()
	var out []float64
	for _, ch := range perChannel {
		for _, v := range ch {
			if !math.IsNaN(v) {
				out = append(out, v)
			}
		}
	}
	return out
}

func TestParseTextSamplesSingleValueLines(t *testing.T) {
	r := waveform.ParseTextSamples([]byte("12.3\n"), "", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{12.3}})
	if r.Remainder != "" {
		t.Fatalf("remainder=%q", r.Remainder)
	}
	r = waveform.ParseTextSamples([]byte("1\n2\n3\n"), "", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{1, 2, 3}})
}

func TestParseTextSamplesMultiChannelSeparatorsAndNewlines(t *testing.T) {
	r := waveform.ParseTextSamples([]byte("1,2\n3,4\n"), "", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{1, 3}, {2, 4}})

	r = waveform.ParseTextSamples([]byte("1 2 3\n4;5;6\n"), "", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{1, 4}, {2, 5}, {3, 6}})

	r = waveform.ParseTextSamples([]byte("1\r\n2\r3\n"), "", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{1, 2, 3}})
}

func TestParseTextSamplesNumberFormats(t *testing.T) {
	r := waveform.ParseTextSamples([]byte("-1.5 +2 .25 3e-2\n"), "", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{-1.5}, {2}, {0.25}, {0.03}})

	r = waveform.ParseTextSamples([]byte("12abc\n"), "", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{}})

	// Other malformed / non-finite tokens are rejected without becoming samples.
	for _, token := range []string{"12abc", "1.2.3", "1e", "+", "-", ".", "NaN", "Infinity", "1e999", "0x10"} {
		r = waveform.ParseTextSamples([]byte(token+"\n"), "", nil, waveform.ParseOptions{})
		if got := nonNaN(t, r.PerChannel); len(got) != 0 {
			t.Fatalf("token %q parsed as %v, want rejected", token, got)
		}
	}
}

func TestParseTextSamplesAutoChannelCount(t *testing.T) {
	r := waveform.ParseTextSamples([]byte("1,2\n"), "", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{1}, {2}})

	r = waveform.ParseTextSamples([]byte("hello\n\n12\n"), "", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{12}})

	r = waveform.ParseTextSamples([]byte("1,2,3,4\n"), "", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{1}, {2}, {3}, {4}})
}

func TestParseTextSamplesCarryoverAcrossCalls(t *testing.T) {
	r1 := waveform.ParseTextSamples([]byte("12."), "", nil, waveform.ParseOptions{})
	checkChannels(t, r1.PerChannel, [][]float64{{}})
	if r1.Remainder != "12." {
		t.Fatalf("remainder=%q, want 12.", r1.Remainder)
	}
	r2 := waveform.ParseTextSamples([]byte("5\n"), r1.Remainder, nil, waveform.ParseOptions{})
	checkChannels(t, r2.PerChannel, [][]float64{{12.5}})
	if r2.Remainder != "" {
		t.Fatalf("remainder=%q, want empty", r2.Remainder)
	}
	r := waveform.ParseTextSamples([]byte("42"), "", nil, waveform.ParseOptions{})
	if r.Remainder != "42" {
		t.Fatalf("remainder=%q, want 42", r.Remainder)
	}
}

func TestParseTextSamplesEmptyAndCarryoverRetention(t *testing.T) {
	r := waveform.ParseTextSamples([]byte{}, "12", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{}})
	if r.Remainder != "12" {
		t.Fatalf("remainder=%q, want 12", r.Remainder)
	}
}

func TestParseTextSamplesLabelledChannels(t *testing.T) {
	idx := map[string]int{}
	r := waveform.ParseTextSamples([]byte("Sin:0.5,Cos:0.86\n"), "", idx, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{0.5}, {0.86}})
	if idx["Sin"] != 0 || idx["Cos"] != 1 {
		t.Fatalf("label index = %v", idx)
	}

	idx = map[string]int{}
	r1 := waveform.ParseTextSamples([]byte("Cos:0.86,Sin:0.5\n"), "", idx, waveform.ParseOptions{})
	checkChannels(t, r1.PerChannel, [][]float64{{0.86}, {0.5}})
	r2 := waveform.ParseTextSamples([]byte("Sin:0.7,Cos:0.9\n"), "", idx, waveform.ParseOptions{})
	checkChannels(t, r2.PerChannel, [][]float64{{0.9}, {0.7}})

	idx = map[string]int{}
	r1 = waveform.ParseTextSamples([]byte("A:1\n"), "", idx, waveform.ParseOptions{})
	checkChannels(t, r1.PerChannel, [][]float64{{1}})
	r2 = waveform.ParseTextSamples([]byte("B:2\n"), "", idx, waveform.ParseOptions{})
	if len(r2.PerChannel) != 2 {
		t.Fatalf("channels=%d, want 2", len(r2.PerChannel))
	}
	if !math.IsNaN(r2.PerChannel[0][0]) || r2.PerChannel[1][0] != 2 {
		t.Fatalf("r2 = %v, want channel 0 NaN and channel 1 = 2", r2.PerChannel)
	}
	if len(idx) != 2 {
		t.Fatalf("label map size=%d, want 2", len(idx))
	}

	idx = map[string]int{}
	_, _ = 0, idx
	waveform.ParseTextSamples([]byte("Old:1\n"), "", idx, waveform.ParseOptions{})
	waveform.ParseTextSamples([]byte("New:2\n"), "", idx, waveform.ParseOptions{})
	if idx["New"] != 1 || idx["Old"] != 0 {
		t.Fatalf("label index after rename = %v", idx)
	}

	idx = map[string]int{}
	waveform.ParseTextSamples([]byte("A:1,B:2\n"), "", idx, waveform.ParseOptions{})
	r = waveform.ParseTextSamples([]byte("10,20\n"), "", idx, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{10}, {20}})

	idx = map[string]int{}
	r = waveform.ParseTextSamples([]byte("Temp:12abc\n"), "", idx, waveform.ParseOptions{})
	if got := nonNaN(t, r.PerChannel); len(got) != 0 {
		t.Fatalf("invalid labelled token produced %v", got)
	}

	// A nil label index makes every token positional.
	r = waveform.ParseTextSamples([]byte("Sin:0.5,Cos:0.86\n"), "", nil, waveform.ParseOptions{})
	checkChannels(t, r.PerChannel, [][]float64{{0.5}, {0.86}})
}

const logW25Q64 = "[INF][    444] flash_demo(Dev::W25Q64&) at /Users/x/bsp_demo.cpp:71 [W25Q64] detected JEDEC 0xef4017, 8 MB, 128 blocks, 2048 sectors, 32768 pages\n"
const logI2C = "[INF][     41] i2c_scan(HAL::STM32F1xx::I2C_t&) at /Users/x/bsp_demo.cpp:28 [I2C] scan complete, 1 device(s)\n"

func TestParseTextSamplesLooseModeLogPollution(t *testing.T) {
	idx := map[string]int{}
	r := waveform.ParseTextSamples([]byte(logW25Q64), "", idx, waveform.ParseOptions{})
	if got := nonNaN(t, r.PerChannel); !floats(got, []float64{8, 128, 2048, 32768}) {
		t.Fatalf("loose log numbers = %v, want [8 128 2048 32768]", got)
	}
}

func TestParseTextSamplesMarkerMode(t *testing.T) {
	marker := waveform.ParseOptions{LinePrefix: ">"}

	t.Run("only marker lines become data; logs are skipped", func(t *testing.T) {
		idx := map[string]int{}
		r := waveform.ParseTextSamples([]byte(logW25Q64+">Temp:28.05,Pressure:1016.67\n"+logI2C+">Temp:28.10,Pressure:1016.70\n"), "", idx, marker)
		if len(r.Rejected) != 0 {
			t.Fatalf("rejected=%v", r.Rejected)
		}
		checkChannels(t, r.PerChannel, [][]float64{{28.05, 28.1}, {1016.67, 1016.7}})
		if idx["Temp"] != 0 || idx["Pressure"] != 1 {
			t.Fatalf("label index=%v", idx)
		}
	})

	t.Run("prefix itself is not data", func(t *testing.T) {
		r := waveform.ParseTextSamples([]byte(">Temp:28.05\n"), "", map[string]int{}, marker)
		checkChannels(t, r.PerChannel, [][]float64{{28.05}})
	})

	t.Run("marker must be first printable content: leading whitespace is text", func(t *testing.T) {
		r := waveform.ParseTextSamples([]byte("  >Temp:28.05\n"), "", map[string]int{}, marker)
		if got := nonNaN(t, r.PerChannel); len(got) != 0 {
			t.Fatalf("indented marker produced %v", got)
		}
		if r.UnmarkedLines != 1 {
			t.Fatalf("unmarked=%d, want 1", r.UnmarkedLines)
		}
	})

	t.Run("leading tab is not skipped as noise", func(t *testing.T) {
		r := waveform.ParseTextSamples([]byte("\t>Temp:1\n"), "", map[string]int{}, marker)
		if got := nonNaN(t, r.PerChannel); len(got) != 0 {
			t.Fatalf("tab-indented marker produced %v", got)
		}
		if r.UnmarkedLines != 1 {
			t.Fatalf("unmarked=%d, want 1", r.UnmarkedLines)
		}
	})

	t.Run("non-printable frame residue before marker still matches", func(t *testing.T) {
		frameTail := "\x03\x00\x00\x00\x52\x02\x00\x00\x30\x05\x02\x08"
		r := waveform.ParseTextSamples([]byte(frameTail+">Temp:26.6,Pressure:1015.3\n"), "", map[string]int{}, marker)
		if len(r.Rejected) != 0 {
			t.Fatalf("rejected=%v", r.Rejected)
		}
		checkChannels(t, r.PerChannel, [][]float64{{26.6}, {1015.3}})
	})

	t.Run("printable text before marker means a log line", func(t *testing.T) {
		r := waveform.ParseTextSamples([]byte("x>1,2\n"), "", map[string]int{}, marker)
		if len(r.Rejected) != 0 {
			t.Fatalf("rejected=%v", r.Rejected)
		}
		if got := nonNaN(t, r.PerChannel); len(got) != 0 {
			t.Fatalf("x>1,2 produced %v", got)
		}
		if r.UnmarkedLines != 1 {
			t.Fatalf("unmarked=%d, want 1", r.UnmarkedLines)
		}
	})

	t.Run("invalid token rejects the whole marked line", func(t *testing.T) {
		r := waveform.ParseTextSamples([]byte(">Temp:28.05,mark\n>Temp:28.10\n"), "", map[string]int{}, marker)
		if len(r.Rejected) != 1 || r.Rejected[0] != ">Temp:28.05,mark" {
			t.Fatalf("rejected=%v", r.Rejected)
		}
		checkChannels(t, r.PerChannel, [][]float64{{28.1}})
	})

	t.Run("empty payload after prefix is rejected", func(t *testing.T) {
		r := waveform.ParseTextSamples([]byte(">\n"), "", map[string]int{}, marker)
		if len(r.Rejected) != 1 || r.Rejected[0] != ">" {
			t.Fatalf("rejected=%v", r.Rejected)
		}
		if got := nonNaN(t, r.PerChannel); len(got) != 0 {
			t.Fatalf("produced %v", got)
		}
	})

	t.Run("marked log prose is rejected and visible", func(t *testing.T) {
		r := waveform.ParseTextSamples([]byte(">sensor read failed, retrying in 500 ms\n"), "", map[string]int{}, marker)
		if len(r.Rejected) != 1 {
			t.Fatalf("rejected=%v, want 1", r.Rejected)
		}
		if got := nonNaN(t, r.PerChannel); len(got) != 0 {
			t.Fatalf("produced %v", got)
		}
	})

	t.Run("unmarked line count separates missed markers from rejected lines", func(t *testing.T) {
		r := waveform.ParseTextSamples([]byte(logW25Q64+" >Temp:28.05\n"+logI2C), "", map[string]int{}, marker)
		if r.UnmarkedLines != 3 {
			t.Fatalf("unmarked=%d, want 3", r.UnmarkedLines)
		}
		if len(r.Rejected) != 0 {
			t.Fatalf("rejected=%v, want none", r.Rejected)
		}
		if got := nonNaN(t, r.PerChannel); len(got) != 0 {
			t.Fatalf("produced %v", got)
		}
	})

	t.Run("loose mode never reports unmarked lines", func(t *testing.T) {
		r := waveform.ParseTextSamples([]byte("log 1 2 3\n"), "", map[string]int{}, waveform.ParseOptions{})
		if r.UnmarkedLines != 0 {
			t.Fatalf("unmarked=%d, want 0", r.UnmarkedLines)
		}
	})

	t.Run("marked half line across batches still parses", func(t *testing.T) {
		idx := map[string]int{}
		first := waveform.ParseTextSamples([]byte(">Temp:2"), "", idx, marker)
		if got := nonNaN(t, first.PerChannel); len(got) != 0 {
			t.Fatalf("first produced %v", got)
		}
		second := waveform.ParseTextSamples([]byte("8.05,Pressure:1016.67\n"), first.Remainder, idx, marker)
		checkChannels(t, second.PerChannel, [][]float64{{28.05}, {1016.67}})
	})
}

func TestParseTextSamplesCarryoverLimit(t *testing.T) {
	r := waveform.ParseTextSamples([]byte(strings.Repeat("x", waveform.MaxRemainder+1)), "", nil, waveform.ParseOptions{})
	if !r.RemainderTruncated || r.Remainder != "" {
		t.Fatalf("over limit: truncated=%v remainder=%q", r.RemainderTruncated, r.Remainder)
	}
	r = waveform.ParseTextSamples([]byte(strings.Repeat("x", waveform.MaxRemainder)), "", nil, waveform.ParseOptions{})
	if r.RemainderTruncated || len(r.Remainder) != waveform.MaxRemainder {
		t.Fatalf("at limit: truncated=%v len=%d", r.RemainderTruncated, len(r.Remainder))
	}
	first := waveform.ParseTextSamples([]byte(strings.Repeat("y", waveform.MaxRemainder+10)), "", nil, waveform.ParseOptions{})
	if first.Remainder != "" {
		t.Fatalf("remainder=%q after truncation", first.Remainder)
	}
	second := waveform.ParseTextSamples([]byte("1,2\n"), first.Remainder, nil, waveform.ParseOptions{})
	checkChannels(t, second.PerChannel, [][]float64{{1}, {2}})

	// The limit counts UTF-16 code units like the old TS implementation: a
	// CJK character is one unit, an emoji is two.
	exact := strings.Repeat("中", waveform.MaxRemainder)
	r = waveform.ParseTextSamples([]byte(exact), "", nil, waveform.ParseOptions{})
	if r.RemainderTruncated || len([]rune(r.Remainder)) != waveform.MaxRemainder {
		t.Fatalf("CJK at limit truncated=%v", r.RemainderTruncated)
	}
	over := strings.Repeat("😀", waveform.MaxRemainder/2+1)
	r = waveform.ParseTextSamples([]byte(over), "", nil, waveform.ParseOptions{})
	if !r.RemainderTruncated || r.Remainder != "" {
		t.Fatalf("emoji over UTF-16 limit: truncated=%v remainderLen=%d", r.RemainderTruncated, len(r.Remainder))
	}
}
