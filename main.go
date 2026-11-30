package main

import (
	"fmt"
	"log"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"internetradio/internal/player"
	"internetradio/internal/stream"
	"internetradio/internal/tui"
)

func main() {
	if err := player.InitSpeaker(); err != nil {
		log.Fatalf("Failed to initialize audio device: %v", err)
	}

	p := player.New(player.Options{
		Opener: stream.NewClient(),
	})
	defer p.Close()

	model := tui.NewModel(p, stream.DefaultStations())
	prog := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := prog.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		os.Exit(1)
	}
}
