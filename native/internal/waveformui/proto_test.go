package waveformui_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"github.com/kali20177/kart/native/internal/waveform"
	"github.com/kali20177/kart/native/internal/waveformui"
)

const demoNow = 1_710_000_000_000.0

func openProto(t *testing.T) (*waveformui.Proto, *headless.Session) {
	t.Helper()
	proto := waveformui.New()
	session, err := headless.Open(waveformui.NewConfig(proto), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return proto, session
}

func frame(t *testing.T, session *headless.Session) {
	t.Helper()
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
}

func mustAccess(t *testing.T, session *headless.Session, name string) gfx.Rect {
	t.Helper()
	node, ok := session.AccessByName(name)
	if !ok {
		var labels []string
		for _, n := range session.Access() {
			labels = append(labels, string(n.Role)+":"+n.Label)
		}
		t.Fatalf("accessibility node %q not found; have %v", name, labels)
	}
	return node.Bounds
}

func mustCheckbox(t *testing.T, session *headless.Session, name string) (checked bool) {
	t.Helper()
	node, ok := session.AccessByRole(gfx.RoleCheckbox, name)
	if !ok {
		var labels []string
		for _, n := range session.Access() {
			if n.Role == gfx.RoleCheckbox {
				labels = append(labels, n.Label)
			}
		}
		t.Fatalf("checkbox %q not found; checkboxes=%v", name, labels)
	}
	return node.Checked
}

func clickControl(t *testing.T, session *headless.Session, label string) {
	t.Helper()
	b := mustAccess(t, session, label)
	if err := session.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	for i := 0; i < 2; i++ {
		frame(t, session)
	}
}

func checkClean(t *testing.T, session *headless.Session) {
	t.Helper()
	if err := session.CheckStrict(); err != nil {
		t.Fatal(err)
	}
	if problems := headless.CheckLayout(session.Snapshot()); len(problems) > 0 {
		t.Fatalf("layout problems: %+v", problems)
	}
}

// demoLines builds n lines of the three labelled channels used across tests.
func demoLines(n int) []byte {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "Sin:%.4f,Cos:%.4f,Pressure:%.3f\n",
			math.Sin(float64(i)/40.0)*10,
			math.Cos(float64(i)/55.0)*5,
			1000+float64(i%97))
	}
	return []byte(sb.String())
}

// ingestDemo feeds total samples in batches of 1000 lines at the wire clock.
func ingestDemo(t *testing.T, p *waveformui.Proto, total int) {
	t.Helper()
	for start := 0; start < total; start += 1000 {
		n := 1000
		if start+n > total {
			n = total - start
		}
		var sb strings.Builder
		for i := start; i < start+n; i++ {
			fmt.Fprintf(&sb, "Sin:%.4f,Cos:%.4f,Pressure:%.3f\n",
				math.Sin(float64(i)/40.0)*10,
				math.Cos(float64(i)/55.0)*5,
				1000+float64(i%97))
		}
		p.Ingest([]byte(sb.String()), demoNow)
	}
}

func TestPrototypeEmptyState(t *testing.T) {
	_, session := openProto(t)
	if !session.HasText("空数据：尚未收到可解析的采样") {
		t.Fatalf("empty-state title missing; texts=%v", session.Texts())
	}
	if !session.HasText("每行一个或多个数字") {
		t.Fatalf("empty-state hint missing; texts=%v", session.Texts())
	}
	if _, ok := session.AccessByName("波形图"); ok {
		t.Fatal("chart control declared while there is no data")
	}
	if !session.HasText("状态：实时跟随") || !session.HasText("点数：0 / 200000  丢弃：0") {
		t.Fatalf("status line missing; texts=%v", session.Texts())
	}
	checkClean(t, session)
}

