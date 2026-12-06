package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Rule is one remap, as stored in the config file.
type Rule struct {
	ID      string `json:"id"`
	From    string `json:"from"`
	To      string `json:"to"`
	App     string `json:"app,omitempty"`
	Enabled bool   `json:"enabled"`
}

// Config is the whole settings file.
type Config struct {
	Version          int    `json:"version"`
	Enabled          bool   `json:"enabled"`
	StartWithWindows bool   `json:"startWithWindows"`
	Rules            []Rule `json:"rules"`
}

// defaultConfig is what a fresh install starts with: no rules and remapping
// off, so nothing is ever remapped before the user has saved a rule himself.
func defaultConfig() *Config {
	return &Config{Version: 1, Enabled: false, Rules: []Rule{}}
}

// configPath prefers a file next to the exe, and falls back to the user's
// config folder when that folder is read-only (for example Program Files).
func configPath() string {
	if p := os.Getenv("KM_CONFIG"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		probe := filepath.Join(dir, ".km-write-probe")
		if f, err := os.Create(probe); err == nil {
			f.Close()
			os.Remove(probe)
			return filepath.Join(dir, "keyboard-manager.json")
		}
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = "."
	}
	return filepath.Join(dir, "KeyboardManager", "keyboard-manager.json")
}

// LoadConfig reads the settings file, creating a default one when it is missing.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			cfg := defaultConfig()
			if serr := SaveConfig(path, cfg); serr != nil {
				return cfg, serr
			}
			return cfg, nil
		}
		return defaultConfig(), err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaultConfig(), fmt.Errorf("config file %s is not valid JSON: %v", path, err)
	}
	if cfg.Rules == nil {
		cfg.Rules = []Rule{}
	}
	if cfg.Version == 0 {
		cfg.Version = 1
	}
	return &cfg, nil
}

// SaveConfig writes the settings file atomically.
func SaveConfig(path string, cfg *Config) error {
	if cfg.Rules == nil {
		cfg.Rules = []Rule{}
	}
	cfg.Version = 1
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// compiledRule is a Rule with its shortcuts already parsed.
type compiledRule struct {
	ID   string
	From Chord
	To   Chord
	App  string // lower-case exe name; empty means every app
	Raw  Rule
}

func appKey(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// Accept "chrome.exe", "chrome" or a full path.
	s = strings.ReplaceAll(s, "\\", "/")
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	s = strings.ToLower(s)
	if !strings.Contains(s, ".") {
		s += ".exe"
	}
	return s
}

// Compile parses every enabled rule, returning the index the engine uses and a
// list of human-readable warnings for rules that could not be used.
func Compile(rules []Rule) (map[Chord][]compiledRule, []string) {
	index := make(map[Chord][]compiledRule, len(rules))
	var warnings []string
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		from, err := ParseChord(r.From)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("rule %q skipped: %v", r.From, err))
			continue
		}
		to, err := ParseChord(r.To)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("rule %q -> %q skipped: %v", r.From, r.To, err))
			continue
		}
		if from == to {
			warnings = append(warnings, fmt.Sprintf("rule %q skipped: it maps a shortcut to itself", r.From))
			continue
		}
		cr := compiledRule{ID: r.ID, From: from, To: to, App: appKey(r.App), Raw: r}
		index[from] = append(index[from], cr)
	}
	return index, warnings
}
