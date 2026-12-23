package core

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/gutocarvalho1/git-worktui/internal/git"
)

const maxStatusWorkers = 8

// Commit describes the most recent commit in a worktree.
type Commit struct {
	Subject string
	Time    time.Time
}

// BaseStatus compares a worktree with the base branch.
type BaseStatus struct {
	// Name is the base branch, or "" if there is nothing to compare: there is no
	// base branch, or the worktree is stale, bare, without commits, or on the
	// base branch itself.
	Name   string
	Ahead  int
	Behind int
	// Landed and Empty are as in BranchState. Both are false when detached.
	Landed bool
	Empty  bool
}

// WorktreeStatus combines a worktree's metadata with its computed Git status.
type WorktreeStatus struct {
	Worktree
	Staged      int
	Unstaged    int
	Untracked   int
	HasUpstream bool
	// UpstreamGone reports that the upstream branch was deleted.
	UpstreamGone bool
	Ahead        int
	Behind       int
	Base         BaseStatus
	LastCommit   *Commit
	Err          error
}

// WorktreeStatus inspects a single worktree's working tree status and last commit.
// Stale, bare, or missing worktrees return zero counts and a nil error.
// It leaves Base empty: StreamWorktreeStatuses and ListWorktreeStatuses fill it.
func (r *Repo) WorktreeStatus(ctx context.Context, wt Worktree) WorktreeStatus {
	ws := WorktreeStatus{Worktree: wt}
	if wt.Stale || wt.Bare {
		return ws
	}

	if _, err := os.Stat(wt.Path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			if !wt.Locked {
				ws.Stale = true
			}
			return ws
		}
		ws.Err = err
		return ws
	}

	st, err := git.GetStatus(ctx, wt.Path)
	if err != nil {
		ws.Err = err
		return ws
	}
	ws.Staged = st.Staged
	ws.Unstaged = st.Unstaged
	ws.Untracked = st.Untracked
	ws.HasUpstream = st.HasUpstream
	ws.UpstreamGone = st.UpstreamGone
	ws.Ahead = st.Ahead
	ws.Behind = st.Behind

	commit, err := git.LastCommit(ctx, wt.Path)
	if err != nil {
		ws.Err = err
		return ws
	}
	if commit != nil {
		ws.LastCommit = &Commit{
			Subject: commit.Subject,
			Time:    commit.Time,
		}
	}

	return ws
}

// StreamWorktreeStatuses collects status for all worktrees concurrently and sends
// each WorktreeStatus on the returned channel as soon as it completes. The channel
// is closed once all worktrees have been processed or ctx is canceled.
func (r *Repo) StreamWorktreeStatuses(ctx context.Context, worktrees []Worktree) <-chan WorktreeStatus {
	out := make(chan WorktreeStatus, len(worktrees))
	if len(worktrees) == 0 {
		close(out)
		return out
	}

	jobs := make(chan Worktree, len(worktrees))
	for _, wt := range worktrees {
		jobs <- wt
	}
	close(jobs)

	// Resolved once, so that every row is compared with the same commit.
	base := sync.OnceValues(func() (baseBranch, error) { return r.resolveBase(ctx) })

	workers := min(len(worktrees), maxStatusWorkers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for wt := range jobs {
				if ctx.Err() != nil {
					return
				}
				ws := r.WorktreeStatus(ctx, wt)
				if !ws.Stale && !ws.Bare && ws.Err == nil {
					ws.Base, ws.Err = r.baseStatus(ctx, ws.Worktree, base)
				}
				if ctx.Err() != nil {
					return
				}
				out <- ws
			}
		}()
	}

	go func() {
		wg.Wait()
		close(out)
	}()

	return out
}

// baseStatus compares wt with the base branch.
func (r *Repo) baseStatus(ctx context.Context, wt Worktree, resolve func() (baseBranch, error)) (BaseStatus, error) {
	base, err := resolve()
	if err != nil || base.commit == "" {
		return BaseStatus{}, err
	}

	status := BaseStatus{Name: base.name}
	tip := wt.Head
	if !wt.Detached {
		state, err := r.branchState(ctx, wt.Branch, resolve, r.cachedContentWasIn)
		// state.Base is empty for a branch with no commit.
		if err != nil || state.Base == "" || state.IsBase {
			return BaseStatus{}, err
		}
		tip = state.Tip
		status.Landed, status.Empty = state.Landed, state.Empty
	}

	status.Ahead, status.Behind, err = git.AheadBehind(ctx, r.MainWorktree, base.commit, tip)
	if err != nil {
		return BaseStatus{}, err
	}
	return status, nil
}

// cachedContentWasIn is contentWasIn, run once for each pair of commits. The
// dashboard refreshes often, and the check is slow and writes objects. Only the
// status list uses it: deleting a branch always checks again.
func (r *Repo) cachedContentWasIn(ctx context.Context, dir, base, tip string) (bool, error) {
	key := [2]string{base, tip}
	if landed, ok := r.mergeChecks.Load(key); ok {
		return landed.(bool), nil
	}
	landed, err := contentWasIn(ctx, dir, base, tip)
	// A canceled check can look like a conflict, so don't remember it.
	if err == nil && ctx.Err() == nil {
		r.mergeChecks.Store(key, landed)
	}
	return landed, err
}

// ListWorktreeStatuses lists all worktrees and collects their statuses concurrently,
// returning results in the same order as ListWorktrees.
func (r *Repo) ListWorktreeStatuses(ctx context.Context) ([]WorktreeStatus, error) {
	worktrees, err := r.ListWorktrees(ctx)
	if err != nil {
		return nil, err
	}

	indexByPath := make(map[string]int, len(worktrees))
	for i, wt := range worktrees {
		indexByPath[wt.Path] = i
	}

	results := make([]WorktreeStatus, len(worktrees))
	for ws := range r.StreamWorktreeStatuses(ctx, worktrees) {
		if idx, ok := indexByPath[ws.Path]; ok {
			results[idx] = ws
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return results, nil
}