func TestParseErrorEmptyStateAndCounts(t *testing.T) {
	proto, session := openProto(t)
	proto.SetLinePrefix(">")
	proto.Ingest([]byte(">Temp:28.05,mark\nlog line\n"), demoNow)
	frame(t, session)

	if got := proto.Issues(); got.Rejected != 1 || got.UnmarkedLines != 1 || got.LastRejected != ">Temp:28.05,mark" {
		t.Fatalf("issues=%+v, want rejected=1 unmarked=1 last=line", got)
	}
	if !session.HasText("解析错误：没有可绘制的波形数据") {
		t.Fatalf("parse-error empty title missing; texts=%v", session.Texts())
	}
	if !session.HasText("被拒 1 行，未命中标记 1 行，截断 0 行") {
		t.Fatalf("parse-error counts missing; texts=%v", session.Texts())
	}
	if !session.HasText("最近被拒：>Temp:28.05,mark") {
		t.Fatalf("last rejected line missing; texts=%v", session.Texts())
	}
	if !session.HasText("解析问题：被拒 1 行，未命中标记 1 行") {
		t.Fatalf("toolbar parse issue summary missing; texts=%v", session.Texts())
	}
	if _, ok := session.AccessByName("波形图"); ok {
		t.Fatal("chart declared while no sample was accepted")
	}
	checkClean(t, session)

	// A valid marked line creates the chart while the issue counters stay.
	proto.Ingest([]byte(">Temp:28.10\n"), demoNow+10)
	frame(t, session)
	if _, ok := session.AccessByName("波形图"); !ok {
		t.Fatalf("chart control missing after valid sample; texts=%v", session.Texts())
	}
	if session.HasText("解析错误：没有可绘制的波形数据") {
		t.Fatalf("parse-error empty state still painted with data; texts=%v", session.Texts())
	}
	if !session.HasText("点数：1 / 200000  丢弃：0") {
		t.Fatalf("sample count missing; texts=%v", session.Texts())
	}
	if !session.HasText("解析问题：被拒 1 行，未命中标记 1 行") {
		t.Fatalf("issue summary disappeared with data; texts=%v", session.Texts())
	}
	checkClean(t, session)
}

func TestUnmarkedMarkerEmptyState(t *testing.T) {
	proto, session := openProto(t)
	proto.SetLinePrefix(">")
	proto.Ingest([]byte("plain log line\n"), demoNow)
	frame(t, session)
	if !session.HasText("未匹配到标记行：没有可绘制的波形数据") {
		t.Fatalf("unmarked empty title missing; texts=%v", session.Texts())
	}
	if !session.HasText("被拒 0 行，未命中标记 1 行，截断 0 行") {
		t.Fatalf("unmarked count missing; texts=%v", session.Texts())
	}
	checkClean(t, session)
}

func TestChannelAutoDetectionAndLabels(t *testing.T) {
	proto, session := openProto(t)
	proto.Ingest([]byte("Sin:0.5,Cos:0.86\n"), demoNow)
	frame(t, session)

	if names := proto.ChannelNames(); len(names) != 2 || names[0] != "Sin" || names[1] != "Cos" {
		t.Fatalf("channel names=%v, want [Sin Cos]", names)
	}
	if !mustCheckbox(t, session, "通道 Sin") || !mustCheckbox(t, session, "通道 Cos") {
		t.Fatal("auto-detected channel checkboxes are not checked by default")
	}
	if _, ok := session.AccessByRole(gfx.RoleCheckbox, "通道 CH3"); ok {
		t.Fatal("CH3 checkbox exists with only two channels")
	}
	if !session.HasText("点数：1 / 200000  丢弃：0") || !session.HasText("窗口：5000 点") {
		t.Fatalf("channel/status texts missing; texts=%v", session.Texts())
	}
	checkClean(t, session)

	// An unlabelled 4-value line expands to four channels with CHn fallback
	// names; the newly added channels have NaN for the earlier sample.
	proto.Ingest([]byte("1,2,3,4\n"), demoNow+10)
	frame(t, session)
	if names := proto.ChannelNames(); len(names) != 4 || names[0] != "Sin" || names[1] != "Cos" || names[2] != "CH3" || names[3] != "CH4" {
		t.Fatalf("shown labels=%v, want [Sin Cos CH3 CH4]", names)
	}
	for _, label := range []string{"通道 Sin", "通道 Cos", "通道 CH3", "通道 CH4"} {
		if !mustCheckbox(t, session, label) {
			t.Fatalf("checkbox %s should be checked", label)
		}
	}
	snap := proto.Snapshot()
	if len(snap.Channels) != 4 || !math.IsNaN(snap.Channels[2][0]) || snap.Channels[2][1] != 3 || snap.Channels[3][1] != 4 {
		t.Fatalf("expanded channel snapshot=%v", snap.Channels)
	}
	if !session.HasText("点数：2 / 200000  丢弃：0") {
		t.Fatalf("sample count after expansion wrong; texts=%v", session.Texts())
	}
	checkClean(t, session)
}

