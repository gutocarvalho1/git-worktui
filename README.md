# git-worktui

[![CI](https://github.com/gutocarvalho1/git-worktui/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/gutocarvalho1/git-worktui/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/gutocarvalho1/git-worktui)](https://github.com/gutocarvalho1/git-worktui/releases/latest)
[![Go version](https://img.shields.io/github/go-mod/go-version/gutocarvalho1/git-worktui)](go.mod)
[![License: MIT](https://img.shields.io/github/license/gutocarvalho1/git-worktui)](LICENSE)

A small, fast interactive terminal dashboard and scriptable CLI for Git worktrees, built on native `git`.

![Creating a worktree in the git-worktui dashboard and moving the shell into it](docs/assets/demo.gif)

## Why git-worktui?

`git-worktui` sets itself apart from Worktrunk and similar worktree managers by staying small and focused:

- **Built on native `git`**: every repository operation runs your own `git` binary, so your Git configuration, hooks, and credential helpers work as expected.
- **Fast TUI + scriptable CLI**: inspect all worktrees for the current repository at a glance, go to a worktree, create, remove, force remove, or prune worktrees interactively or from scripts.
- **Intentionally minimal scope**: no lifecycle hooks (post-create setup, per-worktree ports, templating), no forge/PR/CI integration, and no AI summaries.

`git-worktui` operates on the repository containing the current working directory from any of its worktrees. Because the executable is named `git-worktui`, Git automatically exposes it as `git worktui`.

Linux and macOS are fully supported. Windows builds and runs; PowerShell shell integration is best-effort.

## Install

Requires `git` to be available on your `PATH`.

### Homebrew (macOS and Linux)

```sh
brew install gutocarvalho1/tap/git-worktui
```

Installed from the [`gutocarvalho1/homebrew-tap`](https://github.com/gutocarvalho1/homebrew-tap) cask.

### Install script (Linux and macOS)

```sh
curl -fsSL https://raw.githubusercontent.com/gutocarvalho1/git-worktui/main/install.sh | sh
```

Installs the latest release to `~/.local/bin` without `sudo`, after verifying its checksum. Run it again to update. To read it first:

```sh
curl -fsSLO https://raw.githubusercontent.com/gutocarvalho1/git-worktui/main/install.sh
less install.sh
sh install.sh
```

Set `GIT_WORKTUI_INSTALL_DIR` to install somewhere else, or `GIT_WORKTUI_VERSION` to install a specific version.

### Scoop (Windows)

```powershell
scoop bucket add gutocarvalho1 https://github.com/gutocarvalho1/scoop-bucket
scoop install gutocarvalho1/git-worktui
```

### Debian, Ubuntu, and Fedora packages

Download the `.deb` or `.rpm` for your architecture from [GitHub Releases](https://github.com/gutocarvalho1/git-worktui/releases/latest), then install it from the download directory:

```sh
sudo apt install ./git-worktui_*_linux_amd64.deb   # Debian, Ubuntu
sudo dnf install ./git-worktui_*_linux_amd64.rpm   # Fedora
```

There is no package repository, so `apt upgrade` and `dnf upgrade` won't update it. Install the newer package to update.

### mise

```sh
mise use -g github:gutocarvalho1/git-worktui
```

By default, mise waits 24 hours before offering a new release.

### Go

```sh
go install github.com/gutocarvalho1/git-worktui/cmd/git-worktui@latest
```

### Manual download

Download a prebuilt archive for `linux`, `darwin`, or `windows` (`amd64` or `arm64`) from [GitHub Releases](https://github.com/gutocarvalho1/git-worktui/releases), extract the `git-worktui` (or `git-worktui.exe`) binary, and place it on your `PATH`.

## Usage

### Interactive TUI

Run `git worktui` with no arguments to open the dashboard:

```sh
git worktui
```

A child process cannot change its parent shell's working directory. The TUI therefore renders directly on `/dev/tty` (the console on Windows) and writes nothing to `stdout` unless you **go to** a worktree with `enter`, in which case it prints only the chosen worktree's path on `stdout`. All errors go to `stderr`.

That lets you go to a worktree with no shell setup:

```sh
cd "$(git worktui)"
```

Quitting (`q`, `esc`, or `ctrl+c`) exits `0` without printing anything. If `git worktui` is run without an interactive terminal, it writes an error to `stderr` and exits `1`.

Each row shows the branch (or `(detached)` / `(bare)`), path, working-tree counts (`+N` staged, `~N` unstaged, `?N` untracked, or `clean`), state against the base branch (see [below](#base-column)), upstream divergence (`↑N` / `↓N`, `up to date`, `no upstream`, or `gone` when the upstream branch was deleted), flags (`main`, `locked`, `stale`), and the relative age and subject of the last commit. Status is computed concurrently, filled in asynchronously, and refreshed after every action, on `r`, and every 5 seconds while idle.

### Shell integration (`shell-init`)

`git worktui shell-init <shell>` prints an optional `worktui` wrapper function for `bash`, `zsh`, `fish`, or `pwsh`:

- `worktui` (interactive TUI), `worktui new ...`, and `worktui path ...` capture the path printed on `stdout` and `cd` (`Set-Location` in PowerShell) into it when `git worktui` succeeds with a non-empty path.
- All other commands (`worktui list`, `worktui rm`, `worktui prune`, `worktui help`, etc.) pass through directly to `git worktui`.

Add the snippet for your shell to its configuration file:

**Bash** (`~/.bashrc`):

```bash
eval "$(git worktui shell-init bash)"
```

**Zsh** (`~/.zshrc`):

```zsh
eval "$(git worktui shell-init zsh)"
```

**Fish** (`~/.config/fish/config.fish`):

```fish
git worktui shell-init fish | source
```

**PowerShell** (`$PROFILE`, best-effort):

```powershell
git worktui shell-init pwsh | Out-String | Invoke-Expression
```

### Optional: `git wt` alias

If you want a shorter command, add a Git alias:

```sh
git config --global alias.wt worktui
```

`git wt`, `git wt list`, and every other subcommand then run `git worktui`. `git-worktui` never installs this alias itself, because several other tools provide a `git-wt` binary. If one of them is on your `PATH`, Git runs that binary instead of the alias.

### CLI commands

All subcommands are non-interactive and never prompt.

#### `git worktui list [--json]`

List all worktrees for the current repository with their status, state against the base branch, upstream divergence, last commit, and flags (`main`, `locked`, `stale`).

Pass `--json` for machine-readable output: a JSON array of objects with `path`, `branch`, `head`, `main`, `locked`, `stale`, `staged`, `unstaged`, `untracked`, `ahead`, `behind`, `hasUpstream`, `lastCommit` (`{"subject", "time"}` in RFC 3339 UTC, or `null`), `upstreamGone`, `base`, `baseAhead`, `baseBehind`, `landed`, and `empty`. `ahead` and `behind` count against the upstream; `baseAhead` and `baseBehind` count against `base`, the [base branch](#worktuibase). Where the [`BASE` column](#base-column) shows `-`, `base` is `""`, the counts are `0`, and `landed` and `empty` are `false`.

##### `BASE` column

The `BASE` column in `list` and the dashboard compares each worktree with the [base branch](#worktuibase):

- `landed`: the branch's content has reached the base branch.
- `empty`: the branch never had its own commits.
- `↑N ↓N`: commits ahead of and behind the base branch, when the branch is neither. A detached worktree always shows counts.
- `-`: there is nothing to compare: no base branch, the worktree is stale or bare or has no commits, or it is on the base branch itself.

[When a branch is deleted](#when-a-branch-is-deleted) describes `landed` and `empty` in detail. With git older than 2.38, a squash- or rebase-merged branch shows counts.

#### `git worktui new <branch> [--base <ref>] [--path <dir>]`

Create a new linked worktree for `<branch>` and print only its path on `stdout`.

- By default, the linked worktree is created at `<worktree-home>/<branch-slug>`, where `<worktree-home>` is `../<repo>.worktrees` beside the main worktree (overridable via `worktui.dir`), and `<branch-slug>` replaces `/`, `\`, whitespace, control characters, and Windows-unsafe characters (`:`, `*`, `?`, `"`, `<`, `>`, `|`) with `-` (for example, `feat/auth` becomes `feat-auth`).
- Pass `--path <dir>` to place the linked worktree in a specific directory (relative paths resolve against the current working directory).
- Refuses if the target directory already exists (never appends a suffix automatically) or if `<branch>` is already checked out in another worktree.
- Branch resolution:
  1. If a local branch `<branch>` already exists, check it out into the new linked worktree.
  2. Otherwise, if `--base <ref>` is specified, create `<branch>` from `<ref>`.
  3. Otherwise, if `<branch>` exists on a single remote, create a local branch tracking that remote branch. If it exists on multiple remotes, refuse and ask for `--base <remote>/<branch>`.
  4. Otherwise, create `<branch>` from the resolved base branch (see [Configuration](#configuration)).

#### `git worktui rm <branch|path> [--force] [--delete-branch]`

Remove a linked worktree identified by exact branch name or path (relative paths resolve against the current working directory).

- Always refuses to remove the main worktree.
- Always refuses to remove a locked worktree (run `git worktree unlock <path>` first; `--force` does not bypass locks).
- Refuses to remove a worktree with staged, unstaged, or untracked changes unless `--force` is passed to **force remove** it and discard those changes.
- Keeps the branch by default. Pass `--delete-branch` to also delete it after removing the worktree. It prints `Deleted branch <branch> (was <hash>)`; `git branch <branch> <hash>` restores it.

##### When a branch is deleted

`git-worktui` tries `git branch -d` first. If git refuses, it uses `git branch -D` only when nothing would be lost:

- The branch is **landed**: its content has reached the [base branch](#worktuibase), by a merge, rebase or squash. Detecting squash and rebase merges needs git 2.38 or later.
- The branch is **empty**: it never had its own commits.

The base branch and its local counterpart are never force-deleted. A branch stays landed if the base branch later edits or **reverts** its content, so to re-apply reverted work from the branch, don't delete it. A branch may read as not landed if your copy of the base branch is out of date (`git fetch`). A branch whose commits cancel each other out reads as landed.

#### `git worktui path <branch>`

Print the path of the worktree that has `<branch>` checked out (exact branch name match). Exits `1` if no worktree matches.

#### `git worktui prune [--dry-run]`

List stale worktrees (records whose directory no longer exists) and clear Git's records for them with `git worktree prune`. Never touches directories that exist.

Pass `--dry-run` to print the stale worktrees without pruning them.

#### `git worktui shell-init <bash|zsh|fish|pwsh>`

Print the `worktui` wrapper function for the given shell.

#### `git worktui help`

Show usage information and available commands. `git worktui -h` does the same, and every subcommand accepts `-h` or `--help`.

Git handles `git worktui --help` itself by looking for a manual page, which `git-worktui` doesn't have. Use `git worktui -h` or `git-worktui --help` instead.

#### `git worktui version`

Print the installed version. `git worktui --version` does the same.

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
| `enter` | Go to selected worktree (prints path on `stdout`) |
| `n` | Open **New worktree** dialog |
| `d` | **Remove** selected linked worktree |
| `D` | **Force remove** selected linked worktree (discards uncommitted and untracked changes) |
| `p` | **Prune** stale worktrees |
| `e` | Open editor in selected worktree (`worktui.editor` → `$VISUAL` → `$EDITOR`) |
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

Displays uncommitted and untracked counts, unpushed commit count against upstream, and whether the branch is landed in the base branch or empty.

| Key | Action |
| --- | --- |
| `b` / `space` | Toggle deleting the branch ([when nothing would be lost](#when-a-branch-is-deleted); unavailable on detached HEAD) |
| `y` / `enter` | Confirm remove / force remove |
| `n` / `esc` | Cancel |

### Prune dialog (`p`)

Lists the stale worktrees whose Git records will be cleared.

| Key | Action |
| --- | --- |
| `y` / `enter` | Confirm prune |
| `n` / `esc` | Cancel |

## Configuration

`git-worktui` reads optional per-repository or global Git config keys:

### `worktui.dir`

Overrides the **worktree home** where `git worktui new` creates linked worktrees (default: `../<repo>.worktrees` beside the main worktree). Tilde expansion is handled by Git (`git config --type=path`). Relative paths are resolved against the main worktree.

```sh
git config worktui.dir ~/worktrees/my-repo
```

### `worktui.base`

Overrides the **base branch** used when creating a new branch. When `--base <ref>` is not passed, `git-worktui` resolves the base branch in this order:

1. `git config worktui.base`
2. `refs/remotes/origin/HEAD` (if it resolves to a commit)
3. Local `main`
4. Local `master`

If none of these exist, `git-worktui` refuses and asks you to set `worktui.base` or pass `--base <ref>`.

```sh
git config worktui.base develop
```

### `worktui.editor`

Overrides the editor command opened by `e` in the TUI. `git-worktui` resolves the editor in this order:

1. `git config worktui.editor`
2. `$VISUAL`
3. `$EDITOR`

Arguments and quoted executable paths are supported. The selected worktree's path is passed as the final argument with its directory set as the working directory.

```sh
git config worktui.editor "code --wait"
```

## Known issues

- **PowerShell**: `git worktui shell-init pwsh` is best-effort.

## Contributing

Bug reports, ideas, and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for the development setup and guidelines.

## Acknowledgements

The TUI is built with [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles), and [Lip Gloss](https://github.com/charmbracelet/lipgloss) by [Charm](https://charm.land). Drawing on the terminal while printing only the selection on `stdout` follows the example of [fzf](https://github.com/junegunn/fzf).

## License

MIT. See [LICENSE](LICENSE). Notices for the third-party software included in release binaries are in [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).
