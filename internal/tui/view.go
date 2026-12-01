package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"wavelength/internal/player"
)

const appBanner = `█   █              █                █  █
█ █ █ ▄▀█ █ █ ▄▀█  █   ▄▀█ █▀█ ▄▀█ ▀█▀ █▀█
▀▄▀▄▀ ▀▄█ ▀▄▀ ▀▄▄  █▄▄ ▀▄▄ █ █ ▀▄█  ▀▄ █ █
                               ▄▄▀`

// View renders the TUI layout.
func (m Model) View() string {
	var b strings.Builder

	b.WriteString(m.renderHeader())
	b.WriteByte('\n')
	b.WriteString(m.renderNowPlaying())
	b.WriteByte('\n')
	b.WriteString(m.renderSearchBar())
	b.WriteByte('\n')
	if m.shouldShowVisualizerPane() {
		totalW := m.boxWidth()
		leftW := (totalW * 62) / 100
		rightW := totalW - leftW - 1
		leftBox := m.renderStationListBox(leftW)
		rightBox := m.renderVisualizerBox(rightW, lipgloss.Height(leftBox))
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, leftBox, " ", rightBox))
	} else {
		b.WriteString(m.renderStationListBox(m.boxWidth()))
	}

	if m.mode == modeAddStation {
		b.WriteByte('\n')
		b.WriteString(m.renderAddStationModal())
	} else if m.mode == modeDiscover {
		b.WriteByte('\n')
		b.WriteString(m.renderDiscoverModal())
	} else if m.mode == modeConfirmDelete {
		b.WriteByte('\n')
		b.WriteString(m.renderConfirmDeleteModal())
	} else if m.showHelp {
		b.WriteByte('\n')
		b.WriteString(m.styles.helpBox.Width(m.boxWidth()).Render(m.help.View(m.keys)))
	} else {
		b.WriteByte('\n')
		b.WriteString(m.styles.mutedText.Render("  ↑/↓ move · enter play · space stop · f/F fav · a add · d del · r discover · v viz · / search · ? help · q quit"))
	}

	if m.notice != "" {
		b.WriteByte('\n')
		b.WriteString(m.styles.noticeText.Render("  " + m.notice))
	}

	return m.styles.app.Render(b.String())
}

func (m Model) renderHeader() string {
	if m.boxWidth() < 42 {
		return m.styles.header.Render("WaveLength")
	}
	return m.styles.header.Render(appBanner)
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
		volText += " " + m.styles.muteBadge.Render("muted")
	}

	elapsedText := "00:00"
	if st.State == player.StatePlaying {
		elapsedText = formatDuration(st.Elapsed)
	}
	metaLine := fmt.Sprintf("Elapsed: %s   %s", elapsedText, volText)

	lines := []string{titleLine}
	if st.TrackTitle != "" {
		track := truncateText(st.TrackTitle, max(12, m.boxWidth()-11))
		lines = append(lines, m.styles.trackTitle.Render("Track: "+track))
	}
	lines = append(lines, metaLine)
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
	favTag := ""
	if m.favOnly {
		favTag = m.styles.favBadge.Render(" [★ Favorites]")
	}
	if m.mode == modeSearch {
		return "Search: " + m.search.View() + favTag
	}
	if m.search.Value() != "" {
		return m.styles.mutedText.Render(fmt.Sprintf("Filter: %q (press / to edit, esc to clear)", m.search.Value())) + favTag
	}
	return m.styles.mutedText.Render(fmt.Sprintf("Stations (%d)", len(m.filtered))) + favTag
}

func (m Model) shouldShowVisualizerPane() bool {
	return m.showVisualizer && m.width >= 90 && m.mode != modeAddStation && m.mode != modeDiscover
}

