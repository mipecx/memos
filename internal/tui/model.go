package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/mipecx/memos/internal/llm"
	"github.com/mipecx/memos/internal/memory"
)

type chatMessage struct {
	role      string
	content   string
	createdAt time.Time
}

type botResponseMsg struct {
	content   string
	err       error
	userInput string // set for normal chat; used to trigger fact extraction
}

type factsSuggestedMsg struct {
	facts []string
	err   error
}

type factsSavedMsg struct {
	saved int
	err   error
}

type Model struct {
	viewport       viewport.Model
	messages       []chatMessage
	input          textarea.Model
	width          int
	height         int
	ctx            context.Context
	mem            *memory.MemoryManager
	store          *memory.SQLStore
	chatLogManager *memory.ChatLogManager
	llmClient      llm.LLM
	loading        bool
	pendingFacts   []string
	mdRenderer     *glamour.TermRenderer
}

func (m Model) Init() tea.Cmd {
	return textarea.Blink
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if isNewlineKey(msg) {
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			m.syncInputHeight()
			return m, cmd
		}

		switch msg.Type {
		case tea.KeyCtrlC:
			return m, tea.Quit
		case tea.KeyEnter:
			input := strings.TrimSpace(m.input.Value())
			if input == "" {
				break
			}
			if m.loading {
				break
			}
			m.input.SetValue("")
			m.syncInputHeight()

			if len(m.pendingFacts) > 0 {
				facts := m.pendingFacts
				m.pendingFacts = nil
				m.input.Placeholder = placeholderDefault
				now := time.Now()

				selected := selectedFacts(input, facts)
				if len(selected) == 0 {
					m.appendSystem("Skipped saving suggested facts.", now)
					m.updateViewport()
					break
				}
				m.appendSystem(fmt.Sprintf("Saving %d fact(s)...", len(selected)), now)
				m.loading = true
				m.updateViewport()
				return m, m.saveFacts(selected)
			}

			normalized := memory.NormalizeCommand(input)
			now := time.Now()

			switch {
			case strings.HasPrefix(normalized, "/remember "):
				fact := strings.TrimSpace(strings.TrimPrefix(normalized, "/remember "))
				if fact == "" {
					m.appendSystem("Usage: /remember <fact>  (or /r <fact>)", now)
					m.updateViewport()
					break
				}
				m.appendSystem("Saving to long-term memory...", now)
				m.loading = true
				m.updateViewport()
				return m, m.runRemember(fact)

			case strings.HasPrefix(normalized, "/recall "):
				query := strings.TrimSpace(strings.TrimPrefix(normalized, "/recall "))
				if query == "" {
					m.appendSystem("Usage: /recall <query>  (or /rc <query>)", now)
					m.updateViewport()
					break
				}
				m.appendSystem("Recall: searching daily_summaries (chronicle) + episodes (semantic)...", now)
				m.loading = true
				m.updateViewport()
				return m, m.runRecall(query)

			case normalized == "/summarize_day":
				m.appendSystem("Summarizing today's chat logs...", now)
				m.loading = true
				m.updateViewport()
				return m, m.runSummarizeDay()

			default:
				m.messages = append(m.messages, chatMessage{role: "user", content: input, createdAt: now})
				m.loading = true
				m.updateViewport()
				return m, m.sendMessage(input)
			}
		}

	case botResponseMsg:
		m.loading = false
		if msg.err != nil {
			m.messages = append(m.messages, chatMessage{role: "bot", content: "Error: " + msg.err.Error(), createdAt: time.Now()})
			m.updateViewport()
			return m, nil
		}
		m.messages = append(m.messages, chatMessage{role: "bot", content: msg.content, createdAt: time.Now()})
		m.updateViewport()
		if msg.userInput != "" && memory.ShouldExtractFacts(msg.userInput) {
			m.loading = true
			m.updateViewport()
			return m, m.extractFacts(msg.userInput)
		}
		return m, nil

	case factsSuggestedMsg:
		m.loading = false
		if msg.err != nil {
			m.appendSystem("Could not extract facts: "+msg.err.Error(), time.Now())
			m.updateViewport()
			return m, nil
		}
		if len(msg.facts) == 0 {
			return m, nil
		}
		m.pendingFacts = msg.facts
		m.input.Placeholder = placeholderFacts
		m.appendSystem(formatSuggestedFacts(msg.facts), time.Now())
		m.updateViewport()
		return m, nil

	case factsSavedMsg:
		m.loading = false
		now := time.Now()
		if msg.err != nil {
			m.messages = append(m.messages, chatMessage{role: "bot", content: "Error: " + msg.err.Error(), createdAt: now})
		} else if msg.saved > 0 {
			m.appendSystem(fmt.Sprintf("Saved %d fact(s) to long-term memory.", msg.saved), now)
		}
		m.updateViewport()
		return m, nil

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.mdRenderer = nil

		bubbleWidth := (msg.Width * 70) / 100
		m.configureInputWidth(bubbleWidth)
		m.syncInputHeight()

		viewportWidth := bubbleWidth
		viewportHeight := msg.Height - m.input.Height() - 3
		if viewportHeight < 4 {
			viewportHeight = 4
		}
		m.viewport = viewport.New(viewportWidth, viewportHeight)
		m.updateViewport()
		return m, nil
	}

	var cmd tea.Cmd
	var vpCmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.syncInputHeight()
	m.viewport, vpCmd = m.viewport.Update(msg)
	return m, tea.Batch(cmd, vpCmd)
}

