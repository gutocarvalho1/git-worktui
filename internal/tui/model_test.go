package tui_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/tui"
)

func keyRune(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }
func keyCode(c rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: c} }
func keyCtrl(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl} }

type stubSource struct {
	listFn         func(ctx context.Context) ([]core.Worktree, error)
	streamFn       func(ctx context.Context, wts []core.Worktree) <-chan core.WorktreeStatus
	listBranchesFn func(ctx context.Context) ([]core.Branch, error)
	resolveBaseFn  func(ctx context.Context, explicitBase string) (string, error)
	createFn       func(ctx context.Context, opts core.CreateOptions) (string, error)
	inspectRmFn    func(ctx context.Context, wt core.Worktree) (core.RemoveInfo, error)
	removeFn       func(ctx context.Context, opts core.RemoveOptions) (core.RemoveResult, error)
	staleFn        func(ctx context.Context) ([]core.Worktree, error)
	pruneFn        func(ctx context.Context, dryRun bool) ([]core.Worktree, error)
	editorFn       func(ctx context.Context) (core.Command, error)
	shellFn        func() string
}

func (s *stubSource) ListWorktrees(ctx context.Context) ([]core.Worktree, error) {
	if s.listFn != nil {
		return s.listFn(ctx)
	}
	return nil, nil
}

func (s *stubSource) StreamWorktreeStatuses(ctx context.Context, wts []core.Worktree) <-chan core.WorktreeStatus {
	if s.streamFn != nil {
		return s.streamFn(ctx, wts)
	}
	ch := make(chan core.WorktreeStatus)
	close(ch)
	return ch
}

func (s *stubSource) ListBranches(ctx context.Context) ([]core.Branch, error) {
	if s.listBranchesFn != nil {
		return s.listBranchesFn(ctx)
	}
	return nil, nil
}

func (s *stubSource) ResolveBaseBranch(ctx context.Context, explicitBase string) (string, error) {
	if s.resolveBaseFn != nil {
		return s.resolveBaseFn(ctx, explicitBase)
	}
	if explicitBase != "" {
		return explicitBase, nil
	}
	return "main", nil
}

func (s *stubSource) CreateWorktree(ctx context.Context, opts core.CreateOptions) (string, error) {
	if s.createFn != nil {
		return s.createFn(ctx, opts)
	}
	return "", nil
}

func (s *stubSource) InspectRemove(ctx context.Context, wt core.Worktree) (core.RemoveInfo, error) {
	if s.inspectRmFn != nil {
		return s.inspectRmFn(ctx, wt)
	}
	return core.RemoveInfo{Worktree: wt}, nil
}

func (s *stubSource) RemoveWorktree(ctx context.Context, opts core.RemoveOptions) (core.RemoveResult, error) {
	if s.removeFn != nil {
		return s.removeFn(ctx, opts)
	}
	return core.RemoveResult{WorktreeRemoved: true}, nil
}

func (s *stubSource) StaleWorktrees(ctx context.Context) ([]core.Worktree, error) {
	if s.staleFn != nil {
		return s.staleFn(ctx)
	}
	return nil, nil
}

func (s *stubSource) PruneWorktrees(ctx context.Context, dryRun bool) ([]core.Worktree, error) {
	if s.pruneFn != nil {
		return s.pruneFn(ctx, dryRun)
	}
	return nil, nil
}

func (s *stubSource) ResolveEditor(ctx context.Context) (core.Command, error) {
	if s.editorFn != nil {
		return s.editorFn(ctx)
	}
	return core.Command{}, core.ErrNoEditor
}

func (s *stubSource) ResolveShell() string {
	if s.shellFn != nil {
		return s.shellFn()
	}
	return "/bin/sh"
}

func sampleWorktrees() []core.Worktree {
	return []core.Worktree{
		{Path: "/repos/app", Branch: "main", Main: true},
		{Path: "/repos/app.worktrees/feat-auth", Branch: "feat/auth"},
		{Path: "/repos/app.worktrees/fix-bug", Branch: "fix/bug", Locked: true},
	}
}

func staticSource(wts []core.Worktree, statuses ...core.WorktreeStatus) *stubSource {
	byPath := make(map[string]core.WorktreeStatus, len(statuses))
	for _, st := range statuses {
		byPath[st.Path] = st
	}
	return &stubSource{
		listFn: func(context.Context) ([]core.Worktree, error) {
			return wts, nil
		},
		streamFn: func(_ context.Context, items []core.Worktree) <-chan core.WorktreeStatus {
			ch := make(chan core.WorktreeStatus, len(items))
			for _, wt := range items {
				if st, ok := byPath[wt.Path]; ok {
					ch <- st
				} else {
					ch <- core.WorktreeStatus{Worktree: wt}
				}
			}
			close(ch)
			return ch
		},
	}
}

func isQuitCmd(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	msg := cmd()
	switch m := msg.(type) {
	case tea.QuitMsg:
		return true
	case tea.BatchMsg:
		for _, c := range m {
			if isQuitCmd(c) {
				return true
			}
		}
	}
	return false
}

// updateModel sends msg into m and returns the updated tui.Model and resulting tea.Cmd.
func updateModel(t *testing.T, m tui.Model, msg tea.Msg) (tui.Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	model, ok := next.(tui.Model)
	if !ok {
		t.Fatalf("Update returned %T, want tui.Model", next)
	}
	return model, cmd
}

