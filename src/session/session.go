// Package session provides conversation persistence via SQLite.
package session

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Session represents a conversation session.
type Session struct {
	ID        string
	CreatedAt time.Time
	UpdatedAt time.Time
	Model     string
	CWD       string
}

// Message represents a single message in a session.
type Message struct {
	ID        int64
	SessionID string
	Role      string // user, assistant, tool
	Content   string
	ToolCalls string // JSON array of tool calls
	CreatedAt time.Time
}

// Store defines the interface for session persistence.
type Store interface {
	// CreateSession creates a new session and returns its ID.
	CreateSession(model, cwd string) (string, error)

	// GetSession retrieves a session by ID.
	GetSession(id string) (*Session, error)

	// SaveMessage appends a message to a session.
	SaveMessage(sessionID, role, content, toolCalls string) error

	// LoadMessages retrieves all messages for a session, ordered by creation time.
	LoadMessages(sessionID string) ([]Message, error)

	// ListSessions returns all sessions, most recently updated first.
	ListSessions() ([]Session, error)

	// DeleteSession removes a session and its messages.
	DeleteSession(id string) error

	// Close releases any resources held by the store.
	Close() error
}

// SessionsDir returns the path to ~/.luge-coder/sessions/.
func SessionsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("sessions dir: %w", err)
	}
	dir := filepath.Join(home, ".luge-coder", "sessions")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("sessions dir: %w", err)
	}
	return dir, nil
}

// DBPath returns the full path to the sessions database file.
func DBPath() (string, error) {
	dir, err := SessionsDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "sessions.db"), nil
}
