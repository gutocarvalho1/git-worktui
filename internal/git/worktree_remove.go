package git

import (
	"context"
	"errors"
)

// RemoveWorktree removes the linked worktree at path via `git worktree remove`.
// When force is true, a single `--force` flag is passed so dirty worktrees can be
// removed while locked worktrees are still refused by git.
func RemoveWorktree(ctx context.Context, repoDir, path string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, "--", path)
	_, err := Run(ctx, repoDir, args...)
	return err
}

// DeleteBranch deletes a local branch via `git branch -d` (never `-D`).
func DeleteBranch(ctx context.Context, repoDir, branch string) error {
	_, err := Run(ctx, repoDir, "branch", "-d", "--", branch)
	return err
}

// PruneWorktrees removes stale worktree administrative records via `git worktree prune`.
func PruneWorktrees(ctx context.Context, repoDir string) error {
	_, err := Run(ctx, repoDir, "worktree", "prune")
	return err
}

// IsAncestor reports whether ancestor is an ancestor commit of descendant via
// `git merge-base --is-ancestor`. Exit 0 returns true, exit 1 returns false,
// and any other exit returns an error.
func IsAncestor(ctx context.Context, repoDir, ancestor, descendant string) (bool, error) {
	_, err := Run(ctx, repoDir, "merge-base", "--is-ancestor", ancestor, descendant)
	if err != nil {
		var cmdErr *CommandError
		if errors.As(err, &cmdErr) && cmdErr.ExitCode == 1 {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
