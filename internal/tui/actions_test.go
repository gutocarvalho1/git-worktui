package tui_test

import (
	"context"
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/tui"
)

// drainCmd executes cmd and recursively processes any follow-up messages
// (including tea.BatchMsg) until no more immediate commands remain.
func drainCmd(t *testing.T, m tui.Model, cmd tea.Cmd) tui.Model {
	t.Helper()
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 100 {
			t.Fatalf("drainCmd exceeded 100 steps; possible command loop")
		}
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		msg := c()
		if msg == nil {
			continue
		}
		if batch, ok := msg.(tea.BatchMsg); ok {
			queue = append(queue, batch...)
			continue
		}
		if _, isQuit := msg.(tea.QuitMsg); isQuit {
			continue
		}
		var next tea.Cmd
		m, next = updateModel(t, m, msg)
		if next != nil {
			queue = append(queue, next)
		}
	}
	return m
}

func normalizeSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func TestModel_NewWorktree_SuggestionsAndCreateSelectsNew(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	wts := []core.Worktree{
		{Path: "/repos/app", Branch: "main", Main: true},
		{Path: "/repos/app.worktrees/feat-auth", Branch: "feat/auth"},
	}

	var gotOpts core.CreateOptions
	var created bool
	src := &stubSource{
		listFn: func(context.Context) ([]core.Worktree, error) {
			if created {
				return []core.Worktree{
					wts[0],
					wts[1],
					{Path: "/repos/app.worktrees/feat-payments", Branch: "feat/payments"},
				}, nil
			}
			return wts, nil
		},
		streamFn: func(_ context.Context, items []core.Worktree) <-chan core.WorktreeStatus {
			ch := make(chan core.WorktreeStatus, len(items))
			for _, wt := range items {
				ch <- core.WorktreeStatus{Worktree: wt}
			}
			close(ch)
			return ch
		},
		listBranchesFn: func(context.Context) ([]core.Branch, error) {
			return []core.Branch{
				{Name: "main"},
				{Name: "feat/auth"},
				{Name: "feat/payment-ui"},
				{Name: "feat/payments", Remote: "origin"},
				{Name: "release/v1", Remote: "origin"},
			}, nil
		},
		resolveBaseFn: func(context.Context, string) (string, error) {
			return "origin/main", nil
		},
		createFn: func(_ context.Context, opts core.CreateOptions) (string, error) {
			gotOpts = opts
			created = true
			return "/repos/app.worktrees/feat-payments", nil
		},
	}

	m := tui.NewModel(context.Background(), src, tui.WithNow(func() time.Time { return now }), tui.WithNoColor(true))
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
	m = loadInitial(t, m)

	// Open new worktree dialog with 'n'.
	m, cmd := updateModel(t, m, keyRune('n'))
	m = drainCmd(t, m, cmd)

	view := m.View().Content
	assertLinesFitWidth(t, view, 100)
	for _, want := range []string{"New worktree", "origin/main", "ctrl+b", "feat/payment-ui", "origin/feat/payments"} {
		if !strings.Contains(view, want) {
			t.Errorf("new dialog view missing %q:\n%s", want, view)
		}
	}

	// Filter suggestions live by typing "pay".
	m = typeString(t, m, "pay")
	filteredView := m.View().Content
	if !strings.Contains(filteredView, "feat/payment-ui") || !strings.Contains(filteredView, "origin/feat/payments") {
		t.Errorf("expected matching local and remote suggestions:\n%s", filteredView)
	}
	if strings.Contains(filteredView, "release/v1") {
		t.Errorf("non-matching branch release/v1 should be filtered out:\n%s", filteredView)
	}

	// Move down to the remote suggestion (origin/feat/payments) and accept with tab.
	m, _ = updateModel(t, m, keyCode(tea.KeyDown))
	m, _ = updateModel(t, m, keyCode(tea.KeyTab))

	// Submit with enter -> creates worktree with Branch "feat/payments" and default base ("").
	m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
	m = drainCmd(t, m, cmd)

	if gotOpts.Branch != "feat/payments" {
		t.Errorf("CreateOptions.Branch = %q, want %q", gotOpts.Branch, "feat/payments")
	}
	if gotOpts.Base != "" {
		t.Errorf("CreateOptions.Base = %q, want empty (use default/tracking)", gotOpts.Base)
	}

	// Dialog closed, list refreshed, and newly created worktree is automatically selected!
	afterView := m.View().Content
	if strings.Contains(afterView, "New worktree") {
		t.Errorf("dialog should close after successful create:\n%s", afterView)
	}
	if !strings.Contains(afterView, "> feat/payments") {
		t.Errorf("newly created worktree should be auto-selected:\n%s", afterView)
	}

	// Pressing enter now goes directly to the newly created worktree.
	m, quitCmd := updateModel(t, m, keyCode(tea.KeyEnter))
	if !isQuitCmd(quitCmd) {
		t.Fatal("expected enter after create to go to new worktree")
	}
	if got, want := m.SelectedPath(), "/repos/app.worktrees/feat-payments"; got != want {
		t.Errorf("SelectedPath() = %q, want %q", got, want)
	}
}

