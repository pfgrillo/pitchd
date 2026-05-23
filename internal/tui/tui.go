// Package tui implements a keyboard-driven terminal UI for pitchd.
// Uses only the standard library — no bubbletea or lipgloss needed.
// ANSI escape sequences for colours and cursor movement.
package tui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pfgrillo/pitchd/internal/store"
)

// ─────────────────────────────────────────────
// ANSI helpers
// ─────────────────────────────────────────────

const (
	esc        = "\033["
	reset      = "\033[0m"
	bold       = "\033[1m"
	dim        = "\033[2m"
	clear      = "\033[2J\033[H"
	hideCursor = "\033[?25l"
	showCursor = "\033[?25h"
	altBuf     = "\033[?1049h"
	normBuf    = "\033[?1049l"
)

func fg(r, g, b int) string    { return fmt.Sprintf("\033[38;2;%d;%d;%dm", r, g, b) }
func bg(r, g, b int) string    { return fmt.Sprintf("\033[48;2;%d;%d;%dm", r, g, b) }
func move(row, col int) string { return fmt.Sprintf("\033[%d;%dH", row, col) }

// Colour palette (matches the mockup)
var (
	colBg      = bg(26, 26, 26)
	colSidebar = bg(17, 17, 17)
	colBar     = bg(22, 22, 22)
	colSel     = bg(15, 46, 35)
	colBorder  = fg(51, 51, 51)

	colPrimary = fg(224, 224, 224)
	colMuted   = fg(136, 135, 128)
	colDim2    = fg(85, 85, 85)
	colGreen   = fg(29, 158, 117)
	colAmber   = fg(239, 159, 39)
	colRed     = fg(226, 75, 74)
	colBlue    = fg(55, 138, 221)
	colPurple  = fg(127, 119, 221)

	colSelFg = fg(29, 158, 117) // active sidebar item
)

// ─────────────────────────────────────────────
// Pane / view state
// ─────────────────────────────────────────────

type pane int

const (
	paneLeads pane = iota
	paneFollowups
	paneStats
	paneProfile
)

// App holds all UI state.
type App struct {
	db           *store.DB
	pane         pane
	filterStatus string // "" = all
	leads        []store.Lead
	followups    []store.DueFollowup
	cursor       int
	search       string
	searching    bool
	stats        map[string]int
	profile      *store.Profile
	message      string // status bar message
	messageAt    time.Time
	width        int
	height       int
}

// Run opens the alternate buffer and starts the event loop.
func Run(db *store.DB) error {
	app := &App{db: db}

	// Enter raw mode + alternate buffer
	rawMode(true)
	fmt.Print(altBuf + hideCursor)
	defer func() {
		fmt.Print(normBuf + showCursor)
		rawMode(false)
	}()

	app.resize()
	app.reload()
	app.render()

	buf := make([]byte, 8)
	for {
		n, _ := os.Stdin.Read(buf)
		if n == 0 {
			continue
		}

		key := string(buf[:n])
		done := app.handleKey(key)
		if done {
			break
		}

		app.render()
	}

	return nil
}

// ─────────────────────────────────────────────
// Data loading
// ─────────────────────────────────────────────

func (a *App) reload() {
	var leads []store.Lead
	var err error

	if a.search != "" {
		leads, err = a.db.SearchLeads(a.search, 200)
	} else if a.filterStatus != "" {
		leads, err = a.db.ListLeadsByStatus(a.filterStatus)
	} else {
		// All active leads
		for _, s := range []string{"new", "contacted", "replied", "proposed", "won"} {
			sl, e := a.db.ListLeadsByStatus(s)
			if e == nil {
				leads = append(leads, sl...)
			}
		}
		err = nil
	}
	if err == nil {
		a.leads = leads
	}

	a.followups, _ = a.db.DueFollowups()
	a.stats, _ = a.db.PipelineStats()
	a.profile, _ = a.db.GetProfile()

	if a.cursor >= len(a.leads) {
		a.cursor = max(0, len(a.leads)-1)
	}
}

// ─────────────────────────────────────────────
// Key handling
// ─────────────────────────────────────────────