// loadInitial runs the initial load command (skipping the periodic tick timer)
// and drains the status stream to completion.
func loadInitial(t *testing.T, m tui.Model) tui.Model {
	t.Helper()
	cmd := m.Init()
	if cmd == nil {
		return m
	}
	msg := cmd()
	var loadCmds []tea.Cmd
	if batch, ok := msg.(tea.BatchMsg); ok {
		// First command in Init batch is the worktree loader; remaining commands may include tick timers.
		if len(batch) > 0 && batch[0] != nil {
			loadCmds = append(loadCmds, batch[0])
		}
	} else if msg != nil {
		m, cmd = updateModel(t, m, msg)
		if cmd != nil {
			loadCmds = append(loadCmds, cmd)
		}
	}

	for len(loadCmds) > 0 {
		c := loadCmds[0]
		loadCmds = loadCmds[1:]
		if c == nil {
			continue
		}
		res := c()
		if res == nil {
			continue
		}
		var nextCmd tea.Cmd
		m, nextCmd = updateModel(t, m, res)
		if nextCmd != nil {
			loadCmds = append(loadCmds, nextCmd)
		}
	}
	return m
}

func TestModel_NavigationAndGoTo(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	wts := sampleWorktrees()
	m := tui.NewModel(context.Background(), staticSource(wts), tui.WithNow(func() time.Time { return now }), tui.WithNoColor(true))
	m = loadInitial(t, m)

	v := m.View()
	if !v.AltScreen {
		t.Error("expected AltScreen = true on View")
	}

	// Starts on first row ("main") and clamps moving up.
	m, _ = updateModel(t, m, keyRune('k'))
	m, _ = updateModel(t, m, keyCode(tea.KeyUp))
	if !strings.Contains(m.View().Content, "> main") {
		t.Errorf("expected cursor on main after clamping up, got:\n%s", m.View().Content)
	}

	// Move down with j and down arrow, then clamp past end.
	m, _ = updateModel(t, m, keyRune('j'))
	if !strings.Contains(m.View().Content, "> feat/auth") {
		t.Errorf("expected cursor on feat/auth after j, got:\n%s", m.View().Content)
	}

	m, _ = updateModel(t, m, keyCode(tea.KeyDown))
	m, _ = updateModel(t, m, keyRune('j')) // clamped at last item
	if !strings.Contains(m.View().Content, "> fix/bug") {
		t.Errorf("expected cursor clamped on fix/bug, got:\n%s", m.View().Content)
	}

	// Move back up to second item; Home/End are not bound and must not move selection.
	m, _ = updateModel(t, m, keyCode(tea.KeyUp))
	m, _ = updateModel(t, m, keyCode(tea.KeyHome))
	m, _ = updateModel(t, m, keyCode(tea.KeyEnd))
	if !strings.Contains(m.View().Content, "> feat/auth") {
		t.Errorf("expected Home/End to be no-ops keeping cursor on feat/auth, got:\n%s", m.View().Content)
	}

	// Press enter -> go to.
	m, cmd := updateModel(t, m, keyCode(tea.KeyEnter))
	if !isQuitCmd(cmd) {
		t.Fatal("expected enter to return tea.Quit")
	}
	if got, want := m.SelectedPath(), "/repos/app.worktrees/feat-auth"; got != want {
		t.Errorf("SelectedPath() = %q, want %q", got, want)
	}
}

func TestModel_EnterOnEmptyListIsNoOp(t *testing.T) {
	m := tui.NewModel(context.Background(), staticSource(nil), tui.WithNoColor(true))
	m = loadInitial(t, m)

	m, cmd := updateModel(t, m, keyCode(tea.KeyEnter))
	if isQuitCmd(cmd) {
		t.Fatal("expected enter on empty list not to quit")
	}
	if got := m.SelectedPath(); got != "" {
		t.Errorf("SelectedPath() = %q, want empty", got)
	}
}

func TestModel_QuitKeysDoNotSelectPath(t *testing.T) {
	quitKeys := []struct {
		name string
		msg  tea.KeyPressMsg
	}{
		{name: "q", msg: keyRune('q')},
		{name: "esc", msg: keyCode(tea.KeyEsc)},
		{name: "ctrl+c", msg: keyCtrl('c')},
	}

	for _, tc := range quitKeys {
		t.Run(tc.name, func(t *testing.T) {
			m := tui.NewModel(context.Background(), staticSource(sampleWorktrees()), tui.WithNoColor(true))
			m = loadInitial(t, m)

			m, cmd := updateModel(t, m, tc.msg)
			if !isQuitCmd(cmd) {
				t.Fatalf("key %s did not return tea.Quit", tc.name)
			}
			if got := m.SelectedPath(); got != "" {
				t.Errorf("SelectedPath() after %s = %q, want empty", tc.name, got)
			}
		})
	}
}

