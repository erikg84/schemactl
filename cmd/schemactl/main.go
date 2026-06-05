package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	schemactl "github.com/dallaslabs/schemactl/pkg"
	"github.com/spf13/cobra"
)

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(2)
	}
}

// jsonFlag is the global --json flag value.
var jsonFlag bool

var rootCmd = &cobra.Command{
	Use:   "schemactl",
	Short: "API and database schema management",
	Long: `schemactl — OpenAPI diff, breaking change detection, and schema validation.

Commands:
  diff        Compare two schema versions (git refs or file paths)
  validate    Validate a schema file for structural correctness
  snapshot    Save a schema snapshot with git metadata
  diag        Check required tools and environment
  cheatsheet  Print a quick-reference guide`,
	SilenceUsage: true,
}

func init() {
	rootCmd.PersistentFlags().BoolVar(&jsonFlag, "json", false, "Output results as JSON")
	rootCmd.AddCommand(diffCmd)
	rootCmd.AddCommand(validateCmd)
	rootCmd.AddCommand(snapshotCmd)
	rootCmd.AddCommand(diagCmd)
	rootCmd.AddCommand(cheatsheetCmd)
}

// toRaw marshals v into a json.RawMessage.
func toRaw(v interface{}) json.RawMessage {
	b, _ := json.Marshal(v)
	return json.RawMessage(b)
}

// exitFail prints error info and exits with code 1.
func exitFail(code, message, suggestion string) {
	env := schemactl.MakeFail(code, message, suggestion)
	if jsonFlag {
		schemactl.PrintJSON(env)
	} else {
		fmt.Fprintf(os.Stderr, "Error: %s\n", message)
		if suggestion != "" {
			fmt.Fprintf(os.Stderr, "Hint : %s\n", suggestion)
		}
	}
	os.Exit(1)
}

// exitNotFound prints a not-found error and exits with code 3.
func exitNotFound(code, message, suggestion string) {
	env := schemactl.MakeFail(code, message, suggestion)
	if jsonFlag {
		schemactl.PrintJSON(env)
	} else {
		fmt.Fprintf(os.Stderr, "Error: %s\n", message)
		if suggestion != "" {
			fmt.Fprintf(os.Stderr, "Hint : %s\n", suggestion)
		}
	}
	os.Exit(3)
}

// ---------------------------------------------------------------------------
// diff
// ---------------------------------------------------------------------------

var (
	diffBase       string
	diffHead       string
	diffSchemaPath string
	diffRepoPath   string
)

var diffCmd = &cobra.Command{
	Use:   "diff",
	Short: "Compare two schema versions for breaking changes",
	Long: `diff compares two OpenAPI schema versions and reports breaking changes.

Refs can be git commit refs (e.g. HEAD~1, main, a1b2c3d) or direct file paths.

Examples:
  schemactl diff --base HEAD~1 --head HEAD --schema api/openapi.yaml
  schemactl diff --base v1.0.0  --head v1.1.0 --schema openapi.json --repo ./myrepo
  schemactl diff --base old.yaml --head new.yaml --schema api/openapi.yaml --json`,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if diffBase == "" {
			fmt.Fprintln(os.Stderr, "Error: --base is required")
			_ = cmd.Help()
			os.Exit(2)
		}
		if diffSchemaPath == "" {
			fmt.Fprintln(os.Stderr, "Error: --schema is required")
			_ = cmd.Help()
			os.Exit(2)
		}

		result, err := schemactl.RunDiff(diffRepoPath, diffSchemaPath, diffBase, diffHead)
		if err != nil {
			exitFail("DIFF_ERROR", err.Error(), "Ensure the refs are valid git refs or file paths and --schema points to the schema file relative to the repo root.")
		}

		verdict := "pass"
		if result.BreakingCount > 0 {
			verdict = "fail"
		}

		if jsonFlag {
			env := schemactl.Envelope{
				SchemaVersion: "1",
				Verdict:       verdict,
				Result:        toRaw(result),
			}
			schemactl.PrintJSON(env)
		} else {
			printDiffHuman(result, verdict)
		}

		if verdict == "fail" {
			os.Exit(1)
		}
		return nil
	},
}

func init() {
	diffCmd.Flags().StringVar(&diffBase, "base", "", "Base git ref or file path (required)")
	diffCmd.Flags().StringVar(&diffHead, "head", "HEAD", "Head git ref or file path (default: HEAD)")
	diffCmd.Flags().StringVar(&diffSchemaPath, "schema", "", "Path to schema file relative to repo root (required)")
	diffCmd.Flags().StringVar(&diffRepoPath, "repo", ".", "Path to git repository root")
}