func (a *App) handleKey(key string) (quit bool) {
	if a.searching {
		return a.handleSearchKey(key)
	}

	switch key {
	case "q", "Q":
		return true
	case "\x1b[A", "k": // up
		if a.cursor > 0 {
			a.cursor--
		}
	case "\x1b[B", "j": // down
		if a.cursor < len(a.leads)-1 {
			a.cursor++
		}
	case "/":
		a.searching = true
		a.search = ""
	case "\x1b": // escape — clear filter
		a.search = ""
		a.filterStatus = ""
		a.reload()
	case "r", "R":
		a.reload()
		a.setMsg("reloaded")
	case "1":
		a.pane = paneLeads
		a.filterStatus = ""
		a.reload()
	case "2":
		a.pane = paneLeads
		a.filterStatus = "new"
		a.reload()
	case "3":
		a.pane = paneLeads
		a.filterStatus = "contacted"
		a.reload()
	case "4":
		a.pane = paneLeads
		a.filterStatus = "replied"
		a.reload()
	case "5":
		a.pane = paneLeads
		a.filterStatus = "proposed"
		a.reload()
	case "6":
		a.pane = paneLeads
		a.filterStatus = "won"
		a.reload()
	case "f", "F":
		a.pane = paneFollowups
	case "s", "S":
		a.pane = paneStats
	case "p", "P":
		a.pane = paneProfile
	}
	return false
}

func (a *App) handleSearchKey(key string) (quit bool) {
	switch key {
	case "\r", "\n": // enter — commit search
		a.searching = false
		a.reload()
	case "\x1b": // escape — cancel
		a.searching = false
		a.search = ""
		a.reload()
	case "\x7f", "\b": // backspace
		if len(a.search) > 0 {
			_, size := utf8.DecodeLastRuneInString(a.search)
			a.search = a.search[:len(a.search)-size]
		}
	default:
		if len(key) == 1 && key[0] >= 32 {
			a.search += key
		}
	}
	return false
}

func (a *App) setMsg(s string) {
	a.message = s
	a.messageAt = time.Now()
}

// ─────────────────────────────────────────────
// Rendering
// ─────────────────────────────────────────────

func (a *App) resize() {
	a.width, a.height = termSize()
	if a.width < 80 {
		a.width = 80
	}
	if a.height < 24 {
		a.height = 24
	}
}

func (a *App) render() {
	a.resize()
	var b strings.Builder

	b.WriteString(clear)

	a.renderSidebar(&b)
	a.renderTopbar(&b)

	switch a.pane {
	case paneLeads:
		a.renderLeads(&b)
	case paneFollowups:
		a.renderFollowups(&b)
	case paneStats:
		a.renderStats(&b)
	case paneProfile:
		a.renderProfile(&b)
	}

	a.renderBottombar(&b)

	fmt.Print(b.String())
}

const sidebarW = 22

func (a *App) renderSidebar(b *strings.Builder) {
	stages := []struct {
		label  string
		filter string
		key    string
	}{
		{"All leads", "", "1"},
		{"New", "new", "2"},
		{"Contacted", "contacted", "3"},
		{"Replied", "replied", "4"},
		{"Proposed", "proposed", "5"},
		{"Won", "won", "6"},
	}

	for row := 1; row <= a.height; row++ {
		b.WriteString(move(row, 1))
		b.WriteString(colSidebar)
		b.WriteString(strings.Repeat(" ", sidebarW))
		b.WriteString(reset)
	}

	// Title
	b.WriteString(move(1, 1))
	b.WriteString(colSidebar + bold + colGreen)
	b.WriteString(pad("  pitchd", sidebarW))
	b.WriteString(reset)

	row := 3
	b.WriteString(move(row, 1))
	b.WriteString(colSidebar + colDim2)
	b.WriteString(pad("  PIPELINE", sidebarW))
	b.WriteString(reset)
	row++

	for _, s := range stages {
		active := (a.pane == paneLeads && a.filterStatus == s.filter && !a.searching)
		count := a.stats[s.filter]
		if s.filter == "" {
			count = 0
			for _, v := range a.stats {
				count += v
			}
		}

		b.WriteString(move(row, 1))
		if active {
			b.WriteString(colSidebar + colSelFg + bold)
		} else {
			b.WriteString(colSidebar + colMuted)
		}
		label := fmt.Sprintf("  %s %s", s.key, s.label)
		b.WriteString(pad(label, sidebarW-5))
		if count > 0 && !active {
			b.WriteString(colDim2 + fmt.Sprintf("%3d", count))
		} else {
			b.WriteString("   ")
		}
		b.WriteString(reset + "  ")
		row++
	}

	row++
	b.WriteString(move(row, 1))
	b.WriteString(colSidebar + colDim2)
	b.WriteString(pad("  TOOLS", sidebarW))
	b.WriteString(reset)
	row++

	tools := []struct{ label, key string }{
		{"f  Follow-ups", "f"},
		{"s  Stats", "s"},
		{"p  Profile", "p"},
	}
	for _, t := range tools {
		active := (t.key == "f" && a.pane == paneFollowups) ||
			(t.key == "s" && a.pane == paneStats) ||
			(t.key == "p" && a.pane == paneProfile)

		due := ""
		if t.key == "f" && len(a.followups) > 0 {
			due = fmt.Sprintf("%2d", len(a.followups))
		}

		b.WriteString(move(row, 1))
		if active {
			b.WriteString(colSidebar + colSelFg + bold)
		} else {
			b.WriteString(colSidebar + colMuted)
		}
		b.WriteString(pad("  "+t.label, sidebarW-4))
		if due != "" {
			b.WriteString(colRed + due)
		} else {
			b.WriteString("  ")
		}
		b.WriteString(reset + "  ")
		row++
	}

	// Vertical border
	for r := 1; r <= a.height; r++ {
		b.WriteString(move(r, sidebarW+1))
		b.WriteString(colBorder + colSidebar + "│" + reset)
	}
}