func TestModel_AsyncStatusArrivesOneByOne(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	wts := []core.Worktree{
		{Path: "/repos/app", Branch: "main", Main: true},
		{Path: "/repos/app.worktrees/feat-auth", Branch: "feat/auth"},
		{Path: "/repos/app.worktrees/feat-stale", Branch: "feat/stale", Stale: true},
	}

	streamCh := make(chan core.WorktreeStatus, 3)
	src := &stubSource{
		listFn: func(context.Context) ([]core.Worktree, error) {
			return wts, nil
		},
		streamFn: func(context.Context, []core.Worktree) <-chan core.WorktreeStatus {
			return streamCh
		},
	}

	m := tui.NewModel(context.Background(), src, tui.WithNow(func() time.Time { return now }), tui.WithNoColor(true))
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 20})

	// Run ONLY the ListWorktrees cmd from Init.
	initBatch := m.Init()().(tea.BatchMsg)
	listMsg := initBatch[0]()
	m, nextCmd := updateModel(t, m, listMsg)
	if nextCmd == nil {
		t.Fatal("expected stream listener cmd after worktrees load")
	}

	// Immediately after ListWorktrees, rows must already be rendered before any status arrives.
	view0 := m.View().Content
	for _, want := range []string{"main", "feat/auth", "feat/stale", "stale", "…"} {
		if !strings.Contains(view0, want) {
			t.Errorf("initial view before status arrival missing %q:\n%s", want, view0)
		}
	}

	// Deliver first status (feat/auth) and process ONLY that one message.
	streamCh <- core.WorktreeStatus{
		Worktree:    wts[1],
		Staged:      2,
		Unstaged:    1,
		Untracked:   3,
		HasUpstream: true,
		Ahead:       1,
		Behind:      2,
		LastCommit:  &core.Commit{Subject: "Add login", Time: now.Add(-72 * time.Hour)},
	}
	m, nextCmd = updateModel(t, m, nextCmd())
	view1 := m.View().Content
	for _, want := range []string{"+2 ~1 ?3", "↑1 ↓2", "3d ago Add login"} {
		if !strings.Contains(view1, want) {
			t.Errorf("view after 1st status missing %q:\n%s", want, view1)
		}
	}
	// Main row has not arrived yet, so it should not yet claim "clean" or "Initial commit".
	if strings.Contains(view1, "Initial commit") {
		t.Errorf("view should not show main commit before main status arrives:\n%s", view1)
	}

	// Deliver second status (main) and third (stale), then close stream.
	streamCh <- core.WorktreeStatus{
		Worktree:    wts[0],
		HasUpstream: true,
		LastCommit:  &core.Commit{Subject: "Initial commit", Time: now.Add(-2 * time.Hour)},
	}
	m, nextCmd = updateModel(t, m, nextCmd())

	streamCh <- core.WorktreeStatus{Worktree: wts[2]}
	close(streamCh)
	m, nextCmd = updateModel(t, m, nextCmd())
	// Drain stream-done message.
	m, nextCmd = updateModel(t, m, nextCmd())
	if nextCmd != nil {
		t.Errorf("expected nil cmd after status stream closes, got non-nil")
	}

	view2 := m.View().Content
	for _, want := range []string{"clean", "up to date", "2h ago Initial commit", "+2 ~1 ?3", "↑1 ↓2", "3d ago Add login", "stale"} {
		if !strings.Contains(view2, want) {
			t.Errorf("final view missing %q:\n%s", want, view2)
		}
	}
}

func TestModel_ManualRefreshAndGenerationGuard(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	wts1 := []core.Worktree{
		{Path: "/repos/app", Branch: "main", Main: true},
		{Path: "/repos/app.worktrees/feat-auth", Branch: "feat/auth"},
	}
	wts2 := []core.Worktree{
		{Path: "/repos/app", Branch: "main", Main: true},
		{Path: "/repos/app.worktrees/feat-new", Branch: "feat/new"},
		{Path: "/repos/app.worktrees/feat-auth", Branch: "feat/auth"},
	}

	var listCalls int
	gen1Canceled := make(chan struct{})
	gen1Ch := make(chan core.WorktreeStatus, 2)
	gen2Ch := make(chan core.WorktreeStatus, 3)

	src := &stubSource{
		listFn: func(context.Context) ([]core.Worktree, error) {
			listCalls++
			if listCalls == 1 {
				return wts1, nil
			}
			return wts2, nil
		},
		streamFn: func(ctx context.Context, _ []core.Worktree) <-chan core.WorktreeStatus {
			if listCalls == 1 {
				go func() {
					<-ctx.Done()
					close(gen1Canceled)
				}()
				return gen1Ch
			}
			return gen2Ch
		},
	}

	m := tui.NewModel(context.Background(), src, tui.WithNow(func() time.Time { return now }), tui.WithNoColor(true))
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 20})

	// Complete gen 1 ListWorktrees and get its pending status cmd (without delivering it yet).
	initBatch := m.Init()().(tea.BatchMsg)
	staleListMsg := initBatch[0]()
	m, gen1StatusCmd := updateModel(t, m, staleListMsg)

	// Select feat/auth before triggering manual refresh.
	m, _ = updateModel(t, m, keyRune('j'))
	if !strings.Contains(m.View().Content, "> feat/auth") {
		t.Fatalf("expected cursor on feat/auth before refresh:\n%s", m.View().Content)
	}

	// Capture a stale status msg from gen 1 before pressing r.
	gen1Ch <- core.WorktreeStatus{Worktree: wts1[1], Staged: 9}
	staleStatusMsg := gen1StatusCmd()

	// Press 'r' to trigger manual refresh (gen 2).
	m, refreshCmd := updateModel(t, m, keyRune('r'))
	if refreshCmd == nil {
		t.Fatal("expected 'r' to return refresh cmd")
	}

	// Confirm gen 1 context cancellation propagated.
	select {
	case <-gen1Canceled:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("expected manual refresh to cancel previous stream context")
	}

	// Deliver stale gen 1 list message after r bumped generation -> must be ignored!
	m, staleListCmd := updateModel(t, m, staleListMsg)
	if staleListCmd != nil {
		t.Error("expected stale worktreesLoadedMsg to be ignored")
	}

	// Execute gen 2 list & status stream.
	m, gen2StatusCmd := updateModel(t, m, refreshCmd())
	if listCalls != 2 {
		t.Fatalf("listCalls = %d, want 2", listCalls)
	}
	// Cursor must follow feat/auth even though feat/new was inserted above it.
	if !strings.Contains(m.View().Content, "> feat/auth") {
		t.Errorf("expected cursor to remain on feat/auth after refresh:\n%s", m.View().Content)
	}

	gen2Ch <- core.WorktreeStatus{Worktree: wts2[0]}
	gen2Ch <- core.WorktreeStatus{Worktree: wts2[1]}
	gen2Ch <- core.WorktreeStatus{Worktree: wts2[2], Staged: 1}
	close(gen2Ch)
	for gen2StatusCmd != nil {
		m, gen2StatusCmd = updateModel(t, m, gen2StatusCmd())
	}

	// Now deliver gen 1's stale status (+9) — generation guard must ignore it!
	m, ignoredCmd := updateModel(t, m, staleStatusMsg)
	if ignoredCmd != nil {
		t.Error("expected stale status message to return nil cmd")
	}
	view := m.View().Content
	if strings.Contains(view, "+9") {
		t.Errorf("stale gen 1 status (+9) overwrote gen 2 status:\n%s", view)
	}
	if !strings.Contains(view, "+1") {
		t.Errorf("expected gen 2 status (+1) to remain visible:\n%s", view)
	}
}

