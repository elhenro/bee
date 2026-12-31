# Contributing to bee

Thanks for the interest. bee is small, opinionated, and deliberately
minimal. Keep contributions in that spirit.

## Repo layout

```
cmd/bee/         entry, headless, TUI, fan, swarm, install-shims
internal/loop/   agent turn loop
internal/tools/  apply_patch, shell, read
internal/skills/ parse, shim, watcher, registry, bundled defaults
internal/knowledge/ on-disk frontmatter knowledge store (scan + query + write)
internal/llm/    OpenAI-compatible provider + wire translation
internal/caveman/ embedded prompt-injection rules
internal/sandbox/ scope policy + sandbox-exec/bwrap
internal/session/ JSONL rollouts + parent-pointer tree
internal/hive/   fan-out + queen-and-workers
internal/tui/    bubbletea app
internal/config/ TOML config
internal/types/  agent-owned message/tool types
```

Each internal package is independently testable, doesn't import siblings
except via clearly-named entry points, and respects the ≤300-lines-per-file
convention.

## Build & test

```sh
make check   # build, vet, race tests (-count=1 -shuffle=on), lint, tidy diff, govulncheck
make fmt     # gofumpt + goimports (writes)
make test    # go test -race -mod=readonly -count=1 -shuffle=on ./...
make lint    # go vet ./... + golangci-lint run
make vuln    # go tool govulncheck ./...
```

CI runs the same gates on Linux, macOS, Windows. golangci-lint uses
`.golangci.yml` (standard set + bodyclose, depguard, errorlint, gosec,
intrange, misspell, modernize, nilerr, nilnesserr, nolintlint, unconvert,
whitespace; gosec is excluded in tests).

## Local development

```sh
# interactive against your real provider
go run ./cmd/bee

# offline / deterministic
BEE_TEST_PROVIDER=stub go run ./cmd/bee run --headless "hi"

# point bee at an isolated home (does not touch ~/.bee)
BEE_HOME=/tmp/bee-dev go run ./cmd/bee
```

## Style

- Code: ≤300 lines per Go file. Split before you bloat.
- Comments: lowercase, minimal, skip articles. Only when non-obvious.
- Errors: wrap with `%w` and a short call-site identifier
  (`fmt.Errorf("foo: %w", err)`). Compare with `errors.Is`/`errors.As`.
  Never swallow without a reason.
- Imports grouped stdlib / third-party / project.
- Tests next to code as `*_test.go`. Prefer table-driven. No `t.Skip`, no
  live network or live LLM calls, no `time.Sleep` for synchronization.
- `//nolint:<linter> // reason` only; prefer a real fix or a tighter config
  exclusion. Bare `//nolint` fails `nolintlint`.
- No new deps unless absolutely necessary. Keep the dep tree small; add no
  module without explicit approval and keep `go mod tidy -diff` empty.
- Keep `make vuln` clean: bump the Go directive/module when govulncheck
  reports a fixed version.

## Commits

Conventional Commits. Subject ≤50 chars, imperative.

```
feat(skills): add http skill kind
fix(loop): cancel context on tool error
docs(readme): tighten three-wedges section
```

Body only when the "why" is non-obvious. Skip otherwise.

## PRs

- One topic per PR. If the diff outgrows the description, split it.
- Include a "Test plan" section. List the commands you ran and what
  passed.
- Pass `go test ./...` and `golangci-lint run` before requesting review.
- Re-run `go vet` after touching any file.

## Issues

Bugs: include repro, `bee version`, the failing command, and a stderr
excerpt. Feature requests: open a discussion first if it's bigger than
one file's worth of code.

## License

By contributing you agree your work is released under the MIT License,
same as the rest of the project.
