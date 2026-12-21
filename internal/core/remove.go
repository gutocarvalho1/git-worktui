package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gutocarvalho1/git-wt/internal/git"
)

// ErrMainWorktree indicates an attempt to remove the repository's main worktree.
var ErrMainWorktree = errors.New("cannot remove the main worktree")

// WorktreeLockedError reports that a worktree is locked and cannot be removed.
type WorktreeLockedError struct {
	Path   string
	Reason string
}

func (e *WorktreeLockedError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("worktree %q is locked (%s); run \"git worktree unlock %s\" first", e.Path, e.Reason, e.Path)
	}
	return fmt.Sprintf("worktree %q is locked; run \"git worktree unlock %s\" first", e.Path, e.Path)
}

// WorktreeDirtyError reports that a worktree has uncommitted or untracked changes.
type WorktreeDirtyError struct {
	Path      string
	Staged    int
	Unstaged  int
	Untracked int
}

func (e *WorktreeDirtyError) Error() string {
	var parts []string
	if e.Staged > 0 {
		parts = append(parts, fmt.Sprintf("%d staged", e.Staged))
	}
	if e.Unstaged > 0 {
		parts = append(parts, fmt.Sprintf("%d unstaged", e.Unstaged))
	}
	if e.Untracked > 0 {
		parts = append(parts, fmt.Sprintf("%d untracked", e.Untracked))
	}
	if len(parts) > 0 {
		return fmt.Sprintf("worktree %q has uncommitted or untracked changes (%s); pass --force to remove it anyway", e.Path, strings.Join(parts, ", "))
	}
	return fmt.Sprintf("worktree %q has uncommitted or untracked changes; pass --force to remove it anyway", e.Path)
}

// BranchDeleteError reports that a worktree was removed, but deleting its branch failed.
type BranchDeleteError struct {
	Branch string
	Err    error
}

func (e *BranchDeleteError) Error() string {
	if e.Branch == "" {
		return fmt.Sprintf("worktree removed, but cannot delete branch: %v", e.Err)
	}
	return fmt.Sprintf("worktree removed, but failed to delete branch %q: %v", e.Branch, e.Err)
}

func (e *BranchDeleteError) Unwrap() error {
	return e.Err
}

// RemoveOptions configures Repo.RemoveWorktree.
type RemoveOptions struct {
	Target       string
	WorkDir      string
	Force        bool
	DeleteBranch bool
}

// RemoveResult reports the outcome of Repo.RemoveWorktree.
type RemoveResult struct {
	Worktree        Worktree
	WorktreeRemoved bool
	BranchDeleted   bool
}

// RemoveInfo holds the facts needed to guard or present a worktree removal.
type RemoveInfo struct {
	Worktree       Worktree
	Staged         int
	Unstaged       int
	Untracked      int
	HasUpstream    bool
	Unpushed       int
	BaseBranch     string
	HasBaseBranch  bool
	MergedIntoBase bool
}

// Dirty reports whether the worktree has any staged, unstaged, or untracked changes.
func (i RemoveInfo) Dirty() bool {
	return i.Staged > 0 || i.Unstaged > 0 || i.Untracked > 0
}

// FindWorktree resolves target by matching a checked-out branch name or worktree path.
// Relative paths are resolved against wd (or r.WorktreeRoot when wd is empty).
func (r *Repo) FindWorktree(ctx context.Context, target, wd string) (Worktree, error) {
	if strings.TrimSpace(target) == "" {
		return Worktree{}, fmt.Errorf("%w: %q", ErrWorktreeNotFound, target)
	}

	worktrees, err := r.ListWorktrees(ctx)
	if err != nil {
		return Worktree{}, err
	}

	// 1. Exact branch name match.
	for _, wt := range worktrees {
		if !wt.Detached && !wt.Bare && wt.Branch == target {
			return wt, nil
		}
	}

	// 2. Worktree path match (resolved against wd and normalized through symlinks).
	baseDir := wd
	if strings.TrimSpace(baseDir) == "" {
		baseDir = r.WorktreeRoot
	}
	candidateClean := resolveLookupPath(target, baseDir)
	candidateCanon := canonicalPath(candidateClean)

	for _, wt := range worktrees {
		wtClean := filepath.Clean(wt.Path)
		if samePath(candidateClean, wtClean) || samePath(candidateCanon, canonicalPath(wtClean)) {
			return wt, nil
		}
	}

	return Worktree{}, fmt.Errorf("%w: %q", ErrWorktreeNotFound, target)
}

