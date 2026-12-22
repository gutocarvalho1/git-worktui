package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/format"
)

func runPrune(ctx context.Context, args []string, wd string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("git-worktui prune", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "list stale worktrees without pruning them")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: git worktui prune [--dry-run]")
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}

	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "git-worktui prune: unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		fs.Usage()
		return ExitUsage
	}

	repo, err := core.DiscoverRepo(ctx, wd)
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	stale, err := repo.PruneWorktrees(ctx, *dryRun)
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	if err := writeStaleWorktrees(stdout, stale); err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	return ExitOK
}

func writeStaleWorktrees(w io.Writer, stale []core.Worktree) error {
	if len(stale) == 0 {
		return nil
	}

	var buf bytes.Buffer
	tw := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	for _, wt := range stale {
		if _, err := fmt.Fprintf(tw, "%s\t%s\n", format.Branch(wt), wt.Path); err != nil {
			return err
		}
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	for _, line := range lines {
		if _, err := fmt.Fprintln(w, strings.TrimRight(line, " ")); err != nil {
			return err
		}
	}
	return nil
}
