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

// WorktreeStatus combines a worktree's metadata with its computed Git status.
type WorktreeStatus struct {
	Worktree
	Staged      int
	Unstaged    int
	Untracked   int
	HasUpstream bool
	Ahead       int
	Behind      int
	LastCommit  *Commit
	Err         error
}

// WorktreeStatus inspects a single worktree's working tree status and last commit.
// Stale, bare, or missing worktrees return zero counts and a nil error.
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
