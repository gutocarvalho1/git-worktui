# Contributing to git-worktui

Thank you for your interest in `git-worktui`. Bug reports, ideas, documentation fixes, and code are all welcome.

## Issues

Use [GitHub Issues](https://github.com/gutocarvalho1/git-worktui/issues) for bug reports, usage questions, and feature ideas.

When reporting a bug, it helps to include:

- Your operating system and shell (for example, Linux with `bash`, macOS with `zsh`, or Windows with `pwsh`)
- The output of `git --version` and `git worktui --version`
- The command you ran and what happened versus what you expected

Please report security problems privately, as described in [SECURITY.md](SECURITY.md).

## Before you write code

- **Small fixes** (bugs, typos, documentation): open a pull request directly.
- **New features or behavior changes**: open an issue first, so we can agree on the approach before you spend time on it.

`git-worktui` is deliberately small. Lifecycle hooks and forge integration (pull request or CI status, AI summaries) are out of scope for v1; [ADR 0003](docs/adr/0003-v1-scope-excludes-hooks-and-forge.md) explains why.

## Development setup

You need `git` and the Go version listed in [`go.mod`](go.mod).

```sh
git clone https://github.com/gutocarvalho1/git-worktui.git
cd git-worktui
go build ./cmd/git-worktui
./git-worktui
```

Before opening a pull request, run:

```sh
go test ./...
golangci-lint run
```

The linter is [golangci-lint](https://golangci-lint.run/docs/welcome/install/) v2, which also checks formatting.

If you changed dependencies, also run `go mod tidy` and `go run ./tools/licenses`, and commit the updated files. CI runs the tests on Linux, macOS, and Windows.

### Where things are

| Path | Contents |
| --- | --- |
| `cmd/git-worktui` | Entry point |
| `internal/cli` | Subcommands, output, and exit codes |
| `internal/tui` | Interactive dashboard |
| `internal/core` | Worktree operations and safety guards |
| `internal/git` | Calls to the `git` binary |
| `internal/testrepo` | Helpers that create real Git repositories for tests |

[`GLOSSARY.md`](GLOSSARY.md) defines the terms used in the code and the interface, and [`docs/adr/`](docs/adr) records the main design decisions.

## Pull requests

- Keep each pull request to one change, and explain what it does and why. Link the issue if there is one.
- Add or update tests when behavior changes. Tests for Git operations use real temporary repositories; please don't mock `git`.
- Update the README when commands, keys, or configuration change.
- Title the pull request `<type>(<scope>): <Imperative message>`, for example `fix(cli): Handle paths with spaces`.
  - Types: `feat`, `fix`, `refactor`, `test`, `docs`, `ci`, `chore`
  - Scopes: `core`, `git`, `cli`, `tui`, `release`, `ci`, `docs`

Pull requests are squash-merged, so your individual commit messages don't need to follow this format. By contributing, you agree that your work is licensed under the project's [MIT License](LICENSE).
