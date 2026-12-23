# git-worktui

A Git worktree manager: an interactive terminal dashboard plus a few scriptable commands, for people who keep several worktrees open at once (often one per AI coding agent).

## Language

### Worktrees

**Worktree**:
A working directory attached to a repository, with its own checked-out branch (or detached HEAD), as created by `git worktree`.
_Avoid_: Workspace, checkout, clone

**Main worktree**:
The repository's original working directory, the one holding the real `.git` directory. It can't be removed.
_Avoid_: Primary, root worktree, master worktree

**Linked worktree**:
Any worktree other than the main worktree.
_Avoid_: Secondary worktree, child worktree

**Stale worktree**:
A worktree git still records but whose directory is missing. Git calls this "prunable".
_Avoid_: Dead, orphaned, broken worktree

**Worktree home**:
The directory where git-worktui creates new linked worktrees for a repository: `../<repo>.worktrees/` by default.
_Avoid_: Worktree root, worktrees dir, base path

**Branch slug**:
The filesystem-safe form of a branch name used as a worktree's directory name (`feat/x` becomes `feat-x`).
_Avoid_: Branch dir, safe name

**Base branch**:
The branch a new branch starts from when git-worktui creates a worktree for it; by default, the repository's default branch.
_Avoid_: Parent branch, source branch

### Branch states

**Landed**:
A branch whose content has reached the base branch, by a merge, rebase or squash. It stays landed if the base branch later edits or reverts that content.
_Avoid_: Merged (a squash has no merge commit), done, finished

**Empty**:
A branch that never had its own commits.
_Avoid_: New, fresh, unused

### Actions

**Remove**:
Deleting a linked worktree's directory and git's record of it. The branch stays unless the user explicitly asks to delete it too.
_Avoid_: Delete (reserved for branches), destroy

**Force remove**:
Removing a worktree that has uncommitted or untracked changes, which throws those changes away.
_Avoid_: Hard delete

**Prune**:
Clearing git's records of stale worktrees. It never touches a directory that exists.
_Avoid_: Clean, garbage-collect

**Go to**:
Moving the user's shell into a worktree's directory.
_Avoid_: Switch (that's `git switch`, which changes the branch in the current worktree), jump, cd
