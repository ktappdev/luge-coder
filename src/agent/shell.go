package agent

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/darkostanimirovic/agentkit"
)

// newRunCommandTool creates the run_command tool.
func newRunCommandTool(workingDir string) agentkit.Tool {
	return agentkit.NewTool("run_command").
		WithDescription("Execute a bash command. Returns stdout and stderr. Default timeout 30s. Output truncated to 10000 chars.").
		WithParameter("command", agentkit.String().Required().WithDescription("Bash command to execute")).
		WithParameter("cwd", agentkit.String().Optional().WithDescription("Working directory for the command (default: agent working dir)")).
		WithParameter("timeout", agentkit.String().Optional().WithDescription("Timeout in seconds (default: 30)")).
		WithHandler(func(ctx context.Context, args map[string]any) (any, error) {
			return runCommand(ctx, args, workingDir)
		}).
		Build()
}

func runCommand(ctx context.Context, args map[string]any, workingDir string) (any, error) {
	command, ok := args["command"].(string)
	if !ok || command == "" {
		return "", fmt.Errorf("run_command: command is required")
	}

	timeoutSec := parseIntArg(args, "timeout")
	if timeoutSec <= 0 {
		timeoutSec = 30
	}

	// Determine working directory
	cwd, _ := args["cwd"].(string)
	if cwd == "" {
		cwd = workingDir
	} else {
		cwd = resolvePath(cwd, workingDir)
	}

	// Set timeout via context
	timeoutCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	cmd := exec.CommandContext(timeoutCtx, "bash", "-c", command)
	cmd.Dir = cwd

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	output := stdout.String()
	if stderr.Len() > 0 {
		output += "\n" + stderr.String()
	}

	// Truncate output to 10000 chars
	const maxOutput = 10000
	if len(output) > maxOutput {
		output = output[:maxOutput] + fmt.Sprintf("\n... [truncated, total %d chars]", len(output))
	}

	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("run_command: exit code %d: %s\nOutput:\n%s", exitErr.ExitCode(), exitErr.Error(), output)
		}
		return "", fmt.Errorf("run_command: %w\nOutput:\n%s", err, output)
	}

	if output == "" {
		output = "(no output)"
	}

	return output, nil
}

// newGrepTool creates the grep tool.
func newGrepTool(workingDir string) agentkit.Tool {
	return agentkit.NewTool("grep").
		WithDescription("Search file contents. Uses ripgrep (rg) if available, falls back to Go-based scanning. Returns matching lines with file:line prefix. Limited to 100 matches.").
		WithParameter("pattern", agentkit.String().Required().WithDescription("Search pattern (regex supported with rg)")).
		WithParameter("path", agentkit.String().Optional().WithDescription("Directory or file to search (default: working directory)")).
		WithParameter("glob", agentkit.String().Optional().WithDescription("File glob filter, e.g. *.go")).
		WithHandler(func(ctx context.Context, args map[string]any) (any, error) {
			return grep(ctx, args, workingDir)
		}).
		Build()
}

func grep(ctx context.Context, args map[string]any, workingDir string) (any, error) {
	pattern, ok := args["pattern"].(string)
	if !ok || pattern == "" {
		return "", fmt.Errorf("grep: pattern is required")
	}

	path, _ := args["path"].(string)
	if path == "" {
		path = workingDir
	} else {
		path = resolvePath(path, workingDir)
	}

	glob, _ := args["glob"].(string)

	// Try ripgrep first
	if rgPath, err := exec.LookPath("rg"); err == nil {
		return grepWithRipgrep(ctx, rgPath, pattern, path, glob)
	}

	// Fallback to Go-based grep
	return grepFallback(ctx, pattern, path, glob)
}

func grepWithRipgrep(ctx context.Context, rgPath, pattern, path, glob string) (any, error) {
	cmdArgs := []string{"--line-number", "--no-heading", "--color=never"}
	if glob != "" {
		cmdArgs = append(cmdArgs, "--glob", glob)
	}
	// Use "--" to prevent patterns starting with "-" from being interpreted as flags
	cmdArgs = append(cmdArgs, "--", pattern, path)

	cmd := exec.CommandContext(ctx, rgPath, cmdArgs...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			return "(no matches found)", nil
		}
		return "", fmt.Errorf("grep (rg): %w", err)
	}

	result := strings.TrimSpace(stdout.String())
	if result == "" {
		return "(no matches found)", nil
	}

	// Limit to 100 lines
	lines := strings.Split(result, "\n")
	const maxMatches = 100
	if len(lines) > maxMatches {
		lines = lines[:maxMatches]
		result = strings.Join(lines, "\n") + fmt.Sprintf("\n... (showing first %d of %d matches)", maxMatches, len(strings.Split(stdout.String(), "\n")))
	}

	return result, nil
}

