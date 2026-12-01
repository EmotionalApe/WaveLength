package player

import (
	"math"
	"testing"
)

func TestSpectrumAnalyzerRespondsToFrequencyAndResets(t *testing.T) {
	a := NewSpectrumAnalyzer()

	// Feed a 440 Hz sine wave (bin ~5 -> low-mid bands 3..5).
	samples := make([][2]float64, 1024)
	for i := range samples {
		v := 0.5 * math.Sin(2*math.Pi*440*float64(i)/float64(SpeakerSampleRate))
		samples[i] = [2]float64{v, v}
	}
	a.Feed(samples)

	lowBands := a.Bands()
	if lowBands[3] <= 0.1 && lowBands[4] <= 0.1 {
		t.Fatalf("expected low-mid bands to respond to 440 Hz sine, got %+v", lowBands)
	}
	if lowBands[SpectrumBands-1] > lowBands[4] {
		t.Fatalf("expected low-mid band > highest treble band for 440 Hz, got %+v", lowBands)
	}

	a.Reset()
	resetBands := a.Bands()
	for i, v := range resetBands {
		if v != 0 {
			t.Fatalf("expected band %d to be 0 after Reset, got %v", i, v)
		}
	}
}
