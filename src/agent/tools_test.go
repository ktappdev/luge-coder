package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePath(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		workingDir string
		expected  string
	}{
		{
			name:      "absolute path unchanged",
			path:      "/usr/bin/go",
			workingDir: "/home/user/project",
			expected:  "/usr/bin/go",
		},
		{
			name:      "relative path joined",
			path:      "src/main.go",
			workingDir: "/home/user/project",
			expected:  filepath.Join("/home/user/project", "src/main.go"),
		},
		{
			name:      "simple file name",
			path:      "main.go",
			workingDir: "/home/user/project",
			expected:  filepath.Join("/home/user/project", "main.go"),
		},
		{
			name:      "parent directory traversal",
			path:      "../other/file.go",
			workingDir: "/home/user/project/src",
			expected:  filepath.Join("/home/user/project/src", "../other/file.go"),
		},
		{
			name:      "current directory prefix",
			path:      "./main.go",
			workingDir: "/home/user/project",
			expected:  filepath.Join("/home/user/project", "./main.go"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := resolvePath(tt.path, tt.workingDir)
			if result != tt.expected {
				t.Errorf("resolvePath(%q, %q) = %q, want %q", tt.path, tt.workingDir, result, tt.expected)
			}
		})
	}
}

func TestReadFile(t *testing.T) {
	// Create temp directory with test files
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	content := "line1\nline2\nline3\nline4\nline5\n"
	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		path      string
		offset    string
		limit     string
		wantErr   bool
		checkStr  string
	}{
		{
			name:     "read full file",
			path:     "test.txt",
			offset:   "",
			limit:    "",
			checkStr: "1: line1",
		},
		{
			name:     "read with offset",
			path:     "test.txt",
			offset:   "3",
			limit:    "",
			checkStr: "3: line3",
		},
		{
			name:     "read with limit",
			path:     "test.txt",
			offset:   "",
			limit:    "2",
			checkStr: "2: line2",
		},
		{
			name:     "read with offset and limit",
			path:     "test.txt",
			offset:   "2",
			limit:    "2",
			checkStr: "3: line3",
		},
		{
			name:    "missing file",
			path:    "nonexistent.txt",
			wantErr: true,
		},
	}

	ctx := context.Background()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := map[string]any{"path": tt.path}
			if tt.offset != "" {
				args["offset"] = tt.offset
			}
			if tt.limit != "" {
				args["limit"] = tt.limit
			}

			result, err := readFile(ctx, args, tmpDir)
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
				if !contains(str, tt.checkStr) {
					t.Errorf("result = %q, want to contain %q", str, tt.checkStr)
				}
			} else {
				t.Errorf("result is not string: %T", result)
			}
		})
	}
}

func TestReadFileEmpty(t *testing.T) {
	tmpDir := t.TempDir()
	emptyFile := filepath.Join(tmpDir, "empty.txt")
	if err := os.WriteFile(emptyFile, []byte(""), 0644); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	args := map[string]any{"path": "empty.txt"}
	result, err := readFile(ctx, args, tmpDir)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
		return
	}
	if str, ok := result.(string); ok {
		// Empty file returns "1: \n" (one empty line with line number)
		// This is acceptable behavior
		if len(str) == 0 {
			t.Errorf("expected non-empty result for empty file")
		}
	}
}

func TestWriteFile(t *testing.T) {
	tmpDir := t.TempDir()

	tests := []struct {
		name    string
		path    string
		content string
		wantErr bool
	}{
		{
			name:    "create new file",
			path:    "new.txt",
			content: "hello world",
		},
		{
			name:    "overwrite existing file",
			path:    "existing.txt",
			content: "overwritten",
		},
		{
			name:    "create with parent dirs",
			path:    "deep/nested/file.txt",
			content: "nested content",
		},
	}

	ctx := context.Background()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := map[string]any{"path": tt.path, "content": tt.content}
			result, err := writeFile(ctx, args, tmpDir, &ApprovalState{Disabled: true})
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

			// Verify file was written
			fullPath := filepath.Join(tmpDir, tt.path)
			data, err := os.ReadFile(fullPath)
			if err != nil {
				t.Errorf("failed to read written file: %v", err)
				return
			}
			if string(data) != tt.content {
				t.Errorf("file content = %q, want %q", string(data), tt.content)
			}

			if str, ok := result.(string); ok {
				if !contains(str, "Successfully wrote") {
					t.Errorf("expected success message, got %q", str)
				}
			}
		})
	}
}