func (a *App) renderTopbar(b *strings.Builder) {
	w := a.width - sidebarW - 1
	col := sidebarW + 2

	b.WriteString(move(1, col))
	b.WriteString(colBar + bold + colPrimary)

	title := "All leads"
	if a.filterStatus != "" {
		title = strings.ToUpper(a.filterStatus[:1]) + a.filterStatus[1:]
	}
	if a.pane == paneFollowups {
		title = "Follow-ups due"
	}
	if a.pane == paneStats {
		title = "Stats"
	}
	if a.pane == paneProfile {
		title = "Profile"
	}

	searchPart := ""
	if a.searching {
		searchPart = colAmber + "  /  " + colPrimary + a.search + "█"
	} else if a.search != "" {
		searchPart = colMuted + fmt.Sprintf("  /  %s", a.search)
	}

	line := fmt.Sprintf("  %s%s", title, searchPart)
	b.WriteString(line)
	b.WriteString(strings.Repeat(" ", max(0, w-visLen(line))))
	b.WriteString(reset)

	// Horizontal border under topbar
	b.WriteString(move(2, col))
	b.WriteString(colBorder)
	b.WriteString(strings.Repeat("─", w))
	b.WriteString(reset)
}

func (a *App) renderLeads(b *strings.Builder) {
	col := sidebarW + 2
	w := a.width - sidebarW - 1
	startRow := 3

	// Stats row
	total := 0
	for _, v := range a.stats {
		total += v
	}
	replied := a.stats["replied"]
	contacted := a.stats["contacted"]
	won := a.stats["won"]

	replyRate := 0
	if contacted > 0 {
		replyRate = 100 * replied / contacted
	}
	dueCount := len(a.followups)

	statW := (w - 4) / 4
	b.WriteString(move(startRow, col))

	renderStatCard(b, col, startRow, statW, "total leads", fmt.Sprintf("%d", total), colPrimary)
	renderStatCard(b, col+statW+1, startRow, statW, "reply rate", fmt.Sprintf("%d%%", replyRate), colAmber)
	renderStatCard(b, col+2*(statW+1), startRow, statW, "won", fmt.Sprintf("%d", won), colGreen)
	renderStatCard(b, col+3*(statW+1), startRow, statW, "follow-ups due", fmt.Sprintf("%d", dueCount), colRed)

	// Table header
	headerRow := startRow + 3
	b.WriteString(move(headerRow, col))
	b.WriteString(colDim2)
	b.WriteString(tableRow(w, "  ID", "Company", "Stack", "Status", "Score", "Updated"))
	b.WriteString(reset)

	b.WriteString(move(headerRow+1, col))
	b.WriteString(colBorder + strings.Repeat("─", w) + reset)

	// Rows
	maxRows := a.height - headerRow - 4
	start := 0
	if a.cursor >= maxRows {
		start = a.cursor - maxRows + 1
	}

	for i, l := range a.leads {
		if i < start {
			continue
		}
		if i-start >= maxRows {
			break
		}

		row := headerRow + 2 + (i - start)
		b.WriteString(move(row, col))

		selected := i == a.cursor
		if selected {
			b.WriteString(colSel)
		} else if i%2 == 0 {
			b.WriteString(colBg)
		} else {
			b.WriteString(bg(22, 22, 22))
		}

		idStr := fmt.Sprintf("%3d", l.ID)
		score := scoreStr(l.Score)
		age := ageStr(l.UpdatedAt)

		line := tableRow(w,
			colDim2+"  "+idStr,
			colPrimary+truncate(l.Company, 24),
			colMuted+truncate(l.TechStack, 18),
			statusStr(l.Status),
			colGreen+score,
			colDim2+age,
		)
		b.WriteString(line)
		b.WriteString(reset)
	}

	if len(a.leads) == 0 {
		b.WriteString(move(headerRow+3, col))
		b.WriteString(colMuted + "  no leads found" + reset)
	}
}

