package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Bots/botsmith/internal/agent"
	"github.com/Bots/botsmith/internal/config"
	"github.com/Bots/botsmith/internal/llm"
	"github.com/Bots/botsmith/internal/session"
	"github.com/Bots/botsmith/internal/tools"
)

type screen int

const (
	screenSetup screen = iota
	screenChat
)

const systemPrompt = "You are botsmith, an autonomous coding agent. " +
	"Use the available tools to accomplish the user's request directly " +
	"rather than just describing what you would do."

const maxToolResultLines = 3

const helpText = `commands:
  /new              start a fresh session
  /resume [id]      resume a session (no id: list sessions)
  /sessions         list sessions
  /model [name]     show or change the model
  /clear            clear the transcript view
  /help             this message
  /quit, /exit      quit
keys: enter send  ctrl+j newline  @ file-mention  ctrl+c cancel/quit`

// Config configures one TUI run. Client is an interface (rather than
// *llm.Client directly) purely so a future test can script a fake --
// production callers (cmd/botsmith/tui.go) pass llm.NewClientFromEnv
// or llm.NewClient's result, or leave it nil to trigger the first-run
// setup screen.
type Config struct {
	Client   agent.ChatCompleter
	Model    string
	AutoYes  bool
	ResumeID string

	// InitialAPIKey/InitialBaseURL prefill the setup screen when
	// something (env var or a saved ~/.botsmith/config.yaml) is
	// already partially known but not enough to skip setup entirely
	// (e.g. a saved base URL but no model picked yet).
	InitialAPIKey  string
	InitialBaseURL string
}

func (c Config) needsSetup() bool {
	return c.Client == nil || c.Model == ""
}

type pendingApproval struct {
	command string
	resp    chan bool
}

// Model is the root bubbletea model: a one-time setup screen (skipped
// entirely when a provider is already configured) followed by a
// plain, Claude-Code-styled chat screen -- no boxes, a bare "> "
// prompt, slash commands instead of a separate session picker.
type Model struct {
	cfg Config

	screen screen
	width  int
	height int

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

	mentionMatches []string
	mentionIndex   int

	cancel context.CancelFunc

	program *tea.Program
	ag      *agent.Agent
	approve *approver

	setupInputs []textinput.Model
	setupFocus  int
	setupErr    string

	quitting bool
}

// New builds the initial model. If cfg already has a usable client
// and model (env vars or a saved config file resolved both -- see
// cmd/botsmith/tui.go), it starts straight on the chat screen;
// otherwise it starts on the setup screen and Run defers building the
// agent until submitSetup supplies the missing pieces.
func New(cfg Config) *Model {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = SpinnerStyle

	ta := textarea.New()
	ta.Placeholder = `Try "fix the bug in main.go", or /help`
	ta.ShowLineNumbers = false
	ta.SetHeight(1)
	ta.Prompt = "> "
	ta.FocusedStyle.Prompt = PromptStyle
	ta.BlurredStyle.Prompt = PromptStyle
	ta.FocusedStyle.Base = lipgloss.NewStyle()
	ta.BlurredStyle.Base = lipgloss.NewStyle()

	vp := viewport.New(0, 0)

	m := &Model{
		cfg:       cfg,
		screen:    screenChat,
		viewport:  vp,
		input:     ta,
		spin:      sp,
		toolNames: make(map[string]string),
		firstTurn: true,
	}

	if cfg.needsSetup() {
		m.screen = screenSetup
		m.setupInputs = newSetupInputs(cfg)
	}

	return m
}

