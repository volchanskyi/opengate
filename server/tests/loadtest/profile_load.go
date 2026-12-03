package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// LoadProfile reads one profile from disk.
func LoadProfile(path string) (*Profile, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("read profile %s: %w", path, err)
	}
	p, err := ParseProfile(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return p, nil
}

// LoadProfileDir reads every profile in a directory, in name order.
func LoadProfileDir(dir string) ([]*Profile, error) {
	matches, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, fmt.Errorf("scan %s: %w", dir, err)
	}
	sort.Strings(matches)

	profiles := make([]*Profile, 0, len(matches))
	for _, path := range matches {
		p, err := LoadProfile(path)
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, p)
	}
	return profiles, nil
}

// loadRunProfile reads the profile a run walks, its highest phase scaled to peak machines;
// an empty path walks none, and a zero peak keeps the profile's own levels.
func loadRunProfile(path string, peak int) (*Profile, error) {
	if path == "" {
		if peak != 0 {
			return nil, errors.New("-peak-agents scales a profile, and none was given")
		}
		return nil, nil
	}
	profile, err := LoadProfile(path)
	if err != nil || peak == 0 {
		return profile, err
	}
	return profile, profile.ScaleToPeak(peak)
}
