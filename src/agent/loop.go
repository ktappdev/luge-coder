package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/darkostanimirovic/agentkit"
	"luge/src/session"
)

// SessionConfig holds session-related configuration.
type SessionConfig struct {
	// SessionID to resume. Empty means create new session.
	SessionID string
	// ListSessions mode: print past sessions and exit.
	ListSessions bool
	// NoSave disables session persistence for this run.
	NoSave bool
}

// LoadSessionConfig reads session config from environment variables.
// Future: these will be CLI flags (LUGE_SESSION_ID → --session, etc.)
func LoadSessionConfig() SessionConfig {
	return SessionConfig{
		SessionID:    os.Getenv("LUGE_SESSION_ID"),
		ListSessions: os.Getenv("LUGE_LIST_SESSIONS") == "1" || os.Getenv("LUGE_LIST_SESSIONS") == "true",
		NoSave:       os.Getenv("LUGE_NO_SAVE") == "1" || os.Getenv("LUGE_NO_SAVE") == "true",
	}
}

// OpenSessionStore opens the SQLite session store.
func OpenSessionStore() (session.Store, error) {
	dbPath, err := session.DBPath()
	if err != nil {
		return nil, err
	}
	return session.NewSQLiteStore(dbPath)
}

// ListAndPrintSessions prints all past sessions and returns.
func ListAndPrintSessions(store session.Store) error {
	sessions, err := store.ListSessions()
	if err != nil {
		return fmt.Errorf("list sessions: %w", err)
	}

	if len(sessions) == 0 {
		fmt.Println("No saved sessions.")
		return nil
	}

	fmt.Printf("Found %d session(s):\n\n", len(sessions))
	for _, s := range sessions {
		created := s.CreatedAt.Format("2006-01-02 15:04:05")
		fmt.Printf("  %s  model=%s  cwd=%s  created=%s\n", s.ID, s.Model, s.CWD, created)
	}
	return nil
}

// RunInteractive starts the REPL loop, reading prompts from stdin until EOF or Ctrl+C.
// Session configuration is loaded from environment variables (LUGE_SESSION_ID, etc.)
func RunInteractive(agent *agentkit.Agent) error {
	return RunInteractiveWithConfig(agent, LoadSessionConfig())
}

// RunInteractiveWithConfig starts the REPL loop with explicit session configuration.
func RunInteractiveWithConfig(agent *agentkit.Agent, sessCfg SessionConfig) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle Ctrl+C gracefully
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		fmt.Fprintln(os.Stderr, "\nInterrupted. Exiting.")
		cancel()
		os.Exit(1)
	}()

	// Session setup
	var store session.Store
	var sessionID string
	if !sessCfg.NoSave {
		var err error
		store, err = OpenSessionStore()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to open session store: %v\n", err)
		} else {
			defer store.Close()

			if sessCfg.SessionID != "" {
				// Resume existing session
				sess, err := store.GetSession(sessCfg.SessionID)
				if err != nil {
					fmt.Fprintf(os.Stderr, "Warning: session %s not found, creating new session\n", sessCfg.SessionID)
				} else {
					sessionID = sess.ID
					fmt.Printf("Resuming session %s (model=%s, created=%s)\n",
						sess.ID, sess.Model, sess.CreatedAt.Format("2006-01-02 15:04:05"))

					// Load previous messages
					msgs, err := store.LoadMessages(sessionID)
					if err != nil {
						fmt.Fprintf(os.Stderr, "Warning: failed to load messages: %v\n", err)
					} else if len(msgs) > 0 {
						fmt.Printf("Loaded %d previous message(s)\n", len(msgs))
					}
				}
			}

			if sessionID == "" {
				// Create new session
				cwd, _ := os.Getwd()
				sid, err := store.CreateSession("", cwd)
				if err != nil {
					fmt.Fprintf(os.Stderr, "Warning: failed to create session: %v\n", err)
				} else {
					sessionID = sid
				}
			}
		}
	}

	reader := bufio.NewReader(os.Stdin)
	fmt.Println("luge — AI coding assistant. Type your request and press Enter. Ctrl+C to exit.")
	fmt.Println()

	for {
		fmt.Print("> ")
		input, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				fmt.Println()
				return nil
			}
			return fmt.Errorf("failed to read input: %w", err)
		}

		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}

		// Save user message
		if store != nil && sessionID != "" {
			if err := store.SaveMessage(sessionID, "user", input, ""); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to save user message: %v\n", err)
			}
		}

		if err := runAndStream(ctx, agent, input, store, sessionID); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		}
		fmt.Println()
	}
}

