package download

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/google/go-github/v93/github"
)

// mockDownloader writes a partial staged bundle before returning an injected error.
type mockDownloader struct {
	failRepo string
}

func (m *mockDownloader) DownloadRepo(repo *github.Repository, location *string) error {
	orgDir := filepath.Join(*location, repo.GetOwner().GetLogin())
	if err := os.MkdirAll(orgDir, 0755); err != nil {
		return err
	}
	bundlePath := filepath.Join(orgDir, repo.GetName()+".bundle")
	if repo.GetFullName() == m.failRepo {
		if err := os.WriteFile(bundlePath, []byte("partial"), 0644); err != nil {
			return err
		}
		return errors.New("injected download failure")
	}
	return os.WriteFile(bundlePath, []byte("fake-bundle-"+repo.GetFullName()), 0644)
}

func strPtr(s string) *string { return &s }

func makeRepo(owner, name string) *github.Repository {
	fullName := owner + "/" + name
	return &github.Repository{
		Name:     &name,
		FullName: &fullName,
		Owner:    &github.User{Login: &owner},
	}
}

func TestBackupRepos_FirstRun(t *testing.T) {
	baseDir := t.TempDir()
	tmpDir := t.TempDir()
	existingPath := filepath.Join(baseDir, "backups")
	if err := os.MkdirAll(existingPath, 0755); err != nil {
		t.Fatal(err)
	}

	repos := []*github.Repository{makeRepo("org1", "repo1")}
	dl := &mockDownloader{}

	err := BackupReposWithDownloader(dl, repos, existingPath, tmpDir)
	if err != nil {
		t.Fatalf("BackupRepos() error: %v", err)
	}

	// The published bundle should exist in the current backup directory.
	bundlePath := filepath.Join(existingPath, "bundles", "org1", "repo1.bundle")
	if !Exists(bundlePath) {
		t.Errorf("expected bundle at %s", bundlePath)
	}

	got, _ := os.ReadFile(bundlePath)
	if string(got) != "fake-bundle-org1/repo1" {
		t.Errorf("bundle content = %q", got)
	}
}

func TestBackupRepos_KeepsLastBundleForUnlistedRepo(t *testing.T) {
	location, staging := t.TempDir(), t.TempDir()
	current := filepath.Join(location, "bundles", "org")
	if err := os.MkdirAll(current, 0755); err != nil {
		t.Fatal(err)
	}
	deleted := filepath.Join(current, "deleted.bundle")
	if err := os.WriteFile(deleted, []byte("last saved copy"), 0644); err != nil {
		t.Fatal(err)
	}

	repos := []*github.Repository{makeRepo("org", "new")}
	if err := BackupReposWithDownloader(&mockDownloader{}, repos, location, staging); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(deleted)
	if err != nil || string(got) != "last saved copy" {
		t.Fatalf("deleted repository bundle = %q, %v", got, err)
	}
}

func TestBackupRepos_KeepsBackingUpAndRetriesFailedRepo(t *testing.T) {
	location, staging := t.TempDir(), t.TempDir()
	first := makeRepo("org", "first")
	failed := makeRepo("org", "failed")
	last := makeRepo("org", "last")
	current := filepath.Join(location, "bundles", "org")
	if err := os.MkdirAll(current, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(current, "failed.bundle"), []byte("previous"), 0644); err != nil {
		t.Fatal(err)
	}

	dl := &mockDownloader{failRepo: failed.GetFullName()}
	err := BackupReposWithDownloader(dl, []*github.Repository{first, failed, last}, location, staging)
	if err == nil || !strings.Contains(err.Error(), failed.GetFullName()) {
		t.Fatalf("expected the failed repository to be reported, got %v", err)
	}

	check := func(path, expected string) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != expected {
			t.Fatalf("%s = %q, %v; want %q", path, got, err, expected)
		}
	}
	check(filepath.Join(current, "first.bundle"), "fake-bundle-org/first")
	check(filepath.Join(current, "last.bundle"), "fake-bundle-org/last")
	check(filepath.Join(current, "failed.bundle"), "previous")

	dl.failRepo = ""
	if err := BackupReposWithDownloader(dl, []*github.Repository{failed}, location, staging); err != nil {
		t.Fatal(err)
	}
	check(filepath.Join(current, "failed.bundle"), "fake-bundle-org/failed")
	if _, err := os.Stat(filepath.Join(location, "T-1")); !os.IsNotExist(err) {
		t.Fatalf("unexpected history directory: %v", err)
	}
}

func TestBackupRepos_AWriteFailureDoesNotBlockOtherRepos(t *testing.T) {
	location, staging := t.TempDir(), t.TempDir()
	dir := filepath.Join(location, "bundles", "blocked")
	if err := os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0644); err != nil {
		t.Fatal(err)
	}
	repos := []*github.Repository{makeRepo("blocked", "repo"), makeRepo("org", "healthy")}
	err := BackupReposWithDownloader(&mockDownloader{}, repos, location, staging)
	if err == nil || !strings.Contains(err.Error(), "blocked/repo") {
		t.Fatalf("expected the failed write to be reported, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(location, "bundles", "org", "healthy.bundle")); err != nil {
		t.Fatal(err)
	}
}

func TestBackupRepos_ExclusiveWriter(t *testing.T) {
	root, stage := t.TempDir(), t.TempDir()
	lock, err := os.OpenFile(filepath.Join(root, ".gubber.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	repos := []*github.Repository{makeRepo("org", "repo")}
	if err := BackupReposWithDownloader(&mockDownloader{}, repos, root, stage); !errors.Is(err, syscall.EWOULDBLOCK) {
		t.Fatalf("expected lock contention, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "bundles")); !os.IsNotExist(err) {
		t.Fatalf("contending writer changed the backup directory: %v", err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_UN); err != nil {
		t.Fatal(err)
	}
	if err := BackupReposWithDownloader(&mockDownloader{}, repos, root, stage); err != nil {
		t.Fatalf("retry after lock release: %v", err)
	}
}

func TestPublishBundleCleansPartialFileAfterRenameError(t *testing.T) {
	dir := t.TempDir()
	source, destination := filepath.Join(dir, "staged"), filepath.Join(dir, "bundle")
	if err := os.WriteFile(source, []byte("incoming bundle"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(destination, 0755); err != nil {
		t.Fatal(err)
	}
	if err := publishBundle(source, destination); err == nil {
		t.Fatal("expected publishing over a directory to fail")
	}
	files, err := filepath.Glob(filepath.Join(dir, ".gubber-*.part"))
	if err != nil || len(files) != 0 {
		t.Fatalf("temporary files = %v, error = %v", files, err)
	}
}
