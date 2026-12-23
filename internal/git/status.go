package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Status holds parsed working tree and upstream tracking counts from
// `git status --porcelain=v2 --branch`.
type Status struct {
	Staged      int
	Unstaged    int
	Untracked   int
	HasUpstream bool
	// UpstreamGone reports that an upstream is configured but its branch no
	// longer exists.
	UpstreamGone bool
	Ahead        int
	Behind       int
}

// Commit holds the subject and UTC timestamp of a Git commit.
type Commit struct {
	Subject string
	Time    time.Time
}

// GetStatus runs `git status --porcelain=v2 --branch` in dir and parses the result.
func GetStatus(ctx context.Context, dir string) (Status, error) {
	out, err := Run(ctx, dir, "status", "--porcelain=v2", "--branch")
	if err != nil {
		return Status{}, err
	}
	return ParseStatus(out)
}

// LastCommit runs `git log -1` in dir and returns the latest commit's subject and
// UTC commit timestamp. If HEAD is unborn (no commits yet), it returns (nil, nil).
func LastCommit(ctx context.Context, dir string) (*Commit, error) {
	out, err := Run(ctx, dir, "log", "-1", "--format=%cI%n%s")
	if err != nil {
		if isUnbornHead(ctx, dir, err) {
			return nil, nil
		}
		return nil, err
	}
	return ParseLastCommit(out)
}

func isUnbornHead(ctx context.Context, dir string, err error) bool {
	var cmdErr *CommandError
	if !errors.As(err, &cmdErr) || cmdErr.ExitCode != 128 {
		return false
	}
	if strings.Contains(strings.ToLower(cmdErr.Stderr), "does not have any commits yet") {
		return true
	}
	// Locale-independent fallback: HEAD is a symbolic ref that resolves to no commit object.
	if _, symErr := Run(ctx, dir, "symbolic-ref", "--quiet", "HEAD"); symErr == nil {
		if _, revErr := Run(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD"); revErr != nil {
			return true
		}
	}
	return false
}

// ParseLastCommit parses the output of `git log -1 --format=%cI%n%s`.
func ParseLastCommit(output string) (*Commit, error) {
	normalized := strings.ReplaceAll(output, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		return nil, nil
	}

	tsLine, rest, _ := strings.Cut(normalized, "\n")
	ts, err := time.Parse(time.RFC3339, strings.TrimSpace(tsLine))
	if err != nil {
		return nil, fmt.Errorf("parse commit timestamp %q: %w", tsLine, err)
	}

	subject := strings.TrimRight(rest, "\n")
	return &Commit{
		Subject: subject,
		Time:    ts.UTC(),
	}, nil
}

// ParseStatus parses the output of `git status --porcelain=v2 --branch`.
func ParseStatus(output string) (Status, error) {
	normalized := strings.ReplaceAll(output, "\r\n", "\n")
	if strings.TrimSpace(normalized) == "" {
		return Status{}, nil
	}

	var status Status
	var upstreamConfigured, unborn bool

	for _, line := range strings.Split(normalized, "\n") {
		if line == "" {
			continue
		}

		switch {
		case strings.HasPrefix(line, "# "):
			upstreamConfigured = upstreamConfigured || strings.HasPrefix(line, "# branch.upstream ")
			unborn = unborn || line == "# branch.oid (initial)"
			if err := parseStatusHeader(line, &status); err != nil {
				return Status{}, err
			}
		case strings.HasPrefix(line, "1 "), strings.HasPrefix(line, "2 "):
			xy, err := parseXY(line)
			if err != nil {
				return Status{}, err
			}
			if xy[0] != '.' {
				status.Staged++
			}
			if xy[1] != '.' {
				status.Unstaged++
			}
		case strings.HasPrefix(line, "u "):
			if _, err := parseXY(line); err != nil {
				return Status{}, err
			}
			status.Unstaged++
		case strings.HasPrefix(line, "? "):
			status.Untracked++
		case strings.HasPrefix(line, "! "):
			// Ignored files are not counted.
		default:
			return Status{}, fmt.Errorf("unexpected git status line: %q", line)
		}
	}

	// git omits "# branch.ab" when the upstream branch is gone. Before the first
	// commit it may also be missing because the upstream never existed.
	status.UpstreamGone = upstreamConfigured && !status.HasUpstream && !unborn

	return status, nil
}

func parseXY(line string) (string, error) {
	fields := strings.Fields(line)
	if len(fields) < 2 || len(fields[1]) != 2 {
		return "", fmt.Errorf("malformed status entry XY field: %q", line)
	}
	return fields[1], nil
}

func parseStatusHeader(line string, status *Status) error {
	// Only "# branch.ab" indicates an active (non-gone) upstream ref.
	if strings.HasPrefix(line, "# branch.ab ") {
		rest := strings.TrimPrefix(line, "# branch.ab ")
		fields := strings.Fields(rest)
		if len(fields) != 2 || !strings.HasPrefix(fields[0], "+") || !strings.HasPrefix(fields[1], "-") {
			return fmt.Errorf("malformed branch.ab header: %q", line)
		}
		ahead, err := strconv.Atoi(strings.TrimPrefix(fields[0], "+"))
		if err != nil || ahead < 0 {
			return fmt.Errorf("invalid ahead count in %q", line)
		}
		behind, err := strconv.Atoi(strings.TrimPrefix(fields[1], "-"))
		if err != nil || behind < 0 {
			return fmt.Errorf("invalid behind count in %q", line)
		}
		status.HasUpstream = true
		status.Ahead = ahead
		status.Behind = behind
	}
	return nil
}
