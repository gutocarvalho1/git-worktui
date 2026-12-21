package tui

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gutocarvalho1/git-wt/internal/core"
)

// DefaultRefreshInterval is the periodic idle refresh interval.
const DefaultRefreshInterval = 5 * time.Second

// DataSource supplies repository queries and worktree actions to the TUI.
// *core.Repo satisfies DataSource directly.
type DataSource interface {
	ListWorktrees(ctx context.Context) ([]core.Worktree, error)
	StreamWorktreeStatuses(ctx context.Context, worktrees []core.Worktree) <-chan core.WorktreeStatus
	ListBranches(ctx context.Context) ([]core.Branch, error)
	ResolveBaseBranch(ctx context.Context, explicitBase string) (string, error)
	CreateWorktree(ctx context.Context, opts core.CreateOptions) (string, error)
	InspectRemove(ctx context.Context, wt core.Worktree) (core.RemoveInfo, error)
	RemoveWorktree(ctx context.Context, opts core.RemoveOptions) (core.RemoveResult, error)
	StaleWorktrees(ctx context.Context) ([]core.Worktree, error)
	PruneWorktrees(ctx context.Context, dryRun bool) ([]core.Worktree, error)
	ResolveEditor(ctx context.Context) (core.Command, error)
	ResolveShell() string
}

var _ DataSource = (*core.Repo)(nil)

// Option configures a Model.
type Option func(*Model)

// WithNow overrides the clock used for relative commit ages.
func WithNow(fn func() time.Time) Option {
	return func(m *Model) {
		if fn != nil {
			m.now = fn
		}
	}
}

// WithRefreshInterval overrides the periodic idle refresh interval.
func WithRefreshInterval(d time.Duration) Option {
	return func(m *Model) {
		if d > 0 {
			m.refreshInterval = d
		}
	}
}

// WithNoColor forces plain-text rendering without ANSI color codes.
func WithNoColor(noColor bool) Option {
	return func(m *Model) {
		m.noColor = noColor
	}
}

// WithExecProcess overrides the tea.ExecProcess runner used for external
// editor and shell invocations (primarily for unit tests).
func WithExecProcess(fn func(*exec.Cmd, tea.ExecCallback) tea.Cmd) Option {
	return func(m *Model) {
		if fn != nil {
			m.execProcess = fn
		}
	}
}

type viewMode int

const (
	modeList viewMode = iota
	modeFilter
	modeHelp
	modeNew
	modeRemove
	modePrune
	modeExec
)

type worktreeRow struct {
	status       core.WorktreeStatus
	statusLoaded bool
}

type worktreesLoadedMsg struct {
	gen       uint64
	worktrees []core.Worktree
	err       error
}

type statusReceivedMsg struct {
	gen    uint64
	status core.WorktreeStatus
	ch     <-chan core.WorktreeStatus
}

type statusStreamDoneMsg struct {
	gen uint64
}

type refreshTickMsg time.Time

// Model implements the Bubble Tea v2 model for the git-wt worktree dashboard.
type Model struct {
	ctx             context.Context
	source          DataSource
	now             func() time.Time
	refreshInterval time.Duration
	noColor         bool
	execProcess     func(*exec.Cmd, tea.ExecCallback) tea.Cmd

	mode        viewMode
	filterInput textinput.Model
	rows        []worktreeRow
	cursor      int
	offset      int
	width       int
	height      int
	loading     bool
	refreshing  bool
	refreshGen  uint64

	refreshCtx    context.Context
	refreshCancel context.CancelFunc

	actionGen         uint64
	execGen           uint64
	pendingSelectPath string
	newDlg            *newDialog
	removeDlg         *removeDialog
	pruneDlg          *pruneDialog

	notice      string
	noticeIsErr bool

	chosenPath string
	err        error
}

// NewModel creates a new TUI model backed by source.
func NewModel(ctx context.Context, source DataSource, opts ...Option) Model {
	if ctx == nil {
		ctx = context.Background()
	}

	m := Model{
		ctx:             ctx,
		source:          source,
		now:             time.Now,
		refreshInterval: DefaultRefreshInterval,
		execProcess:     tea.ExecProcess,
		mode:            modeList,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(&m)
		}
	}

	ti := textinput.New()
	ti.Prompt = "/ "
	ti.Placeholder = "filter by branch, path, or commit"
	ti.CharLimit = 256
	if m.noColor {
		ti.SetStyles(plainTextInputStyles())
	}
	m.filterInput = ti

	if m.source != nil {
		m.loading = true
		m.refreshing = true
		m.refreshGen = 1
		m.refreshCtx, m.refreshCancel = context.WithCancel(m.ctx)
	}

	return m
}

