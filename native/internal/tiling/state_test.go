package tiling_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kali20177/kart/native/internal/tiling"
)

func TestStateRoundTripKeepsRatiosClosedPanelsAndActiveBlock(t *testing.T) {
	l := tiling.Default()
	if !l.SetRatio("root", 0.63) || !l.SetRatio("right", 0.4) {
		t.Fatal("SetRatio failed")
	}
	l.Close(tiling.Waveform)
	l.SetActive(tiling.Terminal)

	data, err := l.EncodeState()
	if err != nil {
		t.Fatalf("EncodeState: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("state is not JSON: %v\n%s", err, data)
	}
	if raw["schemaVersion"] != float64(tiling.StateSchemaVersion) {
		t.Fatalf("schemaVersion = %v, want %d", raw["schemaVersion"], tiling.StateSchemaVersion)
	}
	if !strings.Contains(string(data), `"closed": true`) && !strings.Contains(string(data), `"closed":true`) {
		t.Fatalf("encoded state does not record the closed panel:\n%s", data)
	}

	got, err := tiling.DecodeState(data)
	if err != nil {
		t.Fatalf("DecodeState: %v\n%s", err, data)
	}
	if got.String() != l.String() {
		t.Fatalf("round-trip tree = %s, want %s", got.String(), l.String())
	}
	if got.Active() != tiling.Terminal {
		t.Fatalf("round-trip active = %q, want terminal", got.Active())
	}
	if r, _ := got.SplitRatio("root"); r != 0.63 {
		t.Fatalf("round-trip root ratio = %v, want 0.63", r)
	}
	if r, _ := got.SplitRatio("right"); r != 0.4 {
		t.Fatalf("round-trip right ratio = %v, want 0.4", r)
	}
	if !got.IsClosed(tiling.Waveform) || got.IsClosed(tiling.Terminal) {
		t.Fatalf("round-trip closed state wrong: %s", got.String())
	}
}

func TestStateFileIsWrittenAtomicallyAndLoadsBack(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "layout.json")
	l := tiling.Default()
	l.SetRatio("root", 0.7)
	l.Close(tiling.Terminal)
	if err := l.SaveFile(path); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "layout.json" {
		t.Fatalf("state directory after atomic save = %v, want only layout.json", entries)
	}
	if entries[0].IsDir() {
		t.Fatal("layout.json is a directory")
	}
	if info, err := os.Stat(path); err != nil || info.Size() == 0 {
		t.Fatalf("saved state file missing or empty: %v", err)
	}

	// Overwriting an existing state keeps the newest content.
	l.SetRatio("right", 0.3)
	if err := l.SaveFile(path); err != nil {
		t.Fatalf("second SaveFile: %v", err)
	}
	loaded, err := tiling.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if loaded.String() != l.String() || loaded.Active() != l.Active() {
		t.Fatalf("loaded = %s active=%q, want %s active=%q", loaded.String(), loaded.Active(), l.String(), l.Active())
	}
	if r, _ := loaded.SplitRatio("right"); r != 0.3 {
		t.Fatalf("loaded right ratio = %v, want 0.3", r)
	}
}

func TestLoadFileMissingFallsBackToDefaultWithoutError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "does", "not", "exist.json")
	loaded, err := tiling.LoadFile(path)
	if err != nil {
		t.Fatalf("missing state file returned error: %v", err)
	}
	if loaded.String() != tiling.Default().String() || loaded.Active() != tiling.Messages {
		t.Fatalf("missing file fallback = %s active=%q", loaded.String(), loaded.Active())
	}
}

