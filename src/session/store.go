package session

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

// SQLiteStore implements Store using SQLite.
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLiteStore opens or creates the SQLite database at the given path.
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("sqlite open: %w", err)
	}

	// Enable WAL mode for better concurrency
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		db.Close()
		return nil, fmt.Errorf("sqlite WAL mode: %w", err)
	}

	// Create tables
	if err := createTables(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("sqlite create tables: %w", err)
	}

	return &SQLiteStore{db: db}, nil
}

func createTables(db *sql.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS sessions (
		id TEXT PRIMARY KEY,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL,
		model TEXT DEFAULT '',
		cwd TEXT DEFAULT ''
	);

	CREATE TABLE IF NOT EXISTS messages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id TEXT NOT NULL,
		role TEXT NOT NULL,
		content TEXT DEFAULT '',
		tool_calls TEXT DEFAULT '',
		created_at INTEGER NOT NULL,
		FOREIGN KEY (session_id) REFERENCES sessions(id)
	);

	CREATE INDEX IF NOT EXISTS idx_messages_session_id ON messages(session_id);
	`

	_, err := db.Exec(schema)
	return err
}

// CreateSession creates a new session and returns its ID.
func (s *SQLiteStore) CreateSession(model, cwd string) (string, error) {
	id := generateSessionID()
	now := time.Now().Unix()

	_, err := s.db.Exec(
		"INSERT INTO sessions (id, created_at, updated_at, model, cwd) VALUES (?, ?, ?, ?, ?)",
		id, now, now, model, cwd,
	)
	if err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}

	return id, nil
}

// GetSession retrieves a session by ID.
func (s *SQLiteStore) GetSession(id string) (*Session, error) {
	var sess Session
	var createdAt, updatedAt int64

	err := s.db.QueryRow(
		"SELECT id, created_at, updated_at, model, cwd FROM sessions WHERE id = ?",
		id,
	).Scan(&sess.ID, &createdAt, &updatedAt, &sess.Model, &sess.CWD)

	if err == sql.ErrNoRows {
		return nil, fmt.Errorf("session not found: %s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}

	sess.CreatedAt = time.Unix(createdAt, 0)
	sess.UpdatedAt = time.Unix(updatedAt, 0)
	return &sess, nil
}

// SaveMessage appends a message to a session.
func (s *SQLiteStore) SaveMessage(sessionID, role, content, toolCalls string) error {
	now := time.Now().Unix()

	// Insert message
	_, err := s.db.Exec(
		"INSERT INTO messages (session_id, role, content, tool_calls, created_at) VALUES (?, ?, ?, ?, ?)",
		sessionID, role, content, toolCalls, now,
	)
	if err != nil {
		return fmt.Errorf("save message: %w", err)
	}

	// Update session's updated_at
	_, err = s.db.Exec(
		"UPDATE sessions SET updated_at = ? WHERE id = ?",
		now, sessionID,
	)
	if err != nil {
		return fmt.Errorf("update session timestamp: %w", err)
	}

	return nil
}

// LoadMessages retrieves all messages for a session, ordered by creation time.
func (s *SQLiteStore) LoadMessages(sessionID string) ([]Message, error) {
	rows, err := s.db.Query(
		"SELECT id, session_id, role, content, tool_calls, created_at FROM messages WHERE session_id = ? ORDER BY created_at ASC",
		sessionID,
	)
	if err != nil {
		return nil, fmt.Errorf("load messages: %w", err)
	}
	defer rows.Close()

	var messages []Message
	for rows.Next() {
		var msg Message
		var createdAt int64

		if err := rows.Scan(&msg.ID, &msg.SessionID, &msg.Role, &msg.Content, &msg.ToolCalls, &createdAt); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		msg.CreatedAt = time.Unix(createdAt, 0)
		messages = append(messages, msg)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate messages: %w", err)
	}

	return messages, nil
}

// ListSessions returns all sessions, most recently updated first.
func (s *SQLiteStore) ListSessions() ([]Session, error) {
	rows, err := s.db.Query(
		"SELECT id, created_at, updated_at, model, cwd FROM sessions ORDER BY updated_at DESC",
	)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	defer rows.Close()

	var sessions []Session
	for rows.Next() {
		var sess Session
		var createdAt, updatedAt int64

		if err := rows.Scan(&sess.ID, &createdAt, &updatedAt, &sess.Model, &sess.CWD); err != nil {
			return nil, fmt.Errorf("scan session: %w", err)
		}
		sess.CreatedAt = time.Unix(createdAt, 0)
		sess.UpdatedAt = time.Unix(updatedAt, 0)
		sessions = append(sessions, sess)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sessions: %w", err)
	}

	return sessions, nil
}

// DeleteSession removes a session and its messages.
func (s *SQLiteStore) DeleteSession(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("delete session begin tx: %w", err)
	}
	defer tx.Rollback()

	// Delete messages first
	if _, err := tx.Exec("DELETE FROM messages WHERE session_id = ?", id); err != nil {
		return fmt.Errorf("delete messages: %w", err)
	}

	// Delete session
	if _, err := tx.Exec("DELETE FROM sessions WHERE id = ?", id); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}

	return tx.Commit()
}

// Close releases the database connection.
func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

// generateSessionID creates a simple session ID from timestamp.
func generateSessionID() string {
	return fmt.Sprintf("sess_%d", time.Now().UnixNano())
}