func renderStatCard(b *strings.Builder, col, row, w int, label, value, valueColor string) {
	b.WriteString(move(row, col))
	b.WriteString(bg(30, 30, 30) + colDim2)
	b.WriteString(pad("  "+label, w))
	b.WriteString(reset)

	b.WriteString(move(row+1, col))
	b.WriteString(bg(30, 30, 30) + valueColor + bold)
	b.WriteString(pad("  "+value, w))
	b.WriteString(reset)
}

func (a *App) renderFollowups(b *strings.Builder) {
	col := sidebarW + 2
	row := 3

	if len(a.followups) == 0 {
		b.WriteString(move(row+2, col))
		b.WriteString(colGreen + "  ✓ No follow-ups due." + reset)
		return
	}

	b.WriteString(move(row, col))
	b.WriteString(colDim2 + tableRow(a.width-sidebarW-1, "  Lead ID", "Company", "Due", "Note") + reset)
	b.WriteString(move(row+1, col))
	b.WriteString(colBorder + strings.Repeat("─", a.width-sidebarW-1) + reset)

	for i, f := range a.followups {
		b.WriteString(move(row+2+i, col))
		line := tableRow(a.width-sidebarW-1,
			colDim2+fmt.Sprintf("  %d", f.LeadID),
			colPrimary+truncate(f.Company, 24),
			colAmber+f.DueAt[:10],
			colMuted+truncate(f.Note, 40),
		)
		b.WriteString(line + reset)
	}
}

func (a *App) renderStats(b *strings.Builder) {
	col := sidebarW + 2
	row := 3
	w := a.width - sidebarW - 20

	stages := []string{"new", "contacted", "replied", "proposed", "won", "lost", "discarded"}
	total := 0
	for _, v := range a.stats {
		total += v
	}

	b.WriteString(move(row, col))
	b.WriteString(colDim2 + "  Pipeline funnel" + reset)
	row += 2

	maxVal := 1
	for _, s := range stages {
		if a.stats[s] > maxVal {
			maxVal = a.stats[s]
		}
	}

	for _, s := range stages {
		n := a.stats[s]
		barW := 0
		if maxVal > 0 {
			barW = n * w / maxVal
		}

		b.WriteString(move(row, col))
		b.WriteString(colMuted + fmt.Sprintf("  %-12s ", s))

		color := colMuted
		switch s {
		case "new":
			color = colBlue
		case "contacted":
			color = colPurple
		case "replied":
			color = colGreen
		case "proposed":
			color = colAmber
		case "won":
			color = colGreen + bold
		case "lost", "discarded":
			color = colDim2
		}

		b.WriteString(color + strings.Repeat("█", barW))
		b.WriteString(colDim2 + strings.Repeat("░", max(0, w-barW)))
		b.WriteString(colMuted + fmt.Sprintf("  %d", n) + reset)
		row++
	}

	row++
	b.WriteString(move(row, col))
	b.WriteString(colDim2 + fmt.Sprintf("  total  %d", total) + reset)
	row++

	// Conversion rates
	if c := a.stats["contacted"]; c > 0 {
		rate := 100 * a.stats["replied"] / c
		b.WriteString(move(row, col))
		b.WriteString(colMuted + fmt.Sprintf("  contact → reply    %s%d%%%s", colAmber, rate, reset))
		row++
	}
	if r := a.stats["replied"]; r > 0 {
		rate := 100 * a.stats["proposed"] / r
		b.WriteString(move(row, col))
		b.WriteString(colMuted + fmt.Sprintf("  reply → proposed   %s%d%%%s", colAmber, rate, reset))
		row++
	}
	if p := a.stats["proposed"]; p > 0 {
		rate := 100 * a.stats["won"] / p
		b.WriteString(move(row, col))
		b.WriteString(colMuted + fmt.Sprintf("  proposed → won     %s%d%%%s", colGreen, rate, reset))
	}
}