func TestModel_NewWorktree_BaseBranchPicker(t *testing.T) {
	wts := sampleWorktrees()
	var gotOpts core.CreateOptions
	src := staticSource(wts)
	src.listBranchesFn = func(context.Context) ([]core.Branch, error) {
		return []core.Branch{
			{Name: "main"},
			{Name: "develop"},
			{Name: "develop", Remote: "origin"},
		}, nil
	}
	src.resolveBaseFn = func(context.Context, string) (string, error) {
		return "main", nil
	}
	src.createFn = func(_ context.Context, opts core.CreateOptions) (string, error) {
		gotOpts = opts
		return "/repos/app.worktrees/feat-on-dev", nil
	}

	m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
	m = loadInitial(t, m)

	// Open new dialog and type a new branch name.
	m, cmd := updateModel(t, m, keyRune('n'))
	m = drainCmd(t, m, cmd)
	m = typeString(t, m, "feat/on-dev")

	// Press ctrl+b to switch to base branch picker.
	m, _ = updateModel(t, m, keyCtrl('b'))
	// Clear pre-populated "main" (4 backspaces) and filter for "dev".
	for range 4 {
		m, _ = updateModel(t, m, keyCode(tea.KeyBackspace))
	}
	m = typeString(t, m, "dev")
	baseView := m.View().Content
	if !strings.Contains(baseView, "develop") || !strings.Contains(baseView, "origin/develop") {
		t.Errorf("base picker should suggest matching branches:\n%s", baseView)
	}

	// Select second suggestion ("origin/develop") via down + tab, then enter to confirm base.
	m, _ = updateModel(t, m, keyCode(tea.KeyDown))
	m, _ = updateModel(t, m, keyCode(tea.KeyTab))
	m, _ = updateModel(t, m, keyCode(tea.KeyEnter))

	// Now back in branch input; press enter to create.
	m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
	m = drainCmd(t, m, cmd)

	if gotOpts.Branch != "feat/on-dev" {
		t.Errorf("CreateOptions.Branch = %q, want %q", gotOpts.Branch, "feat/on-dev")
	}
	if gotOpts.Base != "origin/develop" {
		t.Errorf("CreateOptions.Base = %q, want %q", gotOpts.Base, "origin/develop")
	}
}

func TestModel_NewWorktree_InlineErrorsAndCheckedOutGoToOffer(t *testing.T) {
	t.Run("PathExistsError and ErrNoBaseBranch render inline inside dialog", func(t *testing.T) {
		wts := sampleWorktrees()
		var createErr error
		var createCalls int
		src := staticSource(wts)
		src.createFn = func(context.Context, core.CreateOptions) (string, error) {
			createCalls++
			return "", createErr
		}

		m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
		m = loadInitial(t, m)

		m, cmd := updateModel(t, m, keyRune('n'))
		m = drainCmd(t, m, cmd)

		// Submitting empty branch shows inline validation without calling CreateWorktree.
		m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
		m = drainCmd(t, m, cmd)
		if createCalls != 0 {
			t.Fatalf("CreateWorktree called %d times for empty branch, want 0", createCalls)
		}
		if !strings.Contains(m.View().Content, "branch name is required") {
			t.Errorf("expected inline validation error:\n%s", m.View().Content)
		}

		// PathExistsError stays in dialog and shows path error inline.
		createErr = &core.PathExistsError{Path: "/repos/app.worktrees/feat-dup"}
		m = typeString(t, m, "feat/dup")
		m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
		m = drainCmd(t, m, cmd)
		view := m.View().Content
		if !strings.Contains(view, "New worktree") || !strings.Contains(view, "already exists") {
			t.Errorf("expected PathExistsError inline inside dialog:\n%s", view)
		}

		// Editing clears the previous error; ErrNoBaseBranch also renders inline.
		createErr = core.ErrNoBaseBranch
		m = typeString(t, m, "2")
		if strings.Contains(m.View().Content, "already exists") {
			t.Errorf("editing branch input should clear previous error:\n%s", m.View().Content)
		}
		m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
		m = drainCmd(t, m, cmd)
		if !strings.Contains(m.View().Content, "worktui.base") {
			t.Errorf("expected ErrNoBaseBranch inline inside dialog:\n%s", m.View().Content)
		}
	})

	for _, accept := range []struct {
		name string
		key  tea.KeyPressMsg
	}{
		{name: "accept go-to offer with g", key: keyRune('g')},
		{name: "accept go-to offer with enter", key: keyCode(tea.KeyEnter)},
	} {
		t.Run(accept.name, func(t *testing.T) {
			wts := sampleWorktrees()
			src := staticSource(wts)
			src.createFn = func(context.Context, core.CreateOptions) (string, error) {
				return "", &core.BranchCheckedOutError{
					Branch:       "feat/auth",
					WorktreePath: "/repos/app.worktrees/feat-auth",
				}
			}

			m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
			m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
			m = loadInitial(t, m)

			m, cmd := updateModel(t, m, keyRune('n'))
			m = drainCmd(t, m, cmd)
			m = typeString(t, m, "feat/auth")
			m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
			m = drainCmd(t, m, cmd)

			view := m.View().Content
			for _, want := range []string{"New worktree", "already checked out", "/repos/app.worktrees/feat-auth", "go to"} {
				if !strings.Contains(strings.ToLower(view), strings.ToLower(want)) {
					t.Errorf("checked-out dialog view missing %q:\n%s", want, view)
				}
			}

			// Accepting the offer sets SelectedPath and quits so shell cd's there.
			m, quitCmd := updateModel(t, m, accept.key)
			if !isQuitCmd(quitCmd) {
				t.Fatalf("expected %s on checked-out offer to quit", accept.name)
			}
			if got, want := m.SelectedPath(), "/repos/app.worktrees/feat-auth"; got != want {
				t.Errorf("SelectedPath() = %q, want %q", got, want)
			}
		})
	}

	t.Run("editing clears checked-out offer so user can type g and submit a different branch", func(t *testing.T) {
		wts := sampleWorktrees()
		var createdBranch string
		src := staticSource(wts)
		src.createFn = func(_ context.Context, opts core.CreateOptions) (string, error) {
			if opts.Branch == "feat/auth" {
				return "", &core.BranchCheckedOutError{
					Branch:       "feat/auth",
					WorktreePath: "/repos/app.worktrees/feat-auth",
				}
			}
			createdBranch = opts.Branch
			return "/repos/app.worktrees/" + core.BranchSlug(opts.Branch), nil
		}

		m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
		m = loadInitial(t, m)

		m, cmd := updateModel(t, m, keyRune('n'))
		m = drainCmd(t, m, cmd)
		m = typeString(t, m, "feat/auth")
		m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
		m = drainCmd(t, m, cmd)

		// Press backspace to edit, then type 'g' (must insert 'g', not quit!).
		m, _ = updateModel(t, m, keyCode(tea.KeyBackspace))
		m, cmd = updateModel(t, m, keyRune('g'))
		if isQuitCmd(cmd) {
			t.Fatal("typing 'g' after editing away checked-out offer must not quit")
		}
		m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
		m = drainCmd(t, m, cmd)

		if createdBranch != "feat/autg" {
			t.Errorf("createdBranch = %q, want %q", createdBranch, "feat/autg")
		}
	})
}

