# Changelog

> Reconstructed from git history on 2026-12-13.

## 2026-06-05

### Initial release

- cobra CLI with persistent `--json` flag and JSON envelope output (`schema_version` 1, pass/fail verdict, error code/message/suggestion).
- `diff` — compare two OpenAPI schema versions across git refs or file paths (`git show <ref>:<path>`), with line-set based breaking-change detection (removals touching `/paths/`, `required`, `type`, `format`, `enum`, `operationId`) and added/removed/changed counts; exits 1 on breaking changes.
- `validate` — structural validation for JSON and YAML schema files without external parsers; requires an `info` object, warns on missing `openapi`/`swagger` version or `paths`.
- `snapshot` — copy a schema file into `.schemactl/snapshots/` (configurable `--dir`) with git commit and branch metadata.
- `diag` — verify `git` availability and environment.
- `cheatsheet` — compact quick-reference guide.
- Exit codes: 0 pass, 1 fail, 2 usage, 3 not found.
- Makefile targets `build` (repo-root binary), `install` (~/.local/bin), `test`, `clean` over a two-module `go.work` (`cmd/schemactl`, `pkg/schemactl`).