package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/gopxl/beep"

	"wavelength/internal/stream"
)

// ErrFFmpegNotFound indicates a stream codec requires ffmpeg, which is not available on PATH.
var ErrFFmpegNotFound = errors.New("ffmpeg not found in PATH")

var lookPathFFmpeg = func() (string, error) {
	return exec.LookPath("ffmpeg")
}

// HasFFmpeg reports whether the ffmpeg binary is available on PATH.
func HasFFmpeg() bool {
	_, err := lookPathFFmpeg()
	return err == nil
}

// RequiresFFmpeg reports whether a Radio Browser codec label (e.g. "AAC", "AAC+", "FLAC")
// requires ffmpeg for playback.
func RequiresFFmpeg(codecLabel string) bool {
	c := strings.ToUpper(strings.TrimSpace(codecLabel))
	switch {
	case strings.Contains(c, "AAC"), strings.Contains(c, "FLAC"), strings.Contains(c, "M4A"):
		return true
	default:
		return false
	}
}

func ffmpegInputFormat(codec stream.Codec, contentType string) string {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	switch codec {
	case stream.CodecAAC:
		if strings.Contains(ct, "mp4") || strings.Contains(ct, "m4a") {
			return ""
		}
		return "aac"
	case stream.CodecFLAC:
		return "flac"
	default:
		return ""
	}
}

func decodeWithFFmpeg(ctx context.Context, body io.ReadCloser, codec stream.Codec, contentType string) (beep.StreamSeekCloser, beep.Format, error) {
	ffmpegPath, err := lookPathFFmpeg()
	if err != nil {
		label := strings.TrimSpace(contentType)
		if label == "" {
			label = codec.String()
		}
		return nil, beep.Format{}, fmt.Errorf("%s playback requires %w — install ffmpeg to play %s streams", codec, ErrFFmpegNotFound, label)
	}

	args := []string{"-hide_banner", "-loglevel", "error"}
	if inFmt := ffmpegInputFormat(codec, contentType); inFmt != "" {
		args = append(args, "-f", inFmt)
	}
	args = append(args,
		"-i", "pipe:0",
		"-f", "s16le",
		"-ac", "2",
		"-ar", strconv.Itoa(int(SpeakerSampleRate)),
		"pipe:1",
	)

	cmdCtx, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(cmdCtx, ffmpegPath, args...)
	cmd.Stdin = body

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, beep.Format{}, fmt.Errorf("ffmpeg stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, beep.Format{}, fmt.Errorf("start ffmpeg: %w", err)
	}

	format := beep.Format{
		SampleRate:  SpeakerSampleRate,
		NumChannels: 2,
		Precision:   2,
	}

	return &ffmpegStreamer{
		stdout: stdout,
		body:   body,
		cmd:    cmd,
		cancel: cancel,
		stderr: &stderr,
	}, format, nil
}

type ffmpegStreamer struct {
	stdout io.ReadCloser
	body   io.ReadCloser
	cmd    *exec.Cmd
	cancel context.CancelFunc
	stderr *bytes.Buffer

	buf       []byte
	err       error
	closeOnce sync.Once
}

func (s *ffmpegStreamer) Stream(samples [][2]float64) (int, bool) {
	if s.err != nil {
		return 0, false
	}

	need := len(samples) * 4
	if cap(s.buf) < need {
		s.buf = make([]byte, need)
	}
	buf := s.buf[:need]

	readBytes, err := io.ReadFull(s.stdout, buf)
	frames := readBytes / 4
	for i := 0; i < frames; i++ {
		off := i * 4
		l := int16(binary.LittleEndian.Uint16(buf[off : off+2]))
		r := int16(binary.LittleEndian.Uint16(buf[off+2 : off+4]))
		samples[i][0] = float64(l) / 32768.0
		samples[i][1] = float64(r) / 32768.0
	}

	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			if frames > 0 {
				return frames, true
			}
			return 0, false
		}
		s.err = err
		return frames, frames > 0
	}

	return frames, true
}

func (s *ffmpegStreamer) Err() error {
	return s.err
}

func (s *ffmpegStreamer) Len() int {
	return 0
}

func (s *ffmpegStreamer) Position() int {
	return 0
}

func (s *ffmpegStreamer) Seek(int) error {
	return errors.New("seek not supported on live stream")
}

func (s *ffmpegStreamer) Close() error {
	var closeErr error
	s.closeOnce.Do(func() {
		s.cancel()
		_ = s.stdout.Close()
		_ = s.body.Close()
		if err := s.cmd.Wait(); err != nil && s.err == nil {
			// Ignore process kill error caused by cancel/Close.
			if msg := strings.TrimSpace(s.stderr.String()); msg != "" {
				closeErr = fmt.Errorf("ffmpeg: %s", msg)
			}
		}
	})
	return closeErr
}
