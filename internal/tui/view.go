package tui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gutocarvalho1/git-wt/internal/core"
)

const (
	defaultViewWidth = 100
	prefixWidth      = 2
	minPathWidth     = 14
	minCommitWidth   = 16
	minBranchWidth   = 8
)

type theme struct {
	title    lipgloss.Style
	header   lipgloss.Style
	selected lipgloss.Style
	clean    lipgloss.Style
	dirty    lipgloss.Style
	ahead    lipgloss.Style
	flagMain lipgloss.Style
	flagLock lipgloss.Style
	flagStal lipgloss.Style
	muted    lipgloss.Style
	err      lipgloss.Style
}

func newTheme(noColor bool) theme {
	if noColor {
		return theme{}
	}
	return theme{
		title:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Cyan),
		header:   lipgloss.NewStyle().Foreground(lipgloss.BrightBlack),
		selected: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Cyan),
		clean:    lipgloss.NewStyle().Foreground(lipgloss.Green),
		dirty:    lipgloss.NewStyle().Foreground(lipgloss.Yellow),
		ahead:    lipgloss.NewStyle().Foreground(lipgloss.Magenta),
		flagMain: lipgloss.NewStyle().Foreground(lipgloss.Cyan),
		flagLock: lipgloss.NewStyle().Foreground(lipgloss.Yellow),
		flagStal: lipgloss.NewStyle().Foreground(lipgloss.Red),
		muted:    lipgloss.NewStyle().Foreground(lipgloss.BrightBlack),
		err:      lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Red),
	}
}

type rowCells struct {
	row       worktreeRow
	branch    string
	path      string
	status    string
	upstream  string
	flags     string
	commitAge string
	commit    string
}

type tableLayout struct {
	gap               int
	showPath          bool
	showCommitAge     bool
	showCommitSubject bool
	showFlags         bool
	branchW           int
	pathW             int
	statusW           int
	upstreamW         int
	flagsW            int
	commitW           int
}

// View renders the TUI declaratively on the alternate screen.
func (m Model) View() tea.View {
	var content string
	th := newTheme(m.noColor)
	width := m.effectiveWidth()
	switch m.mode {
	case modeHelp:
		content = m.renderHelp()
	case modeNew:
		if m.newDlg != nil {
			content = m.newDlg.view(width, m.height, th)
		} else {
			content = m.renderList()
		}
	case modeRemove:
		if m.removeDlg != nil {
			content = m.removeDlg.view(width, th)
		} else {
			content = m.renderList()
		}
	case modePrune:
		if m.pruneDlg != nil {
			content = m.pruneDlg.view(width, th)
		} else {
			content = m.renderList()
		}
	default:
		content = m.renderList()
	}

	v := tea.NewView(content)
	v.AltScreen = true
	return v
}

func (m Model) effectiveWidth() int {
	if m.width > 0 {
		return m.width
	}
	return defaultViewWidth
}

func (m Model) renderList() string {
	th := newTheme(m.noColor)
	width := m.effectiveWidth()

	var lines []string

	title := "git-wt"
	if len(m.rows) > 0 {
		title = fmt.Sprintf("git-wt (%d)", len(m.rows))
	}
	headerLine := th.title.Render(title)
	if m.refreshing && len(m.rows) > 0 {
		headerLine += " " + th.muted.Render("(refreshing…)")
	}
	lines = append(lines, capLineWidth(headerLine, width), "")

	if m.mode == modeFilter {
		lines = append(lines, capLineWidth(m.filterInput.View(), width), "")
	} else if q := m.filterQuery(); q != "" {
		filterText := fmt.Sprintf("Filter: %s (esc to clear)", q)
		lines = append(lines, capLineWidth(th.muted.Render(filterText), width), "")
	}

	if m.err != nil {
		errLine := fmt.Sprintf("Error: %v", m.err)
		lines = append(lines, capLineWidth(th.err.Render(errLine), width), "")
	}

	if m.notice != "" {
		noticeStyle := th.clean
		if m.noticeIsErr {
			noticeStyle = th.err
		}
		lines = append(lines, capLineWidth(noticeStyle.Render(m.notice), width), "")
	}

	rows := m.filteredRows()
	switch {
	case m.loading && len(m.rows) == 0:
		lines = append(lines, capLineWidth(th.muted.Render("Loading worktrees…"), width))
	case len(rows) == 0:
		emptyMsg := "No worktrees found."
		if m.filterQuery() != "" {
			emptyMsg = "No matching worktrees."
		}
		lines = append(lines, capLineWidth(th.muted.Render(emptyMsg), width))
	default:
		now := m.now()
		cells := make([]rowCells, len(rows))
		for i, r := range rows {
			cells[i] = rowCells{
				row:       r,
				branch:    sanitizeCell(formatBranch(r.status.Worktree)),
				path:      sanitizeCell(r.status.Path),
				status:    sanitizeCell(formatDirtyStatus(r)),
				upstream:  sanitizeCell(formatUpstream(r)),
				flags:     sanitizeCell(formatFlags(r.status.Worktree)),
				commitAge: sanitizeCell(formatCommitAge(r, now)),
				commit:    sanitizeCell(formatLastCommit(r, now)),
			}
		}

		layout := computeTableLayout(cells, width)
		lines = append(lines, capLineWidth(renderHeaderRow(layout, th), width))

		start, end := m.visibleRowRange(len(cells), len(lines)+2)
		for i := start; i < end; i++ {
			rowLine := renderDataRow(cells[i], i == m.cursor, layout, th)
			lines = append(lines, capLineWidth(rowLine, width))
		}
	}

	lines = append(lines, "", capLineWidth(th.muted.Render(m.renderFooter()), width))
	return strings.Join(lines, "\n")
}

