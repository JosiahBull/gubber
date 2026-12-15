package config

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"

	"github.com/josiahbull/gubber/state"
)

type Config struct {
	Token    string
	Location string
	state.Settings
	includeGlobs []string
	excludeGlobs []string
}

func NewConfig() (*Config, *sql.DB, error) {
	location := os.Getenv("LOCATION")
	if location == "" {
		return nil, nil, fmt.Errorf("LOCATION must specify a backup directory")
	}
	db, err := state.Open(location)
	if err != nil {
		return nil, nil, err
	}
	cfg, err := loadConfig(db, location)
	if err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	return cfg, db, nil
}

func loadConfig(db *sql.DB, location string) (*Config, error) {
	settings, err := state.LoadSettings(db)
	if err != nil {
		return nil, err
	}
	if value := os.Getenv("TEMP_LOCATION"); value != "" {
		settings.TempLocation = value
	}
	info, err := os.Stat(settings.TempLocation)
	if err != nil {
		return nil, fmt.Errorf("invalid TEMP_LOCATION: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("TEMP_LOCATION is not a directory: %s", settings.TempLocation)
	}

	if value := os.Getenv("INTERVAL"); value != "" {
		seconds, err := strconv.Atoi(value)
		if err != nil || seconds < 1 {
			return nil, fmt.Errorf("INTERVAL must be a positive integer")
		}
		settings.Interval = seconds
	}
	if value, set := os.LookupEnv("INCLUDE_REPOS"); set {
		settings.IncludeRepos = value
	}
	if value, set := os.LookupEnv("EXCLUDE_REPOS"); set {
		settings.ExcludeRepos = value
	}
	include, err := parseRepoGlobs("INCLUDE_REPOS", settings.IncludeRepos)
	if err != nil {
		return nil, err
	}
	exclude, err := parseRepoGlobs("EXCLUDE_REPOS", settings.ExcludeRepos)
	if err != nil {
		return nil, err
	}
	if err := state.SaveSettings(db, settings); err != nil {
		return nil, err
	}
	return &Config{
		Token:        os.Getenv("GITHUB_TOKEN"),
		Location:     location,
		Settings:     settings,
		includeGlobs: include,
		excludeGlobs: exclude,
	}, nil
}
