package agent

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// ApprovalState tracks the current approval state for file modifications.
type ApprovalState struct {
	// Disabled means approval is skipped entirely (auto-edit mode).
	Disabled bool
	// ApprovedAll means the user said "approve all" and no further prompts are needed.
	ApprovedAll bool
}

// CheckWriteApproval checks if a write_file operation should proceed.
// oldContent is empty for new files.
// Returns (approved, error). If approved is false, the change was rejected by the user.
func (s *ApprovalState) CheckWriteApproval(path, oldContent, newContent string) (bool, error) {
	if s.Disabled || s.ApprovedAll {
		return true, nil
	}

	fmt.Println()
	if oldContent == "" {
		// New file
		fmt.Printf("Creating new file: %s\n", path)
		fmt.Println()
		showNewFileContent(newContent)
	} else {
		// Existing file — show diff
		fmt.Printf("Modifying file: %s\n", path)
		fmt.Println()
		fmt.Printf("--- a/%s\n", path)
		fmt.Printf("+++ b/%s\n", path)
		fmt.Println()
		showDiff(oldContent, newContent)
	}
	fmt.Println()

	answer, err := promptUser("Apply this change? [y/n/a(all)/q(uit)] ")
	if err != nil {
		return false, err
	}

	switch strings.TrimSpace(strings.ToLower(answer)) {
	case "y", "yes":
		return true, nil
	case "n", "no":
		return false, nil
	case "a", "all":
		s.ApprovedAll = true
		return true, nil
	case "q", "quit":
		fmt.Println("Exiting.")
		os.Exit(0)
		return false, nil // unreachable
	default:
		fmt.Println("Invalid option. Please enter y, n, a, or q.")
		return s.CheckWriteApproval(path, oldContent, newContent)
	}
}

// CheckEditApproval checks if an edit_file operation should proceed.
// Returns (approved, error). If approved is false, the change was rejected by the user.
func (s *ApprovalState) CheckEditApproval(path, oldStr, newStr string) (bool, error) {
	if s.Disabled || s.ApprovedAll {
		return true, nil
	}

	fmt.Println()
	fmt.Printf("Editing file: %s\n", path)
	fmt.Println()
	fmt.Printf("--- a/%s\n", path)
	fmt.Printf("+++ b/%s\n", path)
	fmt.Println()
	showDiff(oldStr, newStr)
	fmt.Println()

	answer, err := promptUser("Apply this edit? [y/n/a(all)/q(uit)] ")
	if err != nil {
		return false, err
	}

	switch strings.TrimSpace(strings.ToLower(answer)) {
	case "y", "yes":
		return true, nil
	case "n", "no":
		return false, nil
	case "a", "all":
		s.ApprovedAll = true
		return true, nil
	case "q", "quit":
		fmt.Println("Exiting.")
		os.Exit(0)
		return false, nil // unreachable
	default:
		fmt.Println("Invalid option. Please enter y, n, a, or q.")
		return s.CheckEditApproval(path, oldStr, newStr)
	}
}

// showNewFileContent prints the content of a new file with + prefix.
// Truncates after 50 lines to avoid flooding the terminal.
func showNewFileContent(content string) {
	lines := strings.Split(content, "\n")
	shown := 0
	for _, line := range lines {
		fmt.Printf("+ %s\n", line)
		shown++
		if shown >= 50 {
			fmt.Println("+ ... (content truncated)")
			break
		}
	}
}

// showDiff prints a simple line-by-line diff between old and new content.
// Lines prefixed with "- " are removed, "+ " are added, "  " are unchanged.
func showDiff(old, new string) {
	oldLines := strings.Split(old, "\n")
	newLines := strings.Split(new, "\n")
	maxLen := len(oldLines)
	if len(newLines) > maxLen {
		maxLen = len(newLines)
	}
	for i := 0; i < maxLen; i++ {
		var oldLine, newLine string
		if i < len(oldLines) {
			oldLine = oldLines[i]
		}
		if i < len(newLines) {
			newLine = newLines[i]
		}
		if oldLine != newLine {
			if i < len(oldLines) {
				fmt.Printf("- %s\n", oldLine)
			}
			if i < len(newLines) {
				fmt.Printf("+ %s\n", newLine)
			}
		} else {
			fmt.Printf("  %s\n", oldLine)
		}
	}
}

// promptUser prints a prompt and reads a line from stdin.
func promptUser(prompt string) (string, error) {
	fmt.Print(prompt)
	reader := bufio.NewReader(os.Stdin)
	input, err := reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return input, nil
}
