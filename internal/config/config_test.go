package config

import (
	"os"
	"path/filepath"
	"testing"

	"internetradio/internal/stream"
)

func TestLoadSeedsDefaultConfigOnFirstRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "indianradio", "config.json")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Version != currentVersion || cfg.Volume != 80 || len(cfg.Stations) == 0 {
		t.Fatalf("unexpected seeded config: %+v", cfg)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected config.json to be created at %s: %v", path, err)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	want := Config{
		Version:       1,
		Volume:        65,
		Muted:         true,
		LastPlayedURL: "https://example.com/custom.mp3",
		Stations: []stream.Station{
			{Name: "Heart 80s", URL: "https://media-ice.musicradio.com/Heart80sMP3", Favorite: true},
			{Name: "Custom", URL: "https://example.com/custom.mp3", UserAdded: true},
		},
	}

	if err := Save(path, want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if got.Volume != want.Volume || got.Muted != want.Muted || got.LastPlayedURL != want.LastPlayedURL {
		t.Fatalf("mismatch: got %+v, want %+v", got, want)
	}
	if len(got.Stations) != 2 || !got.Stations[0].Favorite || !got.Stations[1].UserAdded {
		t.Fatalf("stations mismatch: %+v", got.Stations)
	}
}