func TestModel_NewWorktree_CancelAndSuppressesIdleTick(t *testing.T) {
	var listCalls int
	wts := sampleWorktrees()
	src := &stubSource{
		listFn: func(context.Context) ([]core.Worktree, error) {
			listCalls++
			return wts, nil
		},
		streamFn: func(_ context.Context, items []core.Worktree) <-chan core.WorktreeStatus {
			ch := make(chan core.WorktreeStatus, len(items))
			for _, wt := range items {
				ch <- core.WorktreeStatus{Worktree: wt}
			}
			close(ch)
			return ch
		},
	}

	m := tui.NewModel(context.Background(), src, tui.WithRefreshInterval(5*time.Millisecond), tui.WithNoColor(true))
	initBatch := m.Init()().(tea.BatchMsg)
	m = drainCmd(t, m, initBatch[0])
	tickCmd := initBatch[1]
	if listCalls != 1 {
		t.Fatalf("listCalls after initial load = %d, want 1", listCalls)
	}

	// Open new dialog.
	m, cmd := updateModel(t, m, keyRune('n'))
	m = drainCmd(t, m, cmd)

	// Fire idle refresh tick while modal dialog is open -> must NOT refresh, must re-arm tick.
	tickMsg := tickCmd()
	m, nextTickCmd := updateModel(t, m, tickMsg)
	if nextTickCmd == nil {
		t.Fatal("expected idle tick to re-arm while dialog is open")
	}
	if listCalls != 1 {
		t.Fatalf("listCalls = %d while dialog is open, want 1 (idle refresh must be suppressed)", listCalls)
	}

	// Cancel with esc -> returns to list without quitting.
	m, escCmd := updateModel(t, m, keyCode(tea.KeyEsc))
	if isQuitCmd(escCmd) {
		t.Fatal("esc inside new dialog should cancel dialog, not quit")
	}
	if strings.Contains(m.View().Content, "New worktree") {
		t.Errorf("expected list view restored after esc:\n%s", m.View().Content)
	}
}

func TestModel_Remove_Refusals(t *testing.T) {
	t.Run("main worktree refused on both d and D", func(t *testing.T) {
		var inspectCalls, removeCalls int
		src := staticSource(sampleWorktrees())
		src.inspectRmFn = func(context.Context, core.Worktree) (core.RemoveInfo, error) {
			inspectCalls++
			return core.RemoveInfo{}, nil
		}
		src.removeFn = func(context.Context, core.RemoveOptions) (core.RemoveResult, error) {
			removeCalls++
			return core.RemoveResult{}, nil
		}

		for _, key := range []rune{'d', 'D'} {
			m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
			m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
			m = loadInitial(t, m) // cursor at 0 -> main

			m, cmd := updateModel(t, m, keyRune(key))
			m = drainCmd(t, m, cmd)

			if inspectCalls != 0 || removeCalls != 0 {
				t.Fatalf("key %q on main called inspect=%d remove=%d, want 0/0", string(key), inspectCalls, removeCalls)
			}
			if !strings.Contains(strings.ToLower(m.View().Content), "main worktree") {
				t.Errorf("expected inline main-worktree refusal on %q:\n%s", string(key), m.View().Content)
			}
		}
	})

	t.Run("locked worktree refused on both d and D with 'locked, unlock first'", func(t *testing.T) {
		var inspectCalls, removeCalls int
		src := staticSource(sampleWorktrees())
		src.inspectRmFn = func(context.Context, core.Worktree) (core.RemoveInfo, error) {
			inspectCalls++
			return core.RemoveInfo{}, nil
		}
		src.removeFn = func(context.Context, core.RemoveOptions) (core.RemoveResult, error) {
			removeCalls++
			return core.RemoveResult{}, nil
		}

		for _, key := range []rune{'d', 'D'} {
			m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
			m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
			m = loadInitial(t, m)
			m, _ = updateModel(t, m, keyRune('j'))
			m, _ = updateModel(t, m, keyRune('j')) // cursor at 2 -> fix/bug (locked)

			m, cmd := updateModel(t, m, keyRune(key))
			m = drainCmd(t, m, cmd)

			if inspectCalls != 0 || removeCalls != 0 {
				t.Fatalf("key %q on locked called inspect=%d remove=%d, want 0/0", string(key), inspectCalls, removeCalls)
			}
			if !strings.Contains(m.View().Content, "locked, unlock first") {
				t.Errorf("expected 'locked, unlock first' on %q:\n%s", string(key), m.View().Content)
			}
		}
	})

	t.Run("stale worktree refused on d and D directing user to prune", func(t *testing.T) {
		wts := []core.Worktree{
			{Path: "/repos/app", Branch: "main", Main: true},
			{Path: "/repos/app.worktrees/gone", Branch: "feat/gone", Stale: true},
		}
		var removeCalls int
		src := staticSource(wts)
		src.removeFn = func(context.Context, core.RemoveOptions) (core.RemoveResult, error) {
			removeCalls++
			return core.RemoveResult{}, nil
		}

		for _, key := range []rune{'d', 'D'} {
			m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
			m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
			m = loadInitial(t, m)
			m, _ = updateModel(t, m, keyRune('j'))

			m, cmd := updateModel(t, m, keyRune(key))
			m = drainCmd(t, m, cmd)

			if removeCalls != 0 {
				t.Fatalf("removeCalls = %d on stale worktree, want 0", removeCalls)
			}
			view := strings.ToLower(m.View().Content)
			if !strings.Contains(view, "stale") || !strings.Contains(view, "prune") {
				t.Errorf("expected stale/prune message on %q:\n%s", string(key), m.View().Content)
			}
		}
	})

	t.Run("dirty worktree refused on d and tells user to use D", func(t *testing.T) {
		wts := sampleWorktrees()
		var removeCalls int
		src := staticSource(wts)
		src.inspectRmFn = func(_ context.Context, wt core.Worktree) (core.RemoveInfo, error) {
			return core.RemoveInfo{
				Worktree:  wt,
				Staged:    1,
				Unstaged:  2,
				Untracked: 1,
			}, nil
		}
		src.removeFn = func(context.Context, core.RemoveOptions) (core.RemoveResult, error) {
			removeCalls++
			return core.RemoveResult{}, nil
		}

		m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
		m = loadInitial(t, m)
		m, _ = updateModel(t, m, keyRune('j')) // feat/auth

		m, cmd := updateModel(t, m, keyRune('d'))
		m = drainCmd(t, m, cmd)

		if removeCalls != 0 {
			t.Fatalf("RemoveWorktree called %d times on dirty worktree with d, want 0", removeCalls)
		}
		view := m.View().Content
		if strings.Contains(view, "Remove worktree") {
			t.Errorf("dirty worktree on d should refuse instead of opening confirm dialog:\n%s", view)
		}
		if !strings.Contains(view, "D") || !strings.Contains(strings.ToLower(view), "force remove") {
			t.Errorf("dirty refusal should point user to D (force remove):\n%s", view)
		}
	})
}

