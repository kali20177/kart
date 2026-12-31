// window-probe PID TIMEOUT_SECONDS
// Like native/scripts/window-ready.swift, plus the CGWindowNumber so a window
// screenshot can be tied to the exact on-screen window. Reads the WindowServer
// list (CGWindowListCopyWindowInfo), needs no screen-recording permission.
import CoreGraphics
import Foundation

let arguments = CommandLine.arguments
guard arguments.count >= 3, let pid = Int(arguments[1]), let timeout = Double(arguments[2]) else {
    FileHandle.standardError.write(Data("usage: window-probe PID TIMEOUT_SECONDS\n".utf8))
    exit(2)
}

let start = Date()
while Date().timeIntervalSince(start) < timeout {
    let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
    for window in list {
        guard (window[kCGWindowOwnerPID as String] as? Int) == pid else { continue }
        guard (window[kCGWindowLayer as String] as? Int) == 0 else { continue }
        guard (window[kCGWindowIsOnscreen as String] as? Int) == 1 else { continue }
        let bounds = window[kCGWindowBounds as String] as? [String: Any] ?? [:]
        let width = bounds["Width"] as? Double ?? 0
        let height = bounds["Height"] as? Double ?? 0
        let number = window[kCGWindowNumber as String] as? Int ?? 0
        let name = window[kCGWindowName as String] as? String ?? ""
        let elapsed = Date().timeIntervalSince(start) * 1000.0
        let escaped = name.replacingOccurrences(of: "\\", with: "\\\\").replacingOccurrences(of: "\"", with: "\\\"")
        print(String(format: "{\"probe_ready_ms\": %.2f, \"window_number\": %d, \"width\": %.1f, \"height\": %.1f, \"name\": \"%@\"}", elapsed, number, width, height, escaped))
        exit(0)
    }
    usleep(2000)
}
FileHandle.standardError.write(Data("no on-screen layer-0 window for pid \(pid) within \(timeout)s\n".utf8))
exit(1)
