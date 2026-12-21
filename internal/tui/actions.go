package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/gutocarvalho1/git-wt/internal/core"
)

type newDialogFocus int

const (
	newFocusBranch newDialogFocus = iota
	newFocusBase
)

type newDialog struct {
	gen            uint64
	branchInput    textinput.Model
	baseInput      textinput.Model
	focus          newDialogFocus
	branches       []core.Branch
	branchesLoaded bool
	defaultBase    string
	baseLoaded     bool
	baseTouched    bool
	baseErr        error
	suggestionIdx  int
	submitting     bool
	err            error
	checkedOutPath string
}

type newBranchesLoadedMsg struct {
	gen      uint64
	branches []core.Branch
	err      error
}

type newBaseResolvedMsg struct {
	gen  uint64
	base string
	err  error
}

type worktreeCreatedMsg struct {
	gen    uint64
	branch string
	path   string
	err    error
}

func (m Model) openNewDialog() (tea.Model, tea.Cmd) {
	m.clearNotice()
	m.actionGen++
	gen := m.actionGen

	branchIn := textinput.New()
	branchIn.Prompt = "Branch: "
	branchIn.Placeholder = "feat/my-branch"
	branchIn.CharLimit = 256
	if m.noColor {
		branchIn.SetStyles(plainTextInputStyles())
	}

	baseIn := textinput.New()
	baseIn.Prompt = "Base:   "
	baseIn.Placeholder = "default base branch"
	baseIn.CharLimit = 256
	if m.noColor {
		baseIn.SetStyles(plainTextInputStyles())
	}

	dlg := &newDialog{
		gen:         gen,
		branchInput: branchIn,
		baseInput:   baseIn,
		focus:       newFocusBranch,
	}
	dlg.setWidth(m.effectiveWidth())
	focusCmd := dlg.branchInput.Focus()

	m.newDlg = dlg
	m.mode = modeNew

	cmds := []tea.Cmd{
		loadBranchesCmd(m.ctx, m.source, gen),
		resolveBaseBranchCmd(m.ctx, m.source, gen),
	}
	if focusCmd != nil {
		cmds = append(cmds, focusCmd)
	}
	return m, tea.Batch(cmds...)
}

func (d *newDialog) setWidth(totalWidth int) {
	if totalWidth <= 0 {
		return
	}
	w := max(12, totalWidth-12)
	d.branchInput.SetWidth(w)
	d.baseInput.SetWidth(w)
}

func (d *newDialog) filteredSuggestions() []core.Branch {
	if len(d.branches) == 0 {
		return nil
	}
	var query string
	if d.focus == newFocusBase {
		query = strings.ToLower(strings.TrimSpace(d.baseInput.Value()))
	} else {
		query = strings.ToLower(strings.TrimSpace(d.branchInput.Value()))
	}

	matched := make([]core.Branch, 0, len(d.branches))
	for _, b := range d.branches {
		if query == "" {
			matched = append(matched, b)
			continue
		}
		if strings.Contains(strings.ToLower(b.Name), query) || strings.Contains(strings.ToLower(b.Ref()), query) {
			matched = append(matched, b)
		}
	}
	return matched
}

func (d *newDialog) clampSuggestionIdx(count int) {
	if count == 0 {
		d.suggestionIdx = 0
		return
	}
	if d.suggestionIdx < 0 {
		d.suggestionIdx = 0
	}
	if d.suggestionIdx >= count {
		d.suggestionIdx = count - 1
	}
}

func (d *newDialog) remoteCountForBranch(name string) int {
	n := 0
	for _, b := range d.branches {
		if b.Remote != "" && b.Name == name {
			n++
		}
	}
	return n
}

func (d *newDialog) acceptSuggestion() {
	matches := d.filteredSuggestions()
	if len(matches) == 0 {
		return
	}
	d.clampSuggestionIdx(len(matches))
	chosen := matches[d.suggestionIdx]

	if d.focus == newFocusBase {
		d.baseInput.SetValue(chosen.Ref())
		d.baseInput.CursorEnd()
		d.baseTouched = true
	} else {
		d.branchInput.SetValue(chosen.Name)
		d.branchInput.CursorEnd()
		// When a remote-only branch exists on multiple remotes, disambiguate via Base.
		if chosen.Remote != "" && d.remoteCountForBranch(chosen.Name) > 1 && !d.baseTouched {
			d.baseInput.SetValue(chosen.Ref())
			d.baseInput.CursorEnd()
			d.baseTouched = true
		}
	}
	d.suggestionIdx = 0
}

