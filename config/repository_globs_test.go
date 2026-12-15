package config

import (
	"os"
	"strings"
	"testing"
)

func TestAllowsRepo(t *testing.T) {
	include, err := parseRepoGlobs("INCLUDE_REPOS", " My-Org/tool-*, docs, another-org/service-[12] ")
	if err != nil {
		t.Fatal(err)
	}
	exclude, err := parseRepoGlobs("EXCLUDE_REPOS", "*/tool-sandbox, another-org/service-2")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{includeGlobs: include, excludeGlobs: exclude}
	for _, test := range []struct {
		repo string
		want bool
	}{
		{"MY-ORG/Tool-Build", true},
		{"my-org/tool-sandbox", false},
		{"my-org/other", false},
		{"different-owner/docs", true},
		{"different-owner/tool-build", false},
		{"another-org/service-1", true},
		{"another-org/service-2", false},
		{"another-org/service-3", false},
	} {
		if got := cfg.AllowsRepo(test.repo); got != test.want {
			t.Errorf("AllowsRepo(%q) = %t, want %t", test.repo, got, test.want)
		}
	}
	if !(&Config{}).AllowsRepo("any-owner/any-repo") {
		t.Fatal("an empty filter should allow all repositories")
	}
	if (&Config{excludeGlobs: []string{"archive-*"}}).AllowsRepo("any-owner/archive-old") {
		t.Fatal("exclusions must apply without an inclusion list")
	}
}

func TestRepositoryFiltersPersistAndCanBeCleared(t *testing.T) {
	t.Setenv("LOCATION", t.TempDir())
	t.Setenv("TEMP_LOCATION", t.TempDir())
	t.Setenv("INCLUDE_REPOS", "team/*")
	t.Setenv("EXCLUDE_REPOS", "team/test-*")

	cfg, db, err := NewConfig()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if !cfg.AllowsRepo("team/production") || cfg.AllowsRepo("team/test-example") || cfg.AllowsRepo("other/production") {
		t.Fatal("unexpected filter results")
	}

	if err := os.Unsetenv("INCLUDE_REPOS"); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("EXCLUDE_REPOS"); err != nil {
		t.Fatal(err)
	}
	cfg, db, err = NewConfig()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if cfg.AllowsRepo("team/test-example") || cfg.AllowsRepo("other/production") {
		t.Fatal("saved filters should still be active")
	}

	t.Setenv("INCLUDE_REPOS", "")
	t.Setenv("EXCLUDE_REPOS", "")
	cfg, db, err = NewConfig()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if !cfg.AllowsRepo("team/test-example") || !cfg.AllowsRepo("other/production") {
		t.Fatal("explicit empty variables should clear the filters")
	}
}

func TestRepositoryFiltersRejectMalformedGlobs(t *testing.T) {
	t.Setenv("LOCATION", t.TempDir())
	t.Setenv("TEMP_LOCATION", t.TempDir())
	t.Setenv("INCLUDE_REPOS", "team/repo-[")
	t.Setenv("EXCLUDE_REPOS", "")
	_, _, err := NewConfig()
	if err == nil || !strings.Contains(err.Error(), "INCLUDE_REPOS") {
		t.Fatalf("expected invalid include glob error, got %v", err)
	}
}
