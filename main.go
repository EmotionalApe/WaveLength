package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"wavelength/internal/config"
	"wavelength/internal/player"
	"wavelength/internal/stream"
	"wavelength/internal/tui"
)

var version = "dev"

type cliOptions struct {
	station    string
	volume     int
	hasVolume  bool
	configPath string
	version    bool
}

func parseCLI(args []string, stderr io.Writer) (cliOptions, error) {
	var opts cliOptions
	fs := flag.NewFlagSet("wavelength", flag.ContinueOnError)
	fs.SetOutput(stderr)

	fs.StringVar(&opts.station, "station", "", "Start playing a station by name or 1-based index")
	volFlag := fs.Int("volume", -1, "Set initial volume (0-100)")
	fs.StringVar(&opts.configPath, "config", "", "Override default config file path")
	fs.BoolVar(&opts.version, "version", false, "Print application version and exit")

	if err := fs.Parse(args); err != nil {
		return opts, err
	}

	fs.Visit(func(f *flag.Flag) {
		if f.Name == "volume" {
			opts.hasVolume = true
		}
	})
	if opts.hasVolume {
		if *volFlag < 0 || *volFlag > 100 {
			return opts, fmt.Errorf("--volume must be between 0 and 100 (got %d)", *volFlag)
		}
		opts.volume = *volFlag
	}

	return opts, nil
}

func resolveStation(stations []stream.Station, query string) (stream.Station, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return stream.Station{}, errors.New("station query cannot be empty")
	}

	if idx, err := strconv.Atoi(q); err == nil {
		if idx < 1 || idx > len(stations) {
			return stream.Station{}, fmt.Errorf("station index %d out of range (1-%d)", idx, len(stations))
		}
		return stations[idx-1], nil
	}

	lower := strings.ToLower(q)
	for _, st := range stations {
		if strings.ToLower(st.Name) == lower {
			return st, nil
		}
	}
	for _, st := range stations {
		if strings.Contains(strings.ToLower(st.Name), lower) {
			return st, nil
		}
	}

	return stream.Station{}, fmt.Errorf("no station matching %q", query)
}

func loadAppConfig(overridePath string, stderr io.Writer) (config.Config, func(config.Config) error) {
	cfgPath := strings.TrimSpace(overridePath)
	if cfgPath == "" {
		resolved, err := config.DefaultPath()
		if err != nil {
			fmt.Fprintf(stderr, "Warning: could not resolve config path: %v\n", err)
			return config.DefaultConfig(), nil
		}
		cfgPath = resolved
	}

	loaded, err := config.Load(cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "Warning: could not load config (%s): %v\n", cfgPath, err)
		loaded = config.DefaultConfig()
	}

	saveFn := func(c config.Config) error {
		return config.Save(cfgPath, c)
	}
	return loaded, saveFn
}

func main() {
	opts, err := parseCLI(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(2)
	}

	if opts.version {
		fmt.Printf("WaveLength %s\n", version)
		return
	}

	cfg, saveFn := loadAppConfig(opts.configPath, os.Stderr)
	if opts.hasVolume {
		cfg.Volume = opts.volume
	}

	var initialStation *stream.Station
	if opts.station != "" {
		st, err := resolveStation(cfg.Stations, opts.station)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		initialStation = &st
		cfg.LastPlayedURL = st.URL
	}

	if err := player.InitSpeaker(); err != nil {
		log.Fatalf("Failed to initialize audio device: %v", err)
	}

	p := player.New(player.Options{
		Opener:           stream.NewClient(),
		InitialVolume:    cfg.Volume,
		HasInitialVolume: true,
		InitialMuted:     cfg.Muted,
	})
	defer p.Close()

	if initialStation != nil {
		p.Play(*initialStation)
	}

	model := tui.NewModel(p, cfg, saveFn)
	prog := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := prog.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error running TUI: %v\n", err)
		os.Exit(1)
	}
}
