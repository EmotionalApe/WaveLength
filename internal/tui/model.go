package tui

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"wavelength/internal/config"
	"wavelength/internal/discovery"
	"wavelength/internal/player"
	"wavelength/internal/stream"
)

const volumeStep = 5

type uiMode int

const (
	modeBrowse uiMode = iota
	modeSearch
	modeAddStation
	modeDiscover
	modeConfirmDelete
)

// Discoverer searches an external station directory.
type Discoverer interface {
	Search(ctx context.Context, query string, limit int) ([]discovery.SearchResult, error)
}

// PlayerController defines the playback operations required by the TUI.
type PlayerController interface {
	Play(station stream.Station)
	Stop()
	TogglePlayPause(fallback stream.Station)
	AdjustVolume(delta int)
	ToggleMute()
	Status() player.Status
	Spectrum() [player.SpectrumBands]float64
	Events() <-chan player.Status
	Close()
}

type playerStatusMsg player.Status
type tickMsg time.Time
type discoverResultsMsg struct {
	results []discovery.SearchResult
	err     error
}

// Model is the Bubble Tea model for WaveLength.
type Model struct {
	player        PlayerController
	cfgVersion    int
	lastPlayedURL string
	saveFn        func(config.Config) error

	stations []stream.Station
	filtered []int
	cursor   int
	offset   int
	favOnly  bool

	mode      uiMode
	search    textinput.Model
	addName   textinput.Model
	addURL    textinput.Model
	addFocus  int
	addErr    string

	discoverer         Discoverer
	discoverInput      textinput.Model
	discoverResults    []discovery.SearchResult
	discoverCursor     int
	discoverLoading    bool
	discoverErr        string
	discoverFocusInput bool

	notice            string
	confirmDeleteIdx  int
	confirmDeleteName string
	hasFFmpeg         bool
	showHelp          bool
	showVisualizer bool
	spectrum       [player.SpectrumBands]float64
	peaks          [player.SpectrumBands]float64
	help           help.Model
	keys      keyMap
	styles    styles

	status player.Status
	width  int
	height int
}

// NewModel creates a new TUI Model from loaded config and a persistence callback.
func NewModel(p PlayerController, cfg config.Config, saveFn func(config.Config) error) Model {
	ti := textinput.New()
	ti.Placeholder = "Filter stations by name or genre..."
	ti.CharLimit = 64

	nameInput := textinput.New()
	nameInput.Placeholder = "e.g. Radio Mirchi"
	nameInput.CharLimit = 64

	urlInput := textinput.New()
	urlInput.Placeholder = "https://stream.example.com/radio.mp3"
	urlInput.CharLimit = 256

	discInput := textinput.New()
	discInput.Placeholder = "name, country:India, tag:jazz, lang:hindi"
	discInput.CharLimit = 64

	h := help.New()
	h.ShowAll = true

	stations := make([]stream.Station, len(cfg.Stations))
	copy(stations, cfg.Stations)

	m := Model{
		player:        p,
		cfgVersion:    cfg.Version,
		lastPlayedURL: cfg.LastPlayedURL,
		saveFn:        saveFn,
		stations:      stations,
		search:        ti,
		addName:       nameInput,
		addURL:        urlInput,
		discoverer:     discovery.NewClient(),
		discoverInput:  discInput,
		hasFFmpeg:      player.HasFFmpeg(),
		showVisualizer: false,
		help:           h,
		keys:          defaultKeyMap(),
		styles:        defaultStyles(),
		status:        p.Status(),
		width:         80,
		height:        24,
	}
	m.applyFilter()
	m.selectStationByURL(cfg.LastPlayedURL)
	return m
}

// SetDiscoverer overrides the Radio Browser discovery client (useful for tests).
func (m *Model) SetDiscoverer(d Discoverer) {
	m.discoverer = d
}

// Init starts listening for player status events and the UI timer tick.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		waitForPlayerEvent(m.player.Events()),
		tickCmd(m.isVisualizerActive()),
	)
}

