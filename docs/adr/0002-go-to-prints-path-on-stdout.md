# Go to prints the chosen path on stdout; the TUI draws on the terminal

A child process can't change its parent shell's working directory. So the TUI draws on `/dev/tty` (on Windows, the console) and prints the chosen worktree's path on stdout, the way fzf does. That makes `cd "$(git worktui)"` work with no setup, and `git worktui shell-init <shell>` prints an optional wrapper function that does the `cd` for you. Opening a subshell is offered as a secondary action, not the main mechanism, because it nests shells.

## Consequences

- Nothing except the chosen path may be written to stdout while the TUI runs. Logs and errors go to stderr.
