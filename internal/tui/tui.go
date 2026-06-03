// Package tui implementa a interface de terminal do Vortex: uma tabela ao vivo
// de eventos categorizados, um painel de detalhes e filtros por aba.
package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"vortex/internal/config"
	"vortex/internal/event"
)

const maxEvents = 5000

// Tab e o filtro ativo.
type Tab int

const (
	TabAll Tab = iota
	TabConsole
	TabNetwork
	TabAlerts
)

var tabNames = []string{"Todos", "Console", "Network", "Alertas"}

type (
	eventMsg         event.Event
	channelClosedMsg struct{}
	bodyMsg          struct {
		ev   *event.Event
		body string
	}
	navResultMsg struct {
		url string
		err error
	}
)

// Model e o estado da aplicacao Bubble Tea.
type Model struct {
	sub      <-chan event.Event
	fetch    func(string) string
	navigate func(string) error
	cfg      *config.Config

	all      []*event.Event
	view     []*event.Event
	rows     []table.Row
	table    table.Model
	detail   viewport.Model
	tab      Tab
	focusDet bool
	follow   bool

	env     envPanel
	showEnv bool
	flash   string

	width, height int
	ready         bool
	connected     bool

	sessionFile string
	targetURL   string

	nErr, nNet, nAlert int
}

func New(sub <-chan event.Event, fetch func(string) string, navigate func(string) error, cfg *config.Config, sessionFile, targetURL string) Model {
	cols := []table.Column{
		{Title: "Hora", Width: 8},
		{Title: "Tipo", Width: 9},
		{Title: "Categoria", Width: 11},
		{Title: "Met", Width: 6},
		{Title: "St", Width: 4},
		{Title: "Detalhe", Width: 40},
	}
	t := table.New(
		table.WithColumns(cols),
		table.WithFocused(true),
		table.WithHeight(10),
	)
	st := table.DefaultStyles()
	st.Header = st.Header.
		Bold(true).
		Foreground(colAccent).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(colMuted).
		BorderBottom(true)
	st.Selected = st.Selected.
		Foreground(lipgloss.Color("231")).
		Background(colAccent).
		Bold(true)
	t.SetStyles(st)

	return Model{
		sub:         sub,
		fetch:       fetch,
		navigate:    navigate,
		cfg:         cfg,
		table:       t,
		detail:      viewport.New(40, 10),
		env:         newEnvPanel(cfg),
		tab:         TabAll,
		follow:      true,
		connected:   true,
		sessionFile: sessionFile,
		targetURL:   targetURL,
	}
}

func (m Model) Init() tea.Cmd {
	return waitForEvent(m.sub)
}

