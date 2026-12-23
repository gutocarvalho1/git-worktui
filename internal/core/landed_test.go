package core_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/gutocarvalho1/git-worktui/internal/core"
	"github.com/gutocarvalho1/git-worktui/internal/testrepo"
)

const branch = "feat/x"

// newLandedRepo returns a repository whose main holds a three line file, and a
// linked worktree on a new branch.
func newLandedRepo(t *testing.T) (*testrepo.Repo, string) {
	t.Helper()
	tr := testrepo.New(t)
	tr.CommitFile(tr.Root, "f.txt", "one\ntwo\nthree\n", "Add f")
	return tr, tr.AddWorktree("wt", branch)
}

func squashMerge(tr *testrepo.Repo) {
	tr.Git(tr.Root, "merge", "--squash", branch)
	tr.Git(tr.Root, "commit", "-m", "Squash "+branch)
}

func branchState(t *testing.T, tr *testrepo.Repo) core.BranchState {
	t.Helper()
	ctx := context.Background()
	repo, err := core.DiscoverRepo(ctx, tr.Root)
	if err != nil {
		t.Fatalf("DiscoverRepo: %v", err)
	}
	state, err := repo.BranchState(ctx, branch)
	if err != nil {
		t.Fatalf("BranchState: %v", err)
	}
	return state
}

