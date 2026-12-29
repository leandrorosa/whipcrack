import Foundation
import OSAKit

struct MusicError: Error {
    let code: Int
    let message: String
}

/// Runs the handlers of Music.applescript on one background queue.
final class MusicClient: @unchecked Sendable {
    typealias Reply = @MainActor (Result<NSAppleEventDescriptor, MusicError>) -> Void

    private let queue = DispatchQueue(label: "music")
    private let script: OSAScript
    private let lock = NSLock()
    private var latest: [String: [Any]] = [:]

    init(source: String) {
        // The shared language instance is not safe to use off the main thread.
        let instance = OSALanguageInstance(language: OSALanguage(forName: "AppleScript")!)
        script = OSAScript(source: source, from: nil, languageInstance: instance, using: [])
    }

    func call(_ handler: String, _ arguments: [Any] = [], reply: Reply? = nil) {
        queue.async { self.execute(handler, arguments, reply) }
    }

    /// Drops older queued calls to the same handler, so slider drags do not pile up.
    func callLatest(_ handler: String, _ arguments: [Any], reply: Reply? = nil) {
        lock.withLock { latest[handler] = arguments }
        queue.async {
            guard let arguments = self.lock.withLock({ self.latest.removeValue(forKey: handler) }) else { return }
            self.execute(handler, arguments, reply)
        }
    }

    private func execute(_ handler: String, _ arguments: [Any], _ reply: Reply?) {
        var info: NSDictionary?
        let answer = script.executeHandler(withName: handler, arguments: arguments, error: &info)
        let outcome: Result<NSAppleEventDescriptor, MusicError>
        if let answer {
            outcome = .success(answer)
        } else {
            let error = MusicError(
                code: info?[OSAScriptErrorNumberKey] as? Int ?? 0,
                message: info?[OSAScriptErrorMessageKey] as? String ?? "unknown error")
            NSLog("Music %@ failed: %d %@", handler, error.code, error.message)
            outcome = .failure(error)
        }
        if let reply {
            DispatchQueue.main.async { reply(outcome) }
        }
    }
}

extension NSAppleEventDescriptor {
    var items: [NSAppleEventDescriptor] {
        numberOfItems == 0 ? [] : (1...numberOfItems).compactMap { atIndex($0) }
    }

    var lines: [String] {
        (stringValue ?? "").components(separatedBy: "\u{1F}")
    }
}
