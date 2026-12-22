package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"unicode"

	"github.com/gutocarvalho1/git-worktui/internal/git"
)

// ErrNoEditor indicates that no editor command is configured via git config
// worktui.editor, $VISUAL, or $EDITOR.
var ErrNoEditor = errors.New(`no editor configured: set "git config worktui.editor <cmd>", $VISUAL, or $EDITOR`)

// Command represents a parsed external executable and its fixed arguments.
type Command struct {
	Name string
	Args []string
}

// ResolveEditor determines the editor command using the precedence:
// git config worktui.editor, $VISUAL, $EDITOR.
func (r *Repo) ResolveEditor(ctx context.Context) (Command, error) {
	if configured, ok, err := git.ConfigGet(ctx, r.WorktreeRoot, "worktui.editor"); err != nil {
		return Command{}, err
	} else if ok && strings.TrimSpace(configured) != "" {
		cmd, err := ParseCommand(configured)
		if err != nil {
			return Command{}, fmt.Errorf("invalid worktui.editor %q: %w", configured, err)
		}
		return cmd, nil
	}

	for _, envVar := range []string{"VISUAL", "EDITOR"} {
		if val := strings.TrimSpace(os.Getenv(envVar)); val != "" {
			cmd, err := ParseCommand(val)
			if err != nil {
				return Command{}, fmt.Errorf("invalid $%s %q: %w", envVar, val, err)
			}
			return cmd, nil
		}
	}

	return Command{}, ErrNoEditor
}

// ResolveShell returns the user's configured shell executable.
func (r *Repo) ResolveShell() string {
	return ResolveShell()
}

// ParseCommand splits a command string into an executable name and optional
// arguments, respecting single and double quotes while preserving Windows
// path backslashes.
func ParseCommand(raw string) (Command, error) {
	tokens, err := splitCommandTokens(raw)
	if err != nil {
		return Command{}, err
	}
	if len(tokens) == 0 || strings.TrimSpace(tokens[0]) == "" {
		return Command{}, errors.New("empty command")
	}

	cmd := Command{Name: tokens[0]}
	if len(tokens) > 1 {
		cmd.Args = tokens[1:]
	}
	return cmd, nil
}

func splitCommandTokens(raw string) ([]string, error) {
	runes := []rune(raw)
	var tokens []string
	var cur strings.Builder
	inToken := false
	quote := rune(0)

	for i := 0; i < len(runes); i++ {
		r := runes[i]

		switch quote {
		case '\'':
			if r == '\'' {
				quote = 0
				continue
			}
			cur.WriteRune(r)

		case '"':
			if r == '"' {
				quote = 0
				continue
			}
			if r == '\\' && i+1 < len(runes) && runes[i+1] == '"' {
				i++
				cur.WriteRune('"')
				continue
			}
			cur.WriteRune(r)

		default:
			if unicode.IsSpace(r) {
				if inToken {
					tokens = append(tokens, cur.String())
					cur.Reset()
					inToken = false
				}
				continue
			}
			if r == '\'' || r == '"' {
				quote = r
				inToken = true
				continue
			}
			if r == '\\' && runtime.GOOS != "windows" && i+1 < len(runes) {
				i++
				cur.WriteRune(runes[i])
				inToken = true
				continue
			}
			cur.WriteRune(r)
			inToken = true
		}
	}

	if quote != 0 {
		return nil, fmt.Errorf("unterminated %c quote", quote)
	}
	if inToken {
		tokens = append(tokens, cur.String())
	}
	return tokens, nil
}
