# Force-delete a branch only when nothing would be lost

Deleting a branch tries `git branch -d` first. git refuses branches that landed by squash or rebase, and branches merged into a base branch that the main worktree's `HEAD` is behind. git-worktui then uses `git branch -D`, but only when its own check shows the branch is **landed** or **empty** against the resolved base branch, and never for the base branch or its local counterpart. This replaces the earlier rule of never using `-D`.

The check errs towards keeping the branch:

- Squash and rebase merges are detected with `git merge-tree` (git 2.38 or later): merging the branch must leave a tree unchanged, either the base's current one or that of any commit on the base's first-parent history since the fork. A conflict means not landed.
- Merge drivers are overridden during that check so that they report conflicts. An `ours` driver, or the built-in `union`, can drop the branch's changes and make unmerged work look merged.
- A deleted upstream proves nothing, since a pull request closed without merging looks the same.

Looking only at the base's current tree was rejected: once later commits edit the same lines, the merge conflicts. In this repository it found 2 of 8 squash-merged branches, against all 8 when looking back.

Whether a branch whose commits are all in the base is landed or empty comes from its reflog. Either way, deleting it loses nothing.

## Consequences

- A branch stays landed after the base branch reverts it, and can then be deleted. Its content remains in the base's history, and the deleted commit's hash is printed.
- A branch that has not landed costs one merge per base commit that touched its files since the fork.
- Commits that cancel each other out read as landed, so deleting that branch drops its history.
- Without a reflog (disabled, as by default in bare repositories, or expired) a merged branch reads as empty.
- A remote branch checked out without new commits and later merged with a merge commit reads as empty.
- The check writes loose objects to the repository, which `git gc` clears.
