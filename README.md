# WaveLength

A cross-platform **CLI/TUI Internet Radio Player** written in Go (`1.27+`). Browse, search, favorite, discover, and stream live internet radio stations directly from your terminal with zero GUI dependencies.

## Features

- **Responsive TUI** built with `bubbletea`, `lipgloss`, and `bubbles`
- **Reliable Audio Engine** built on `gopxl/beep` with 44.1 kHz resampling, in-app volume & mute, native MP3 and Ogg/Vorbis decoding (plus optional `ffmpeg`-backed AAC/AAC+ and FLAC support), and exponential-backoff auto-reconnect
- **Live ICY Metadata** (`StreamTitle`) parsing to display the current song/artist in the Now Playing bar
- **Real-Time Spectrum Visualizer** (`v`) powered by a pure-Go 28-band Cooley-Tukey FFT analyzer
- **Externalized Persistence** in your OS config directory (`wavelength/config.json`) for stations, favorites, volume, mute state, and last-played station
- **Radio Browser Discovery** (`r`) to search and import stations by name, country, language, or tag
- **CLI Quick-Start Flags** (`--station`, `--volume`, `--config`, `--version`)

## Requirements

- **Windows & macOS**: No external audio dependencies required (uses native OS audio APIs).
- **Linux**: Requires **ALSA** (`libasound.so.2`) at runtime for audio output (for example, `libasound2` / `libasound2t64` on Debian/Ubuntu or `alsa-lib` on Fedora/Arch). When running tests or building on Debian/Ubuntu with system audio headers, install `libasound2-dev` and `pkg-config`:
  ```bash
  sudo apt-get install -y libasound2-dev pkg-config
  ```
- **Optional (`ffmpeg`) for AAC/AAC+ & FLAC streams**: MP3 and Ogg Vorbis streams work out of the box with no external dependencies. Streams using AAC/AAC+ (`audio/aacp`, `audio/aac`, M4A/MP4) or FLAC require `ffmpeg` on your `PATH`; if `ffmpeg` is missing, WaveLength flags those stations in the Discover modal and shows a clear error on playback.

## Installation

### Prebuilt Binaries

Download the latest release archive for Windows, macOS, or Linux from the [GitHub Releases](https://github.com/EmotionalApe/WaveLength/releases) page, extract the `wavelength` binary, and place it in your `PATH`.

### Using `go install`

```bash
go install github.com/EmotionalApe/WaveLength@latest
```

### Build from Source

```bash
git clone https://github.com/EmotionalApe/WaveLength.git
cd WaveLength
go build -o wavelength .
```

## Usage & CLI Flags

```bash
wavelength [flags]
```

| Flag | Description |
| --- | --- |
| `--station <name-or-index>` | Start playing a station immediately on launch (1-based index or case-insensitive name match) |
| `--volume <0-100>` | Set initial volume (`0`–`100`) |
| `--config <path>` | Override the default `config.json` path |
| `--version` | Print application version and exit |

## Keybindings

| Key | Action |
| --- | --- |
| `↑` / `k`, `↓` / `j` | Move cursor up / down |
| `Enter` | Play selected station |
| `Space` | Stop / resume current station |
| `n` / `p` | Next / previous station |
| `+` or `=` / `-` | Increase / decrease volume |
| `m` | Mute / unmute |
| `f` | Toggle favorite (`★`) on selected station |
| `F` | Toggle favorites-only filter |
| `a` | Add a custom station (Name + URL) |
| `d` | Delete selected user-added station |
| `r` | Discover & import stations via Radio Browser |
| `v` | Toggle real-time spectrum visualizer (terminal width ≥ 90) |
| `/` | Live search/filter local stations |
| `Esc` | Clear active filter / close modal |
| `?` | Toggle help overlay |
| `q` / `Ctrl+C` | Stop audio and quit |

### Radio Browser Search Syntax

Press `r` to open the online discovery modal. You can search by:
- Station name: `mirchi`
- Country: `country:India`
- Tag/genre: `tag:bollywood`
- Language: `lang:hindi`

Press `Enter` to search, `↑`/`↓` (or `j`/`k`) to select a station, and `Enter` to import it into your saved station list.

## Configuration Format

On first run, WaveLength seeds a curated default station list at:
- **Windows**: `%AppData%\wavelength\config.json`
- **macOS**: `~/Library/Application Support/wavelength/config.json`
- **Linux**: `$XDG_CONFIG_HOME/wavelength/config.json` (or `~/.config/wavelength/config.json`)

Example `config.json`:

```json
{
  "version": 1,
  "volume": 80,
  "muted": false,
  "last_played_url": "https://18863.live.streamtheworld.com/977_HITS_SC",
  "stations": [
    {
      "name": "Hits Now",
      "url": "https://18863.live.streamtheworld.com/977_HITS_SC",
      "genre": "Top 40 / Pop",
      "favorite": true
    }
  ]
}
```

## Development

See [ARCHITECTURE.md](ARCHITECTURE.md) for a detailed overview of the package structure, audio/ICY pipeline, FFT spectrum analyzer, and concurrency model.

```bash
go vet ./...
go test -race ./...
```
