// Package settings keeps what the user chose: the items the strip shows,
// the counted connection and how the history window adds days up. They
// live in settings.json in the app's folder, written whole each time.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/dzshzx/traffic-meter/internal/history"
	"github.com/dzshzx/traffic-meter/internal/strip"
)

// Settings are the user's choices.
type Settings struct {
	// Items are the strip's items, in any order: the strip has its own.
	Items []strip.Item `json:"items"`
	// Connection is the description of the counted connection; empty picks
	// the busiest one.
	Connection string `json:"connection"`
	// Period is how the history window adds days up.
	Period history.Period `json:"history_period"`
	// WeekStartsSunday numbers weeks from Sunday rather than Monday.
	WeekStartsSunday bool `json:"week_starts_sunday"`
}

// Default is a new installation's settings: what the maintainer's
// TrafficMonitor showed, and its history window's year view.
func Default() Settings {
	return Settings{
		Items:            append([]strip.Item(nil), strip.Default...),
		Period:           history.ByYear,
		WeekStartsSunday: true,
	}
}

// Shows reports whether the strip shows item.
func (s Settings) Shows(item strip.Item) bool {
	for _, i := range s.Items {
		if i == item {
			return true
		}
	}
	return false
}

// Toggle shows item if it is hidden and hides it if it shows.
func (s *Settings) Toggle(item strip.Item) {
	var out []strip.Item
	found := false
	for _, i := range s.Items {
		if i == item {
			found = true
			continue
		}
		out = append(out, i)
	}
	if !found {
		out = append(out, item)
	}
	s.Items = out
}

// Load reads the settings at path; a missing or unreadable file gives the
// defaults, and anything it names that this version does not know is
// dropped.
func Load(path string) Settings {
	s := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var read Settings
	if json.Unmarshal(data, &read) != nil {
		return s
	}
	var items []strip.Item
	for _, i := range read.Items {
		if strip.Valid(string(i)) {
			items = append(items, i)
		}
	}
	read.Items = items
	if read.Period < history.ByDay || read.Period > history.ByYear {
		read.Period = s.Period
	}
	return read
}

// Save writes the settings to path through a temporary file, so that a
// crash leaves the old file or the new one.
func Save(path string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
