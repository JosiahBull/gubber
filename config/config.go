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
	settings, err := loadSettings(db)
	if err != nil {
		_ = db.Close()
		return nil, nil, err
	}
	return &Config{Token: os.Getenv("GITHUB_TOKEN"), Location: location, Settings: settings}, db, nil
}

func loadSettings(db *sql.DB) (state.Settings, error) {
	settings, err := state.LoadSettings(db)
	if err != nil {
		return settings, err
	}
	if value := os.Getenv("TEMP_LOCATION"); value != "" {
		settings.TempLocation = value
	}
	info, err := os.Stat(settings.TempLocation)
	if err != nil {
		return settings, fmt.Errorf("invalid TEMP_LOCATION: %w", err)
	}
	if !info.IsDir() {
		return settings, fmt.Errorf("TEMP_LOCATION is not a directory: %s", settings.TempLocation)
	}

	for name, target := range map[string]*int{"INTERVAL": &settings.Interval, "BACKUPS": &settings.Backups} {
		if value := os.Getenv(name); value != "" {
			parsed, err := strconv.Atoi(value)
			if err != nil || parsed < 1 {
				return settings, fmt.Errorf("%s must be a positive integer", name)
			}
			*target = parsed
		}
	}
	return settings, state.SaveSettings(db, settings)
}
