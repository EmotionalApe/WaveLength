package tui

import "github.com/charmbracelet/lipgloss"

type styles struct {
	app           lipgloss.Style
	header        lipgloss.Style
	nowPlayingBox lipgloss.Style
	listBox       lipgloss.Style
	selectedRow   lipgloss.Style
	normalRow     lipgloss.Style
	playingIcon   lipgloss.Style
	mutedText     lipgloss.Style
	badgeIdle     lipgloss.Style
	badgeConn     lipgloss.Style
	badgePlaying  lipgloss.Style
	badgeReconn   lipgloss.Style
	badgeError    lipgloss.Style
	muteBadge     lipgloss.Style
	errorText     lipgloss.Style
	helpBox       lipgloss.Style
}

func defaultStyles() styles {
	return styles{
		app: lipgloss.NewStyle().Padding(1, 2),
		header: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205")).
			MarginBottom(1),
		nowPlayingBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("63")).
			Padding(0, 1).
			MarginBottom(1),
		listBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("240")).
			Padding(0, 1),
		selectedRow: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("229")).
			Background(lipgloss.Color("57")),
		normalRow: lipgloss.NewStyle().
			Foreground(lipgloss.Color("252")),
		playingIcon: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("42")),
		mutedText: lipgloss.NewStyle().
			Foreground(lipgloss.Color("243")),
		badgeIdle: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("245")),
		badgeConn: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("214")),
		badgePlaying: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("42")),
		badgeReconn: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("214")),
		badgeError: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("196")),
		muteBadge: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("196")),
		errorText: lipgloss.NewStyle().
			Foreground(lipgloss.Color("203")),
		helpBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("63")).
			Padding(0, 1).
			MarginTop(1),
	}
}
