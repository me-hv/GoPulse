package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gopulse/internal/checker"
	"gopulse/internal/export"
	"gopulse/internal/models"
	"gopulse/internal/workerpool"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type appState int

const (
	stateInput appState = iota
	stateChecking
	stateSummary
)

// Msg types for internal routing
type resultMsg models.CheckResult
type doneMsg struct{}

// UIModel holds the state of the GoPulse TUI.
type UIModel struct {
	state          appState
	textarea       textarea.Model
	progress       progress.Model
	spinner        spinner.Model

	// Data
	allResults     []models.CheckResult
	invalidURLs    []string
	activeCheckMap map[string]bool

	// Concurrency
	pool       *workerpool.Pool
	resultChan <-chan models.CheckResult

	// Counters
	totalCount   int
	doneCount    int
	upCount      int
	downCount    int
	timeoutCount int
	invalidCount int

	// Scrolling
	scrollOffset  int
	visibleHeight int

	// Settings
	workers int
	timeout time.Duration

	// UI State
	width     int
	height    int
	statusMsg string
	startTime time.Time
	elapsed   time.Duration
}

// NewUIModel initializes the TUI model.
func NewUIModel(workers int, timeout time.Duration) UIModel {
	// Textarea for bulk paste
	ta := textarea.New()
	ta.Placeholder = "Paste your URLs here, one per line...\n\ngoogle.com\ngithub.com\ngo.dev"
	ta.Focus()
	ta.SetWidth(65)
	ta.SetHeight(12)
	ta.CharLimit = 100000 // support large pastes

	// Spinner
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("#6366f1"))

	// Progress bar
	prog := progress.New(
		progress.WithScaledGradient("#6366f1", "#22c55e"),
		progress.WithWidth(40),
		progress.WithoutPercentage(),
	)

	return UIModel {
		state:          stateInput,
		textarea:       ta,
		spinner:        sp,
		progress:       prog,
		activeCheckMap: make(map[string]bool),
		workers:        workers,
		timeout:        timeout,
		visibleHeight:  10, // default fallback, adjusted on WindowSizeMsg
	}
}

// Init triggers initial commands.
func (m UIModel) Init() tea.Cmd {
	return tea.Batch(
		textarea.Blink,
	)
}

// recvMsg returns a command that waits for a result from the pool channel.
func recvMsg(ch <-chan models.CheckResult) tea.Cmd {
	return func() tea.Msg {
		res, ok := <-ch
		if !ok {
			return doneMsg{}
		}
		return resultMsg(res)
	}
}

// startChecking begins testing all URLs entered in the textarea.
func (m UIModel) startChecking() (tea.Model, tea.Cmd) {
	val := m.textarea.Value()
	lines := strings.Split(val, "\n")

	seen := make(map[string]bool)
	var toCheck []string
	var invalid []string

	m.allResults = nil
	m.activeCheckMap = make(map[string]bool)
	m.invalidURLs = nil
	m.doneCount = 0
	m.upCount = 0
	m.downCount = 0
	m.timeoutCount = 0
	m.invalidCount = 0

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if seen[line] {
			continue
		}
		seen[line] = true

		normalized := checker.NormalizeURL(line)
		if checker.IsValidURL(normalized) {
			toCheck = append(toCheck, line)
			m.activeCheckMap[line] = true
			m.allResults = append(m.allResults, models.CheckResult{
				InputURL: line,
				URL:      normalized,
				Status:   "", // checking
			})
		} else {
			invalid = append(invalid, line)
			m.invalidURLs = append(m.invalidURLs, line)
			m.allResults = append(m.allResults, models.CheckResult{
				InputURL: line,
				URL:      line,
				Status:   models.StatusINVALID,
			})
			m.invalidCount++
		}
	}

	m.totalCount = len(m.allResults)
	if m.totalCount == 0 {
		m.statusMsg = "Please enter at least one URL."
		return m, nil
	}

	m.doneCount = len(invalid) // invalid are counted as done immediately
	m.scrollOffset = 0
	m.statusMsg = ""

	if len(toCheck) == 0 {
		// No valid URLs to check, show summary instantly
		m.state = stateSummary
		m.elapsed = 0
		return m, nil
	}

	m.state = stateChecking
	m.startTime = time.Now()

	m.pool = workerpool.New(m.workers, m.timeout)
	m.resultChan = m.pool.Start(context.Background(), toCheck)

	return m, tea.Batch(
		m.spinner.Tick,
		recvMsg(m.resultChan),
	)
}

