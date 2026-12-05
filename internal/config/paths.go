package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// ConfigDir returns the platform-appropriate config directory.
func ConfigDir() string {
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			fmt.Fprintf(os.Stderr, "subtitle-forge: warning: cannot determine home directory: %v\n", err)
			return filepath.Join(".", ".subtitle-forge")
		}
		return filepath.Join(home, "Library", "Application Support", "subtitle-forge")
	case "windows":
		if appdata := os.Getenv("APPDATA"); appdata != "" {
			return filepath.Join(appdata, "subtitle-forge")
		}
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "AppData", "Roaming", "subtitle-forge")
	default: // linux and others
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
			return filepath.Join(xdg, "subtitle-forge")
		}
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			fmt.Fprintf(os.Stderr, "subtitle-forge: warning: cannot determine home directory: %v\n", err)
			return filepath.Join(".", ".subtitle-forge")
		}
		return filepath.Join(home, ".config", "subtitle-forge")
	}
}

// ConfigFilePath returns the full path to config.toml.
func ConfigFilePath() string {
	return filepath.Join(ConfigDir(), "config.toml")
}

// KeysFilePath returns the full path to keys.json.
func KeysFilePath() string {
	return filepath.Join(ConfigDir(), "keys.json")
}

// EnsureConfigDir creates the config directory if it doesn't exist.
func EnsureConfigDir() error {
	return os.MkdirAll(ConfigDir(), 0700)
}
