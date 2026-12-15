package config

import (
	"fmt"
	"path"
	"strings"
)

func parseRepoGlobs(variable, value string) ([]string, error) {
	var patterns []string
	for _, entry := range strings.Split(value, ",") {
		pattern := strings.ToLower(strings.TrimSpace(entry))
		if pattern == "" {
			continue
		}
		if _, err := path.Match(pattern, ""); err != nil {
			return nil, fmt.Errorf("%s pattern %q: %w", variable, entry, err)
		}
		patterns = append(patterns, pattern)
	}
	return patterns, nil
}

// AllowsRepo determines whether a GitHub owner/repo is eligible for backup.
func (c *Config) AllowsRepo(fullName string) bool {
	fullName = strings.ToLower(fullName)
	return !matchesRepo(c.excludeGlobs, fullName) &&
		(len(c.includeGlobs) == 0 || matchesRepo(c.includeGlobs, fullName))
}

func matchesRepo(patterns []string, fullName string) bool {
	name := path.Base(fullName)
	for _, pattern := range patterns {
		target := fullName
		if !strings.Contains(pattern, "/") {
			target = name
		}
		if matched, _ := path.Match(pattern, target); matched {
			return true
		}
	}
	return false
}
