import AppKit
import CoreAudio

/// Copies the audio that Music plays, so the spectrum can show it.
final class AudioTap: @unchecked Sendable {
    static let sampleCount = 1024

    private let lock = NSLock()
    private var ring = [Float](repeating: 0, count: sampleCount)
    private var head = 0
    private var tap = AudioObjectID(kAudioObjectUnknown)
    private var device = AudioObjectID(kAudioObjectUnknown)
    private var proc: AudioDeviceIOProcID?
    private var retryAfter = Date.distantPast
    private(set) var sampleRate = 48000.0

    var samples: [Float] {
        lock.withLock { Array(ring[head...] + ring[..<head]) }
    }

    func start() {
        guard proc == nil, Date() > retryAfter else { return }
        retryAfter = Date().addingTimeInterval(3)
        guard let pid = NSRunningApplication.runningApplications(withBundleIdentifier: "com.apple.Music")
            .first?.processIdentifier, let process = Self.audioProcess(pid) else { return }

        let description = CATapDescription(stereoMixdownOfProcesses: [process])
        description.isPrivate = true
        description.name = "AppleAmp"
        guard check(AudioHardwareCreateProcessTap(description, &tap), "create tap") else { return stop() }
        readSampleRate()

        let aggregate: [String: Any] = [
            kAudioAggregateDeviceNameKey: "AppleAmp",
            kAudioAggregateDeviceUIDKey: UUID().uuidString,
            kAudioAggregateDeviceIsPrivateKey: true,
            kAudioAggregateDeviceTapAutoStartKey: true,
            kAudioAggregateDeviceTapListKey: [[
                kAudioSubTapUIDKey: description.uuid.uuidString,
                kAudioSubTapDriftCompensationKey: true,
            ]],
        ]
        guard check(AudioHardwareCreateAggregateDevice(aggregate as CFDictionary, &device), "create device"),
              check(AudioDeviceCreateIOProcIDWithBlock(&proc, device, DispatchQueue(label: "tap"), { [weak self] _, input, _, _, _ in
                  self?.store(input)
              }), "create reader"),
              check(AudioDeviceStart(device, proc), "start device") else { return stop() }
    }

    func stop() {
        if let proc {
            AudioDeviceStop(device, proc)
            AudioDeviceDestroyIOProcID(device, proc)
        }
        if device != kAudioObjectUnknown { AudioHardwareDestroyAggregateDevice(device) }
        if tap != kAudioObjectUnknown { AudioHardwareDestroyProcessTap(tap) }
        proc = nil
        device = AudioObjectID(kAudioObjectUnknown)
        tap = AudioObjectID(kAudioObjectUnknown)
        lock.withLock { ring = [Float](repeating: 0, count: Self.sampleCount) }
    }

    private func store(_ input: UnsafePointer<AudioBufferList>) {
        let buffers = UnsafeMutableAudioBufferListPointer(UnsafeMutablePointer(mutating: input))
        guard let first = buffers.first, let bytes = first.mData else { return }
        let channels = Int(first.mNumberChannels)
        let samples = bytes.assumingMemoryBound(to: Float.self)
        let frames = Int(first.mDataByteSize) / MemoryLayout<Float>.size / channels
        lock.withLock {
            for frame in 0..<frames {
                var sum: Float = 0
                for channel in 0..<channels { sum += samples[frame * channels + channel] }
                ring[head] = sum / Float(channels)
                head = (head + 1) % Self.sampleCount
            }
        }
    }

    private func readSampleRate() {
        var address = AudioObjectPropertyAddress(
            mSelector: kAudioTapPropertyFormat, mScope: kAudioObjectPropertyScopeGlobal,
            mElement: kAudioObjectPropertyElementMain)
        var format = AudioStreamBasicDescription()
        var size = UInt32(MemoryLayout.size(ofValue: format))
        if check(AudioObjectGetPropertyData(tap, &address, 0, nil, &size, &format), "read format") {
            sampleRate = format.mSampleRate
        }
    }

    private static func audioProcess(_ pid: pid_t) -> AudioObjectID? {
        var address = AudioObjectPropertyAddress(
            mSelector: kAudioHardwarePropertyTranslatePIDToProcessObject, mScope: kAudioObjectPropertyScopeGlobal,
            mElement: kAudioObjectPropertyElementMain)
        var pid = pid
        var process = AudioObjectID(kAudioObjectUnknown)
        var size = UInt32(MemoryLayout.size(ofValue: process))
        let status = AudioObjectGetPropertyData(
            AudioObjectID(kAudioObjectSystemObject), &address, UInt32(MemoryLayout.size(ofValue: pid)), &pid, &size, &process)
        return status == noErr && process != kAudioObjectUnknown ? process : nil
    }

    private func check(_ status: OSStatus, _ step: String) -> Bool {
        if status != noErr { NSLog("Audio tap could not %@: %d", step, status) }
        return status == noErr
    }
}
