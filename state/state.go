package state

import (
	"database/sql"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Settings struct {
	TempLocation string
	Interval     int
	IncludeRepos string
	ExcludeRepos string
}

const schema = `
CREATE TABLE IF NOT EXISTS settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    temp_location TEXT NOT NULL,
    interval_seconds INTEGER NOT NULL CHECK (interval_seconds > 0)
);
CREATE TABLE IF NOT EXISTS repository_filters (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    include_globs TEXT NOT NULL,
    exclude_globs TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS repository_backups (
    repository TEXT PRIMARY KEY,
    bundle_path TEXT NOT NULL,
    size_bytes INTEGER NOT NULL,
    modified_at TEXT NOT NULL
);`

func Open(root string) (*sql.DB, error) {
	if err := os.MkdirAll(root, 0755); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(filepath.Join(root, "gubber.db"))
	if err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=busy_timeout%285000%29"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func LoadSettings(db *sql.DB) (Settings, error) {
	var settings Settings
	err := db.QueryRow(`
        SELECT temp_location, interval_seconds, COALESCE(include_globs, ''), COALESCE(exclude_globs, '')
        FROM settings LEFT JOIN repository_filters USING (id)
        WHERE id = 1
    `).Scan(&settings.TempLocation, &settings.Interval, &settings.IncludeRepos, &settings.ExcludeRepos)
	if errors.Is(err, sql.ErrNoRows) {
		return Settings{TempLocation: os.TempDir(), Interval: 86400}, nil
	}
	return settings, err
}

func SaveSettings(db *sql.DB, settings Settings) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`
        INSERT INTO settings (id, temp_location, interval_seconds)
        VALUES (1, ?, ?)
        ON CONFLICT (id) DO UPDATE SET
            temp_location = excluded.temp_location,
            interval_seconds = excluded.interval_seconds
    `, settings.TempLocation, settings.Interval); err != nil {
		return err
	}
	if _, err := tx.Exec(`
        INSERT INTO repository_filters (id, include_globs, exclude_globs)
        VALUES (1, ?, ?)
        ON CONFLICT (id) DO UPDATE SET
            include_globs = excluded.include_globs,
            exclude_globs = excluded.exclude_globs
    `, settings.IncludeRepos, settings.ExcludeRepos); err != nil {
		return err
	}
	return tx.Commit()
}

// RefreshBackups rebuilds the current inventory from published bundles. An
// interrupted database update can be retried without downloading repositories.
func RefreshBackups(db *sql.DB, root string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec("DELETE FROM repository_backups"); err != nil {
		return err
	}

	current := filepath.Join(root, "bundles")
	err = filepath.WalkDir(current, func(path string, entry fs.DirEntry, err error) error {
		if path == current && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".bundle" {
			return err
		}
		owner := filepath.Dir(path)
		if filepath.Dir(owner) != current {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		repository := filepath.Base(owner) + "/" + strings.TrimSuffix(entry.Name(), ".bundle")
		bundlePath := filepath.ToSlash(filepath.Join("bundles", filepath.Base(owner), entry.Name()))
		_, err = tx.Exec(`
            INSERT INTO repository_backups (repository, bundle_path, size_bytes, modified_at)
            VALUES (?, ?, ?, ?)
        `, repository, bundlePath, info.Size(), info.ModTime().UTC().Format(time.RFC3339Nano))
		return err
	})
	if err != nil {
		return err
	}
	return tx.Commit()
}
