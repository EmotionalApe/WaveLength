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

### Audio Lifecycle & Goroutine Ownership

- **Process-Wide Speaker**: `main.go` initializes the audio device once via `player.InitSpeaker()` (`44100` Hz, `100ms` buffer). `gopxl/beep/speaker` owns the underlying audio output and its internal mixer/callback goroutine; `Player` accesses it through the `audioSink` interface (`speakerSink` in production).
- **Playback Goroutine (`Player.run`)**: `Player.Play(station)` acquires `Player.mu`, tears down any active stream via `stopLocked()`, creates a fresh `context.WithCancel(context.Background())` and `done := make(chan struct{})`, emits `StateConnecting`, and spawns `go p.run(ctx, station, done)`. `run` owns the retry loop and closes `done` on exit via `defer close(done)`.
- **Stream Playback & Handoff (`Player.streamOnce`)**: For each attempt, `streamOnce` opens the stream, constructs the decoder/resampler/`effects.Volume`/`spectrumTap` chain, and registers `beep.Seq(tap, beep.Callback(...))` with `p.sink.Play(...)`. `streamOnce` then blocks in `select` on `<-ctx.Done()` or `<-donePlaying` (signaled by the `beep.Callback` when the streamer drains or errors), ensuring `defer streamer.Close()` runs when playback ends.
- **Synchronized Teardown (`stopLocked` / `Close`)**: `Player.Stop()` (and `defer p.Close()` in `main.go`) calls `stopLocked()`, which invokes `cancel()`, calls `p.sink.Clear()` so `speaker` immediately stops pulling samples from the old streamer, unlocks `p.mu` while waiting on `<-done` (preventing deadlock if `run` or an ICY callback needs `p.mu`), and re-locks `p.mu` once the goroutine exits.

### FFmpeg Subprocess Lifecycle

- **Creation (`decodeWithFFmpeg`)**: When a stream uses `CodecAAC` or `CodecFLAC`, `lookPathFFmpeg()` verifies `ffmpeg` is on `PATH` (otherwise returning `ErrFFmpegNotFound`). It creates a child context `cmdCtx, cancel := context.WithCancel(ctx)` and starts `exec.CommandContext(cmdCtx, ffmpegPath, args...)` with `-hide_banner -loglevel error`, an optional `-f` input format (`aac` or `flac`; omitted for `mp4`/`m4a` so FFmpeg probes the container), `-i pipe:0`, and `-f s16le -ac 2 -ar 44100 pipe:1`. `cmd.Stdin` reads directly from `res.Body`, `cmd.Stderr` writes to a `4096`-byte `cappedBuffer`, and `cmd.StdoutPipe()` feeds `ffmpegStreamer`.
- **Streaming (`ffmpegStreamer.Stream`)**: Reads `len(samples)*4` bytes via `io.ReadFull(s.stdout, buf)` and converts little-endian `int16` stereo pairs into `float64` samples. On `io.EOF` or `io.ErrUnexpectedEOF` with no remaining frames, it calls `s.wait()` (`sync.Once` around `cmd.Wait()`); if `cmdCtx.Err() == nil` and `waitErr != nil`, the captured stderr message is surfaced as `ffmpeg: <stderr>`.
- **Cancellation & Cleanup (`ffmpegStreamer.Close`)**: Protected by `closeOnce` (`sync.Once`), `Close()` calls `s.cancel()` (terminating the subprocess via `CommandContext`), closes `s.stdout` and `s.body` (unblocking any pending pipe/network read), and calls `s.wait()` so the child process is always reaped.

## Real-Time Spectrum Visualizer

`SpectrumAnalyzer` ([`internal/player/spectrum.go`](internal/player/spectrum.go)) runs a pure-Go DSP pipeline fed by `spectrumTap` on the audio path:

- Averages stereo PCM frames to mono into a 512-sample buffer (`fftSize = 512`).
- Applies a precomputed Hann window and an iterative in-place Cooley-Tukey FFT (`fftInPlace`).
- Groups FFT bins `1..185` (~86 Hz to ~16 kHz at 44.1 kHz) into `28` logarithmic bands (`SpectrumBands = 28`) with treble tilt and `Log1p` perceptual compression.
- Applies 3-tap spatial smoothing across neighboring bands and asymmetric temporal attack/decay smoothing.

### Spectrum Synchronization

- **Audio Producer**: `spectrumTap.Stream` runs on the `gopxl/beep/speaker` callback goroutine and calls `SpectrumAnalyzer.Feed(samples[:n])` on every pulled PCM chunk. `Feed` acquires `SpectrumAnalyzer.mu`, fills the 512-sample buffer, and runs `computeLocked()` in place when a window completes.
- **UI Consumer**: `tui.Model` schedules `tickCmd(m.isVisualizerActive())` at `33ms` (~30 FPS) only when `showVisualizer && width >= 90 && status.State == StatePlaying`, falling back to `1s` otherwise. On each `tickMsg` during playback, `Model.Update` calls `m.player.Spectrum()` -> `SpectrumAnalyzer.Bands()`, which acquires `SpectrumAnalyzer.mu` and returns a `[28]float64` value copy. `Model` then updates its UI-local `peaks` hold/decay state (`0.018`/tick while playing, `0.03`/tick when stopped).
- **Lock Isolation**: `SpectrumAnalyzer.mu` is independent of `Player.mu` and `sink.Lock()`, and `Bands()` copies a fixed-size array by value, preventing shared-slice races and keeping audio-thread lock hold times short. `Player.Stop()` calls `p.analyzer.Reset()` to zero buffered samples and band levels.

