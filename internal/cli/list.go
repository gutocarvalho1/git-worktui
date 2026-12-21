package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/gutocarvalho1/git-wt/internal/core"
)

type jsonCommit struct {
	Subject string `json:"subject"`
	Time    string `json:"time"`
}

type jsonWorktree struct {
	Path        string      `json:"path"`
	Branch      string      `json:"branch"`
	Head        string      `json:"head"`
	Main        bool        `json:"main"`
	Locked      bool        `json:"locked"`
	Stale       bool        `json:"stale"`
	Staged      int         `json:"staged"`
	Unstaged    int         `json:"unstaged"`
	Untracked   int         `json:"untracked"`
	Ahead       int         `json:"ahead"`
	Behind      int         `json:"behind"`
	HasUpstream bool        `json:"hasUpstream"`
	LastCommit  *jsonCommit `json:"lastCommit"`
}

func runList(ctx context.Context, args []string, wd string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("git-wt list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "output worktree statuses as JSON")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: git wt list [--json]")
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}

	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "git-wt list: unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		fs.Usage()
		return ExitUsage
	}

	repo, err := core.DiscoverRepo(ctx, wd)
	if err != nil {
		fmt.Fprintf(stderr, "git-wt: %v\n", err)
		return ExitError
	}

	statuses, err := repo.ListWorktreeStatuses(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "git-wt: %v\n", err)
		return ExitError
	}

	for _, ws := range statuses {
		if ws.Err != nil {
			fmt.Fprintf(stderr, "git-wt: %s: %v\n", ws.Path, ws.Err)
		}
	}

	if *jsonOut {
		if err := writeWorktreeJSON(stdout, statuses); err != nil {
			fmt.Fprintf(stderr, "git-wt: %v\n", err)
			return ExitError
		}
		return ExitOK
	}

	if err := writeWorktreeTable(stdout, statuses, time.Now()); err != nil {
		fmt.Fprintf(stderr, "git-wt: %v\n", err)
		return ExitError
	}

	return ExitOK
}

func writeWorktreeJSON(w io.Writer, statuses []core.WorktreeStatus) error {
	items := make([]jsonWorktree, 0, len(statuses))
	for _, ws := range statuses {
		var lc *jsonCommit
		if ws.LastCommit != nil {
			lc = &jsonCommit{
				Subject: ws.LastCommit.Subject,
				Time:    ws.LastCommit.Time.UTC().Format(time.RFC3339),
			}
		}
		items = append(items, jsonWorktree{
			Path:        ws.Path,
			Branch:      ws.Branch,
			Head:        ws.Head,
			Main:        ws.Main,
			Locked:      ws.Locked,
			Stale:       ws.Stale,
			Staged:      ws.Staged,
			Unstaged:    ws.Unstaged,
			Untracked:   ws.Untracked,
			Ahead:       ws.Ahead,
			Behind:      ws.Behind,
			HasUpstream: ws.HasUpstream,
			LastCommit:  lc,
		})
	}

	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(items)
}

func writeWorktreeTable(w io.Writer, statuses []core.WorktreeStatus, now time.Time) error {
	var buf bytes.Buffer
	tw := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "BRANCH\tPATH\tSTATUS\tUPSTREAM\tLAST COMMIT\tFLAGS"); err != nil {
		return err
	}

	for _, ws := range statuses {
		branch := formatBranch(ws.Worktree)
		dirty := formatDirtyStatus(ws)
		upstream := formatUpstream(ws)
		lastCommit := formatLastCommit(ws, now)
		flags := formatFlags(ws.Worktree)

		if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", branch, ws.Path, dirty, upstream, lastCommit, flags); err != nil {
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

func formatBranch(wt core.Worktree) string {
	switch {
	case wt.Detached:
		return "(detached)"
	case wt.Bare:
		return "(bare)"
	case wt.Branch == "":
		return "-"
	default:
		return wt.Branch
	}
}

func formatDirtyStatus(ws core.WorktreeStatus) string {
	if ws.Stale || ws.Bare {
		return "-"
	}
	if ws.Err != nil {
		return "error"
	}

	var parts []string
	if ws.Staged > 0 {
		parts = append(parts, fmt.Sprintf("+%d", ws.Staged))
	}
	if ws.Unstaged > 0 {
		parts = append(parts, fmt.Sprintf("~%d", ws.Unstaged))
	}
	if ws.Untracked > 0 {
		parts = append(parts, fmt.Sprintf("?%d", ws.Untracked))
	}
	if len(parts) == 0 {
		return "clean"
	}
	return strings.Join(parts, " ")
}

func formatUpstream(ws core.WorktreeStatus) string {
	if ws.Stale || ws.Bare || ws.Err != nil {
		return "-"
	}
	if !ws.HasUpstream {
		return "no upstream"
	}
	if ws.Ahead == 0 && ws.Behind == 0 {
		return "up to date"
	}

	var parts []string
	if ws.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("↑%d", ws.Ahead))
	}
	if ws.Behind > 0 {
		parts = append(parts, fmt.Sprintf("↓%d", ws.Behind))
	}
	return strings.Join(parts, " ")
}

func formatLastCommit(ws core.WorktreeStatus, now time.Time) string {
	if ws.LastCommit == nil {
		return "-"
	}
	age := formatRelativeAge(now, ws.LastCommit.Time)
	if ws.LastCommit.Subject == "" {
		return age
	}
	return age + " " + ws.LastCommit.Subject
}

func formatRelativeAge(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo ago", int(d/(30*24*time.Hour)))
	default:
		return fmt.Sprintf("%dy ago", int(d/(365*24*time.Hour)))
	}
}

func formatFlags(wt core.Worktree) string {
	var flags []string
	if wt.Main {
		flags = append(flags, "main")
	}
	if wt.Locked {
		flags = append(flags, "locked")
	}
	if wt.Stale {
		flags = append(flags, "stale")
	}
	return strings.Join(flags, ",")
}
