package tiling_test

import (
	"testing"

	"github.com/kali20177/kart/native/internal/tiling"
)

// The benchmark area matches the prototype's tiling area at the default
// 960x640 window: 960 wide, 588 high below the 52px toolbar.
var benchArea = tiling.Rect{X: 0, Y: 52, W: 960, H: 588}

func BenchmarkGeometryDefault(b *testing.B) {
	l := tiling.Default()
	b.ReportAllocs()
	for b.Loop() {
		_ = l.Geometry(benchArea, tiling.DividerThickness)
	}
}

func BenchmarkDragRatio(b *testing.B) {
	l := tiling.Default()
	b.ReportAllocs()
	for b.Loop() {
		_ = l.DragRatio("root", 0.55, 37, 960, tiling.DividerThickness)
	}
}

func BenchmarkDragStepAndGeometry(b *testing.B) {
	l := tiling.Default()
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		ratio := l.DragRatio("root", 0.55, float64(i%400-200), 960, tiling.DividerThickness)
		l.SetRatio("root", ratio)
		_ = l.Geometry(benchArea, tiling.DividerThickness)
	}
}
