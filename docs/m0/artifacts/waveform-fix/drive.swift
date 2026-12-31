import AppKit
import CoreGraphics
import Foundation

let args = CommandLine.arguments
guard args.count >= 4 else {
    FileHandle.standardError.write(Data("usage: drive <binary> <trace-log> <mode: load|loadmotion>\n".utf8))
    exit(2)
}
let binary = args[1]
let logPath = args[2]
let mode = args[3]

let originalFront = NSWorkspace.shared.frontmostApplication
let fm = FileManager.default
if fm.fileExists(atPath: logPath) { try? fm.removeItem(atPath: logPath) }
fm.createFile(atPath: logPath, contents: nil)
let logHandle = try FileHandle(forWritingTo: URL(fileURLWithPath: logPath))

var env = ProcessInfo.processInfo.environment
env["VIVA_TRACE"] = "1"
let proc = Process()
proc.executableURL = URL(fileURLWithPath: binary)
proc.environment = env
proc.standardError = logHandle
proc.standardOutput = logHandle
try proc.run()
let pid = proc.processIdentifier
signal(SIGPIPE, SIG_IGN)

func windowInfo() -> [String: Any]? {
    let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
    for w in list {
        guard (w[kCGWindowOwnerPID as String] as? Int) == Int(pid) else { continue }
        guard (w[kCGWindowLayer as String] as? Int) == 0 else { continue }
        guard (w[kCGWindowIsOnscreen as String] as? Int) == 1 else { continue }
        return w
    }
    return nil
}

var win: [String: Any]? = nil
for _ in 0..<100 {
    if let w = windowInfo() { win = w; break }
    usleep(50_000)
}
guard let w = win, let b = w[kCGWindowBounds as String] as? [String: Any],
      let wx = b["X"] as? CGFloat, let wy = b["Y"] as? CGFloat,
      let ww = b["Width"] as? CGFloat, let wh = b["Height"] as? CGFloat else {
    FileHandle.standardError.write(Data("no on-screen window found\n".utf8))
    proc.terminate(); proc.waitUntilExit(); exit(1)
}
print("window-initial x=\(wx) y=\(wy) w=\(ww) h=\(wh) pid=\(pid)")
// The window animates open for a moment; read the settled frame before clicks.
usleep(1_500_000)
var sx = wx, sy = wy, sw = ww, sh = wh
if let settled = windowInfo(), let sb = settled[kCGWindowBounds as String] as? [String: Any],
   let x2 = sb["X"] as? CGFloat, let y2 = sb["Y"] as? CGFloat,
   let w2 = sb["Width"] as? CGFloat, let h2 = sb["Height"] as? CGFloat {
    sx = x2; sy = y2; sw = w2; sh = h2
}
print("window-settled x=\(sx) y=\(sy) w=\(sw) h=\(sh) pid=\(pid)")
let contentY = sy + (sh - 640.0)
func point(_ lx: CGFloat, _ ly: CGFloat) -> CGPoint { CGPoint(x: sx + lx, y: contentY + ly) }
func post(_ type: CGEventType, _ p: CGPoint) {
    if let e = CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: p, mouseButton: .left) {
        e.post(tap: .cghidEventTap)
    }
}
let src = CGEventSource(stateID: .hidSystemState)
func click(_ p: CGPoint) {
    post(.mouseMoved, p)
    usleep(80_000)
    if let d = CGEvent(mouseEventSource: src, mouseType: .leftMouseDown, mouseCursorPosition: p, mouseButton: .left) { d.post(tap: .cghidEventTap) }
    usleep(60_000)
    if let u = CGEvent(mouseEventSource: src, mouseType: .leftMouseUp, mouseCursorPosition: p, mouseButton: .left) { u.post(tap: .cghidEventTap) }
}

// Let the initial open/resize/focus frames settle.
usleep(300_000)
let button = point(800, 24)
print("click 载入演示数据 at \(button)")
click(button)
usleep(1_200_000)

if mode == "loadmotion" || mode == "full" {
    // Move the pointer over the plot at ~60 Hz (240 steps, ~16 ms each) so the
    // cursor/readout repaints exercise the full 200k ring and the retained chart.
    let start = Date()
    for i in 0..<240 {
        let t = CGFloat(i) / 239.0
        let lx = 80.0 + t * 800.0
        let ly = 378.0 + 60.0 * sin(CGFloat(i) * 0.25)
        post(.mouseMoved, point(lx, ly))
        let target = start.addingTimeInterval(Double(i) * 0.016)
        let delay = target.timeIntervalSinceNow
        if delay > 0 { usleep(useconds_t(delay * 1_000_000)) }
    }
    usleep(500_000)
}

if mode == "full" {
    // Wheel zoom in over the plot: 20 wheel events at ~16 ms cadence.
    let plot = point(504, 378)
    post(.mouseMoved, plot)
    usleep(80_000)
    let zstart = Date()
    for i in 0..<20 {
        if let e = CGEvent(scrollWheelEvent2Source: src, units: .pixel, wheelCount: 1, wheel1: -40, wheel2: 0, wheel3: 0) {
            e.location = plot
            e.post(tap: .cghidEventTap)
        }
        let target = zstart.addingTimeInterval(Double(i) * 0.016)
        let delay = target.timeIntervalSinceNow
        if delay > 0 { usleep(useconds_t(delay * 1_000_000)) }
    }
    usleep(400_000)
    // Pause, then drag right 120 px in 60 steps (~16 ms) to pan into history.
    click(point(586, 24))
    usleep(300_000)
    let dragStart = point(300, 378)
    post(.mouseMoved, dragStart)
    usleep(60_000)
    if let d = CGEvent(mouseEventSource: src, mouseType: .leftMouseDown, mouseCursorPosition: dragStart, mouseButton: .left) { d.post(tap: .cghidEventTap) }
    usleep(60_000)
    let pstart = Date()
    for i in 1...60 {
        let p = point(300 + CGFloat(i)*2, 378)
        if let m = CGEvent(mouseEventSource: src, mouseType: .leftMouseDragged, mouseCursorPosition: p, mouseButton: .left) { m.post(tap: .cghidEventTap) }
        let target = pstart.addingTimeInterval(Double(i) * 0.016)
        let delay = target.timeIntervalSinceNow
        if delay > 0 { usleep(useconds_t(delay * 1_000_000)) }
    }
    if let u = CGEvent(mouseEventSource: src, mouseType: .leftMouseUp, mouseCursorPosition: point(420, 378), mouseButton: .left) { u.post(tap: .cghidEventTap) }
    usleep(500_000)
}

// Give the last present callback time to flush.
usleep(500_000)
proc.terminate()
for _ in 0..<30 {
    if !proc.isRunning { break }
    usleep(50_000)
}
if proc.isRunning { proc.terminate() }
proc.waitUntilExit()
logHandle.closeFile()
// Restore whatever was frontmost before the measurement.
originalFront?.activate(options: [.activateIgnoringOtherApps])
print("done; log=\(logPath)")
