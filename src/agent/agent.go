// Package agent provides the LLM agent creation and tool registration.
package agent

import (
	"context"
	"fmt"

	"github.com/darkostanimirovic/agentkit"
	"github.com/darkostanimirovic/agentkit/providers"

	"luge/src/config"
)

// New creates a new agentkit.Agent with the given configuration.
func New(cfg *config.Config) (*agentkit.Agent, error) {
	provider := config.NewProvider(cfg.APIKey, cfg.BaseURL, cfg.APIStyle, nil)

	systemPrompt := func(ctx context.Context) string {
		var prompt string
		if cfg.SystemPrompt != "" {
			prompt = cfg.SystemPrompt
		} else {
			prompt = "You are a coding assistant with access to file system and shell tools. "
		}
		if cfg.WorkingDir != "" {
			prompt += fmt.Sprintf("Working directory: %s. ", cfg.WorkingDir)
			prompt += "All relative file paths resolve against this directory. "
		}
		prompt += "Use tools to read, edit, write files and run commands. "
		prompt += "Be concise. When you have completed the user's request, provide a brief summary of what you did."
		return prompt
	}

	agentCfg := agentkit.Config{
		APIKey:            cfg.APIKey,
		Model:             cfg.Model,
		SystemPrompt:      systemPrompt,
		MaxIterations:     cfg.MaxIterations,
		StreamResponses:   true,
		Provider:          provider,
	}

	agent, err := agentkit.New(agentCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create agent: %w", err)
	}

	approval := &ApprovalState{Disabled: cfg.AutoEdit}
	registerTools(agent, cfg.WorkingDir, approval)
	return agent, nil
}

// registerTools registers all agent tools with real implementations.
func registerTools(agent *agentkit.Agent, workingDir string, approval *ApprovalState) {
	tools := []agentkit.Tool{
		newReadFileTool(workingDir),
		newWriteFileTool(workingDir, approval),
		newEditFileTool(workingDir, approval),
		newRunCommandTool(workingDir),
		newGrepTool(workingDir),
		newGlobTool(workingDir),
	}

	for _, tool := range tools {
		agent.AddTool(tool)
	}
}

// ensure providers import is used
var _ providers.Provider = (*config.Provider)(nil)
