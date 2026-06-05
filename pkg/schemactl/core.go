// Package schemactl provides core business logic for API and database schema management.
package schemactl

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// --- Envelope types ---

// Envelope is the standard JSON output contract for all commands.
type Envelope struct {
	SchemaVersion string          `json:"schema_version"`
	Verdict       string          `json:"verdict"` // "pass" or "fail"
	Result        json.RawMessage `json:"result,omitempty"`
	Error         *EnvelopeError  `json:"error,omitempty"`
}

// EnvelopeError holds structured error information.
type EnvelopeError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	Suggestion string `json:"suggestion,omitempty"`
}

// MakePass constructs a passing Envelope with the given result payload.
func MakePass(result interface{}) Envelope {
	raw, _ := json.Marshal(result)
	return Envelope{SchemaVersion: "1", Verdict: "pass", Result: raw}
}

// MakeFail constructs a failing Envelope with the given error.
func MakeFail(code, message, suggestion string) Envelope {
	return Envelope{
		SchemaVersion: "1",
		Verdict:       "fail",
		Error: &EnvelopeError{
			Code:       code,
			Message:    message,
			Suggestion: suggestion,
		},
	}
}

// PrintJSON marshals env to JSON and writes it to stdout.
func PrintJSON(env Envelope) {
	b, _ := json.MarshalIndent(env, "", "  ")
	fmt.Println(string(b))
}

// --- Diag ---

// DiagResult holds results of the environment diagnostic check.
type DiagResult struct {
	Checks []DiagCheck `json:"checks"`
	AllOK  bool        `json:"all_ok"`
}

