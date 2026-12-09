package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Bots/botsmith/internal/agent"
	"github.com/Bots/botsmith/internal/llm"
	"github.com/Bots/botsmith/internal/session"
	"github.com/Bots/botsmith/internal/tools"
)

type screen int

const (
	screenPicker screen = iota
	screenChat
)

const systemPrompt = "You are botsmith, an autonomous coding agent. " +
	"Use the available tools to accomplish the user's request directly " +
	"rather than just describing what you would do."

const maxToolResultLines = 20

// Config configures one TUI run. Client is an interface (rather than
// *llm.Client directly) purely so a future test can script a fake --
// production callers always pass llm.NewClientFromEnv()'s result.
type Config struct {
	Client   agent.ChatCompleter
	Model    string
	AutoYes  bool
	ResumeID string // if set, skip the picker and jump straight into this session
}

// Model is the root bubbletea model: a session picker screen that
// transitions into a chat screen.
type Model struct {
	cfg Config

	screen screen
	width  int
	height int

	list list.Model

	viewport  viewport.Model
	input     textarea.Model
	spin      spinner.Model
	busy      bool
	err       string
	sessionID string

	transcript *session.Transcript
	history    []llm.ChatMessage
	rendered   []string
	streamBuf  strings.Builder
	toolNames  map[string]string
	firstTurn  bool

	pendingApproval *pendingApproval
	cancel          context.CancelFunc

	program *tea.Program
	ag      *agent.Agent
	approve *approver

	quitting bool
}

type pendingApproval struct {
	command string
	resp    chan bool
}

// New builds the initial model on the session picker screen. The
// agent/approver are wired up later by Run, once the tea.Program
// exists (they need to Send into it).
func New(cfg Config) *Model {
	l := list.New(pickerItems(), newPickerDelegate(), 0, 0)
	l.Title = "botsmith"
	l.Styles.Title = ListTitleStyle
	l.SetShowStatusBar(true)
	l.SetFilteringEnabled(true)

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = SpinnerStyle

	ta := textarea.New()
	ta.Placeholder = "Ask botsmith to do something... (enter to send, ctrl+j for newline)"
	ta.ShowLineNumbers = false
	ta.SetHeight(3)

	vp := viewport.New(0, 0)

	return &Model{
		cfg:       cfg,
		screen:    screenPicker,
		list:      l,
		viewport:  vp,
		input:     ta,
		spin:      sp,
		toolNames: make(map[string]string),
		firstTurn: true,
	}
}

func pickerItems() []list.Item {
	items := []list.Item{newSessionItem{}}
	if infos, err := session.List(); err == nil {
		for _, info := range infos {
			items = append(items, sessionItem{info: info})
		}
	}
	return items
}

func newPickerDelegate() list.DefaultDelegate {
	d := list.NewDefaultDelegate()
	d.Styles.SelectedTitle = d.Styles.SelectedTitle.Foreground(colorRed).BorderLeftForeground(colorRed)
	d.Styles.SelectedDesc = d.Styles.SelectedDesc.Foreground(colorDarkRed).BorderLeftForeground(colorRed)
	return d
}

func (m *Model) Init() tea.Cmd {
	if m.screen == screenChat {
		return tea.Batch(m.spin.Tick, m.input.Focus())
	}
	return nil
}

// Run wires up the agent/approver against a live tea.Program and runs
// the TUI to completion (quit or a fatal bubbletea error).
func Run(cfg Config) error {
	m := New(cfg)
	p := tea.NewProgram(m, tea.WithAltScreen())
	m.program = p
	m.approve = &approver{program: p, autoYes: cfg.AutoYes}
	m.ag = buildAgent(cfg, m)

	if cfg.ResumeID != "" {
		m.loadSession(cfg.ResumeID)
		m.screen = screenChat
	}

	_, err := p.Run()
	return err
}

func buildAgent(cfg Config, m *Model) *agent.Agent {
	registry := tools.NewRegistry()
	for _, t := range []tools.Tool{
		tools.ReadFileTool{},
		tools.WriteFileTool{},
		tools.EditFileTool{},
		approvalGatedShellExec{inner: tools.ShellExecTool{}, ask: m.approve},
	} {
		_ = registry.Register(t)
	}

	ag := agent.New(cfg.Client, registry, cfg.Model, streamWriter{program: m.program})
	ag.OnMessage = func(msg llm.ChatMessage) {
		if m.transcript != nil {
			_ = m.transcript.Append(msg) // best-effort, mirrors cmd/botsmith/main.go
		}
		m.program.Send(appendMsg{msg: msg})
	}
	return ag
}