func TestModel_IdleTickRefreshesWhenIdleAndSkipsWhileRefreshing(t *testing.T) {
	if tui.DefaultRefreshInterval != 5*time.Second {
		t.Fatalf("DefaultRefreshInterval = %v, want 5s", tui.DefaultRefreshInterval)
	}

	var listCalls int
	wts := []core.Worktree{{Path: "/repos/app", Branch: "main", Main: true}}
	src := &stubSource{
		listFn: func(context.Context) ([]core.Worktree, error) {
			listCalls++
			return wts, nil
		},
		streamFn: func(_ context.Context, items []core.Worktree) <-chan core.WorktreeStatus {
			ch := make(chan core.WorktreeStatus, len(items))
			for _, wt := range items {
				ch <- core.WorktreeStatus{Worktree: wt, Staged: listCalls}
			}
			close(ch)
			return ch
		},
	}

	m := tui.NewModel(context.Background(), src, tui.WithRefreshInterval(5*time.Millisecond), tui.WithNoColor(true))
	initBatch := m.Init()().(tea.BatchMsg)
	if len(initBatch) < 2 {
		t.Fatalf("expected Init batch to include load + tick cmds, got %d", len(initBatch))
	}
	loadCmd, tickCmd := initBatch[0], initBatch[1]

	// Fire tick BEFORE initial load finishes (still refreshing): must NOT trigger a duplicate refresh.
	tickMsg := tickCmd()
	m, nextTickCmd := updateModel(t, m, tickMsg)
	if nextTickCmd == nil {
		t.Fatal("expected tick to re-arm timer while refreshing")
	}
	if listCalls != 0 {
		t.Fatalf("listCalls = %d while initial load not yet run, want 0", listCalls)
	}

	// Finish initial load (listCalls -> 1).
	for cmd := loadCmd; cmd != nil; {
		m, cmd = updateModel(t, m, cmd())
	}
	if listCalls != 1 {
		t.Fatalf("listCalls after initial load = %d, want 1", listCalls)
	}

	// Now model is idle; fire re-armed tick -> must trigger refresh AND re-arm tick!
	idleTickMsg := nextTickCmd()
	m, afterIdleCmd := updateModel(t, m, idleTickMsg)
	if afterIdleCmd == nil {
		t.Fatal("expected idle tick to return refresh + re-arm batch cmd")
	}
	batch, ok := afterIdleCmd().(tea.BatchMsg)
	if !ok || len(batch) < 2 {
		t.Fatalf("expected BatchMsg with refresh + tick re-arm, got %T (%v)", afterIdleCmd(), batch)
	}
	// Run the refresh command (first in batch) and drain its stream.
	for cmd := batch[0]; cmd != nil; {
		m, cmd = updateModel(t, m, cmd())
	}
	if listCalls != 2 {
		t.Fatalf("listCalls after idle tick refresh = %d, want 2", listCalls)
	}
	if !strings.Contains(m.View().Content, "+2") {
		t.Errorf("expected refreshed status (+2) in view:\n%s", m.View().Content)
	}
}