// startRecheck runs checks for DOWN and TIMEOUT URLs again.
func (m UIModel) startRecheck() (tea.Model, tea.Cmd) {
	var toRecheck []string

	for i, r := range m.allResults {
		if r.Status == models.StatusDOWN || r.Status == models.StatusTIMEOUT {
			toRecheck = append(toRecheck, r.InputURL)
			m.allResults[i].Status = "" // reset status
			m.allResults[i].HTTPCode = 0
			m.allResults[i].ResponseTime = 0
			m.allResults[i].ResponseTimeMS = 0
			m.allResults[i].ErrorMsg = ""
			m.activeCheckMap[r.InputURL] = true
		}
	}

	if len(toRecheck) == 0 {
		m.statusMsg = "No failed URLs (DOWN/TIMEOUT) to recheck."
		return m, nil
	}

	m.state = stateChecking
	m.statusMsg = ""
	m.doneCount = len(m.allResults) - len(toRecheck)
	m.totalCount = len(m.allResults)
	m.scrollOffset = 0
	m.startTime = time.Now()

	// Adjust count values
	m.upCount = 0
	m.timeoutCount = 0
	m.downCount = 0
	for _, r := range m.allResults {
		switch r.Status {
		case models.StatusUP:
			m.upCount++
		case models.StatusINVALID:
			// keep invalidCount as is
		}
	}

	m.pool = workerpool.New(m.workers, m.timeout)
	m.resultChan = m.pool.Start(context.Background(), toRecheck)

	return m, tea.Batch(
		m.spinner.Tick,
		recvMsg(m.resultChan),
	)
}

// Update handles incoming messages and triggers TUI state updates.
func (m UIModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.progress.Width = msg.Width - 25

		// Calculate visible height for the scrollable table
		// stateInput uses textarea, stateSummary has the dashboard card (about 8 lines)
		m.visibleHeight = msg.Height - 16
		if m.visibleHeight < 5 {
			m.visibleHeight = 5
		}

		m.textarea.SetWidth(msg.Width - 10)
		return m, nil

	case resultMsg:
		// Find matching result in allResults and update it
		for i, r := range m.allResults {
			if r.InputURL == msg.InputURL && r.Status == "" {
				m.allResults[i] = models.CheckResult(msg)
				delete(m.activeCheckMap, msg.InputURL)
				break
			}
		}

		m.doneCount++
		switch msg.Status {
		case models.StatusUP:
			m.upCount++
		case models.StatusDOWN:
			m.downCount++
		case models.StatusTIMEOUT:
			m.timeoutCount++
		}

		pct := float64(m.doneCount) / float64(m.totalCount)
		return m, tea.Batch(
			m.progress.SetPercent(pct),
			recvMsg(m.resultChan),
		)

	case doneMsg:
		m.state = stateSummary
		m.elapsed = time.Since(m.startTime)
		if m.pool != nil {
			m.pool.Stop()
		}
		return m, nil

	case spinner.TickMsg:
		if m.state == stateChecking {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		return m, nil

	case progress.FrameMsg:
		newProg, cmd := m.progress.Update(msg)
		m.progress = newProg.(progress.Model)
		return m, cmd

	case tea.KeyMsg:
		// Global quit command
		if msg.String() == "ctrl+c" {
			if m.pool != nil {
				m.pool.Stop()
			}
			return m, tea.Quit
		}

		// Input State keyboard routing
		if m.state == stateInput {
			switch msg.String() {
			case "ctrl+s":
				return m.startChecking()
			case "enter":
				// If cursor is on a blank line, start the check.
				val := m.textarea.Value()
				lines := strings.Split(val, "\n")
				if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" && strings.TrimSpace(val) != "" {
					return m.startChecking()
				}
			}
			var cmd tea.Cmd
			m.textarea, cmd = m.textarea.Update(msg)
			return m, cmd
		}

		// Checking or Summary State keyboard routing
		switch msg.String() {
		case "q", "esc":
			if m.pool != nil {
				m.pool.Stop()
			}
			return m, tea.Quit

		case "up", "k":
			if m.scrollOffset > 0 {
				m.scrollOffset--
			}

		case "down", "j":
			if m.scrollOffset < len(m.allResults)-m.visibleHeight {
				m.scrollOffset++
			}

		case "a":
			if m.state == stateSummary {
				m.state = stateInput
				m.textarea.Focus()
				m.statusMsg = ""
			}

		case "c":
			if m.state == stateSummary {
				m.state = stateInput
				m.textarea.Reset()
				m.textarea.Focus()
				m.allResults = nil
				m.invalidURLs = nil
				m.statusMsg = ""
				m.scrollOffset = 0
			}

		case "r":
			if m.state == stateSummary {
				return m.startRecheck()
			}

		case "e":
			if m.state == stateSummary {
				jsonF, csvF, err := export.ExportResults(m.allResults)
				if err != nil {
					m.statusMsg = errStyle.Render(fmt.Sprintf("Export failed: %v", err))
				} else {
					m.statusMsg = successStyle.Render(fmt.Sprintf("✓ Exported successfully to %s and %s", jsonF, csvF))
				}
			}
		}
	}

	return m, nil
}

