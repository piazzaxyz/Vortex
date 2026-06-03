package tui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"vortex/internal/config"
)

// navigateMsg pede ao modelo pai para navegar o navegador ate a URL.
type navigateMsg string

type envInputMode int

const (
	envBrowse envInputMode = iota
	envInputURL
	envInputName
)

// envPanel e o gerenciador interativo de ambientes (dev/staging/prod) e URLs.
type envPanel struct {
	cfg    *config.Config
	cursor int
	mode   envInputMode
	input  textinput.Model
	closed bool
	status string

	width, height int
}

func newEnvPanel(cfg *config.Config) envPanel {
	ti := textinput.New()
	ti.CharLimit = 2048
	ti.Prompt = "› "
	return envPanel{cfg: cfg, input: ti}
}

func (p *envPanel) setSize(w, h int) {
	p.width, p.height = w, h
	p.input.Width = w - 6
}

func (p *envPanel) inputting() bool {
	return p.mode == envInputURL || p.mode == envInputName
}

func (p envPanel) Update(msg tea.KeyMsg) (envPanel, tea.Cmd) {
	if p.inputting() {
		return p.updateInput(msg)
	}
	return p.updateBrowse(msg)
}

func (p envPanel) updateInput(msg tea.KeyMsg) (envPanel, tea.Cmd) {
	switch msg.String() {
	case "esc":
		p.mode = envBrowse
		p.input.Blur()
		return p, nil
	case "enter":
		val := strings.TrimSpace(p.input.Value())
		if val != "" {
			switch p.mode {
			case envInputURL:
				p.cfg.AddURL(val)
				p.status = "URL adicionada"
			case envInputName:
				p.cfg.AddEnv(val)
				p.cursor = 0
				p.status = "ambiente \"" + val + "\" criado e ativado"
			}
			_ = p.cfg.Save()
		}
		p.mode = envBrowse
		p.input.Blur()
		return p, nil
	default:
		var cmd tea.Cmd
		p.input, cmd = p.input.Update(msg)
		return p, cmd
	}
}

func (p envPanel) updateBrowse(msg tea.KeyMsg) (envPanel, tea.Cmd) {
	env := p.cfg.Active()
	switch msg.String() {
	case "esc", "e", "q":
		p.closed = true
		return p, nil
	case "left", "h":
		p.cfg.SetActiveByIndex(p.cfg.ActiveIndex() - 1)
		p.cursor = 0
		_ = p.cfg.Save()
	case "right", "l":
		p.cfg.SetActiveByIndex(p.cfg.ActiveIndex() + 1)
		p.cursor = 0
		_ = p.cfg.Save()
	case "up", "k":
		if p.cursor > 0 {
			p.cursor--
		}
	case "down", "j":
		if env != nil && p.cursor < len(env.URLs)-1 {
			p.cursor++
		}
	case "enter":
		if env != nil && p.cursor >= 0 && p.cursor < len(env.URLs) {
			url := env.URLs[p.cursor]
			p.closed = true
			return p, func() tea.Msg { return navigateMsg(url) }
		}
	case "a":
		p.mode = envInputURL
		p.input.SetValue("")
		p.input.Placeholder = "https://…  (enter adiciona, esc cancela)"
		p.input.Focus()
		p.status = ""
		return p, textinput.Blink
	case "n":
		p.mode = envInputName
		p.input.SetValue("")
		p.input.Placeholder = "nome do ambiente (ex: staging)"
		p.input.Focus()
		p.status = ""
		return p, textinput.Blink
	case "d":
		if env != nil && len(env.URLs) > 0 {
			p.cfg.RemoveURL(p.cursor)
			if p.cursor > 0 {
				p.cursor--
			}
			_ = p.cfg.Save()
			p.status = "URL removida"
		}
	case "D":
		if env != nil {
			name := env.Name
			p.cfg.RemoveActiveEnv()
			p.cursor = 0
			_ = p.cfg.Save()
			p.status = "ambiente \"" + name + "\" removido"
		}
	}
	return p, nil
}

func (p envPanel) View() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render(" AMBIENTES ") + "  " +
		footerStyle.Render("←/→ trocar ambiente · ↑/↓ URL · enter navegar") + "\n\n")

	// Abas de ambientes.
	if len(p.cfg.Environments) == 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(colMuted).
			Render("Nenhum ambiente. Pressione ") + keyStyle.Render("n") +
			lipgloss.NewStyle().Foreground(colMuted).Render(" para criar um.") + "\n")
	} else {
		var tabs []string
		for _, e := range p.cfg.Environments {
			if e.Name == p.cfg.ActiveEnv {
				tabs = append(tabs, tabActive.Render(e.Name))
			} else {
				tabs = append(tabs, tabInactive.Render(e.Name))
			}
		}
		b.WriteString(strings.Join(tabs, " ") + "\n\n")
	}

	// URLs do ambiente ativo.
	env := p.cfg.Active()
	if env != nil {
		if len(env.URLs) == 0 {
			b.WriteString(lipgloss.NewStyle().Foreground(colMuted).
				Render("(sem URLs neste ambiente — ") + keyStyle.Render("a") +
				lipgloss.NewStyle().Foreground(colMuted).Render(" para adicionar)") + "\n")
		}
		for i, u := range env.URLs {
			cursor := "  "
			line := u
			if i == p.cursor {
				cursor = lipgloss.NewStyle().Foreground(colAccent).Render("› ")
				line = lipgloss.NewStyle().Foreground(lipgloss.Color("231")).Bold(true).Render(u)
			}
			b.WriteString(cursor + line + "\n")
		}
	}

	// Campo de input (quando ativo).
	if p.inputting() {
		label := "Nova URL"
		if p.mode == envInputName {
			label = "Novo ambiente"
		}
		b.WriteString("\n" + detailLabel.Render(label+":") + "\n" + p.input.View() + "\n")
	}

	// Rodape de ajuda / status.
	help := strings.Join([]string{
		keyStyle.Render("a") + " add URL",
		keyStyle.Render("d") + " remove URL",
		keyStyle.Render("n") + " novo ambiente",
		keyStyle.Render("D") + " remove ambiente",
		keyStyle.Render("esc") + " fechar",
	}, "   ")
	b.WriteString("\n" + footerStyle.Render(help))
	if p.status != "" {
		b.WriteString("   " + lipgloss.NewStyle().Foreground(colOK).Render(p.status))
	}

	box := panelBorder.Width(p.width - 2).Height(p.height - 2)
	return box.Render(b.String())
}