// SelectedPath returns the path chosen via go-to (Enter), or "" if the user quit.
func (m Model) SelectedPath() string {
	return m.chosenPath
}

// Init starts the initial worktree load and periodic refresh timer.
func (m Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	ti := textinput.New()
	ti.Prompt = "/ "
	ti.Placeholder = "filter by branch, path, or commit"
	ti.CharLimit = 256
	if m.noColor {
		ti.SetStyles(plainTextInputStyles())
	}
	m.filterInput = ti

	if m.source != nil {
		cmds = append(cmds, loadWorktreesCmd(m.refreshCtx, m.source, m.refreshGen))
	}
	if m.refreshInterval > 0 {
		cmds = append(cmds, scheduleRefreshTick(m.refreshInterval))
	}
	return tea.Batch(cmds...)
}

// Update handles Bubble Tea messages and keystrokes.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if w := msg.Width - 4; w > 4 {
			m.filterInput.SetWidth(w)
		}
		if m.newDlg != nil {
			m.newDlg.setWidth(msg.Width)
		}
		m.clampCursor()
		return m, nil

	case worktreesLoadedMsg:
		if msg.gen != m.refreshGen {
			return m, nil
		}
		m.loading = false
		if msg.err != nil {
			m.err = msg.err
			m.refreshing = false
			return m, nil
		}
		m.err = nil
		selectedPath := m.currentSelectedPath()
		if m.pendingSelectPath != "" {
			selectedPath = m.pendingSelectPath
			m.pendingSelectPath = ""
		}
		m.rows = mergeWorktrees(m.rows, msg.worktrees)
		if selectedPath != "" && m.filterQuery() != "" && m.hasRowPath(selectedPath) && !m.hasFilteredRowPath(selectedPath) {
			m.filterInput.SetValue("")
		}
		m.restoreSelection(selectedPath)

		if len(msg.worktrees) == 0 || m.source == nil {
			m.refreshing = false
			return m, nil
		}
		ch := m.source.StreamWorktreeStatuses(m.refreshCtx, msg.worktrees)
		return m, waitForStatusCmd(msg.gen, ch)

	case statusReceivedMsg:
		if msg.gen != m.refreshGen {
			return m, nil
		}
		m.rows = applyWorktreeStatus(m.rows, msg.status)
		return m, waitForStatusCmd(msg.gen, msg.ch)

	case statusStreamDoneMsg:
		if msg.gen != m.refreshGen {
			return m, nil
		}
		m.refreshing = false
		return m, nil

	case refreshTickMsg:
		tickCmd := scheduleRefreshTick(m.refreshInterval)
		if !m.refreshing && m.mode == modeList && m.source != nil {
			refreshCmd := m.startRefresh()
			return m, tea.Batch(refreshCmd, tickCmd)
		}
		return m, tickCmd

	case newBranchesLoadedMsg:
		return m.handleNewBranchesLoaded(msg)

	case newBaseResolvedMsg:
		return m.handleNewBaseResolved(msg)

	case worktreeCreatedMsg:
		return m.handleWorktreeCreated(msg)

	case removeInspectedMsg:
		return m.handleRemoveInspected(msg)

	case worktreeRemovedMsg:
		return m.handleWorktreeRemoved(msg)

	case staleWorktreesLoadedMsg:
		return m.handleStaleWorktreesLoaded(msg)

	case worktreesPrunedMsg:
		return m.handleWorktreesPruned(msg)

	case editorResolvedMsg:
		return m.handleEditorResolved(msg)

	case execFinishedMsg:
		return m.handleExecFinished(msg)

	case tea.KeyPressMsg:
		return m.updateKey(msg)
	}

	if m.mode == modeFilter {
		var cmd tea.Cmd
		m.filterInput, cmd = m.filterInput.Update(msg)
		return m, cmd
	}
	if m.mode == modeNew && m.newDlg != nil {
		return m.updateNewNonKey(msg)
	}

	return m, nil
}

func (m Model) updateKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m.quit("")
	}
	switch m.mode {
	case modeFilter:
		return m.updateFilterKey(msg)
	case modeHelp:
		return m.updateHelpKey(msg)
	case modeNew:
		return m.updateNewKey(msg)
	case modeRemove:
		return m.updateRemoveKey(msg)
	case modePrune:
		return m.updatePruneKey(msg)
	case modeExec:
		return m, nil
	default:
		return m.updateListKey(msg)
	}
}

