# WaveLength Architecture

WaveLength is a cross-platform CLI/TUI internet radio player written in Go. It is structured around strict package boundaries so audio streaming, DSP analysis, persistence, station discovery, and terminal rendering can be tested independently without a live audio device or network connection.

## High-Level System Overview

```mermaid
flowchart LR
    Main["main.go<br/>CLI & Wiring"] --> Config["internal/config<br/>Atomic JSON Persistence"]
    Main --> Player["internal/player<br/>Playback & Reconnect"]
    Main --> TUI["internal/tui<br/>Bubble Tea UI"]

    TUI -- "PlayerController" --> Player
    TUI -- "Discoverer" --> Discovery["internal/discovery<br/>Radio Browser API"]
    TUI -- "saveFn" --> Config

    Player -- "StreamOpener / MetadataOpener" --> Stream["internal/stream<br/>HTTP + ICY Demuxer"]
    Player -- "PCM Tap" --> Spectrum["SpectrumAnalyzer<br/>512-pt Cooley-Tukey FFT"]
    Player -- "audioSink" --> Speaker["gopxl/beep/speaker<br/>44.1 kHz Output"]
```

## Package Responsibilities

| Package | Responsibility | Key Types & Interfaces |
| --- | --- | --- |
| `main` | Parses CLI flags (`--station`, `--volume`, `--config`, `--version`), loads config, initializes the audio device once, wires dependencies, and starts the Bubble Tea program. | `cliOptions`, `parseCLI`, `resolveStation` |
| `internal/config` | Manages OS-specific config paths (`os.UserConfigDir`), first-run default seeding, volume clamping (`0`–`100`), and atomic file writes. | `Config`, `DefaultPath`, `Load`, `Save` |
| `internal/stream` | Opens live HTTP/HTTPS audio streams, validates 2xx status and `Content-Type` (`MP3`, `Ogg Vorbis`, `AAC/AAC+`, `FLAC`), and strips inline Shoutcast/Icecast metadata blocks. | `Station`, `Client`, `OpenResult`, `icyReader` |
| `internal/player` | Owns the playback state machine, decoding (native MP3/Vorbis + `ffmpeg` subprocess for AAC/FLAC), resampling, volume/mute effects, exponential-backoff auto-reconnect, non-blocking status events, and live FFT spectrum analysis. | `Player`, `Status`, `State`, `StreamOpener`, `MetadataOpener`, `SpectrumAnalyzer` |
| `internal/discovery` | Queries the Radio Browser directory API with `country:`, `tag:`, `lang:`, or name filters and maps results into `stream.Station` values. | `Client`, `SearchResult` |
| `internal/tui` | Implements the Bubble Tea `Model`/`Update`/`View` loop, keyboard handling, modals, search/favorites filtering, and responsive layout (including the side-by-side spectrum visualizer). | `Model`, `PlayerController`, `Discoverer`, `keyMap` |

## Audio & Metadata Pipeline

1. **Stream Connection (`internal/stream/client.go`)**
   `stream.Client` configures `net.Dialer`, TLS handshake, and `ResponseHeaderTimeout` (10s each), while intentionally leaving `http.Client.Timeout` unset so continuous live radio streams are never terminated mid-playback. Requests send `Icy-MetaData: 1`.
2. **Inline ICY Demuxing (`internal/stream/icy.go`)**
   If the server responds with `Icy-Metaint`, `OpenWithMetadata` wraps `resp.Body` in an `icyReader`. Every `metaint` audio bytes, `icyReader` reads the length-prefixed metadata block, extracts `StreamTitle='...';`, and invokes the callback whenever the track title changes.
3. **Decoding, Resampling & Effects (`internal/player/player.go`, `internal/player/ffmpeg.go`)**
   `Player.streamOnce` decodes MP3 and Ogg Vorbis natively with `gopxl/beep/mp3` or `gopxl/beep/vorbis`, and pipes `CodecAAC` (`audio/aacp`, `audio/aac`, M4A/MP4) and `CodecFLAC` streams through an `ffmpeg` subprocess (`s16le`, stereo, `44100` Hz) wrapped in `ffmpegStreamer`. The decoded stream is resampled to `44100` Hz (`SpeakerSampleRate`) when the source rate differs, wrapped in `effects.Volume` (`Base: 2`), and passed through `spectrumTap` to `audioSink` (`speaker.Play`).
4. **Auto-Reconnect (`internal/player/player.go`)**
   `Player.run` retries unexpected disconnects with exponential backoff (`initialBackoff << (attempt - 1)` up to `maxRetries`, default `5`). If a stream runs stably for at least `10s` (`stableStreamThreshold`), the retry counter resets. Unsupported codecs (`stream.ErrUnsupportedCodec`) and missing `ffmpeg` (`player.ErrFFmpegNotFound`) transition immediately to `StateError` without retrying.

## Real-Time Spectrum Visualizer

`SpectrumAnalyzer` ([`internal/player/spectrum.go`](internal/player/spectrum.go)) runs a pure-Go DSP pipeline fed by `spectrumTap` on the audio path:

- Averages stereo PCM frames to mono into a 512-sample buffer (`fftSize = 512`).
- Applies a precomputed Hann window and an iterative in-place Cooley-Tukey FFT (`fftInPlace`).
- Groups FFT bins `1..185` (~86 Hz to ~16 kHz at 44.1 kHz) into `28` logarithmic bands (`SpectrumBands = 28`) with treble tilt and `Log1p` perceptual compression.
- Applies 3-tap spatial smoothing across neighboring bands and asymmetric temporal attack/decay smoothing.
- `tui.Model` polls `Player.Spectrum()` at ~30 FPS (`33ms` tick) only when the visualizer is toggled on (`v`), `width >= 90`, and playback is active; otherwise it ticks at `1s` for the elapsed timer.

## Concurrency & State Synchronization

- **Player Mutex & Sink Lock**: `Player.mu` guards playback state, volume, mute, and cancellation handles. Volume updates (`applyVolumeLocked`) acquire `sink.Lock()` while adjusting `effects.Volume` fields safely alongside the audio callback thread.
- **Non-Blocking UI Events**: `Player.events` is a buffered `chan Status` (capacity `16`). `emitLocked` drops the oldest unread snapshot if the channel is full so audio and network goroutines never block on UI rendering.
- **Clean Stream Cancellation**: Starting a new station or stopping playback cancels the active `context.Context`, calls `sink.Clear()`, and waits for the `done` channel of the previous `run` goroutine before starting the next stream.
- **Atomic Config Persistence**: `config.Save` writes formatted JSON to a temporary file in the same directory (`os.CreateTemp`) and atomically replaces `config.json` via `os.Rename`.

## Testability & Build

- **Interface Boundaries**: `tui.Model` depends on `PlayerController` and `Discoverer`, and `player.Player` depends on `StreamOpener` and `audioSink`. Unit tests in `internal/tui`, `internal/player`, `internal/stream`, `internal/discovery`, and `internal/config` run without audio hardware or external network calls.
- **Race Detection**: CI (`.github/workflows/ci.yml`) runs `go vet ./...`, `go test -race ./...`, and `go build ./...` across Linux, macOS, and Windows.
- **Static Cross-Compilation**: `.goreleaser.yaml` builds with `CGO_ENABLED=0` for `linux`, `darwin`, and `windows`.