func typeString(t *testing.T, m tui.Model, s string) tui.Model {
	t.Helper()
	for _, r := range s {
		var cmd tea.Cmd
		m, cmd = updateModel(t, m, keyRune(r))
		if isQuitCmd(cmd) {
			t.Fatalf("typing %q unexpectedly triggered quit", string(r))
		}
	}
	return m
}

func TestModel_Filtering(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	wts := []core.Worktree{
		{Path: "/repos/app", Branch: "main", Main: true},
		{Path: "/repos/app.worktrees/feat-auth", Branch: "feat/auth"},
		{Path: "/repos/app.worktrees/hotfix-dir", Branch: "fix/query-bug"},
	}
	statuses := []core.WorktreeStatus{
		{Worktree: wts[0], LastCommit: &core.Commit{Subject: "Initial commit", Time: now.Add(-48 * time.Hour)}},
		{Worktree: wts[1], LastCommit: &core.Commit{Subject: "Wire OAuth callback", Time: now.Add(-2 * time.Hour)}},
		{Worktree: wts[2], LastCommit: &core.Commit{Subject: "Fix SQL timeout", Time: now.Add(-1 * time.Hour)}},
	}

	newLoaded := func() tui.Model {
		m := tui.NewModel(context.Background(), staticSource(wts, statuses...), tui.WithNow(func() time.Time { return now }), tui.WithNoColor(true))
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 20})
		return loadInitial(t, m)
	}

	t.Run("matches branch case-insensitively, clamps cursor, confirms with enter, then selects with enter", func(t *testing.T) {
		m := newLoaded()
		// Move cursor to index 2 (fix/query-bug) before filtering.
		m, _ = updateModel(t, m, keyRune('j'))
		m, _ = updateModel(t, m, keyRune('j'))

		// Enter filter mode and type "AUTH" (uppercase).
		m, _ = updateModel(t, m, keyRune('/'))
		m = typeString(t, m, "AUTH")

		view := m.View().Content
		if !strings.Contains(view, "feat/auth") {
			t.Errorf("expected feat/auth in filtered view:\n%s", view)
		}
		if strings.Contains(view, "fix/query-bug") || strings.Contains(view, "/repos/app ") {
			t.Errorf("expected non-matching worktrees to be hidden:\n%s", view)
		}

		// First enter confirms filter (does NOT quit).
		m, cmd := updateModel(t, m, keyCode(tea.KeyEnter))
		if isQuitCmd(cmd) {
			t.Fatal("first enter while typing filter should confirm filter, not quit")
		}
		if m.SelectedPath() != "" {
			t.Fatalf("SelectedPath() after confirming filter = %q, want empty", m.SelectedPath())
		}

		// Second enter selects the filtered worktree (cursor clamped to 0 -> feat/auth).
		m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
		if !isQuitCmd(cmd) {
			t.Fatal("second enter after confirming filter should select and quit")
		}
		if got, want := m.SelectedPath(), "/repos/app.worktrees/feat-auth"; got != want {
			t.Errorf("SelectedPath() = %q, want %q", got, want)
		}
	})

	t.Run("matches path and commit subject case-insensitively and allows typing q", func(t *testing.T) {
		m := newLoaded()
		m, _ = updateModel(t, m, keyRune('/'))
		// Typing 'q' in filter mode must type into filter, NOT quit.
		m = typeString(t, m, "query")
		if !strings.Contains(m.View().Content, "fix/query-bug") || strings.Contains(m.View().Content, "feat/auth") {
			t.Errorf("expected 'query' to filter to fix/query-bug:\n%s", m.View().Content)
		}

		// Esc cancels and clears filter without quitting.
		m, cmd := updateModel(t, m, keyCode(tea.KeyEsc))
		if isQuitCmd(cmd) {
			t.Fatal("esc in filter mode should cancel filter, not quit")
		}
		if !strings.Contains(m.View().Content, "feat/auth") || !strings.Contains(m.View().Content, "fix/query-bug") {
			t.Errorf("expected full list restored after esc:\n%s", m.View().Content)
		}

		// Match by path ("hotfix-dir").
		m, _ = updateModel(t, m, keyRune('/'))
		m = typeString(t, m, "HOTFIX-DIR")
		if !strings.Contains(m.View().Content, "fix/query-bug") || strings.Contains(m.View().Content, "feat/auth") {
			t.Errorf("expected path match for HOTFIX-DIR:\n%s", m.View().Content)
		}

		// Cancel and match by commit subject ("oauth").
		m, _ = updateModel(t, m, keyCode(tea.KeyEsc))
		m, _ = updateModel(t, m, keyRune('/'))
		m = typeString(t, m, "oauth")
		if !strings.Contains(m.View().Content, "feat/auth") || strings.Contains(m.View().Content, "fix/query-bug") {
			t.Errorf("expected commit subject match for oauth:\n%s", m.View().Content)
		}
	})

	t.Run("esc clears applied filter before quitting", func(t *testing.T) {
		m := newLoaded()
		m, _ = updateModel(t, m, keyRune('/'))
		m = typeString(t, m, "auth")
		m, _ = updateModel(t, m, keyCode(tea.KeyEnter)) // apply filter

		// First esc clears applied filter (does not quit).
		m, cmd := updateModel(t, m, keyCode(tea.KeyEsc))
		if isQuitCmd(cmd) {
			t.Fatal("esc with applied filter should clear filter first, not quit")
		}
		if !strings.Contains(m.View().Content, "fix/query-bug") {
			t.Errorf("expected full list after clearing applied filter:\n%s", m.View().Content)
		}

		// Second esc quits with no selection.
		m, cmd = updateModel(t, m, keyCode(tea.KeyEsc))
		if !isQuitCmd(cmd) {
			t.Fatal("second esc with no filter should quit")
		}
		if m.SelectedPath() != "" {
			t.Errorf("SelectedPath() = %q, want empty", m.SelectedPath())
		}
	})

	t.Run("empty filter match disables enter and ctrl+c always quits from filter mode", func(t *testing.T) {
		m := newLoaded()
		m, _ = updateModel(t, m, keyRune('/'))
		m = typeString(t, m, "zzz-no-match")
		m, _ = updateModel(t, m, keyCode(tea.KeyEnter)) // confirm empty filter

		// Enter on empty filtered list must be a no-op.
		m, cmd := updateModel(t, m, keyCode(tea.KeyEnter))
		if isQuitCmd(cmd) {
			t.Fatal("enter on empty filtered list should not quit")
		}
		if m.SelectedPath() != "" {
			t.Errorf("SelectedPath() = %q, want empty", m.SelectedPath())
		}

		// Re-enter filter mode and press ctrl+c -> must quit immediately.
		m, _ = updateModel(t, m, keyRune('/'))
		m, cmd = updateModel(t, m, keyCtrl('c'))
		if !isQuitCmd(cmd) {
			t.Fatal("ctrl+c in filter mode must quit immediately")
		}
		if m.SelectedPath() != "" {
			t.Errorf("SelectedPath() after ctrl+c = %q, want empty", m.SelectedPath())
		}
	})
}

