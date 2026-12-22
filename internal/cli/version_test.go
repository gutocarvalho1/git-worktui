package cli_test

import (
	"bytes"
	"context"
	"regexp"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/cli"
)

func TestRunVersion(t *testing.T) {
	outsideRepo := t.TempDir()
	want := regexp.MustCompile(`^git-worktui \S+\n$`)

	for _, args := range [][]string{{"--version"}, {"version"}} {
		t.Run(args[0], func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := cli.Run(context.Background(), args, outsideRepo, &stdout, &stderr); code != cli.ExitOK {
				t.Fatalf("Run(%v) = %d, want %d; stderr: %s", args, code, cli.ExitOK, stderr.String())
			}
			if !want.MatchString(stdout.String()) {
				t.Errorf("stdout = %q, want match for %s", stdout.String(), want)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr = %q, want empty", stderr.String())
			}
		})
	}

	t.Run("version rejects extra arguments", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := cli.Run(context.Background(), []string{"version", "extra"}, outsideRepo, &stdout, &stderr); code != cli.ExitUsage {
			t.Errorf("Run(version extra) = %d, want %d", code, cli.ExitUsage)
		}
		if stdout.Len() != 0 {
			t.Errorf("stdout = %q, want empty", stdout.String())
		}
	})
}