## Concurrency & State Synchronization

- **Player Mutex & Sink Lock**: `Player.mu` guards playback state, volume, mute, and cancellation handles. Volume updates (`applyVolumeLocked`) acquire `sink.Lock()` while adjusting `effects.Volume` fields safely alongside the audio callback thread.
- **Non-Blocking UI Events**: `Player.events` is a buffered `chan Status` (capacity `16`). `emitLocked` drops the oldest unread snapshot if the channel is full so audio and network goroutines never block on UI rendering.
- **Atomic Config Persistence**: `config.Save` writes formatted JSON to a temporary file in the same directory (`os.CreateTemp`) and atomically replaces `config.json` via `os.Rename`.

## Error Handling & Package Boundaries

- **`internal/stream` -> `internal/player`**: `stream.Client.OpenWithMetadata` returns wrapped URL errors, raw transport errors, non-2xx `HTTP <status>` errors, or `stream.ErrUnsupportedCodec`.
- **`internal/player` -> `internal/tui`**: `streamOnce` wraps decode failures as `decode failed: %w` while preserving `ErrFFmpegNotFound` unwrapped. `Player.run` treats `stream.ErrUnsupportedCodec` and `player.ErrFFmpegNotFound` as terminal (`setError` -> `StateError` immediately). Other errors trigger `StateReconnecting` with `Status.Err` and `Attempt` up to `maxRetries` (`5`), after which `setError` wraps the final error with the retry count. All state transitions and errors reach `tui.Model` asynchronously through `Player.events` (`Status.Err`).
- **`internal/discovery` -> `internal/tui`**: `discovery.Client.Search` returns wrapped errors for empty queries, request construction, HTTP failures, non-200 status codes, and JSON decoding. `runDiscoverCmd` delivers errors via `discoverResultsMsg.err`, which `Model.Update` displays in `m.discoverErr` if the modal is still open and loading.
- **`internal/config` -> `main` / `internal/tui`**: `main.loadAppConfig` prints a warning to `stderr` if `DefaultPath` or `config.Load` fails and falls back to `config.DefaultConfig()` (with `saveFn == nil` if the path could not be resolved). During runtime, `Model.persistConfig` surfaces `saveFn` errors in `m.notice`.
- **CLI Startup (`main.go`)**: Flag parse errors exit with code `2` (`flag.ErrHelp` exits `0`), `--station` lookup failures exit `1`, `player.InitSpeaker()` failure terminates via `log.Fatalf`, and `tea.Program.Run()` errors exit `1`.

## Configuration & Versioning

- **Schema & Defaults (`internal/config/config.go`)**: `Config` stores `Version` (`currentVersion = 1`), `Volume`, `Muted`, `LastPlayedURL`, and `Stations`. When `config.json` does not exist (`os.ErrNotExist`), `config.Load` seeds `DefaultConfig()` (`Version: 1`, `Volume: 80`, `Muted: false`, `Stations: stream.DefaultStations()`) and writes it immediately.
- **Normalization & Migration Strategy**: `Load` and `Save` normalize `Version == 0` (such as hand-authored or unversioned files) to `currentVersion` (`1`), `Load` clamps `Volume` to `[0, 100]`, and `tui.Model` preserves `cfgVersion` across saves. Because `Version` is persisted in every config file, future schema changes can bump `currentVersion` and run sequential per-version upgrade transforms in `Load` before validation.

## Station Discovery (`internal/discovery`)

- **Timeouts & Bounds**: `discovery.NewClient()` configures a `10s` `http.Client.Timeout`, and `tui.runDiscoverCmd` also wraps the call in a `10s` `context.WithTimeout`. Response reading is capped at `2 MiB` (`maxResponseBytes`) via `io.LimitReader`, and any non-`200` status returns an error (`radio browser returned HTTP %d`).
- **Query & Result Handling**: `Client.Search` queries `https://all.api.radio-browser.info/json/stations/search` (`limit=20`, `hidebroken=true`, `order=votes`, `reverse=true`) with prefix routing for `country:`, `tag:`, and `lang:`/`language:` (defaulting to `name`). Results missing a name or stream URL are dropped (`url_resolved` is preferred over `url`), and `SearchResult.ToStation()` derives `Genre` from the first non-empty tag (falling back to `Language`, then `Country`) with `UserAdded: true`.
- **UI Import & Stale Responses**: `Model.Update` discards `discoverResultsMsg` if the user already closed the discover modal (`mode != modeDiscover || !discoverLoading`). Importing a station (`importDiscoveredStation`) validates an `http://` or `https://` URL with a non-empty host, deduplicates against existing stations by URL, and persists via `persistConfig()`.

## Testability & Build

- **Interface Boundaries**: `tui.Model` depends on `PlayerController` and `Discoverer`, and `player.Player` depends on `StreamOpener` and `audioSink`. Unit tests in `internal/tui`, `internal/player`, `internal/stream`, `internal/discovery`, and `internal/config` run without audio hardware or external network calls.
- **Race Detection**: CI (`.github/workflows/ci.yml`) runs `go vet ./...`, `go test -race ./...`, and `go build ./...` across Linux, macOS, and Windows.
- **Static Cross-Compilation**: `.goreleaser.yaml` builds with `CGO_ENABLED=0` for `linux`, `darwin`, and `windows`.
