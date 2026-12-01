package player

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gopxl/beep"
	"github.com/gopxl/beep/effects"
	"github.com/gopxl/beep/mp3"
	"github.com/gopxl/beep/speaker"
	"github.com/gopxl/beep/vorbis"

	"wavelength/internal/stream"
)

// SpeakerSampleRate is the fixed sample rate used to initialize the audio device.
const SpeakerSampleRate = beep.SampleRate(44100)

const (
	defaultVolume         = 80
	defaultMaxRetries     = 5
	defaultInitialBackoff = 1 * time.Second
	stableStreamThreshold = 10 * time.Second
)

// State represents the current playback lifecycle state.
type State int

const (
	StateIdle State = iota
	StateConnecting
	StatePlaying
	StateReconnecting
	StateError
)

// String returns a human-readable label for the playback state.
func (s State) String() string {
	switch s {
	case StateIdle:
		return "Idle"
	case StateConnecting:
		return "Connecting..."
	case StatePlaying:
		return "Playing"
	case StateReconnecting:
		return "Reconnecting..."
	case StateError:
		return "Error"
	default:
		return "Unknown"
	}
}

// Status is a snapshot of the player's current state emitted to UI subscribers.
type Status struct {
	State       State
	Station     stream.Station
	TrackTitle  string
	Err         error
	StartedAt   time.Time
	Elapsed     time.Duration
	Volume      int
	Muted       bool
	Attempt     int
	MaxAttempts int
}

// StreamOpener opens a radio stream URL.
type StreamOpener interface {
	Open(ctx context.Context, stationURL string) (*stream.OpenResult, error)
}

// MetadataOpener is an optional extension of StreamOpener that supports ICY metadata callbacks.
type MetadataOpener interface {
	OpenWithMetadata(ctx context.Context, stationURL string, onTitle func(string)) (*stream.OpenResult, error)
}

type audioSink interface {
	Play(s ...beep.Streamer)
	Clear()
	Lock()
	Unlock()
}

type speakerSink struct{}

func (speakerSink) Play(s ...beep.Streamer) { speaker.Play(s...) }
func (speakerSink) Clear()                  { speaker.Clear() }
func (speakerSink) Lock()                   { speaker.Lock() }
func (speakerSink) Unlock()                 { speaker.Unlock() }

// Options configures a Player instance.
type Options struct {
	Opener           StreamOpener
	Sink             audioSink
	InitialVolume    int
	HasInitialVolume bool
	InitialMuted     bool
	MaxRetries       int
	InitialBackoff   time.Duration
}

// InitSpeaker initializes the process-wide audio output once.
func InitSpeaker() error {
	return speaker.Init(SpeakerSampleRate, SpeakerSampleRate.N(time.Second/10))
}

// Player manages streaming audio playback, volume, and auto-reconnect.
type Player struct {
	opener         StreamOpener
	sink           audioSink
	maxRetries     int
	initialBackoff time.Duration

	mu         sync.Mutex
	state      State
	station    stream.Station
	trackTitle string
	lastPlayed stream.Station
	hasLast    bool
	err        error
	startedAt  time.Time
	volume     int
	muted      bool
	attempt    int
	activeVol  *effects.Volume

	cancel context.CancelFunc
	done   chan struct{}

	analyzer *SpectrumAnalyzer
	events   chan Status
}

// New creates a new Player with the given options.
func New(opts Options) *Player {
	opener := opts.Opener
	if opener == nil {
		opener = stream.NewClient()
	}
	sink := opts.Sink
	if sink == nil {
		sink = speakerSink{}
	}
	vol := defaultVolume
	if opts.InitialVolume > 0 || opts.HasInitialVolume {
		vol = clampVolume(opts.InitialVolume)
	}

	maxRetries := opts.MaxRetries
	if maxRetries <= 0 {
		maxRetries = defaultMaxRetries
	}
	backoff := opts.InitialBackoff
	if backoff <= 0 {
		backoff = defaultInitialBackoff
	}

	return &Player{
		opener:         opener,
		sink:           sink,
		maxRetries:     maxRetries,
		initialBackoff: backoff,
		state:          StateIdle,
		volume:         vol,
		muted:          opts.InitialMuted,
		analyzer:       NewSpectrumAnalyzer(),
		events:         make(chan Status, 16),
	}
}

