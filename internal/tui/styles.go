package tui

import (
	"github.com/charmbracelet/lipgloss"

	"vortex/internal/event"
)

var (
	colError   = lipgloss.Color("203") // vermelho
	colWarn    = lipgloss.Color("214") // laranja
	colOK      = lipgloss.Color("78")  // verde
	colInfo    = lipgloss.Color("75")  // azul
	colPerf    = lipgloss.Color("213") // rosa
	colMuted   = lipgloss.Color("244") // cinza
	colCORS    = lipgloss.Color("204")
	colSec     = lipgloss.Color("220")
	colLib     = lipgloss.Color("141") // roxo
	colAccent  = lipgloss.Color("39")
	colBgPanel = lipgloss.Color("236")
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("231")).
			Background(colAccent).
			Padding(0, 1)

	tabActive = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("231")).
			Background(colAccent).
			Padding(0, 1)

	tabInactive = lipgloss.NewStyle().
			Foreground(colMuted).
			Padding(0, 1)

	headerBar = lipgloss.NewStyle().Foreground(colMuted)

	panelBorder = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colMuted)

	detailLabel = lipgloss.NewStyle().Bold(true).Foreground(colAccent)

	footerStyle = lipgloss.NewStyle().Foreground(colMuted)

	keyStyle = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
)

// categoryColor mapeia uma categoria para sua cor de destaque.
func categoryColor(c event.Category) lipgloss.Color {
	switch c {
	case event.CatCORS:
		return colCORS
	case event.CatNetwork:
		return colError
	case event.CatLib:
		return colLib
	case event.CatSecurity:
		return colSec
	case event.CatPerf:
		return colPerf
	case event.CatDeprecation:
		return colWarn
	case event.CatOK:
		return colOK
	case event.CatSystem:
		return colInfo
	default:
		return colWarn // APP
	}
}

func levelColor(l event.Level) lipgloss.Color {
	switch l {
	case event.LevelError:
		return colError
	case event.LevelWarning:
		return colWarn
	case event.LevelInfo:
		return colInfo
	default:
		return colMuted
	}
}

func statusColor(status int) lipgloss.Color {
	switch {
	case status == 0:
		return colMuted
	case status >= 500:
		return colError
	case status >= 400:
		return colWarn
	case status >= 300:
		return colInfo
	default:
		return colOK
	}
}
