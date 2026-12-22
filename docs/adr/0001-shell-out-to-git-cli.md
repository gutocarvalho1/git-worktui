# Shell out to the git CLI instead of using go-git

git-worktui runs the user's `git` binary (with `--porcelain` output where git offers it) for every repository operation, rather than linking a Go Git library such as go-git. go-git's worktree support is incomplete and can behave differently from real git, while the user's own `git` already respects their config, hooks and credential helpers. The cost is a runtime dependency on `git` being on PATH, which every user of a worktree manager already has.
