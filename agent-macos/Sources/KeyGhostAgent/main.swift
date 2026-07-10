import ApplicationServices
import AppKit
import CoreGraphics
import Darwin
import Foundation

struct Modifiers: Encodable {
    let shift: Bool
    let control: Bool
    let option: Bool
    let command: Bool
    let capsLock: Bool
    let fn: Bool

    init(flags: CGEventFlags) {
        shift = flags.contains(.maskShift)
        control = flags.contains(.maskControl)
        option = flags.contains(.maskAlternate)
        command = flags.contains(.maskCommand)
        capsLock = flags.contains(.maskAlphaShift)
        fn = flags.contains(.maskSecondaryFn)
    }
}

struct KeyGhostEvent: Encodable {
    let version: Int
    let type: String
    let seq: Int64
    let sessionId: String
    let source: String
    let keyCode: Int?
    let label: String?
    let modifiers: Modifiers?
    let isRepeat: Bool?
    let timestampMs: Int64

    init(type: String, seq: Int64, sessionId: String, keyCode: Int? = nil, label: String? = nil, modifiers: Modifiers? = nil, isRepeat: Bool? = nil) {
        self.version = 1
        self.type = type
        self.seq = seq
        self.sessionId = sessionId
        self.source = "macos-agent"
        self.keyCode = keyCode
        self.label = label
        self.modifiers = modifiers
        self.isRepeat = isRepeat
        self.timestampMs = Int64(Date().timeIntervalSince1970 * 1000)
    }
}

final class Agent {
    private let socketPath: String
    private let sessionId = "kg-\(UUID().uuidString)"
    private var seq: Int64 = 0
    private var output: SocketWriter?
    private let encoder = JSONEncoder()

    init(socketPath: String) {
        self.socketPath = socketPath
    }

    func run() throws {
        output = try connectUnixSocket(path: socketPath)

        if !requestAccessibilityPermission() {
            send(type: "permissionDenied")
            startHeartbeat()
            openAccessibilitySettings()
            RunLoop.current.run()
            return
        }

        send(type: "agentReady")
        startHeartbeat()
        try startEventTap()
        RunLoop.current.run()
    }

    private func nextSeq() -> Int64 {
        seq += 1
        return seq
    }

    @discardableResult
    private func send(type: String, keyCode: Int? = nil, label: String? = nil, modifiers: Modifiers? = nil, isRepeat: Bool? = nil) -> Bool {
        let event = KeyGhostEvent(
            type: type,
            seq: nextSeq(),
            sessionId: sessionId,
            keyCode: keyCode,
            label: label,
            modifiers: modifiers,
            isRepeat: isRepeat
        )
        do {
            let data = try encoder.encode(event)
            try output?.writeLine(data)
            return true
        } catch {
            fputs("keyghost-agent: encode/send failed: \(error)\n", stderr)
            Foundation.exit(1)
        }
    }

    private func startHeartbeat() {
        Timer.scheduledTimer(withTimeInterval: 1.0, repeats: true) { [weak self] _ in
            self?.send(type: "heartbeat")
        }
    }

    private func startEventTap() throws {
        let mask =
            (1 << CGEventType.keyDown.rawValue) |
            (1 << CGEventType.keyUp.rawValue) |
            (1 << CGEventType.flagsChanged.rawValue)

        guard let tap = CGEvent.tapCreate(
            tap: .cgSessionEventTap,
            place: .headInsertEventTap,
            options: .listenOnly,
            eventsOfInterest: CGEventMask(mask),
            callback: eventTapCallback,
            userInfo: UnsafeMutableRawPointer(Unmanaged.passUnretained(self).toOpaque())
        ) else {
            throw AgentError.eventTapUnavailable
        }

        let source = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, tap, 0)
        CFRunLoopAddSource(CFRunLoopGetCurrent(), source, .commonModes)
        CGEvent.tapEnable(tap: tap, enable: true)
    }

    fileprivate func handle(type: CGEventType, event: CGEvent) {
        let keyCode = Int(event.getIntegerValueField(.keyboardEventKeycode))
        let flags = event.flags
        let repeatValue = event.getIntegerValueField(.keyboardEventAutorepeat) != 0
        let eventType: String
        switch type {
        case .keyDown:
            eventType = "keyDown"
        case .keyUp:
            eventType = "keyUp"
        case .flagsChanged:
            eventType = "flagsChanged"
        default:
            return
        }
        send(
            type: eventType,
            keyCode: keyCode,
            label: keyLabel(keyCode),
            modifiers: Modifiers(flags: flags),
            isRepeat: repeatValue
        )
    }
}