// Spectrum returns the current 28-band audio spectrum snapshot in [0, 1].
func (p *Player) Spectrum() [SpectrumBands]float64 {
	return p.analyzer.Bands()
}

// Events returns a read-only channel of player status snapshots.
func (p *Player) Events() <-chan Status {
	return p.events
}

// Status returns a snapshot of the current player state.
func (p *Player) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.statusLocked()
}

// Play stops any active stream and begins playing the given station.
func (p *Player) Play(station stream.Station) {
	p.mu.Lock()
	p.stopLocked()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	p.cancel = cancel
	p.done = done
	p.station = station
	p.trackTitle = ""
	p.lastPlayed = station
	p.hasLast = true
	p.err = nil
	p.startedAt = time.Time{}
	p.attempt = 0
	p.state = StateConnecting
	p.emitLocked()
	p.mu.Unlock()

	go p.run(ctx, station, done)
}

// Stop halts current playback and returns to Idle.
func (p *Player) Stop() {
	p.mu.Lock()
	p.stopLocked()
	p.state = StateIdle
	p.trackTitle = ""
	p.err = nil
	p.startedAt = time.Time{}
	p.attempt = 0
	p.analyzer.Reset()
	p.emitLocked()
	p.mu.Unlock()
}

// TogglePlayPause stops playback if active, or resumes the last/fallback station if idle.
func (p *Player) TogglePlayPause(fallback stream.Station) {
	p.mu.Lock()
	active := p.state == StatePlaying || p.state == StateConnecting || p.state == StateReconnecting
	target := p.lastPlayed
	hasLast := p.hasLast
	p.mu.Unlock()

	if active {
		p.Stop()
		return
	}
	if hasLast {
		p.Play(target)
		return
	}
	if fallback.URL != "" {
		p.Play(fallback)
	}
}

// SetVolume sets the playback volume (0-100) and updates any active stream.
func (p *Player) SetVolume(v int) {
	p.mu.Lock()
	p.volume = clampVolume(v)
	p.applyVolumeLocked()
	p.emitLocked()
	p.mu.Unlock()
}

// AdjustVolume changes the volume by delta (-100..+100).
func (p *Player) AdjustVolume(delta int) {
	p.mu.Lock()
	p.volume = clampVolume(p.volume + delta)
	if p.volume > 0 && p.muted && delta > 0 {
		p.muted = false
	}
	p.applyVolumeLocked()
	p.emitLocked()
	p.mu.Unlock()
}

// ToggleMute toggles mute state without changing the stored volume level.
func (p *Player) ToggleMute() {
	p.mu.Lock()
	p.muted = !p.muted
	p.applyVolumeLocked()
	p.emitLocked()
	p.mu.Unlock()
}

// Close stops any active playback and releases resources.
func (p *Player) Close() {
	p.Stop()
}

func (p *Player) stopLocked() {
	cancel := p.cancel
	done := p.done
	p.cancel = nil
	p.done = nil
	p.activeVol = nil

	if cancel != nil {
		cancel()
		p.sink.Clear()
		p.mu.Unlock()
		<-done
		p.mu.Lock()
	}
}

