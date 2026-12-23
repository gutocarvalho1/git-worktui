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

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/format"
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

	UpstreamGone bool   `json:"upstreamGone"`
	Base         string `json:"base"`
	BaseAhead    int    `json:"baseAhead"`
	BaseBehind   int    `json:"baseBehind"`
	Landed       bool   `json:"landed"`
	Empty        bool   `json:"empty"`
}

func runList(ctx context.Context, args []string, wd string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("git-worktui list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "output worktree statuses as JSON")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: git worktui list [--json]")
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitUsage
	}

	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "git-worktui list: unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		fs.Usage()
		return ExitUsage
	}

	repo, err := core.DiscoverRepo(ctx, wd)
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	statuses, err := repo.ListWorktreeStatuses(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	hasStatusErr := false
	for _, ws := range statuses {
		if ws.Err != nil {
			hasStatusErr = true
			fmt.Fprintf(stderr, "git-worktui: %s: %v\n", ws.Path, ws.Err)
		}
	}

	if *jsonOut {
		if hasStatusErr {
			return ExitError
		}
		if err := writeWorktreeJSON(stdout, statuses); err != nil {
			fmt.Fprintf(stderr, "git-worktui: %v\n", err)
			return ExitError
		}
		return ExitOK
	}

	if err := writeWorktreeTable(stdout, statuses, time.Now()); err != nil {
		fmt.Fprintf(stderr, "git-worktui: %v\n", err)
		return ExitError
	}

	if hasStatusErr {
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

			UpstreamGone: ws.UpstreamGone,
			Base:         ws.Base.Name,
			BaseAhead:    ws.Base.Ahead,
			BaseBehind:   ws.Base.Behind,
			Landed:       ws.Base.Landed,
			Empty:        ws.Base.Empty,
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
	if _, err := fmt.Fprintln(tw, "BRANCH\tPATH\tSTATUS\tBASE\tUPSTREAM\tLAST COMMIT\tFLAGS"); err != nil {
		return err
	}

	for _, ws := range statuses {
		branch := format.Branch(ws.Worktree)
		dirty := format.DirtyStatus(ws)
		base := format.Base(ws)
		upstream := format.Upstream(ws)
		lastCommit := format.LastCommit(ws, now)
		flags := format.Flags(ws.Worktree)

		if _, err := fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", branch, ws.Path, dirty, base, upstream, lastCommit, flags); err != nil {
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
