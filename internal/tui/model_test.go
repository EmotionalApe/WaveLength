package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"wavelength/internal/config"
	"wavelength/internal/discovery"
	"wavelength/internal/player"
	"wavelength/internal/stream"
)

type fakePlayer struct {
	events   chan player.Status
	played   []stream.Station
	stopped  int
	toggled  int
	volDelta int
	muted    bool
	closed   bool
}

func newFakePlayer() *fakePlayer {
	return &fakePlayer{events: make(chan player.Status, 8)}
}

func (f *fakePlayer) Play(st stream.Station)           { f.played = append(f.played, st) }
func (f *fakePlayer) Stop()                            { f.stopped++ }
func (f *fakePlayer) TogglePlayPause(_ stream.Station) { f.toggled++ }
func (f *fakePlayer) AdjustVolume(delta int)           { f.volDelta += delta }
func (f *fakePlayer) ToggleMute()                      { f.muted = !f.muted }
func (f *fakePlayer) Status() player.Status {
	return player.Status{Volume: 80 + f.volDelta, Muted: f.muted}
}
func (f *fakePlayer) Spectrum() [player.SpectrumBands]float64 {
	return [player.SpectrumBands]float64{}
}
func (f *fakePlayer) Events() <-chan player.Status { return f.events }
func (f *fakePlayer) Close()                       { f.closed = true }

func sendRunes(m Model, s string) Model {
	for _, r := range s {
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}
	return m
}

func TestModelNavigationSearchAndPlaybackKeys(t *testing.T) {
	cfg := config.Config{
		Version: 1,
		Volume:  80,
		Stations: []stream.Station{
			{Name: "Heart 80s", URL: "http://example.com/1", Genre: "80s"},
			{Name: "Hits of Bollywood", URL: "http://example.com/2", Genre: "Bollywood"},
			{Name: "Chillout Radio", URL: "http://example.com/3", Genre: "Chillout"},
		},
	}
	fp := newFakePlayer()
	var savedCount int
	m := NewModel(fp, cfg, func(_ config.Config) error {
		savedCount++
		return nil
	})

	// Move down and press Enter
	m = sendRunes(m, "j")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	if len(fp.played) != 1 || fp.played[0].Name != "Hits of Bollywood" {
		t.Fatalf("expected Hits of Bollywood to play, got %+v", fp.played)
	}

	// Search filter for "chill"
	m = sendRunes(m, "/chill")
	if len(m.filtered) != 1 {
		t.Fatalf("expected 1 filtered station, got %d", len(m.filtered))
	}

	// Clear search with Esc
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if len(m.filtered) != 3 || m.mode != modeBrowse {
		t.Fatalf("expected all 3 stations after Esc, got %d (mode=%v)", len(m.filtered), m.mode)
	}

	// Volume, mute, and quit
	m = sendRunes(m, "+m")
	if fp.volDelta != volumeStep || !fp.muted || savedCount == 0 {
		t.Fatalf("unexpected volume/mute/save state: volDelta=%d muted=%v saved=%d", fp.volDelta, fp.muted, savedCount)
	}

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if !fp.closed || cmd == nil {
		t.Fatalf("expected player.Close() and tea.Quit on 'q'")
	}
}

