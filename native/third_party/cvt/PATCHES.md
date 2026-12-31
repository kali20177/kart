# KART local patches to charm.land/cvt

This directory is a vendored copy of `charm.land/cvt` **v1.1.0**, not an
independently maintained fork. It exists only to carry the minimal fix
described below until an upstream release includes it.

## Provenance

| Item | Value |
| --- | --- |
| Module | `charm.land/cvt` |
| Source | <https://github.com/charmbracelet/cvt> |
| Version | v1.1.0 (tag `v1.1.0`, annotated tag object `770ec767875007591df9baed6db51d1e65d983a4`) |
| Commit | `47f8fe90e81345a7170bc6dc8d9dbe85d5451f41` (2026-12-23 13:42:16 +0400, `v1.1.0`) |
| Copied from | Go module cache `charm.land/cvt@v1.1.0` on 2026-12-31 |
| License | Apache License 2.0 — see `LICENSE` and `NOTICE` (retained unmodified) |

Upstream `main` was checked on 2026-12-31 and was still at the same commit as
the v1.1.0 tag (`47f8fe9`); no fixed release or newer commit was available.
`go list -m -versions charm.land/cvt` lists only `v1.1.0`, `v1.0.1`, `v1.0.0`.

## Modified files and changes

Only `handlers.go` differs from upstream v1.1.0. A modification notice was
added at the top of the file (Apache-2.0 section 4(b)).

Bug: CSI `L` (IL) and CSI `M` (DL) called `e.scr.setCursorX(0, true)` after
inserting/deleting lines. `Screen.setCursorX` passes the current **absolute**
cursor row into `Screen.setCursor`, whose `margins=true` branch treats its `y`
argument as relative to the scroll top (`s.scroll.Min.Y + y`). With a scroll
region whose top margin is not row 1, the cursor row moved down by the top
margin (and was clamped to `Max.Y-1`). With top margin 0 the bug was hidden.
The same call also did not clear the emulator's pending-wrap (`atPhantom`)
state, so a character after IL/DL at the right margin wrapped first.

Fix: after a successful IL/DL, read the current row and call
`e.setCursor(e.scr.scroll.Min.X, y)`. `e.setCursor` takes absolute coordinates,
moves the cursor to the left margin on the same row, and clears the
pending-wrap state. Lines are not touched by this change; xterm and cvt's own
IL/DL tests expect the cursor to move to the left margin on the same row.

The upstream tests in this directory were not modified. They cover top
margin 0 only (`emulator_test.go`: `IL Simple Insert Line`,
`DL With Top/Bottom Scroll Regions`, `IL With Left/Right Scroll Regions`, ...),
which is why the bug was not caught upstream.

## Exact diff (relative to upstream v1.1.0 `handlers.go`)

```diff
--- a/handlers.go
+++ b/handlers.go
@@ -1,3 +1,7 @@
+// Modified by KART: the IL/DL handlers now move the cursor to the left margin
+// on the current row instead of re-applying the scroll-region top margin, and
+// clear the pending-wrap state. See PATCHES.md for the upstream version and
+// the exact diff.
 package cvt
 
 import (
@@ -748,8 +752,11 @@
 		// Insert Line [ansi.IL]
 		n := countParam(params)
 		if e.scr.InsertLine(n) {
-			// Move the cursor to the left margin.
-			e.scr.setCursorX(0, true)
+			// Move the cursor to the left margin on the same row. The row is
+			// already absolute, so it must not go through margin-relative
+			// positioning again. e.setCursor also clears the pending wrap.
+			_, y := e.scr.CursorPosition()
+			e.setCursor(e.scr.scroll.Min.X, y)
 		}
 		return true
 	})
@@ -758,10 +765,11 @@
 		// Delete Line [ansi.DL]
 		n := countParam(params)
 		if e.scr.DeleteLine(n) {
-			// If the line was deleted successfully, move the cursor to the
-			// left.
-			// Move the cursor to the left margin.
-			e.scr.setCursorX(0, true)
+			// Move the cursor to the left margin on the same row. The row is
+			// already absolute, so it must not go through margin-relative
+			// positioning again. e.setCursor also clears the pending wrap.
+			_, y := e.scr.CursorPosition()
+			e.setCursor(e.scr.scroll.Min.X, y)
 		}
 		return true
 	})
```

## KART wiring

`native/go.mod` pins the module version and redirects it locally:

```go
replace charm.land/cvt => ./third_party/cvt
```

KART regression tests (public `terminal.Kernel` seam) live in
`native/internal/terminal/kernel_test.go`:

- `TestILDLInOffsetScrollRegionCursorPosition` (offset top margins, IL/DL,
  counts, outside-region no-op, left/right margins)
- `TestILDLInScrollRegionClearsPendingWrap`
- `TestScrollRegionInsertAndDeleteLines` (content plus cursor assertions)

Upstream tests can be run from this directory with `go test ./...`; they passed
with the patch on 2026-12-31.

## Exit plan

When a cvt release contains an equivalent fix:

1. Bump the version in `native/go.mod` (`go get charm.land/cvt@vX.Y.Z`).
2. Remove the `replace` line and delete `native/third_party/cvt`.
3. Keep the KART regression tests in `internal/terminal/kernel_test.go` and
   run `go test ./...`, `go test -race ./internal/terminal/...`, `go vet ./...`,
   `go tool viva vet ./...` and `native/scripts/verify-terminal.sh`.

If upstream never accepts the change, keep this directory and the exact diff
above; the patch is two call sites in one file and is independent of KART
code. Do not add other upstream changes here without updating this file.