// Update handles keyboard input, window resizing, and player status messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.help.Width = msg.Width
		m.ensureCursorVisible()
		return m, nil

	case playerStatusMsg:
		m.status = player.Status(msg)
		return m, waitForPlayerEvent(m.player.Events())

	case tickMsg:
		if m.status.State == player.StatePlaying {
			if !m.status.StartedAt.IsZero() {
				m.status.Elapsed = time.Since(m.status.StartedAt)
			}
			m.spectrum = m.player.Spectrum()
			for i := range m.peaks {
				if m.spectrum[i] >= m.peaks[i] {
					m.peaks[i] = m.spectrum[i]
				} else {
					m.peaks[i] = max(0, m.peaks[i]-0.018)
				}
			}
		} else {
			m.spectrum = [player.SpectrumBands]float64{}
			for i := range m.peaks {
				m.peaks[i] = max(0, m.peaks[i]-0.03)
			}
		}
		return m, tickCmd(m.isVisualizerActive())

	case discoverResultsMsg:
		if m.mode != modeDiscover || !m.discoverLoading {
			return m, nil
		}
		m.discoverLoading = false
		if msg.err != nil {
			m.discoverErr = msg.err.Error()
			m.discoverResults = nil
			return m, nil
		}
		m.discoverErr = ""
		m.discoverResults = msg.results
		m.discoverCursor = 0
		if len(m.discoverResults) > 0 {
			m.discoverFocusInput = false
			m.discoverInput.Blur()
		}
		return m, nil

	case tea.KeyMsg:
		switch m.mode {
		case modeSearch:
			return m.updateSearch(msg)
		case modeAddStation:
			return m.updateAddStation(msg)
		case modeDiscover:
			return m.updateDiscover(msg)
		case modeConfirmDelete:
			return m.updateConfirmDelete(msg)
		default:
			return m.updateNormal(msg)
		}
	}

	return m, nil
}

func (m Model) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Clear):
		m.mode = modeBrowse
		m.search.Blur()
		m.search.SetValue("")
		m.applyFilter()
		return m, nil

	case key.Matches(msg, m.keys.Play):
		m.mode = modeBrowse
		m.search.Blur()
		if st, ok := m.selectedStation(); ok {
			m.playStation(st)
		}
		return m, nil

	case msg.Type == tea.KeyCtrlC:
		m.player.Close()
		return m, tea.Quit
	}

	var cmd tea.Cmd
	m.search, cmd = m.search.Update(msg)
	m.applyFilter()
	return m, cmd
}

func (m Model) updateAddStation(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		m.player.Close()
		return m, tea.Quit

	case tea.KeyEsc:
		m.mode = modeBrowse
		m.addName.Blur()
		m.addURL.Blur()
		m.addErr = ""
		return m, nil

	case tea.KeyTab, tea.KeyShiftTab, tea.KeyUp, tea.KeyDown:
		m.addFocus = 1 - m.addFocus
		if m.addFocus == 0 {
			m.addURL.Blur()
			return m, m.addName.Focus()
		}
		m.addName.Blur()
		return m, m.addURL.Focus()

	case tea.KeyEnter:
		if m.addFocus == 0 && strings.TrimSpace(m.addURL.Value()) == "" {
			m.addFocus = 1
			m.addName.Blur()
			return m, m.addURL.Focus()
		}
		name := strings.TrimSpace(m.addName.Value())
		rawURL := strings.TrimSpace(m.addURL.Value())
		if name == "" {
			m.addErr = "Station name is required."
			return m, nil
		}
		if !isValidStreamURL(rawURL) {
			m.addErr = "Enter a valid http:// or https:// stream URL."
			return m, nil
		}

		st := stream.Station{
			Name:      name,
			URL:       rawURL,
			UserAdded: true,
		}
		m.stations = append(m.stations, st)
		m.mode = modeBrowse
		m.addName.Blur()
		m.addURL.Blur()
		m.addErr = ""
		m.favOnly = false
		m.search.SetValue("")
		m.applyFilter()
		m.selectStationByURL(rawURL)
		m.notice = "Added station: " + name
		m.persistConfig()
		return m, nil
	}

	var cmd tea.Cmd
	if m.addFocus == 0 {
		m.addName, cmd = m.addName.Update(msg)
	} else {
		m.addURL, cmd = m.addURL.Update(msg)
	}
	return m, cmd
}