func (p *Player) run(ctx context.Context, station stream.Station, done chan struct{}) {
	defer close(done)

	attempt := 0
	for {
		if ctx.Err() != nil {
			return
		}

		playStart := time.Now()
		err := p.streamOnce(ctx, station)
		if ctx.Err() != nil {
			return
		}

		// Reset retry count if the stream ran stably before dropping.
		if time.Since(playStart) >= stableStreamThreshold {
			attempt = 0
		}

		if errors.Is(err, stream.ErrUnsupportedCodec) || errors.Is(err, ErrFFmpegNotFound) {
			p.setError(err)
			return
		}

		attempt++
		if attempt > p.maxRetries {
			if err == nil {
				err = errors.New("stream ended unexpectedly")
			}
			p.setError(fmt.Errorf("%w (after %d retries)", err, p.maxRetries))
			return
		}

		p.mu.Lock()
		p.state = StateReconnecting
		p.err = err
		p.attempt = attempt
		p.startedAt = time.Time{}
		p.emitLocked()
		p.mu.Unlock()

		backoff := p.initialBackoff << (attempt - 1)
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (p *Player) streamOnce(ctx context.Context, station stream.Station) error {
	p.mu.Lock()
	if p.state != StateReconnecting {
		p.state = StateConnecting
		p.emitLocked()
	}
	p.mu.Unlock()

	var (
		res *stream.OpenResult
		err error
	)
	if mo, ok := p.opener.(MetadataOpener); ok {
		res, err = mo.OpenWithMetadata(ctx, station.URL, func(title string) {
			p.mu.Lock()
			if ctx.Err() == nil && p.trackTitle != title {
				p.trackTitle = title
				p.emitLocked()
			}
			p.mu.Unlock()
		})
	} else {
		res, err = p.opener.Open(ctx, station.URL)
	}
	if err != nil {
		return err
	}

	var streamer beep.StreamSeekCloser
	var format beep.Format
	switch res.Codec {
	case stream.CodecOgg:
		streamer, format, err = vorbis.Decode(res.Body)
	case stream.CodecAAC, stream.CodecFLAC:
		streamer, format, err = decodeWithFFmpeg(ctx, res.Body, res.Codec, res.ContentType)
	default:
		streamer, format, err = mp3.Decode(res.Body)
	}
	if err != nil {
		res.Body.Close()
		if errors.Is(err, ErrFFmpegNotFound) {
			return err
		}
		return fmt.Errorf("decode failed: %w", err)
	}
	defer streamer.Close()

	var s beep.Streamer = streamer
	if format.SampleRate != SpeakerSampleRate {
		s = beep.Resample(4, format.SampleRate, SpeakerSampleRate, streamer)
	}

	p.mu.Lock()
	if ctx.Err() != nil {
		p.mu.Unlock()
		return ctx.Err()
	}
	volEffect := &effects.Volume{
		Streamer: s,
		Base:     2,
		Volume:   volumeToGain(p.volume),
		Silent:   p.muted || p.volume == 0,
	}
	p.activeVol = volEffect
	p.state = StatePlaying
	p.err = nil
	p.attempt = 0
	p.startedAt = time.Now()
	p.emitLocked()
	p.mu.Unlock()

	donePlaying := make(chan struct{}, 1)
	tap := newSpectrumTap(volEffect, p.analyzer)
	p.sink.Play(beep.Seq(tap, beep.Callback(func() {
		select {
		case donePlaying <- struct{}{}:
		default:
		}
	})))

	select {
	case <-ctx.Done():
		p.sink.Clear()
		return ctx.Err()
	case <-donePlaying:
		p.mu.Lock()
		p.activeVol = nil
		p.mu.Unlock()
		if err := streamer.Err(); err != nil {
			return err
		}
		return errors.New("stream disconnected")
	}
}

func (p *Player) setError(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state = StateError
	p.trackTitle = ""
	p.err = err
	p.startedAt = time.Time{}
	p.activeVol = nil
	p.emitLocked()
}

func (p *Player) applyVolumeLocked() {
	if p.activeVol == nil {
		return
	}
	gain := volumeToGain(p.volume)
	silent := p.muted || p.volume == 0
	p.sink.Lock()
	p.activeVol.Volume = gain
	p.activeVol.Silent = silent
	p.sink.Unlock()
}

func (p *Player) statusLocked() Status {
	var elapsed time.Duration
	if p.state == StatePlaying && !p.startedAt.IsZero() {
		elapsed = time.Since(p.startedAt)
	}
	return Status{
		State:       p.state,
		Station:     p.station,
		TrackTitle:  p.trackTitle,
		Err:         p.err,
		StartedAt:   p.startedAt,
		Elapsed:     elapsed,
		Volume:      p.volume,
		Muted:       p.muted,
		Attempt:     p.attempt,
		MaxAttempts: p.maxRetries,
	}
}

func (p *Player) emitLocked() {
	snap := p.statusLocked()
	select {
	case p.events <- snap:
	default:
		// Drop oldest unread snapshot so audio/network goroutines never block.
		select {
		case <-p.events:
		default:
		}
		select {
		case p.events <- snap:
		default:
		}
	}
}

func clampVolume(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// volumeToGain maps 0..100 to an exponential gain exponent for effects.Volume (Base 2).
// 100 -> 0.0 (unity), 50 -> -2.5, 1 -> -4.95. Zero is handled via Silent=true.
func volumeToGain(v int) float64 {
	return float64(v-100) / 20.0
}