func TestModel_Remove_CleanConfirmToggleDeleteBranchAndBranchDeleteError(t *testing.T) {
	t.Run("displays facts, supports toggle and cancel, and confirms remove with refresh", func(t *testing.T) {
		wts := []core.Worktree{
			{Path: "/repos/app", Branch: "main", Main: true},
			{Path: "/repos/app.worktrees/feat-auth", Branch: "feat/auth"},
		}
		var removed bool
		var gotOpts core.RemoveOptions
		var removeCalls, listCalls int
		src := &stubSource{
			listFn: func(context.Context) ([]core.Worktree, error) {
				listCalls++
				if removed {
					return wts[:1], nil
				}
				return wts, nil
			},
			streamFn: func(_ context.Context, items []core.Worktree) <-chan core.WorktreeStatus {
				ch := make(chan core.WorktreeStatus, len(items))
				for _, wt := range items {
					ch <- core.WorktreeStatus{Worktree: wt}
				}
				close(ch)
				return ch
			},
			inspectRmFn: func(_ context.Context, wt core.Worktree) (core.RemoveInfo, error) {
				return core.RemoveInfo{
					Worktree:       wt,
					HasUpstream:    true,
					Unpushed:       2,
					BaseBranch:     "main",
					HasBaseBranch:  true,
					MergedIntoBase: false,
				}, nil
			},
			removeFn: func(_ context.Context, opts core.RemoveOptions) (core.RemoveResult, error) {
				removeCalls++
				gotOpts = opts
				removed = true
				return core.RemoveResult{
					Worktree:        wts[1],
					WorktreeRemoved: true,
					BranchDeleted:   opts.DeleteBranch,
				}, nil
			},
		}

		m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
		m = loadInitial(t, m)
		m, _ = updateModel(t, m, keyRune('j')) // feat/auth

		// Press d -> opens confirmation dialog with all RemoveInfo facts.
		m, cmd := updateModel(t, m, keyRune('d'))
		m = drainCmd(t, m, cmd)

		view := m.View().Content
		assertLinesFitWidth(t, view, 100)
		normView := normalizeSpaces(view)
		for _, want := range []string{
			"Remove worktree",
			"feat/auth",
			"Uncommitted: 0",
			"Untracked: 0",
			"2 unpushed",
			"not merged into main",
			"[ ]",
			"-d",
		} {
			if !strings.Contains(normView, want) {
				t.Errorf("remove dialog missing %q:\n%s", want, view)
			}
		}

		// Cancel with 'n' -> back to list, no remove call.
		m, _ = updateModel(t, m, keyRune('n'))
		if removeCalls != 0 {
			t.Fatalf("removeCalls after cancel = %d, want 0", removeCalls)
		}
		if strings.Contains(m.View().Content, "Remove worktree") {
			t.Errorf("dialog should close on cancel:\n%s", m.View().Content)
		}

		// Open again, toggle delete-branch with 'b', untoggle with space, re-toggle with 'b', confirm with 'y'.
		m, cmd = updateModel(t, m, keyRune('d'))
		m = drainCmd(t, m, cmd)
		m, _ = updateModel(t, m, keyRune('b'))
		if !strings.Contains(m.View().Content, "[x]") {
			t.Errorf("expected [x] after pressing b:\n%s", m.View().Content)
		}
		m, _ = updateModel(t, m, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
		if !strings.Contains(m.View().Content, "[ ]") {
			t.Errorf("expected [ ] after pressing space:\n%s", m.View().Content)
		}
		m, _ = updateModel(t, m, keyRune('b'))
		m, cmd = updateModel(t, m, keyRune('y'))
		m = drainCmd(t, m, cmd)

		if removeCalls != 1 {
			t.Fatalf("removeCalls = %d, want 1", removeCalls)
		}
		if gotOpts.Target != "/repos/app.worktrees/feat-auth" || gotOpts.Force || !gotOpts.DeleteBranch {
			t.Errorf("RemoveOptions = %+v, want Target=/repos/app.worktrees/feat-auth Force=false DeleteBranch=true", gotOpts)
		}
		if listCalls != 2 {
			t.Errorf("listCalls = %d, want 2 (refreshed after remove)", listCalls)
		}
		if strings.Contains(m.View().Content, "feat/auth") && strings.Contains(m.View().Content, "/repos/app.worktrees/feat-auth") {
			t.Errorf("removed worktree should be gone after refresh:\n%s", m.View().Content)
		}
	})

	t.Run("delete-branch toggle is disabled for detached HEAD", func(t *testing.T) {
		wts := []core.Worktree{
			{Path: "/repos/app", Branch: "main", Main: true},
			{Path: "/repos/app.worktrees/det", Detached: true},
		}
		var gotOpts core.RemoveOptions
		var removeCalls int
		src := staticSource(wts)
		src.inspectRmFn = func(_ context.Context, wt core.Worktree) (core.RemoveInfo, error) {
			return core.RemoveInfo{Worktree: wt}, nil
		}
		src.removeFn = func(_ context.Context, opts core.RemoveOptions) (core.RemoveResult, error) {
			removeCalls++
			gotOpts = opts
			return core.RemoveResult{Worktree: wts[1], WorktreeRemoved: true}, nil
		}

		m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
		m = loadInitial(t, m)
		m, _ = updateModel(t, m, keyRune('j'))

		m, cmd := updateModel(t, m, keyRune('d'))
		m = drainCmd(t, m, cmd)

		// Toggle keys must have no effect on detached HEAD.
		m, _ = updateModel(t, m, keyRune('b'))
		m, _ = updateModel(t, m, tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
		if strings.Contains(m.View().Content, "[x]") {
			t.Errorf("detached HEAD must not enable delete-branch toggle:\n%s", m.View().Content)
		}

		m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
		m = drainCmd(t, m, cmd)
		if removeCalls != 1 {
			t.Fatalf("removeCalls = %d, want 1", removeCalls)
		}
		if gotOpts.DeleteBranch {
			t.Errorf("DeleteBranch = true for detached HEAD, want false")
		}
	})

	t.Run("BranchDeleteError refreshes list AND keeps refusal message visible", func(t *testing.T) {
		wts := []core.Worktree{
			{Path: "/repos/app", Branch: "main", Main: true},
			{Path: "/repos/app.worktrees/feat-unmerged", Branch: "feat/unmerged"},
		}
		var removed bool
		var listCalls int
		src := &stubSource{
			listFn: func(context.Context) ([]core.Worktree, error) {
				listCalls++
				if removed {
					return wts[:1], nil
				}
				return wts, nil
			},
			streamFn: func(_ context.Context, items []core.Worktree) <-chan core.WorktreeStatus {
				ch := make(chan core.WorktreeStatus, len(items))
				for _, wt := range items {
					ch <- core.WorktreeStatus{Worktree: wt}
				}
				close(ch)
				return ch
			},
			inspectRmFn: func(_ context.Context, wt core.Worktree) (core.RemoveInfo, error) {
				return core.RemoveInfo{Worktree: wt, BaseBranch: "main", HasBaseBranch: true, MergedIntoBase: false}, nil
			},
			removeFn: func(_ context.Context, opts core.RemoveOptions) (core.RemoveResult, error) {
				removed = true
				return core.RemoveResult{
					Worktree:        wts[1],
					WorktreeRemoved: true,
					BranchDeleted:   false,
				}, &core.BranchDeleteError{
					Branch: "feat/unmerged",
					Err:    errors.New("the branch 'feat/unmerged' is not fully merged"),
				}
			},
		}

		m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 120, Height: 24})
		m = loadInitial(t, m)
		m, _ = updateModel(t, m, keyRune('j'))

		m, cmd := updateModel(t, m, keyRune('d'))
		m = drainCmd(t, m, cmd)
		m, _ = updateModel(t, m, keyRune('b'))
		m, cmd = updateModel(t, m, keyRune('y'))
		m = drainCmd(t, m, cmd)

		if listCalls != 2 {
			t.Errorf("listCalls = %d, want 2 (list must still refresh after BranchDeleteError)", listCalls)
		}
		view := m.View().Content
		if !strings.Contains(view, "not fully merged") || !strings.Contains(view, "worktree removed") {
			t.Errorf("BranchDeleteError message must remain visible after refresh:\n%s", view)
		}
	})
}