func newSetupInputs(cfg Config) []textinput.Model {
	apiKeyTI := textinput.New()
	apiKeyTI.Placeholder = "sk-..."
	apiKeyTI.EchoMode = textinput.EchoPassword
	apiKeyTI.EchoCharacter = '*'
	apiKeyTI.SetValue(cfg.InitialAPIKey)
	apiKeyTI.Prompt = ""

	baseURLTI := textinput.New()
	baseURLTI.Placeholder = llm.DefaultBaseURL
	baseURLTI.SetValue(cfg.InitialBaseURL)
	baseURLTI.Prompt = ""

	modelTI := textinput.New()
	modelTI.Placeholder = "openai/gpt-4o-mini"
	modelTI.SetValue(cfg.Model)
	modelTI.Prompt = ""

	inputs := []textinput.Model{apiKeyTI, baseURLTI, modelTI}
	inputs[0].Focus()
	return inputs
}

func (m *Model) Init() tea.Cmd {
	if m.screen == screenSetup {
		return textinput.Blink
	}
	return tea.Batch(m.spin.Tick, m.input.Focus())
}

// Run wires up the agent/approver against a live tea.Program (if a
// provider is already configured) and runs the TUI to completion.
func Run(cfg Config) error {
	m := New(cfg)
	p := tea.NewProgram(m, tea.WithAltScreen())
	m.program = p
	m.approve = &approver{program: p, autoYes: cfg.AutoYes}

	if !cfg.needsSetup() {
		m.ag = buildAgent(cfg, m)
		if cfg.ResumeID != "" {
			m.loadSession(cfg.ResumeID)
		} else {
			m.startNewSession()
		}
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

// submitSetup validates the setup screen's three fields, saves them
// to ~/.botsmith/config.yaml so this only has to happen once, builds
// the real agent, and drops into a fresh chat session.
func (m *Model) submitSetup() {
	apiKey := strings.TrimSpace(m.setupInputs[0].Value())
	baseURL := strings.TrimSpace(m.setupInputs[1].Value())
	model := strings.TrimSpace(m.setupInputs[2].Value())
	if apiKey == "" || model == "" {
		m.setupErr = "API key and model are both required"
		return
	}
	if baseURL == "" {
		baseURL = llm.DefaultBaseURL
	}
	if err := config.Save(config.Config{APIKey: apiKey, BaseURL: baseURL, Model: model}); err != nil {
		m.setupErr = fmt.Sprintf("couldn't save ~/.botsmith/config.yaml: %v", err)
	} else {
		m.setupErr = ""
	}

	m.cfg.Client = llm.NewClient(apiKey, baseURL)
	m.cfg.Model = model
	m.ag = buildAgent(m.cfg, m)
	m.screen = screenChat
	m.startNewSession()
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
		m.refreshViewport()
		return m, nil
	}

	if m.screen == screenSetup {
		var cmd tea.Cmd
		m.setupInputs[m.setupFocus], cmd = m.setupInputs[m.setupFocus].Update(msg)
		return m, cmd
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *Model) handleResize(msg tea.WindowSizeMsg) {
	m.width, m.height = msg.Width, msg.Height
	m.input.SetWidth(maxInt(msg.Width-2, 10))
	m.resizeViewport()
	m.refreshViewport()
}

// resizeViewport reserves a fixed, generous amount of vertical space
// below the transcript for the input line, status line, hint line,
// and blank spacing. It does not grow to make room for the @-mention
// suggestion box (model.go's View) -- a known simplification; that
// box only overlaps the viewport on an unusually short terminal.
func (m *Model) resizeViewport() {
	const reserved = 6
	vpH := m.height - reserved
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
			m.rendered = append(m.rendered, ApprovalAnswerStyle.Render("  -> approved"))
			m.pendingApproval = nil
		case "n", "N", "esc":
			m.pendingApproval.resp <- false
			m.rendered = append(m.rendered, ApprovalAnswerStyle.Render("  -> declined"))
			m.pendingApproval = nil
		}
		m.refreshViewport()
		return m, nil
	}

	if m.screen == screenSetup {
		return m.handleSetupKey(msg)
	}
	return m.handleChatKey(msg)
}