func TestModel_HelpOverlay(t *testing.T) {
	m := tui.NewModel(context.Background(), staticSource(sampleWorktrees()), tui.WithNoColor(true))
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 20})
	m = loadInitial(t, m)

	// Open help with '?'.
	m, cmd := updateModel(t, m, keyRune('?'))
	if isQuitCmd(cmd) {
		t.Fatal("opening help should not quit")
	}
	helpView := m.View().Content
	for _, want := range []string{"Help", "j/k", "enter", "/", "r", "?", "q"} {
		if !strings.Contains(helpView, want) {
			t.Errorf("help view missing %q:\n%s", want, helpView)
		}
	}

	// Pressing enter while help is open must not go to a worktree.
	m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
	if isQuitCmd(cmd) || m.SelectedPath() != "" {
		t.Fatalf("enter in help overlay should be ignored (quit=%v path=%q)", isQuitCmd(cmd), m.SelectedPath())
	}

	// Pressing '?' again closes help without quitting.
	m, cmd = updateModel(t, m, keyRune('?'))
	if isQuitCmd(cmd) {
		t.Fatal("closing help with '?' should not quit")
	}
	if !strings.Contains(m.View().Content, "feat/auth") {
		t.Errorf("expected list view restored after closing help with '?':\n%s", m.View().Content)
	}

	// Open help and close with esc (should not quit).
	m, _ = updateModel(t, m, keyRune('?'))
	m, cmd = updateModel(t, m, keyCode(tea.KeyEsc))
	if isQuitCmd(cmd) {
		t.Fatal("closing help with esc should not quit")
	}
	if !strings.Contains(m.View().Content, "feat/auth") {
		t.Errorf("expected list view restored after closing help with esc:\n%s", m.View().Content)
	}

	// Open help and press 'q' -> quits without selecting.
	m, _ = updateModel(t, m, keyRune('?'))
	m, cmd = updateModel(t, m, keyRune('q'))
	if !isQuitCmd(cmd) {
		t.Fatal("q in help overlay should quit")
	}
	if m.SelectedPath() != "" {
		t.Errorf("SelectedPath() = %q, want empty", m.SelectedPath())
	}
}

func assertLinesFitWidth(t *testing.T, content string, maxWidth int) {
	t.Helper()
	for i, line := range strings.Split(content, "\n") {
		if w := lipgloss.Width(line); w > maxWidth {
			t.Errorf("line %d exceeds width %d (got %d): %q", i, maxWidth, w, line)
		}
	}
}