// DiagCheck represents a single diagnostic check.
type DiagCheck struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Version string `json:"version,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// RunDiag checks all required tools and env vars.
func RunDiag() DiagResult {
	var checks []DiagCheck
	allOK := true

	// Check git
	gitCheck := checkTool("git", "git", "--version")
	checks = append(checks, gitCheck)
	if !gitCheck.OK {
		allOK = false
	}

	result := DiagResult{Checks: checks, AllOK: allOK}
	return result
}

func checkTool(name, bin string, args ...string) DiagCheck {
	path, err := exec.LookPath(bin)
	if err != nil {
		return DiagCheck{Name: name, OK: false, Detail: fmt.Sprintf("%s not found in PATH", bin)}
	}
	out, err := exec.Command(bin, args...).Output()
	if err != nil {
		return DiagCheck{Name: name, OK: false, Detail: fmt.Sprintf("found at %s but failed to run: %v", path, err)}
	}
	version := strings.TrimSpace(string(out))
	if idx := strings.Index(version, "\n"); idx != -1 {
		version = version[:idx]
	}
	return DiagCheck{Name: name, OK: true, Version: version, Detail: path}
}

// --- Diff ---

// DiffResult holds OpenAPI diff output between two schema versions.
type DiffResult struct {
	Base           string        `json:"base"`
	Head           string        `json:"head"`
	BreakingCount  int           `json:"breaking_count"`
	AddedCount     int           `json:"added_count"`
	RemovedCount   int           `json:"removed_count"`
	ChangedCount   int           `json:"changed_count"`
	BreakingIssues []DiffIssue   `json:"breaking_issues,omitempty"`
	Changes        []DiffChange  `json:"changes,omitempty"`
}

// DiffIssue describes a single breaking change.
type DiffIssue struct {
	Type        string `json:"type"`
	Path        string `json:"path"`
	Method      string `json:"method,omitempty"`
	Description string `json:"description"`
}

// DiffChange describes a non-breaking addition or modification.
type DiffChange struct {
	ChangeType string `json:"change_type"` // "added" | "removed" | "changed"
	Path       string `json:"path"`
	Detail     string `json:"detail,omitempty"`
}

// RunDiff computes the diff between two OpenAPI spec files (or git refs).
// baseRef and headRef may be file paths or git refs (e.g. "HEAD~1", "main").
// schemaPath is the relative path to the schema file within the repo.
func RunDiff(repoPath, schemaPath, baseRef, headRef string) (DiffResult, error) {
	result := DiffResult{Base: baseRef, Head: headRef}

	baseContent, err := resolveContent(repoPath, schemaPath, baseRef)
	if err != nil {
		return result, fmt.Errorf("cannot resolve base %q: %w", baseRef, err)
	}

	headContent, err := resolveContent(repoPath, schemaPath, headRef)
	if err != nil {
		return result, fmt.Errorf("cannot resolve head %q: %w", headRef, err)
	}

	breaking, changes := compareSchemas(baseContent, headContent)
	result.BreakingIssues = breaking
	result.Changes = changes
	result.BreakingCount = len(breaking)
	for _, c := range changes {
		switch c.ChangeType {
		case "added":
			result.AddedCount++
		case "removed":
			result.RemovedCount++
		case "changed":
			result.ChangedCount++
		}
	}
	return result, nil
}

// resolveContent returns the file content from a git ref or a direct file path.
func resolveContent(repoPath, schemaPath, ref string) (string, error) {
	// If ref looks like a file path, read directly
	if _, err := os.Stat(ref); err == nil {
		b, err := os.ReadFile(ref)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	// Try git show
	gitRef := ref + ":" + schemaPath
	cmd := exec.Command("git", "-C", repoPath, "show", gitRef)
	out, err := cmd.Output()
	if err != nil {
		// Fall back: maybe ref is "HEAD" and schema is a direct path
		fullPath := filepath.Join(repoPath, schemaPath)
		if ref == "HEAD" || ref == "" {
			b, err2 := os.ReadFile(fullPath)
			if err2 == nil {
				return string(b), nil
			}
		}
		return "", fmt.Errorf("git show %s failed: %w", gitRef, err)
	}
	return string(out), nil
}

// compareSchemas does a line-level diff of two schema blobs and heuristically
// classifies changes. For production use, a proper OpenAPI parser would be used.
func compareSchemas(base, head string) ([]DiffIssue, []DiffChange) {
	baseLines := linesSet(base)
	headLines := linesSet(head)

	var breaking []DiffIssue
	var changes []DiffChange

	// Lines in base but not in head -> removed
	for line := range baseLines {
		if !headLines[line] {
			trimmed := strings.TrimSpace(line)
			change := DiffChange{ChangeType: "removed", Path: trimmed}
			changes = append(changes, change)
			// Heuristic: removing a path or required field is a breaking change
			if isBreakingRemoval(trimmed) {
				breaking = append(breaking, DiffIssue{
					Type:        "removal",
					Path:        trimmed,
					Description: fmt.Sprintf("Removed: %s", trimmed),
				})
			}
		}
	}

	// Lines in head but not in base -> added
	for line := range headLines {
		if !baseLines[line] {
			trimmed := strings.TrimSpace(line)
			changes = append(changes, DiffChange{ChangeType: "added", Path: trimmed})
		}
	}

	return breaking, changes
}

func linesSet(content string) map[string]bool {
	set := make(map[string]bool)
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			set[trimmed] = true
		}
	}
	return set
}

func isBreakingRemoval(line string) bool {
	breakingKeywords := []string{
		"/paths/", "\"required\"", "required:", "\"type\":", "type:",
		"\"format\":", "format:", "\"enum\":", "enum:",
		"\"operationId\":", "operationId:",
	}
	lower := strings.ToLower(line)
	for _, kw := range breakingKeywords {
		if strings.Contains(lower, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

// --- Validate ---

// ValidateResult holds validation output for a schema file.
type ValidateResult struct {
	SchemaFile string          `json:"schema_file"`
	Valid       bool            `json:"valid"`
	Errors      []ValidateError `json:"errors,omitempty"`
	Warnings    []string        `json:"warnings,omitempty"`
}

// ValidateError is a single validation error.
type ValidateError struct {
	Line    int    `json:"line,omitempty"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// RunValidate validates a schema file for basic structural correctness.
func RunValidate(schemaFile string) (ValidateResult, error) {
	result := ValidateResult{SchemaFile: schemaFile}

	b, err := os.ReadFile(schemaFile)
	if err != nil {
		return result, fmt.Errorf("cannot read schema file: %w", err)
	}
	content := string(b)

	errors, warnings := validateSchema(content, schemaFile)
	result.Errors = errors
	result.Warnings = warnings
	result.Valid = len(errors) == 0
	return result, nil
}