func TestModel_ForceRemove_SeparateConfirmationAndIdleSuppression(t *testing.T) {
	wts := []core.Worktree{
		{Path: "/repos/app", Branch: "main", Main: true},
		{Path: "/repos/app.worktrees/feat-dirty", Branch: "feat/dirty"},
	}
	var removed bool
	var listCalls int
	var gotOpts core.RemoveOptions

	src := &stubSource{
		listFn: func(context.Context) ([]core.Worktree, error) {
			listCalls++
			if removed {
				return wts[:1], nil
			}
			return wts, nil
		},
		streamFn: func(_ context.Context, items []core.Worktree) <-chan core.WorktreeStatus {
			ch := make(chan core.WorktreeStatus, len(items))
			for _, wt := range items {
				ch <- core.WorktreeStatus{Worktree: wt}
			}
			close(ch)
			return ch
		},
		inspectRmFn: func(_ context.Context, wt core.Worktree) (core.RemoveInfo, error) {
			return core.RemoveInfo{
				Worktree:       wt,
				Staged:         1,
				Unstaged:       2,
				Untracked:      3,
				HasUpstream:    false,
				BaseBranch:     "main",
				HasBaseBranch:  true,
				MergedIntoBase: true,
			}, nil
		},
		removeFn: func(_ context.Context, opts core.RemoveOptions) (core.RemoveResult, error) {
			gotOpts = opts
			removed = true
			return core.RemoveResult{Worktree: wts[1], WorktreeRemoved: true}, nil
		},
	}

	m := tui.NewModel(context.Background(), src, tui.WithRefreshInterval(5*time.Millisecond), tui.WithNoColor(true))
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
	initBatch := m.Init()().(tea.BatchMsg)
	m = drainCmd(t, m, initBatch[0])
	tickCmd := initBatch[1]

	m, _ = updateModel(t, m, keyRune('j')) // feat/dirty

	// Press 'D' -> opens separate force-remove confirmation dialog with discard warning.
	m, cmd := updateModel(t, m, keyRune('D'))
	m = drainCmd(t, m, cmd)

	view := m.View().Content
	assertLinesFitWidth(t, view, 100)
	normView := normalizeSpaces(view)
	for _, want := range []string{
		"Force remove worktree",
		"discarded",
		"feat/dirty",
		"Uncommitted: 3 (1 staged, 2 unstaged)",
		"Untracked: 3",
		"no upstream",
		"merged into main",
	} {
		if !strings.Contains(normView, want) {
			t.Errorf("force remove dialog missing %q:\n%s", want, view)
		}
	}

	// Idle tick must be suppressed while force-remove dialog is open.
	m, nextTick := updateModel(t, m, tickCmd())
	if nextTick == nil {
		t.Fatal("expected tick re-arm while in remove dialog")
	}
	if listCalls != 1 {
		t.Fatalf("listCalls = %d while in remove dialog, want 1", listCalls)
	}

	// Cancel with esc first -> no remove.
	m, escCmd := updateModel(t, m, keyCode(tea.KeyEsc))
	if isQuitCmd(escCmd) {
		t.Fatal("esc in force-remove dialog should cancel, not quit")
	}
	if removed {
		t.Fatal("worktree should not be removed on cancel")
	}

	// Open with D again and confirm with enter -> calls RemoveWorktree with Force: true and refreshes.
	m, cmd = updateModel(t, m, keyRune('D'))
	m = drainCmd(t, m, cmd)
	m, cmd = updateModel(t, m, keyCode(tea.KeyEnter))
	m = drainCmd(t, m, cmd)

	if !removed || !gotOpts.Force || gotOpts.DeleteBranch {
		t.Errorf("Force remove result: removed=%v opts=%+v, want removed=true Force=true DeleteBranch=false", removed, gotOpts)
	}
	if listCalls != 2 {
		t.Errorf("listCalls = %d, want 2 (refreshed after force remove)", listCalls)
	}
}