func TestBranchState(t *testing.T) {
	const (
		neither = "neither"
		landed  = "landed"
		empty   = "empty"
	)
	commit := func(tr *testrepo.Repo, wt string) {
		tr.CommitFile(wt, "f.txt", "one\nbranch\nthree\n", "Change two")
	}
	advanceMain := func(tr *testrepo.Repo) {
		tr.CommitFile(tr.Root, "other.txt", "x\n", "Unrelated")
	}
	// otherBranch adds a branch holding a commit that main does not have.
	otherBranch := func(tr *testrepo.Repo) {
		tr.Git(tr.Root, "switch", "-c", "other")
		tr.CommitFile(tr.Root, "o.txt", "o\n", "Other work")
		tr.Git(tr.Root, "switch", "main")
	}

	tests := []struct {
		name  string
		setup func(tr *testrepo.Repo, wt string)
		want  string
	}{
		{"new branch", func(*testrepo.Repo, string) {}, empty},
		{"new branch behind base", func(tr *testrepo.Repo, _ string) { advanceMain(tr) }, empty},
		{"new branch fast-forwarded", func(tr *testrepo.Repo, wt string) {
			advanceMain(tr)
			tr.Git(wt, "merge", "main")
		}, empty},
		{"new branch rebased", func(tr *testrepo.Repo, wt string) {
			advanceMain(tr)
			tr.Git(wt, "rebase", "main")
		}, empty},
		{"commits thrown away by reset", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			tr.Git(wt, "reset", "--hard", "main")
		}, empty},
		{"unmerged commit", commit, neither},
		{"commits made on another branch, not in base", func(tr *testrepo.Repo, wt string) {
			otherBranch(tr)
			tr.Git(wt, "merge", "other")
		}, neither},
		{"only a merge commit", func(tr *testrepo.Repo, wt string) {
			otherBranch(tr)
			tr.Git(wt, "merge", "--no-ff", "other")
			tr.Git(tr.Root, "merge", "--no-ff", branch)
		}, landed},
		{"only a merge commit from a pull", func(tr *testrepo.Repo, wt string) {
			otherBranch(tr)
			tr.Git(wt, "pull", "--no-rebase", "--no-ff", "--no-edit", ".", "other")
			tr.Git(tr.Root, "merge", "--no-ff", branch)
		}, landed},
		{"merge commit", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			tr.Git(tr.Root, "merge", "--no-ff", branch)
		}, landed},
		{"fast-forward merge", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			tr.Git(tr.Root, "merge", "--ff-only", branch)
		}, landed},
		{"rebased then fast-forward merge", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			advanceMain(tr)
			tr.Git(wt, "rebase", "main")
			tr.Git(tr.Root, "merge", "--ff-only", branch)
		}, landed},
		{"squash merge", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			advanceMain(tr)
			squashMerge(tr)
		}, landed},
		{"rebase merge", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			tr.CommitFile(wt, "g.txt", "g\n", "Add g")
			advanceMain(tr)
			tr.Git(tr.Root, "cherry-pick", "main.."+branch)
		}, landed},
		{"squash merge then partly more work", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			squashMerge(tr)
			tr.CommitFile(wt, "g.txt", "g\n", "Add g")
		}, neither},
		{"squash merge then base edits the same line", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			squashMerge(tr)
			tr.CommitFile(tr.Root, "f.txt", "one\nlater\nthree\n", "Change two again")
		}, landed},
		{"squash merge then revert on base", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			squashMerge(tr)
			tr.Git(tr.Root, "revert", "--no-edit", "HEAD")
		}, landed},
		{"squash merge of awkward file names then base edits them", func(tr *testrepo.Repo, wt string) {
			tr.CommitFile(wt, "dir with space/[x] é.txt", "a\n", "Add")
			squashMerge(tr)
			tr.CommitFile(tr.Root, "dir with space/[x] é.txt", "b\n", "Edit")
		}, landed},
		{"squash merge on a side branch merged into base", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			tr.Git(tr.Root, "checkout", "-b", "release")
			squashMerge(tr)
			tr.Git(tr.Root, "checkout", "main")
			advanceMain(tr)
			tr.Git(tr.Root, "merge", "--no-ff", "release")
			tr.CommitFile(tr.Root, "f.txt", "one\nlater\nthree\n", "Change two again")
		}, landed},
		{"squash merge of more files than one batch", func(tr *testrepo.Repo, wt string) {
			for i := range 230 {
				writeCoreRemoveFile(t, wt, fmt.Sprintf("many/%03d.txt", i), "a\n")
			}
			tr.Git(wt, "add", "many")
			tr.Git(wt, "commit", "-m", "Add many")
			squashMerge(tr)
			tr.CommitFile(tr.Root, "many/229.txt", "b\n", "Edit the last")
		}, landed},
		{"changes that were never in base together", func(tr *testrepo.Repo, wt string) {
			tr.CommitFile(wt, "g.txt", "g\n", "Add g")
			tr.CommitFile(wt, "h.txt", "h\n", "Add h")
			tr.CommitFile(tr.Root, "g.txt", "g\n", "Add g on base")
			tr.Git(tr.Root, "rm", "g.txt")
			tr.Git(tr.Root, "commit", "-m", "Remove g")
			tr.CommitFile(tr.Root, "h.txt", "h\n", "Add h")
		}, neither},
		{"unmerged commit while base edits the same file", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			tr.CommitFile(tr.Root, "f.txt", "one\nmain\nthree\n", "Main change")
			tr.CommitFile(tr.Root, "f.txt", "one\ntwo\nthree\n", "Back again")
		}, neither},
		{"unrelated history", func(tr *testrepo.Repo, wt string) {
			tr.Git(wt, "checkout", "--orphan", "tmp")
			tr.Git(wt, "commit", "-m", "Orphan")
			tr.Git(wt, "branch", "-M", branch)
		}, neither},
		{"custom merge driver that keeps the base side", func(tr *testrepo.Repo, wt string) {
			tr.CommitFile(tr.Root, ".gitattributes", "f.txt merge=ours\n", "Attributes")
			tr.Git(tr.Root, "config", "merge.ours.driver", "true")
			tr.Git(wt, "merge", "main")
			commit(tr, wt)
			tr.CommitFile(tr.Root, "f.txt", "one\nmain\nthree\n", "Main change")
		}, neither},
		{"union merge hiding a deletion", func(tr *testrepo.Repo, wt string) {
			tr.CommitFile(tr.Root, ".gitattributes", "f.txt merge=union\n", "Attributes")
			tr.Git(wt, "merge", "main")
			tr.CommitFile(wt, "f.txt", "one\nthree\n", "Delete two")
			tr.CommitFile(tr.Root, "f.txt", "one\nmain\nthree\n", "Main change")
		}, neither},
		{"renormalizing filter that would hide a change", func(tr *testrepo.Repo, wt string) {
			tr.CommitFile(wt, "f.txt", "one\ntwo\nthree\nLOCAL\n", "Add a line")
			tr.CommitFile(tr.Root, "f.txt", "zero\none\ntwo\nthree\n", "Main change")
			tr.CommitFile(tr.Root, ".gitattributes", "f.txt filter=strip\n", "Attributes")
			tr.Git(tr.Root, "config", "filter.strip.clean", "grep -v LOCAL")
			tr.Git(tr.Root, "config", "merge.renormalize", "true")
		}, neither},
		{"disabled reflog", func(tr *testrepo.Repo, wt string) {
			commit(tr, wt)
			tr.Git(tr.Root, "merge", "--no-ff", branch)
			tr.Git(tr.Root, "reflog", "expire", "--expire=all", "--all")
		}, empty},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tr, wt := newLandedRepo(t)
			tc.setup(tr, wt)

			state := branchState(t, tr)
			got := neither
			switch {
			case state.Landed:
				got = landed
			case state.Empty:
				got = empty
			}
			if got != tc.want {
				t.Errorf("state = %s, want %s (%+v)", got, tc.want, state)
			}
		})
	}
}