func (m *Model) handleSetupKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.quitting = true
		return m, tea.Quit
	case "tab", "down":
		m.setupInputs[m.setupFocus].Blur()
		m.setupFocus = (m.setupFocus + 1) % len(m.setupInputs)
		m.setupInputs[m.setupFocus].Focus()
		return m, nil
	case "shift+tab", "up":
		m.setupInputs[m.setupFocus].Blur()
		m.setupFocus = (m.setupFocus - 1 + len(m.setupInputs)) % len(m.setupInputs)
		m.setupInputs[m.setupFocus].Focus()
		return m, nil
	case "enter":
		if m.setupFocus < len(m.setupInputs)-1 {
			m.setupInputs[m.setupFocus].Blur()
			m.setupFocus++
			m.setupInputs[m.setupFocus].Focus()
			return m, nil
		}
		m.submitSetup()
		return m, tea.Batch(m.spin.Tick, m.input.Focus())
	}
	var cmd tea.Cmd
	m.setupInputs[m.setupFocus], cmd = m.setupInputs[m.setupFocus].Update(msg)
	return m, cmd
}

func (m *Model) handleChatKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if len(m.mentionMatches) > 0 {
		switch msg.String() {
		case "up":
			m.mentionIndex = (m.mentionIndex - 1 + len(m.mentionMatches)) % len(m.mentionMatches)
			return m, nil
		case "down":
			m.mentionIndex = (m.mentionIndex + 1) % len(m.mentionMatches)
			return m, nil
		case "tab", "enter":
			m.acceptMention()
			return m, nil
		case "esc":
			m.mentionMatches = nil
			return m, nil
		}
	}

	switch msg.String() {
	case "ctrl+c":
		if m.busy && m.cancel != nil {
			m.cancel()
			return m, nil
		}
		m.quitting = true
		return m, tea.Quit
	case "enter":
		if m.busy {
			return m, nil
		}
		text := strings.TrimSpace(m.input.Value())
		if text == "" {
			return m, nil
		}
		m.input.Reset()
		if strings.HasPrefix(text, "/") {
			return m.runSlashCommand(text)
		}
		m.appendUserLine(text)
		m.startTurn(text)
		return m, nil
	case "ctrl+j":
		m.input.InsertString("\n")
		return m, nil
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.updateMentionState()
	return m, cmd
}

func (m *Model) updateMentionState() {
	query, ok := activeMention(m.input.Value())
	if !ok {
		m.mentionMatches = nil
		m.mentionIndex = 0
		return
	}
	m.mentionMatches = mentionMatches(query)
	if m.mentionIndex >= len(m.mentionMatches) {
		m.mentionIndex = 0
	}
}

func (m *Model) acceptMention() {
	if len(m.mentionMatches) == 0 {
		return
	}
	match := m.mentionMatches[m.mentionIndex]
	value := m.input.Value()
	at := strings.LastIndex(value, "@")
	m.input.SetValue(value[:at+1] + match)
	m.input.CursorEnd()
	m.mentionMatches = nil
	m.mentionIndex = 0
}

func (m *Model) runSlashCommand(text string) (tea.Model, tea.Cmd) {
	fields := strings.Fields(text)
	cmd := fields[0]
	arg := strings.TrimSpace(strings.TrimPrefix(text, cmd))

	var teaCmd tea.Cmd
	switch cmd {
	case "/new":
		m.startNewSession()
		m.appendSystemLine("started a new session: " + m.sessionID)
	case "/resume":
		if arg == "" {
			m.listSessions()
			break
		}
		m.loadSession(arg)
		m.appendSystemLine("resumed session: " + m.sessionID)
	case "/sessions":
		m.listSessions()
	case "/model":
		if arg == "" {
			m.appendSystemLine("current model: " + m.cfg.Model)
		} else {
			m.cfg.Model = arg
			if m.ag != nil {
				m.ag.Model = arg
			}
			m.appendSystemLine("model set to " + arg)
		}
	case "/clear":
		m.rendered = nil
		m.streamBuf.Reset()
	case "/help":
		m.appendSystemLine(helpText)
	case "/quit", "/exit":
		m.quitting = true
		teaCmd = tea.Quit
	default:
		m.appendSystemLine("unknown command: " + cmd + " (try /help)")
	}

	m.refreshViewport()
	m.viewport.GotoBottom()
	return m, teaCmd
}