func (m Model) visibleRowRange(total, fixedLines int) (int, int) {
	if total == 0 {
		return 0, 0
	}
	if m.height <= 0 {
		return 0, total
	}
	maxRows := max(1, m.height-fixedLines)
	if total <= maxRows {
		return 0, total
	}

	start := m.offset
	if m.cursor < start {
		start = m.cursor
	}
	if m.cursor >= start+maxRows {
		start = m.cursor - maxRows + 1
	}
	if start < 0 {
		start = 0
	}
	if start+maxRows > total {
		start = total - maxRows
	}
	return start, start + maxRows
}

func (m Model) renderFooter() string {
	switch {
	case m.mode == modeFilter:
		return "enter: apply filter  esc: cancel  ↑/↓: move  ctrl+c: quit"
	case m.filterQuery() != "":
		return "j/k: move  enter: go to  n: new  d/D: remove  p: prune  e: editor  s: shell  esc: clear filter  ?: help  q: quit"
	default:
		return "j/k: move  enter: go to  n: new  d/D: remove  p: prune  e: editor  s: shell  /: filter  r: refresh  ?: help  q/esc: quit"
	}
}

func (m Model) renderHelp() string {
	th := newTheme(m.noColor)
	width := m.effectiveWidth()

	rawLines := []string{
		th.title.Render("git-wt — Help"),
		"",
		"Key bindings:",
		"  j/k, ↑/↓   Move selection",
		"  enter      Go to selected worktree (prints path on stdout)",
		"  n          New worktree (ctrl+b picks a different base branch)",
		"  d          Remove selected linked worktree",
		"  D          Force remove selected linked worktree (discards changes)",
		"  p          Prune stale worktrees",
		"  e          Open editor in selected worktree (wt.editor / $VISUAL / $EDITOR)",
		"  s          Open shell in selected worktree ($SHELL / %COMSPEC%)",
		"  r          Refresh worktrees and status",
		"  /          Filter worktrees by branch, path, or commit subject",
		"  ?          Toggle this help view",
		"  q / esc    Quit without printing (esc closes filter, dialog, or help first)",
		"  ctrl+c     Quit immediately without printing",
		"",
		th.muted.Render("Press ? or esc to return."),
	}
	for i, line := range rawLines {
		rawLines[i] = capLineWidth(line, width)
	}
	return strings.Join(rawLines, "\n")
}

func (r worktreeRow) hasCriticalStatus() bool {
	ws := r.status
	if ws.Stale || ws.Bare || !r.statusLoaded {
		return false
	}
	return ws.Err != nil || ws.Staged > 0 || ws.Unstaged > 0 || ws.Untracked > 0
}

func (r worktreeRow) hasUpstreamDivergence() bool {
	ws := r.status
	if ws.Stale || ws.Bare || !r.statusLoaded || ws.Err != nil || !ws.HasUpstream {
		return false
	}
	return ws.Ahead > 0 || ws.Behind > 0
}

func (r worktreeRow) hasFlags() bool {
	wt := r.status.Worktree
	return wt.Main || wt.Locked || wt.Stale
}