func TestModelFavoritesAddDeleteAndTrackTitle(t *testing.T) {
	cfg := config.Config{
		Version: 1,
		Volume:  80,
		Stations: []stream.Station{
			{Name: "Heart 80s", URL: "http://example.com/1", Genre: "80s"},
			{Name: "User Radio", URL: "http://example.com/user", UserAdded: true},
		},
	}
	fp := newFakePlayer()
	var lastSaved config.Config
	m := NewModel(fp, cfg, func(c config.Config) error {
		lastSaved = c
		return nil
	})

	// Toggle favorite on first station and enable favorites-only filter
	m = sendRunes(m, "fF")
	if len(m.filtered) != 1 || !m.stations[0].Favorite || !lastSaved.Stations[0].Favorite {
		t.Fatalf("expected 1 favorite station, got filtered=%d", len(m.filtered))
	}

	// Turn off favorites filter
	m = sendRunes(m, "F")
	if len(m.filtered) != 2 {
		t.Fatalf("expected 2 stations after clearing fav filter, got %d", len(m.filtered))
	}

	// Pressing d on user-added station opens confirmation modal; 'n' cancels
	m = sendRunes(m, "jd")
	if m.mode != modeConfirmDelete {
		t.Fatalf("expected modeConfirmDelete, got %v", m.mode)
	}
	if !strings.Contains(m.View(), "Delete Station") {
		t.Fatalf("expected delete confirmation modal in View(), got:\n%s", m.View())
	}
	m = sendRunes(m, "n")
	if m.mode != modeBrowse || len(m.stations) != 2 {
		t.Fatalf("expected cancel to keep 2 stations in modeBrowse, got mode=%v len=%d", m.mode, len(m.stations))
	}

	// Confirm deletion with 'y'
	m = sendRunes(m, "dy")
	if m.mode != modeBrowse || len(m.stations) != 1 || m.stations[0].Name != "Heart 80s" {
		t.Fatalf("expected user-added station to be deleted, remaining=%+v", m.stations)
	}

	// Built-in (non-UserAdded) stations cannot be deleted
	m = sendRunes(m, "d")
	if m.mode != modeBrowse || len(m.stations) != 1 {
		t.Fatalf("expected built-in station to remain protected, mode=%v remaining=%d", m.mode, len(m.stations))
	}
	if !strings.Contains(m.notice, "Only user-added stations") {
		t.Fatalf("expected notice about user-added stations, got %q", m.notice)
	}

	// Add a new station via 'a' modal
	m = sendRunes(m, "aMy Station")
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = updated.(Model)
	m = sendRunes(m, "https://example.com/live.mp3")
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	if len(m.stations) != 2 || m.stations[1].Name != "My Station" || !m.stations[1].UserAdded {
		t.Fatalf("expected My Station added, got %+v", m.stations)
	}

	// TrackTitle renders in Now Playing view
	updated, _ = m.Update(playerStatusMsg(player.Status{
		State:      player.StatePlaying,
		Station:    m.stations[0],
		TrackTitle: "Arijit Singh - Tum Hi Ho",
		Volume:     80,
	}))
	m = updated.(Model)
	if !strings.Contains(m.View(), "Track: Arijit Singh - Tum Hi Ho") {
		t.Fatalf("expected TrackTitle in View(), got:\n%s", m.View())
	}
}

type mockDiscoverer struct {
	results []discovery.SearchResult
	err     error
}

func (d mockDiscoverer) Search(_ context.Context, _ string, _ int) ([]discovery.SearchResult, error) {
	return d.results, d.err
}

func TestModelDiscoverAndImportStation(t *testing.T) {
	fp := newFakePlayer()
	var savedCount int
	m := NewModel(fp, config.Config{
		Version: 1,
		Volume:  80,
		Stations: []stream.Station{
			{Name: "Existing", URL: "https://example.com/1"},
		},
	}, func(cfg config.Config) error {
		savedCount++
		return nil
	})
	m.SetDiscoverer(mockDiscoverer{
		results: []discovery.SearchResult{
			{
				Name:    "Radio Mirchi",
				URL:     "https://example.com/mirchi.mp3",
				Country: "India",
				Tags:    "bollywood",
				Codec:   "MP3",
				Bitrate: 128,
			},
		},
	})

	// Press 'r' to open discover modal
	m = sendRunes(m, "r")
	if m.mode != modeDiscover {
		t.Fatalf("expected modeDiscover, got %v", m.mode)
	}

	m = sendRunes(m, "mirchi")
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("expected async search command")
	}

	msg := cmd()
	updated, _ = m.Update(msg)
	m = updated.(Model)
	if len(m.discoverResults) != 1 {
		t.Fatalf("expected 1 discovery result, got %d", len(m.discoverResults))
	}

	// Press Enter to import selected discovery result
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.mode != modeBrowse {
		t.Fatalf("expected modeBrowse after import, got %v", m.mode)
	}
	if len(m.stations) != 2 || m.stations[1].Name != "Radio Mirchi" || !m.stations[1].UserAdded {
		t.Fatalf("expected Radio Mirchi imported, got %+v", m.stations)
	}
	if savedCount == 0 {
		t.Fatal("expected config to be persisted on import")
	}
}

