# schemactl

API and database schema management CLI — OpenAPI diff, breaking change detection, and schema validation.

## Install

```sh
make install   # builds ./schemactl and installs to ~/.local/bin/schemactl
```

## Commands

| Command    | Description |
|------------|-------------|
| `diff`     | Compare two schema versions (git refs or file paths) for breaking changes |
| `validate` | Validate a schema file (.json/.yaml/.yml) for structural correctness |
| `snapshot` | Save a schema snapshot with git commit/branch metadata |
| `diag`     | Check required tools (`git`) and environment |
| `cheatsheet` | Print a compact quick-reference guide |

All commands accept `--json` for structured output.

## Examples

```sh
# Diff a schema between two git refs (refs may also be file paths)
schemactl diff --base HEAD~1 --head HEAD --schema api/openapi.yaml
schemactl diff --base v1.0.0 --head v1.1.0 --schema openapi.json --repo ./myrepo

# Validate (JSON or YAML, OpenAPI/Swagger)
schemactl validate api/openapi.yaml
schemactl validate openapi.json --json

# Snapshot with git metadata (defaults to .schemactl/snapshots/)
schemactl snapshot --schema api/openapi.yaml
schemactl snapshot --schema openapi.json --dir .snapshots --repo ./myrepo

# Environment check
schemactl diag
```

### diff flags

| Flag      | Description |
|-----------|-------------|
| `--base`  | Base git ref or file path (required) |
| `--head`  | Head git ref or file path (default: HEAD) |
| `--schema`| Schema file path relative to repo root (required) |
| `--repo`  | Git repository root (default: `.`) |

`diff` exits 1 when breaking changes are detected (verdict: fail); otherwise it reports added/removed/changed counts and passes.

## JSON envelope

```json
{
  "schema_version": "1",
  "verdict": "pass",
  "result": { }
}
```

On failure, `verdict` is `"fail"` and an `error` object carries `code`, `message`, `suggestion`.

## Exit codes

| Code | Meaning |
|------|---------|
| 0 | success / pass |
| 1 | failure (e.g. breaking changes detected, invalid schema) |
| 2 | usage error |
| 3 | not found |