func (a *App) renderProfile(b *strings.Builder) {
	col := sidebarW + 2
	row := 3

	if a.profile == nil || a.profile.Name == "" {
		b.WriteString(move(row+2, col))
		b.WriteString(colAmber + "  Profile not set. Run: pitchd profile set --name ..." + reset)
		return
	}

	p := a.profile
	fields := []struct{ label, value string }{
		{"Name", p.Name},
		{"Title", p.Title},
		{"Skills", p.Skills},
		{"Bio", p.Bio},
		{"Portfolio", p.Portfolio},
		{"Rate (EUR)", fmt.Sprintf("%.0f", p.RateEUR)},
		{"Timezone", p.Timezone},
	}

	for _, f := range fields {
		if f.value == "" {
			continue
		}
		b.WriteString(move(row, col))
		b.WriteString(colDim2 + fmt.Sprintf("  %-14s", f.label))
		b.WriteString(colPrimary + truncate(f.value, 60) + reset)
		row++
	}
}

func (a *App) renderBottombar(b *strings.Builder) {
	row := a.height
	col := sidebarW + 2
	w := a.width - sidebarW - 1

	b.WriteString(move(row-1, col))
	b.WriteString(colBorder + strings.Repeat("─", w) + reset)

	b.WriteString(move(row, col))
	b.WriteString(colBar)

	msg := a.message
	if time.Since(a.messageAt) > 3*time.Second {
		msg = ""
	}

	hints := "  " + colDim2 + "↑↓ " + colMuted + "nav  " +
		colDim2 + "/ " + colMuted + "search  " +
		colDim2 + "r " + colMuted + "reload  " +
		colDim2 + "q " + colMuted + "quit"

	if msg != "" {
		hints = "  " + colGreen + msg
	}

	ver := colGreen + "● v0.1.0  "
	line := hints + strings.Repeat(" ", max(0, w-visLen(hints)-len("● v0.1.0  ")-2)) + ver
	b.WriteString(line + reset)
}

// ─────────────────────────────────────────────
// Layout helpers
// ─────────────────────────────────────────────

// tableRow distributes columns across width w.
func tableRow(w int, cols ...string) string {
	colW := []int{6, 26, 20, 12, 8, 10}
	var b strings.Builder
	for i, col := range cols {
		if i < len(colW) {
			b.WriteString(pad(col, colW[i]))
		} else {
			b.WriteString(col)
		}
	}
	// Fill remainder
	used := 0
	for _, cw := range colW[:len(cols)] {
		used += cw
	}
	if w > used {
		b.WriteString(strings.Repeat(" ", w-used))
	}
	return b.String()
}

func pad(s string, n int) string {
	vl := visLen(s)
	if vl >= n {
		return s
	}
	return s + strings.Repeat(" ", n-vl)
}

// visLen returns visible length (strips ANSI escape codes).
func visLen(s string) int {
	inEsc := false
	count := 0
	for _, r := range s {
		if r == '\033' {
			inEsc = true
			continue
		}
		if inEsc {
			if r == 'm' {
				inEsc = false
			}
			continue
		}
		count++
	}
	return count
}

func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n-1]) + "…"
}

func statusStr(s string) string {
	switch s {
	case "new":
		return colBlue + "new      "
	case "contacted":
		return colPurple + "contacted"
	case "replied":
		return colGreen + "replied  "
	case "proposed":
		return colAmber + "proposed "
	case "won":
		return colGreen + bold + "won      "
	case "lost":
		return colDim2 + "lost     "
	default:
		return colDim2 + s
	}
}

func scoreStr(n int) string {
	filled := strings.Repeat("●", n)
	empty := strings.Repeat("○", 5-n)
	return filled + colDim2 + empty
}

func ageStr(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Format("Jan 2")
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// ─────────────────────────────────────────────
// Terminal raw mode + size
// ─────────────────────────────────────────────

func rawMode(enable bool) {
	if enable {
		exec.Command("stty", "-F", "/dev/tty", "raw", "-echo").Run()
	} else {
		exec.Command("stty", "-F", "/dev/tty", "sane").Run()
	}
}

func termSize() (int, int) {
	cmd := exec.Command("stty", "size")
	cmd.Stdin = os.Stdin
	out, err := cmd.Output()
	if err != nil {
		return 120, 40
	}
	var h, w int
	fmt.Sscanf(strings.TrimSpace(string(out)), "%d %d", &h, &w)
	if w == 0 || h == 0 {
		return 120, 40
	}
	return w, h
}