func printDiffHuman(r schemactl.DiffResult, verdict string) {
	fmt.Printf("diff: %s → %s\n", r.Base, r.Head)
	fmt.Printf("  breaking : %d\n", r.BreakingCount)
	fmt.Printf("  added    : %d\n", r.AddedCount)
	fmt.Printf("  removed  : %d\n", r.RemovedCount)
	fmt.Printf("  changed  : %d\n", r.ChangedCount)
	if len(r.BreakingIssues) > 0 {
		fmt.Println("\nBreaking changes:")
		for _, issue := range r.BreakingIssues {
			fmt.Printf("  [%s] %s — %s\n", issue.Type, issue.Path, issue.Description)
		}
	}
	if verdict == "pass" {
		fmt.Println("\nverdict: PASS — no breaking changes detected")
	} else {
		fmt.Println("\nverdict: FAIL — breaking changes detected")
	}
}

// ---------------------------------------------------------------------------
// validate
// ---------------------------------------------------------------------------

var validateCmd = &cobra.Command{
	Use:   "validate <schema-file>",
	Short: "Validate a schema file for structural correctness",
	Long: `validate checks an OpenAPI schema file for structural correctness.

Supports JSON (.json) and YAML (.yaml / .yml) schema files.

Examples:
  schemactl validate api/openapi.yaml
  schemactl validate openapi.json --json`,
	Args:         cobra.ExactArgs(1),
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		schemaFile := args[0]
		if _, err := os.Stat(schemaFile); os.IsNotExist(err) {
			exitNotFound("NOT_FOUND", fmt.Sprintf("Schema file not found: %s", schemaFile), "Check the file path and try again.")
		}

		result, err := schemactl.RunValidate(schemaFile)
		if err != nil {
			exitFail("VALIDATE_ERROR", err.Error(), "Ensure the file is readable and is a valid schema file.")
		}

		verdict := "pass"
		if !result.Valid {
			verdict = "fail"
		}

		if jsonFlag {
			env := schemactl.Envelope{
				SchemaVersion: "1",
				Verdict:       verdict,
				Result:        toRaw(result),
			}
			schemactl.PrintJSON(env)
		} else {
			printValidateHuman(result, verdict)
		}

		if verdict == "fail" {
			os.Exit(1)
		}
		return nil
	},
}

func printValidateHuman(r schemactl.ValidateResult, verdict string) {
	fmt.Printf("validate: %s\n", r.SchemaFile)
	if len(r.Errors) == 0 {
		fmt.Println("  errors  : none")
	} else {
		fmt.Printf("  errors  : %d\n", len(r.Errors))
		for _, e := range r.Errors {
			if e.Line > 0 {
				fmt.Printf("    line %d: %s\n", e.Line, e.Message)
			} else if e.Field != "" {
				fmt.Printf("    [%s] %s\n", e.Field, e.Message)
			} else {
				fmt.Printf("    %s\n", e.Message)
			}
		}
	}
	if len(r.Warnings) > 0 {
		fmt.Printf("  warnings: %d\n", len(r.Warnings))
		for _, w := range r.Warnings {
			fmt.Printf("    ! %s\n", w)
		}
	}
	fmt.Printf("\nverdict: %s\n", map[string]string{"pass": "PASS", "fail": "FAIL"}[verdict])
}

// ---------------------------------------------------------------------------
// snapshot
// ---------------------------------------------------------------------------

var (
	snapshotSchemaFile string
	snapshotRepoPath   string
	snapshotDir        string
)

var snapshotCmd = &cobra.Command{
	Use:   "snapshot",
	Short: "Save a schema snapshot with git metadata",
	Long: `snapshot saves a copy of a schema file to a snapshot directory,
embedding the current git commit and branch in the filename.

Examples:
  schemactl snapshot --schema api/openapi.yaml
  schemactl snapshot --schema openapi.json --dir .snapshots --repo ./myrepo
  schemactl snapshot --schema api/openapi.yaml --json`,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if snapshotSchemaFile == "" {
			fmt.Fprintln(os.Stderr, "Error: --schema is required")
			_ = cmd.Help()
			os.Exit(2)
		}

		result, err := schemactl.RunSnapshot(snapshotRepoPath, snapshotSchemaFile, snapshotDir)
		if err != nil {
			exitFail("SNAPSHOT_ERROR", err.Error(), "Ensure --schema points to an existing file and --dir is writable.")
		}

		if jsonFlag {
			env := schemactl.MakePass(result)
			schemactl.PrintJSON(env)
		} else {
			fmt.Printf("snapshot: %s\n", result.SnapshotFile)
			fmt.Printf("  source : %s\n", result.SourceFile)
			fmt.Printf("  commit : %s\n", result.GitCommit)
			fmt.Printf("  branch : %s\n", result.GitBranch)
			fmt.Printf("  size   : %d bytes\n", result.SizeBytes)
			fmt.Printf("  at     : %s\n", result.CreatedAt.Format("2006-01-02T15:04:05Z"))
			fmt.Println("\nverdict: PASS")
		}
		return nil
	},
}

