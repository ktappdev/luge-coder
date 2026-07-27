package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// configTOML represents the ~/.luge-coder/config.toml structure.
type configTOML struct {
	Model    modelSection    `toml:"model"`
	Provider providerSection `toml:"provider"`
	APIKeys  apiKeysSection  `toml:"api_keys"`
	Behavior behaviorSection `toml:"behavior"`
	Session  sessionSection  `toml:"session"`
}

type modelSection struct {
	Name          string `toml:"name"`
	APIStyle      string `toml:"api_style"`
	MaxIterations int    `toml:"max_iterations"`
}

type providerSection struct {
	BaseURL string `toml:"base_url"`
}

type apiKeysSection struct {
	OpenAI     string `toml:"openai"`
	Opencode   string `toml:"opencode"`
	OpenRouter string `toml:"openrouter"`
}

type behaviorSection struct {
	AutoEdit bool `toml:"auto_edit"`
}

type sessionSection struct {
	Persist bool   `toml:"persist"`
	DBPath  string `toml:"db_path"`
}

// defaultConfigTOML returns the default config.toml content.
func defaultConfigTOML() string {
	return `# Luge Coder Configuration
# Settings here override defaults. Environment variables override this file.
# CLI flags override everything.

[model]
# Model name to use
name = "gpt-4o-mini"
# API style: "responses" (OpenAI), "chat" (Chat Completions), "messages" (Anthropic)
api_style = "responses"
# Maximum agent loop iterations
max_iterations = 10

[provider]
# Base URL for LLM API endpoint
# OpenAI: https://api.openai.com/v1
# opencode-go: https://opencode.ai/zen/go/v1
# OpenRouter: https://openrouter.ai/api/v1
# Ollama: http://localhost:11434/v1
base_url = "https://api.openai.com/v1"

[api_keys]
# API keys — env vars preferred for security, these are fallback
# OPENAI_API_KEY, OPENCODE_API_KEY, OPENROUTER_API_KEY
openai = ""
opencode = ""
openrouter = ""

[behavior]
# Auto-approve file edits without prompting
# true = no approval prompts (good for one-shot mode)
# false = require y/n approval before write_file/edit_file
auto_edit = false

[session]
# Save conversation history to SQLite
persist = true
# Session DB path (relative to ~/.luge-coder/)
db_path = "sessions/sessions.db"
`
}

// loadConfigTOML reads ~/.luge-coder/config.toml. Returns nil if not found.
func loadConfigTOML() (*configTOML, error) {
	dir, err := ConfigFolder()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "config.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("config.toml: %w", err)
	}
	var cfg configTOML
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return nil, fmt.Errorf("config.toml: %w", err)
	}
	return &cfg, nil
}

// loadConfigJSON reads ~/.luge-coder/config.json for backward compatibility.
// Returns nil if not found.
func loadConfigJSON() (*configFile, error) {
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
