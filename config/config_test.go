package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewConfig_Valid(t *testing.T) {
	tmpDir := t.TempDir()

	t.Setenv("GITHUB_TOKEN", "ghp_testtoken123")
	t.Setenv("LOCATION", tmpDir)
	t.Setenv("INTERVAL", "3600")
	t.Setenv("TEMP_LOCATION", tmpDir)

	cfg, db, err := NewConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	t.Cleanup(func() { _ = db.Close() })

	if cfg.Token != "ghp_testtoken123" {
		t.Errorf("Token = %q, want %q", cfg.Token, "ghp_testtoken123")
	}
	if cfg.Location != tmpDir {
		t.Errorf("Location = %q, want %q", cfg.Location, tmpDir)
	}
	if cfg.Interval != 3600 {
		t.Errorf("Interval = %d, want %d", cfg.Interval, 3600)
	}
	if cfg.TempLocation != tmpDir {
		t.Errorf("TempLocation = %q, want %q", cfg.TempLocation, tmpDir)
	}
}

func TestNewConfig_InvalidInterval(t *testing.T) {
	tmpDir := t.TempDir()

	t.Setenv("GITHUB_TOKEN", "tok")
	t.Setenv("LOCATION", t.TempDir())
	t.Setenv("INTERVAL", "notanumber")
	t.Setenv("TEMP_LOCATION", tmpDir)

	_, _, err := NewConfig()
	if err == nil {
		t.Fatal("expected error for invalid INTERVAL, got nil")
	}
}

func TestNewConfig_TempLocationNotExist(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "tok")
	t.Setenv("LOCATION", t.TempDir())
	t.Setenv("INTERVAL", "100")
	t.Setenv("TEMP_LOCATION", filepath.Join(os.TempDir(), "nonexistent-gubber-test-dir"))

	_, _, err := NewConfig()
	if err == nil {
		t.Fatal("expected error for non-existent TEMP_LOCATION, got nil")
	}
}

func TestNewConfig_PersistsSettingsAcrossRestarts(t *testing.T) {
	root := t.TempDir()
	staging := t.TempDir()
	t.Setenv("LOCATION", root)
	t.Setenv("TEMP_LOCATION", staging)
	t.Setenv("INTERVAL", "3600")
	t.Setenv("GITHUB_TOKEN", "first-token")

	_, db, err := NewConfig()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("TEMP_LOCATION", "")
	t.Setenv("INTERVAL", "")
	t.Setenv("GITHUB_TOKEN", "second-token")
	cfg, db, err := NewConfig()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if cfg.TempLocation != staging || cfg.Interval != 3600 || cfg.Token != "second-token" {
		t.Fatal("expected saved settings and the current environment token")
	}
}

func TestNewConfigStartupFailures(t *testing.T) {
	for _, test := range []struct {
		name string
		set  func(*testing.T, string)
		want string
	}{
		{"missing location", func(t *testing.T, _ string) { t.Setenv("LOCATION", "") }, "LOCATION"},
		{"zero interval", func(t *testing.T, _ string) { t.Setenv("INTERVAL", "0") }, "INTERVAL"},
		{"negative interval", func(t *testing.T, _ string) { t.Setenv("INTERVAL", "-1") }, "INTERVAL"},
		{"staging path is a file", func(t *testing.T, dir string) {
			path := filepath.Join(dir, "staging")
			if err := os.WriteFile(path, nil, 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TEMP_LOCATION", path)
		}, "TEMP_LOCATION"},
		{"invalid database", func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "gubber.db"), []byte("invalid SQLite database"), 0600); err != nil {
				t.Fatal(err)
			}
		}, "not a database"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("LOCATION", root)
			t.Setenv("TEMP_LOCATION", t.TempDir())
			t.Setenv("INTERVAL", "3600")
			test.set(t, root)
			_, db, err := NewConfig()
			if db != nil {
				t.Cleanup(func() { _ = db.Close() })
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected error containing %q, got %v", test.want, err)
			}
		})
	}
}