func TestModel_Prune(t *testing.T) {
	t.Run("no stale worktrees shows inline message without opening dialog", func(t *testing.T) {
		var pruneCalls int
		src := staticSource(sampleWorktrees())
		src.staleFn = func(context.Context) ([]core.Worktree, error) {
			return nil, nil
		}
		src.pruneFn = func(context.Context, bool) ([]core.Worktree, error) {
			pruneCalls++
			return nil, nil
		}

		m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
		m = loadInitial(t, m)

		m, cmd := updateModel(t, m, keyRune('p'))
		m = drainCmd(t, m, cmd)

		if pruneCalls != 0 {
			t.Fatalf("PruneWorktrees called %d times when no stale worktrees exist, want 0", pruneCalls)
		}
		view := m.View().Content
		if strings.Contains(view, "Prune stale worktrees") {
			t.Errorf("should not open prune dialog when none stale:\n%s", view)
		}
		if !strings.Contains(strings.ToLower(view), "no stale worktrees to prune") {
			t.Errorf("expected 'no stale worktrees to prune' notice:\n%s", view)
		}
	})

	t.Run("lists stale worktrees, cancels, suppresses idle tick, and confirms prune with refresh", func(t *testing.T) {
		stale := []core.Worktree{
			{Path: "/repos/app.worktrees/stale-one", Branch: "feat/stale-one", Stale: true, StaleReason: "gitdir file points to non-existent location"},
			{Path: "/repos/app.worktrees/stale-two", Detached: true, Stale: true},
		}
		wts := append([]core.Worktree{{Path: "/repos/app", Branch: "main", Main: true}}, stale...)
		var pruned bool
		var pruneCalls, listCalls int
		var gotDryRun bool

		src := &stubSource{
			listFn: func(context.Context) ([]core.Worktree, error) {
				listCalls++
				if pruned {
					return wts[:1], nil
				}
				return wts, nil
			},
			streamFn: func(_ context.Context, items []core.Worktree) <-chan core.WorktreeStatus {
				ch := make(chan core.WorktreeStatus, len(items))
				for _, wt := range items {
					ch <- core.WorktreeStatus{Worktree: wt}
				}
				close(ch)
				return ch
			},
			staleFn: func(context.Context) ([]core.Worktree, error) {
				if pruned {
					return nil, nil
				}
				return stale, nil
			},
			pruneFn: func(_ context.Context, dryRun bool) ([]core.Worktree, error) {
				pruneCalls++
				gotDryRun = dryRun
				pruned = true
				return stale, nil
			},
		}

		m := tui.NewModel(context.Background(), src, tui.WithRefreshInterval(5*time.Millisecond), tui.WithNoColor(true))
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
		initBatch := m.Init()().(tea.BatchMsg)
		m = drainCmd(t, m, initBatch[0])
		tickCmd := initBatch[1]

		// Press 'p' -> opens confirmation dialog listing all stale worktrees.
		m, cmd := updateModel(t, m, keyRune('p'))
		m = drainCmd(t, m, cmd)

		view := m.View().Content
		assertLinesFitWidth(t, view, 100)
		for _, want := range []string{
			"Prune stale worktrees",
			"feat/stale-one",
			"/repos/app.worktrees/stale-one",
			"(detached)",
			"/repos/app.worktrees/stale-two",
		} {
			if !strings.Contains(view, want) {
				t.Errorf("prune dialog missing %q:\n%s", want, view)
			}
		}

		// Idle tick suppressed while prune dialog is open.
		m, nextTick := updateModel(t, m, tickCmd())
		if nextTick == nil {
			t.Fatal("expected tick re-arm in prune dialog")
		}
		if listCalls != 1 {
			t.Fatalf("listCalls = %d while in prune dialog, want 1", listCalls)
		}

		// Cancel with 'n' -> no prune call, back to list.
		m, _ = updateModel(t, m, keyRune('n'))
		if pruneCalls != 0 {
			t.Fatalf("pruneCalls after cancel = %d, want 0", pruneCalls)
		}

		// Open again and confirm with 'y' -> calls PruneWorktrees(false) and refreshes.
		m, cmd = updateModel(t, m, keyRune('p'))
		m = drainCmd(t, m, cmd)
		m, cmd = updateModel(t, m, keyRune('y'))
		m = drainCmd(t, m, cmd)

		if pruneCalls != 1 || gotDryRun {
			t.Fatalf("PruneWorktrees calls=%d dryRun=%v, want 1 / false", pruneCalls, gotDryRun)
		}
		if listCalls != 2 {
			t.Errorf("listCalls = %d, want 2 (refreshed after prune)", listCalls)
		}
		afterView := m.View().Content
		if strings.Contains(afterView, "stale-one") || strings.Contains(afterView, "stale-two") {
			t.Errorf("pruned worktrees should be gone after refresh:\n%s", afterView)
		}
		if !strings.Contains(afterView, "Pruned 2 stale worktrees") {
			t.Errorf("expected prune summary notice:\n%s", afterView)
		}
	})
}