func init() {
	snapshotCmd.Flags().StringVar(&snapshotSchemaFile, "schema", "", "Path to schema file to snapshot (required)")
	snapshotCmd.Flags().StringVar(&snapshotRepoPath, "repo", ".", "Path to git repository root")
	snapshotCmd.Flags().StringVar(&snapshotDir, "dir", filepath.Join(".schemactl", "snapshots"), "Directory to store snapshots")
}

// ---------------------------------------------------------------------------
// diag
// ---------------------------------------------------------------------------

var diagCmd = &cobra.Command{
	Use:   "diag",
	Short: "Check required tools and environment",
	Long: `diag verifies that all required tools and environment variables are available.

Required tools:
  git — used for diff and snapshot commands

Examples:
  schemactl diag
  schemactl diag --json`,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		result := schemactl.RunDiag()
		verdict := "pass"
		if !result.AllOK {
			verdict = "fail"
		}

		if jsonFlag {
			env := schemactl.Envelope{
				SchemaVersion: "1",
				Verdict:       verdict,
				Result:        toRaw(result),
			}
			schemactl.PrintJSON(env)
		} else {
			printDiagHuman(result, verdict)
		}

		if verdict == "fail" {
			os.Exit(1)
		}
		return nil
	},
}

func printDiagHuman(r schemactl.DiagResult, verdict string) {
	fmt.Println("diag: environment check")
	for _, c := range r.Checks {
		status := "OK     "
		if !c.OK {
			status = "MISSING"
		}
		if c.Version != "" {
			fmt.Printf("  %-20s [%s] %s (%s)\n", c.Name, status, c.Detail, c.Version)
		} else {
			fmt.Printf("  %-20s [%s] %s\n", c.Name, status, c.Detail)
		}
	}
	fmt.Printf("\nverdict: %s\n", map[string]string{"pass": "PASS", "fail": "FAIL"}[verdict])
}

// ---------------------------------------------------------------------------
// cheatsheet
// ---------------------------------------------------------------------------

var cheatsheetCmd = &cobra.Command{
	Use:   "cheatsheet",
	Short: "Print a compact quick-reference guide",
	Long:  `cheatsheet prints a quick-reference of all schemactl commands and flags.`,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		if jsonFlag {
			type cheatEntry struct {
				Command     string `json:"command"`
				Description string `json:"description"`
				Example     string `json:"example"`
			}
			entries := []cheatEntry{
				{"diff", "Diff two schema versions (git refs or files)", "schemactl diff --base HEAD~1 --head HEAD --schema api/openapi.yaml"},
				{"validate", "Validate schema file structure", "schemactl validate api/openapi.yaml"},
				{"snapshot", "Save schema snapshot with git metadata", "schemactl snapshot --schema api/openapi.yaml --dir .snapshots"},
				{"diag", "Check required tools and env vars", "schemactl diag"},
				{"cheatsheet", "Print this quick reference", "schemactl cheatsheet"},
			}
			env := schemactl.MakePass(map[string]interface{}{
				"commands":     entries,
				"global_flags": []string{"--json"},
				"exit_codes": map[string]int{
					"success":   0,
					"fail":      1,
					"usage":     2,
					"not_found": 3,
				},
			})
			schemactl.PrintJSON(env)
		} else {
			fmt.Print(cheatsheetText)
		}
		return nil
	},
}

const cheatsheetText = `schemactl — API and database schema management
===============================================

COMMANDS
  diff        Compare two schema versions (git refs or files)
  validate    Validate a schema file for structural correctness
  snapshot    Save a schema snapshot with git metadata
  diag        Check required tools and environment
  cheatsheet  Print this quick reference

GLOBAL FLAGS
  --json      Output structured JSON (all commands)

DIFF
  schemactl diff --base <ref> --head <ref> --schema <path> [--repo <dir>]
  schemactl diff --base HEAD~1 --head HEAD --schema api/openapi.yaml
  schemactl diff --base v1.0 --head v2.0 --schema openapi.json --repo ./myrepo --json

VALIDATE
  schemactl validate <schema-file>
  schemactl validate api/openapi.yaml
  schemactl validate openapi.json --json

SNAPSHOT
  schemactl snapshot --schema <file> [--dir <snapshot-dir>] [--repo <dir>]
  schemactl snapshot --schema api/openapi.yaml
  schemactl snapshot --schema openapi.json --dir .snapshots --json

DIAG
  schemactl diag
  schemactl diag --json

JSON ENVELOPE (all commands with --json)
  pass:  {"schema_version":"1","verdict":"pass","result":{...}}
  fail:  {"schema_version":"1","verdict":"fail","error":{"code":"...","message":"...","suggestion":"..."}}

EXIT CODES
  0 = success / pass
  1 = fail (breaking changes, validation errors, tool errors)
  2 = usage error (bad flags)
  3 = not found (file or resource missing)

REQUIRED TOOLS
  git — version control for diff and snapshot

PIPELINE: breaking_change_detection
  # In CI: fail the build if breaking changes are detected
  schemactl diff --base origin/main --head HEAD --schema api/openapi.yaml --json
`