func (m Model) updateNormal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.notice = ""

	switch {
	case key.Matches(msg, m.keys.Quit):
		m.player.Close()
		return m, tea.Quit

	case key.Matches(msg, m.keys.Help):
		m.showHelp = !m.showHelp
		m.ensureCursorVisible()
		return m, nil

	case key.Matches(msg, m.keys.Visualizer):
		m.showVisualizer = !m.showVisualizer
		return m, nil

	case key.Matches(msg, m.keys.Search):
		m.mode = modeSearch
		return m, m.search.Focus()

	case key.Matches(msg, m.keys.Add):
		m.mode = modeAddStation
		m.addName.SetValue("")
		m.addURL.SetValue("")
		m.addErr = ""
		m.addFocus = 0
		m.addURL.Blur()
		return m, m.addName.Focus()

	case key.Matches(msg, m.keys.Delete):
		m.requestDeleteSelectedStation()
		return m, nil

	case key.Matches(msg, m.keys.Discover):
		m.mode = modeDiscover
		m.discoverInput.SetValue("")
		m.discoverResults = nil
		m.discoverCursor = 0
		m.discoverLoading = false
		m.discoverErr = ""
		m.discoverFocusInput = true
		return m, m.discoverInput.Focus()

	case key.Matches(msg, m.keys.Favorite):
		m.toggleSelectedFavorite()
		return m, nil

	case key.Matches(msg, m.keys.FavFilter):
		m.favOnly = !m.favOnly
		m.applyFilter()
		return m, nil

	case key.Matches(msg, m.keys.Clear):
		if m.search.Value() != "" || m.favOnly {
			m.search.SetValue("")
			m.favOnly = false
			m.applyFilter()
		} else if m.showHelp {
			m.showHelp = false
		}
		return m, nil

	case key.Matches(msg, m.keys.Up):
		m.moveCursor(-1)
		return m, nil

	case key.Matches(msg, m.keys.Down):
		m.moveCursor(1)
		return m, nil

	case key.Matches(msg, m.keys.Play):
		if st, ok := m.selectedStation(); ok {
			m.playStation(st)
		}
		return m, nil

	case key.Matches(msg, m.keys.Stop):
		st, _ := m.selectedStation()
		m.player.TogglePlayPause(st)
		return m, nil

	case key.Matches(msg, m.keys.Next):
		m.playAdjacent(1)
		return m, nil

	case key.Matches(msg, m.keys.Prev):
		m.playAdjacent(-1)
		return m, nil

	case key.Matches(msg, m.keys.VolUp):
		m.player.AdjustVolume(volumeStep)
		m.persistConfig()
		return m, nil

	case key.Matches(msg, m.keys.VolDown):
		m.player.AdjustVolume(-volumeStep)
		m.persistConfig()
		return m, nil

	case key.Matches(msg, m.keys.Mute):
		m.player.ToggleMute()
		m.persistConfig()
		return m, nil
	}

	return m, nil
}

func (m *Model) playStation(st stream.Station) {
	m.player.Play(st)
	m.lastPlayedURL = st.URL
	m.persistConfig()
}

func (m *Model) toggleSelectedFavorite() {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return
	}
	idx := m.filtered[m.cursor]
	m.stations[idx].Favorite = !m.stations[idx].Favorite
	m.applyFilter()
	m.persistConfig()
}

func (m *Model) requestDeleteSelectedStation() {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return
	}
	idx := m.filtered[m.cursor]
	target := m.stations[idx]
	if !target.UserAdded {
		m.notice = "Only user-added stations can be deleted."
		return
	}
	m.mode = modeConfirmDelete
	m.confirmDeleteIdx = idx
	m.confirmDeleteName = target.Name
	m.notice = ""
}

func (m Model) updateConfirmDelete(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch strings.ToLower(msg.String()) {
	case "y", "enter":
		m.deleteStationAt(m.confirmDeleteIdx)
		m.mode = modeBrowse
		return m, nil
	case "n", "esc":
		m.mode = modeBrowse
		m.notice = "Delete cancelled."
		return m, nil
	default:
		return m, nil
	}
}

func (m *Model) deleteStationAt(idx int) {
	if idx < 0 || idx >= len(m.stations) {
		return
	}
	target := m.stations[idx]
	if !target.UserAdded {
		m.notice = "Only user-added stations can be deleted."
		return
	}

	if m.status.Station.URL == target.URL && m.status.State != player.StateIdle {
		m.player.Stop()
	}
	m.stations = append(m.stations[:idx], m.stations[idx+1:]...)
	m.applyFilter()
	m.notice = "Deleted station: " + target.Name
	m.persistConfig()
}

func (m *Model) persistConfig() {
	if m.saveFn == nil {
		return
	}
	st := m.player.Status()
	cfg := config.Config{
		Version:       m.cfgVersion,
		Volume:        st.Volume,
		Muted:         st.Muted,
		LastPlayedURL: m.lastPlayedURL,
		Stations:      m.stations,
	}
	if err := m.saveFn(cfg); err != nil {
		m.notice = "Failed to save config: " + err.Error()
	}
}

func (m *Model) selectStationByURL(targetURL string) {
	if targetURL == "" {
		return
	}
	for pos, idx := range m.filtered {
		if m.stations[idx].URL == targetURL {
			m.cursor = pos
			m.ensureCursorVisible()
			return
		}
	}
}

func (m *Model) applyFilter() {
	query := strings.ToLower(strings.TrimSpace(m.search.Value()))
	m.filtered = m.filtered[:0]
	for i, st := range m.stations {
		if m.favOnly && !st.Favorite {
			continue
		}
		if query == "" ||
			strings.Contains(strings.ToLower(st.Name), query) ||
			strings.Contains(strings.ToLower(st.Genre), query) {
			m.filtered = append(m.filtered, i)
		}
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
	}
	m.offset = 0
	m.ensureCursorVisible()
}

