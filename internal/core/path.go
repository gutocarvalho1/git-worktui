package core

import (
	"context"
	"errors"
	"fmt"
)

// ErrWorktreeNotFound indicates no worktree has the requested branch checked out.
var ErrWorktreeNotFound = errors.New("no worktree found")

// WorktreePath returns the filesystem path of the worktree that has branch checked out.
// It returns ErrWorktreeNotFound if no worktree has an exact match for branch.
func (r *Repo) WorktreePath(ctx context.Context, branch string) (string, error) {
	if branch == "" {
		return "", fmt.Errorf("%w for branch %q", ErrWorktreeNotFound, branch)
	}

	worktrees, err := r.ListWorktrees(ctx)
	if err != nil {
		return "", err
	}

	for _, wt := range worktrees {
		if wt.Detached || wt.Bare {
			continue
		}
		if wt.Branch == branch {
			return wt.Path, nil
		}
	}

	return "", fmt.Errorf("%w for branch %q", ErrWorktreeNotFound, branch)
}