func (m *Model) startNewSession() {
	m.sessionID = session.NewID()
	tr, err := session.Open(m.sessionID)
	if err != nil {
		m.err = fmt.Sprintf("open session: %v", err)
		return
	}
	m.transcript = tr
	m.history = nil
	m.rendered = nil
	m.toolNames = make(map[string]string)
	m.firstTurn = true
}

func (m *Model) loadSession(id string) {
	m.sessionID = id
	history, err := session.Load(id)
	if err != nil {
		m.err = fmt.Sprintf("load session %s: %v", id, err)
		m.startNewSession()
		return
	}
	tr, err := session.Open(id)
	if err != nil {
		m.err = fmt.Sprintf("reopen session %s: %v", id, err)
		return
	}
	m.transcript = tr
	m.history = history
	m.firstTurn = false
	m.rendered = nil
	m.toolNames = make(map[string]string)
	for _, msg := range history {
		m.renderHistoryMessage(msg)
	}
	m.refreshViewport()
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.handleResize(msg)
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spin, cmd = m.spin.Update(msg)
		return m, cmd

	case deltaMsg:
		m.streamBuf.WriteString(string(msg))
		m.refreshViewport()
		m.viewport.GotoBottom()
		return m, nil

	case appendMsg:
		m.applyAppend(msg.msg)
		return m, nil

	case turnDoneMsg:
		m.busy = false
		m.cancel = nil
		if msg.err != nil {
			m.err = msg.err.Error()
		} else {
			m.err = ""
		}
		if msg.history != nil {
			m.history = msg.history
		}
		m.refreshViewport()
		m.viewport.GotoBottom()
		return m, nil

	case approvalRequestMsg:
		m.pendingApproval = &pendingApproval{command: msg.command, resp: msg.resp}
		return m, nil
	}

	if m.screen == screenPicker {
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		return m, cmd
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *Model) handleResize(msg tea.WindowSizeMsg) {
	m.width, m.height = msg.Width, msg.Height
	m.list.SetSize(msg.Width, msg.Height)
	m.input.SetWidth(maxInt(msg.Width-2, 10))
	m.resizeViewport()
}

func (m *Model) resizeViewport() {
	const headerH, statusH, footerH = 1, 1, 1
	inputH := m.input.Height() + 2
	vpH := m.height - headerH - statusH - inputH - footerH
	if vpH < 3 {
		vpH = 3
	}
	m.viewport.Width = m.width
	m.viewport.Height = vpH
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.pendingApproval != nil {
		switch msg.String() {
		case "y", "Y":
			m.pendingApproval.resp <- true
			m.pendingApproval = nil
		case "n", "N", "esc":
			m.pendingApproval.resp <- false
			m.pendingApproval = nil
		}
		return m, nil
	}

	switch m.screen {
	case screenPicker:
		return m.handlePickerKey(msg)
	default:
		return m.handleChatKey(msg)
	}
}

func (m *Model) handlePickerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.quitting = true
		return m, tea.Quit
	case "enter":
		switch it := m.list.SelectedItem().(type) {
		case newSessionItem:
			m.startNewSession()
		case sessionItem:
			m.loadSession(it.info.ID)
		default:
			return m, nil
		}
		m.screen = screenChat
		m.resizeViewport()
		m.refreshViewport()
		m.viewport.GotoBottom()
		return m, tea.Batch(m.spin.Tick, m.input.Focus())
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m *Model) handleChatKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		if m.busy && m.cancel != nil {
			m.cancel()
			return m, nil
		}
		m.quitting = true
		return m, tea.Quit
	case "esc":
		if m.busy {
			return m, nil
		}
		m.screen = screenPicker
		m.list.SetItems(pickerItems())
		return m, nil
	case "enter":
		if m.busy {
			return m, nil
		}
		text := strings.TrimSpace(m.input.Value())
		if text == "" {
			return m, nil
		}
		m.input.Reset()
		m.appendUserBubble(text)
		m.startTurn(text)
		return m, nil
	case "ctrl+j":
		m.input.InsertString("\n")
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *Model) startTurn(prompt string) {
	m.busy = true
	m.err = ""
	m.streamBuf.Reset()

	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel

	firstTurn := m.firstTurn
	history := m.history
	m.firstTurn = false
	ag := m.ag
	program := m.program

	go func() {
		var (
			newHistory []llm.ChatMessage
			err        error
		)
		if firstTurn {
			newHistory, err = ag.Run(ctx, systemPrompt, prompt)
		} else {
			newHistory, err = ag.Continue(ctx, history, prompt)
		}
		program.Send(turnDoneMsg{history: newHistory, err: err})
	}()
}

func (m *Model) appendUserBubble(text string) {
	m.rendered = append(m.rendered, UserBoxStyle.Render(UserLabelStyle.Render("you")+"\n"+text))
	m.refreshViewport()
	m.viewport.GotoBottom()
}