func (m Model) updateListKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "j", "down":
		m.moveCursor(1)
		return m, nil
	case "k", "up":
		m.moveCursor(-1)
		return m, nil
	case "home":
		m.cursor = 0
		m.clampCursor()
		return m, nil
	case "end":
		m.cursor = len(m.filteredRows()) - 1
		m.clampCursor()
		return m, nil
	case "enter":
		row, ok := m.selectedRow()
		if !ok {
			return m, nil
		}
		return m.quit(row.status.Path)
	case "n":
		if m.source == nil {
			return m, nil
		}
		return m.openNewDialog()
	case "d":
		if m.source == nil {
			return m, nil
		}
		return m.openRemoveDialog(false)
	case "D":
		if m.source == nil {
			return m, nil
		}
		return m.openRemoveDialog(true)
	case "p":
		if m.source == nil {
			return m, nil
		}
		return m.openPruneDialog()
	case "e":
		if m.source == nil {
			return m, nil
		}
		return m.openEditorAction()
	case "s":
		if m.source == nil {
			return m, nil
		}
		return m.openShellAction()
	case "/":
		m.clearNotice()
		m.mode = modeFilter
		cmd := m.filterInput.Focus()
		return m, cmd
	case "?":
		m.clearNotice()
		m.mode = modeHelp
		return m, nil
	case "r":
		if m.source == nil {
			return m, nil
		}
		m.clearNotice()
		return m, m.startRefresh()
	case "q":
		return m.quit("")
	case "esc":
		if m.filterQuery() != "" {
			selected := m.currentSelectedPath()
			m.filterInput.SetValue("")
			m.restoreSelection(selected)
			return m, nil
		}
		return m.quit("")
	}
	return m, nil
}

func (m Model) updateFilterKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		selected := m.currentSelectedPath()
		m.filterInput.SetValue("")
		m.filterInput.Blur()
		m.mode = modeList
		m.restoreSelection(selected)
		return m, nil
	case "enter":
		m.filterInput.Blur()
		m.mode = modeList
		m.clampCursor()
		return m, nil
	case "up":
		m.moveCursor(-1)
		return m, nil
	case "down":
		m.moveCursor(1)
		return m, nil
	}

	selected := m.currentSelectedPath()
	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.restoreSelection(selected)
	return m, cmd
}

func (m Model) updateHelpKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "?", "esc":
		m.mode = modeList
		return m, nil
	case "q":
		return m.quit("")
	}
	return m, nil
}

func (m *Model) startRefresh() tea.Cmd {
	m.cancelRefresh()
	m.refreshGen++
	m.refreshing = true
	m.err = nil
	m.refreshCtx, m.refreshCancel = context.WithCancel(m.ctx)
	return loadWorktreesCmd(m.refreshCtx, m.source, m.refreshGen)
}

func (m Model) quit(path string) (tea.Model, tea.Cmd) {
	m.cancelRefresh()
	m.chosenPath = path
	return m, tea.Quit
}

func (m *Model) cancelRefresh() {
	if m.refreshCancel != nil {
		m.refreshCancel()
		m.refreshCancel = nil
	}
}

func (m Model) filterQuery() string {
	return strings.TrimSpace(m.filterInput.Value())
}

func (m Model) filteredRows() []worktreeRow {
	query := strings.ToLower(m.filterQuery())
	if query == "" {
		return m.rows
	}

	matched := make([]worktreeRow, 0, len(m.rows))
	for _, r := range m.rows {
		if matchesFilter(r, query) {
			matched = append(matched, r)
		}
	}
	return matched
}

func matchesFilter(r worktreeRow, queryLower string) bool {
	if strings.Contains(strings.ToLower(formatBranch(r.status.Worktree)), queryLower) {
		return true
	}
	if strings.Contains(strings.ToLower(r.status.Path), queryLower) {
		return true
	}
	if r.status.LastCommit != nil && strings.Contains(strings.ToLower(r.status.LastCommit.Subject), queryLower) {
		return true
	}
	return false
}

func plainTextInputStyles() textinput.Styles {
	plain := lipgloss.NewStyle()
	state := textinput.StyleState{
		Text:        plain,
		Placeholder: plain,
		Suggestion:  plain,
		Prompt:      plain,
	}
	return textinput.Styles{
		Focused: state,
		Blurred: state,
		Cursor: textinput.CursorStyle{
			Blink: false,
		},
	}
}

