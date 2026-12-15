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
