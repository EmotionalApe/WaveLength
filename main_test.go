package main

import (
	"bytes"
	"path/filepath"
	"testing"

	"internetradio/internal/config"
	"internetradio/internal/stream"
)

func TestParseCLI(t *testing.T) {
	var stderr bytes.Buffer

	opts, err := parseCLI([]string{"--station", "2", "--volume", "65", "--config", "/tmp/cfg.json"}, &stderr)
	if err != nil {
		t.Fatalf("parseCLI returned error: %v", err)
	}
	if opts.station != "2" {
		t.Fatalf("expected station=2, got %q", opts.station)
	}
	if !opts.hasVolume || opts.volume != 65 {
		t.Fatalf("expected volume=65 (hasVolume=true), got %d (%v)", opts.volume, opts.hasVolume)
	}
	if opts.configPath != "/tmp/cfg.json" {
		t.Fatalf("expected configPath=/tmp/cfg.json, got %q", opts.configPath)
	}
}

func TestParseCLIRejectsInvalidVolume(t *testing.T) {
	var stderr bytes.Buffer
	if _, err := parseCLI([]string{"--volume", "150"}, &stderr); err == nil {
		t.Fatal("expected error for volume > 100")
	}
	if _, err := parseCLI([]string{"--volume", "-5"}, &stderr); err == nil {
		t.Fatal("expected error for volume < 0")
	}
}

func TestParseCLIVersion(t *testing.T) {
	var stderr bytes.Buffer
	opts, err := parseCLI([]string{"--version"}, &stderr)
	if err != nil {
		t.Fatalf("parseCLI returned error: %v", err)
	}
	if !opts.version {
		t.Fatal("expected version=true")
	}
}

func TestResolveStation(t *testing.T) {
	stations := []stream.Station{
		{Name: "Hits Now", URL: "https://example.com/1"},
		{Name: "Radio City", URL: "https://example.com/2"},
		{Name: "Hindi Retro", URL: "https://example.com/3"},
	}

	st, err := resolveStation(stations, "2")
	if err != nil || st.Name != "Radio City" {
		t.Fatalf("expected index 2 -> Radio City, got %+v (err=%v)", st, err)
	}

	st, err = resolveStation(stations, "hindi retro")
	if err != nil || st.Name != "Hindi Retro" {
		t.Fatalf("expected case-insensitive exact match, got %+v (err=%v)", st, err)
	}

	st, err = resolveStation(stations, "hits")
	if err != nil || st.Name != "Hits Now" {
		t.Fatalf("expected substring match, got %+v (err=%v)", st, err)
	}

	if _, err := resolveStation(stations, "99"); err == nil {
		t.Fatal("expected out-of-range index error")
	}
	if _, err := resolveStation(stations, "nonexistent"); err == nil {
		t.Fatal("expected not-found error")
	}
}

func TestLoadAppConfigOverride(t *testing.T) {
	var stderr bytes.Buffer
	cfgPath := filepath.Join(t.TempDir(), "custom-config.json")

	cfg, saveFn := loadAppConfig(cfgPath, &stderr)
	if len(cfg.Stations) == 0 {
		t.Fatal("expected default stations seeded at override path")
	}
	if saveFn == nil {
		t.Fatal("expected non-nil saveFn")
	}

	cfg.Volume = 42
	if err := saveFn(cfg); err != nil {
		t.Fatalf("saveFn failed: %v", err)
	}

	reloaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("config.Load failed: %v", err)
	}
	if reloaded.Volume != 42 {
		t.Fatalf("expected persisted volume 42, got %d", reloaded.Volume)
	}
}