func TestModel_NarrowTerminalDropsColumnsInOrder(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	wts := []core.Worktree{
		{Path: "/repos/project", Branch: "main", Main: true},
		{Path: "/repos/project.worktrees/feat-auth", Branch: "feat/auth", Locked: true},
		{Path: "/repos/project.worktrees/feat-stale", Branch: "feat/stale", Stale: true},
	}
	statuses := []core.WorktreeStatus{
		{
			Worktree:    wts[0],
			HasUpstream: true,
			LastCommit:  &core.Commit{Subject: "Initial commit", Time: now.Add(-2 * time.Hour)},
		},
		{
			Worktree:    wts[1],
			Staged:      2,
			Unstaged:    1,
			Untracked:   3,
			HasUpstream: true,
			Ahead:       1,
			Behind:      2,
			LastCommit:  &core.Commit{Subject: "Implement OAuth login flow", Time: now.Add(-72 * time.Hour)},
		},
		{
			Worktree: wts[2],
		},
	}

	m := tui.NewModel(context.Background(), staticSource(wts, statuses...), tui.WithNow(func() time.Time { return now }), tui.WithNoColor(true))
	m = loadInitial(t, m)

	t.Run("wide terminal shows all columns including path and commit subject", func(t *testing.T) {
		mWide, _ := updateModel(t, m, tea.WindowSizeMsg{Width: 130, Height: 20})
		out := mWide.View().Content
		assertLinesFitWidth(t, out, 130)
		for _, want := range []string{
			"BRANCH", "PATH", "STATUS", "UPSTREAM", "FLAGS", "LAST COMMIT",
			"feat/auth", "/repos/project.worktrees/feat-auth", "+2 ~1 ?3", "↑1 ↓2", "locked", "stale", "main",
			"Implement OAuth login flow",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("wide view missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("medium terminal drops commit subject first while keeping commit age, path, and status markers", func(t *testing.T) {
		mMed, _ := updateModel(t, m, tea.WindowSizeMsg{Width: 74, Height: 20})
		out := mMed.View().Content
		assertLinesFitWidth(t, out, 74)
		for _, drop := range []string{"LAST COMMIT", "Implement OAuth", "Initial commit"} {
			if strings.Contains(out, drop) {
				t.Errorf("medium view should drop commit subject %q first:\n%s", drop, out)
			}
		}
		for _, want := range []string{
			"BRANCH", "PATH", "STATUS", "UPSTREAM", "FLAGS", "AGE",
			"feat/auth", "feat-auth", "+2 ~1 ?3", "↑1 ↓2", "locked", "stale", "main",
			"2h ago", "3d ago",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("medium view missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("narrow terminal drops path next while preserving commit age, branch, and status markers", func(t *testing.T) {
		mNarrow, _ := updateModel(t, m, tea.WindowSizeMsg{Width: 58, Height: 20})
		out := mNarrow.View().Content
		assertLinesFitWidth(t, out, 58)
		for _, drop := range []string{"LAST COMMIT", "Implement OAuth", "PATH", "/repos/project", "feat-auth"} {
			if strings.Contains(out, drop) {
				t.Errorf("narrow view should drop %q:\n%s", drop, out)
			}
		}
		for _, keep := range []string{
			"BRANCH", "STATUS", "UPSTREAM", "FLAGS", "AGE",
			"main", "feat/auth", "feat/stale", "+2 ~1 ?3", "↑1 ↓2", "locked", "stale",
			"2h ago", "3d ago",
		} {
			if !strings.Contains(out, keep) {
				t.Errorf("narrow view must preserve %q:\n%s", keep, out)
			}
		}
	})

	t.Run("compact terminal drops commit age next while preserving branch and all status markers", func(t *testing.T) {
		mCompact, _ := updateModel(t, m, tea.WindowSizeMsg{Width: 50, Height: 20})
		out := mCompact.View().Content
		assertLinesFitWidth(t, out, 50)
		for _, drop := range []string{"LAST COMMIT", "Implement OAuth", "PATH", "/repos/project", "AGE", "2h ago", "3d ago"} {
			if strings.Contains(out, drop) {
				t.Errorf("compact view should drop %q:\n%s", drop, out)
			}
		}
		for _, keep := range []string{
			"BRANCH", "STATUS", "UPSTREAM", "FLAGS",
			"main", "feat/auth", "feat/stale", "+2 ~1 ?3", "↑1 ↓2", "locked", "stale",
		} {
			if !strings.Contains(out, keep) {
				t.Errorf("compact view must preserve %q:\n%s", keep, out)
			}
		}
	})

	t.Run("ultra-narrow terminal never exceeds width and keeps status markers visible", func(t *testing.T) {
		mTiny, _ := updateModel(t, m, tea.WindowSizeMsg{Width: 34, Height: 20})
		out := mTiny.View().Content
		assertLinesFitWidth(t, out, 34)
		for _, keep := range []string{"+2 ~1 ?3", "↑1 ↓2", "locked", "stale"} {
			if !strings.Contains(out, keep) {
				t.Errorf("ultra-narrow view missing marker %q:\n%s", keep, out)
			}
		}
	})
}

func TestModel_BaseColumn(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	commit := &core.Commit{Subject: "Initial commit", Time: now.Add(-2 * time.Hour)}
	row := func(branch string, base core.BaseStatus) core.WorktreeStatus {
		return core.WorktreeStatus{
			Worktree:   core.Worktree{Path: "/repos/project.worktrees/" + branch, Branch: branch},
			Base:       base,
			LastCommit: commit,
		}
	}
	statuses := []core.WorktreeStatus{
		row("main", core.BaseStatus{}),
		row("landed-one", core.BaseStatus{Name: "main", Ahead: 1, Behind: 2, Landed: true}),
		row("empty-one", core.BaseStatus{Name: "main", Behind: 3, Empty: true}),
		row("open-one", core.BaseStatus{Name: "main", Ahead: 4, Behind: 5}),
	}
	statuses[1].UpstreamGone = true
	var wts []core.Worktree
	for _, ws := range statuses {
		wts = append(wts, ws.Worktree)
	}

	m := tui.NewModel(context.Background(), staticSource(wts, statuses...), tui.WithNow(func() time.Time { return now }), tui.WithNoColor(true))
	m = loadInitial(t, m)

	// From every column down to none of the path and last commit.
	for _, width := range []int{130, 76, 60, 44} {
		m, _ := updateModel(t, m, tea.WindowSizeMsg{Width: width, Height: 20})
		out := m.View().Content
		assertLinesFitWidth(t, out, width)
		for _, want := range []string{"BASE", "landed", "empty", "↑4 ↓5", "gone"} {
			if !strings.Contains(out, want) {
				t.Errorf("width %d: view missing %q:\n%s", width, want, out)
			}
		}
	}
}

func TestModel_NoColorPlainRenderingAndEnvNormalization(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	wts := []core.Worktree{
		{Path: "/repos/app", Branch: "main", Main: true},
		{Path: "/repos/app.worktrees/feat-auth", Branch: "feat/auth", Locked: true},
	}
	statuses := []core.WorktreeStatus{
		{Worktree: wts[0], HasUpstream: true, LastCommit: &core.Commit{Subject: "Initial commit", Time: now.Add(-time.Hour)}},
		{Worktree: wts[1], Staged: 1, Unstaged: 2, Untracked: 1, HasUpstream: true, Ahead: 2, LastCommit: &core.Commit{Subject: "Auth", Time: now.Add(-time.Minute)}},
	}

	// Plain rendering with NO_COLOR emits zero ANSI escape sequences.
	mPlain := tui.NewModel(context.Background(), staticSource(wts, statuses...), tui.WithNow(func() time.Time { return now }), tui.WithNoColor(true))
	mPlain, _ = updateModel(t, mPlain, tea.WindowSizeMsg{Width: 120, Height: 20})
	mPlain = loadInitial(t, mPlain)
	plainOut := mPlain.View().Content
	if strings.Contains(plainOut, "\x1b[") {
		t.Errorf("NO_COLOR view unexpectedly emitted ANSI escapes:\n%q", plainOut)
	}
	for _, want := range []string{"> main", "feat/auth", "+1 ~2 ?1", "↑2", "locked"} {
		if !strings.Contains(plainOut, want) {
			t.Errorf("NO_COLOR view missing plain text marker %q:\n%s", want, plainOut)
		}
	}

	// Color-enabled rendering emits ANSI styling while still fitting width.
	mColor := tui.NewModel(context.Background(), staticSource(wts, statuses...), tui.WithNow(func() time.Time { return now }), tui.WithNoColor(false))
	mColor, _ = updateModel(t, mColor, tea.WindowSizeMsg{Width: 120, Height: 20})
	mColor = loadInitial(t, mColor)
	colorOut := mColor.View().Content
	if !strings.Contains(colorOut, "\x1b[") {
		t.Errorf("color-enabled view expected ANSI escapes, got plain:\n%q", colorOut)
	}
	assertLinesFitWidth(t, colorOut, 120)

	// NormalizeNoColorEnv rewrites any non-empty NO_COLOR to NO_COLOR=1 and preserves empty NO_COLOR=.
	norm := tui.NormalizeNoColorEnv([]string{"PATH=/usr/bin", "NO_COLOR=yes", "TERM=xterm-256color"})
	if got := strings.Join(norm, ";"); got != "PATH=/usr/bin;NO_COLOR=1;TERM=xterm-256color" {
		t.Errorf("NormalizeNoColorEnv(NO_COLOR=yes) = %q", got)
	}
	normEmpty := tui.NormalizeNoColorEnv([]string{"NO_COLOR=", "TERM=xterm-256color"})
	if got := strings.Join(normEmpty, ";"); got != "NO_COLOR=;TERM=xterm-256color" {
		t.Errorf("NormalizeNoColorEnv(NO_COLOR=) = %q", got)
	}

	// IsNoColorEnv checks non-empty NO_COLOR and TERM=dumb.
	if !tui.IsNoColorEnv([]string{"NO_COLOR=anything"}) {
		t.Error("IsNoColorEnv should be true for NO_COLOR=anything")
	}
	if !tui.IsNoColorEnv([]string{"NO_COLOR=0"}) {
		t.Error("IsNoColorEnv should be true for NO_COLOR=0 (per no-color.org, any non-empty value)")
	}
	if tui.IsNoColorEnv([]string{"NO_COLOR=", "TERM=xterm-256color"}) {
		t.Error("IsNoColorEnv should be false for empty NO_COLOR=")
	}
	if !tui.IsNoColorEnv([]string{"TERM=dumb"}) {
		t.Error("IsNoColorEnv should be true for TERM=dumb")
	}
	if tui.IsNoColorEnv([]string{"TERM=xterm-256color"}) {
		t.Error("IsNoColorEnv should be false for normal TERM without NO_COLOR")
	}
}

func TestRun_NoInteractiveTerminalReturnsErrNoTTY(t *testing.T) {
	var stdout bytes.Buffer
	err := tui.Run(context.Background(), staticSource(sampleWorktrees()), &stdout)
	if !errors.Is(err, tui.ErrNoTTY) {
		t.Fatalf("tui.Run() error = %v, want errors.Is(_, tui.ErrNoTTY)", err)
	}
	if !strings.Contains(err.Error(), "git worktui list") {
		t.Errorf("ErrNoTTY message = %q, want mention of 'git worktui list'", err.Error())
	}
	if stdout.Len() != 0 {
		t.Errorf("expected empty stdout on non-TTY error, got %q", stdout.String())
	}
}
