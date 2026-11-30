package main

import (
	"fmt"
	"log"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"internetradio/internal/config"
	"internetradio/internal/player"
	"internetradio/internal/stream"
	"internetradio/internal/tui"
)

func main() {
	if err := player.InitSpeaker(); err != nil {
		log.Fatalf("Failed to initialize audio device: %v", err)
	}

	cfgPath, err := config.DefaultPath()
	var cfg config.Config
	var saveFn func(config.Config) error
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: could not resolve config path: %v\n", err)
		cfg = config.DefaultConfig()
	} else {
		loaded, loadErr := config.Load(cfgPath)
		if loadErr != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not load config (%s): %v\n", cfgPath, loadErr)
			cfg = config.DefaultConfig()
		} else {
			cfg = loaded
		}
		saveFn = func(c config.Config) error {
			return config.Save(cfgPath, c)
		}
	}

	p := player.New(player.Options{
		Opener:        stream.NewClient(),
		InitialVolume: cfg.Volume,
		InitialMuted:  cfg.Muted,
	})
	defer p.Close()

	model := tui.NewModel(p, cfg, saveFn)
	prog := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := prog.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		os.Exit(1)
	}
}
