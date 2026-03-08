package hotreload

import (
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/BurntSushi/toml"
)

// FileConfig represents configuration loaded from .hotreload.toml.
type FileConfig struct {
	Root     string `toml:"root"`
	Build    string `toml:"build"`
	Exec     string `toml:"exec"`
	Debounce string `toml:"debounce"`
}

// LoadFileConfig loads configuration from the given TOML file if it exists.
// Returns (nil, nil) when the file is not present.
func LoadFileConfig(path string, logger *slog.Logger) (*FileConfig, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("open config file %s: %w", path, err)
	}
	defer f.Close()

	var cfg FileConfig
	if _, err := toml.NewDecoder(f).Decode(&cfg); err != nil {
		return nil, fmt.Errorf("decode config file %s: %w", path, err)
	}

	if logger != nil {
		logger.Info("[HOTRELOAD] loaded config file", "path", path)
	}

	return &cfg, nil
}

