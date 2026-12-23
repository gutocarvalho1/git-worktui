package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gutocarvalho1/git-worktui/internal/git"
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
		return fmt.Sprintf("worktree %s is locked (%s); run \"git worktree unlock %s\" first", e.Path, e.Reason, e.Path)
	}
	return fmt.Sprintf("worktree %s is locked; run \"git worktree unlock %s\" first", e.Path, e.Path)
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
		return fmt.Sprintf("worktree %s has uncommitted or untracked changes (%s); pass --force to remove it anyway", e.Path, strings.Join(parts, ", "))
	}
	return fmt.Sprintf("worktree %s has uncommitted or untracked changes; pass --force to remove it anyway", e.Path)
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
	// DeletedHead is the abbreviated commit the deleted branch pointed at.
	DeletedHead string
}

// RemoveInfo holds the facts needed to guard or present a worktree removal.
type RemoveInfo struct {
	Worktree    Worktree
	Staged      int
	Unstaged    int
	Untracked   int
	HasUpstream bool
	Unpushed    int
	// Branch is the branch's state against the base branch.
	Branch BranchState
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

	for _, wt := range worktrees {
		if SamePath(candidateClean, wt.Path) {
			return wt, nil
		}
	}

	return Worktree{}, fmt.Errorf("%w: %s", ErrWorktreeNotFound, target)
}

// InspectRemove gathers working tree counts, unpushed commit count, and the
// branch's state against the base branch. A detached or unborn wt, or a
// repository with no base branch, is neither landed nor empty, without error.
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

	state, err := r.BranchState(ctx, ws.Branch)
	if err != nil {
		return RemoveInfo{}, err
	}
	info.Branch = state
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
	if SamePath(wt.Path, r.WorktreeRoot) {
		r.WorktreeRoot = r.MainWorktree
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
		head, err := r.deleteBranch(ctx, wt.Branch)
		if err != nil {
			return result, &BranchDeleteError{
				Branch: wt.Branch,
				Err:    err,
			}
		}
		result.BranchDeleted = true
		result.DeletedHead = head
	}

	return result, nil
}

// deleteBranch deletes branch and returns the abbreviated commit it pointed at.
// It asks git to delete safely first, and forces the deletion only when the
// branch is landed or empty, so that no work can be lost.
func (r *Repo) deleteBranch(ctx context.Context, branch string) (string, error) {
	ref := "refs/heads/" + branch
	tip, err := git.ResolveRef(ctx, r.MainWorktree, ref)
	if err != nil {
		// No such commit, as for an unborn branch: let git say why.
		return "", git.DeleteBranch(ctx, r.MainWorktree, branch)
	}
	head, err := git.ShortHash(ctx, r.MainWorktree, tip)
	if err != nil {
		return "", err
	}

	safeErr := git.DeleteBranch(ctx, r.MainWorktree, branch)
	if safeErr == nil {
		return head, nil
	}

	state, err := r.BranchState(ctx, branch)
	if err != nil {
		return "", errors.Join(safeErr, err)
	}
	if !state.NothingToLose() {
		if state.SquashUnchecked {
			return "", fmt.Errorf("%w (detecting squash merges needs git 2.38 or later)", safeErr)
		}
		return "", safeErr
	}
	// Delete only what was checked: the branch may have moved in the meantime.
	current, err := git.ResolveRef(ctx, r.MainWorktree, ref)
	if err != nil || current != state.Tip || current != tip {
		return "", safeErr
	}
	if err := git.ForceDeleteBranch(ctx, r.MainWorktree, branch); err != nil {
		return "", err
	}
	return head, nil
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
