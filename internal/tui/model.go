package tui

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"internetradio/internal/player"
	"internetradio/internal/stream"
)

const volumeStep = 5

// PlayerController defines the playback operations required by the TUI.
type PlayerController interface {
	Play(station stream.Station)
	Stop()
	TogglePlayPause(fallback stream.Station)
	AdjustVolume(delta int)
	ToggleMute()
	Status() player.Status
	Events() <-chan player.Status
	Close()
}

type playerStatusMsg player.Status
type tickMsg time.Time

// Model is the Bubble Tea model for IndianRadioGo.
type Model struct {
	player   PlayerController
	stations []stream.Station
	filtered []int
	cursor   int
	offset   int

	searching bool
	search    textinput.Model
	showHelp  bool
	help      help.Model
	keys      keyMap
	styles    styles

	status player.Status
	width  int
	height int
}

// NewModel creates a new TUI Model for the given player and station list.
func NewModel(p PlayerController, stations []stream.Station) Model {
	ti := textinput.New()
	ti.Placeholder = "Filter stations by name or genre..."
	ti.CharLimit = 64

	h := help.New()
	h.ShowAll = true

	m := Model{
		player:   p,
		stations: stations,
		search:   ti,
		help:     h,
		keys:     defaultKeyMap(),
		styles:   defaultStyles(),
		status:   p.Status(),
		width:    80,
		height:   24,
	}
	m.applyFilter()
	return m
}

// Init starts listening for player status events and the UI timer tick.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		waitForPlayerEvent(m.player.Events()),
		tickCmd(),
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
		if m.status.State == player.StatePlaying && !m.status.StartedAt.IsZero() {
			m.status.Elapsed = time.Since(m.status.StartedAt)
		}
		return m, tickCmd()

	case tea.KeyMsg:
		if m.searching {
			return m.updateSearch(msg)
		}
		return m.updateNormal(msg)
	}

	return m, nil
}

func (m Model) updateSearch(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Clear):
		m.searching = false
		m.search.Blur()
		m.search.SetValue("")
		m.applyFilter()
		return m, nil

	case key.Matches(msg, m.keys.Play):
		m.searching = false
		m.search.Blur()
		if st, ok := m.selectedStation(); ok {
			m.player.Play(st)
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

func (m Model) updateNormal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Quit):
		m.player.Close()
		return m, tea.Quit

	case key.Matches(msg, m.keys.Help):
		m.showHelp = !m.showHelp
		m.ensureCursorVisible()
		return m, nil

	case key.Matches(msg, m.keys.Search):
		m.searching = true
		m.search.Focus()
		return m, textinput.Blink

	case key.Matches(msg, m.keys.Clear):
		if m.search.Value() != "" {
			m.search.SetValue("")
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
			m.player.Play(st)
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
		return m, nil

	case key.Matches(msg, m.keys.VolDown):
		m.player.AdjustVolume(-volumeStep)
		return m, nil

	case key.Matches(msg, m.keys.Mute):
		m.player.ToggleMute()
		return m, nil
	}

	return m, nil
}

func (m *Model) applyFilter() {
	query := strings.ToLower(strings.TrimSpace(m.search.Value()))
	m.filtered = m.filtered[:0]
	for i, st := range m.stations {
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
		m.player.Play(st)
	}
}

func (m Model) selectedStation() (stream.Station, bool) {
	if m.cursor < 0 || m.cursor >= len(m.filtered) {
		return stream.Station{}, false
	}
	return m.stations[m.filtered[m.cursor]], true
}

func (m *Model) visibleRows() int {
	reserved := 12
	if m.showHelp {
		reserved += 6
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

func waitForPlayerEvent(events <-chan player.Status) tea.Cmd {
	return func() tea.Msg {
		st, ok := <-events
		if !ok {
			return nil
		}
		return playerStatusMsg(st)
	}
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}
