// Package config implements botsmith's on-disk configuration file,
// ~/.botsmith/config.yaml -- the TUI's first-run setup screen writes
// this so a provider API key only has to be typed once, per
// docs/mvp-plan.md's "plain-text, greppable state" design goal.
//
// The one-shot CLI still reads BOTSMITH_API_KEY/BOTSMITH_BASE_URL/
// BOTSMITH_MODEL directly (see internal/llm.NewClientFromEnv); env
// vars always take precedence over this file when both are set (see
// cmd/botsmith/tui.go's resolution order).
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Config is the on-disk shape of ~/.botsmith/config.yaml.
type Config struct {
	APIKey  string `yaml:"api_key"`
	BaseURL string `yaml:"base_url"`
	Model   string `yaml:"model"`
}

// DefaultPath returns ~/.botsmith/config.yaml.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("config: resolve home directory: %w", err)
	}
	return filepath.Join(home, ".botsmith", "config.yaml"), nil
}

// Load reads the config file at DefaultPath. A missing file is not an
// error -- it returns (nil, nil), meaning "nothing saved yet".
func Load() (*Config, error) {
	path, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	return LoadFrom(path)
}

// LoadFrom reads the config file at an explicit path. Exported
// separately from Load so tests can point it at a temp file instead
// of the real home directory.
func LoadFrom(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config: parse %s: %w", path, err)
	}
	return &cfg, nil
}

// Save writes cfg to DefaultPath, creating ~/.botsmith if needed.
func Save(cfg Config) error {
	path, err := DefaultPath()
	if err != nil {
		return err
	}
	return SaveTo(path, cfg)
}

// SaveTo writes cfg to an explicit path. Exported separately from
// Save so tests can point it at a temp file. The file is written
// 0600 -- it holds a provider API key.
func SaveTo(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("config: create dir: %w", err)
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("config: marshal: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("config: write %s: %w", path, err)
	}
	return nil
}