// View compiles and renders the terminal UI.
func (m UIModel) View() string {
	var sb strings.Builder

	// Header
	sb.WriteString(titleStyle.Render("⚡ GoPulse"))
	sb.WriteString("\n")
	sb.WriteString(subtitleStyle.Render("Concurrent Bulk URL Health Monitor  ·  Bubble Tea + Lip Gloss"))
	sb.WriteString("\n\n")

	switch m.state {
	case stateInput:
		sb.WriteString(inputLabelStyle.Render("  Enter/Paste URLs (one per line):"))
		sb.WriteString("\n  ")
		sb.WriteString(inputBoxStyle.Render(m.textarea.View()))
		sb.WriteString("\n\n")

		if m.statusMsg != "" {
			sb.WriteString(errStyle.Render("  " + m.statusMsg) + "\n\n")
		}

		sb.WriteString(dimStyle.Render("  [Ctrl+S] / [Enter on empty line] -> Start Check  ·  [Ctrl+C] -> Quit"))

	case stateChecking:
		// Progress bar
		sb.WriteString("  ")
		sb.WriteString(m.progress.View())
		sb.WriteString("  ")
		sb.WriteString(dimStyle.Render(fmt.Sprintf("%d / %d done", m.doneCount, m.totalCount)))
		sb.WriteString("\n\n")

		sb.WriteString("  " + m.spinner.View() + checkingStyle.Render(" Checking URLs in progress...") + "\n\n")

		// Results Table
		sb.WriteString(m.renderTable())
		sb.WriteString("\n")

		sb.WriteString(footerStyle.Render(
			"  [Up/Down/j/k] -> Scroll results  ·  [Ctrl+C] -> Quit",
		))

	case stateSummary:
		// Dashboard Metrics
		sb.WriteString(m.renderSummaryDashboard())
		sb.WriteString("\n")

		if m.statusMsg != "" {
			sb.WriteString("  " + m.statusMsg + "\n\n")
		}

		// Results Table
		sb.WriteString(m.renderTable())
		sb.WriteString("\n")

		// Footer Keybindings
		sb.WriteString(footerStyle.Render(
			"  [A] Add URLs  ·  [R] Recheck Failed  ·  [E] Export  ·  [C] Clear  ·  [Q] Quit",
		))
	}

	sb.WriteString("\n")
	return appStyle.Render(sb.String())
}

// renderRow aligns the columns.
func renderRow(status, code, respTime, urlStr string, statusStyle lipgloss.Style) string {
	s := statusStyle.Render(fmt.Sprintf("%-10s", status))
	c := dimStyle.Render(fmt.Sprintf("%-6s", code))
	t := dimStyle.Render(fmt.Sprintf("%-15s", respTime))
	u := urlStyle.Render(urlStr)
	return fmt.Sprintf("  %s %s %s %s", s, c, t, u)
}