// applyAppend renders one live message from the running agent loop.
// User messages are skipped: appendUserBubble already rendered the
// prompt synchronously when the user pressed enter, before the loop
// re-emits the same message via OnMessage.
func (m *Model) applyAppend(msg llm.ChatMessage) {
	switch msg.Role {
	case llm.RoleUser, llm.RoleSystem:
		return
	case llm.RoleAssistant:
		text := strings.TrimSpace(m.streamBuf.String())
		m.streamBuf.Reset()
		if text == "" {
			text = strings.TrimSpace(msg.Content)
		}
		if text != "" {
			m.rendered = append(m.rendered, AssistantBoxStyle.Render(AssistantLabelStyle.Render("botsmith")+"\n"+text))
		}
		for _, call := range msg.ToolCalls {
			m.toolNames[call.ID] = call.Function.Name
			m.rendered = append(m.rendered, ToolCallBoxStyle.Render(fmt.Sprintf("-> %s %s", call.Function.Name, call.Function.Arguments)))
		}
	case llm.RoleTool:
		m.rendered = append(m.rendered, m.renderToolResult(msg))
	}
	m.refreshViewport()
	m.viewport.GotoBottom()
}

// renderHistoryMessage replays one message loaded from a resumed
// session.Transcript, rebuilding the same card types applyAppend
// produces live but reading msg.Content directly (no in-progress
// streamBuf to merge -- the whole message is already on disk).
func (m *Model) renderHistoryMessage(msg llm.ChatMessage) {
	switch msg.Role {
	case llm.RoleSystem:
		return
	case llm.RoleUser:
		m.rendered = append(m.rendered, UserBoxStyle.Render(UserLabelStyle.Render("you")+"\n"+msg.Content))
	case llm.RoleAssistant:
		text := strings.TrimSpace(msg.Content)
		if text != "" {
			m.rendered = append(m.rendered, AssistantBoxStyle.Render(AssistantLabelStyle.Render("botsmith")+"\n"+text))
		}
		for _, call := range msg.ToolCalls {
			m.toolNames[call.ID] = call.Function.Name
			m.rendered = append(m.rendered, ToolCallBoxStyle.Render(fmt.Sprintf("-> %s %s", call.Function.Name, call.Function.Arguments)))
		}
	case llm.RoleTool:
		m.rendered = append(m.rendered, m.renderToolResult(msg))
	}
}

func (m *Model) renderToolResult(msg llm.ChatMessage) string {
	name := m.toolNames[msg.ToolCallID]
	if name == "" {
		name = "tool"
	}
	lines := strings.Split(msg.Content, "\n")
	if len(lines) > maxToolResultLines {
		cut := len(lines) - maxToolResultLines
		lines = append(lines[:maxToolResultLines], fmt.Sprintf("... (%d more lines)", cut))
	}
	return ToolResultBoxStyle.Render(fmt.Sprintf("%s result:\n%s", name, strings.Join(lines, "\n")))
}

func (m *Model) refreshViewport() {
	var sb strings.Builder
	for _, block := range m.rendered {
		sb.WriteString(block)
		sb.WriteString("\n")
	}
	if m.streamBuf.Len() > 0 {
		sb.WriteString(AssistantBoxStyle.Render(AssistantLabelStyle.Render("botsmith") + "\n" + m.streamBuf.String()))
		sb.WriteString("\n")
	}
	if m.err != "" {
		sb.WriteString(ErrorStyle.Render("error: "+m.err) + "\n")
	}
	m.viewport.SetContent(sb.String())
}

func (m *Model) View() string {
	if m.quitting {
		return ""
	}
	if m.width == 0 {
		return "booting botsmith tui...\n"
	}
	if m.screen == screenPicker {
		return m.list.View()
	}

	header := HeaderStyle.Width(m.width).Render(fmt.Sprintf("botsmith -- session %s", m.sessionID))

	status := "ready"
	if m.busy {
		status = m.spin.View() + " working... (ctrl+c to cancel)"
	}
	statusBar := StatusBarStyle.Width(m.width).Render(fmt.Sprintf("model: %s   %s", m.cfg.Model, status))

	footer := FooterStyle.Width(m.width).Render("enter: send  *  ctrl+j: newline  *  esc: sessions  *  ctrl+c: cancel/quit")

	body := lipgloss.JoinVertical(lipgloss.Left,
		header,
		m.viewport.View(),
		statusBar,
		m.input.View(),
		footer,
	)

	if m.pendingApproval != nil {
		modal := ApprovalModalStyle.Render(fmt.Sprintf(
			"shell_exec wants to run:\n\n  %s\n\nAllow? [y]es / [n]o",
			m.pendingApproval.command,
		))
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal)
	}

	return body
}
