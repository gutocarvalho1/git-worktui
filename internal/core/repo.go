package core

import (
	"context"
	"path/filepath"
	"sync"

	"github.com/gutocarvalho1/git-worktui/internal/git"
)

// ErrNotARepo indicates the working directory is not inside a Git repository.
var ErrNotARepo = git.ErrNotARepo

// Repo represents a discovered Git repository.
type Repo struct {
	WorktreeRoot string
	MainWorktree string
	CommonDir    string

	// mergeChecks remembers, for the status list, the result of each merge
	// check by base and branch commit.
	mergeChecks sync.Map
}

// Worktree describes a single worktree belonging to a repository.
type Worktree struct {
	Path         string
	Head         string
	Branch       string
	Detached     bool
	Bare         bool
	Main         bool
	Locked       bool
	LockedReason string
	Stale        bool // Git calls this "prunable".
	StaleReason  string
}

// DiscoverRepo finds the Git repository containing dir from any of its worktrees.
func DiscoverRepo(ctx context.Context, dir string) (*Repo, error) {
	paths, err := git.DiscoverRepo(ctx, dir)
	if err != nil {
		return nil, err
	}

	mainWorktree := paths.CommonDir
	if filepath.Base(paths.CommonDir) == ".git" {
		mainWorktree = filepath.Dir(paths.CommonDir)
	}

	return &Repo{
		WorktreeRoot: paths.WorktreeRoot,
		MainWorktree: mainWorktree,
		CommonDir:    paths.CommonDir,
	}, nil
}

// ListWorktrees returns all worktrees registered in the repository.
func (r *Repo) ListWorktrees(ctx context.Context) ([]Worktree, error) {
	entries, err := git.ListWorktrees(ctx, r.WorktreeRoot)
	if err != nil {
		return nil, err
	}

	worktrees := make([]Worktree, len(entries))
	for i, e := range entries {
		worktrees[i] = Worktree{
			Path:         e.Path,
			Head:         e.Head,
			Branch:       e.Branch,
			Detached:     e.Detached,
			Bare:         e.Bare,
			Main:         e.Main,
			Locked:       e.Locked,
			LockedReason: e.LockedReason,
			Stale:        e.Prunable,
			StaleReason:  e.PrunableReason,
		}
	}
	return worktrees, nil
}
