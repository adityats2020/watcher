package policy

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// UserConfig provides simple, universal checkpoint thresholds across all AI tools,
// loaded from <rootDir>/.watcher/config.json.
type UserConfig struct {
	CheckpointTokens int64 `json:"checkpoint_tokens,omitempty"`
	CheckpointTurns  int   `json:"checkpoint_turns,omitempty"`
}

// LoadUserConfig loads <rootDir>/.watcher/config.json if present; returns zero-value defaults otherwise.
func LoadUserConfig(rootDir string) UserConfig {
	if rootDir == "" {
		return UserConfig{}
	}
	data, err := os.ReadFile(filepath.Join(rootDir, ".watcher", "config.json"))
	if err != nil {
		return UserConfig{}
	}
	var cfg UserConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return UserConfig{}
	}
	return cfg
}
