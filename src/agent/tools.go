package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/darkostanimirovic/agentkit"
)

// newReadFile creates the read_file tool.
func newReadFileTool(workingDir string) agentkit.Tool {
	return agentkit.NewTool("read_file").
		WithDescription("Read the contents of a file. Supports text files and images (jpg, png, gif, webp). For text files, output is line-numbered. Use offset/limit for large files.").
		WithParameter("path", agentkit.String().Required().WithDescription("Path to the file to read (relative or absolute)")).
		WithParameter("offset", agentkit.String().Optional().WithDescription("Line number to start reading from (1-indexed)")).
		WithParameter("limit", agentkit.String().Optional().WithDescription("Maximum number of lines to read")).
		WithHandler(func(ctx context.Context, args map[string]any) (any, error) {
			return readFile(ctx, args, workingDir)
		}).
		Build()
}

func readFile(ctx context.Context, args map[string]any, workingDir string) (any, error) {
	path, ok := args["path"].(string)
	if !ok || path == "" {
		return "", fmt.Errorf("read_file: path is required")
	}

	path = resolvePath(path, workingDir)

	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read_file: %s: %w", path, err)
	}

	// Parse offset and limit
	offset := parseIntArg(args, "offset")
	limit := parseIntArg(args, "limit")

	content := string(data)
	lines := strings.Split(content, "\n")

	// Apply offset (1-indexed)
	start := 0
	if offset > 1 {
		start = offset - 1
	}
	if start > len(lines) {
		start = len(lines)
	}
	lines = lines[start:]

	// Apply limit
	if limit > 0 && len(lines) > limit {
		lines = lines[:limit]
	}

	// Line-numbered output
	var sb strings.Builder
	for i, line := range lines {
		fmt.Fprintf(&sb, "%d: %s\n", start+i+1, line)
	}

	result := sb.String()
	if result == "" {
		result = "(empty file)"
	}

	return result, nil
}

// newWriteFileTool creates the write_file tool.
func newWriteFileTool(workingDir string, approval *ApprovalState) agentkit.Tool {
	return agentkit.NewTool("write_file").
		WithDescription("Write content to a file. Creates the file if it doesn't exist, overwrites if it does. Automatically creates parent directories.").
		WithParameter("path", agentkit.String().Required().WithDescription("Path to the file to write (relative or absolute)")).
		WithParameter("content", agentkit.String().Required().WithDescription("Content to write to the file")).
		WithHandler(func(ctx context.Context, args map[string]any) (any, error) {
			return writeFile(ctx, args, workingDir, approval)
		}).
		Build()
}

func writeFile(ctx context.Context, args map[string]any, workingDir string, approval *ApprovalState) (any, error) {
	path, ok := args["path"].(string)
	if !ok || path == "" {
		return "", fmt.Errorf("write: path is required")
	}

	content, ok := args["content"].(string)
	if !ok {
		return "", fmt.Errorf("write: content is required")
	}

	path = resolvePath(path, workingDir)

	// Read existing content for diff
	var oldContent string
	if data, err := os.ReadFile(path); err == nil {
		oldContent = string(data)
	}

	// Check approval
	approved, err := approval.CheckWriteApproval(path, oldContent, content)
	if err != nil {
		return "", fmt.Errorf("write: approval check failed: %w", err)
	}
	if !approved {
		return "", fmt.Errorf("write: change rejected by user")
	}

	// Create parent directories
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("write: failed to create directory %s: %w", dir, err)
	}

	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return "", fmt.Errorf("write: %s: %w", path, err)
	}

	return fmt.Sprintf("Successfully wrote %d bytes to %s", len(content), path), nil
}

// newEditFileTool creates the edit_file tool.
func newEditFileTool(workingDir string, approval *ApprovalState) agentkit.Tool {
	return agentkit.NewTool("edit").
		WithDescription("Edit a single file using exact text replacement. Finds old_string and replaces it with new_string. If old_string appears multiple times, provide more context to make it unique.").
		WithParameter("path", agentkit.String().Required().WithDescription("Path to the file to edit (relative or absolute)")).
		WithParameter("old_string", agentkit.String().Required().WithDescription("The exact text to find and replace")).
		WithParameter("new_string", agentkit.String().Required().WithDescription("The text to replace old_string with")).
		WithHandler(func(ctx context.Context, args map[string]any) (any, error) {
			return editFile(ctx, args, workingDir, approval)
		}).
		Build()
}

func editFile(ctx context.Context, args map[string]any, workingDir string, approval *ApprovalState) (any, error) {
	path, ok := args["path"].(string)
	if !ok || path == "" {
		return "", fmt.Errorf("edit: path is required")
	}

	oldStr, ok := args["old_string"].(string)
	if !ok || oldStr == "" {
		return "", fmt.Errorf("edit: old_string is required")
	}

	newStr, ok := args["new_string"].(string)
	if !ok {
		return "", fmt.Errorf("edit: new_string is required")
	}

	path = resolvePath(path, workingDir)

	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("edit: %s: %w", path, err)
	}

	content := string(data)

	// Count occurrences
	count := strings.Count(content, oldStr)
	if count == 0 {
		// Show first 200 chars to help LLM
		preview := content
		if len(preview) > 200 {
			preview = preview[:200] + "..."
		}
		return "", fmt.Errorf("edit: old_string not found in %s. File starts with: %q", path, preview)
	}
	if count > 1 {
		return "", fmt.Errorf("edit: old_string appears %d times in %s. Provide more context to make it unique", count, path)
	}

	// Check approval before applying
	approved, err := approval.CheckEditApproval(path, oldStr, newStr)
	if err != nil {
		return "", fmt.Errorf("edit: approval check failed: %w", err)
	}
	if !approved {
		return "", fmt.Errorf("edit: change rejected by user")
	}

	newContent := strings.Replace(content, oldStr, newStr, 1)

	if err := os.WriteFile(path, []byte(newContent), 0644); err != nil {
		return "", fmt.Errorf("edit: %s: %w", path, err)
	}

	return fmt.Sprintf("Successfully replaced text in %s", path), nil
}

// resolvePath resolves a relative path against the working directory.
// Absolute paths are returned unchanged.
func resolvePath(path, workingDir string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(workingDir, path)
}

// parseIntArg parses an integer argument from the args map.
// Returns 0 if the argument is missing or invalid.
func parseIntArg(args map[string]any, key string) int {
	v, ok := args[key]
	if !ok {
		return 0
	}

	switch val := v.(type) {
	case int:
		return val
	case int64:
		return int(val)
	case float64:
		return int(val)
	case string:
		if val == "" {
			return 0
		}
		n, _ := strconv.Atoi(val)
		return n
	}

	return 0
}