func (d *newDialog) effectiveBase() string {
	val := strings.TrimSpace(d.baseInput.Value())
	if val == "" || val == d.defaultBase {
		return ""
	}
	return val
}

func (m Model) handleNewBranchesLoaded(msg newBranchesLoadedMsg) (tea.Model, tea.Cmd) {
	if m.mode != modeNew || m.newDlg == nil || msg.gen != m.newDlg.gen {
		return m, nil
	}
	m.newDlg.branchesLoaded = true
	if msg.err == nil {
		m.newDlg.branches = msg.branches
		m.newDlg.clampSuggestionIdx(len(m.newDlg.filteredSuggestions()))
	}
	return m, nil
}

func (m Model) handleNewBaseResolved(msg newBaseResolvedMsg) (tea.Model, tea.Cmd) {
	if m.mode != modeNew || m.newDlg == nil || msg.gen != m.newDlg.gen {
		return m, nil
	}
	m.newDlg.baseLoaded = true
	if msg.err != nil {
		m.newDlg.baseErr = msg.err
		return m, nil
	}
	m.newDlg.defaultBase = msg.base
	if !m.newDlg.baseTouched && m.newDlg.baseInput.Value() == "" {
		m.newDlg.baseInput.SetValue(msg.base)
		m.newDlg.baseInput.CursorEnd()
	}
	return m, nil
}

func (m Model) handleWorktreeCreated(msg worktreeCreatedMsg) (tea.Model, tea.Cmd) {
	if m.mode != modeNew || m.newDlg == nil || msg.gen != m.newDlg.gen {
		return m, nil
	}
	m.newDlg.submitting = false
	if msg.err != nil {
		m.newDlg.err = msg.err
		var checkedOut *core.BranchCheckedOutError
		if errors.As(msg.err, &checkedOut) {
			m.newDlg.checkedOutPath = checkedOut.WorktreePath
		} else {
			m.newDlg.checkedOutPath = ""
		}
		return m, nil
	}

	m.mode = modeList
	m.newDlg = nil
	m.pendingSelectPath = msg.path
	m.setNotice(fmt.Sprintf("Created worktree for %s", msg.branch), false)
	return m, m.startRefresh()
}

func (m Model) updateNewNonKey(msg tea.Msg) (tea.Model, tea.Cmd) {
	d := m.newDlg
	var cmd tea.Cmd
	if d.focus == newFocusBase {
		d.baseInput, cmd = d.baseInput.Update(msg)
	} else {
		d.branchInput, cmd = d.branchInput.Update(msg)
	}
	return m, cmd
}

