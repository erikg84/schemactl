# AGENTS.md — schemactl

API/database schema management CLI (OpenAPI diff, breaking-change detection, validation).

## Workspace layout

Multi-module Go workspace (`go.work`, Go 1.23.0 — note: older than the other `*ctl` repos' 1.26.x) with a `replace` directive:

```
go.work                # use ./cmd/schemactl and ./pkg/schemactl
cmd/schemactl/         # module github.com/dallaslabs/schemactl/cmd — cobra CLI
pkg/schemactl/         # module github.com/dallaslabs/schemactl/pkg — business logic, no external deps
```

- `cmd`'s go.mod replaces `github.com/dallaslabs/schemactl/pkg` with `../../pkg/schemactl`.
- Only external dependency in the workspace: `github.com/spf13/cobra`.

## Commands

Use the Makefile at the repo root, not raw `go` at the root:

```sh
make build    # builds ./schemactl at repo root (not bin/)
make install  # build + copy to ~/.local/bin/schemactl
make test     # go test -v in pkg/schemactl and cmd/schemactl
make clean    # remove ./schemactl
```

There is no `tidy` target here (unlike sibling repos); run `go mod tidy` inside each module manually if needed.

## cmd vs pkg boundaries

- `cmd/schemactl/main.go`: cobra commands (`diff`, `validate`, `snapshot`, `diag`, `cheatsheet`), flag wiring, `exitFail`/`exitNotFound` helpers, human-readable printers.
- `pkg/schemactl/core.go`: envelope helpers (`MakePass`, `MakeFail`, `PrintJSON`), `RunDiff`, `RunValidate`, `RunSnapshot`, `RunDiag`, git shell-outs (`git show <ref>:<path>`, `git rev-parse`, etc.), and the dependency-free line-based diff/validate heuristics.

## Gotchas

- The `diff` implementation is intentionally heuristic: it compares trimmed line sets between the two versions and flags removals touching keywords (`/paths/`, `required:`, `type:`, `format:`, `enum:`, `operationId:`) as breaking. It is not a full OpenAPI semantic diff — don't describe it as one.
- Refs for `--base`/`--head` are detected as git refs vs file paths; git lookups run via `git -C <repo> show`.
- `validate` has no external YAML parser: JSON goes through `json.Unmarshal` + map checks; YAML gets basic structural checks. Missing `info` is an error; missing `openapi`/`swagger` version or `paths` are warnings.
- `snapshot` writes copies into `.schemactl/snapshots/` (override `--dir`) with git commit/branch embedded.
- JSON envelope (`--json` persistent root flag): `{schema_version, verdict, result|error}`; error carries `code`/`message`/`suggestion`.
- Exit codes: 0 pass, 1 fail (including breaking changes from `diff`), 2 usage, 3 not found.