func TestDemoButtonAnd200kRing(t *testing.T) {
	proto, session := openProto(t)
	clickControl(t, session, "载入演示数据")
	if proto.Buffer().Len() != 200000 || proto.Buffer().Dropped() != 0 {
		t.Fatalf("demo buffer len=%d dropped=%d, want 200000/0", proto.Buffer().Len(), proto.Buffer().Dropped())
	}
	if !session.HasText("点数：200000 / 200000  丢弃：0") {
		t.Fatalf("full-ring count missing; texts=%v", session.Texts())
	}
	if len(proto.ChannelNames()) != 3 {
		t.Fatalf("demo channels=%v, want 3", proto.ChannelNames())
	}
	checkClean(t, session)

	clickControl(t, session, "追加数据")
	if proto.Buffer().Len() != 200000 || proto.Buffer().Dropped() != 1000 {
		t.Fatalf("after append len=%d dropped=%d, want 200000/1000", proto.Buffer().Len(), proto.Buffer().Dropped())
	}
	if !session.HasText("点数：200000 / 200000  丢弃：1000") {
		t.Fatalf("dropped count missing; texts=%v", session.Texts())
	}
}

func TestArrivalClockThroughPrototype(t *testing.T) {
	proto, session := openProto(t)
	proto.SetClock(waveform.WireClockConfig{Domain: waveform.ClockDomainArrival})
	proto.Ingest([]byte("1\n"), 1000)
	proto.Ingest([]byte("2\n"), 1000)
	proto.Ingest([]byte("3\n"), 500) // backwards arrival stays monotonic
	frame(t, session)
	snap := proto.Snapshot()
	if len(snap.X) != 3 || snap.X[0] != 1000 || snap.X[1] != 1001 || snap.X[2] != 1002 {
		t.Fatalf("arrival X=%v, want [1000 1001 1002]", snap.X)
	}
}

func TestDemoDataValuesChannelsAndAnchorPreserved(t *testing.T) {
	proto := waveformui.New()
	proto.LoadDemoData()
	snap := proto.Snapshot()
	if len(snap.X) != waveform.DefaultMaxHistoryPoints || len(snap.Channels) != 3 {
		t.Fatalf("demo snapshot len=%d channels=%d, want 200000/3", len(snap.X), len(snap.Channels))
	}
	if labels := proto.ChannelNames(); len(labels) != 3 || labels[0] != "Sin" || labels[1] != "Cos" || labels[2] != "Pressure" {
		t.Fatalf("demo labels=%v", labels)
	}
	if got := snap.Labels; len(got) != 3 || got[0] != "Sin" || got[1] != "Cos" || got[2] != "Pressure" {
		t.Fatalf("demo buffer labels=%v", got)
	}
	var prev float64
	for i, x := range snap.X {
		if i > 0 && !(x > prev) {
			t.Fatalf("demo X not strictly increasing at %d: %v -> %v", i, prev, x)
		}
		prev = x
	}
	if snap.X[0] <= demoNow {
		t.Fatalf("demo first X=%v, want after base epoch %v", snap.X[0], demoNow)
	}
	checks := []struct {
		idx             int
		sin, cos, press float64
	}{
		{0, 0, 30, 1013},
		{100, 19.757, 28.453, 1016.585},
		{199500, 40.147, -26.636, 1400}, // isolated spike
		{199501, 40.054, -26.68, 1009.16},
		{199999, -41.365, -12.757, 1009.426},
	}
	for _, c := range checks {
		if got := snap.Channels[0][c.idx]; got != c.sin {
			t.Fatalf("Sin[%d]=%v, want %v", c.idx, got, c.sin)
		}
		if got := snap.Channels[1][c.idx]; got != c.cos {
			t.Fatalf("Cos[%d]=%v, want %v", c.idx, got, c.cos)
		}
		if got := snap.Channels[2][c.idx]; got != c.press {
			t.Fatalf("Pressure[%d]=%v, want %v", c.idx, got, c.press)
		}
	}

	// A later text batch keeps the demo labels and continues after the demo X
	// anchor even when its arrival timestamp is the same fixed demo base.
	lastDemoX := snap.X[len(snap.X)-1]
	r := proto.Ingest([]byte("Sin:1,Cos:2,Pressure:3\n"), demoNow)
	if len(r.Xs) != 1 || !(r.Xs[0] > lastDemoX) {
		t.Fatalf("text ingest after demo X=%v, want > %v", r.Xs, lastDemoX)
	}
	after := proto.Snapshot()
	if len(after.X) != waveform.DefaultMaxHistoryPoints || proto.Buffer().Dropped() != 1 {
		t.Fatalf("after ingest len=%d dropped=%d, want 200000/1", len(after.X), proto.Buffer().Dropped())
	}
	last := len(after.X) - 1
	if after.Channels[0][last] != 1 || after.Channels[1][last] != 2 || after.Channels[2][last] != 3 {
		t.Fatalf("after ingest last samples=%v/%v/%v, want 1/2/3", after.Channels[0][last], after.Channels[1][last], after.Channels[2][last])
	}
}