func computeTableLayout(cells []rowCells, width int) tableLayout {
	natBranch := lipgloss.Width("BRANCH")
	natPath := lipgloss.Width("PATH")
	natStatus := lipgloss.Width("STATUS")
	natUpstream := lipgloss.Width("UPSTREAM")
	natFlags := 0
	natCommitAge := lipgloss.Width("AGE")
	natCommit := lipgloss.Width("LAST COMMIT")

	minStatus := 4
	minUpstream := 5
	hasFlags := false

	for _, c := range cells {
		natBranch = max(natBranch, lipgloss.Width(c.branch))
		natPath = max(natPath, lipgloss.Width(c.path))
		natStatus = max(natStatus, lipgloss.Width(c.status))
		natUpstream = max(natUpstream, lipgloss.Width(c.upstream))
		natCommitAge = max(natCommitAge, lipgloss.Width(c.commitAge))
		natCommit = max(natCommit, lipgloss.Width(c.commit))

		if c.row.hasFlags() {
			hasFlags = true
			natFlags = max(natFlags, max(lipgloss.Width("FLAGS"), lipgloss.Width(c.flags)))
		}
		if c.row.hasCriticalStatus() {
			minStatus = max(minStatus, lipgloss.Width(c.status))
		}
		if c.row.hasUpstreamDivergence() {
			minUpstream = max(minUpstream, lipgloss.Width(c.upstream))
		}
	}
	minStatus = min(minStatus, natStatus)
	minUpstream = min(minUpstream, natUpstream)
	minFlags := natFlags

	gap := 2
	fixedMarkersW := natStatus + gap + natUpstream
	if hasFlags {
		fixedMarkersW += gap + natFlags
	}

	branchCap := min(natBranch, max(16, width/4))
	minCommitWithSubject := min(natCommit, max(minCommitWidth, natCommitAge+1+8))

	// Tier 1: All columns including LAST COMMIT (age + subject) and PATH.
	neededAll := prefixWidth + branchCap + gap + minPathWidth + gap + fixedMarkersW + gap + minCommitWithSubject
	if width >= neededAll {
		l := tableLayout{
			gap:               gap,
			showPath:          true,
			showCommitAge:     true,
			showCommitSubject: true,
			showFlags:         hasFlags,
			branchW:           branchCap,
			pathW:             minPathWidth,
			statusW:           natStatus,
			upstreamW:         natUpstream,
			flagsW:            natFlags,
			commitW:           minCommitWithSubject,
		}
		extra := width - neededAll
		add := min(extra, natBranch-l.branchW)
		l.branchW += add
		extra -= add

		add = min(extra, max(0, natPath-l.pathW))
		l.pathW += add
		extra -= add

		add = min(extra, max(0, natCommit-l.commitW))
		l.commitW += add
		return l
	}

	// Tier 2: Drop commit subject first; keep commit age, PATH, and status markers.
	neededWithPathAndAge := prefixWidth + branchCap + gap + minPathWidth + gap + fixedMarkersW + gap + natCommitAge
	if width >= neededWithPathAndAge {
		l := tableLayout{
			gap:           gap,
			showPath:      true,
			showCommitAge: true,
			showFlags:     hasFlags,
			branchW:       branchCap,
			pathW:         minPathWidth,
			statusW:       natStatus,
			upstreamW:     natUpstream,
			flagsW:        natFlags,
			commitW:       natCommitAge,
		}
		extra := width - neededWithPathAndAge
		add := min(extra, natBranch-l.branchW)
		l.branchW += add
		extra -= add

		add = min(extra, max(0, natPath-l.pathW))
		l.pathW += add
		return l
	}

	// Tier 3: Drop PATH next; keep commit age, BRANCH, and status markers when age fits.
	neededWithAge := prefixWidth + branchCap + gap + fixedMarkersW + gap + natCommitAge
	if width >= neededWithAge {
		l := tableLayout{
			gap:           gap,
			showCommitAge: true,
			showFlags:     hasFlags,
			branchW:       branchCap,
			statusW:       natStatus,
			upstreamW:     natUpstream,
			flagsW:        natFlags,
			commitW:       natCommitAge,
		}
		extra := width - neededWithAge
		add := min(extra, natBranch-l.branchW)
		l.branchW += add
		return l
	}

	// Tier 4: Drop commit age as well; keep BRANCH + STATUS + UPSTREAM (+ FLAGS).
	l := tableLayout{
		gap:       gap,
		showFlags: hasFlags,
		branchW:   natBranch,
		statusW:   natStatus,
		upstreamW: natUpstream,
		flagsW:    natFlags,
	}

	numCols := 3
	if hasFlags {
		numCols = 4
	}

	// If natural widths fit with gap=2, we're done.
	totalNatural := prefixWidth + l.branchW + l.statusW + l.upstreamW + l.flagsW + gap*(numCols-1)
	if totalNatural <= width {
		return l
	}

	// Try shrinking only Branch down to minBranchWidth while keeping gap=2 and full markers.
	availGap2 := width - prefixWidth - gap*(numCols-1)
	markersNat := natStatus + natUpstream + natFlags
	if availGap2-markersNat >= min(natBranch, minBranchWidth) {
		l.branchW = availGap2 - markersNat
		return l
	}

	// Ultra-narrow: tighten gap to 1 space and preserve critical status markers.
	l.gap = 1
	avail := max(0, width-prefixWidth-l.gap*(numCols-1))
	l.branchW = min(natBranch, minBranchWidth)
	l.statusW = minStatus
	l.upstreamW = minUpstream
	l.flagsW = minFlags

	used := l.branchW + l.statusW + l.upstreamW + l.flagsW
	if used <= avail {
		extra := avail - used
		add := min(extra, natBranch-l.branchW)
		l.branchW += add
		extra -= add

		add = min(extra, natUpstream-l.upstreamW)
		l.upstreamW += add
		extra -= add

		add = min(extra, natStatus-l.statusW)
		l.statusW += add
		extra -= add

		add = min(extra, natFlags-l.flagsW)
		l.flagsW += add
		return l
	}

	// Extreme width: shrink branch down to 4, then upstream/status/flags as needed.
	excess := used - avail
	shrink := func(cur *int, floor int) {
		if excess <= 0 || *cur <= floor {
			return
		}
		d := min(excess, *cur-floor)
		*cur -= d
		excess -= d
	}
	shrink(&l.branchW, 4)
	shrink(&l.upstreamW, 4)
	shrink(&l.statusW, 4)
	shrink(&l.flagsW, 4)
	shrink(&l.branchW, 1)
	shrink(&l.upstreamW, 1)
	shrink(&l.statusW, 1)
	shrink(&l.flagsW, 1)
	return l
}