private func isAccessibilityTrusted(prompt: Bool) -> Bool {
    let options = [kAXTrustedCheckOptionPrompt.takeUnretainedValue() as String: prompt] as CFDictionary
    return AXIsProcessTrustedWithOptions(options)
}

private func requestAccessibilityPermission() -> Bool {
    return isAccessibilityTrusted(prompt: true)
}

private func openAccessibilitySettings() {
    let urls = [
        "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility",
        "x-apple.systempreferences:com.apple.preference.security?Privacy"
    ]
    for raw in urls {
        if let url = URL(string: raw), NSWorkspace.shared.open(url) {
            return
        }
    }
}

enum AgentError: Error {
    case eventTapUnavailable
    case socketConnectFailed(String)
    case socketWriteFailed(String)
}

final class SocketWriter {
    private let fd: Int32

    init(fd: Int32) {
        self.fd = fd
    }

    deinit {
        close(fd)
    }

    func writeLine(_ data: Data) throws {
        var line = data
        line.append(0x0A)
        try line.withUnsafeBytes { rawBuffer in
            guard let baseAddress = rawBuffer.baseAddress else {
                return
            }
            var remaining = rawBuffer.count
            var offset = 0
            while remaining > 0 {
                let written = Darwin.write(fd, baseAddress.advanced(by: offset), remaining)
                if written < 0 {
                    throw AgentError.socketWriteFailed(String(cString: strerror(errno)))
                }
                if written == 0 {
                    throw AgentError.socketWriteFailed("write returned 0")
                }
                remaining -= written
                offset += written
            }
        }
    }
}

private func eventTapCallback(proxy: CGEventTapProxy, type: CGEventType, event: CGEvent, refcon: UnsafeMutableRawPointer?) -> Unmanaged<CGEvent>? {
    if let refcon {
        let agent = Unmanaged<Agent>.fromOpaque(refcon).takeUnretainedValue()
        agent.handle(type: type, event: event)
    }
    return Unmanaged.passUnretained(event)
}

private func keyLabel(_ keyCode: Int) -> String {
    let labels: [Int: String] = [
        0: "A",
        8: "C",
        11: "B",
        49: "Space",
        55: "Command",
        56: "Shift",
        60: "Shift",
        54: "Command"
    ]
    return labels[keyCode] ?? "Key \(keyCode)"
}

private func connectUnixSocket(path: String) throws -> SocketWriter {
    let fd = socket(AF_UNIX, SOCK_STREAM, 0)
    if fd < 0 {
        throw AgentError.socketConnectFailed("socket() failed")
    }

    var addr = sockaddr_un()
    addr.sun_family = sa_family_t(AF_UNIX)
    let maxPathLength = MemoryLayout.size(ofValue: addr.sun_path)
    guard path.utf8.count < maxPathLength else {
        close(fd)
        throw AgentError.socketConnectFailed("socket path is too long")
    }

    _ = withUnsafeMutablePointer(to: &addr.sun_path) { pointer in
        path.withCString { source in
            strncpy(UnsafeMutableRawPointer(pointer).assumingMemoryBound(to: CChar.self), source, maxPathLength)
        }
    }

    let result = withUnsafePointer(to: &addr) { pointer -> Int32 in
        pointer.withMemoryRebound(to: sockaddr.self, capacity: 1) { sockaddrPointer in
            connect(fd, sockaddrPointer, socklen_t(MemoryLayout<sockaddr_un>.size))
        }
    }

    if result != 0 {
        close(fd)
        throw AgentError.socketConnectFailed("connect() failed for \(path)")
    }
    return SocketWriter(fd: fd)
}

private func parseSocketPath() -> String? {
    let args = CommandLine.arguments
    for idx in args.indices {
        if args[idx] == "--socket", idx + 1 < args.count {
            return args[idx + 1]
        }
    }
    return nil
}

if CommandLine.arguments.contains("--check-accessibility") {
    let trusted = isAccessibilityTrusted(prompt: false)
    print(trusted ? "trusted" : "untrusted")
    exit(trusted ? 0 : 1)
}

guard let socketPath = parseSocketPath() else {
    fputs("usage: keyghost-agent --socket /tmp/keyghost.sock [--check-accessibility]\n", stderr)
    exit(2)
}

signal(SIGPIPE, SIG_IGN)

do {
    try Agent(socketPath: socketPath).run()
} catch {
    fputs("keyghost-agent: \(error)\n", stderr)
    exit(1)
}