// RunOnce executes a single prompt and prints the response.
func RunOnce(ctx context.Context, agent *agentkit.Agent, prompt string) error {
	return runAndStream(ctx, agent, prompt, nil, "")
}

// runAndStream runs the agent and streams events to stdout.
// Saves assistant responses to session store if provided.
func runAndStream(ctx context.Context, agent *agentkit.Agent, prompt string, store session.Store, sessionID string) error {
	events := agent.Run(ctx, prompt)

	var lastOutput string
	var toolCalls []map[string]any

	for event := range events {
		switch event.Type {
		case agentkit.EventTypeThinkingChunk:
			if chunk, ok := event.Data["chunk"].(string); ok && chunk != "" {
				fmt.Print(chunk)
			}

		case agentkit.EventTypeReasoningChunk:
			if chunk, ok := event.Data["chunk"].(string); ok && chunk != "" {
				fmt.Printf("[reasoning] %s", chunk)
			}

		case agentkit.EventTypeResponseChunk:
			if chunk, ok := event.Data["chunk"].(string); ok && chunk != "" {
				fmt.Print(chunk)
			}

		case agentkit.EventTypeActionDetected:
			if desc, ok := event.Data["description"].(string); ok {
				fmt.Fprintf(os.Stderr, "  ⚙  %s\n", desc)
				// Track tool calls for saving
				toolCall := map[string]any{"type": "function"}
				if name, ok := event.Data["tool"].(string); ok {
					toolCall["function"] = map[string]any{"name": name, "arguments": desc}
				}
				toolCalls = append(toolCalls, toolCall)
			}

		case agentkit.EventTypeActionResult:
			if desc, ok := event.Data["description"].(string); ok {
				fmt.Fprintf(os.Stderr, "  ✓  %s\n", desc)
			}

		case agentkit.EventTypeFinalOutput:
			if response, ok := event.Data["response"].(string); ok {
				lastOutput = response
			}

		case agentkit.EventTypeAgentComplete:
			// Print summary if available
			if iterations := getIterations(event.Data); iterations > 0 {
				fmt.Fprintf(os.Stderr, "\n  [completed in %d iteration(s)]\n", iterations)
			}

		case agentkit.EventTypeError:
			if errData, ok := event.Data["error"].(string); ok {
				fmt.Fprintf(os.Stderr, "  ✗  Error: %s\n", errData)
			}
		}
	}

	if lastOutput != "" {
		fmt.Printf("\n%s\n", lastOutput)
	}

	// Save assistant response to session
	if store != nil && sessionID != "" {
		var toolCallsJSON string
		if len(toolCalls) > 0 {
			data, _ := json.Marshal(toolCalls)
			toolCallsJSON = string(data)
		}
		if err := store.SaveMessage(sessionID, "assistant", lastOutput, toolCallsJSON); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to save assistant message: %v\n", err)
		}
	}

	return nil
}

// getIterations extracts the iterations count from event data,
// handling both int and float64 (from JSON unmarshaling).
func getIterations(data map[string]any) int {
	if v, ok := data["iterations"]; ok {
		switch n := v.(type) {
		case int:
			return n
		case float64:
			return int(n)
		case int64:
			return int(n)
		}
	}
	return 0
}

// FormatSessionTimestamp formats a unix timestamp for display.
func FormatSessionTimestamp(t time.Time) string {
	return t.Format("2006-01-02 15:04:05")
}
