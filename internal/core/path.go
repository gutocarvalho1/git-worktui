package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrWorktreeNotFound indicates no worktree has the requested branch checked out.
var ErrWorktreeNotFound = errors.New("no worktree found")

// SamePath reports whether a and b refer to the same filesystem path.
// It cleans both paths, resolves symlinks through the nearest existing
// ancestor, and compares case-insensitively on Windows.
func SamePath(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	ca, cb := filepath.Clean(a), filepath.Clean(b)
	if pathsEqual(ca, cb) {
		return true
	}
	return pathsEqual(canonicalPath(ca), canonicalPath(cb))
}

func canonicalPath(p string) string {
	clean := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(resolved)
	}

	// Walk up until an existing ancestor can be resolved so stale or non-existent
	// paths inside symlinked parent directories still match git's canonical paths.
	var tail []string
	cur := clean
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return clean
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, resolved)
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Clean(filepath.Join(parts...))
		}
	}
}

func pathsEqual(a, b string) bool {
	if a == b {
		return true
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return false
}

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
