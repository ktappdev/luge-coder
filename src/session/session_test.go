package session

import (
	"testing"
	"time"
)

func TestSQLiteStoreCRUD(t *testing.T) {
	// Create temp database
	tmpDir := t.TempDir()
	dbPath := tmpDir + "/test.db"

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	// Test CreateSession
	sessionID, err := store.CreateSession("gpt-4o", "/home/user/project")
	if err != nil {
		t.Fatalf("failed to create session: %v", err)
	}
	if sessionID == "" {
		t.Fatal("expected non-empty session ID")
	}

	// Test GetSession
	sess, err := store.GetSession(sessionID)
	if err != nil {
		t.Fatalf("failed to get session: %v", err)
	}
	if sess.Model != "gpt-4o" {
		t.Errorf("expected model gpt-4o, got %s", sess.Model)
	}
	if sess.CWD != "/home/user/project" {
		t.Errorf("expected cwd /home/user/project, got %s", sess.CWD)
	}

	// Test SaveMessage
	err = store.SaveMessage(sessionID, "user", "Hello, world!", "")
	if err != nil {
		t.Fatalf("failed to save message: %v", err)
	}

	err = store.SaveMessage(sessionID, "assistant", "Hi there!", `{"type":"function"}`)
	if err != nil {
		t.Fatalf("failed to save message: %v", err)
	}

	// Test LoadMessages
	msgs, err := store.LoadMessages(sessionID)
	if err != nil {
		t.Fatalf("failed to load messages: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}
	if msgs[0].Role != "user" {
		t.Errorf("expected first message role user, got %s", msgs[0].Role)
	}
	if msgs[0].Content != "Hello, world!" {
		t.Errorf("expected first message content 'Hello, world!', got %s", msgs[0].Content)
	}
	if msgs[1].Role != "assistant" {
		t.Errorf("expected second message role assistant, got %s", msgs[1].Role)
	}
	if msgs[1].ToolCalls != `{"type":"function"}` {
		t.Errorf("expected tool calls, got %s", msgs[1].ToolCalls)
	}

	// Test ListSessions
	sessions, err := store.ListSessions()
	if err != nil {
		t.Fatalf("failed to list sessions: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("expected 1 session, got %d", len(sessions))
	}
	if sessions[0].ID != sessionID {
		t.Errorf("expected session ID %s, got %s", sessionID, sessions[0].ID)
	}

	// Test DeleteSession
	err = store.DeleteSession(sessionID)
	if err != nil {
		t.Fatalf("failed to delete session: %v", err)
	}

	// Verify deleted
	_, err = store.GetSession(sessionID)
	if err == nil {
		t.Error("expected error for deleted session")
	}
}

func TestSQLiteStoreMultipleSessions(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := tmpDir + "/test.db"

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	// Create multiple sessions
	id1, _ := store.CreateSession("gpt-4o", "/dir1")
	id2, _ := store.CreateSession("gpt-4o-mini", "/dir2")
	id3, _ := store.CreateSession("claude-3", "/dir3")

	// Add messages to each
	store.SaveMessage(id1, "user", "msg1", "")
	store.SaveMessage(id2, "user", "msg2", "")
	store.SaveMessage(id3, "user", "msg3", "")

	// List should return all 3
	sessions, err := store.ListSessions()
	if err != nil {
		t.Fatalf("failed to list sessions: %v", err)
	}
	if len(sessions) != 3 {
		t.Errorf("expected 3 sessions, got %d", len(sessions))
	}
}

func TestSQLiteStoreTimestamps(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := tmpDir + "/test.db"

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	before := time.Now()
	sessionID, _ := store.CreateSession("model", "/cwd")
	after := time.Now()

	sess, _ := store.GetSession(sessionID)
	if sess.CreatedAt.Before(before.Add(-time.Second)) {
		t.Error("created_at too early")
	}
	if sess.CreatedAt.After(after.Add(time.Second)) {
		t.Error("created_at too late")
	}
}

func TestGenerateSessionID(t *testing.T) {
	id1 := generateSessionID()
	id2 := generateSessionID()

	if id1 == "" || id2 == "" {
		t.Error("expected non-empty IDs")
	}
	if id1 == id2 {
		t.Error("expected unique IDs")
	}
}

func TestSessionsDir(t *testing.T) {
	dir, err := SessionsDir()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if dir == "" {
		t.Error("expected non-empty dir")
	}
}

func TestDBPath(t *testing.T) {
	path, err := DBPath()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if path == "" {
		t.Error("expected non-empty path")
	}
	if path[len(path)-11:] != "sessions.db" {
		t.Errorf("expected path to end with sessions.db, got %s", path)
	}
}

func TestSQLiteStoreGetNonexistent(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := tmpDir + "/test.db"

	store, err := NewSQLiteStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	_, err = store.GetSession("nonexistent-id")
	if err == nil {
		t.Error("expected error for nonexistent session")
	}
}