func (m Model) updateNewKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := m.newDlg
	if d == nil {
		m.mode = modeList
		return m, nil
	}

	key := msg.String()
	if key == "esc" {
		m.actionGen++
		m.newDlg = nil
		m.mode = modeList
		return m, nil
	}

	if d.submitting {
		return m, nil
	}

	if d.checkedOutPath != "" {
		switch key {
		case "g", "enter":
			return m.quit(d.checkedOutPath)
		}
		d.checkedOutPath = ""
		d.err = nil
	}

	switch key {
	case "ctrl+b":
		d.err = nil
		d.suggestionIdx = 0
		if d.focus == newFocusBranch {
			d.focus = newFocusBase
			d.branchInput.Blur()
			cmd := d.baseInput.Focus()
			return m, cmd
		}
		d.focus = newFocusBranch
		d.baseInput.Blur()
		cmd := d.branchInput.Focus()
		return m, cmd

	case "up":
		matches := d.filteredSuggestions()
		if len(matches) > 0 {
			d.suggestionIdx--
			d.clampSuggestionIdx(len(matches))
		}
		return m, nil

	case "down":
		matches := d.filteredSuggestions()
		if len(matches) > 0 {
			d.suggestionIdx++
			d.clampSuggestionIdx(len(matches))
		}
		return m, nil

	case "tab":
		d.err = nil
		d.acceptSuggestion()
		return m, nil

	case "enter":
		if d.focus == newFocusBase {
			d.focus = newFocusBranch
			d.baseInput.Blur()
			d.suggestionIdx = 0
			cmd := d.branchInput.Focus()
			return m, cmd
		}
		branch := strings.TrimSpace(d.branchInput.Value())
		if branch == "" {
			d.err = errors.New("branch name is required")
			return m, nil
		}
		d.err = nil
		d.checkedOutPath = ""
		d.submitting = true
		opts := core.CreateOptions{
			Branch: branch,
			Base:   d.effectiveBase(),
		}
		return m, createWorktreeCmd(m.ctx, m.source, d.gen, opts)
	}

	d.err = nil
	var cmd tea.Cmd
	if d.focus == newFocusBase {
		prev := d.baseInput.Value()
		d.baseInput, cmd = d.baseInput.Update(msg)
		if d.baseInput.Value() != prev {
			d.baseTouched = true
			d.suggestionIdx = 0
		}
	} else {
		prev := d.branchInput.Value()
		d.branchInput, cmd = d.branchInput.Update(msg)
		if d.branchInput.Value() != prev {
			d.suggestionIdx = 0
		}
	}
	return m, cmd
}

func loadBranchesCmd(ctx context.Context, source DataSource, gen uint64) tea.Cmd {
	return func() tea.Msg {
		branches, err := source.ListBranches(ctx)
		return newBranchesLoadedMsg{
			gen:      gen,
			branches: branches,
			err:      err,
		}
	}
}

func resolveBaseBranchCmd(ctx context.Context, source DataSource, gen uint64) tea.Cmd {
	return func() tea.Msg {
		base, err := source.ResolveBaseBranch(ctx, "")
		return newBaseResolvedMsg{
			gen:  gen,
			base: base,
			err:  err,
		}
	}
}

func createWorktreeCmd(ctx context.Context, source DataSource, gen uint64, opts core.CreateOptions) tea.Cmd {
	return func() tea.Msg {
		path, err := source.CreateWorktree(ctx, opts)
		return worktreeCreatedMsg{
			gen:    gen,
			branch: opts.Branch,
			path:   path,
			err:    err,
		}
	}
}

type removeDialog struct {
	gen          uint64
	worktree     core.Worktree
	force        bool
	loading      bool
	info         core.RemoveInfo
	deleteBranch bool
	submitting   bool
}

type removeInspectedMsg struct {
	gen   uint64
	force bool
	info  core.RemoveInfo
	err   error
}

type worktreeRemovedMsg struct {
	gen    uint64
	result core.RemoveResult
	err    error
}

func (m Model) openRemoveDialog(force bool) (tea.Model, tea.Cmd) {
	row, ok := m.selectedRow()
	if !ok {
		return m, nil
	}
	m.clearNotice()

	wt := row.status.Worktree
	if wt.Main {
		m.setNotice("cannot remove the main worktree", true)
		return m, nil
	}
	if wt.Locked {
		m.setNotice(formatLockedRefusal(wt.LockedReason), true)
		return m, nil
	}
	if wt.Stale {
		m.setNotice("worktree is stale — press p to prune", true)
		return m, nil
	}

	m.actionGen++
	gen := m.actionGen
	m.removeDlg = &removeDialog{
		gen:      gen,
		worktree: wt,
		force:    force,
		loading:  true,
	}
	m.mode = modeRemove
	return m, inspectRemoveCmd(m.ctx, m.source, wt, force, gen)
}