func TestBranchStateBase(t *testing.T) {
	t.Run("no base branch", func(t *testing.T) {
		tr, _ := newLandedRepo(t)
		tr.Git(tr.Root, "branch", "-m", "main", "trunk")
		if state := branchState(t, tr); state.Base != "" || state.NothingToLose() {
			t.Errorf("state = %+v, want no base and nothing landed or empty", state)
		}
	})

	for _, base := range []string{branch, "origin/" + branch} {
		t.Run("never lands the base "+base, func(t *testing.T) {
			tr, _ := newLandedRepo(t)
			tr.AddBareRemote("origin")
			tr.Git(tr.Root, "push", "origin", branch)
			tr.Git(tr.Root, "config", "worktui.base", base)
			if state := branchState(t, tr); !state.IsBase || state.NothingToLose() {
				t.Errorf("state = %+v, want the base branch", state)
			}
		})
	}

	t.Run("old git checks ancestry only", func(t *testing.T) {
		tr, wt := newLandedRepo(t)
		tr.CommitFile(wt, "g.txt", "g\n", "Add g")
		squashMerge(tr)
		core.SetGitVersion(t, 2, 34)
		if state := branchState(t, tr); state.Landed || !state.SquashUnchecked {
			t.Errorf("state = %+v, want unchecked and not landed", state)
		}
	})
}

func TestRemoveWorktreeDeletesBranches(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(tr *testrepo.Repo, wt string)
		deleted bool
	}{
		{"squash merged", func(tr *testrepo.Repo, wt string) {
			tr.CommitFile(wt, "g.txt", "g\n", "Add g")
			squashMerge(tr)
		}, true},
		{"merged into origin while local main is behind", func(tr *testrepo.Repo, wt string) {
			useOrigin(tr)
			tr.CommitFile(wt, "g.txt", "g\n", "Add g")
			tr.Git(wt, "push", "origin", branch+":main")
		}, true},
		{"empty while local main is behind", func(tr *testrepo.Repo, wt string) {
			useOrigin(tr)
			tr.CommitFile(tr.Root, "g.txt", "g\n", "Add g on base")
			tr.Git(tr.Root, "push", "origin", "main")
			tr.Git(wt, "merge", "main")
			tr.Git(tr.Root, "reset", "--hard", "HEAD~1")
		}, true},
		{"pushed but unmerged, which git -d allows", func(tr *testrepo.Repo, wt string) {
			useOrigin(tr)
			tr.CommitFile(wt, "g.txt", "g\n", "Add g")
			tr.Git(wt, "push", "-u", "origin", branch)
		}, true},
		{"unmerged", func(tr *testrepo.Repo, wt string) {
			tr.CommitFile(wt, "g.txt", "g\n", "Add g")
		}, false},
		{"local base behind its remote", func(tr *testrepo.Repo, wt string) {
			useOrigin(tr)
			tr.CommitFile(wt, "g.txt", "g\n", "Add g")
			tr.Git(wt, "push", "origin", branch+":main")
			tr.Git(wt, "push", "origin", "HEAD:"+branch)
			tr.Git(tr.Root, "fetch", "origin")
			tr.Git(tr.Root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+branch)
		}, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			tr, wt := newLandedRepo(t)
			tc.setup(tr, wt)
			head := tr.Git(wt, "rev-parse", "--short", "HEAD")

			repo, err := core.DiscoverRepo(ctx, tr.Root)
			if err != nil {
				t.Fatalf("DiscoverRepo: %v", err)
			}
			result, err := repo.RemoveWorktree(ctx, core.RemoveOptions{Target: branch, DeleteBranch: true})
			left := tr.Git(tr.Root, "branch", "--list", branch)

			if !tc.deleted {
				var deleteErr *core.BranchDeleteError
				if !errors.As(err, &deleteErr) || result.BranchDeleted || left == "" {
					t.Errorf("err = %v, result = %+v, branch = %q, want the branch kept", err, result, left)
				}
				return
			}
			if err != nil || !result.BranchDeleted || left != "" {
				t.Fatalf("err = %v, result = %+v, branch = %q, want the branch deleted", err, result, left)
			}
			if result.DeletedHead != head {
				t.Errorf("DeletedHead = %q, want %q", result.DeletedHead, head)
			}
		})
	}
}

// useOrigin publishes main to a bare remote and makes origin/main the base.
func useOrigin(tr *testrepo.Repo) {
	tr.AddBareRemote("origin")
	tr.Git(tr.Root, "push", "origin", "main")
	tr.SetRemoteHead("origin", "main")
}