func (m Model) View() string {
	if m.width == 0 {
		return "Initializing..."
	}

	bubbleWidth := (m.width * 70) / 100

	inputStyle := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), false, false, true, false).
		BorderForeground(lipgloss.Color("24")).
		Padding(0, 1).
		Width(bubbleWidth)

	if m.input.Focused() {
		inputStyle = inputStyle.BorderForeground(lipgloss.Color("45"))
	}

	m.configureInputWidth(bubbleWidth)
	m.syncInputHeight()
	renderedInput := inputStyle.Render(m.input.View())
	renderedViewport := m.viewport.View()

	centeredViewport := lipgloss.PlaceHorizontal(m.width, lipgloss.Center, renderedViewport)
	centeredInput := lipgloss.PlaceHorizontal(m.width, lipgloss.Center, renderedInput)

	return centeredViewport + "\n" + centeredInput
}

func New(ctx context.Context, mem *memory.MemoryManager, store *memory.SQLStore, chatLog *memory.ChatLogManager, llmClient llm.LLM) Model {
	return Model{
		input:          newInput(),
		ctx:            ctx,
		mem:            mem,
		store:          store,
		chatLogManager: chatLog,
		llmClient:      llmClient,
	}
}

func (m *Model) appendSystem(content string, at time.Time) {
	m.messages = append(m.messages, chatMessage{role: "system", content: content, createdAt: at})
}

func (m Model) sendMessage(input string) tea.Cmd {
	userInput := input
	return func() tea.Msg {
		if err := m.chatLogManager.AppendLog(m.ctx, "user", input); err != nil {
			return botResponseMsg{err: err, userInput: userInput}
		}

		systemPrompt, err := memory.BuildChatSystemPrompt(m.ctx, m.store, m.chatLogManager)
		if err != nil {
			return botResponseMsg{err: err, userInput: userInput}
		}

		response, err := m.llmClient.GenerateResponse(m.ctx, systemPrompt, input)
		if err != nil {
			return botResponseMsg{err: err, userInput: userInput}
		}

		if err := m.chatLogManager.AppendLog(m.ctx, "bot", response); err != nil {
			return botResponseMsg{err: err, userInput: userInput}
		}

		return botResponseMsg{content: response, userInput: userInput}
	}
}

func (m Model) extractFacts(userInput string) tea.Cmd {
	return func() tea.Msg {
		facts, err := memory.ExtractFacts(m.ctx, userInput, m.llmClient)
		return factsSuggestedMsg{facts: facts, err: err}
	}
}

func (m Model) saveFacts(facts []string) tea.Cmd {
	return func() tea.Msg {
		saved := 0
		for _, fact := range facts {
			if _, err := memory.RememberFact(m.ctx, m.mem, m.store, fact); err != nil {
				return factsSavedMsg{saved: saved, err: err}
			}
			saved++
		}
		return factsSavedMsg{saved: saved}
	}
}