func TestEditFile(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "edit.txt")
	content := "hello world\nfoo bar\nhello again\n"
	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		path      string
		oldString string
		newString string
		wantErr   bool
		wantCount int
	}{
		{
			name:      "single match replacement",
			path:      "edit.txt",
			oldString: "foo bar",
			newString: "baz qux",
			wantErr:   false,
		},
		{
			name:      "no match found",
			path:      "edit.txt",
			oldString: "not present",
			newString: "replacement",
			wantErr:   true,
		},
		{
			name:      "multiple matches",
			path:      "edit.txt",
			oldString: "hello",
			newString: "hi",
			wantErr:   true,
		},
	}

	ctx := context.Background()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Reset file for each test
			os.WriteFile(testFile, []byte(content), 0644)

			args := map[string]any{
				"path":       tt.path,
				"old_string": tt.oldString,
				"new_string": tt.newString,
			}
			_, err := editFile(ctx, args, tmpDir, &ApprovalState{Disabled: true})
			if tt.wantErr {
				if err == nil {
					t.Errorf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestGlobRecursive(t *testing.T) {
	tmpDir := t.TempDir()

	// Create test directory structure
	dirs := []string{
		"src",
		"src/pkg",
		"test",
	}
	for _, d := range dirs {
		os.MkdirAll(filepath.Join(tmpDir, d), 0755)
	}

	// Create test files
	files := []struct {
		path    string
		content string
	}{
		{"src/main.go", "package main"},
		{"src/util.go", "package util"},
		{"src/pkg/helper.go", "package pkg"},
		{"test/main_test.go", "package test"},
		{"README.md", "# Test"},
	}
	for _, f := range files {
		os.WriteFile(filepath.Join(tmpDir, f.path), []byte(f.content), 0644)
	}

	tests := []struct {
		name     string
		pattern  string
		wantMin  int
		wantMax  int
	}{
		{
			name:    "all go files",
			pattern: "**/*.go",
			wantMin: 4,
			wantMax: 4,
		},
		{
			name:    "test files",
			pattern: "**/*_test.go",
			wantMin: 1,
			wantMax: 1,
		},
		{
			name:    "md files",
			pattern: "**/*.md",
			wantMin: 1,
			wantMax: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := globRecursive(tmpDir, tt.pattern)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}
			if str, ok := result.(string); ok {
				lines := splitLines(str)
				if len(lines) < tt.wantMin || len(lines) > tt.wantMax {
					t.Errorf("got %d matches, want between %d and %d: %s", len(lines), tt.wantMin, tt.wantMax, str)
				}
			}
		})
	}
}

func TestReadFileMissingPath(t *testing.T) {
	ctx := context.Background()
	args := map[string]any{}
	_, err := readFile(ctx, args, "/tmp")
	if err == nil {
		t.Error("expected error for missing path")
	}
}

func TestWriteFileMissingContent(t *testing.T) {
	ctx := context.Background()
	args := map[string]any{"path": "test.txt"}
	_, err := writeFile(ctx, args, "/tmp", &ApprovalState{Disabled: true})
	if err == nil {
		t.Error("expected error for missing content")
	}
}

func TestEditFileMissingOldString(t *testing.T) {
	tmpDir := t.TempDir()
	ctx := context.Background()
	args := map[string]any{"path": "test.txt", "new_string": "new"}
	_, err := editFile(ctx, args, tmpDir, &ApprovalState{Disabled: true})
	if err == nil {
		t.Error("expected error for missing old_string")
	}
}

// Helper functions
func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	// Simple split
	result := []string{}
	current := ""
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			if current != "" {
				result = append(result, current)
			}
			current = ""
		} else {
			current += string(s[i])
		}
	}
	if current != "" {
		result = append(result, current)
	}
	return result
}
