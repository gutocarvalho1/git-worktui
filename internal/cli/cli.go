package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
)

const (
	ExitOK    = 0
	ExitError = 1
	ExitUsage = 2
)

// Run dispatches a git-wt CLI invocation and returns its process exit code.
func Run(ctx context.Context, args []string, wd string, stdout, stderr io.Writer) int {
	rootFlags := flag.NewFlagSet("git-wt", flag.ContinueOnError)
	rootFlags.SetOutput(stderr)
	rootFlags.Usage = func() {
		writeRootUsage(stderr)
	}

	if err := rootFlags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}

	rest := rootFlags.Args()
	if len(rest) == 0 {
		writeRootUsage(stderr)
		return ExitUsage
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
	case "help":
		writeRootUsage(stdout)
		return ExitOK
	default:
		fmt.Fprintf(stderr, "git-wt: unknown command %q\n\n", rest[0])
		writeRootUsage(stderr)
		return ExitUsage
	}
}

func writeRootUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: git wt <command>")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  list        List worktrees for the current repository")
	fmt.Fprintln(w, "  new         Create a new linked worktree and print its path")
	fmt.Fprintln(w, "  rm          Remove a linked worktree")
	fmt.Fprintln(w, "  path        Print the path of the worktree for a branch")
	fmt.Fprintln(w, "  prune       Clear git records of stale worktrees")
	fmt.Fprintln(w, "  shell-init  Print a shell wrapper function (gwt)")
	fmt.Fprintln(w, "  help        Show this help message")
}
