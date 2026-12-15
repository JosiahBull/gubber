package download

import (
	"context"
	"maps"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-github/v93/github"
)

func TestBackupOverSmartHTTP(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	t.Setenv("GIT_AUTHOR_NAME", "Gubber test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "Gubber test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.invalid")
	t.Setenv("NO_PROXY", "127.0.0.1")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}

	source, remotes := t.TempDir(), t.TempDir()
	org := filepath.Join(remotes, "org")
	if err := os.Mkdir(org, 0755); err != nil {
		t.Fatal(err)
	}
	git(source, "init", "-b", "main")
	file := filepath.Join(source, "file.txt")
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(file, "version one")
	git(source, "add", "file.txt")
	git(source, "commit", "-m", "initial")
	git(source, "tag", "-a", "v1", "-m", "first release")
	git(source, "branch", "obsolete")

	primary, secondary, empty := makeRepo("org", "primary"), makeRepo("org", "secondary"), makeRepo("org", "empty")
	primaryRemote := filepath.Join(org, "primary.git")
	secondaryRemote := filepath.Join(org, "secondary.git")
	git(source, "clone", "--bare", source, primaryRemote)
	git(source, "clone", "--bare", source, secondaryRemote)
	git(org, "init", "--bare", "empty.git")

	backend := &cgi.Handler{
		Path: filepath.Join(git(source, "--exec-path"), "git-http-backend"),
		Env:  []string{"GIT_PROJECT_ROOT=" + remotes, "GIT_HTTP_EXPORT_ALL=1"},
	}
	var unavailable atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if unavailable.Load() && strings.HasPrefix(r.URL.Path, "/org/primary.git/") {
			http.Error(w, "fixture unavailable", http.StatusServiceUnavailable)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	defer server.Close()

	d := &Downloader{ctx: ctx, cloneBaseURL: server.URL + "/%s%s.git"}
	root, stage := t.TempDir(), t.TempDir()
	// Put unsuccessful probes before a healthy repository to catch early exits.
	repos := []*github.Repository{makeRepo("org", "missing"), empty, primary, secondary}
	assertChanged := func(want ...*github.Repository) []*github.Repository {
		t.Helper()
		got := d.ChangedRepos(root, repos)
		if len(got) != len(want) {
			t.Fatalf("selected %d repositories, want %d", len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("selected %s at position %d, want %s", got[i].GetFullName(), i, want[i].GetFullName())
			}
		}
		return got
	}
	primaryBundle := filepath.Join(root, "bundles", "org", "primary.bundle")
	secondaryBundle := filepath.Join(root, "bundles", "org", "secondary.bundle")
	restore := func(bundle, remote, wantContent string) {
		t.Helper()
		restored := t.TempDir()
		git(restored, "clone", "--mirror", bundle, ".")
		if actual := git(restored, "show", "main:file.txt"); actual != wantContent {
			t.Errorf("restored content = %q, want %q", actual, wantContent)
		}
		got, err := d.gitRefs("-C", restored, "show-ref")
		if err != nil {
			t.Fatal(err)
		}
		want, err := d.gitRefs("-C", remote, "show-ref")
		if err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(got, want) {
			t.Errorf("restored refs = %v, want %v", got, want)
		}
	}

	if err := d.BackupRepos(assertChanged(primary, secondary), root, stage); err != nil {
		t.Fatal(err)
	}
	assertChanged()
	restore(primaryBundle, primaryRemote, "version one")
	before, err := os.ReadFile(primaryBundle)
	if err != nil {
		t.Fatal(err)
	}

	write(file, "version two")
	git(source, "commit", "-am", "update")
	git(source, "tag", "-d", "v1")
	git(source, "tag", "-a", "v2", "-m", "second release")
	git(source, "branch", "-D", "obsolete")
	for _, remote := range []string{primaryRemote, secondaryRemote} {
		git(source, "push", "--mirror", remote)
	}
	changed := assertChanged(primary, secondary)
	unavailable.Store(true)
	if err := d.BackupRepos(changed, root, stage); err == nil || !strings.Contains(err.Error(), primary.GetFullName()) {
		t.Fatalf("expected primary clone error, got %v", err)
	}
	after, err := os.ReadFile(primaryBundle)
	if err != nil || string(before) != string(after) {
		t.Fatalf("prior bundle was lost or changed: %v", err)
	}
	restore(secondaryBundle, secondaryRemote, "version two")
	assertChanged()

	unavailable.Store(false)
	if err := d.BackupRepos(assertChanged(primary), root, stage); err != nil {
		t.Fatal(err)
	}
	restore(primaryBundle, primaryRemote, "version two")
	assertChanged()
	write(primaryBundle, "invalid bundle")
	if err := d.BackupRepos(assertChanged(primary), root, stage); err != nil {
		t.Fatal(err)
	}
	restore(primaryBundle, primaryRemote, "version two")
	assertChanged()
}