func (m Model) renderStationListBox(boxW int) string {
	rows := m.visibleRows()
	if len(m.filtered) == 0 {
		msg := "No stations match your search."
		if m.favOnly && m.search.Value() == "" {
			msg = "No favorite stations yet. Press f on any station to favorite it."
		}
		return m.styles.listBox.Width(boxW).Render(m.styles.mutedText.Render(msg))
	}

	end := m.offset + rows
	if end > len(m.filtered) {
		end = len(m.filtered)
	}

	var lines []string
	innerWidth := boxW - 4
	for idx := m.offset; idx < end; idx++ {
		st := m.stations[m.filtered[idx]]
		isSelected := idx == m.cursor
		isActive := m.status.Station.URL != "" &&
			m.status.Station.URL == st.URL &&
			(m.status.State == player.StatePlaying || m.status.State == player.StateConnecting || m.status.State == player.StateReconnecting)

		fav := "  "
		if st.Favorite {
			if isSelected {
				fav = "★ "
			} else {
				fav = m.styles.favStar.Render("★ ")
			}
		}

		prefix := "  "
		if isActive {
			if isSelected {
				prefix = "▶ "
			} else {
				prefix = m.styles.playingIcon.Render("▶ ")
			}
		} else if isSelected {
			prefix = "> "
		}

		if isSelected {
			text := fmt.Sprintf("%s%s%s", prefix, fav, st.Name)
			if st.Genre != "" {
				text += fmt.Sprintf(" (%s)", st.Genre)
			}
			text = truncateText(text, innerWidth)
			lines = append(lines, m.styles.selectedRow.Width(innerWidth).Render(text))
		} else {
			maxNameW := max(8, innerWidth-4)
			nameAndGenre := st.Name
			if st.Genre != "" {
				nameAndGenre += "  (" + st.Genre + ")"
			}
			truncated := truncateText(nameAndGenre, maxNameW)
			var label string
			if st.Genre != "" && strings.HasSuffix(truncated, "("+st.Genre+")") {
				namePart := strings.TrimSuffix(truncated, "  ("+st.Genre+")")
				label = namePart + "  " + m.styles.mutedText.Render("("+st.Genre+")")
			} else {
				label = truncated
			}
			lines = append(lines, m.styles.normalRow.Render(prefix+fav+label))
		}
	}

	return m.styles.listBox.Width(boxW).Render(strings.Join(lines, "\n"))
}

var (
	vizBlocks = []string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}
	vizColors = []lipgloss.Color{
		lipgloss.Color("#5EF2D6"), // mint
		lipgloss.Color("#74C7EC"), // sky
		lipgloss.Color("#B4BEFE"), // lavender
		lipgloss.Color("#F5C2E7"), // pastel pink
		lipgloss.Color("#FF8FAB"), // soft pink
	}
)

func (m Model) renderVisualizerBox(boxW, targetHeight int) string {
	numBars := boxW - 2
	if numBars < 16 {
		numBars = 16
	}
	// Reserve 1 line inside the box for the title; box border adds 2 lines vertically.
	barHeight := targetHeight - 3
	if barHeight < 4 {
		barHeight = 4
	}

	titleText := "Visualizer"
	switch {
	case m.status.State != player.StatePlaying:
		titleText += "  " + m.styles.mutedText.Render("Idle")
	case m.status.Muted || m.status.Volume == 0:
		titleText += "  " + m.styles.mutedText.Render("Muted")
	}
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#F5C2E7")).Render(titleText)

	lines := make([]string, 0, barHeight+1)
	lines = append(lines, title)

	for row := barHeight - 1; row >= 0; row-- {
		colorIdx := (row * len(vizColors)) / barHeight
		if colorIdx >= len(vizColors) {
			colorIdx = len(vizColors) - 1
		}
		rowStyle := lipgloss.NewStyle().Foreground(vizColors[colorIdx])

		var rowBuilder strings.Builder
		for i := 0; i < numBars; i++ {
			pos := 0.0
			if numBars > 1 {
				pos = float64(i) * float64(player.SpectrumBands-1) / float64(numBars-1)
			}
			b0 := int(pos)
			b1 := min(b0+1, player.SpectrumBands-1)
			t := pos - float64(b0)

			spec := m.spectrum[b0]*(1-t) + m.spectrum[b1]*t
			peak := m.peaks[b0]*(1-t) + m.peaks[b1]*t

			val := spec * float64(barHeight)
			peakRow := int(peak*float64(barHeight) + 0.5)

			switch {
			case val >= float64(row+1):
				rowBuilder.WriteString(rowStyle.Render("█"))
			case val > float64(row):
				frac := val - float64(row)
				step := int(frac*8 + 0.5)
				if step < 1 {
					step = 1
				} else if step > 8 {
					step = 8
				}
				rowBuilder.WriteString(rowStyle.Render(vizBlocks[step]))
			case peakRow == row && peak > 0.05:
				rowBuilder.WriteString(rowStyle.Render("▪"))
			default:
				rowBuilder.WriteByte(' ')
			}
		}
		lines = append(lines, rowBuilder.String())
	}

	return m.styles.listBox.Width(boxW).Render(strings.Join(lines, "\n"))
}

