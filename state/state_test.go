package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRefreshBackupsUsesPublishedBundles(t *testing.T) {
	root := t.TempDir()
	db, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	for _, rel := range []string{"bundles/org/deleted-upstream.bundle", "bundles/org/.gubber-copy.part", "T-1/org/history.bundle"} {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("data"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := RefreshBackups(db, root); err != nil {
		t.Fatal(err)
	}
	var repository, bundle string
	var size, count int
	if err := db.QueryRow("SELECT COUNT(*) FROM repository_backups").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT repository, bundle_path, size_bytes FROM repository_backups").Scan(&repository, &bundle, &size); err != nil {
		t.Fatal(err)
	}
	if count != 1 || repository != "org/deleted-upstream" || bundle != "bundles/org/deleted-upstream.bundle" || size != 4 {
		t.Fatalf("unexpected inventory: %d rows, %q, %q, %d bytes", count, repository, bundle, size)
	}

	if err := os.Remove(filepath.Join(root, bundle)); err != nil {
		t.Fatal(err)
	}
	if err := RefreshBackups(db, root); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM repository_backups").Scan(&count); err != nil || count != 0 {
		t.Fatalf("expected no current bundles, count = %d, err = %v", count, err)
	}
}

func TestRefreshBackupsRollsBackPartialInventory(t *testing.T) {
	root := t.TempDir()
	db, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	owner := filepath.Join(root, "bundles", "org")
	if err := os.MkdirAll(owner, 0755); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(owner, "old.bundle")
	if err := os.WriteFile(old, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := RefreshBackups(db, root); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first.bundle", "last.bundle"} {
		if err := os.WriteFile(filepath.Join(owner, name), []byte("new"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`
		CREATE TRIGGER fail_last BEFORE INSERT ON repository_backups
		WHEN NEW.repository = 'org/last' BEGIN SELECT RAISE(ABORT, 'injected failure'); END
	`); err != nil {
		t.Fatal(err)
	}
	if err := RefreshBackups(db, root); err == nil {
		t.Fatal("expected inventory update to fail")
	}
	var repositories string
	if err := db.QueryRow("SELECT group_concat(repository) FROM repository_backups").Scan(&repositories); err != nil {
		t.Fatal(err)
	}
	if repositories != "org/old" {
		t.Fatalf("inventory after rollback = %q, want org/old", repositories)
	}
	if _, err := db.Exec("DROP TRIGGER fail_last"); err != nil {
		t.Fatal(err)
	}
	if err := RefreshBackups(db, root); err != nil {
		t.Fatalf("retry failed: %v", err)
	}
	if err := db.QueryRow("SELECT group_concat(repository) FROM (SELECT repository FROM repository_backups ORDER BY repository)").Scan(&repositories); err != nil {
		t.Fatal(err)
	}
	if repositories != "org/first,org/last" {
		t.Fatalf("inventory after retry = %q, want both new repositories", repositories)
	}
}