func validateSchema(content, filename string) ([]ValidateError, []string) {
	var errors []ValidateError
	var warnings []string

	lower := strings.ToLower(filename)
	isJSON := strings.HasSuffix(lower, ".json")
	isYAML := strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml")

	if isJSON {
		var v interface{}
		if err := json.Unmarshal([]byte(content), &v); err != nil {
			errors = append(errors, ValidateError{Message: fmt.Sprintf("Invalid JSON: %v", err)})
			return errors, warnings
		}
		errors = append(errors, validateOpenAPIMap(v)...)
	} else if isYAML {
		// Basic YAML structural checks without an external parser
		errors = append(errors, validateYAMLSchema(content)...)
	} else {
		warnings = append(warnings, "Unknown file extension; attempting basic content checks")
		errors = append(errors, validateYAMLSchema(content)...)
	}

	// Check for required OpenAPI top-level fields
	if !strings.Contains(content, "openapi:") && !strings.Contains(content, `"openapi"`) {
		if !strings.Contains(content, "swagger:") && !strings.Contains(content, `"swagger"`) {
			warnings = append(warnings, "Missing 'openapi' or 'swagger' version field")
		}
	}
	if !strings.Contains(content, "info:") && !strings.Contains(content, `"info"`) {
		errors = append(errors, ValidateError{Field: "info", Message: "Missing required 'info' object"})
	}
	if !strings.Contains(content, "paths:") && !strings.Contains(content, `"paths"`) {
		warnings = append(warnings, "No 'paths' object found — schema may be a component-only file")
	}

	return errors, warnings
}

func validateOpenAPIMap(v interface{}) []ValidateError {
	var errors []ValidateError
	m, ok := v.(map[string]interface{})
	if !ok {
		errors = append(errors, ValidateError{Message: "Root element must be an object/map"})
		return errors
	}
	required := []string{"info"}
	for _, key := range required {
		if _, exists := m[key]; !exists {
			errors = append(errors, ValidateError{Field: key, Message: fmt.Sprintf("Missing required field: %s", key)})
		}
	}
	return errors
}

func validateYAMLSchema(content string) []ValidateError {
	var errors []ValidateError
	lines := strings.Split(content, "\n")
	indentStack := []int{0}
	for i, line := range lines {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		indent := countLeadingSpaces(line)
		// Detect tab characters (not valid in YAML)
		if strings.Contains(line, "\t") {
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(trimmed, "#") {
				errors = append(errors, ValidateError{Line: i + 1, Message: "Tab character found; YAML requires spaces"})
			}
		}
		_ = indentStack
		_ = indent
	}
	return errors
}

func countLeadingSpaces(s string) int {
	count := 0
	for _, c := range s {
		if c == ' ' {
			count++
		} else {
			break
		}
	}
	return count
}

// --- Snapshot ---

// SnapshotResult holds metadata about a created snapshot.
type SnapshotResult struct {
	SnapshotFile string    `json:"snapshot_file"`
	SourceFile   string    `json:"source_file"`
	GitCommit    string    `json:"git_commit,omitempty"`
	GitBranch    string    `json:"git_branch,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	SizeBytes    int64     `json:"size_bytes"`
}

// RunSnapshot copies a schema file into a snapshot directory with commit metadata.
func RunSnapshot(repoPath, schemaFile, snapshotDir string) (SnapshotResult, error) {
	result := SnapshotResult{
		SourceFile: schemaFile,
		CreatedAt:  time.Now().UTC(),
	}

	// Read schema content
	b, err := os.ReadFile(schemaFile)
	if err != nil {
		return result, fmt.Errorf("cannot read schema file: %w", err)
	}
	result.SizeBytes = int64(len(b))

	// Get git metadata
	commit := gitOutput(repoPath, "rev-parse", "--short", "HEAD")
	branch := gitOutput(repoPath, "rev-parse", "--abbrev-ref", "HEAD")
	result.GitCommit = commit
	result.GitBranch = branch

	// Build snapshot filename
	ts := result.CreatedAt.Format("20060102T150405Z")
	base := filepath.Base(schemaFile)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	snapshotName := fmt.Sprintf("%s_%s_%s%s", name, ts, commit, ext)
	if commit == "" {
		snapshotName = fmt.Sprintf("%s_%s%s", name, ts, ext)
	}

	if err := os.MkdirAll(snapshotDir, 0o755); err != nil {
		return result, fmt.Errorf("cannot create snapshot directory: %w", err)
	}

	snapshotPath := filepath.Join(snapshotDir, snapshotName)
	if err := os.WriteFile(snapshotPath, b, 0o644); err != nil {
		return result, fmt.Errorf("cannot write snapshot: %w", err)
	}
	result.SnapshotFile = snapshotPath
	return result, nil
}

func gitOutput(repoPath string, args ...string) string {
	args = append([]string{"-C", repoPath}, args...)
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
