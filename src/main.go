package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"luge/src/agent"
	"luge/src/config"
	"luge/src/ui"
)

var (
	modelFlag           string
	baseURLFlag         string
	apiStyleFlag        string
	cwdFlag             string
	systemPromptFlag    string
	autoEditFlag        bool
	requireApprovalFlag bool
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "luge",
		Short: "AI coding assistant — terminal-based coding agent",
		Long: `luge is a terminal-based AI coding assistant.

It connects to OpenAI-compatible LLM providers and provides tools for
reading, editing, and writing files, as well as running shell commands.

Interactive mode (default):
  luge

One-shot mode:
  luge run "your prompt here"

Configuration via environment variables, ~/.luge-coder/config.json, or .env file.
On first run, luge creates ~/.luge-coder/ with config.json and system-prompt.md.

Environment variables:
  OPENAI_API_KEY       — Required. Your API key.
  OPENCODE_API_KEY     — Fallback API key (opencode-go).
  OPENROUTER_API_KEY   — Fallback API key (OpenRouter).
  OPENAI_BASE_URL      — API base URL (default: https://api.openai.com/v1)
  OPENAI_API_STYLE     — API style: responses|chat (default: responses)
  OPENAI_MODEL         — Model name (default: gpt-4o-mini)
  OPENAI_MAX_ITERATIONS — Max tool-use iterations (default: 10)`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInteractive(cmd)
		},
	}

	// Global flags
	rootCmd.PersistentFlags().StringVar(&modelFlag, "model", "", "Model name (overrides OPENAI_MODEL)")
	rootCmd.PersistentFlags().StringVar(&baseURLFlag, "base-url", "", "API base URL (overrides OPENAI_BASE_URL)")
	rootCmd.PersistentFlags().StringVar(&apiStyleFlag, "api-style", "", "API style: responses|chat|messages (overrides OPENAI_API_STYLE)")
	rootCmd.PersistentFlags().StringVar(&cwdFlag, "cwd", "", "Working directory (overrides current dir)")
	rootCmd.PersistentFlags().StringVar(&systemPromptFlag, "system-prompt", "", "System prompt (file path or literal string)")
	rootCmd.PersistentFlags().BoolVar(&autoEditFlag, "auto-edit", false, "Skip approval prompts for file changes")
	rootCmd.PersistentFlags().BoolVar(&requireApprovalFlag, "require-approval", false, "Require approval for file changes (interactive mode default)")

	// run subcommand
	runCmd := &cobra.Command{
		Use:   "run [prompt]",
		Short: "Run a single prompt and exit",
		Long:  "Execute a single AI request and print the response.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runOnce(cmd, args[0])
		},
	}

	// models subcommand
	modelsCmd := &cobra.Command{
		Use:   "models",
		Short: "List available models from the configured provider",
		Long:  "Fetch and print all available models from the configured LLM provider.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runModels(cmd)
		},
	}
	rootCmd.AddCommand(runCmd)
	rootCmd.AddCommand(modelsCmd)

	// tui subcommand
	tuiCmd := &cobra.Command{
		Use:   "tui",
		Short: "Launch the terminal UI",
		Long:  "Start the interactive bubbletea-based terminal interface.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTUI(cmd)
		},
	}
	rootCmd.AddCommand(tuiCmd)

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// loadConfig reads configuration and applies CLI flag overrides.
func loadConfig() (*config.Config, error) {
	// Ensure ~/.luge-coder/ exists with default files
	if err := config.EnsureConfigFolder(); err != nil {
		return nil, fmt.Errorf("config folder: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}

	// CLI flags override env/.env
	if modelFlag != "" {
		cfg.Model = modelFlag
	}
	if baseURLFlag != "" {
		cfg.BaseURL = baseURLFlag
	}
	if apiStyleFlag != "" {
		cfg.APIStyle = apiStyleFlag
	}
	if cwdFlag != "" {
		cfg.WorkingDir = cwdFlag
	} else {
		// Default to current working directory
		if wd, err := os.Getwd(); err == nil {
			cfg.WorkingDir = wd
		}
	}

	// --system-prompt flag: file path or literal string
	if systemPromptFlag != "" {
		if data, err := os.ReadFile(systemPromptFlag); err == nil {
			cfg.SystemPrompt = strings.TrimSpace(string(data))
		} else {
			cfg.SystemPrompt = systemPromptFlag
		}
	}

	// Approval flags: --auto-edit or --require-approval
	if autoEditFlag {
		cfg.AutoEdit = true
	}
	if requireApprovalFlag {
		cfg.AutoEdit = false
	}
	if os.Getenv("LUGE_AUTO_EDIT") == "1" {
		cfg.AutoEdit = true
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

func runInteractive(cmd *cobra.Command) error {
	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("configuration error: %w", err)
	}

	// Interactive mode defaults to requiring approval
	if !autoEditFlag && !requireApprovalFlag && os.Getenv("LUGE_AUTO_EDIT") == "" {
		cfg.AutoEdit = false
	}

	ag, err := agent.New(cfg)
	if err != nil {
		return err
	}

	return agent.RunInteractive(ag)
}

func runModels(cmd *cobra.Command) error {
	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("configuration error: %w", err)
	}

	url := cfg.BaseURL + "/models"
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}

	for _, model := range result.Data {
		fmt.Println(model.ID)
	}

	return nil
}

func runOnce(cmd *cobra.Command, prompt string) error {
	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("configuration error: %w", err)
	}

	// One-shot mode defaults to auto-edit (no prompts)
	if !autoEditFlag && !requireApprovalFlag && os.Getenv("LUGE_AUTO_EDIT") == "" {
		cfg.AutoEdit = true
	}

	ag, err := agent.New(cfg)
	if err != nil {
		return err
	}

	ctx := context.Background()
	return agent.RunOnce(ctx, ag, prompt)
}

func runTUI(cmd *cobra.Command) error {
	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("configuration error: %w", err)
	}

	// TUI mode: force auto-edit. Approval prompts would deadlock behind
	// the alt screen (stdin captured by bubbletea). In-TUI approval dialog
	// is a TODO for v2.
	cfg.AutoEdit = true

	ag, err := agent.New(cfg)
	if err != nil {
		return err
	}

	return ui.Run(ag, cfg)
}