// renderTable displays the scrollable results table.
func (m UIModel) renderTable() string {
	var sb strings.Builder

	header := fmt.Sprintf("  %-10s %-6s %-15s %s", "STATUS", "CODE", "RESPONSE TIME", "URL")
	sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#818cf8")).Render(header) + "\n")
	sb.WriteString(dimStyle.Render("  " + strings.Repeat("─", 65)) + "\n")

	if len(m.allResults) == 0 {
		sb.WriteString("  No results.\n")
		return sb.String()
	}

	// Calculate range of rows to display based on scrolling
	endIndex := m.scrollOffset + m.visibleHeight
	if endIndex > len(m.allResults) {
		endIndex = len(m.allResults)
	}

	// Adjust offset if window resized or items reduced
	if m.scrollOffset > len(m.allResults)-m.visibleHeight {
		m.scrollOffset = len(m.allResults) - m.visibleHeight
		if m.scrollOffset < 0 {
			m.scrollOffset = 0
		}
	}

	for i := m.scrollOffset; i < endIndex; i++ {
		r := m.allResults[i]

		var statusStr string
		var statusStyle lipgloss.Style
		var codeStr string
		var timeStr string

		// If actively checking this item, display a spinner in status
		if m.state == stateChecking && m.activeCheckMap[r.InputURL] {
			statusStr = "CHECKING"
			statusStyle = checkingStyle
			codeStr = "-"
			timeStr = "-"
		} else {
			switch r.Status {
			case models.StatusUP:
				statusStr = "UP"
				statusStyle = upStyle
				codeStr = strconv.Itoa(r.HTTPCode)
				timeStr = fmt.Sprintf("%dms", r.ResponseTimeMS)
			case models.StatusDOWN:
				statusStr = "DOWN"
				statusStyle = downStyle
				if r.HTTPCode > 0 {
					codeStr = strconv.Itoa(r.HTTPCode)
				} else {
					codeStr = "-"
				}
				timeStr = fmt.Sprintf("%dms", r.ResponseTimeMS)
			case models.StatusTIMEOUT:
				statusStr = "TIMEOUT"
				statusStyle = timeoutStyle
				codeStr = "-"
				timeStr = fmt.Sprintf("%dms", r.ResponseTimeMS)
			case models.StatusINVALID:
				statusStr = "INVALID"
				statusStyle = invalidStyle
				codeStr = "-"
				timeStr = "-"
			default:
				statusStr = "PENDING"
				statusStyle = dimStyle
				codeStr = "-"
				timeStr = "-"
			}
		}

		// Show dynamic indicator if active
		urlField := r.URL
		if m.state == stateChecking && m.activeCheckMap[r.InputURL] {
			urlField = m.spinner.View() + " " + r.URL
		}

		sb.WriteString(renderRow(statusStr, codeStr, timeStr, urlField, statusStyle) + "\n")
	}

	// Show pagination/scrolling indicator if there are more results than space
	if len(m.allResults) > m.visibleHeight {
		sb.WriteString(dimStyle.Render(fmt.Sprintf("  (showing %d-%d of %d, use Up/Down keys to scroll)",
			m.scrollOffset+1, endIndex, len(m.allResults))) + "\n")
	}

	return sb.String()
}

// renderSummaryDashboard compiles and formats statistics.
func (m UIModel) renderSummaryDashboard() string {
	var successRate float64
	// Calculate success rate relative to valid URLs or total?
	// User requested "Success Rate: 84%" (UP/Total)
	if m.totalCount > 0 {
		successRate = (float64(m.upCount) / float64(m.totalCount)) * 100
	}

	statTotal := fmt.Sprintf("Total URLs: %d", m.totalCount)
	statUP := fmt.Sprintf("UP: %d", m.upCount)
	statDOWN := fmt.Sprintf("DOWN: %d", m.downCount)
	statTIMEOUT := fmt.Sprintf("TIMEOUT: %d", m.timeoutCount)
	statINVALID := fmt.Sprintf("INVALID: %d", m.invalidCount)
	statRate := fmt.Sprintf("Success Rate: %.1f%%", successRate)

	// Custom color-coded styles
	col1 := lipgloss.JoinVertical(lipgloss.Left,
		lipgloss.NewStyle().Foreground(lipgloss.Color("#cbd5e1")).Render(statTotal),
		lipgloss.NewStyle().Foreground(lipgloss.Color("#a3e635")).Render(statRate),
	)
	col2 := lipgloss.JoinVertical(lipgloss.Left,
		lipgloss.NewStyle().Foreground(lipgloss.Color("#22c55e")).Render(statUP),
		lipgloss.NewStyle().Foreground(lipgloss.Color("#ef4444")).Render(statDOWN),
	)
	col3 := lipgloss.JoinVertical(lipgloss.Left,
		lipgloss.NewStyle().Foreground(lipgloss.Color("#fb923c")).Render(statTIMEOUT),
		lipgloss.NewStyle().Foreground(lipgloss.Color("#64748b")).Render(statINVALID),
	)

	// Combine columns with space padding
	dashboardGrid := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(24).Render(col1),
		lipgloss.NewStyle().Width(20).Render(col2),
		lipgloss.NewStyle().Width(22).Render(col3),
	)

	durationStr := m.elapsed.Round(time.Millisecond).String()
	if m.elapsed == 0 {
		durationStr = "0ms"
	}

	headerText := fmt.Sprintf("📊 SUMMARY DASHBOARD (Completed in %s)", durationStr)
	header := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#818cf8")).Render(headerText)

	return dashboardStyle.Render(header + "\n\n" + dashboardGrid)
}
