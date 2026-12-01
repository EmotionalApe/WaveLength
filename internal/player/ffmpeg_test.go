package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	"wavelength/internal/stream"
)

func TestRequiresFFmpeg(t *testing.T) {
	for _, tc := range []struct {
		codec string
		want  bool
	}{
		{"AAC", true},
		{"AAC+", true},
		{"aacp", true},
		{"FLAC", true},
		{"M4A", true},
		{"MP4", true},
		{"MP3", false},
		{"OGG", false},
		{"", false},
	} {
		if got := RequiresFFmpeg(tc.codec); got != tc.want {
			t.Errorf("RequiresFFmpeg(%q) = %v, want %v", tc.codec, got, tc.want)
		}
	}
}

func TestPlayerMissingFFmpegStopsWithoutRetries(t *testing.T) {
	orig := lookPathFFmpeg
	lookPathFFmpeg = func() (string, error) {
		return "", exec.ErrNotFound
	}
	t.Cleanup(func() { lookPathFFmpeg = orig })

	calls := 0
	p := New(Options{
		Opener: mockOpener{
			fn: func(ctx context.Context, url string) (*stream.OpenResult, error) {
				calls++
				return &stream.OpenResult{
					Body:        io.NopCloser(strings.NewReader("aacdata")),
					ContentType: "audio/aacp",
					Codec:       stream.CodecAAC,
				}, nil
			},
		},
		Sink:           &mockSink{},
		MaxRetries:     3,
		InitialBackoff: 10 * time.Millisecond,
	})
	defer p.Close()

	p.Play(stream.Station{Name: "AAC+ Station", URL: "http://example.com/stream.aac"})

	deadline := time.After(2 * time.Second)
	for {
		st := p.Status()
		if st.State == StateError {
			if !errors.Is(st.Err, ErrFFmpegNotFound) {
				t.Fatalf("expected ErrFFmpegNotFound, got %v", st.Err)
			}
			if !strings.Contains(st.Err.Error(), "ffmpeg") || !strings.Contains(st.Err.Error(), "audio/aacp") {
				t.Fatalf("expected clear ffmpeg & codec error message, got %q", st.Err.Error())
			}
			if calls != 1 {
				t.Fatalf("expected 1 open attempt when ffmpeg is missing, got %d", calls)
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

func TestFFmpegStreamerReadsPCM(t *testing.T) {
	var pcm bytes.Buffer
	_ = binary.Write(&pcm, binary.LittleEndian, int16(16384))  // 0.5
	_ = binary.Write(&pcm, binary.LittleEndian, int16(-16384)) // -0.5

	s := &ffmpegStreamer{
		stdout: io.NopCloser(&pcm),
	}

	samples := make([][2]float64, 4)
	n, ok := s.Stream(samples)
	if !ok || n != 1 {
		t.Fatalf("expected 1 frame (ok=true), got n=%d ok=%v", n, ok)
	}
	if samples[0][0] != 0.5 || samples[0][1] != -0.5 {
		t.Fatalf("unexpected sample values: %+v", samples[0])
	}

	n, ok = s.Stream(samples)
	if ok || n != 0 {
		t.Fatalf("expected EOF (n=0, ok=false), got n=%d ok=%v", n, ok)
	}
}

func TestCappedBufferTruncates(t *testing.T) {
	b := &cappedBuffer{max: 5}
	n, err := b.Write([]byte("hello world"))
	if err != nil || n != 11 {
		t.Fatalf("expected Write to report (11, nil), got (%d, %v)", n, err)
	}
	if b.String() != "hello" {
		t.Fatalf("expected capped buffer to hold %q, got %q", "hello", b.String())
	}
}