func (m Model) handleRemoveInspected(msg removeInspectedMsg) (tea.Model, tea.Cmd) {
	if m.mode != modeRemove || m.removeDlg == nil || msg.gen != m.removeDlg.gen {
		return m, nil
	}
	if msg.err != nil {
		m.mode = modeList
		m.removeDlg = nil
		m.setNotice(fmt.Sprintf("inspect worktree failed: %v", msg.err), true)
		return m, nil
	}

	wt := msg.info.Worktree
	if wt.Main {
		m.mode = modeList
		m.removeDlg = nil
		m.setNotice("cannot remove the main worktree", true)
		return m, nil
	}
	if wt.Locked {
		m.mode = modeList
		m.removeDlg = nil
		m.setNotice(formatLockedRefusal(wt.LockedReason), true)
		return m, nil
	}
	if wt.Stale {
		m.mode = modeList
		m.removeDlg = nil
		m.setNotice("worktree is stale — press p to prune", true)
		return m, nil
	}

	if !m.removeDlg.force && msg.info.Dirty() {
		m.mode = modeList
		m.removeDlg = nil
		counts := formatDirtySummary(msg.info.Staged, msg.info.Unstaged, msg.info.Untracked)
		m.setNotice(fmt.Sprintf("worktree has uncommitted or untracked changes (%s) — use D to force remove", counts), true)
		return m, nil
	}

	m.removeDlg.loading = false
	m.removeDlg.info = msg.info
	return m, nil
}

func (m Model) updateRemoveKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := m.removeDlg
	if d == nil {
		m.mode = modeList
		return m, nil
	}

	switch msg.String() {
	case "esc", "n":
		m.actionGen++
		m.removeDlg = nil
		m.mode = modeList
		return m, nil
	}

	if d.loading || d.submitting {
		return m, nil
	}

	switch msg.String() {
	case "b", "space":
		if d.canDeleteBranch() {
			d.deleteBranch = !d.deleteBranch
		}
		return m, nil
	case "y", "enter":
		d.submitting = true
		opts := core.RemoveOptions{
			Target:       d.info.Worktree.Path,
			Force:        d.force,
			DeleteBranch: d.deleteBranch && d.canDeleteBranch(),
		}
		return m, removeWorktreeCmd(m.ctx, m.source, d.gen, opts)
	}
	return m, nil
}

func (d *removeDialog) canDeleteBranch() bool {
	return !d.info.Worktree.Detached && !d.info.Worktree.Bare && d.info.Worktree.Branch != ""
}

func (m Model) handleWorktreeRemoved(msg worktreeRemovedMsg) (tea.Model, tea.Cmd) {
	if m.mode != modeRemove || m.removeDlg == nil || msg.gen != m.removeDlg.gen {
		return m, nil
	}

	m.mode = modeList
	m.removeDlg = nil

	if msg.err != nil {
		var branchErr *core.BranchDeleteError
		var lockErr *core.WorktreeLockedError
		var dirtyErr *core.WorktreeDirtyError
		switch {
		case errors.As(msg.err, &branchErr):
			m.setNotice(branchErr.Error(), true)
		case errors.As(msg.err, &lockErr):
			m.setNotice(formatLockedRefusal(lockErr.Reason), true)
		case errors.As(msg.err, &dirtyErr):
			m.setNotice(fmt.Sprintf("%v — use D to force remove", dirtyErr), true)
		default:
			m.setNotice(msg.err.Error(), true)
		}
		return m, m.startRefresh()
	}

	label := formatBranch(msg.result.Worktree)
	if msg.result.BranchDeleted {
		m.setNotice(fmt.Sprintf("Removed worktree %s and deleted branch", label), false)
	} else {
		m.setNotice(fmt.Sprintf("Removed worktree %s", label), false)
	}
	return m, m.startRefresh()
}

func formatLockedRefusal(reason string) string {
	if strings.TrimSpace(reason) != "" {
		return fmt.Sprintf("locked, unlock first (%s)", strings.TrimSpace(reason))
	}
	return "locked, unlock first"
}

func formatDirtySummary(staged, unstaged, untracked int) string {
	var parts []string
	if staged > 0 {
		parts = append(parts, fmt.Sprintf("+%d", staged))
	}
	if unstaged > 0 {
		parts = append(parts, fmt.Sprintf("~%d", unstaged))
	}
	if untracked > 0 {
		parts = append(parts, fmt.Sprintf("?%d", untracked))
	}
	if len(parts) == 0 {
		return "clean"
	}
	return strings.Join(parts, " ")
}