func (m Model) runRemember(fact string) tea.Cmd {
	return func() tea.Msg {
		msg, err := memory.RememberFact(m.ctx, m.mem, m.store, fact)
		if err != nil {
			return botResponseMsg{err: err}
		}
		return botResponseMsg{content: msg}
	}
}

func (m Model) runRecall(query string) tea.Cmd {
	return func() tea.Msg {
		answer, err := memory.RecallAnswer(m.ctx, query, m.mem, m.store, m.llmClient)
		if err != nil {
			return botResponseMsg{err: err}
		}
		if answer == "" {
			return botResponseMsg{content: "Chronicle and episodes are empty. Chat, use /r, or run /sd after a conversation."}
		}
		return botResponseMsg{content: answer}
	}
}

func (m Model) runSummarizeDay() tea.Cmd {
	return func() tea.Msg {
		if err := m.chatLogManager.SummarizeAndClear(m.ctx, m.llmClient, m.mem); err != nil {
			return botResponseMsg{err: err}
		}
		return botResponseMsg{content: "Today's chat logs summarized and cleared."}
	}
}

func (m *Model) updateViewport() {
	if m.width == 0 {
		return
	}

	bubbleWidth := (m.width * 70) / 100
	textWidth := bubbleWidth - 2

	if m.mdRenderer == nil {
		r, _ := glamour.NewTermRenderer(
			glamour.WithAutoStyle(),
			glamour.WithWordWrap(textWidth),
		)
		m.mdRenderer = r
	}

	var b strings.Builder
	for _, msg := range m.messages {
		switch msg.role {
		case "system":
			systemStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
			wrapped := lipgloss.NewStyle().Width(textWidth).Render(msg.content)
			for _, line := range strings.Split(wrapped, "\n") {
				b.WriteString(systemStyle.Render(line) + "\n")
			}
			b.WriteString("\n")

		case "user":
			prefixStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
			contentStyle := lipgloss.NewStyle().
				Padding(0, 1).
				Background(lipgloss.Color("237")).
				Foreground(lipgloss.Color("255"))

			prefix := fmt.Sprintf("[%s] You", msg.createdAt.Format("15:04"))
			b.WriteString(prefixStyle.Render(prefix) + "\n")

			wrapped := lipgloss.NewStyle().Width(textWidth).Render(msg.content)
			lines := strings.Split(wrapped, "\n")

			for _, line := range lines {
				cleaned := strings.TrimRight(line, " ")
				extra := textWidth - lipgloss.Width(cleaned)
				if extra < 0 {
					extra = 0
				}
				paddedLine := cleaned + strings.Repeat(" ", extra)
				b.WriteString(contentStyle.Render(paddedLine) + "\n")
			}
			b.WriteString("\n")

		default:
			prefixStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
			contentStyle := lipgloss.NewStyle().
				Padding(0, 1).
				Foreground(lipgloss.Color("255"))

			prefix := fmt.Sprintf("[%s] Assistant", msg.createdAt.Format("15:04"))
			b.WriteString(prefixStyle.Render(prefix) + "\n")

			formattedContent, err := m.mdRenderer.Render(m.contentStylePatch(msg.content))
			if err != nil {
				formattedContent = msg.content
			}
			formattedContent = strings.TrimSpace(formattedContent)

			lines := strings.Split(formattedContent, "\n")
			for _, line := range lines {
				visibleWidth := lipgloss.Width(line)
				extra := textWidth - visibleWidth
				if extra < 0 {
					extra = 0
				}

				paddedLine := line + strings.Repeat(" ", extra)
				b.WriteString(contentStyle.Render(paddedLine) + "\n")
			}
			b.WriteString("\n")
		}
	}
	if m.loading {
		b.WriteString("Thinking...\n")
	}
	m.viewport.SetContent(b.String())
	m.viewport.GotoBottom()
}

func (m *Model) contentStylePatch(content string) string {
	return strings.ReplaceAll(content, "\n\n", "\n")
}