func (m Model) renderAddStationModal() string {
	lines := []string{
		m.styles.header.MarginBottom(0).Render("Add Custom Station"),
		"Name: " + m.addName.View(),
		"URL:  " + m.addURL.View(),
	}
	if m.addErr != "" {
		lines = append(lines, m.styles.errorText.Render(m.addErr))
	}
	lines = append(lines, m.styles.mutedText.Render("tab switch field · enter save · esc cancel"))
	return m.styles.modalBox.Width(m.boxWidth()).Render(strings.Join(lines, "\n"))
}

func (m Model) renderDiscoverModal() string {
	lines := []string{
		m.styles.header.MarginBottom(0).Render("Discover Online Stations (Radio Browser)"),
		"Query: " + m.discoverInput.View(),
	}

	switch {
	case m.discoverLoading:
		lines = append(lines, m.styles.mutedText.Render("Searching Radio Browser..."))
	case m.discoverErr != "":
		lines = append(lines, m.styles.errorText.Render(m.discoverErr))
	case len(m.discoverResults) > 0:
		const maxVisible = 6
		start := 0
		if m.discoverCursor >= maxVisible {
			start = m.discoverCursor - maxVisible + 1
		}
		end := start + maxVisible
		if end > len(m.discoverResults) {
			end = len(m.discoverResults)
		}
		anyNeedsFFmpeg := false
		for i := start; i < end; i++ {
			res := m.discoverResults[i]
			needsFFmpeg := !m.hasFFmpeg && player.RequiresFFmpeg(res.Codec)
			if needsFFmpeg {
				anyNeedsFFmpeg = true
			}
			prefix := "  "
			if i == m.discoverCursor && !m.discoverFocusInput {
				prefix = "> "
			}
			meta := res.Country
			if res.Codec != "" {
				if meta != "" {
					meta += ", "
				}
				meta += res.Codec
				if res.Bitrate > 0 {
					meta += fmt.Sprintf(" %dkbps", res.Bitrate)
				}
			}
			if needsFFmpeg {
				if meta != "" {
					meta += " · "
				}
				meta += "needs ffmpeg"
			}
			row := prefix + res.Name
			if meta != "" {
				row += " (" + meta + ")"
			}
			row = truncateText(row, m.boxWidth()-4)
			if i == m.discoverCursor && !m.discoverFocusInput {
				lines = append(lines, m.styles.selectedRow.Width(m.boxWidth()-4).Render(row))
			} else {
				lines = append(lines, m.styles.normalRow.Render(row))
			}
		}
		if anyNeedsFFmpeg {
			lines = append(lines, m.styles.errorText.Render("Note: ffmpeg not found in PATH — AAC/FLAC stations require ffmpeg."))
		}
	}

	hint := "enter search · esc cancel"
	if len(m.discoverResults) > 0 {
		if m.discoverFocusInput {
			hint = "enter search · tab browse results · esc cancel"
		} else {
			hint = "↑/↓ select · enter import · tab/[/] edit query · esc cancel"
		}
	}
	lines = append(lines, m.styles.mutedText.Render(hint))
	return m.styles.modalBox.Width(m.boxWidth()).Render(strings.Join(lines, "\n"))
}

func (m Model) renderConfirmDeleteModal() string {
	lines := []string{
		m.styles.header.Render("Delete Station"),
		fmt.Sprintf("Delete %q from your station list?", m.confirmDeleteName),
		m.styles.mutedText.Render("y / enter confirm · n / esc cancel"),
	}
	return m.styles.modalBox.Width(m.boxWidth()).Render(strings.Join(lines, "\n"))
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

func truncateText(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 1 {
		return "…"
	}
	return string(runes[:maxRunes-1]) + "…"
}
