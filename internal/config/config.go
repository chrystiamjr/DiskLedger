package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds user settings loaded from ~/.config/heap-sweeper/config.conf.
type Config struct {
	ScanFolders      []string
	MinAgeDays       int
	MinSizeMB        int
	ExcludedPatterns []string
	AppDetection     bool
}

const (
	defaultScanFolders      = "$HOME:/tmp:/var/tmp"
	defaultMinAgeDays       = 7
	defaultMinSizeMB        = 10
	defaultExcludedPatterns = "node_modules,.git"
)

// Load reads configPath and overlays its key=value settings onto defaults.
// A missing file returns defaults with a nil error.
func Load(configPath, homeDir string) (Config, error) {
	if homeDir == "" {
		if h, err := os.UserHomeDir(); err == nil {
			homeDir = h
		}
	}

	cfg := Config{
		ScanFolders:      splitNonEmpty(expandHome(defaultScanFolders, homeDir), ":"),
		MinAgeDays:       defaultMinAgeDays,
		MinSizeMB:        defaultMinSizeMB,
		ExcludedPatterns: splitNonEmpty(defaultExcludedPatterns, ","),
		AppDetection:     true,
	}

	if configPath == "" {
		return cfg, nil
	}

	f, err := os.Open(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("open config %q: %w", configPath, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if val == "" {
			continue
		}

		switch key {
		case "scan_folders":
			folders := splitNonEmpty(expandHome(val, homeDir), ":")
			if len(folders) > 0 {
				cfg.ScanFolders = folders
			}
		case "min_age_days":
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 {
				return Config{}, fmt.Errorf("invalid min_age_days %q", val)
			}
			cfg.MinAgeDays = n
		case "min_size_mb":
			n, err := strconv.Atoi(val)
			if err != nil || n < 0 {
				return Config{}, fmt.Errorf("invalid min_size_mb %q", val)
			}
			cfg.MinSizeMB = n
		case "excluded_patterns":
			cfg.ExcludedPatterns = splitNonEmpty(val, ",")
		case "app_detection":
			cfg.AppDetection = val == "enabled" || val == "true"
		}
	}
	if err := scanner.Err(); err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", configPath, err)
	}

	return cfg, nil
}

func expandHome(val, homeDir string) string {
	return strings.ReplaceAll(val, "$HOME", homeDir)
}

func splitNonEmpty(raw, sep string) []string {
	parts := strings.Split(raw, sep)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
