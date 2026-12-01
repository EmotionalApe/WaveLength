package player

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gopxl/beep"

	"wavelength/internal/stream"
)

type mockSink struct {
	mu      sync.Mutex
	cleared int
}

func (m *mockSink) Play(_ ...beep.Streamer) {}
func (m *mockSink) Clear() {
	m.mu.Lock()
	m.cleared++
	m.mu.Unlock()
}
func (m *mockSink) Lock()   { m.mu.Lock() }
func (m *mockSink) Unlock() { m.mu.Unlock() }

type mockOpener struct {
	fn func(ctx context.Context, url string) (*stream.OpenResult, error)
}

func (m mockOpener) Open(ctx context.Context, url string) (*stream.OpenResult, error) {
	return m.fn(ctx, url)
}

func TestPlayerVolumeAndMute(t *testing.T) {
	p := New(Options{
		Opener:        mockOpener{},
		Sink:          &mockSink{},
		InitialVolume: 50,
	})
	defer p.Close()

	if st := p.Status(); st.Volume != 50 || st.Muted {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	p.AdjustVolume(75)
	if st := p.Status(); st.Volume != 100 {
		t.Fatalf("expected volume clamped to 100, got %d", st.Volume)
	}

	p.AdjustVolume(-150)
	if st := p.Status(); st.Volume != 0 {
		t.Fatalf("expected volume clamped to 0, got %d", st.Volume)
	}

	p.ToggleMute()
	if st := p.Status(); !st.Muted {
		t.Fatal("expected muted=true")
	}

	p.AdjustVolume(20)
	if st := p.Status(); st.Muted || st.Volume != 20 {
		t.Fatalf("expected AdjustVolume(+20) to unmute and set 20, got %+v", st)
	}

	pZero := New(Options{
		Opener:           mockOpener{},
		Sink:             &mockSink{},
		InitialVolume:    0,
		HasInitialVolume: true,
	})
	defer pZero.Close()
	if st := pZero.Status(); st.Volume != 0 {
		t.Fatalf("expected explicit InitialVolume=0 to be preserved, got %d", st.Volume)
	}
}

func TestPlayerUnsupportedCodecStopsWithoutRetries(t *testing.T) {
	calls := 0
	p := New(Options{
		Opener: mockOpener{
			fn: func(ctx context.Context, url string) (*stream.OpenResult, error) {
				calls++
				return nil, stream.ErrUnsupportedCodec
			},
		},
		Sink:           &mockSink{},
		MaxRetries:     3,
		InitialBackoff: 10 * time.Millisecond,
	})
	defer p.Close()

	p.Play(stream.Station{Name: "AAC Test", URL: "http://example.com/aac"})

	deadline := time.After(2 * time.Second)
	for {
		st := p.Status()
		if st.State == StateError {
			if !errors.Is(st.Err, stream.ErrUnsupportedCodec) {
				t.Fatalf("expected ErrUnsupportedCodec, got %v", st.Err)
			}
			if calls != 1 {
				t.Fatalf("expected 1 open attempt for unsupported codec, got %d", calls)
			}
			return
		}
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for StateError, last state: %v", st.State)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestPlayerReconnectsAndErrorsAfterMaxRetries(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	p := New(Options{
		Opener: mockOpener{
			fn: func(ctx context.Context, url string) (*stream.OpenResult, error) {
				mu.Lock()
				calls++
				mu.Unlock()
				return &stream.OpenResult{
					Body:  io.NopCloser(strings.NewReader("not-valid-mp3")),
					Codec: stream.CodecMP3,
				}, nil
			},
		},
		Sink:           &mockSink{},
		MaxRetries:     2,
		InitialBackoff: 5 * time.Millisecond,
	})
	defer p.Close()

	p.Play(stream.Station{Name: "Broken", URL: "http://example.com/broken"})

	deadline := time.After(2 * time.Second)
	for {
		st := p.Status()
		if st.State == StateError {
			mu.Lock()
			gotCalls := calls
			mu.Unlock()
			if gotCalls != 3 { // 1 initial + 2 retries
				t.Fatalf("expected 3 attempts (1 initial + 2 retries), got %d", gotCalls)
			}
			return
		}
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for StateError, last state: %v", st.State)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestPlayerRapidSwitchAndStopRace(t *testing.T) {
	p := New(Options{
		Opener: mockOpener{
			fn: func(ctx context.Context, url string) (*stream.OpenResult, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			},
		},
		Sink:           &mockSink{},
		MaxRetries:     2,
		InitialBackoff: 5 * time.Millisecond,
	})
	defer p.Close()

	for i := 0; i < 10; i++ {
		p.Play(stream.Station{Name: "S1", URL: "http://example.com/1"})
		p.Play(stream.Station{Name: "S2", URL: "http://example.com/2"})
		p.Stop()
	}

	if st := p.Status(); st.State != StateIdle {
		t.Fatalf("expected Idle after Stop, got %v", st.State)
	}
}