func renderHeaderRow(l tableLayout, th theme) string {
	sep := strings.Repeat(" ", l.gap)
	cols := []string{
		padRight(truncateRight("BRANCH", l.branchW), l.branchW),
	}
	if l.showPath {
		cols = append(cols, padRight(truncateRight("PATH", l.pathW), l.pathW))
	}
	cols = append(cols,
		padRight(truncateRight("STATUS", l.statusW), l.statusW),
		padRight(truncateRight("UPSTREAM", l.upstreamW), l.upstreamW),
	)
	if l.showFlags {
		cols = append(cols, padRight(truncateRight("FLAGS", l.flagsW), l.flagsW))
	}
	if l.showCommitSubject {
		cols = append(cols, padRight(truncateRight("LAST COMMIT", l.commitW), l.commitW))
	} else if l.showCommitAge {
		cols = append(cols, padRight(truncateRight("AGE", l.commitW), l.commitW))
	}
	line := "  " + strings.TrimRight(strings.Join(cols, sep), " ")
	return th.header.Render(line)
}

func renderDataRow(c rowCells, selected bool, l tableLayout, th theme) string {
	sep := strings.Repeat(" ", l.gap)

	prefix := "  "
	if selected {
		prefix = th.selected.Render("> ")
	}

	branchText := padRight(truncateRight(c.branch, l.branchW), l.branchW)
	if selected {
		branchText = th.selected.Render(branchText)
	}

	cols := []string{branchText}
	if l.showPath {
		pathText := padRight(truncateLeft(c.path, l.pathW), l.pathW)
		cols = append(cols, th.muted.Render(pathText))
	}

	statusRaw := padRight(truncateRight(c.status, l.statusW), l.statusW)
	cols = append(cols, styleDirtyStatus(c.row, statusRaw, th))

	upstreamRaw := padRight(truncateRight(c.upstream, l.upstreamW), l.upstreamW)
	cols = append(cols, styleUpstream(c.row, upstreamRaw, th))

	if l.showFlags {
		flagsRaw := padRight(truncateRight(c.flags, l.flagsW), l.flagsW)
		cols = append(cols, styleFlags(c.row.status.Worktree, flagsRaw, th))
	}

	if l.showCommitSubject {
		commitRaw := truncateRight(c.commit, l.commitW)
		cols = append(cols, th.muted.Render(commitRaw))
	} else if l.showCommitAge {
		ageRaw := truncateRight(c.commitAge, l.commitW)
		cols = append(cols, th.muted.Render(ageRaw))
	}

	return strings.TrimRight(prefix+strings.Join(cols, sep), " ")
}