func (m *Model) moveCursor(delta int) {
	if len(m.filtered) == 0 {
		return
	}
	m.cursor = (m.cursor + delta + len(m.filtered)) % len(m.filtered)
	m.ensureCursorVisible()
}

func (m *Model) playAdjacent(delta int) {
	if len(m.filtered) == 0 {
		return
	}
	m.moveCursor(delta)
	if st, ok := m.selectedStation(); ok {
		m.playStation(st)
	}
}

func (m Model) selectedStation() (stream.Station, bool) {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return stream.Station{}, false
	}
	return m.stations[m.filtered[m.cursor]], true
}

func (m *Model) visibleRows() int {
	reserved := 16
	if m.showHelp {
		reserved += 7
	}
	if m.mode == modeAddStation {
		reserved += 6
	}
	if m.mode == modeDiscover {
		reserved += 12
	}
	rows := m.height - reserved
	if rows < 4 {
		return 4
	}
	return rows
}

func (m *Model) ensureCursorVisible() {
	rows := m.visibleRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	} else if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m Model) updateDiscover(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		m.player.Close()
		return m, tea.Quit

	case tea.KeyEsc:
		m.mode = modeBrowse
		m.discoverInput.Blur()
		m.discoverErr = ""
		m.discoverLoading = false
		return m, nil

	case tea.KeyTab:
		if len(m.discoverResults) > 0 {
			m.discoverFocusInput = !m.discoverFocusInput
			if m.discoverFocusInput {
				return m, m.discoverInput.Focus()
			}
			m.discoverInput.Blur()
		}
		return m, nil
	}

	if m.discoverFocusInput {
		if msg.Type == tea.KeyEnter {
			query := strings.TrimSpace(m.discoverInput.Value())
			if query == "" {
				m.discoverErr = "Enter a station name, country:X, tag:X, or lang:X."
				return m, nil
			}
			if m.discoverer == nil {
				m.discoverErr = "Radio Browser discovery is unavailable."
				return m, nil
			}
			m.discoverLoading = true
			m.discoverErr = ""
			m.discoverResults = nil
			m.discoverCursor = 0
			return m, runDiscoverCmd(m.discoverer, query)
		}
		var cmd tea.Cmd
		m.discoverInput, cmd = m.discoverInput.Update(msg)
		return m, cmd
	}

	switch {
	case key.Matches(msg, m.keys.Search):
		m.discoverFocusInput = true
		return m, m.discoverInput.Focus()

	case key.Matches(msg, m.keys.Up):
		if len(m.discoverResults) > 0 {
			m.discoverCursor = (m.discoverCursor - 1 + len(m.discoverResults)) % len(m.discoverResults)
		}
		return m, nil

	case key.Matches(msg, m.keys.Down):
		if len(m.discoverResults) > 0 {
			m.discoverCursor = (m.discoverCursor + 1) % len(m.discoverResults)
		}
		return m, nil

	case key.Matches(msg, m.keys.Play):
		if m.discoverCursor >= 0 && m.discoverCursor < len(m.discoverResults) {
			m.importDiscoveredStation(m.discoverResults[m.discoverCursor])
		}
		return m, nil
	}

	return m, nil
}

func (m *Model) importDiscoveredStation(res discovery.SearchResult) {
	st := res.ToStation()
	if !isValidStreamURL(st.URL) {
		m.discoverErr = "Station uses an unsupported URL scheme (requires http:// or https://)."
		return
	}
	for _, existing := range m.stations {
		if existing.URL == st.URL {
			m.mode = modeBrowse
			m.discoverInput.Blur()
			m.favOnly = false
			m.search.SetValue("")
			m.applyFilter()
			m.selectStationByURL(st.URL)
			m.notice = "Station already exists: " + existing.Name
			return
		}
	}

	m.stations = append(m.stations, st)
	m.mode = modeBrowse
	m.discoverInput.Blur()
	m.favOnly = false
	m.search.SetValue("")
	m.applyFilter()
	m.selectStationByURL(st.URL)
	m.notice = "Imported station: " + st.Name
	m.persistConfig()
}

func isValidStreamURL(rawURL string) bool {
	parsed, err := url.ParseRequestURI(rawURL)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func runDiscoverCmd(d Discoverer, query string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		results, err := d.Search(ctx, query, 20)
		return discoverResultsMsg{results: results, err: err}
	}
}

func waitForPlayerEvent(events <-chan player.Status) tea.Cmd {
	return func() tea.Msg {
		st, ok := <-events
		if !ok {
			return nil
		}
		return playerStatusMsg(st)
	}
}

func (m Model) isVisualizerActive() bool {
	return m.showVisualizer && m.width >= 90 && m.status.State == player.StatePlaying
}

func tickCmd(fast bool) tea.Cmd {
	interval := time.Second
	if fast {
		interval = 33 * time.Millisecond
	}
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}