func (m Model) selectedRow() (worktreeRow, bool) {
	rows := m.filteredRows()
	if len(rows) == 0 || m.cursor < 0 || m.cursor >= len(rows) {
		return worktreeRow{}, false
	}
	return rows[m.cursor], true
}

func (m Model) currentSelectedPath() string {
	row, ok := m.selectedRow()
	if !ok {
		return ""
	}
	return row.status.Path
}

func (m *Model) moveCursor(delta int) {
	rows := m.filteredRows()
	if len(rows) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	m.cursor += delta
	m.clampCursor()
}

func (m *Model) clampCursor() {
	rows := m.filteredRows()
	if len(rows) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(rows) {
		m.cursor = len(rows) - 1
	}
	if m.height > 0 {
		maxRows := m.visibleRowCapacity()
		if m.cursor < m.offset {
			m.offset = m.cursor
		}
		if m.cursor >= m.offset+maxRows {
			m.offset = m.cursor - maxRows + 1
		}
		if maxOffset := max(0, len(rows)-maxRows); m.offset > maxOffset {
			m.offset = maxOffset
		}
		if m.offset < 0 {
			m.offset = 0
		}
	}
}

func (m Model) visibleRowCapacity() int {
	if m.height <= 0 {
		return len(m.rows)
	}
	// Header + blank (2), table header (1), blank + footer (2) = 5 lines.
	fixed := 5
	if m.mode == modeFilter || m.filterQuery() != "" {
		fixed += 2
	}
	if m.err != nil {
		fixed += 2
	}
	if m.notice != "" {
		fixed += 2
	}
	return max(1, m.height-fixed)
}

func (m *Model) setNotice(msg string, isErr bool) {
	m.notice = msg
	m.noticeIsErr = isErr
}

func (m *Model) clearNotice() {
	m.notice = ""
	m.noticeIsErr = false
}

func (m Model) hasRowPath(path string) bool {
	for _, r := range m.rows {
		if samePath(r.status.Path, path) {
			return true
		}
	}
	return false
}

func (m Model) hasFilteredRowPath(path string) bool {
	for _, r := range m.filteredRows() {
		if samePath(r.status.Path, path) {
			return true
		}
	}
	return false
}

func (m *Model) restoreSelection(path string) {
	rows := m.filteredRows()
	if path != "" {
		for i, r := range rows {
			if samePath(r.status.Path, path) {
				m.cursor = i
				m.clampCursor()
				return
			}
		}
	}
	m.clampCursor()
}

func samePath(a, b string) bool {
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if ca == cb {
		return true
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return false
}

func mergeWorktrees(prev []worktreeRow, wts []core.Worktree) []worktreeRow {
	prevByPath := make(map[string]worktreeRow, len(prev))
	for _, r := range prev {
		prevByPath[r.status.Path] = r
	}

	next := make([]worktreeRow, len(wts))
	for i, wt := range wts {
		if old, ok := prevByPath[wt.Path]; ok {
			old.status.Worktree = wt
			next[i] = old
		} else {
			next[i] = worktreeRow{
				status: core.WorktreeStatus{Worktree: wt},
			}
		}
	}
	return next
}

func applyWorktreeStatus(rows []worktreeRow, ws core.WorktreeStatus) []worktreeRow {
	next := make([]worktreeRow, len(rows))
	copy(next, rows)
	for i, r := range next {
		if r.status.Path == ws.Path {
			next[i] = worktreeRow{
				status:       ws,
				statusLoaded: true,
			}
			break
		}
	}
	return next
}

func loadWorktreesCmd(ctx context.Context, source DataSource, gen uint64) tea.Cmd {
	return func() tea.Msg {
		wts, err := source.ListWorktrees(ctx)
		return worktreesLoadedMsg{
			gen:       gen,
			worktrees: wts,
			err:       err,
		}
	}
}

func waitForStatusCmd(gen uint64, ch <-chan core.WorktreeStatus) tea.Cmd {
	return func() tea.Msg {
		ws, ok := <-ch
		if !ok {
			return statusStreamDoneMsg{gen: gen}
		}
		return statusReceivedMsg{
			gen:    gen,
			status: ws,
			ch:     ch,
		}
	}
}

func scheduleRefreshTick(d time.Duration) tea.Cmd {
	return tea.Tick(d, func(t time.Time) tea.Msg {
		return refreshTickMsg(t)
	})
}
