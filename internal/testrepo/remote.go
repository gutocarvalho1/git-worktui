package testrepo

import (
	"os"
	"path"
	"path/filepath"
)

// AddBareRemote creates a bare git repository in BaseDir, registers it as a remote
// named remoteName, pushes the current branch to it, and returns the bare repo path.
func (r *Repo) AddBareRemote(remoteName string) string {
	r.t.Helper()

	remoteDir := filepath.Join(r.BaseDir, remoteName+".git")
	if err := os.MkdirAll(remoteDir, 0o755); err != nil {
		r.t.Fatalf("mkdir bare remote %s: %v", remoteDir, err)
	}
	r.Git(remoteDir, "init", "--bare")
	r.Git(r.Root, "remote", "add", remoteName, remoteDir)
	return remoteDir
}

// PushRemoteOnlyBranch creates a branch with a new commit, pushes it to each listed
// remote, deletes the local branch, fetches all remotes, and returns the commit SHA.
func (r *Repo) PushRemoteOnlyBranch(branch string, remotes ...string) string {
	r.t.Helper()

	origBranch := r.Git(r.Root, "rev-parse", "--abbrev-ref", "HEAD")
	r.Git(r.Root, "checkout", "-b", branch)
	sha := r.CommitFile(r.Root, "remote-"+path.Base(branch)+".txt", branch+"\n", "Add "+branch)
	for _, remote := range remotes {
		r.Git(r.Root, "push", remote, branch)
	}
	r.Git(r.Root, "checkout", origBranch)
	r.Git(r.Root, "branch", "-D", branch)
	r.Git(r.Root, "fetch", "--all")
	return sha
}

// SetRemoteHead configures refs/remotes/<remote>/HEAD to point to refs/remotes/<remote>/<branch>.
func (r *Repo) SetRemoteHead(remote, branch string) {
	r.t.Helper()
	r.Git(r.Root, "symbolic-ref", "refs/remotes/"+remote+"/HEAD", "refs/remotes/"+remote+"/"+branch)
}