func inspectRemoveCmd(ctx context.Context, source DataSource, wt core.Worktree, force bool, gen uint64) tea.Cmd {
	return func() tea.Msg {
		info, err := source.InspectRemove(ctx, wt)
		return removeInspectedMsg{
			gen:   gen,
			force: force,
			info:  info,
			err:   err,
		}
	}
}

func removeWorktreeCmd(ctx context.Context, source DataSource, gen uint64, opts core.RemoveOptions) tea.Cmd {
	return func() tea.Msg {
		res, err := source.RemoveWorktree(ctx, opts)
		return worktreeRemovedMsg{
			gen:    gen,
			result: res,
			err:    err,
		}
	}
}

type pruneDialog struct {
	gen        uint64
	loading    bool
	stale      []core.Worktree
	submitting bool
}

type staleWorktreesLoadedMsg struct {
	gen   uint64
	stale []core.Worktree
	err   error
}

type worktreesPrunedMsg struct {
	gen    uint64
	pruned []core.Worktree
	err    error
}

func (m Model) openPruneDialog() (tea.Model, tea.Cmd) {
	m.clearNotice()
	m.actionGen++
	gen := m.actionGen
	m.pruneDlg = &pruneDialog{
		gen:     gen,
		loading: true,
	}
	m.mode = modePrune
	return m, loadStaleWorktreesCmd(m.ctx, m.source, gen)
}

func (m Model) handleStaleWorktreesLoaded(msg staleWorktreesLoadedMsg) (tea.Model, tea.Cmd) {
	if m.mode != modePrune || m.pruneDlg == nil || msg.gen != m.pruneDlg.gen {
		return m, nil
	}
	if msg.err != nil {
		m.mode = modeList
		m.pruneDlg = nil
		m.setNotice(fmt.Sprintf("check stale worktrees failed: %v", msg.err), true)
		return m, nil
	}
	if len(msg.stale) == 0 {
		m.mode = modeList
		m.pruneDlg = nil
		m.setNotice("no stale worktrees to prune", false)
		return m, nil
	}

	m.pruneDlg.loading = false
	m.pruneDlg.stale = msg.stale
	return m, nil
}

func (m Model) updatePruneKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := m.pruneDlg
	if d == nil {
		m.mode = modeList
		return m, nil
	}

	switch msg.String() {
	case "esc", "n":
		m.actionGen++
		m.pruneDlg = nil
		m.mode = modeList
		return m, nil
	}

	if d.loading || d.submitting {
		return m, nil
	}

	switch msg.String() {
	case "y", "enter":
		d.submitting = true
		return m, pruneWorktreesCmd(m.ctx, m.source, d.gen)
	}
	return m, nil
}

func (m Model) handleWorktreesPruned(msg worktreesPrunedMsg) (tea.Model, tea.Cmd) {
	if m.mode != modePrune || m.pruneDlg == nil || msg.gen != m.pruneDlg.gen {
		return m, nil
	}

	m.mode = modeList
	m.pruneDlg = nil
	if msg.err != nil {
		m.setNotice(fmt.Sprintf("prune failed: %v", msg.err), true)
		return m, m.startRefresh()
	}

	if len(msg.pruned) == 1 {
		m.setNotice("Pruned 1 stale worktree", false)
	} else {
		m.setNotice(fmt.Sprintf("Pruned %d stale worktrees", len(msg.pruned)), false)
	}
	return m, m.startRefresh()
}

func loadStaleWorktreesCmd(ctx context.Context, source DataSource, gen uint64) tea.Cmd {
	return func() tea.Msg {
		stale, err := source.StaleWorktrees(ctx)
		return staleWorktreesLoadedMsg{
			gen:   gen,
			stale: stale,
			err:   err,
		}
	}
}

func pruneWorktreesCmd(ctx context.Context, source DataSource, gen uint64) tea.Cmd {
	return func() tea.Msg {
		pruned, err := source.PruneWorktrees(ctx, false)
		return worktreesPrunedMsg{
			gen:    gen,
			pruned: pruned,
			err:    err,
		}
	}
}
