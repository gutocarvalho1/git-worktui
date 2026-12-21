# git-wt

A small, fast interactive terminal dashboard and scriptable CLI for Git worktrees, built on native `git`.

## Why git-wt?

`git-wt` sets itself apart from Worktrunk and similar worktree managers by staying small and focused:

- **Built on native `git`**: every repository operation runs your own `git` binary, so your Git configuration, hooks, and credential helpers work as expected.
- **Fast TUI + scriptable CLI**: inspect all worktrees for the current repository at a glance, go to a worktree, create, remove, force remove, or prune worktrees interactively or from scripts.
- **Intentionally minimal scope**: no lifecycle hooks (post-create setup, per-worktree ports, templating), no forge/PR/CI integration, and no AI summaries.

`git-wt` operates on the repository containing the current working directory from any of its worktrees. Because the executable is named `git-wt`, Git automatically exposes it as `git wt`.

Linux and macOS are fully supported. Windows builds and runs; PowerShell shell integration is best-effort.

## Install

Requires `git` to be available on your `PATH`.

### Homebrew (macOS and Linux)

```sh
brew install gutocarvalho1/tap/git-wt
```

### GitHub Releases

Download a prebuilt archive for `linux`, `darwin`, or `windows` (`amd64` or `arm64`) from [GitHub Releases](https://github.com/gutocarvalho1/git-wt/releases), extract the `git-wt` (or `git-wt.exe`) binary, and place it on your `PATH`.

### Go

```sh
go install github.com/gutocarvalho1/git-wt/cmd/git-wt@latest
```

## Usage

### Interactive TUI

Run `git wt` with no arguments to open the dashboard:

```sh
git wt
```

A child process cannot change its parent shell's working directory. The TUI therefore renders directly on `/dev/tty` (the console on Windows) and writes nothing to `stdout` unless you **go to** a worktree with `enter`, in which case it prints only the chosen worktree's path on `stdout`. All errors go to `stderr`.

That lets you go to a worktree with no shell setup:

```sh
cd "$(git wt)"
```

Quitting (`q`, `esc`, or `ctrl+c`) exits `0` without printing anything. If `git wt` is run without an interactive terminal, it writes an error to `stderr` and exits `1`.

Each row shows the branch (or `(detached)` / `(bare)`), path, working-tree counts (`+N` staged, `~N` unstaged, `?N` untracked, or `clean`), upstream divergence (`↑N` / `↓N`, `up to date`, or `no upstream`), flags (`main`, `locked`, `stale`), and the relative age and subject of the last commit. Status is computed concurrently, filled in asynchronously, and refreshed after every action, on `r`, and every 5 seconds while idle.

### Shell integration (`shell-init`)

`git wt shell-init <shell>` prints an optional `gwt` wrapper function for `bash`, `zsh`, `fish`, or `pwsh`:

- `gwt` (interactive TUI), `gwt new ...`, and `gwt path ...` capture the path printed on `stdout` and `cd` (`Set-Location` in PowerShell) into it when `git wt` succeeds with a non-empty path.
- All other commands (`gwt list`, `gwt rm`, `gwt prune`, `gwt help`, etc.) pass through directly to `git wt`.

Add the snippet for your shell to its configuration file:

**Bash** (`~/.bashrc`):

```bash
eval "$(git wt shell-init bash)"
```

**Zsh** (`~/.zshrc`):

```zsh
eval "$(git wt shell-init zsh)"
```

**Fish** (`~/.config/fish/config.fish`):

```fish
git wt shell-init fish | source
```

**PowerShell** (`$PROFILE`, best-effort):

```powershell
git wt shell-init pwsh | Out-String | Invoke-Expression
```

### CLI commands

All subcommands are non-interactive and never prompt.

#### `git wt list [--json]`

List all worktrees for the current repository with their status, upstream divergence, last commit, and flags (`main`, `locked`, `stale`).

Pass `--json` for machine-readable output: a JSON array of objects with `path`, `branch`, `head`, `main`, `locked`, `stale`, `staged`, `unstaged`, `untracked`, `ahead`, `behind`, `hasUpstream`, and `lastCommit` (`{"subject", "time"}` in RFC 3339 UTC, or `null`).

#### `git wt new <branch> [--base <ref>] [--path <dir>]`

Create a new linked worktree for `<branch>` and print only its path on `stdout`.

- By default, the linked worktree is created at `<worktree-home>/<branch-slug>`, where `<worktree-home>` is `../<repo>.worktrees` beside the main worktree (overridable via `wt.dir`), and `<branch-slug>` replaces `/`, `\`, whitespace, control characters, and Windows-unsafe characters (`:`, `*`, `?`, `"`, `<`, `>`, `|`) with `-` (for example, `feat/auth` becomes `feat-auth`).
- Pass `--path <dir>` to place the linked worktree in a specific directory (relative paths resolve against the current working directory).
- Refuses if the target directory already exists (never appends a suffix automatically) or if `<branch>` is already checked out in another worktree.
- Branch resolution:
  1. If a local branch `<branch>` already exists, check it out into the new linked worktree.
  2. Otherwise, if `--base <ref>` is specified, create `<branch>` from `<ref>`.
  3. Otherwise, if `<branch>` exists on a single remote (or matches `checkout.defaultRemote` when on multiple remotes), create a local branch tracking that remote branch. If it exists on multiple remotes without `checkout.defaultRemote`, refuse and ask for `--base <remote>/<branch>`.
  4. Otherwise, create `<branch>` from the resolved base branch (see [Configuration](#configuration)).

#### `git wt rm <branch|path> [--force] [--delete-branch]`

Remove a linked worktree identified by exact branch name or path (relative paths resolve against the current working directory).

- Always refuses to remove the main worktree.
- Always refuses to remove a locked worktree (run `git worktree unlock <path>` first; `--force` does not bypass locks).
- Refuses to remove a worktree with staged, unstaged, or untracked changes unless `--force` is passed to **force remove** it and discard those changes.
- Keeps the branch by default. Pass `--delete-branch` to also delete the branch after removing the worktree using `git branch -d` (safe delete only, never `-D`).

#### `git wt path <branch>`

Print the path of the worktree that has `<branch>` checked out (exact branch name match). Exits `1` if no worktree matches.

#### `git wt prune [--dry-run]`

List stale worktrees (records whose directory no longer exists) and clear Git's records for them with `git worktree prune`. Never touches directories that exist.

Pass `--dry-run` to print the stale worktrees without pruning them.

#### `git wt shell-init <bash|zsh|fish|pwsh>`

Print the `gwt` wrapper function for the given shell.

#### `git wt help`

Show usage information and available commands (`-h` / `--help` also works on the root command and every subcommand).

### Exit codes and `NO_COLOR`

- `0`: success (including quitting the TUI without choosing a worktree, or showing help)
- `1`: error (for example, running outside a Git repository, no interactive terminal, missing branch/worktree, or a safety guard refusal)
- `2`: usage error (unknown command, unknown flag, or invalid arguments)

Setting any non-empty `NO_COLOR` environment variable (per [no-color.org](https://no-color.org/)) or `TERM=dumb` disables ANSI colors in the TUI and renders plain text.

## TUI Keymap

### List view

| Key | Action |
| --- | --- |
| `j` / `↓` | Move selection down |
| `k` / `↑` | Move selection up |
| `Home` / `End` | Move to first / last worktree |
| `enter` | Go to selected worktree (prints path on `stdout`) |
| `n` | Open **New worktree** dialog |
| `d` | **Remove** selected linked worktree |
| `D` | **Force remove** selected linked worktree (discards uncommitted and untracked changes) |
| `p` | **Prune** stale worktrees |
| `e` | Open editor in selected worktree (`wt.editor` → `$VISUAL` → `$EDITOR`) |
| `s` | Open subshell in selected worktree (`$SHELL` / `/bin/sh` on Unix, `%COMSPEC%` / `cmd.exe` on Windows) |
| `r` | Refresh worktrees and status |
| `/` | Filter worktrees by branch, path, or last commit subject |
| `?` | Toggle help view (`?` or `esc` returns to the list; `q` quits) |
| `q` | Quit without printing |
| `esc` | Clear active filter if set; otherwise quit without printing |
| `ctrl+c` | Quit immediately without printing (from any view or dialog) |

### Filter mode (`/`)

| Key | Action |
| --- | --- |
| `↑` / `↓` | Move selection while filtering |
| `enter` | Apply filter and return to list navigation |
| `esc` | Clear filter and return to list view |

### New worktree dialog (`n`)

| Key | Action |
| --- | --- |
| `↑` / `↓` | Select from matching local and remote branch suggestions |
| `tab` | Accept the highlighted suggestion |
| `ctrl+b` | Toggle focus between **Branch** and **Base** to pick a different base branch |
| `enter` | Return to Branch (when focused on Base), or create the linked worktree |
| `g` / `enter` | Go to the existing worktree (when the entered branch is already checked out) |
| `esc` | Cancel |

### Remove / Force remove dialog (`d` / `D`)

Displays uncommitted and untracked counts, unpushed commit count against upstream, and whether the branch is merged into the base branch.

| Key | Action |
| --- | --- |
| `b` / `space` | Toggle deleting the branch (`git branch -d` only; unavailable on detached HEAD) |
| `y` / `enter` | Confirm remove / force remove |
| `n` / `esc` | Cancel |

### Prune dialog (`p`)

Lists the stale worktrees whose Git records will be cleared.

| Key | Action |
| --- | --- |
| `y` / `enter` | Confirm prune |
| `n` / `esc` | Cancel |

## Configuration

`git-wt` reads optional per-repository or global Git config keys:

### `wt.dir`

Overrides the **worktree home** where `git wt new` creates linked worktrees (default: `../<repo>.worktrees` beside the main worktree). Tilde expansion is handled by Git (`git config --type=path`). Relative paths are resolved against the main worktree.

```sh
git config wt.dir ~/worktrees/my-repo
```

### `wt.base`

Overrides the **base branch** used when creating a new branch. When `--base <ref>` is not passed, `git-wt` resolves the base branch in this order:

1. `git config wt.base`
2. `refs/remotes/origin/HEAD` (if it resolves to a commit)
3. Local `main`
4. Local `master`

If none of these exist, `git-wt` refuses and asks you to set `wt.base` or pass `--base <ref>`.

```sh
git config wt.base develop
```

### `wt.editor`

Overrides the editor command opened by `e` in the TUI. `git-wt` resolves the editor in this order:

1. `git config wt.editor`
2. `$VISUAL`
3. `$EDITOR`

Arguments and quoted executable paths are supported. The selected worktree's path is passed as the final argument with its directory set as the working directory.

```sh
git config wt.editor "code --wait"
```

## Known issues

- **Binary name collisions**: the `git-wt` binary name collides with [Worktrunk](https://github.com/max-sixty/worktrunk) on Winget and [`raisedadead/wt`](https://github.com/raisedadead/wt) on Homebrew. If you have either installed, ensure the binary you want appears first on your `PATH` or uninstall the conflicting package.
- **PowerShell**: `git wt shell-init pwsh` is best-effort.

## Contributing

Bug reports and discussions are welcome on GitHub Issues; external pull requests are not currently accepted. See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT. See [LICENSE](LICENSE).