func waitForEvent(sub <-chan event.Event) tea.Cmd {
	return func() tea.Msg {
		e, ok := <-sub
		if !ok {
			return channelClosedMsg{}
		}
		return eventMsg(e)
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		m.ready = true
		return m, nil

	case channelClosedMsg:
		m.connected = false
		return m, nil

	case eventMsg:
		e := event.Event(msg)
		m.appendEvent(&e)
		m.refreshDetail()
		return m, waitForEvent(m.sub)

	case bodyMsg:
		if msg.ev != nil {
			msg.ev.Body = msg.body
			m.refreshDetail()
		}
		return m, nil

	case navigateMsg:
		url := string(msg)
		nav := m.navigate
		return m, func() tea.Msg {
			var err error
			if nav != nil {
				err = nav(url)
			}
			return navResultMsg{url: url, err: err}
		}

	case navResultMsg:
		if msg.err != nil {
			m.flash = "falha ao navegar: " + msg.err.Error()
		} else {
			m.flash = "navegou para " + msg.url
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	// Painel de ambientes captura todo o teclado enquanto aberto.
	if m.showEnv {
		var cmd tea.Cmd
		m.env, cmd = m.env.Update(msg)
		if m.env.closed {
			m.showEnv = false
			m.env.closed = false
		}
		return m, cmd
	}

	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "e":
		m.showEnv = true
		m.env.setSize(m.width, m.envHeight())
		return m, nil
	case "1":
		m.setTab(TabAll)
		return m, nil
	case "2":
		m.setTab(TabConsole)
		return m, nil
	case "3":
		m.setTab(TabNetwork)
		return m, nil
	case "4":
		m.setTab(TabAlerts)
		return m, nil
	case "tab":
		m.focusDet = !m.focusDet
		return m, nil
	case "c":
		m.clear()
		return m, nil
	case "f", "G":
		m.follow = true
		if len(m.rows) > 0 {
			m.table.GotoBottom()
		}
		m.refreshDetail()
		return m, nil
	case "g":
		m.follow = false
		m.table.GotoTop()
		m.refreshDetail()
		return m, nil
	case "enter":
		return m, m.fetchSelectedBody()
	}

	if m.focusDet {
		var cmd tea.Cmd
		m.detail, cmd = m.detail.Update(msg)
		return m, cmd
	}

	switch msg.String() {
	case "up", "k", "pgup", "home":
		m.follow = false
	}
	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	m.refreshDetail()
	return m, cmd
}

// fetchSelectedBody busca o corpo da resposta da linha selecionada sob demanda.
func (m *Model) fetchSelectedBody() tea.Cmd {
	ev := m.selected()
	if ev == nil || ev.ReqID == "" || ev.Body != "" || m.fetch == nil {
		return nil
	}
	reqID := ev.ReqID
	fetch := m.fetch
	return func() tea.Msg {
		return bodyMsg{ev: ev, body: fetch(reqID)}
	}
}

func (m *Model) setTab(t Tab) {
	if m.tab == t {
		return
	}
	m.tab = t
	m.follow = true
	m.rebuild()
}

func (m *Model) clear() {
	m.all = nil
	m.view = nil
	m.rows = nil
	m.nErr, m.nNet, m.nAlert = 0, 0, 0
	m.table.SetRows(nil)
	m.detail.SetContent("")
}

func (m *Model) match(e *event.Event) bool {
	switch m.tab {
	case TabConsole:
		return e.Kind == event.KindConsole || e.Kind == event.KindException || e.Kind == event.KindLog
	case TabNetwork:
		return e.Kind == event.KindNetwork || e.Kind == event.KindNetFail
	case TabAlerts:
		return e.IsAlert()
	default:
		return true
	}
}

func (m *Model) appendEvent(e *event.Event) {
	m.all = append(m.all, e)
	if e.IsError() {
		m.nErr++
	}
	if e.Kind == event.KindNetwork || e.Kind == event.KindNetFail {
		m.nNet++
	}
	if e.IsAlert() {
		m.nAlert++
	}

	if len(m.all) > maxEvents {
		m.all = m.all[len(m.all)-maxEvents:]
		m.rebuild()
		return
	}

	if !m.match(e) {
		return
	}
	atBottom := m.follow || m.table.Cursor() >= len(m.rows)-1
	m.view = append(m.view, e)
	m.rows = append(m.rows, m.makeRow(e))
	m.table.SetRows(m.rows)
	if atBottom {
		m.table.GotoBottom()
	}
}

func (m *Model) rebuild() {
	m.view = m.view[:0]
	m.rows = m.rows[:0]
	for _, e := range m.all {
		if m.match(e) {
			m.view = append(m.view, e)
			m.rows = append(m.rows, m.makeRow(e))
		}
	}
	m.table.SetRows(m.rows)
	if m.follow {
		m.table.GotoBottom()
	}
	m.refreshDetail()
}

func (m *Model) selected() *event.Event {
	i := m.table.Cursor()
	if i < 0 || i >= len(m.view) {
		return nil
	}
	return m.view[i]
}

func (m *Model) makeRow(e *event.Event) table.Row {
	status := ""
	if e.Status > 0 {
		status = strconv.Itoa(e.Status)
	}
	detail := e.Message
	if e.Kind == event.KindNetwork || e.Kind == event.KindNetFail {
		detail = e.URL
	}
	detail = strings.ReplaceAll(detail, "\n", " ")
	return table.Row{
		e.Time.Format("15:04:05"),
		string(e.Kind),
		string(e.Category),
		e.Method,
		status,
		detail,
	}
}

func (m *Model) refreshDetail() {
	ev := m.selected()
	if ev == nil {
		m.detail.SetContent(lipgloss.NewStyle().Foreground(colMuted).
			Render("Selecione um evento na tabela para ver os detalhes."))
		return
	}
	m.detail.SetContent(renderDetail(ev, m.detail.Width))
}

func renderDetail(e *event.Event, width int) string {
	if width < 10 {
		width = 10
	}
	var b strings.Builder
	line := func(label, val string) {
		if val == "" {
			return
		}
		b.WriteString(detailLabel.Render(label+": ") + val + "\n")
	}

	catStyled := lipgloss.NewStyle().Foreground(categoryColor(e.Category)).Bold(true).
		Render(string(e.Category))
	kindStyled := lipgloss.NewStyle().Foreground(levelColor(e.Level)).Render(string(e.Kind))

	b.WriteString(detailLabel.Render("Quando: ") + e.Time.Format("15:04:05.000") + "   ")
	b.WriteString(kindStyled + "  " + catStyled)
	if e.Level != "" {
		b.WriteString("  " + lipgloss.NewStyle().Foreground(levelColor(e.Level)).Render("["+string(e.Level)+"]"))
	}
	b.WriteString("\n\n")

	if e.Method != "" || e.Status != 0 {
		st := lipgloss.NewStyle().Foreground(statusColor(e.Status)).Bold(true).
			Render(strconv.Itoa(e.Status) + " " + e.StatusText)
		b.WriteString(detailLabel.Render("Request: ") + e.Method + "  " + st)
		if e.DurMS > 0 {
			b.WriteString("  " + lipgloss.NewStyle().Foreground(colMuted).Render(fmt.Sprintf("%dms", e.DurMS)))
		}
		b.WriteString("\n")
	}
	line("URL", e.URL)
	line("MIME", e.MimeType)
	if e.Count > 0 {
		line("Ocorrencias", strconv.Itoa(e.Count))
	}

	if e.Message != "" {
		b.WriteString("\n" + detailLabel.Render("Mensagem:") + "\n")
		b.WriteString(wrap(e.Message, width) + "\n")
	}
	if e.Stack != "" {
		b.WriteString("\n" + detailLabel.Render("Stack:") + "\n")
		b.WriteString(lipgloss.NewStyle().Foreground(colMuted).Render(e.Stack) + "\n")
	}
	if e.Body != "" {
		b.WriteString("\n" + detailLabel.Render("Corpo da resposta:") + "\n")
		b.WriteString(wrap(e.Body, width) + "\n")
	} else if e.ReqID != "" {
		b.WriteString("\n" + lipgloss.NewStyle().Foreground(colMuted).
			Render("[enter] busca o corpo desta resposta") + "\n")
	}
	return b.String()
}

func wrap(s string, width int) string {
	return lipgloss.NewStyle().Width(width).Render(s)
}

// ---- layout ----

func (m *Model) layout() {
	headerH := 3
	footerH := 1
	detailH := m.height / 3
	if detailH < 8 {
		detailH = 8
	}
	if detailH > 16 {
		detailH = 16
	}
	tableH := m.height - headerH - footerH - detailH
	if tableH < 3 {
		tableH = 3
	}

	// largura util da tabela considerando padding lateral das celulas (2/col).
	fixed := 8 + 9 + 11 + 6 + 4
	detailCol := m.width - fixed - 2*6 - 2
	if detailCol < 20 {
		detailCol = 20
	}
	cols := []table.Column{
		{Title: "Hora", Width: 8},
		{Title: "Tipo", Width: 9},
		{Title: "Categoria", Width: 11},
		{Title: "Met", Width: 6},
		{Title: "St", Width: 4},
		{Title: "Detalhe", Width: detailCol},
	}
	m.table.SetColumns(cols)
	m.table.SetWidth(m.width)
	m.table.SetHeight(tableH)

	m.detail.Width = m.width - 2
	m.detail.Height = detailH - 2
	m.env.setSize(m.width, m.envHeight())
	m.refreshDetail()
}

func (m Model) envHeight() int {
	h := m.height - 4 // header (3) + footer (1)
	if h < 6 {
		h = 6
	}
	return h
}

func (m Model) View() string {
	if !m.ready {
		return "Iniciando Vortex…"
	}
	var middle string
	if m.showEnv {
		middle = m.env.View()
	} else {
		middle = lipgloss.JoinVertical(lipgloss.Left, m.table.View(), m.detailView())
	}
	return lipgloss.JoinVertical(lipgloss.Left, m.header(), middle, m.footer())
}

func (m Model) header() string {
	var tabs []string
	for i, name := range tabNames {
		label := fmt.Sprintf("%d %s", i+1, name)
		if Tab(i) == m.tab {
			tabs = append(tabs, tabActive.Render(label))
		} else {
			tabs = append(tabs, tabInactive.Render(label))
		}
	}
	left := titleStyle.Render("VORTEX QA")
	tabline := lipgloss.JoinHorizontal(lipgloss.Center, append([]string{left, " "}, strings.Join(tabs, ""))...)

	conn := lipgloss.NewStyle().Foreground(colOK).Render("● conectado")
	if !m.connected {
		conn = lipgloss.NewStyle().Foreground(colError).Render("● desconectado")
	}
	envName := m.cfg.ActiveEnv
	if envName == "" {
		envName = "—"
	}
	stats := fmt.Sprintf("%s   env %s   erros %s  net %s  alertas %s   sessao: %s",
		conn,
		lipgloss.NewStyle().Foreground(colAccent).Bold(true).Render(envName),
		lipgloss.NewStyle().Foreground(colError).Render(strconv.Itoa(m.nErr)),
		lipgloss.NewStyle().Foreground(colInfo).Render(strconv.Itoa(m.nNet)),
		lipgloss.NewStyle().Foreground(colPerf).Render(strconv.Itoa(m.nAlert)),
		m.sessionFile,
	)
	third := headerBar.Render("alvo: " + truncate(m.targetURL, m.width-8))
	if m.flash != "" {
		third = lipgloss.NewStyle().Foreground(colOK).Render("» " + truncate(m.flash, m.width-3))
	}
	return lipgloss.JoinVertical(lipgloss.Left, tabline, headerBar.Render(stats), third)
}

func (m Model) detailView() string {
	box := panelBorder.Width(m.width - 2).Height(m.detail.Height)
	return box.Render(m.detail.View())
}

func (m Model) footer() string {
	focus := "tabela"
	if m.focusDet {
		focus = "detalhe"
	}
	follow := "off"
	if m.follow {
		follow = "on"
	}
	keys := []string{
		keyStyle.Render("1-4") + " filtros",
		keyStyle.Render("↑↓") + " navegar",
		keyStyle.Render("e") + " ambientes",
		keyStyle.Render("tab") + " foco(" + focus + ")",
		keyStyle.Render("enter") + " corpo",
		keyStyle.Render("f") + " seguir(" + follow + ")",
		keyStyle.Render("c") + " limpar",
		keyStyle.Render("q") + " sair",
	}
	return footerStyle.Render(strings.Join(keys, "  "))
}

func truncate(s string, w int) string {
	if w <= 1 || len(s) <= w {
		return s
	}
	if w < 4 {
		return s[:w]
	}
	return s[:w-1] + "…"
}
