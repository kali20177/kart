//go:build vivahead

package m0probeui_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/headless"

	"github.com/kali20177/kart/native/internal/m0probeui"
)

func artifactPath(t *testing.T, name string) string {
	t.Helper()
	dir := os.Getenv("KART_ARTIFACT_DIR")
	if dir == "" {
		dir = t.TempDir()
	} else if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, name)
}

func TestHeadlessCombinedPageScreenshot(t *testing.T) {
	proto := m0probeui.New()
	defer proto.Close()
	session, err := headless.Open(m0probeui.NewConfig(proto), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if session.Transitioning() {
		if err := session.Rest(); err != nil {
			t.Fatal(err)
		}
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	topPath := artifactPath(t, "m0probe-page-top.png")
	if err := session.Screenshot(topPath); err != nil {
		t.Fatal(err)
	}
	topData, err := os.ReadFile(topPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(topData) < 4_000 {
		t.Fatalf("top screenshot only %d bytes", len(topData))
	}
	for _, text := range []string{
		"消息 5000（含 8192 B 折叠帧）· 波形 200k×3 · 终端 5000 行",
	} {
		if !session.HasText(text) {
			t.Fatalf("page text %q missing; texts=%v", text, session.Texts())
		}
	}

	// Mid-list screenshot after a virtual scroll jump; the visible message
	// rows must change while only the visible window is painted.
	proto.ScrollTo(2500)
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if proto.DrawnRows() > 60 {
		t.Fatalf("virtual list drew %d rows", proto.DrawnRows())
	}
	midPath := artifactPath(t, "m0probe-page-row-2500.png")
	if err := session.Screenshot(midPath); err != nil {
		t.Fatal(err)
	}
	midData, err := os.ReadFile(midPath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(topData, midData) {
		t.Fatal("screenshot did not change after scrolling the message list to row 2500")
	}
}
