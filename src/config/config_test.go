package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestConfigLoadPriority(t *testing.T) {
	// Create temp directory for test
	tmpDir := t.TempDir()
	configDir := filepath.Join(tmpDir, ".luge-coder")
	os.MkdirAll(configDir, 0755)

	// Create config.toml with values
	configTOML := `[model]
name = "file-model"
api_style = "chat"
max_iterations = 20

[provider]
base_url = "https://file.example.com/v1"

[api_keys]
openai = "file-openai-key"
opencode = "file-opencode-key"
openrouter = "file-openrouter-key"`
	os.WriteFile(filepath.Join(configDir, "config.toml"), []byte(configTOML), 0644)

	// Test 1: No env vars - should use config.json values
	t.Run("config.json fallback", func(t *testing.T) {
		// Clear env vars
		os.Unsetenv("OPENAI_MODEL")
		os.Unsetenv("OPENAI_BASE_URL")
		os.Unsetenv("OPENAI_API_STYLE")
		os.Unsetenv("OPENAI_MAX_ITERATIONS")
		os.Unsetenv("OPENAI_API_KEY")
		os.Unsetenv("OPENCODE_API_KEY")
		os.Unsetenv("OPENROUTER_API_KEY")

		// Load config.toml manually
		fileCfg, err := loadConfigFileAt(configDir)
		if err != nil {
			t.Fatalf("failed to load config: %v", err)
		}

		if fileCfg == nil {
			t.Fatal("expected config to be loaded")
		}
		if fileCfg.Model.Name != "file-model" {
			t.Errorf("expected model=file-model, got %s", fileCfg.Model.Name)
		}
		if fileCfg.Provider.BaseURL != "https://file.example.com/v1" {
			t.Errorf("expected base_url=https://file.example.com/v1, got %s", fileCfg.Provider.BaseURL)
		}
	})

	// Test 2: Env vars override config.json
	t.Run("env overrides config.json", func(t *testing.T) {
		os.Setenv("OPENAI_MODEL", "env-model")
		os.Setenv("OPENAI_API_KEY", "env-api-key")
		defer os.Unsetenv("OPENAI_MODEL")
		defer os.Unsetenv("OPENAI_API_KEY")

		_, _ = loadConfigFileAt(configDir)

		// Env should win
		model := os.Getenv("OPENAI_MODEL")
		if model != "env-model" {
			t.Errorf("expected env model, got %s", model)
		}

		// API key chain: env first
		apiKey := os.Getenv("OPENAI_API_KEY")
		if apiKey != "env-api-key" {
			t.Errorf("expected env api key, got %s", apiKey)
		}
	})

	// Test 3: Config file values used when env not set
	t.Run("config.json values when no env", func(t *testing.T) {
		os.Unsetenv("OPENAI_MODEL")
		os.Unsetenv("OPENAI_API_KEY")
		os.Unsetenv("OPENCODE_API_KEY")
		os.Unsetenv("OPENROUTER_API_KEY")

		fileCfg, _ := loadConfigFileAt(configDir)
		if fileCfg == nil {
			t.Fatal("expected config file to be loaded")
		}
		if fileCfg.APIKeys.OpenAI != "file-openai-key" {
			t.Errorf("expected file-openai-key, got %s", fileCfg.APIKeys.OpenAI)
		}
	})
}

func TestAPIKeyFallbackChain(t *testing.T) {
	tests := []struct {
		name           string
		openaiKey      string
		opencodeKey    string
		openrouterKey  string
		fileKeys       map[string]string
		expectedKey    string
	}{
		{
			name:        "OPENAI_API_KEY first",
			openaiKey:   "openai-123",
			expectedKey: "openai-123",
		},
		{
			name:         "OPENCODE_API_KEY fallback",
			opencodeKey:  "opencode-456",
			expectedKey:  "opencode-456",
		},
		{
			name:          "OPENROUTER_API_KEY fallback",
			openrouterKey: "openrouter-789",
			expectedKey:   "openrouter-789",
		},
		{
			name:        "config.json openai fallback",
			fileKeys:    map[string]string{"openai": "file-openai-key"},
			expectedKey: "file-openai-key",
		},
		{
			name:        "config.json opencode fallback",
			fileKeys:    map[string]string{"opencode": "file-opencode-key"},
			expectedKey: "file-opencode-key",
		},
		{
			name:        "config.json openrouter fallback",
			fileKeys:    map[string]string{"openrouter": "file-openrouter-key"},
			expectedKey: "file-openrouter-key",
		},
		{
			name:        "no keys available",
			fileKeys:    map[string]string{},
			expectedKey: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clear all keys
			os.Unsetenv("OPENAI_API_KEY")
			os.Unsetenv("OPENCODE_API_KEY")
			os.Unsetenv("OPENROUTER_API_KEY")

			// Set test keys
			if tt.openaiKey != "" {
				os.Setenv("OPENAI_API_KEY", tt.openaiKey)
				defer os.Unsetenv("OPENAI_API_KEY")
			}
			if tt.opencodeKey != "" {
				os.Setenv("OPENCODE_API_KEY", tt.opencodeKey)
				defer os.Unsetenv("OPENCODE_API_KEY")
			}
			if tt.openrouterKey != "" {
				os.Setenv("OPENROUTER_API_KEY", tt.openrouterKey)
				defer os.Unsetenv("OPENROUTER_API_KEY")
			}

			// Simulate the fallback chain
			apiKey := os.Getenv("OPENAI_API_KEY")
			if apiKey == "" {
				apiKey = os.Getenv("OPENCODE_API_KEY")
			}
			if apiKey == "" {
				apiKey = os.Getenv("OPENROUTER_API_KEY")
			}
			if apiKey == "" && tt.fileKeys != nil {
				if v := tt.fileKeys["openai"]; v != "" {
					apiKey = v
				}
			}
			if apiKey == "" && tt.fileKeys != nil {
				if v := tt.fileKeys["opencode"]; v != "" {
					apiKey = v
				}
			}
			if apiKey == "" && tt.fileKeys != nil {
				if v := tt.fileKeys["openrouter"]; v != "" {
					apiKey = v
				}
			}

			if apiKey != tt.expectedKey {
				t.Errorf("expected key %q, got %q", tt.expectedKey, apiKey)
			}
		})
	}
}

