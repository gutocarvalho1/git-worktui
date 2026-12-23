package core

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/gutocarvalho1/git-worktui/internal/git"
)

// gitVersion is a variable so tests can stand in for an older git.
var gitVersion = git.Version

// BranchState describes a local branch relative to the base branch.
type BranchState struct {
	// Base is the resolved base branch, or "" if none could be determined.
	Base string
	// Tip is the commit the branch pointed at when it was checked.
	Tip string
	// IsBase reports that the branch is the base branch or its local counterpart.
	IsBase bool
	// Landed reports that the branch's content is, or has been, in the base
	// branch.
	Landed bool
	// Empty reports that the branch never had its own commits.
	Empty bool
	// SquashUnchecked reports that git is too old to detect squash merges.
	SquashUnchecked bool
}

// NothingToLose reports whether deleting the branch would lose no work.
func (s BranchState) NothingToLose() bool {
	return s.Landed || s.Empty
}

// BranchState reports whether branch has landed in the base branch or is empty.
// A branch with no commit, or a repository with no base branch, yields a state
// that is neither.
func (r *Repo) BranchState(ctx context.Context, branch string) (BranchState, error) {
	var state BranchState
	dir := r.MainWorktree
	ref := "refs/heads/" + branch

	exists, err := git.RefResolvesToCommit(ctx, dir, ref)
	if err != nil || !exists {
		return state, err
	}
	if state.Tip, err = git.ResolveRef(ctx, dir, ref); err != nil {
		return BranchState{}, err
	}

	base, err := r.ResolveBaseBranch(ctx, "")
	if err != nil {
		if errors.Is(err, ErrNoBaseBranch) {
			return state, nil
		}
		return BranchState{}, err
	}
	exists, err = git.RefResolvesToCommit(ctx, dir, base)
	if err != nil || !exists {
		return state, err
	}
	state.Base = base

	if state.IsBase, err = r.isBaseBranch(ctx, branch, base); err != nil || state.IsBase {
		return state, err
	}

	merged, err := git.IsAncestor(ctx, dir, state.Tip, base)
	if err != nil {
		return BranchState{}, err
	}
	if merged {
		own, err := r.hasOwnCommits(ctx, ref)
		if err != nil {
			return BranchState{}, err
		}
		state.Landed = own
		state.Empty = !own
		return state, nil
	}

	major, minor, err := gitVersion(ctx, dir)
	if err != nil {
		return BranchState{}, err
	}
	if major < 2 || (major == 2 && minor < 38) {
		state.SquashUnchecked = true
		return state, nil
	}
	landed, err := git.ContentWasIn(ctx, dir, base, state.Tip)
	if ctx.Err() != nil {
		return BranchState{}, ctx.Err()
	}
	// A merge git cannot carry out proves nothing, so the branch is not landed.
	state.Landed = err == nil && landed
	return state, nil
}

// isBaseBranch reports whether branch is base itself or, when base is a
// remote-tracking branch, the local branch of the same name.
func (r *Repo) isBaseBranch(ctx context.Context, branch, base string) (bool, error) {
	full, err := git.SymbolicFullName(ctx, r.MainWorktree, base)
	if err != nil {
		return false, err
	}
	if name, ok := strings.CutPrefix(full, "refs/heads/"); ok {
		return name == branch, nil
	}
	if !strings.HasPrefix(full, "refs/remotes/") {
		return false, nil
	}

	_, remotes, err := git.ListBranches(ctx, r.MainWorktree)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(remotes, func(b git.BranchRef) bool {
		return b.FullRef == full && b.Name == branch
	}), nil
}

// hasOwnCommits reports whether the reflog of ref shows commits made on the
// branch that it still contains or has since rebased. Without that evidence,
// for example when the reflog is disabled or expired, it reports false.
func (r *Repo) hasOwnCommits(ctx context.Context, ref string) (bool, error) {
	entries, err := git.Reflog(ctx, r.MainWorktree, ref)
	if err != nil {
		return false, err
	}

	var own []string
	for _, e := range entries {
		switch {
		case isCommitEntry(e.Message):
			own = append(own, e.Hash)
		case strings.HasPrefix(e.Message, "reset:"), strings.HasPrefix(e.Message, "branch: Reset to"):
			// A reset throws away the commits it leaves behind.
			kept := own[:0]
			for _, hash := range own {
				ok, err := git.IsAncestor(ctx, r.MainWorktree, hash, e.Hash)
				if err != nil {
					return false, err
				}
				if ok {
					kept = append(kept, hash)
				}
			}
			own = kept
		}
	}
	return len(own) > 0, nil
}

// isCommitEntry reports whether a reflog message records a new commit, as
// opposed to the branch moving to commits that already existed.
func isCommitEntry(message string) bool {
	if strings.HasSuffix(message, ": fast-forward") {
		return false
	}
	// A merge without conflicts is logged under the command that ran it, such
	// as "merge other: " or "pull: ".
	if strings.Contains(message, ": Merge made by ") {
		return true
	}
	for _, prefix := range []string{"commit:", "commit (", "cherry-pick:", "revert:", "am:"} {
		if strings.HasPrefix(message, prefix) {
			return true
		}
	}
	return false
}
