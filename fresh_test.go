package main

import (
	"os"
	"path/filepath"
	"testing"
)

// countActive reports how many rules would actually be applied.
func countActive(c *Config) int {
	n := 0
	for _, r := range c.Rules {
		if r.Enabled {
			n++
		}
	}
	return n
}

// A fresh extract must not remap anything: the program ships no settings file,
// creates one on first run, and that file has no rules and remapping off.
func TestFreshInstallRemapsNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keyboard-manager.json")

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a fresh folder should not contain a settings file")
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Enabled {
		t.Error("a fresh install must start with remapping off")
	}
	if len(cfg.Rules) != 0 {
		t.Errorf("a fresh install must start with no rules, got %d", len(cfg.Rules))
	}
	if got := countActive(cfg); got != 0 {
		t.Errorf("a fresh install must have 0 active rules, got %d", got)
	}

	idx, warns := Compile(cfg.Rules)
	if len(warns) != 0 {
		t.Errorf("unexpected warnings: %v", warns)
	}
	if len(idx) != 0 {
		t.Errorf("a fresh install must not remap any key, got %d shortcuts", len(idx))
	}

	// The created file must say the same thing if it is read back.
	reloaded, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Enabled || countActive(reloaded) != 0 {
		t.Error("the file written on first run must itself have no active rules")
	}
}

// An existing settings file must never be rewritten by loading it.
func TestLoadConfigDoesNotTouchExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keyboard-manager.json")
	original := `{
  "version": 1,
  "enabled": true,
  "startWithWindows": true,
  "rules": [
    {"id": "mine", "from": "CapsLock", "to": "Escape", "enabled": true}
  ]
}
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if countActive(cfg) != 1 || !cfg.Enabled || !cfg.StartWithWindows {
		t.Fatalf("existing settings were not honoured: %+v", cfg)
	}

	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		t.Error("loading settings must not rewrite the user's file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != original {
		t.Error("the user's settings file was changed by loading it")
	}
}

// The examples file is documentation and must never be picked up as settings.
func TestExamplesFileIsNotTheConfig(t *testing.T) {
	if filepath.Base(configPath()) != "keyboard-manager.json" {
		t.Fatalf("configPath must point at keyboard-manager.json, got %q", configPath())
	}
}