func (m *Model) listSessions() {
	infos, err := session.List()
	if err != nil || len(infos) == 0 {
		m.appendSystemLine("no sessions yet")
		return
	}
	var b strings.Builder
	b.WriteString("sessions (newest first):\n")
	for _, info := range infos {
		age := time.Since(info.ModTime).Round(time.Second)
		preview := info.Preview
		if preview == "" {
			preview = "(no messages)"
		}
		b.WriteString(fmt.Sprintf("  %s  %s ago  %s\n", info.ID, age, preview))
	}
	b.WriteString("use /resume <id> to continue one")
	m.appendSystemLine(strings.TrimRight(b.String(), "\n"))
}

func (m *Model) appendSystemLine(text string) {
	m.rendered = append(m.rendered, SystemMsgStyle.Render(text))
}

func (m *Model) appendUserLine(text string) {
	m.rendered = append(m.rendered, PromptStyle.Render("> ")+UserTextStyle.Render(text))
	m.refreshViewport()
	m.viewport.GotoBottom()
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

// applyAppend renders one live message from the running agent loop.
// User messages are skipped: appendUserLine already rendered the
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
			m.rendered = append(m.rendered, renderMarkdown(text, m.viewport.Width))
		}
		for _, call := range msg.ToolCalls {
			m.toolNames[call.ID] = call.Function.Name
			m.rendered = append(m.rendered, renderToolCall(call))
		}
	case llm.RoleTool:
		m.rendered = append(m.rendered, m.renderToolResult(msg))
	}
	m.refreshViewport()
	m.viewport.GotoBottom()
}

// renderHistoryMessage replays one message loaded from a resumed
// session.Transcript -- the same card types applyAppend produces
// live, reading msg.Content directly (no in-progress streamBuf to
// merge; the whole message is already on disk).
func (m *Model) renderHistoryMessage(msg llm.ChatMessage) {
	switch msg.Role {
	case llm.RoleSystem:
		return
	case llm.RoleUser:
		m.rendered = append(m.rendered, PromptStyle.Render("> ")+UserTextStyle.Render(msg.Content))
	case llm.RoleAssistant:
		text := strings.TrimSpace(msg.Content)
		if text != "" {
			m.rendered = append(m.rendered, renderMarkdown(text, m.viewport.Width))
		}
		for _, call := range msg.ToolCalls {
			m.toolNames[call.ID] = call.Function.Name
			m.rendered = append(m.rendered, renderToolCall(call))
		}
	case llm.RoleTool:
		m.rendered = append(m.rendered, m.renderToolResult(msg))
	}
}

// renderToolCall renders one tool call as a compact single-line
// bullet -- "⏺ shell_exec(command: ls -la)" -- the way Claude Code
// shows a tool invocation, instead of a bordered card.
func renderToolCall(call llm.ToolCall) string {
	return ToolBulletStyle.Render("\u23fa ") +
		ToolNameStyle.Render(call.Function.Name) +
		ToolArgsStyle.Render("("+compactArgs(call.Function.Arguments)+")")
}

// compactArgs flattens a tool call's JSON arguments object into a
// short "key: value, key2: value2" form for the one-line bullet.
// Falls back to the raw string if it isn't a JSON object (shouldn't
// happen for any of botsmith's own tools, but a malformed call from
// the model shouldn't crash rendering).
func compactArgs(raw string) string {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil || len(fields) == 0 {
		return strings.TrimSpace(raw)
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := strings.Trim(string(fields[k]), `"`)
		if len(v) > 60 {
			v = v[:59] + "\u2026"
		}
		parts = append(parts, k+": "+v)
	}
	return strings.Join(parts, ", ")
}