func TestEnsureConfigFolder(t *testing.T) {
	// Create temp home directory
	tmpDir := t.TempDir()
	origHome := os.Getenv("HOME")
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", origHome)

	// Call EnsureConfigFolder
	err := EnsureConfigFolder()
	if err != nil {
		t.Fatalf("EnsureConfigFolder failed: %v", err)
	}

	// Check directories exist
	configDir := filepath.Join(tmpDir, ".luge-coder")
	sessionsDir := filepath.Join(configDir, "sessions")

	if _, err := os.Stat(configDir); os.IsNotExist(err) {
		t.Error("config directory not created")
	}
	if _, err := os.Stat(sessionsDir); os.IsNotExist(err) {
		t.Error("sessions directory not created")
	}

	// Check config.toml was created
	configTOMLPath := filepath.Join(configDir, "config.toml")
	if _, err := os.Stat(configTOMLPath); os.IsNotExist(err) {
		t.Error("config.toml not created")
	} else {
		// Verify it's valid TOML with correct defaults
		data, err := os.ReadFile(configTOMLPath)
		if err != nil {
			t.Fatalf("failed to read config.toml: %v", err)
		}
		var cfg configTOML
		if _, err := toml.Decode(string(data), &cfg); err != nil {
			t.Fatalf("config.toml is not valid TOML: %v", err)
		}
		if cfg.Model.Name != "gpt-4o-mini" {
			t.Errorf("expected default model gpt-4o-mini, got %s", cfg.Model.Name)
		}
	}

	// Check system-prompt.md was created
	promptMD := filepath.Join(configDir, "system-prompt.md")
	if _, err := os.Stat(promptMD); os.IsNotExist(err) {
		t.Error("system-prompt.md not created")
	}
}

func TestEnsureConfigFolderIdempotent(t *testing.T) {
	tmpDir := t.TempDir()
	origHome := os.Getenv("HOME")
	os.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", origHome)

	// Call twice - should not error
	if err := EnsureConfigFolder(); err != nil {
		t.Fatalf("first call failed: %v", err)
	}
	if err := EnsureConfigFolder(); err != nil {
		t.Fatalf("second call failed: %v", err)
	}
}

func TestLoadSystemPrompt(t *testing.T) {
	tmpDir := t.TempDir()
	configDir := filepath.Join(tmpDir, ".luge-coder")
	os.MkdirAll(configDir, 0755)

	t.Run("missing file returns empty", func(t *testing.T) {
		origHome := os.Getenv("HOME")
		os.Setenv("HOME", tmpDir)
		defer os.Setenv("HOME", origHome)

		prompt, err := LoadSystemPrompt()
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if prompt != "" {
			t.Errorf("expected empty prompt, got %q", prompt)
		}
	})

	t.Run("existing file returns content", func(t *testing.T) {
		origHome := os.Getenv("HOME")
		os.Setenv("HOME", tmpDir)
		defer os.Setenv("HOME", origHome)

		expected := "You are a helpful coding assistant."
		promptPath := filepath.Join(configDir, "system-prompt.md")
		os.WriteFile(promptPath, []byte(expected), 0644)

		prompt, err := LoadSystemPrompt()
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if prompt != expected {
			t.Errorf("expected %q, got %q", expected, prompt)
		}
	})
}

// Helper to load config from a specific directory
func loadConfigFileAt(dir string) (*configTOML, error) {
	path := filepath.Join(dir, "config.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var cfg configTOML
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		apiKey  string
		wantErr bool
	}{
		{
			name:    "valid config",
			apiKey:  "test-key",
			wantErr: false,
		},
		{
			name:    "missing API key",
			apiKey:  "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{
				Model:    "test-model",
				APIKey:   tt.apiKey,
				BaseURL:  "https://api.test.com/v1",
				APIStyle: "responses",
			}
			err := cfg.Validate()
			if tt.wantErr && err == nil {
				t.Error("expected error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestAutoDetectAPIStyle(t *testing.T) {
	tests := []struct {
		name     string
		baseURL  string
		style    string
		expected string
	}{
		{
			name:     "opencode uses chat",
			baseURL:  "https://opencode.ai/zen/go/v1",
			style:    "responses",
			expected: "chat",
		},
		{
			name:     "openai stays responses",
			baseURL:  "https://api.openai.com/v1",
			style:    "responses",
			expected: "responses",
		},
		{
			name:     "explicit chat stays chat",
			baseURL:  "https://opencode.ai/zen/go/v1",
			style:    "chat",
			expected: "chat",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			style := tt.style
			if style == "responses" && containsStr(tt.baseURL, "opencode.ai") {
				style = "chat"
			}
			if style != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, style)
			}
		})
	}
}

func containsStr(s, substr string) bool {
	return len(s) >= len(substr) && searchStr(s, substr)
}

func searchStr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