func styleDirtyStatus(r worktreeRow, padded string, th theme) string {
	ws := r.status
	switch {
	case ws.Stale || ws.Bare || !r.statusLoaded:
		return th.muted.Render(padded)
	case ws.Err != nil:
		return th.err.Render(padded)
	case ws.Staged > 0 || ws.Unstaged > 0 || ws.Untracked > 0:
		return th.dirty.Render(padded)
	default:
		return th.clean.Render(padded)
	}
}

func styleUpstream(r worktreeRow, padded string, th theme) string {
	ws := r.status
	switch {
	case ws.Stale || ws.Bare || !r.statusLoaded || ws.Err != nil || !ws.HasUpstream:
		return th.muted.Render(padded)
	case ws.Ahead > 0 || ws.Behind > 0:
		return th.ahead.Render(padded)
	default:
		return th.clean.Render(padded)
	}
}

func styleFlags(wt core.Worktree, padded string, th theme) string {
	switch {
	case wt.Stale:
		return th.flagStal.Render(padded)
	case wt.Locked:
		return th.flagLock.Render(padded)
	case wt.Main:
		return th.flagMain.Render(padded)
	default:
		return th.muted.Render(padded)
	}
}

func sanitizeCell(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ", "\t", " ").Replace(s)
}

func capLineWidth(line string, width int) string {
	if width <= 0 || lipgloss.Width(line) <= width {
		return line
	}
	return lipgloss.NewStyle().MaxWidth(width).Render(line)
}

func truncateRight(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > maxW-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	b.WriteRune('…')
	return b.String()
}

func truncateLeft(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	runes := []rune(s)
	w := 0
	start := len(runes)
	for i := len(runes) - 1; i >= 0; i-- {
		rw := lipgloss.Width(string(runes[i]))
		if w+rw > maxW-1 {
			break
		}
		w += rw
		start = i
	}
	return "…" + string(runes[start:])
}

func padRight(s string, targetW int) string {
	w := lipgloss.Width(s)
	if w >= targetW {
		return s
	}
	return s + strings.Repeat(" ", targetW-w)
}

func formatBranch(wt core.Worktree) string {
	switch {
	case wt.Detached:
		return "(detached)"
	case wt.Bare:
		return "(bare)"
	case wt.Branch == "":
		return "-"
	default:
		return wt.Branch
	}
}

func formatDirtyStatus(r worktreeRow) string {
	ws := r.status
	if ws.Stale || ws.Bare {
		return "-"
	}
	if !r.statusLoaded {
		return "…"
	}
	if ws.Err != nil {
		return "error"
	}

	var parts []string
	if ws.Staged > 0 {
		parts = append(parts, fmt.Sprintf("+%d", ws.Staged))
	}
	if ws.Unstaged > 0 {
		parts = append(parts, fmt.Sprintf("~%d", ws.Unstaged))
	}
	if ws.Untracked > 0 {
		parts = append(parts, fmt.Sprintf("?%d", ws.Untracked))
	}
	if len(parts) == 0 {
		return "clean"
	}
	return strings.Join(parts, " ")
}

func formatUpstream(r worktreeRow) string {
	ws := r.status
	if ws.Stale || ws.Bare {
		return "-"
	}
	if !r.statusLoaded {
		return "…"
	}
	if ws.Err != nil {
		return "-"
	}
	if !ws.HasUpstream {
		return "no upstream"
	}
	if ws.Ahead == 0 && ws.Behind == 0 {
		return "up to date"
	}

	var parts []string
	if ws.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("↑%d", ws.Ahead))
	}
	if ws.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d", ws.Behind))
	}
	return strings.Join(parts, " ")
}

func formatCommitAge(r worktreeRow, now time.Time) string {
	ws := r.status
	if ws.Stale || ws.Bare {
		return "-"
	}
	if !r.statusLoaded {
		return "…"
	}
	if ws.LastCommit == nil {
		return "-"
	}
	return formatRelativeAge(now, ws.LastCommit.Time)
}

func formatLastCommit(r worktreeRow, now time.Time) string {
	age := formatCommitAge(r, now)
	ws := r.status
	if ws.Stale || ws.Bare || !r.statusLoaded || ws.LastCommit == nil || ws.LastCommit.Subject == "" {
		return age
	}
	return age + " " + ws.LastCommit.Subject
}

func formatRelativeAge(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo ago", int(d/(30*24*time.Hour)))
	default:
		return fmt.Sprintf("%dy ago", int(d/(365*24*time.Hour)))
	}
}

func formatFlags(wt core.Worktree) string {
	var flags []string
	if wt.Main {
		flags = append(flags, "main")
	}
	if wt.Locked {
		flags = append(flags, "locked")
	}
	if wt.Stale {
		flags = append(flags, "stale")
	}
	return strings.Join(flags, ",")
}