func TestLoadFileCorruptOrInvalidFallsBackToDefaultAndReports(t *testing.T) {
	cases := map[string]string{
		"not json":       "{not-json",
		"empty":          "",
		"wrong schema":   `{"schemaVersion":99,"tree":{"kind":"leaf","panel":"messages"},"active":"messages"}`,
		"unknown panel":  `{"schemaVersion":1,"tree":{"kind":"leaf","panel":"bogus"},"active":"bogus"}`,
		"missing panel":  `{"schemaVersion":1,"tree":{"kind":"leaf","panel":"messages"},"active":"messages"}`,
		"zero ratio":     `{"schemaVersion":1,"tree":{"kind":"split","id":"root","axis":"horizontal","ratio":0,"first":{"kind":"leaf","panel":"messages"},"second":{"kind":"leaf","panel":"waveform"}},"active":"messages"}`,
		"ratio one":      `{"schemaVersion":1,"tree":{"kind":"split","id":"root","axis":"horizontal","ratio":1,"first":{"kind":"leaf","panel":"messages"},"second":{"kind":"leaf","panel":"waveform"}},"active":"messages"}`,
		"bad axis":       `{"schemaVersion":1,"tree":{"kind":"split","id":"root","axis":"diagonal","ratio":0.5,"first":{"kind":"leaf","panel":"messages"},"second":{"kind":"leaf","panel":"waveform"}},"active":"messages"}`,
		"no split id":    `{"schemaVersion":1,"tree":{"kind":"split","axis":"horizontal","ratio":0.5,"first":{"kind":"leaf","panel":"messages"},"second":{"kind":"leaf","panel":"waveform"}},"active":"messages"}`,
		"missing second": `{"schemaVersion":1,"tree":{"kind":"split","id":"root","axis":"horizontal","ratio":0.5,"first":{"kind":"leaf","panel":"messages"}},"active":"messages"}`,
		"bad kind":       `{"schemaVersion":1,"tree":{"kind":"grid"},"active":"messages"}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "layout.json")
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			loaded, err := tiling.LoadFile(path)
			if err == nil {
				t.Fatalf("LoadFile(%s) returned no error, want a diagnostic", name)
			}
			if loaded == nil || loaded.String() != tiling.Default().String() {
				t.Fatalf("LoadFile(%s) did not fall back to the default layout: %v", name, loaded)
			}
		})
	}
}

func TestDecodeRejectsDuplicatePanelsAndDuplicateSplitIDs(t *testing.T) {
	dupPanel := `{"schemaVersion":1,"tree":{"kind":"split","id":"root","axis":"horizontal","ratio":0.5,"first":{"kind":"leaf","panel":"messages"},"second":{"kind":"leaf","panel":"messages"}},"active":"messages"}`
	if _, err := tiling.DecodeState([]byte(dupPanel)); err == nil {
		t.Fatal("DecodeState accepted a duplicate panel")
	}
	dupID := `{"schemaVersion":1,"tree":{"kind":"split","id":"root","axis":"horizontal","ratio":0.5,"first":{"kind":"split","id":"root","axis":"vertical","ratio":0.5,"first":{"kind":"leaf","panel":"messages"},"second":{"kind":"leaf","panel":"waveform"}},"second":{"kind":"leaf","panel":"terminal"}},"active":"messages"}`
	if _, err := tiling.DecodeState([]byte(dupID)); err == nil {
		t.Fatal("DecodeState accepted a duplicate split ID")
	}
}

func TestDecodeNormalisesActiveToAVisiblePanel(t *testing.T) {
	// Persisted active points at a closed panel: the first visible panel wins.
	closedActive := `{"schemaVersion":1,"tree":{"kind":"split","id":"root","axis":"horizontal","ratio":0.55,"first":{"kind":"leaf","panel":"messages","closed":true},"second":{"kind":"split","id":"right","axis":"vertical","ratio":0.5,"first":{"kind":"leaf","panel":"waveform"},"second":{"kind":"leaf","panel":"terminal"}}},"active":"messages"}`
	l, err := tiling.DecodeState([]byte(closedActive))
	if err != nil {
		t.Fatalf("DecodeState: %v", err)
	}
	if l.Active() != tiling.Waveform {
		t.Fatalf("active = %q, want first visible panel waveform", l.Active())
	}
	// All closed: active becomes empty.
	allClosed := `{"schemaVersion":1,"tree":{"kind":"split","id":"root","axis":"horizontal","ratio":0.55,"first":{"kind":"leaf","panel":"messages","closed":true},"second":{"kind":"split","id":"right","axis":"vertical","ratio":0.5,"first":{"kind":"leaf","panel":"waveform","closed":true},"second":{"kind":"leaf","panel":"terminal","closed":true}}},"active":"terminal"}`
	l, err = tiling.DecodeState([]byte(allClosed))
	if err != nil {
		t.Fatalf("DecodeState(all closed): %v", err)
	}
	if l.Active() != "" {
		t.Fatalf("active = %q with every panel closed, want empty", l.Active())
	}
	if got := l.VisiblePanels(); len(got) != 0 {
		t.Fatalf("visible with all closed = %v", got)
	}
}

func TestSaveFileReportsUnwritablePath(t *testing.T) {
	dir := t.TempDir()
	// A regular file where a directory is needed makes both MkdirAll and the
	// temp file fail; the error must be reported, not swallowed.
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := tiling.Default().SaveFile(filepath.Join(blocker, "layout.json"))
	if err == nil {
		t.Fatal("SaveFile under a regular file returned nil error")
	}
	if errors.Is(err, os.ErrNotExist) {
		t.Fatalf("SaveFile error = %v, want a write failure", err)
	}
}