func TestModelVisualizerToggleAndResponsivePane(t *testing.T) {
	fp := newFakePlayer()
	m := NewModel(fp, config.Config{
		Version: 1,
		Volume:  80,
		Stations: []stream.Station{
			{Name: "Radio Mirchi", URL: "https://example.com/1"},
		},
	}, nil)

	// Visualizer starts closed by default even on wide terminal
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 110, Height: 28})
	m = updated.(Model)
	if strings.Contains(m.View(), "Visualizer") {
		t.Fatal("expected Visualizer pane closed by default")
	}

	// 'v' toggles visualizer on
	m = sendRunes(m, "v")
	if !strings.Contains(m.View(), "Visualizer") {
		t.Fatalf("expected Visualizer pane shown after pressing 'v', got:\n%s", m.View())
	}

	// Narrow terminal hides visualizer automatically
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 75, Height: 24})
	m = updated.(Model)
	if strings.Contains(m.View(), "Visualizer") {
		t.Fatal("expected Visualizer pane hidden on narrow terminal")
	}

	// Wide terminal restores it while enabled, and 'v' toggles it off again
	updated, _ = m.Update(tea.WindowSizeMsg{Width: 110, Height: 28})
	m = updated.(Model)
	m = sendRunes(m, "v")
	if strings.Contains(m.View(), "Visualizer") {
		t.Fatal("expected Visualizer pane hidden after pressing 'v' again")
	}
}

func TestHeaderBannerAndFallback(t *testing.T) {
	m := NewModel(newFakePlayer(), config.Config{
		Version: 1,
		Volume:  80,
		Stations: []stream.Station{
			{Name: "Radio Mirchi", URL: "https://example.com/1"},
		},
	}, nil)

	updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = updated.(Model)
	view := m.View()
	if !strings.Contains(view, "▀▄▀▄▀") {
		t.Fatalf("expected large WaveLength banner in wide terminal View(), got:\n%s", view)
	}
	if strings.Contains(view, "IndianRadioGo") {
		t.Fatalf("did not expect old app name in View(), got:\n%s", view)
	}

	updated, _ = m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	m = updated.(Model)
	narrowView := m.View()
	if !strings.Contains(narrowView, "WaveLength") {
		t.Fatalf("expected compact WaveLength header in narrow terminal View(), got:\n%s", narrowView)
	}
}

func TestImportDiscoveredStationRejectsInvalidScheme(t *testing.T) {
	m := NewModel(newFakePlayer(), config.Config{Version: 1, Volume: 80}, nil)
	m.mode = modeDiscover
	m.importDiscoveredStation(discovery.SearchResult{
		Name: "Legacy MMS",
		URL:  "mms://stream.example.com/live",
	})
	if len(m.stations) != 0 {
		t.Fatalf("expected invalid URL scheme to be rejected, got %d stations", len(m.stations))
	}
	if m.discoverErr == "" {
		t.Fatal("expected discoverErr to be set for invalid URL scheme")
	}
}

func TestStaleDiscoverResultsIgnoredWhenModalClosed(t *testing.T) {
	m := NewModel(newFakePlayer(), config.Config{Version: 1, Volume: 80}, nil)
	m.mode = modeBrowse
	m.discoverLoading = false

	updated, _ := m.Update(discoverResultsMsg{
		results: []discovery.SearchResult{{Name: "Late Station", URL: "https://example.com/late.mp3"}},
	})
	m = updated.(Model)
	if len(m.discoverResults) != 0 {
		t.Fatalf("expected stale discoverResultsMsg to be ignored outside modeDiscover, got %d", len(m.discoverResults))
	}
}

func TestDiscoverModalShowsFFmpegWarningForAACWhenMissing(t *testing.T) {
	m := NewModel(newFakePlayer(), config.Config{Version: 1, Volume: 80}, nil)
	m.hasFFmpeg = false
	m.mode = modeDiscover
	m.width = 100
	m.height = 30
	m.discoverResults = []discovery.SearchResult{
		{Name: "AAC Plus FM", URL: "https://example.com/aac", Country: "US", Codec: "AAC+", Bitrate: 64},
	}

	view := m.View()
	if !strings.Contains(view, "needs ffmpeg") {
		t.Fatalf("expected discover modal to mark AAC+ station with 'needs ffmpeg', got:\n%s", view)
	}
	if !strings.Contains(view, "ffmpeg not found in PATH") {
		t.Fatalf("expected discover modal to show ffmpeg missing note, got:\n%s", view)
	}
}