func TestModel_EditorAction(t *testing.T) {
	t.Run("refuses empty list and stale worktree", func(t *testing.T) {
		var execCalls int
		captureExec := func(c *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
			execCalls++
			return func() tea.Msg { return fn(nil) }
		}

		// Empty list.
		mEmpty := tui.NewModel(context.Background(), staticSource(nil), tui.WithNoColor(true), tui.WithExecProcess(captureExec))
		mEmpty, _ = updateModel(t, mEmpty, tea.WindowSizeMsg{Width: 100, Height: 24})
		mEmpty = loadInitial(t, mEmpty)
		mEmpty, cmd := updateModel(t, mEmpty, keyRune('e'))
		mEmpty = drainCmd(t, mEmpty, cmd)
		if execCalls != 0 {
			t.Fatalf("execCalls on empty list = %d, want 0", execCalls)
		}
		if !strings.Contains(strings.ToLower(mEmpty.View().Content), "no worktree") {
			t.Errorf("expected inline message on empty list:\n%s", mEmpty.View().Content)
		}

		// Stale worktree.
		wts := []core.Worktree{
			{Path: "/repos/app", Branch: "main", Main: true},
			{Path: "/repos/app.worktrees/gone", Branch: "feat/gone", Stale: true},
		}
		mStale := tui.NewModel(context.Background(), staticSource(wts), tui.WithNoColor(true), tui.WithExecProcess(captureExec))
		mStale, _ = updateModel(t, mStale, tea.WindowSizeMsg{Width: 100, Height: 24})
		mStale = loadInitial(t, mStale)
		mStale, _ = updateModel(t, mStale, keyRune('j'))
		mStale, cmd = updateModel(t, mStale, keyRune('e'))
		mStale = drainCmd(t, mStale, cmd)
		if execCalls != 0 {
			t.Fatalf("execCalls on stale worktree = %d, want 0", execCalls)
		}
		if !strings.Contains(strings.ToLower(mStale.View().Content), "stale") {
			t.Errorf("expected stale refusal on editor:\n%s", mStale.View().Content)
		}
	})

	t.Run("shows inline error when no editor is configured", func(t *testing.T) {
		src := staticSource(sampleWorktrees())
		src.editorFn = func(context.Context) (core.Command, error) {
			return core.Command{}, core.ErrNoEditor
		}

		m := tui.NewModel(context.Background(), src, tui.WithNoColor(true))
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
		m = loadInitial(t, m)

		m, cmd := updateModel(t, m, keyRune('e'))
		m = drainCmd(t, m, cmd)

		view := m.View().Content
		if !strings.Contains(view, "worktui.editor") {
			t.Errorf("expected ErrNoEditor inline message:\n%s", view)
		}
	})

	t.Run("launches resolved editor in worktree dir, suppresses idle tick while active, and refreshes on return", func(t *testing.T) {
		wts := sampleWorktrees()
		var listCalls int
		src := &stubSource{
			listFn: func(context.Context) ([]core.Worktree, error) {
				listCalls++
				return wts, nil
			},
			streamFn: func(_ context.Context, items []core.Worktree) <-chan core.WorktreeStatus {
				ch := make(chan core.WorktreeStatus, len(items))
				for _, wt := range items {
					ch <- core.WorktreeStatus{Worktree: wt}
				}
				close(ch)
				return ch
			},
			editorFn: func(context.Context) (core.Command, error) {
				return core.Command{Name: "code", Args: []string{"--wait"}}, nil
			},
		}

		var gotCmd *exec.Cmd
		var finishFn tea.ExecCallback
		captureExec := func(c *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
			gotCmd = c
			finishFn = fn
			// Defer completion so we can test tick suppression while exec is active.
			return nil
		}

		m := tui.NewModel(
			context.Background(),
			src,
			tui.WithRefreshInterval(5*time.Millisecond),
			tui.WithNoColor(true),
			tui.WithExecProcess(captureExec),
		)
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
		initBatch := m.Init()().(tea.BatchMsg)
		m = drainCmd(t, m, initBatch[0])
		tickCmd := initBatch[1]

		m, _ = updateModel(t, m, keyRune('j')) // feat/auth
		m, cmd := updateModel(t, m, keyRune('e'))
		m = drainCmd(t, m, cmd)

		if gotCmd == nil || finishFn == nil {
			t.Fatal("expected ExecProcess to be invoked for editor")
		}
		wantDir := "/repos/app.worktrees/feat-auth"
		if gotCmd.Dir != wantDir {
			t.Errorf("cmd.Dir = %q, want %q", gotCmd.Dir, wantDir)
		}
		wantArgs := []string{"code", "--wait", wantDir}
		if !reflect.DeepEqual(gotCmd.Args, wantArgs) {
			t.Errorf("cmd.Args = %#v, want %#v", gotCmd.Args, wantArgs)
		}

		// Idle tick while editor process is active must NOT refresh.
		m, nextTick := updateModel(t, m, tickCmd())
		if nextTick == nil {
			t.Fatal("expected tick re-arm during active editor")
		}
		if listCalls != 1 {
			t.Fatalf("listCalls = %d while editor active, want 1", listCalls)
		}

		// Editor exits cleanly -> returns to list and triggers refresh.
		m, afterCmd := updateModel(t, m, finishFn(nil))
		m = drainCmd(t, m, afterCmd)
		if listCalls != 2 {
			t.Errorf("listCalls = %d after editor exit, want 2", listCalls)
		}
	})

	t.Run("surfaces editor exit error while still refreshing list", func(t *testing.T) {
		wts := sampleWorktrees()
		var listCalls int
		src := &stubSource{
			listFn: func(context.Context) ([]core.Worktree, error) {
				listCalls++
				return wts, nil
			},
			streamFn: func(_ context.Context, items []core.Worktree) <-chan core.WorktreeStatus {
				ch := make(chan core.WorktreeStatus, len(items))
				for _, wt := range items {
					ch <- core.WorktreeStatus{Worktree: wt}
				}
				close(ch)
				return ch
			},
			editorFn: func(context.Context) (core.Command, error) {
				return core.Command{Name: "missing-editor"}, nil
			},
		}

		captureExec := func(_ *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
			return func() tea.Msg { return fn(errors.New("executable file not found")) }
		}

		m := tui.NewModel(context.Background(), src, tui.WithNoColor(true), tui.WithExecProcess(captureExec))
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
		m = loadInitial(t, m)

		m, cmd := updateModel(t, m, keyRune('e'))
		m = drainCmd(t, m, cmd)

		if listCalls != 2 {
			t.Errorf("listCalls = %d, want 2", listCalls)
		}
		if !strings.Contains(m.View().Content, "executable file not found") {
			t.Errorf("expected editor error notice after refresh:\n%s", m.View().Content)
		}
	})
}

