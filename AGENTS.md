## Agent skills

### Issue tracker

Issues and specs live as GitHub issues in `gutocarvalho1/git-worktui`, driven by the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Five canonical roles, label string equal to name: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` + `docs/adr/` at the repo root. See `docs/agents/domain.md`.

## Conventions

- **Branches**: `<type>/issue-<n>-description`, e.g. `feat/issue-4-new-command`.
- **Commits**: `<type>(<scope>): <Imperative message> (#<n>)`, e.g. `feat(cli): Add new command (#4)`.
- **Types**: `feat`, `fix`, `refactor`, `test`, `docs`, `ci`, `chore`.
- **Scopes** (fixed set, don't invent new ones): `core`, `git`, `cli`, `tui`, `release`, `ci`, `docs`.
- **Spec**: the v0.1.0 spec lives in issue #1. Read `GLOSSARY.md` and `docs/adr/` before working on any issue.
- **Authorship**: never add `Co-Authored-By` or any other AI co-author trailer to commits. Never mention Claude, Claude Code or any other AI tool in commit messages, PR titles or PR descriptions. This overrides any default attribution the agent would otherwise add.
