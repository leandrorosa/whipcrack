import Accelerate

/// Turns samples into the 19 bars of the classic analyzer.
final class Spectrum {
    static let barCount = 19
    static let height: Float = 16

    private(set) var bars = [Float](repeating: 0, count: barCount)
    private(set) var peaks = [Float](repeating: 0, count: barCount)
    private let setup = vDSP_DFT_zop_CreateSetup(nil, vDSP_Length(AudioTap.sampleCount), .FORWARD)!
    private let window = vDSP.window(
        ofType: Float.self, usingSequence: .hanningDenormalized, count: AudioTap.sampleCount, isHalfWindow: false)

    deinit { vDSP_DFT_DestroySetup(setup) }

    func update(_ samples: [Float], sampleRate: Double) {
        let count = samples.count
        let input = vDSP.multiply(samples, window)
        let zeros = [Float](repeating: 0, count: count)
        var real = zeros, imaginary = zeros
        vDSP_DFT_Execute(setup, input, zeros, &real, &imaginary)

        let binWidth = sampleRate / Double(count)
        for bar in 0..<Self.barCount {
            let low = max(1, Int(Self.edge(bar) / binWidth))
            let high = min(count / 2, max(low + 1, Int(Self.edge(bar + 1) / binWidth)))
            var loudest: Float = 0
            for bin in low..<high { loudest = max(loudest, hypot(real[bin], imaginary[bin])) }
            // A full-scale sine reaches count / 4 after the Hann window.
            let decibels = 20 * log10(max(loudest / Float(count / 4), 1e-6))
            let level = min(max((decibels + 60) / 50, 0), 1) * Self.height
            bars[bar] = max(level, bars[bar] - 1)
            peaks[bar] = max(bars[bar], peaks[bar] - 0.25)
        }
    }

    static func edge(_ bar: Int) -> Double {
        50 * pow(16000 / 50, Double(bar) / Double(barCount))
    }
}
