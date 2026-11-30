package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"internetradio/internal/player"
)

// View renders the TUI layout.
func (m Model) View() string {
	var b strings.Builder

	b.WriteString(m.styles.header.Render("IndianRadioGo ♪♫"))
	b.WriteByte('\n')
	b.WriteString(m.renderNowPlaying())
	b.WriteByte('\n')
	b.WriteString(m.renderSearchBar())
	b.WriteByte('\n')
	b.WriteString(m.renderStationList())

	if m.showHelp {
		b.WriteByte('\n')
		b.WriteString(m.styles.helpBox.Width(m.boxWidth()).Render(m.help.View(m.keys)))
	} else {
		b.WriteByte('\n')
		b.WriteString(m.styles.mutedText.Render("  ↑/↓ move · enter play · space stop/resume · / search · +/- vol · m mute · ? help · q quit"))
	}

	return m.styles.app.Render(b.String())
}

func (m Model) boxWidth() int {
	w := m.width - 6
	if w < 40 {
		return 40
	}
	return w
}

func (m Model) renderNowPlaying() string {
	st := m.status
	badge := m.renderStateBadge(st)

	var titleLine string
	if st.Station.Name != "" {
		genre := ""
		if st.Station.Genre != "" {
			genre = " · " + st.Station.Genre
		}
		titleLine = fmt.Sprintf("%s  %s%s", badge, st.Station.Name, m.styles.mutedText.Render(genre))
	} else {
		titleLine = fmt.Sprintf("%s  %s", badge, m.styles.mutedText.Render("Select a station and press Enter"))
	}

	volBar := renderVolumeBar(st.Volume, 10)
	volText := fmt.Sprintf("Vol: %s %3d%%", volBar, st.Volume)
	if st.Muted {
		volText += " " + m.styles.muteBadge.Render("[MUTED]")
	}

	elapsedText := "00:00"
	if st.State == player.StatePlaying {
		elapsedText = formatDuration(st.Elapsed)
	}
	metaLine := fmt.Sprintf("Elapsed: %s   %s", elapsedText, volText)

	lines := []string{titleLine, metaLine}
	if st.Err != nil {
		lines = append(lines, m.styles.errorText.Render("Error: "+st.Err.Error()))
	}

	return m.styles.nowPlayingBox.Width(m.boxWidth()).Render(strings.Join(lines, "\n"))
}

func (m Model) renderStateBadge(st player.Status) string {
	switch st.State {
	case player.StateConnecting:
		return m.styles.badgeConn.Render("[Connecting...]")
	case player.StatePlaying:
		return m.styles.badgePlaying.Render("[Playing]")
	case player.StateReconnecting:
		return m.styles.badgeReconn.Render(fmt.Sprintf("[Reconnecting %d/%d...]", st.Attempt, st.MaxAttempts))
	case player.StateError:
		return m.styles.badgeError.Render("[Error]")
	default:
		return m.styles.badgeIdle.Render("[Idle]")
	}
}

func (m Model) renderSearchBar() string {
	if m.searching {
		return "Search: " + m.search.View()
	}
	if m.search.Value() != "" {
		return m.styles.mutedText.Render(fmt.Sprintf("Filter: %q (press / to edit, esc to clear)", m.search.Value()))
	}
	return m.styles.mutedText.Render(fmt.Sprintf("Stations (%d)", len(m.filtered)))
}

func (m Model) renderStationList() string {
	rows := m.visibleRows()
	if len(m.filtered) == 0 {
		return m.styles.listBox.Width(m.boxWidth()).Render(m.styles.mutedText.Render("No stations match your search."))
	}

	end := m.offset + rows
	if end > len(m.filtered) {
		end = len(m.filtered)
	}

	var lines []string
	innerWidth := m.boxWidth() - 4
	for idx := m.offset; idx < end; idx++ {
		st := m.stations[m.filtered[idx]]
		isSelected := idx == m.cursor
		isActive := m.status.Station.URL != "" &&
			m.status.Station.URL == st.URL &&
			(m.status.State == player.StatePlaying || m.status.State == player.StateConnecting || m.status.State == player.StateReconnecting)

		prefix := "  "
		if isActive {
			prefix = m.styles.playingIcon.Render("▶ ")
		} else if isSelected {
			prefix = "> "
		}

		label := st.Name
		if st.Genre != "" {
			label += "  " + m.styles.mutedText.Render("("+st.Genre+")")
		}

		row := prefix + label
		if isSelected {
			row = m.styles.selectedRow.Width(innerWidth).Render(fmt.Sprintf("> %s", st.Name))
			if st.Genre != "" {
				row = m.styles.selectedRow.Width(innerWidth).Render(fmt.Sprintf("> %s (%s)", st.Name, st.Genre))
			}
		} else {
			row = m.styles.normalRow.Render(row)
		}
		lines = append(lines, row)
	}

	return m.styles.listBox.Width(m.boxWidth()).Render(strings.Join(lines, "\n"))
}

func renderVolumeBar(vol, width int) string {
	filled := (vol * width) / 100
	if filled < 0 {
		filled = 0
	}
	if filled > width {
		filled = width
	}
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	h := d / time.Hour
	d -= h * time.Hour
	m := d / time.Minute
	d -= m * time.Minute
	s := d / time.Second
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

var _ = lipgloss.RoundedBorder
