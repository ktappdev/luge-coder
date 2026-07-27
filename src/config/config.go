// Package config provides configuration loading and defaults for the agent.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds all agent configuration.
type Config struct {
	Model         string
	APIKey        string
	BaseURL       string
	APIStyle      string // "responses", "chat", or "messages"
	MaxIterations int
	WorkingDir    string
	SystemPrompt  string // custom system prompt from ~/.luge-coder/system-prompt.md
	AutoEdit      bool   // skip approval prompts for file changes
}

// configFile represents the ~/.luge-coder/config.json structure.
type configFile struct {
	Model         string            `json:"model"`
	BaseURL       string            `json:"base_url"`
	APIStyle      string            `json:"api_style"`
	MaxIterations int               `json:"max_iterations"`
	APIKeys       map[string]string `json:"api_keys"`
}

// ConfigFolder returns the path to ~/.luge-coder/.
func ConfigFolder() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("config folder: %w", err)
	}
	return filepath.Join(home, ".luge-coder"), nil
}

// EnsureConfigFolder creates ~/.luge-coder/ and default files if missing.
// Called once on startup before config loading.
func EnsureConfigFolder() error {
	dir, err := ConfigFolder()
	if err != nil {
		return err
	}

	// Create main directory
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("config folder: %w", err)
	}

	// Create config.json if missing
	configPath := filepath.Join(dir, "config.json")
	if _, statErr := os.Stat(configPath); os.IsNotExist(statErr) {
		defaultCfg := configFile{
			Model:         "gpt-4o-mini",
			BaseURL:       "https://api.openai.com/v1",
			APIStyle:      "responses",
			MaxIterations: 10,
			APIKeys: map[string]string{
				"openai":   "",
				"opencode": "",
				"openrouter": "",
			},
		}
		data, _ := json.MarshalIndent(defaultCfg, "", "  ")
		if err := os.WriteFile(configPath, data, 0644); err != nil {
			return fmt.Errorf("config folder: write config.json: %w", err)
		}
	}

	// Create system-prompt.md if missing
	promptPath := filepath.Join(dir, "system-prompt.md")
	if _, statErr := os.Stat(promptPath); os.IsNotExist(statErr) {
		defaultPrompt := "You are a coding assistant with access to file system and shell tools. "
		if err := os.WriteFile(promptPath, []byte(defaultPrompt), 0644); err != nil {
			return fmt.Errorf("config folder: write system-prompt.md: %w", err)
		}
	}

	// Create sessions/ directory
	sessionsDir := filepath.Join(dir, "sessions")
	if err := os.MkdirAll(sessionsDir, 0755); err != nil {
		return fmt.Errorf("config folder: %w", err)
	}

	return nil
}

// loadConfigFile reads ~/.luge-coder/config.json. Returns nil if not found.
func loadConfigFile() (*configFile, error) {
	dir, err := ConfigFolder()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("config.json: %w", err)
	}
	var cfg configFile
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config.json: %w", err)
	}
	return &cfg, nil
}

// LoadSystemPrompt reads ~/.luge-coder/system-prompt.md if it exists.
// Returns empty string if the file is missing.
func LoadSystemPrompt() (string, error) {
	dir, err := ConfigFolder()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "system-prompt.md")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// Load reads configuration with priority: env vars > config.json > defaults.
// CLI flags are applied by the caller (main.loadConfig).
// EnsureConfigFolder should be called before Load.
func Load() (*Config, error) {
	// Load .env file if it exists (ignore error if missing)
	_ = godotenv.Load()

	// Load config.json (used as fallback for unset env vars)
	fileCfg, _ := loadConfigFile()

	// Helper: env var, then config file, then default
	getVal := func(envVar, fileVal, defaultVal string) string {
		if v := os.Getenv(envVar); v != "" {
			return v
		}
		if fileVal != "" {
			return fileVal
		}
		return defaultVal
	}

	var fileModel, fileBaseURL, fileAPIStyle string
	if fileCfg != nil {
		fileModel = fileCfg.Model
		fileBaseURL = fileCfg.BaseURL
		fileAPIStyle = fileCfg.APIStyle
	}

	cfg := &Config{
		Model:    getVal("OPENAI_MODEL", fileModel, "gpt-4o-mini"),
		BaseURL:  getVal("OPENAI_BASE_URL", fileBaseURL, "https://api.openai.com/v1"),
		APIStyle: getVal("OPENAI_API_STYLE", fileAPIStyle, "responses"),
	}

	// MaxIterations: env > config.json > 10
	if maxIter := os.Getenv("OPENAI_MAX_ITERATIONS"); maxIter != "" {
		if _, err := fmt.Sscanf(maxIter, "%d", &cfg.MaxIterations); err != nil {
			cfg.MaxIterations = 10
		}
	} else if fileCfg != nil && fileCfg.MaxIterations > 0 {
		cfg.MaxIterations = fileCfg.MaxIterations
	} else {
		cfg.MaxIterations = 10
	}

	// API key fallback chain: env vars first, then config.json api_keys
	cfg.APIKey = os.Getenv("OPENAI_API_KEY")
	if cfg.APIKey == "" {
		cfg.APIKey = os.Getenv("OPENCODE_API_KEY")
	}
	if cfg.APIKey == "" {
		cfg.APIKey = os.Getenv("OPENROUTER_API_KEY")
	}
	// Config.json api_keys as final fallback
	if cfg.APIKey == "" && fileCfg != nil && fileCfg.APIKeys != nil {
		if v := fileCfg.APIKeys["openai"]; v != "" {
			cfg.APIKey = v
		}
	}
	if cfg.APIKey == "" && fileCfg != nil && fileCfg.APIKeys != nil {
		if v := fileCfg.APIKeys["opencode"]; v != "" {
			cfg.APIKey = v
		}
	}
	if cfg.APIKey == "" && fileCfg != nil && fileCfg.APIKeys != nil {
		if v := fileCfg.APIKeys["openrouter"]; v != "" {
			cfg.APIKey = v
		}
	}

	// Auto-detect API style: opencode.ai uses chat completions
	if cfg.APIStyle == "responses" && strings.Contains(cfg.BaseURL, "opencode.ai") {
		cfg.APIStyle = "chat"
	}

	// Load custom system prompt
	if prompt, err := LoadSystemPrompt(); err == nil {
		cfg.SystemPrompt = prompt
	}

	return cfg, nil
}

// Validate checks required fields.
func (c *Config) Validate() error {
	if c.APIKey == "" {
		return fmt.Errorf("OPENAI_API_KEY, OPENCODE_API_KEY, or OPENROUTER_API_KEY is required")
	}
	return nil
}