func grepFallback(ctx context.Context, pattern, path, glob string) (any, error) {
	var results []string
	const maxMatches = 100

	err := filepath.WalkDir(path, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}

		// Apply glob filter
		if glob != "" {
			matched, err := filepath.Match(glob, filepath.Base(path))
			if err != nil || !matched {
				return nil
			}
		}

		// Skip binary files (simple heuristic)
		ext := strings.ToLower(filepath.Ext(path))
		binaryExts := map[string]bool{
			".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
			".pdf": true, ".zip": true, ".exe": true, ".bin": true,
			".so": true, ".dll": true, ".dylib": true,
		}
		if binaryExts[ext] {
			return nil
		}

		file, err := os.Open(path)
		if err != nil {
			return nil
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		// Increase buffer to 1MB to handle long lines
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		lineNum := 0
		for scanner.Scan() {
			lineNum++
			line := scanner.Text()
			if strings.Contains(line, pattern) {
				results = append(results, fmt.Sprintf("%s:%d:%s", path, lineNum, line))
				if len(results) >= maxMatches {
					return fmt.Errorf("limit reached")
				}
			}
		}

		return nil
	})

	if err != nil && err.Error() != "limit reached" {
		return "", fmt.Errorf("grep: %w", err)
	}

	if len(results) == 0 {
		return "(no matches found)", nil
	}

	result := strings.Join(results, "\n")
	if err != nil && err.Error() == "limit reached" {
		result += fmt.Sprintf("\n... (showing first %d matches)", maxMatches)
	}

	return result, nil
}

// newGlobTool creates the glob tool.
func newGlobTool(workingDir string) agentkit.Tool {
	return agentkit.NewTool("glob").
		WithDescription("Find files matching a glob pattern. Returns matching paths one per line.").
		WithParameter("pattern", agentkit.String().Required().WithDescription("File glob pattern (e.g. *.go, **/*.ts)")).
		WithParameter("path", agentkit.String().Optional().WithDescription("Directory to search (default: working directory)")).
		WithHandler(func(ctx context.Context, args map[string]any) (any, error) {
			return glob(ctx, args, workingDir)
		}).
		Build()
}

func glob(ctx context.Context, args map[string]any, workingDir string) (any, error) {
	pattern, ok := args["pattern"].(string)
	if !ok || pattern == "" {
		return "", fmt.Errorf("glob: pattern is required")
	}

	searchPath, _ := args["path"].(string)
	if searchPath == "" {
		searchPath = workingDir
	} else {
		searchPath = resolvePath(searchPath, workingDir)
	}

	// Handle ** (recursive glob) manually since filepath.Glob doesn't support it
	if strings.Contains(pattern, "**") {
		return globRecursive(searchPath, pattern)
	}

	fullPattern := filepath.Join(searchPath, pattern)

	matches, err := filepath.Glob(fullPattern)
	if err != nil {
		return "", fmt.Errorf("glob: %w", err)
	}

	if len(matches) == 0 {
		return fmt.Sprintf("(no files matching %q in %s)", pattern, searchPath), nil
	}

	return strings.Join(matches, "\n"), nil
}

// globRecursive handles ** patterns by walking the directory tree.
func globRecursive(root, pattern string) (any, error) {
	var matches []string

	// Convert ** pattern to a filepath.Match-compatible pattern
	// e.g., "**/*.go" → match any .go file at any depth
	// e.g., "src/**/test_*.go" → match test_*.go under src/ at any depth
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}

		// Get relative path from root for matching
		relPath, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}

		// Match the relative path against the pattern
		// Replace ** with a regex-like match
		if matchDoubleStar(relPath, pattern) {
			matches = append(matches, path)
		}

		return nil
	})

	if err != nil {
		return "", fmt.Errorf("glob: %w", err)
	}

	if len(matches) == 0 {
		return fmt.Sprintf("(no files matching %q in %s)", pattern, root), nil
	}

	return strings.Join(matches, "\n"), nil
}

// matchDoubleStar matches a path against a pattern containing **.
// ** matches any number of directories (including zero).
func matchDoubleStar(path, pattern string) bool {
	// Split pattern by **
	parts := strings.Split(pattern, "**")
	if len(parts) == 1 {
		// No ** found, use regular glob match
		matched, _ := filepath.Match(pattern, path)
		return matched
	}

	// For each part, check if it matches the corresponding path segment
	if len(parts) == 2 {
		prefix := parts[0]
		suffix := parts[1]

		// Strip leading separator from suffix (e.g., "/*.go" -> "*.go")
		if strings.HasPrefix(suffix, "/") || strings.HasPrefix(suffix, string(filepath.Separator)) {
			suffix = suffix[1:]
		}

		// ** at start: **/*.go matches any .go file
		if prefix == "" {
			// Check if any suffix of path matches suffix pattern
			return matchSuffix(path, suffix)
		}
		// ** at end: src/** matches anything under src/
		if suffix == "" {
			return strings.HasPrefix(path, strings.TrimSuffix(prefix, string(filepath.Separator)))
		}
		// ** in middle: src/**/test_*.go
		if strings.HasPrefix(path, strings.TrimSuffix(prefix, string(filepath.Separator))) {
			return matchSuffix(path, suffix)
		}
		return false
	}

	// Multiple ** - simplified matching
	return strings.Contains(path, strings.ReplaceAll(pattern, "**", ""))
}

// matchSuffix checks if the filename or any suffix of path matches the given pattern.
func matchSuffix(path, pattern string) bool {
	// Try matching the full path
	if matched, _ := filepath.Match(pattern, path); matched {
		return true
	}

	// Try matching just the filename (basename)
	base := filepath.Base(path)
	if matched, _ := filepath.Match(pattern, base); matched {
		return true
	}

	// Try matching each path suffix
	for {
		if matched, _ := filepath.Match(pattern, path); matched {
			return true
		}
		dir := filepath.Dir(path)
		if dir == path {
			break
		}
		path = dir
	}
	return false
}
