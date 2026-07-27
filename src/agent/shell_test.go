package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunCommand(t *testing.T) {
	tests := []struct {
		name      string
		command   string
		timeout   int
		wantErr   bool
		checkStr  string
	}{
		{
			name:     "simple echo",
			command:  "echo hello",
			checkStr: "hello",
		},
		{
			name:     "echo with env",
			command:  "echo $TEST_VAR",
			checkStr: "test_value",
		},
		{
			name:    "command not found",
			command: "nonexistent_command_xyz",
			wantErr: true,
		},
		{
			name:     "stderr output",
			command:  "echo error >&2",
			checkStr: "error",
		},
	}

	ctx := context.Background()
	// Set test env var
	os.Setenv("TEST_VAR", "test_value")
	defer os.Unsetenv("TEST_VAR")

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := map[string]any{
				"command": tt.command,
				"timeout": tt.timeout,
			}
			result, err := runCommand(ctx, args, "/tmp")
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if str, ok := result.(string); ok {
				if tt.checkStr != "" && !strings.Contains(str, tt.checkStr) {
					t.Errorf("result = %q, want to contain %q", str, tt.checkStr)
				}
			}
		})
	}
}

func TestRunCommandTimeout(t *testing.T) {
	ctx := context.Background()
	args := map[string]any{
		"command": "sleep 10",
		"timeout": 1, // 1 second timeout
	}

	_, err := runCommand(ctx, args, "/tmp")
	if err == nil {
		t.Error("expected timeout error, got nil")
	}
	// The error should mention timeout, context deadline, or signal killed
	if err != nil && !strings.Contains(err.Error(), "timeout") && !strings.Contains(err.Error(), "context deadline") && !strings.Contains(err.Error(), "signal: killed") {
		t.Errorf("expected timeout-related error, got: %v", err)
	}
}

func TestGrep(t *testing.T) {
	// Create temp directory with test files
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "grep_test.txt")
	content := "hello world\nfoo bar\nhello again\nbaz qux\n"
	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		pattern string
		path    string
		glob    string
		wantErr bool
		wantMin int
	}{
		{
			name:    "simple match",
			pattern: "hello",
			path:    tmpDir,
			wantMin: 2,
		},
		{
			name:    "no matches",
			pattern: "notfound",
			path:    tmpDir,
			wantMin: 0,
		},
		{
			name:    "with glob filter",
			pattern: "hello",
			path:    tmpDir,
			glob:    "*.txt",
			wantMin: 2,
		},
	}

	ctx := context.Background()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := map[string]any{
				"pattern": tt.pattern,
				"path":    tt.path,
			}
			if tt.glob != "" {
				args["glob"] = tt.glob
			}
			result, err := grep(ctx, args, tmpDir)
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if str, ok := result.(string); ok {
				lines := splitLines(str)
				if len(lines) < tt.wantMin {
					t.Errorf("got %d matches, want at least %d: %s", len(lines), tt.wantMin, str)
				}
			}
		})
	}
}

func TestGlob(t *testing.T) {
	tmpDir := t.TempDir()

	// Create test files
	os.WriteFile(filepath.Join(tmpDir, "a.go"), []byte("package a"), 0644)
	os.WriteFile(filepath.Join(tmpDir, "b.go"), []byte("package b"), 0644)
	os.WriteFile(filepath.Join(tmpDir, "c.txt"), []byte("text"), 0644)

	// Create subdirectory
	subDir := filepath.Join(tmpDir, "sub")
	os.MkdirAll(subDir, 0755)
	os.WriteFile(filepath.Join(subDir, "d.go"), []byte("package d"), 0644)

	tests := []struct {
		name    string
		pattern string
		path    string
		wantMin int
	}{
		{
			name:    "simple glob",
			pattern: "*.go",
			path:    tmpDir,
			wantMin: 2,
		},
		{
			name:    "recursive glob",
			pattern: "**/*.go",
			path:    tmpDir,
			wantMin: 3,
		},
		{
			name:    "txt files",
			pattern: "*.txt",
			path:    tmpDir,
			wantMin: 1,
		},
	}

	ctx := context.Background()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := map[string]any{
				"pattern": tt.pattern,
				"path":    tt.path,
			}
			result, err := glob(ctx, args, tmpDir)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if str, ok := result.(string); ok {
				lines := splitLines(str)
				if len(lines) < tt.wantMin {
					t.Errorf("got %d matches, want at least %d: %s", len(lines), tt.wantMin, str)
				}
			}
		})
	}
}

func TestGrepMissingPattern(t *testing.T) {
	ctx := context.Background()
	args := map[string]any{}
	_, err := grep(ctx, args, "/tmp")
	if err == nil {
		t.Error("expected error for missing pattern")
	}
}

func TestGlobMissingPattern(t *testing.T) {
	ctx := context.Background()
	args := map[string]any{}
	_, err := glob(ctx, args, "/tmp")
	if err == nil {
		t.Error("expected error for missing pattern")
	}
}

func TestRunCommandMissingCommand(t *testing.T) {
	ctx := context.Background()
	args := map[string]any{}
	_, err := runCommand(ctx, args, "/tmp")
	if err == nil {
		t.Error("expected error for missing command")
	}
}

func TestRunCommandWithCwd(t *testing.T) {
	tmpDir := t.TempDir()
	ctx := context.Background()
	args := map[string]any{
		"command": "pwd",
		"cwd":     tmpDir,
	}
	result, err := runCommand(ctx, args, "/other/dir")
	if err != nil {
		t.Errorf("unexpected error: %v", err)
		return
	}
	if str, ok := result.(string); ok {
		if !strings.Contains(str, tmpDir) {
			t.Errorf("expected cwd %s in result %q", tmpDir, str)
		}
	}
}

func TestGrepEmptyResult(t *testing.T) {
	tmpDir := t.TempDir()
	os.WriteFile(filepath.Join(tmpDir, "file.txt"), []byte("no match here"), 0644)

	ctx := context.Background()
	args := map[string]any{
		"pattern": "nonexistent_pattern_xyz",
		"path":    tmpDir,
	}
	result, err := grep(ctx, args, tmpDir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
		return
	}
	if str, ok := result.(string); ok {
		if !strings.Contains(str, "no matches found") {
			t.Errorf("expected 'no matches found', got %q", str)
		}
	}
}
