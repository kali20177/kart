// window-ready PID TIMEOUT_SECONDS
//
// Polls the WindowServer's on-screen window list until a layer-0 window owned
// by PID appears, then prints one JSON line with the time since this probe
// started and the window's bounds. Exits 1 on timeout. Reading this list needs
// no screen-recording permission; it sees the window the compositor shows,
// not the app's first Paint callback.
//
// Compile: swiftc -O -o build/window-ready native/scripts/window-ready.swift
import CoreGraphics
import Foundation

let arguments = CommandLine.arguments
guard arguments.count >= 3, let pid = Int(arguments[1]), let timeout = Double(arguments[2]) else {
    FileHandle.standardError.write(Data("usage: window-ready PID TIMEOUT_SECONDS\n".utf8))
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
        let name = window[kCGWindowName as String] as? String ?? ""
        let elapsed = Date().timeIntervalSince(start) * 1000.0
        let escaped = name.replacingOccurrences(of: "\\", with: "\\\\").replacingOccurrences(of: "\"", with: "\\\"")
        print(String(format: "{\"probe_ready_ms\": %.2f, \"width\": %.1f, \"height\": %.1f, \"name\": \"%@\"}", elapsed, width, height, escaped))
        exit(0)
    }
    usleep(2000)
}
FileHandle.standardError.write(Data("no on-screen layer-0 window for pid \(pid) within \(timeout)s\n".utf8))
exit(1)