// renderToolResult renders a tool's result collapsed to a few
// indented lines (Claude Code's "⎿" style), with a "+N more lines"
// tail instead of dumping the whole thing inline.
func (m *Model) renderToolResult(msg llm.ChatMessage) string {
	lines := strings.Split(strings.TrimRight(msg.Content, "\n"), "\n")
	shown := lines
	var suffix string
	if len(lines) > maxToolResultLines {
		shown = lines[:maxToolResultLines]
		suffix = fmt.Sprintf("\n  \u2026 +%d more lines", len(lines)-maxToolResultLines)
	}
	var b strings.Builder
	for _, l := range shown {
		b.WriteString("  \u23bf " + l + "\n")
	}
	return ToolResultStyle.Render(strings.TrimRight(b.String(), "\n") + suffix)
}

func (m *Model) refreshViewport() {
	var sb strings.Builder
	for _, block := range m.rendered {
		sb.WriteString(block)
		sb.WriteString("\n\n")
	}
	if m.streamBuf.Len() > 0 {
		sb.WriteString(m.streamBuf.String())
		sb.WriteString(PromptStyle.Render(" \u258b"))
		sb.WriteString("\n\n")
	}
	if m.pendingApproval != nil {
		sb.WriteString(ApprovalPromptStyle.Render(fmt.Sprintf("  allow this command? [y/n]  %s", m.pendingApproval.command)))
		sb.WriteString("\n\n")
	}
	if m.err != "" {
		sb.WriteString(ErrorStyle.Render("error: " + m.err))
		sb.WriteString("\n\n")
	}
	m.viewport.SetContent(strings.TrimRight(sb.String(), "\n"))
}

func (m *Model) View() string {
	if m.quitting {
		return ""
	}
	if m.screen == screenSetup {
		return m.viewSetup()
	}
	if m.width == 0 {
		return "botsmith...\n"
	}

	status := StatusStyle.Render("ready")
	if m.busy {
		status = m.spin.View() + " " + StatusStyle.Render("working (ctrl+c to cancel)")
	}
	statusLine := StatusModel.Render("botsmith") + "  " + StatusStyle.Render(m.cfg.Model) + "   " + status

	inputBlock := m.input.View()
	if len(m.mentionMatches) > 0 {
		var mb strings.Builder
		for i, match := range m.mentionMatches {
			style := MentionMatchStyle
			if i == m.mentionIndex {
				style = MentionSelectedStyle
			}
			mb.WriteString(style.Render(" " + match + " "))
			mb.WriteString("\n")
		}
		inputBlock = mb.String() + inputBlock
	}

	hint := StatusStyle.Render("enter send  ctrl+j newline  @ file  / commands  ctrl+c cancel/quit")

	return lipgloss.JoinVertical(lipgloss.Left,
		m.viewport.View(),
		"",
		inputBlock,
		statusLine,
		hint,
	)
}

func (m *Model) viewSetup() string {
	labels := []string{"API key", "Base URL  (blank = api.openai.com)", "Model"}

	var b strings.Builder
	b.WriteString(StatusModel.Render("botsmith") + "  " + SystemMsgStyle.Render("first run -- let's get you set up"))
	b.WriteString("\n\n")
	for i, ti := range m.setupInputs {
		if i == m.setupFocus {
			b.WriteString(SetupFocusedLabel.Render(labels[i]))
		} else {
			b.WriteString(SetupLabelStyle.Render(labels[i]))
		}
		b.WriteString("\n  " + ti.View() + "\n\n")
	}
	if m.setupErr != "" {
		b.WriteString(ErrorStyle.Render("error: "+m.setupErr) + "\n\n")
	}
	b.WriteString(StatusStyle.Render("tab / shift+tab: move field    enter: next field, or save & continue    ctrl+c: quit"))
	return b.String()
}
