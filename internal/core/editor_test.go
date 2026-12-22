package core_test

import (
	"context"
	"errors"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

func TestParseCommand(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		wantName string
		wantArgs []string
		wantErr  bool
	}{
		{
			name:     "simple binary",
			raw:      "vim",
			wantName: "vim",
		},
		{
			name:     "binary with flags",
			raw:      "code --wait -n",
			wantName: "code",
			wantArgs: []string{"--wait", "-n"},
		},
		{
			name:     "double-quoted path with spaces and args",
			raw:      `"/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code" --wait`,
			wantName: "/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code",
			wantArgs: []string{"--wait"},
		},
		{
			name:     "double-quoted Windows path preserves backslashes",
			raw:      `"C:\Program Files\Microsoft VS Code\bin\code.cmd" --wait`,
			wantName: `C:\Program Files\Microsoft VS Code\bin\code.cmd`,
			wantArgs: []string{"--wait"},
		},
		{
			name:     "single-quoted executable and quoted flag value",
			raw:      `'my editor' --title="git worktree"`,
			wantName: "my editor",
			wantArgs: []string{"--title=git worktree"},
		},
		{
			name:     "escaped double quote inside double quotes",
			raw:      `myed --msg="say \"hi\""`,
			wantName: "myed",
			wantArgs: []string{`--msg=say "hi"`},
		},
		{
			name:    "whitespace only fails",
			raw:     "   \t  ",
			wantErr: true,
		},
		{
			name:    "empty quoted command name fails",
			raw:     `"" --wait`,
			wantErr: true,
		},
		{
			name:    "unterminated double quote fails",
			raw:     `"code --wait`,
			wantErr: true,
		},
		{
			name:    "unterminated single quote fails",
			raw:     `'code --wait`,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := core.ParseCommand(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseCommand(%q) = %+v, want error", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseCommand(%q) unexpected error: %v", tc.raw, err)
			}
			if got.Name != tc.wantName {
				t.Errorf("Name = %q, want %q", got.Name, tc.wantName)
			}
			if !reflect.DeepEqual(got.Args, tc.wantArgs) {
				t.Errorf("Args = %#v, want %#v", got.Args, tc.wantArgs)
			}
		})
	}
}

func TestResolveEditor_PrecedenceAndErrors(t *testing.T) {
	ctx := context.Background()

	t.Run("worktui.editor beats VISUAL and EDITOR", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "config", "worktui.editor", "code --wait")
		t.Setenv("VISUAL", "nvim -p")
		t.Setenv("EDITOR", "vim")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		got, err := repo.ResolveEditor(ctx)
		if err != nil {
			t.Fatalf("ResolveEditor: %v", err)
		}
		if got.Name != "code" || !reflect.DeepEqual(got.Args, []string{"--wait"}) {
			t.Errorf("ResolveEditor = %+v, want code --wait", got)
		}
	})

	t.Run("VISUAL beats EDITOR when worktui.editor is unset or blank", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "config", "worktui.editor", "   ")
		t.Setenv("VISUAL", "nvim -p")
		t.Setenv("EDITOR", "vim")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		got, err := repo.ResolveEditor(ctx)
		if err != nil {
			t.Fatalf("ResolveEditor: %v", err)
		}
		if got.Name != "nvim" || !reflect.DeepEqual(got.Args, []string{"-p"}) {
			t.Errorf("ResolveEditor = %+v, want nvim -p", got)
		}
	})

	t.Run("EDITOR used when worktui.editor and VISUAL are unset", func(t *testing.T) {
		tr := testrepo.New(t)
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", "vi")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		got, err := repo.ResolveEditor(ctx)
		if err != nil {
			t.Fatalf("ResolveEditor: %v", err)
		}
		if got.Name != "vi" || len(got.Args) != 0 {
			t.Errorf("ResolveEditor = %+v, want vi with no args", got)
		}
	})

	t.Run("returns ErrNoEditor when none are configured", func(t *testing.T) {
		tr := testrepo.New(t)
		t.Setenv("VISUAL", "")
		t.Setenv("EDITOR", "")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		_, err = repo.ResolveEditor(ctx)
		if !errors.Is(err, core.ErrNoEditor) {
			t.Fatalf("ResolveEditor error = %v, want ErrNoEditor", err)
		}
		if !strings.Contains(err.Error(), "worktui.editor") {
			t.Errorf("ErrNoEditor message %q should mention worktui.editor", err.Error())
		}
	})

	t.Run("invalid quoting in worktui.editor returns parse error", func(t *testing.T) {
		tr := testrepo.New(t)
		tr.Git(tr.Root, "config", "worktui.editor", `"unclosed --wait`)
		t.Setenv("VISUAL", "vim")

		repo, err := core.DiscoverRepo(ctx, tr.Root)
		if err != nil {
			t.Fatalf("DiscoverRepo: %v", err)
		}

		_, err = repo.ResolveEditor(ctx)
		if err == nil {
			t.Fatal("expected error for invalid worktui.editor quoting, got nil")
		}
		if errors.Is(err, core.ErrNoEditor) {
			t.Errorf("expected parse error, not ErrNoEditor: %v", err)
		}
	})
}

func TestResolveShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Setenv("COMSPEC", `C:\Windows\System32\cmd.exe`)
		if got := core.ResolveShell(); got != `C:\Windows\System32\cmd.exe` {
			t.Errorf("ResolveShell() = %q, want COMSPEC value", got)
		}
		t.Setenv("COMSPEC", "")
		if got := core.ResolveShell(); got != "cmd.exe" {
			t.Errorf("ResolveShell() fallback = %q, want cmd.exe", got)
		}
		return
	}

	t.Setenv("SHELL", "/bin/zsh")
	if got := core.ResolveShell(); got != "/bin/zsh" {
		t.Errorf("ResolveShell() = %q, want /bin/zsh", got)
	}
	t.Setenv("SHELL", "   ")
	if got := core.ResolveShell(); got != "/bin/sh" {
		t.Errorf("ResolveShell() fallback = %q, want /bin/sh", got)
	}
}
