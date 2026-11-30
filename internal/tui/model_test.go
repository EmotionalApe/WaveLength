package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"internetradio/internal/player"
	"internetradio/internal/stream"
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

func (f *fakePlayer) Play(st stream.Station)            { f.played = append(f.played, st) }
func (f *fakePlayer) Stop()                             { f.stopped++ }
func (f *fakePlayer) TogglePlayPause(_ stream.Station)  { f.toggled++ }
func (f *fakePlayer) AdjustVolume(delta int)            { f.volDelta += delta }
func (f *fakePlayer) ToggleMute()                       { f.muted = !f.muted }
func (f *fakePlayer) Status() player.Status             { return player.Status{Volume: 80} }
func (f *fakePlayer) Events() <-chan player.Status      { return f.events }
func (f *fakePlayer) Close()                            { f.closed = true }

func TestModelNavigationSearchAndPlaybackKeys(t *testing.T) {
	stations := []stream.Station{
		{Name: "Heart 80s", URL: "http://example.com/1", Genre: "80s"},
		{Name: "Hits of Bollywood", URL: "http://example.com/2", Genre: "Bollywood"},
		{Name: "Chillout Radio", URL: "http://example.com/3", Genre: "Chillout"},
	}
	fp := newFakePlayer()
	m := NewModel(fp, stations)

	// Move down and press Enter
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)

	if len(fp.played) != 1 || fp.played[0].Name != "Hits of Bollywood" {
		t.Fatalf("expected Hits of Bollywood to play, got %+v", fp.played)
	}

	// Search filter for "chill"
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = updated.(Model)
	for _, r := range "chill" {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(Model)
	}
	if len(m.filtered) != 1 {
		t.Fatalf("expected 1 filtered station, got %d", len(m.filtered))
	}

	// Clear search with Esc
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if len(m.filtered) != 3 || m.searching {
		t.Fatalf("expected all 3 stations after Esc, got %d (searching=%v)", len(m.filtered), m.searching)
	}

	// Volume, mute, and quit
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'+'}})
	m = updated.(Model)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	m = updated.(Model)
	if fp.volDelta != volumeStep || !fp.muted {
		t.Fatalf("unexpected volume/mute state: volDelta=%d muted=%v", fp.volDelta, fp.muted)
	}

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if !fp.closed || cmd == nil {
		t.Fatalf("expected player.Close() and tea.Quit on 'q'")
	}
}
