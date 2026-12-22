package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/tui"
)

const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

// Run dispatches a git-worktui CLI invocation and returns its process exit code.
func Run(ctx context.Context, args []string, wd string, stdout, stderr io.Writer) int {
	rootFlags := flag.NewFlagSet("git-worktui", flag.ContinueOnError)
	rootFlags.SetOutput(stderr)
	rootFlags.Usage = func() {
		writeRootUsage(stderr)
	}
	showVersion := rootFlags.Bool("version", false, "print the version")

	if err := rootFlags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}

	if *showVersion {
		return writeVersion(stdout, stderr)
	}

	rest := rootFlags.Args()
	if len(rest) == 0 {
		return runTUI(ctx, wd, stdout, stderr)
	}

	switch rest[0] {
	case "list":
		return runList(ctx, rest[1:], wd, stdout, stderr)
	case "new":
		return runNew(ctx, rest[1:], wd, stdout, stderr)
	case "rm":
		return runRm(ctx, rest[1:], wd, stdout, stderr)
	case "path":
		return runPath(ctx, rest[1:], wd, stdout, stderr)
	case "prune":
		return runPrune(ctx, rest[1:], wd, stdout, stderr)
	case "shell-init":
		return runShellInit(rest[1:], stdout, stderr)
	case "version":
		return runVersion(rest[1:], stdout, stderr)
	case "help":
		writeRootUsage(stdout)
		return ExitOK
	default:
		fmt.Fprintf(stderr, "git-worktui: unknown command %q\n\n", rest[0])
		writeRootUsage(stderr)
		return ExitUsage
	}
}

func runTUI(ctx context.Context, wd string, stdout, stderr io.Writer) int {
	repo, err := core.DiscoverRepo(ctx, wd)
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	if err := tui.Run(ctx, repo, stdout); err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	return ExitOK
}

func writeRootUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: git worktui [command]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Run with no arguments to open the interactive TUI.")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  list        List worktrees for the current repository")
	fmt.Fprintln(w, "  new         Create a new linked worktree and print its path")
	fmt.Fprintln(w, "  rm          Remove a linked worktree")
	fmt.Fprintln(w, "  path        Print the path of the worktree for a branch")
	fmt.Fprintln(w, "  prune       Clear git records of stale worktrees")
	fmt.Fprintln(w, "  shell-init  Print a shell wrapper function (worktui)")
	fmt.Fprintln(w, "  version     Print the version (also --version)")
	fmt.Fprintln(w, "  help        Show this help message")
}