// InspectRemove gathers working tree counts, unpushed commit count, and base-branch
// merge status for wt. If wt is detached/unborn or no base branch can be resolved,
// HasBaseBranch and MergedIntoBase are false without returning an error.
func (r *Repo) InspectRemove(ctx context.Context, wt Worktree) (RemoveInfo, error) {
	ws := r.WorktreeStatus(ctx, wt)
	if ws.Err != nil {
		return RemoveInfo{}, ws.Err
	}

	info := RemoveInfo{
		Worktree:    ws.Worktree,
		Staged:      ws.Staged,
		Unstaged:    ws.Unstaged,
		Untracked:   ws.Untracked,
		HasUpstream: ws.HasUpstream,
		Unpushed:    ws.Ahead,
	}

	if ws.Detached || ws.Bare || ws.Branch == "" {
		return info, nil
	}

	branchRef := "refs/heads/" + ws.Branch
	branchHasCommit, err := git.RefResolvesToCommit(ctx, r.MainWorktree, branchRef)
	if err != nil {
		return RemoveInfo{}, err
	}
	if !branchHasCommit {
		return info, nil
	}

	base, err := r.ResolveBaseBranch(ctx, "")
	if err != nil {
		if errors.Is(err, ErrNoBaseBranch) {
			return info, nil
		}
		return RemoveInfo{}, err
	}

	baseHasCommit, err := git.RefResolvesToCommit(ctx, r.MainWorktree, base)
	if err != nil {
		return RemoveInfo{}, err
	}
	if !baseHasCommit {
		return info, nil
	}

	merged, err := git.IsAncestor(ctx, r.MainWorktree, branchRef, base)
	if err != nil {
		return RemoveInfo{}, err
	}

	info.BaseBranch = base
	info.HasBaseBranch = true
	info.MergedIntoBase = merged
	return info, nil
}

// RemoveWorktree removes a linked worktree identified by branch name or path,
// enforcing safety guards for main, locked, and dirty worktrees.
func (r *Repo) RemoveWorktree(ctx context.Context, opts RemoveOptions) (RemoveResult, error) {
	wt, err := r.FindWorktree(ctx, opts.Target, opts.WorkDir)
	if err != nil {
		return RemoveResult{}, err
	}

	if wt.Main {
		return RemoveResult{Worktree: wt}, ErrMainWorktree
	}

	if wt.Locked {
		return RemoveResult{Worktree: wt}, &WorktreeLockedError{
			Path:   wt.Path,
			Reason: wt.LockedReason,
		}
	}

	if !opts.Force {
		ws := r.WorktreeStatus(ctx, wt)
		if ws.Err != nil {
			return RemoveResult{Worktree: wt}, ws.Err
		}
		if ws.Staged > 0 || ws.Unstaged > 0 || ws.Untracked > 0 {
			return RemoveResult{Worktree: wt}, &WorktreeDirtyError{
				Path:      wt.Path,
				Staged:    ws.Staged,
				Unstaged:  ws.Unstaged,
				Untracked: ws.Untracked,
			}
		}
	}

	if err := git.RemoveWorktree(ctx, r.MainWorktree, wt.Path, opts.Force); err != nil {
		return RemoveResult{Worktree: wt}, err
	}

	result := RemoveResult{
		Worktree:        wt,
		WorktreeRemoved: true,
	}

	if opts.DeleteBranch {
		if wt.Detached || wt.Branch == "" {
			return result, &BranchDeleteError{
				Err: errors.New("worktree had a detached HEAD; no branch to delete"),
			}
		}
		deleteDir := r.WorktreeRoot
		if samePath(canonicalPath(wt.Path), canonicalPath(r.WorktreeRoot)) {
			deleteDir = r.MainWorktree
		}
		if err := git.DeleteBranch(ctx, deleteDir, wt.Branch); err != nil {
			return result, &BranchDeleteError{
				Branch: wt.Branch,
				Err:    err,
			}
		}
		result.BranchDeleted = true
	}

	return result, nil
}

// StaleWorktrees returns all worktrees marked stale (prunable) by git.
func (r *Repo) StaleWorktrees(ctx context.Context) ([]Worktree, error) {
	worktrees, err := r.ListWorktrees(ctx)
	if err != nil {
		return nil, err
	}

	var stale []Worktree
	for _, wt := range worktrees {
		if wt.Stale {
			stale = append(stale, wt)
		}
	}
	return stale, nil
}

// PruneWorktrees lists stale worktrees and, unless dryRun is true, prunes git's
// stale worktree records via `git worktree prune`.
func (r *Repo) PruneWorktrees(ctx context.Context, dryRun bool) ([]Worktree, error) {
	stale, err := r.StaleWorktrees(ctx)
	if err != nil {
		return nil, err
	}
	if !dryRun {
		if err := git.PruneWorktrees(ctx, r.MainWorktree); err != nil {
			return nil, err
		}
	}
	return stale, nil
}

func resolveLookupPath(target, wd string) string {
	p := filepath.FromSlash(target)
	if !filepath.IsAbs(p) {
		p = filepath.Join(wd, p)
	}
	return filepath.Clean(p)
}

func canonicalPath(p string) string {
	clean := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return filepath.Clean(resolved)
	}

	// Walk up until an existing ancestor can be resolved so stale worktree paths
	// inside symlinked parent directories still match git's canonical paths.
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

func samePath(a, b string) bool {
	if a == b {
		return true
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return false
}
