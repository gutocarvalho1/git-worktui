package git

import "context"

// AddWorktree checks out an existing local branch into a new linked worktree at path.
func AddWorktree(ctx context.Context, dir, path, branch string) error {
	_, err := Run(ctx, dir, "worktree", "add", "--", path, branch)
	return err
}

// AddWorktreeTracking creates a new local branch tracking remoteRef in a linked worktree at path.
func AddWorktreeTracking(ctx context.Context, dir, path, branch, remoteRef string) error {
	_, err := Run(ctx, dir, "worktree", "add", "--track", "-b", branch, "--", path, remoteRef)
	return err
}

// AddWorktreeNewBranch creates a new local branch starting from base in a linked
// worktree at path without configuring base as an upstream tracking branch.
func AddWorktreeNewBranch(ctx context.Context, dir, path, branch, base string) error {
	_, err := Run(ctx, dir, "worktree", "add", "--no-track", "-b", branch, "--", path, base)
	return err
}
