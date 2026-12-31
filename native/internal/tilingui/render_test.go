//go:build vivahead

package tilingui_test

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/headless"

	"github.com/kali20177/kart/native/internal/tilingui"
)

// openProtoRender opens the real prototype page with the offscreen renderer
// (available on macOS only in a vivahead build) at a chosen render scale.
func openProtoRender(t *testing.T, statePath string, scale int) (*tilingui.Proto, *headless.Session) {
	t.Helper()
	proto := tilingui.New(statePath)
	session, err := headless.Open(tilingui.NewConfig(proto), nil, headless.Options{Scale: float64(scale)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return proto, session
}

// artifactPath returns where a verification screenshot belongs. Scripts set
// KART_ARTIFACT_DIR (e.g. docs/m0/artifacts/ticket-02) so evidence survives the
// test run; a plain `go test` keeps it in the test's temp dir.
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

// decodePNG decodes a screenshot and reports its size and distinct colours.
func decodePNG(t *testing.T, path string) (width, height, colours int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("screenshot %s: %v", path, err)
	}
	if len(data) < 8_000 {
		t.Fatalf("screenshot %s is only %d bytes; expected a painted window", path, len(data))
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("screenshot %s is not a PNG: %v", path, err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("screenshot %s cannot be decoded: %v", path, err)
	}
	seen := map[uint32]struct{}{}
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y && len(seen) < 64; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			seen[uint32(r)<<16|uint32(g)<<8|uint32(b)^uint32(a)] = struct{}{}
		}
	}
	return config.Width, config.Height, len(seen)
}

// differingPixels counts pixels that differ between two images of the same size.
func differingPixels(a, b *image.RGBA) int {
	if a.Bounds() != b.Bounds() {
		return -1
	}
	count := 0
	bounds := a.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r1, g1, b1, _ := a.At(x, y).RGBA()
			r2, g2, b2, _ := b.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 {
				count++
			}
		}
	}
	return count
}

// TestRenderedWalkthroughSavesEvidence drives the visible page through the
// ticket's states and saves real PNGs: initial layout, divider dragged, view
// closed, view reopened, empty state, modal open and modal closed. It also
// checks that each state changes pixels, so the model changes are actually
// painted.
func TestRenderedWalkthroughSavesEvidence(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "layout.json")
	_, session := openProtoRender(t, statePath, 1)

	type shot struct {
		file     string
		img      *image.RGBA
		distinct int
	}
	take := func(name string) shot {
		t.Helper()
		if session.Transitioning() {
			if err := session.Rest(); err != nil {
				t.Fatal(err)
			}
		}
		if err := session.Frame(); err != nil {
			t.Fatal(err)
		}
		path := artifactPath(t, name)
		if err := session.Screenshot(path); err != nil {
			t.Fatal(err)
		}
		w, h, colours := decodePNG(t, path)
		if w != tilingui.WindowWidth || h != tilingui.WindowHeight {
			t.Fatalf("%s is %dx%d, want %dx%d at scale 1", name, w, h, tilingui.WindowWidth, tilingui.WindowHeight)
		}
		if colours < 8 {
			t.Fatalf("%s has only %d distinct colours; it looks blank", name, colours)
		}
		img, err := session.Image()
		if err != nil {
			t.Fatal(err)
		}
		return shot{file: path, img: img, distinct: colours}
	}

	initial := take("01-initial.png")
	if !session.HasText("活动块：消息") {
		t.Fatalf("initial active text missing; texts=%v", session.Texts())
	}

	// Drag the root divider 100px right: the painted frame must change.
	root, _ := mustAccess(t, session, "调整消息与右侧分区的大小")
	x, y := center(root)
	drag(t, session, x, y, 100, 0)
	dragged := take("02-dragged.png")
	if changed := differingPixels(initial.img, dragged.img); changed < 2000 {
		t.Fatalf("dragging the divider changed only %d pixels; the layout was not repainted", changed)
	}

	// Close waveform: it disappears and terminal fills the right column.
	click(t, session, "写入波形数据")
	click(t, session, "关闭波形")
	closed := take("03-waveform-closed.png")
	if changed := differingPixels(dragged.img, closed.img); changed < 8000 {
		t.Fatalf("closing waveform changed only %d pixels", changed)
	}
	if session.HasText("业务数据：1 条") {
		t.Fatalf("closed waveform data still painted; texts=%v", session.Texts())
	}

	// Reopen: waveform is painted again with its data, above terminal.
	click(t, session, "重开波形")
	reopened := take("04-waveform-reopened.png")
	if changed := differingPixels(closed.img, reopened.img); changed < 8000 {
		t.Fatalf("reopening waveform changed only %d pixels", changed)
	}
	if !session.HasText("业务数据：1 条") {
		t.Fatalf("reopened waveform data not painted; texts=%v", session.Texts())
	}

	// Empty state after closing all three views.
	click(t, session, "关闭消息")
	click(t, session, "关闭波形")
	click(t, session, "关闭终端")
	empty := take("05-empty-state.png")
	if !session.HasText("当前没有打开的视图") {
		t.Fatalf("empty state not painted; texts=%v", session.Texts())
	}
	if changed := differingPixels(reopened.img, empty.img); changed < 20000 {
		t.Fatalf("empty state changed only %d pixels", changed)
	}

	// Modal over the page: the backdrop dims the content behind it.
	click(t, session, "重开消息")
	click(t, session, "重置布局")
	click(t, session, "关于平铺")
	modal := take("06-modal-open.png")
	if changed := differingPixels(initial.img, modal.img); changed < 5000 {
		t.Fatalf("opening the modal changed only %d pixels from the default layout", changed)
	}
	if err := session.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := focusedLabel(t, session); got != "关于平铺" {
		t.Fatalf("after Escape focus = %q, want 关于平铺", got)
	}
	afterModal := take("07-modal-closed.png")
	if changed := differingPixels(modal.img, afterModal.img); changed < 5000 {
		t.Fatalf("closing the modal changed only %d pixels", changed)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems at the end of the walkthrough: %+v", problems)
	}
}
