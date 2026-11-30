package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"internetradio/internal/stream"
)

const currentVersion = 1

// Config stores persisted user preferences and radio stations.
type Config struct {
	Version       int              `json:"version"`
	Volume        int              `json:"volume"`
	Muted         bool             `json:"muted"`
	LastPlayedURL string           `json:"last_played_url,omitempty"`
	Stations      []stream.Station `json:"stations"`
}

// DefaultPath returns the OS-specific config.json path for IndianRadioGo.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate user config dir: %w", err)
	}
	return filepath.Join(dir, "indianradio", "config.json"), nil
}

// DefaultConfig returns a fresh Config seeded with default stations and volume.
func DefaultConfig() Config {
	return Config{
		Version:  currentVersion,
		Volume:   80,
		Muted:    false,
		Stations: stream.DefaultStations(),
	}
}

// Load reads Config from path, seeding and saving DefaultConfig if missing.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			cfg := DefaultConfig()
			if saveErr := Save(path, cfg); saveErr != nil {
				return cfg, saveErr
			}
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}

	if cfg.Version == 0 {
		cfg.Version = currentVersion
	}
	if cfg.Volume < 0 {
		cfg.Volume = 0
	} else if cfg.Volume > 100 {
		cfg.Volume = 100
	}

	return cfg, nil
}

// Save writes Config atomically to path, creating parent directories if needed.
func Save(path string, cfg Config) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	if cfg.Version == 0 {
		cfg.Version = currentVersion
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpName := tmp.Name()

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}

	cleanup = false
	return nil
}
