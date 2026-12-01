package player

import (
	"math"
	"sync"

	"github.com/gopxl/beep"
)

// SpectrumBands is the number of frequency bands exposed by the audio visualizer.
const SpectrumBands = 28

const fftSize = 512

// SpectrumAnalyzer computes a smoothed 28-band frequency spectrum from live PCM audio.
type SpectrumAnalyzer struct {
	mu    sync.Mutex
	buf   [fftSize]float64
	pos   int
	bands [SpectrumBands]float64

	hann [fftSize]float64
	real [fftSize]float64
	imag [fftSize]float64
}

// NewSpectrumAnalyzer creates a SpectrumAnalyzer with a precomputed Hann window.
func NewSpectrumAnalyzer() *SpectrumAnalyzer {
	a := &SpectrumAnalyzer{}
	for i := 0; i < fftSize; i++ {
		a.hann[i] = 0.5 * (1 - math.Cos(2*math.Pi*float64(i)/float64(fftSize-1)))
	}
	return a
}

// Feed ingests stereo PCM samples and updates the frequency bands when a window fills.
func (a *SpectrumAnalyzer) Feed(samples [][2]float64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	for _, s := range samples {
		a.buf[a.pos] = (s[0] + s[1]) * 0.5
		a.pos++
		if a.pos == fftSize {
			a.computeLocked()
			a.pos = 0
		}
	}
}

// Bands returns a snapshot of the normalized [0, 1] frequency band levels.
func (a *SpectrumAnalyzer) Bands() [SpectrumBands]float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.bands
}

// Reset zeroes all buffered samples and band levels.
func (a *SpectrumAnalyzer) Reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.buf = [fftSize]float64{}
	a.pos = 0
	a.bands = [SpectrumBands]float64{}
}

// bandBinEdges maps 28 bands logarithmically across FFT bins 1..185 (~86 Hz to ~16 kHz at 44.1 kHz).
var bandBinEdges = [SpectrumBands + 1]int{
	1, 2, 3, 4, 5, 6, 7, 8,
	10, 12, 14, 17, 20, 24, 28, 33,
	39, 46, 54, 64, 76, 90, 106, 125,
	145, 165, 175, 180, 186,
}

func (a *SpectrumAnalyzer) computeLocked() {
	for i := 0; i < fftSize; i++ {
		a.real[i] = a.buf[i] * a.hann[i]
		a.imag[i] = 0
	}

	fftInPlace(&a.real, &a.imag)

	var raw [SpectrumBands]float64
	for b := 0; b < SpectrumBands; b++ {
		start := bandBinEdges[b]
		end := bandBinEdges[b+1]
		if end <= start {
			end = start + 1
		}
		var sum float64
		for k := start; k < end; k++ {
			mag := math.Hypot(a.real[k], a.imag[k]) / float64(fftSize/2)
			sum += mag
		}
		avg := sum / float64(end-start)
		tilt := 1.0 + 1.5*(float64(b)/float64(SpectrumBands-1))

		// Perceptual compression + mild treble tilt so radio streams fill the bar height nicely.
		level := math.Log1p(avg*tilt*48.0) / math.Log1p(48.0*0.35)
		if level > 1 {
			level = 1
		} else if level < 0 {
			level = 0
		}
		raw[b] = level
	}

	// Light 3-tap spatial smoothing across neighboring bands for a fluid wave shape.
	for b := 0; b < SpectrumBands; b++ {
		smoothed := raw[b] * 0.60
		if b > 0 {
			smoothed += raw[b-1] * 0.20
		} else {
			smoothed += raw[b] * 0.20
		}
		if b+1 < SpectrumBands {
			smoothed += raw[b+1] * 0.20
		} else {
			smoothed += raw[b] * 0.20
		}

		prev := a.bands[b]
		if smoothed > prev {
			a.bands[b] = prev*0.40 + smoothed*0.60
		} else {
			a.bands[b] = prev*0.84 + smoothed*0.16
		}
	}
}

func fftInPlace(re, im *[fftSize]float64) {
	// Bit-reversal permutation.
	j := 0
	for i := 1; i < fftSize; i++ {
		bit := fftSize >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}

	// Iterative Cooley-Tukey butterflies.
	for size := 2; size <= fftSize; size <<= 1 {
		half := size >> 1
		angleStep := -2 * math.Pi / float64(size)
		wStepRe := math.Cos(angleStep)
		wStepIm := math.Sin(angleStep)

		for start := 0; start < fftSize; start += size {
			wRe, wIm := 1.0, 0.0
			for k := 0; k < half; k++ {
				even := start + k
				odd := even + half

				tRe := wRe*re[odd] - wIm*im[odd]
				tIm := wRe*im[odd] + wIm*re[odd]

				re[odd] = re[even] - tRe
				im[odd] = im[even] - tIm
				re[even] += tRe
				im[even] += tIm

				wRe, wIm = wRe*wStepRe-wIm*wStepIm, wRe*wStepIm+wIm*wStepRe
			}
		}
	}
}

type spectrumTap struct {
	streamer beep.Streamer
	analyzer *SpectrumAnalyzer
}

func newSpectrumTap(s beep.Streamer, a *SpectrumAnalyzer) beep.Streamer {
	if a == nil {
		return s
	}
	return &spectrumTap{streamer: s, analyzer: a}
}

func (t *spectrumTap) Stream(samples [][2]float64) (int, bool) {
	n, ok := t.streamer.Stream(samples)
	if n > 0 {
		t.analyzer.Feed(samples[:n])
	}
	return n, ok
}

func (t *spectrumTap) Err() error {
	return t.streamer.Err()
}
