import AppKit

/// Keeps the windows stuck together the way Winamp does.
@MainActor
final class Dock {
    nonisolated static let reach: CGFloat = 10
    var windows: [NSWindow] = []

    /// Follows the mouse until the button goes up. The first window carries every window attached to it.
    func drag(_ window: NSWindow, from event: NSEvent) {
        let visible = windows.filter(\.isVisible)
        let group = window === windows.first ? attached(to: window, among: visible) : [window]
        let origins = group.map(\.frame.origin)
        let start = window.frame
        let mouse = NSEvent.mouseLocation
        let others = visible.filter { !group.contains($0) }.map(\.frame)

        while let next = window.nextEvent(matching: [.leftMouseDragged, .leftMouseUp]), next.type != .leftMouseUp {
            let now = NSEvent.mouseLocation
            let target = start.offsetBy(dx: now.x - mouse.x, dy: now.y - mouse.y)
            let snapped = Self.snap(target, to: others, screen: window.screen?.visibleFrame)
            for (member, origin) in zip(group, origins) {
                member.setFrameOrigin(CGPoint(x: origin.x + snapped.x - start.minX, y: origin.y + snapped.y - start.minY))
            }
        }
    }

    private func attached(to window: NSWindow, among visible: [NSWindow]) -> [NSWindow] {
        var group = [window]
        var index = 0
        while index < group.count {
            let frame = group[index].frame
            group += visible.filter { !group.contains($0) && Self.touches($0.frame, frame) }
            index += 1
        }
        return group
    }

    nonisolated static func touches(_ a: CGRect, _ b: CGRect) -> Bool {
        a.insetBy(dx: -1, dy: -1).intersects(b)
    }

    nonisolated static func snap(_ frame: CGRect, to others: [CGRect], screen: CGRect?) -> CGPoint {
        var xs: [CGFloat] = [], ys: [CGFloat] = []
        let near = frame.insetBy(dx: -reach, dy: -reach)
        for other in others where near.intersects(other) {
            xs += [other.minX, other.maxX, other.minX - frame.width, other.maxX - frame.width]
            ys += [other.minY, other.maxY, other.minY - frame.height, other.maxY - frame.height]
        }
        if let screen {
            xs += [screen.minX, screen.maxX - frame.width]
            ys += [screen.minY, screen.maxY - frame.height]
        }
        func closest(_ value: CGFloat, _ edges: [CGFloat]) -> CGFloat {
            guard let edge = edges.min(by: { abs($0 - value) < abs($1 - value) }), abs(edge - value) <= reach else { return value }
            return edge
        }
        return CGPoint(x: closest(frame.minX, xs), y: closest(frame.minY, ys))
    }
}
