// Package config reads and creates Navidap JSON configuration files.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// Config contains persisted settings. Environment and flag overrides belong to
// the caller, not this package.
type Config struct {
	Server         string `json:"server"`
	Username       string `json:"username"`
	Password       string `json:"password,omitempty"`
	Destination    string `json:"destination"`
	Playlist       string `json:"playlist"`
	PlaylistID     string `json:"playlist_id,omitempty"`
	FilenameFormat string `json:"filename_format"`
}

// Defaults returns settings used when a JSON field or optional file is absent.
func Defaults() Config {
	return Config{Playlist: "DAP", FilenameFormat: "{song_name}"}
}

// DefaultPath returns the platform config path without creating any files.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate config directory: %w", err)
	}
	return filepath.Join(dir, "navidap", "config.json"), nil
}

// Load overlays one JSON object on Defaults. Only an absent optional file is
// ignored; Load never creates files or directories. On Unix, all config files
// must have no group or world permissions, even when they contain no password.
// JSON errors are deliberately generic so field names and values cannot leak.
func Load(path string, required bool) (Config, error) {
	cfg := Defaults()
	file, err := os.Open(path)
	if err != nil {
		if !required && errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("open config: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return Config{}, fmt.Errorf("stat config: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Config{}, errors.New("config must be a regular file")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return Config{}, errors.New("config must not grant group or world permissions; use mode 0600")
	}
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	// A pointer distinguishes a JSON null from an object without losing defaults.
	candidate := &cfg
	if err := decoder.Decode(&candidate); err != nil || candidate == nil {
		return Config{}, errors.New("invalid config JSON: expected an object with known fields")
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		return Config{}, errors.New("invalid config JSON: unexpected trailing data")
	}
	return cfg, nil
}

// Init exclusively creates a private starter config and any missing parent
// directories. Existing files and existing directory permissions are unchanged.
func Init(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("create config: %w", err)
	}
	cfg := Defaults()
	cfg.Server = "https://music.example.com"
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(cfg); err != nil {
		file.Close()
		return errors.New("write starter config failed")
	}
	if err := file.Close(); err != nil {
		return errors.New("close starter config failed")
	}
	return nil
}