func TestModel_ShellAction(t *testing.T) {
	t.Run("refuses empty list and stale worktree", func(t *testing.T) {
		var execCalls int
		captureExec := func(c *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
			execCalls++
			return func() tea.Msg { return fn(nil) }
		}

		mEmpty := tui.NewModel(context.Background(), staticSource(nil), tui.WithNoColor(true), tui.WithExecProcess(captureExec))
		mEmpty = loadInitial(t, mEmpty)
		mEmpty, cmd := updateModel(t, mEmpty, keyRune('s'))
		mEmpty = drainCmd(t, mEmpty, cmd)
		if execCalls != 0 {
			t.Fatalf("execCalls on empty list = %d, want 0", execCalls)
		}

		wts := []core.Worktree{
			{Path: "/repos/app", Branch: "main", Main: true},
			{Path: "/repos/app.worktrees/gone", Branch: "feat/gone", Stale: true},
		}
		mStale := tui.NewModel(context.Background(), staticSource(wts), tui.WithNoColor(true), tui.WithExecProcess(captureExec))
		mStale = loadInitial(t, mStale)
		mStale, _ = updateModel(t, mStale, keyRune('j'))
		mStale, cmd = updateModel(t, mStale, keyRune('s'))
		mStale = drainCmd(t, mStale, cmd)
		if execCalls != 0 {
			t.Fatalf("execCalls on stale worktree = %d, want 0", execCalls)
		}
		if !strings.Contains(strings.ToLower(mStale.View().Content), "stale") {
			t.Errorf("expected stale refusal on shell:\n%s", mStale.View().Content)
		}
	})

	t.Run("launches configured shell in worktree dir with no path arg, suppresses idle tick, and refreshes on return", func(t *testing.T) {
		wts := sampleWorktrees()
		var listCalls int
		src := &stubSource{
			listFn: func(context.Context) ([]core.Worktree, error) {
				listCalls++
				return wts, nil
			},
			streamFn: func(_ context.Context, items []core.Worktree) <-chan core.WorktreeStatus {
				ch := make(chan core.WorktreeStatus, len(items))
				for _, wt := range items {
					ch <- core.WorktreeStatus{Worktree: wt}
				}
				close(ch)
				return ch
			},
			shellFn: func() string { return "/bin/zsh" },
		}

		var gotCmd *exec.Cmd
		var finishFn tea.ExecCallback
		captureExec := func(c *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
			gotCmd = c
			finishFn = fn
			return nil
		}

		m := tui.NewModel(
			context.Background(),
			src,
			tui.WithRefreshInterval(5*time.Millisecond),
			tui.WithNoColor(true),
			tui.WithExecProcess(captureExec),
		)
		m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 100, Height: 24})
		initBatch := m.Init()().(tea.BatchMsg)
		m = drainCmd(t, m, initBatch[0])
		tickCmd := initBatch[1]

		m, _ = updateModel(t, m, keyRune('j')) // feat/auth
		m, cmd := updateModel(t, m, keyRune('s'))
		m = drainCmd(t, m, cmd)

		if gotCmd == nil || finishFn == nil {
			t.Fatal("expected ExecProcess to be invoked for shell")
		}
		wantDir := "/repos/app.worktrees/feat-auth"
		if gotCmd.Dir != wantDir {
			t.Errorf("cmd.Dir = %q, want %q", gotCmd.Dir, wantDir)
		}
		if !reflect.DeepEqual(gotCmd.Args, []string{"/bin/zsh"}) {
			t.Errorf("cmd.Args = %#v, want [\"/bin/zsh\"] (no path arg)", gotCmd.Args)
		}

		// Idle tick suppressed while shell is active.
		m, nextTick := updateModel(t, m, tickCmd())
		if nextTick == nil {
			t.Fatal("expected tick re-arm during active shell")
		}
		if listCalls != 1 {
			t.Fatalf("listCalls = %d while shell active, want 1", listCalls)
		}

		// Shell exits -> refreshes list.
		m, afterCmd := updateModel(t, m, finishFn(nil))
		m = drainCmd(t, m, afterCmd)
		if listCalls != 2 {
			t.Errorf("listCalls = %d after shell exit, want 2", listCalls)
		}
	})
}

func TestModel_HelpAndFooterDocumentAllActions(t *testing.T) {
	m := tui.NewModel(context.Background(), staticSource(sampleWorktrees()), tui.WithNoColor(true))
	m, _ = updateModel(t, m, tea.WindowSizeMsg{Width: 140, Height: 24})
	m = loadInitial(t, m)

	listView := m.View().Content
	assertLinesFitWidth(t, listView, 140)
	for _, want := range []string{"n:", "d/D:", "p:", "e:", "s:", "/:", "r:", "?:", "q"} {
		if !strings.Contains(listView, want) {
			t.Errorf("list footer missing %q:\n%s", want, listView)
		}
	}

	m, _ = updateModel(t, m, keyRune('?'))
	helpView := m.View().Content
	assertLinesFitWidth(t, helpView, 140)
	for _, want := range []string{"j/k", "enter", "n", "ctrl+b", "d", "D", "p", "e", "s", "r", "/", "?", "q", "esc", "ctrl+c"} {
		if !strings.Contains(helpView, want) {
			t.Errorf("help overlay missing %q:\n%s", want, helpView)
		}
	}
}
