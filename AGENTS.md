# AGENTS.md

Guidance for agents (and humans) working on this repository. Read this **before** any non-trivial change.

## Project

`bee` is a pure-Go single-binary coding agent. Three intentional wedges over other CLI coding agents:

1. **Skills are `bee <name>` subcommands.** `~/.bee/skills/<name>.md` is invokable as `bee <name> [args...]` — one binary, one PATH entry, no shell shims sprayed onto `$PATH`. Unknown `arg[1]` falls through to skill-registry lookup via `dispatchSkill`.
2. **Skills are agent endpoints.** Three kinds: `prompt` | `exec` | `recipe`. The same skill is surfaced both as a `bee <name>` subcommand AND a model-callable tool the agent can invoke mid-task (exec only; prompt/recipe fold into the user turn). A recipe whose every step has a `kind` (`tool` | `shell` | `bee`) is a **runtime recipe**: `bee <name>` executes it in Go (`internal/recipe/`), deterministic steps cost no tokens, and only `bee` steps spawn a model turn.
3. **Budgeted context.** System-prompt budget, tool-output cap, tool descriptions and skill manifest are token-budgeted by flat config fields (one set of defaults for every model, no profiles); memory injection is lazy top-k. Lower the budgets in `~/.bee/config.toml` to run against a small-context local Ollama.

Other load-bearing choices: `apply_patch` collapses write/edit/multi-edit on capable models (`hashline_edit` stays available for line-number edits); codex-style sandbox scopes plus an `untrusted` approval mode; frontmatter knowledge store with lazy top-K selection; textmode wrapper that emits XML-style tool calls for local models that ignore `tool_calls`.

## Local LLMs

`bee` is designed to work well with local LLMs. Key features:

- **Text mode** (`tool_format = "xml"`): injects an XML-style tool advert into the system prompt and parses `<tool>{...}</tool>` envelopes out of the assistant content stream. Designed for local models that ignore `tool_calls`. Local providers default to grammar-constrained JSON tool calls (`tool_format = "json"`).
- **Caveman rules**: prompt-injection compression rules (`rules/{full,lite,ultra}.md`) that compress bee's responses without affecting user input.
- **Stub provider**: `BEE_TEST_PROVIDER=stub` for offline development and testing.
- **4k-context friendly**: the whole system is designed to run on a 4k-context local Ollama as well as frontier APIs.

## Commands

```sh
go build ./...                                # full build (must stay clean)
go build -o ~/.local/bin/bee ./cmd/bee        # install local
go test ./...                                 # all tests
go test ./internal/<pkg>/... -run TestName    # single package or test
go vet ./...                                  # vet (must stay clean)
golangci-lint run                             # uses .golangci.yml (strict v2 set)
make check                                    # build + vet + race tests + lint + tidy diff + govulncheck
```

`make fmt` runs the configured formatters (gofumpt + goimports). A change is done only when `make check` exits 0.

Hygiene rules (enforced by `.golangci.yml`): wrap errors with `%w`, compare with `errors.Is`/`errors.As`; `//nolint:<linter> // reason` only (bare or unexplained nolints fail); no `t.Skip`, no live network or live LLM in unit tests; no new dependency without explicit approval — `go mod tidy -diff` must stay empty and `make vuln` must stay clean. `internal/frontmatter` is a leaf parser (depguard blocks net/http, os/exec and bee-internal imports).

End-to-end smoke without network (used by CI and during development):

```sh
BEE_TEST_PROVIDER=stub ./bee run --headless "anything"
BEE_TEST_PROVIDER=scripted BEE_TEST_SCRIPT=<fixture.jsonl> ./bee run "..."
```

Real OpenRouter smoke (requires `OPENROUTER_API_KEY`):

```sh
./bee run "say hi in three words"
BEE_PROVIDER=anthropic BEE_MODEL=claude-sonnet-4-5 ./bee run "say hi in three words"   # override provider/model inline
```

First-run is implicit: `bee run` / `bee` / `bee <skill>` all call `ensureFirstRun`, which creates `~/.bee/skills` and drops the bundled skills the first time it sees an empty dir. User edits are preserved on subsequent installs.

Override `$HOME` via `BEE_HOME=/tmp/iso` for hermetic install tests.

## Subcommands

`cmd/bee/main.go` dispatches a small fixed set; everything else falls through to skill lookup.

| Command | What it does |
|---|---|
| `run` / `-p` / `--print` | Headless single-shot run. Engine + stdout, no TUI. |
| *(none)* | TUI (`tui.go`). Same Engine wiring as `run`. |
| `back` | Re-enter a previous session by id or tree branch — replays history. |
| `fan` | N independent engines, same prompt, parallel. |
| `swarm` | Planner decomposes → worker pool executes → planner synthesizes. |
| `hyperplan` | 5 critic engines + 1 synthesizer queen over a plan draft. |
| `explain` | Review guide for a session (default latest): per request, the files changed and the `why` the agent recorded. |
| `quiz` | Opt-in active mode: guess the recorded reason for each change before it is shown. No model call. |
| `hive` | Lists active bees and recent sessions on stdout (the pool runtime itself is shared by `swarm`/`fan`). |
| `bg` | Re-exec headless with a pinned session id, detached via `Setsid`. |
| `agents` | TUI overview of parallel detached agents — each chat submit spawns one in its own worktree. |
| `remote-control` | Serves a local web relay (URL + QR) to drive bee from another device over the LAN. |
| `zzz` | Overnight autonomous-commit loop. Same engine, sentinel-driven stop. |
| `cron` | `ls` / `run <name>` / `daemon` over `[[cron.jobs]]` in config. Jobs run through the shell and take the zzz worktree lock, so cron and `zzz` never drive one tree at once. |
| `doctor` | Read-only preflight: provider keys, sandbox tools, ollama probe, models cache. |
| `update` | Run the upstream installer for the latest `main` build. |
| `bench` | Small-model benchmark harness — scored task suite with ledger + holdout split. |
| `waggle` | `ls` / `gc` over the procedure-memory library (`internal/waggle/`). |
| `version` / `-v` / `--version` | Build version. |
| `help` / `-h` / `--help` | Usage. |
| *anything else* | `dispatchSkill(arg[1], rest...)` → headless run with `--skill <name>`. Falls back to the waggle stores (`waggle_skill.go`): an exec waggle follows directly, a recipe waggle runs through the recipe executor. |

`stub_provider.go` is gated by `BEE_TEST_PROVIDER=stub` (or `scripted` for fixture-driven runs) so the binary works offline in tests.

## Architecture

Clean **types → provider → tools → loop → ui** stack. Internal packages talk via the interfaces in `internal/types`, `internal/llm/provider.go`, `internal/tools/registry.go`. Implementations stay swappable.

- **`cmd/bee/`** — entry + subcommand wiring. `main.go` is a stdlib switch (see table above). `run.go` is the headless engine path; `run_tools.go` builds the tool registry (with optional `writeRe` path filter for confined runs and an `approval.Approver` for dangerous-command gating); `run_provider.go` resolves provider/model from config + env. `tui.go` wires the same Engine into the Bubbletea app. `fan.go`/`swarm.go`/`hyperplan.go`/`hive.go` build N engines for multi-bee work. `bg.go` daemonizes; `agents.go` opens the parallel-agents pane; `zzz.go` runs the overnight loop. `doctor.go` is the preflight. `stub_provider.go` is gated by `BEE_TEST_PROVIDER`.

- **`internal/loop/`** — the agent turn loop. `Engine.Run(ctx, userMsg)` selects knowledge entries → assembles system prompt → streams provider events → dispatches tool calls serially → folds results → recurses. Hard `MaxIterations` cap (config). `Role ∈ {worker, scout, queen}` (`role.go`): worker = full surface with a per-turn read|act classifier (a read-only turn uses the `readOnlyTools` whitelist), scout = read-only research + web (`web_search`/`web_fetch`), queen = spawns a hive (TUI only). Each role bakes its own reasoning budget (`RoleThinking`); `yolo` is a separate auto-approve toggle, not a role. Legacy `mode`/`mastermind` config keys migrate forward on load (`config/load.go`). `compact.go` summarizes mid-history when context fills; `recap.go` produces post-turn end-of-task recaps when enabled. `Engine.PromptTail` is a per-iteration hook whose text rides the volatile system-prompt suffix (after the prompt-cache breakpoint, see `prompt_tail.go`); the hive uses it for the pheromone card. `handoff.go` builds the rescue brief for a model switch and the hive's death report (`BuildDeathReport`) from the same distillation path. `done_signal.go` + sentinel markers let unattended loops detect "I'm done". `sandbox_wrap.go` wraps shell calls with the active sandbox policy. `KnowledgeStore` is an interface so the loop never imports `internal/knowledge` directly. Harness latency rules, each pinned by a test: nothing but the model and tools may block the path to the next request. Auto-compact starts a background summary at 85% of its trigger (`turn_compact_spec.go`) and swaps it in when the trigger fires, summarizing inline only if that failed. A failed compaction latches for the rest of the Run. A hosted context-window probe runs detached (`turn_probe.go`). Usage and lifetime cost writes go to a background writer (`internal/cost/writer.go`) that `Run` flushes on return; anything else that records usage must call `cost.Flush()` before exiting. A context-overflow 400/413 compacts and retries once (`turn_overflow.go`) instead of reaching the malformed-tool-call recovery. A leading run of read-only tool calls starts as soon as the stream delivers each one (`turn_early.go`); the first other call closes early dispatch for the turn, so mutators still run after the stream ends and in order. `--json` emits `{"type":"harness","name":"first"|"between","ms":N}` gauges (`turn_gauge.go`): wall time bee itself spent before the first request and between a stream end and the next request, tool time excluded. Both should stay near zero; `internal/loop/overhead_bench_test.go` measures per-iteration cost against a zero-latency provider.

- **`internal/llm/`** — `Provider` interface + adapters. Built-ins:
  - `openai_compat.go` — OpenRouter / OpenAI / DeepSeek / Groq / Ollama / LM Studio via `base_url + wire_api=chat`. Streaming in `openai_compat_stream.go`; stall-watchdog in `openai_compat_stall_test.go`.
  - `claude.go` — native Anthropic Messages API (`wire_api=anthropic-messages`), streaming in `claude_stream.go`, thinking-block aware.
  - `chatgpt.go` — OAuth-backed ChatGPT account via `internal/auth` (`wire_api=responses`); request/stream split across `chatgpt_request.go`/`chatgpt_stream.go`, with `chatgpt_auth.go`/`chatgpt_models.go` for token + model handling.
  - `gemini.go` — native Google Gemini (`wire_api=gemini`).
  - `textmode.go` — wraps another `Provider`, injects an XML-style tool advert into the system prompt and parses `<tool>{...}</tool>` envelopes out of the assistant content stream. Opt-in via `tool_format = "xml"` for local models that ignore `tool_calls`. Parser in `textmode_parse.go` plus `textmode_{envelope,dsml,attr,json}.go`; `wire.OutsideStrings` is the shared JSON-string-aware scanner.
  - `thinking_hybrid.go` — handles providers that emit reasoning in a side channel vs. inline `<thinking>` tags.
  - `models.go` + `models_cache.go` + `models_hardcoded.go` — model registry with on-disk cache; pricing fuels `internal/cost`.
  - `wire/` — translates internal `types.Message`/`ToolUse`/`ToolResult` to/from each provider's wire format: `openai.go`/`openai_stream.go`, `anthropic_messages.go`/`anthropic_messages_stream.go`, `responses.go`/`responses_stream.go`, `gemini.go`. **Internal message types are agent-owned — never leak provider SDK types upward.**
  - `mockprov/` — fixture-driven `Provider` for scripted e2e tests.

### Providers

Built-in provider blocks ship in `internal/config/defaults.go` (`Providers` map); override per-project in `~/.bee/config.toml`. The env-var in the `EnvKey` column is read at startup unless `KeyOptional=true`.

| Provider | Base URL | Wire API | Env Key | Auth |
|---|---|---|---|---|
| `openrouter` | `https://openrouter.ai/api/v1` | `chat` | `OPENROUTER_API_KEY` | key |
| `openai` | `https://api.openai.com/v1` | `chat` | `OPENAI_API_KEY` | key |
| `anthropic` | `https://api.anthropic.com/v1` | `anthropic-messages` | `ANTHROPIC_API_KEY` | key |
| `gemini` | `https://generativelanguage.googleapis.com/v1beta` | `gemini` | `GEMINI_API_KEY` | key |
| `ollama` | `http://localhost:11434/v1` | `chat` | — | none (local) |
| `omlx` | `http://localhost:8000/v1` | `chat` | `OMLX_API_KEY` | key (optional) |
| `chatgpt` | `https://chatgpt.com/backend-api/codex` | `responses` | — | OAuth (`/login chatgpt`) |

Any new OpenAI-compatible endpoint (DeepSeek, Groq, Together, custom proxy, …) is a config-only addition — no code, just a `[providers.<name>]` block:

```toml
default_provider = "openrouter"
default_model    = "anthropic/claude-sonnet-4.5"

[providers.openrouter]
base_url      = "https://openrouter.ai/api/v1"
wire_api      = "chat"
env_key       = "OPENROUTER_API_KEY"
default_model = "anthropic/claude-sonnet-4.5"
reports_cost  = true
route_sort    = "price"   # cheapest upstream first (default for openrouter); "none" omits

[providers.deepseek]
base_url      = "https://api.deepseek.com/v1"
wire_api      = "chat"
env_key       = "DEEPSEEK_API_KEY"
default_model = "deepseek-chat"
```

- **`internal/tools/`** — current surface (Spec name in `tools/<dir>/<dir>.go`):
  - **Read-side**: `read`, `search` (regex grep, code in `internal/tools/grep/`), `glob` (filename match, code in `internal/tools/find/`), `ls`, `godoc` (`go doc -short` for a package/symbol), `codegraph` (symbol-relationship queries over the project's CodeGraph index).
  - **Web**: `web_search` (Brave Search API, top-5 results), `web_fetch` (fetch + extract a URL; cancellable, one shared transport per scope).
  - **Browser** (`internal/tools/browser/`): native chromedp tools sharing one lazy Chrome session: `browser_open`, `browser_snapshot`, `browser_console`, `browser_click`, `browser_type` (ref-based accessibility snapshots). Compiled only with `-tags browser` (a `!browser` stub keeps default builds chromedp-free and returns a clear error); `browser_screenshot` is added only when `[browser.vision] model` is set and describes the image through that vision model. Off by default at runtime: `[browser] enabled = true` or `bee run --browser`, plus optional `headless`, `chrome_path`, `[browser.vision]`. It drives an installed Chrome or Chromium and never bundles one; `appendBrowserTools` in `cmd/bee/run_tools.go` registers it only when enabled and `browser.DetectChrome` finds a binary. Under a confined sandbox scope navigation is limited to public http/https hosts; under danger-full-access `file://`, localhost and LAN are allowed.
  - **Write-side**: `apply_patch` (unified-diff multi-edit), `write`, `edit` (search-and-replace, code in `internal/tools/edit_diff/`), `hashline_edit` (line-number based, robust on small models).
  - **Shell**: `bash` (code in `internal/tools/shell/`, wrapped by sandbox policy + `internal/approval` for dangerous-command gating).
  - **Background jobs**: `bash` takes `background: true` when a job manager is wired (TUI and plain `bee run`; the flag is absent from the schema otherwise). It passes the same approval gate, then returns at once while the command runs on the manager's context, so ending or cancelling the turn leaves it running. `job` (`list` / `output` / `kill`) is registered only next to a job-aware `bash`. Default background timeout is 30 minutes. Hive workers, `bee bg`, skills, goals and `zzz` get no manager.
  - **Knowledge**: `knowledge_search`, `knowledge_write` — frontend to `internal/knowledge`. Disabled when `[memory] enabled=false`.
  - **Procedure memory**: `waggle_lookup` — list or run a crystallized read-only route (waggle) on demand. Registered only when the library is non-empty and `[waggle] enabled` (default on); see `internal/waggle/`.
  - **Meta**: `tool_lookup` — model-callable "what tools do I have, and how do I use them?" Reads back from the registry so it always sees the live filtered surface, including user-defined tools. `ask_user` — pose a multiple-choice question and block on the user's pick (auto-resolves headless via `internal/ask`). `escalate` — signal "stuck, same approach failed repeatedly" for unattended-loop handling.
  - **Config-defined**: `usertool` wraps `[[user_tools]]` entries from `~/.bee/config.toml` as model-callable subprocess tools.
  - **Common**: `truncate.go` caps tool-result payload at `Config.ToolOutputTokens`; `relpath.go` keeps paths repo-relative; `argparse.go` normalizes mixed-shape inputs from different providers.

  `buildToolsWithApprover(..., withWriteFilter(re))` in `cmd/bee/run_tools.go` threads a write-path regex into every mutation tool for confined runs. `Engine.Run` dispatches a turn's read-only tools concurrently and runs mutators/shell serially as barriers (see `dispatchTools` in `internal/loop/turn_tools.go`): all in-flight reads complete before a mutator runs, and nothing new starts until it returns, preserving happens-before and avoiding sandbox contention.

- **`internal/prompt/`** — assembles the per-turn system prompt: caveman rules + identity + tool manifest + skills + selected memories. Honors `Config.SystemPromptBudget` by truncating low-priority sections. `atexpand.go` resolves `@file` references; `context.go`/`context_warning.go` track approaching window limits.

- **`internal/commands/`** — slash-command registry for the TUI (`/login`, `/logout`, `/compact`, `/model`, etc.). Commands depend on a `Side` interface implemented by the TUI so the registry stays decoupled from Engine/TUI internals.

- **`internal/auth/`** — OAuth 2.0 PKCE flow for the ChatGPT provider. `flow.go` does the token exchange, `server.go` is the loopback callback listener, `jwt.go` decodes the OIDC `id_token` to cache `chatgpt_account_id`, `storage.go` persists tokens to `~/.bee/auth/`.

- **`internal/tools/dirgate/`** — default-scope guard: `read`/`ls`/`search`/`glob`/`write`/`edit`/`hashline_edit` stay in the start directory. A path outside asks through the approval gate (key `dir:<path>`): once, session (covers the subtree), or forever (persisted in `sandbox.command_allowlist`, all agents). Off via `[sandbox] allow_outside_cwd = true`, `--yolo`, or a confined scope (which already contains them). Shell (`bash`) and `apply_patch` are not gated.

- **`internal/approval/`** — gates dangerous shell commands behind a user decision. `safety.DetectDangerous` flags a command → `Approver.Request` asks. Decisions cache for the session; `AllowAlways` persists via the caller-supplied callback (writes `config.command_allowlist`). CLI implementation for headless; TUI implements its own approver. `Static{AllowOnce}` is the auto-approve path for the `--yes`/`--yolo` flag or the persisted `yolo` toggle (`cfg.Yolo`).

- **`internal/cost/`** — process-local thread-safe tracker for per-turn token usage and dollar cost. Consumed by the TUI status bar (live session total) and the cost-monitor pane (historical breakdown). Prices come from `llm/models.go`.

- **`internal/safety/`** — defense-in-depth guards on top of the sandbox: secret redaction on tool output, path/shell-command checks that refuse obviously sensitive targets (`~/.ssh`, `.env`, etc.) even when sandbox scope would allow it. `DetectDangerous` feeds the approval gate.

- **`internal/jsonmode/`** — NDJSON event emitter for `bee run --json`. Decoupled from `llm.Usage` to avoid an import cycle.

- **`internal/frontmatter/`** — minimal YAML-subset frontmatter parser (maps, lists, nested maps, quoted/block scalars) shared by skills, knowledge and waggle; keeps the repo free of a YAML dependency.
- **`internal/skills/`** — parser (`parse.go`), in-memory registry (`registry.go`). `recipe.go` folds a legacy recipe into a prompt the model walks; `recipe_runtime.go` validates a runtime recipe (every step kinded, `next`/`on_failure` targets resolve, `fail_if` compiles, `kind: tool` may not name `bash`) and sets `Skill.Runtime`. Skills are surfaced via the `bee <name>` dispatcher in `cmd/bee/main.go` — there are no shell shims or PATH mutations. `bundled/` ships defaults (`about.md`, `calc.md`, `caveman-commit.md`, `caveman-review.md`, `check-tests.md`, `criticize.md`, `efficient-search.md`, `explore.md`, `hermes.md`, `plan.md`, `research.md`, `session.md`, `ultraplan.md`) as `embed.FS`; `WriteDefaults` is called on first run and preserves user edits.

- **`internal/recipe/`** — executor for runtime recipes. `Run(ctx, host, skill, opts)` walks the steps: `shell` runs through the host's gated `bash` tool (sandbox + approval apply, every templated value is shell-quoted on substitution), `tool` calls a registered tool with templated JSON args, `bee` hands one bounded turn to a model (optional tool allowlist) and captures its final text. Templates are plain `{{args}}`, `{{argv.N}}`, `{{<step-id>}}`; an unknown placeholder fails the step rather than expanding empty. Flow: `next` (following step | `stop` | `escalate` | step id) after success, `on_failure` (abort | `escalate` | step id) after a failure, `fail_if` regexp turns a matching output into a failure so a bee step can branch by answer. A step budget caps cycles. `Host` is the only seam: `cmd/bee/recipe_host.go` implements it over `Engine.CallTool` (`internal/loop/call_tool.go`, runs a tool outside a turn through the model-call path minus the per-turn gate) and `hive.SpawnWorker`. Exit codes from `bee <recipe>`: 0 ok, 8 escalated, 1 failed; stdout carries only the last step's output, progress and streamed bee text go to stderr.

- **`internal/knowledge/`** — per-project on-disk knowledge store. Frontmatter MD records with freeform tags + explicit priority + optional expiry. Parallel `scan.go` reads headers only (mtime-sorted, capped); `query.go` calls a side-channel LLM to extract 1–3 keyword hints and ranks entries by tag overlap + priority + recency. `age.go` produces freshness annotations; >1d-old records get a "verify before asserting" warning when injected.

- **`internal/learn/`** + the `why` arg in `internal/types/call_label.go`: learning aids on the review path. `why` is an optional one-line arg on the mutators (`apply_patch`/`write`/`edit`/`hashline_edit`), offered by `loop.addDisplayArgs` next to the call label (and the prompt's `Reasons` block) and stripped by `ToolUse.Args()` before the tool runs or the call is compared; a missing one never fails a call. `learn.Touched` is the one walk over a turn's mutations (the recap reuses it) and `learn.turns` the one definition of a turn (loop-injected steer/nudge/job messages do not split it). The tool card renders it under the header, `recap.go` feeds the turn's reasons to the side call (recap format: what changed and why, `Check:`, `Next:`; on by default, dropped only for on-host providers), and the prompt's `Reasons` block (`prompt/learn.go`) asks for it. `learn.ChangeMap` is the end-of-turn card (files, `git diff --numstat`, tests the codegraph index says reach them), built in Go after the stream ends; `learn.Walkthrough` and `Cards`/`Quiz` back `bee explain` / `bee quiz`. Caveman is off by default, since terse replies hide the rationale.

- **Shared leaf helpers**: `internal/flock` (advisory file lock, one copy for cost and waggle), `internal/atomicfile` (temp + rename write), `internal/jsonl` (append one record to a JSON-lines log), `internal/pidlock` and `internal/beehome` (`Dir`/`Join`, `WriteAtomic`). Reach for these before hand-rolling a lock, an atomic write, or a `~/.bee` path. In `internal/tools`, `cmdresult.go` maps a finished command to a tool result (shell, usertool) and `search.go` holds the shared root resolution and file walk (grep, find).
- **`internal/jobs/`**: background shell commands for one bee process. `Manager.Spawn` starts a process group and returns an id; a finished job waits in a queue until someone calls `TakeDone`, which hands each job out exactly once. Two consumers, never both for one job: `Engine.injectJobNotice` (`internal/loop/jobs.go`) folds finished jobs into the transcript as a `[job N ...]` user turn at the top of the next iteration, and an idle TUI starts a turn with `Engine.JobNotice` when the manager's `Wake` channel fires (`internal/tui/app_jobs.go`; `onTurnDone` re-checks for a job that landed after the loop's last look). Headless `bee run` waits for running jobs and feeds each batch to the model (`cmd/bee/run_jobs.go`). A job killed through the `job` tool is not queued, since the model asked for it. Notice output gets the same redaction and size cap as a bash result. `[job ` is a synthetic prefix, so it never becomes the state-card goal. `Close` kills every group on exit.

- **`internal/waggle/`** — procedure memory. The miner (`recorder.go`/`miner.go`/`manager.go`) watches the loop's tool stream and crystallizes a route seen `K`+ times into a skill under `~/.bee/waggle/{proj/<hash>,user}/skills/*.md`. A read-only route becomes an exec-skill (replayable). A route with shell steps that change state is mined only when `MineConfig.Mutating` is on and every call in the window was verified by `Manager.MarkOutcome(true)` (an unattended loop reporting commit-or-reset: `bee zzz` marks commits that passed the verify gate and no-op iterations kept, reset and failed ones dropped; an ungated commit or a repair iteration leaves its span unverified); it is rendered by `promote_recipe.go` as a runtime recipe waggle with `kind: shell` steps, no `exec:` (never a model tool) and no `route:` (never replayed). The only way to run one is `bee <name>`, where each step passes the approval gate. File edits and writes are never crystallized (content, not procedure), and a shell step whose command varied across occurrences is refused. Predictive replay (`replay.go`) matches a stored prefix in Go at zero prompt cost and runs the literal remainder off the model's path, folding output into the triggering tool result; read-only, so a wrong match wastes a little read work and never mutates. `ledger.go` logs reuse and divergences; `bee waggle ls|gc` (`list.go`/`curate.go`) ranks by estimated tokens saved, prunes stale routes, demotes chronically-diverging ones, and promotes cross-project routes to user scope. `factory.go` builds the per-engine `Manager`/`Replayer`. Wired via `Engine.Waggle`/`Engine.Replay`, gated by `[waggle] enabled` (default on), active in worker/scout/queen and queen-spawned hive workers (each worker gets its own instances). Never enters the system prompt, so context cost stays O(1) in library size.

- **`internal/sandbox/`** — codex-style policy: `scope ∈ {read-only, workspace-write, danger-full-access}` plus an `approval` switch of which only `untrusted` has any effect (it gates every shell command off the known-safe list, consumed in `cmd/bee/run_tools.go`); `on-request`, `on-failure` and `never` still parse but do nothing. `macos.go` builds `sandbox-exec` profiles; `linux.go` builds `bwrap` invocations; Windows has no sandbox yet and degrades like a missing helper. `Wrap(p, cmd)` is dispatch-on-`runtime.GOOS`. **Graceful degrade**: when `bwrap`/`sandbox-exec` is missing, returns the original cmd plus a warning — the sandbox is best-effort hardening, not a security boundary.

- **`internal/caveman/`** — prompt-injection compression. Rules embedded as `embed.FS` (`rules/{full,lite,ultra}.md`). `Rules(level)` returns the text and `prompt.AssembleWithDynamic` prepends it. Default is `Full`. Caveman applies to bee's *responses*, not user input.

- **`internal/config/`** — TOML config with merge chain: `Defaults() → ~/.bee/config.toml → env (BEE_MODEL, BEE_PROVIDER, BEE_CAVEMAN)`. There are no profiles: the budgets (`SystemPromptBudget`, `MemoryBodyChars`, `ToolDescChars`, `SkillManifestChars`, `ToolOutputTokens`), `ToolFormat`, `StateCard` and `MaxIterations` are flat fields with one default for every model; keys from retired configs (`profile`, `[profiles.*]`) are ignored. `local_provider.go` handles ollama/lmstudio probing. `swarm.go` holds `[swarm]`: the fallback verify gate, `max_load_ratio`, `max_hops`, `max_resumes`, and the `worker`/`reviewer` model tiers.

- **`internal/session/`** — append-only JSONL rollouts under `~/.bee/sessions/<uuid>.jsonl`. Parent-pointer tree via `branch.go` (`BuildTree`, `LinearPath`) — message history is a tree, not a list. `Append` is mutex-guarded and only writes: the bytes land in the page cache at once, and the fsync runs on a debounced background syncer (`rollout_sync.go`, group commit, at most ~10/s), so a slow disk never sits on the turn path. `Close` does the final blocking sync.

- **`internal/hive/`** — multi-bee swarm runtime. `Pool` (fan-out, semaphore-bounded, ctx-cancellable) and `Queen` (planner decomposes a task into ≤8 sub-tasks → workers execute → planner synthesizes). The runtime concept (`hive.Worker`) is intentionally separate from the UI concept (`tui.Bee`). Two colony mechanisms keep workers aligned without talking to each other: the **pheromone card** (`pheromone.go`) is one shared card per run (goal verbatim, plan, one status row per sibling) that every worker carries in its prompt via `loop.Engine.PromptTail`, re-rendered each turn so a sibling's finish shows up next round, and mirrored to `<beeHome>/sessions/hive/<id>.pheromone.md` (the planner session for a queen run, a run id for `bee fan`, whose `Pool.Goal` heads the card and labels rows by worker name) so a second terminal can watch the hive; the **exit contract** (`report.go`) tells every worker it is disposable and that only its `## report` block (status / did / left / next) survives, so a stuck bee reports blocked with a hand-off instead of thrashing. A worker that dies anyway (iteration cap, escalate, stream failure) gets a harness-built death report distilled from its transcript (`loop.BuildDeathReport`), which reaches the synthesizer and the card instead of a bare error. Runners opt in through two optional interfaces (`Tailed`, `Reporter`); `loop.Engine` satisfies both, test stubs need neither. `Pool` and `Queen` carry a `Throttle` (`throttle.go`) that holds extra workers after they take their slot while load per core is over `[swarm] max_load_ratio`; the first worker never waits and a held one starts once its siblings finish, so load slows a hive down but never stalls it. `spawn_tier.go` routes engines by tier (`NewTiers(parent).Spawn(label, tier)`, one provider per distinct tier, built through `Engine.ProviderFor`): the TUI queen puts workers on `[swarm.worker]`, reviewers and the verifier on `[swarm.reviewer]`, the planner on the session model; `bee swarm` uses the worker tier unless `--worker-model` is given. A tier that cannot be built falls back to the parent provider with a notice.

- **`internal/agents/`** — per-agent worktree + lockfile lifecycle for `bee agents`. `spawn.go` detaches a headless engine into its own git worktree with a pinned session id; `lock.go` claims the worktree so a second spawn can't collide; `detach_unix.go`/`detach_other.go` are the platform branches; `merger.go` brings changes back: only a `done` agent is merged, under the merge lock it rebases, pins HEAD, refuses a worktree with uncommitted or untracked files (free bounce), blocks for a human any branch that touches `.bee` in any case (`guard.go`, fails closed) and refuses a main checkout whose `.bee` or `.bee/verify` is a symlink (a link could point at a file any branch may edit), runs the verify gate on a fresh detached checkout of the pinned commit (private dir under `<beeHome>/verify`, outside every agent's write roots, HEAD rechecked after) under the agents' workspace-write sandbox, so ignored leftovers cannot pass it and the gate must bring its own dependencies (`internal/gate`, read from the main checkout so a branch cannot weaken it), re-checks that HEAD and the branch ref still equal the pinned SHA, and fast-forwards the agent's base branch (recorded at spawn in `bgreg.Status.Base`, `main` for older sidecars) to that SHA. `MergerLoop` sweeps verify checkouts a killed merger left behind (`verify_sweep.go`). A conflict is a free bounce, a red verify costs a hop (`bgreg.Status.Hops`, past `[swarm] max_hops` the agent is blocked for a human); either way `resume.go` re-starts the stopped agent on its worktree with the task restated plus the feedback, spending one of `[swarm] max_resumes` (a `DONE` resets the count). An `active` agent whose pid is dead is resumed the same way. Blocked agents (`MergeStateBlocked`) are never touched again by the merger. `wake.go` restarts an exited agent (DONE, BLOCKED, error) when a reply sits unread in its inbox: the merger scan and the main TUI's agent pane both look for them, the claim is a state flip under `bgreg.Update` so one process starts, it spends no resume budget, and the new process takes the inbox itself on startup. `clear.go` cleans up finished agents.

- **`internal/worktree/`** — low-level ephemeral `git worktree` checkout helper so concurrent workers each mutate files without racing on one shared tree. Used by `agents`/`hive`/`zzz`; distinct from the higher-level lifecycle in `internal/agents`.

- **`internal/remote/`** — the `bee remote-control` web relay: `server.go` serves a small control UI, `handlers.go` streams turn events over SSE, `lan.go` resolves the LAN address, `qr.go` renders the connect URL as a terminal QR code. `--yes` only acknowledges that LAN clients can run tools; `--yolo` is the separate auto-approve switch. Turns run on a server-lifetime context, so a client that disconnects does not cancel the agent.

- **`internal/herdr/`** — reports bee's state to the Herdr terminal multiplexer hosting it, like Herdr's built-in agent integrations: `pane.report_agent` (`working` / `blocked` / `idle`, `agent=bee`, `source=herdr:bee`) over `$HERDR_SOCKET_PATH`, plus the session id/path and `resume_argv=[bee back <id>]` so Herdr can restore the pane after a restart; `pane.release_agent` on exit. Herdr has no screen recognizer for bee, so without it a bee pane is a plain shell. `Reporter` folds concurrent engines into one pane state (any block, else any running turn, else idle) and one sender goroutine delivers the latest state (coalescing; `idle` is held 600ms so back-to-back turns don't flash done). Hooks: `Engine.Run` (`herdr.Begin`; only the engine with `HostSession` reports its session, so hive/fan workers share state but not identity), `herdr.WrapApprover` / `WrapAsker` around the interactive approver and asker (below the decision cache, so cached grants don't flash blocked), `Ready`/`Close` in `cmd/bee/tui.go`, `Close` in `run.go`. No-op outside a Herdr pane, in a process with neither stdin nor stdout on a terminal (a `bee run` inside another agent's shell tool must not overwrite that agent's pane state, and detached `bg`/`agents` children stay quiet), on Windows, and with `BEE_HERDR=0`; `BEE_HERDR=1` skips the terminal check.
- **`internal/ask/`** — backs the `ask_user` tool: poses a multiple-choice question and blocks until the user picks. Mirrors the approval gate — TUI surfaces an interactive picker, headless runs auto-resolve so nothing hangs.

- **`internal/goal/`** — powers the `/goal` completion-condition loop: keep running turns until a fast model judges a user-specified condition met. Pure state + bookkeeping, no `llm` import.

- **`internal/bench/`** — the `bee bench` small-model benchmark: `task.go`/`checks.go` define scored tasks, `score.go`/`metrics.go` grade runs, `ledger.go` persists results, `holdout.go` keeps a held-out split, `report.go` renders the summary.

- **`internal/bgreg/`** — per-session status sidecar for background bees. The bg engine writes one JSON file per session at `<beeHome>/sessions/bg/<id>.status.json` (temp+rename for atomic replacement); the agent-view TUI reads it. `gc.go` evicts stale entries; `inbox.go` is the cross-agent message hand-off, and `inbox_cursor.go` keeps its read position on disk so a restarted agent neither replays read messages nor misses unread ones.

- **`internal/gate/`**: the verify gate unattended work must pass before it lands (taken from sw4rm). Commands come from the repo's `.bee/verify` (one per line, `#` comments, optional `$ `), else `[swarm] verify` (an emptied file falls back too); none means no gate. `Run` executes under the caller's sandbox scope (`Opts.Scope`), because verify runs code the author wrote and an unconfined gate would let a confined bee escape; it stops at the first red command, kills a timed-out command's whole process group, and holds the machine-wide heavy lock (`<beeHome>/locks/heavy`, via `internal/pidlock`) so parallel bees never stack test suites. Used by `bee zzz` and the `bee agents` merger.

- **`internal/sysload/`**: 1-minute load average per core (sysctl on darwin, `/proc/loadavg` on linux, unknown elsewhere). `Wait(ctx, ratio, onHold, release)` holds while the box is above `[swarm] max_load_ratio` (default 2.0, 0 disables) until `release` reports true; agents release after 10 minutes since they cannot see their siblings.

- **`internal/sentinel/`** — centralized loop-control markers an unattended agent uses to signal turn outcomes. Both `bee zzz` and `bee agents` speak the same regex protocol; the status enums they write to disk stay distinct (zzz tracks RUN lifecycle, bgreg tracks AGENT-turn state).

- **`internal/zzz/`** — the overnight-loop driver. `loop.go` runs turn → verify → commit → next-objective with sentinel detection. `verify.go` gates every commit on `internal/gate`: a red gate keeps the change uncommitted for the next iteration to fix (`repair`, one hop, the failing output lands in notes.md), and past `[swarm] max_hops` the change is rolled back; `DONE` is ignored while the tree is red; `--no-gate` skips it. `git.go` does the commit; `gc.go` evicts old artifacts; `iteration.go` is one turn-verify-commit pass, `git_branch.go` the branch/worktree helpers, and `uikit` the mailbox shared by the zzz and queen TUIs.

- **`internal/update/`** — probes GitHub for new commits on `main`, applies updates by re-running `install.sh` in a subprocess. The TUI background-checker only shows a non-blocking warning line; applying is manual via `bee update`. `Probe` is cheap + side-effect-free (safe on a timer) and treats an unknown local SHA as no update.

- **`internal/tui/`** — Bubbletea, inline mode: finalized messages are `tea.Println`'d into native scrollback, `View()` owns only the live region (streaming text, busy row, prompt frame, status footer). `app.go` is the root model; `app_update*.go` splits the update reducer by concern (stream, panes, pickers, session, gates); `app_pumps.go` runs the per-turn side calls (recap, mode classifier). `view.go` composes the frame: `view_live.go` is the streaming turn (reasoning, text, running calls, busy row), `view_bottom.go` is the input between two hairlines plus the picker strips, `statusline.go` is the footer (registry of items, shed in `statusDropOrder` when narrow). `stream_*.go` is the transcript: `stream_message.go` (a blank row between blocks; consecutive tool messages stack tight), `stream_blocks.go` (your turn = honey bar on a warm panel, `⬢` assistant marker with hanging indent, `✻` reasoning), `stream_toolcard.go` (`● Verb  args` call row colored by outcome, `⎿` result rows; reads collapse to a line count, bash previews 5 rows, edits and patches show one numbered diff: `stream_diff_rows.go` is the shared row model, `stream_diff_patch.go` parses unified diffs, and an edit's line numbers are read off the edit tool's own `# region` echo), `stream_spinner.go` (the busy row; optional pinned bee loader via `tui.loader` in config or `BEE_LOADER`, which wins; legacy style names alias to it), `md_style.go` + `md_table.go` + `syntax.go` (glamour and chroma styles; each markdown table renders at its natural width, not the full terminal), `glyphs.go` (every symbol in one place). The transcript lays out down to `minRenderWidth` (20 columns) and every row it prints must fit the terminal (`stream_narrow_test.go` and `view_narrow_test.go` assert it): a row wider than the terminal is soft-wrapped by it and tears the inline redraw. Streaming text renders settled paragraphs through markdown and keeps the paragraph being typed raw (`streamMarkdown`). Tool output is **ANSI-stripped** before display (raw escapes from subprocesses like `go test` would otherwise blit over chrome) and **tabs are expanded** on every path to the terminal (a tab skips cells without erasing them, so a redrawn row keeps stale characters). `palette.go`/`picker.go` is the fzf-style `Ctrl+P` palette (provider / model / skills / slash-commands in one); `hive.go`/`session_tree.go`/`agents/` are auxiliary panes (`Ctrl+H`/`Alt+T`/`Ctrl+A`; `Ctrl+T` cycles the reasoning effort instead); a full pane replaces the live region while open and hugs its rows (`boxModal`, `boxRows` for aligned columns), selection is always `selectMark`. Everything that goes to scrollback goes through `scrollback.go` (`m.scroll.print`), never a bare `tea.Println`: bubbletea runs each returned Cmd on its own goroutine, so Printlns from back-to-back updates arrive swapped; the queue drains in order. A run of runes read in one chunk is fed to `Update` a rune at a time (`key_runes.go`): bubbletea names it like a key, so the word `up` would otherwise recall history. `csi_input.go` decodes CSI-u keyboard input. Slash commands route through `internal/commands` via the `Side` adapter in `side.go`. Clipboard image paste (`imagepaste.go`) shells out to `pngpaste`/`osascript`, `wl-paste`/`xclip` or PowerShell, so the binary stays CGo-free. The @ picker indexes the tree once per open as an async Cmd and filters in memory. Loader, glow and agent ticks carry the frame or generation they were armed at, and the receiver drops a stale one so a duplicate chain dies.

## Conventions

- **Pure Go, no CGo.** Single static binary on darwin/linux/windows. New deps must be CGo-free.
- **≤300 lines per file.** Split if a file grows; see `wire/openai_stream.go` for an example split.
- **Internal types own the wire boundary.** Add a new provider by writing an adapter under `internal/llm/` that translates to/from `types.Message`/`ToolUse`/`ToolResult`. Do not propagate provider SDK types into other packages.
- **`Engine.Run` dispatches read-only tools concurrently, mutators serially.** A mutator/shell call is a barrier: in-flight reads drain before it runs, and nothing new starts until it returns (`dispatchTools` in `internal/loop/turn_tools.go`). A read-only tool that blocks delays only its own batch; a mutator that blocks stalls the whole turn — keep that in mind when adding one.
- **No provider name-drops in code comments.** Describe behavior, not vendor ("OpenAI-compatible chat completions wire" beats "OpenAI / DeepSeek / Groq"). Vendor names are fine in user-facing strings and config defaults.
- **Pre-set `lipgloss` dark background + glamour `WithStandardStyle("dark")`** before Bubbletea grabs stdin. See `cmd/bee/tui.go` for why (Ghostty/iTerm reply to OSC 11 queries with bytes that leak into the textinput in altscreen mode).
- **TUI styles live in `internal/tui/style.go`.** Palette is a layered neutral scale (Oyster → Squid → Smoke → Ash → Butter foregrounds; Pepper → BBQ → Charcoal → Iron backgrounds) with a single honey accent (`#FFB000`) and a few quiet semantic hues (diff green/red, link blue, inline-code teal). Borrowed from charmbracelet/charmtone but inlined to avoid the dep. Chrome stays dim; honey marks what is live or yours: the prompt chevron, your turns, the spinner, the selected row. `Model` holds `Styles` by pointer: `Model` is copied by value on every `Update`/`View` call, and the styles struct is large (see `BenchmarkView_*`).
- **Tests are first-class.** Every package has `_test.go` siblings; `go test ./...` must stay green. Use `BEE_TEST_PROVIDER=stub` or `scripted` for offline e2e — never hit a real API from a unit test.

## Adding things

- **A new tool**: create `internal/tools/<name>/`, implement `tools.Tool` (`Spec` + `Run`), export `New() tools.Tool` (and `NewWithFilter` if it mutates files — `buildToolsWithApprover` hands it the write-path regex). Wire it into `buildToolsWithApprover` in `cmd/bee/run_tools.go` so headless + TUI + fan + swarm + agents + write-confined runs all pick it up. If it should be read-only safe (available to scout and read-only worker turns), also list it in `internal/loop/role.go` (`readOnlyTools`, or `scoutExtraTools` for scout-only web tools).

- **A new slash command**: implement `commands.Command` and register it in `internal/commands/builtins.go`. If it needs Engine/TUI state, add the method to the `Side` interface and implement it in `internal/tui/side.go`.

- **A new provider**: add `internal/llm/<name>.go` returning the `Provider` interface plus a `wire/<name>.go` translator. Wire it into the `WireAPI` switch in `cmd/bee/run_provider.go`. If it's OpenAI-compatible, just add a `[providers.<name>]` block to `internal/config/defaults.go` — `openai_compat.go` handles it without code. For local models that ignore native tool calls, set `tool_format = "xml"` so `textmode` wraps the provider.

- **A bundled skill**: add a `.md` file under `internal/skills/bundled/` with the right frontmatter (`type`, `description`, etc.). It auto-installs on first run and is invokable as `bee <skill-name>`. The skill is also exposed as a model-callable tool unless the frontmatter opts out. For a runtime recipe give every step a `kind` plus `run` (shell), `tool`+`args` (tool) or `prompt`+optional `tools` (bee); see `check-tests.md`. Do not quote a placeholder inside `run` yourself, substitution already single-quotes it.

- **A new TUI pane**: define a sentinel `openXMsg` in `app.go`, bind a key in `keymap.go`, write the component in `internal/tui/<pane>.go` (or `internal/tui/<pane>/` if it grows). Use `lipglossWidth`/`truncateVisible` from `util.go` for ANSI-safe sizing. Route any slash command for it through `internal/commands` + `side.go`, not directly into the model.

## Environment variables

| Var | Purpose |
|---|---|
| `BEE_HOME` | Override `~/.bee` (hermetic tests). |
| `BEE_PROVIDER` | Override config `default_provider`. |
| `BEE_MODEL` | Override config `default_model`. |
| `BEE_CAVEMAN` | Override caveman level. |
| `BEE_HERDR` | `0` disables Herdr pane reporting; `1` forces it without a terminal on stdin/stdout. |
| `BEE_STREAM_STALL_SECONDS` | Override the streaming idle-stall window (default 600s). `<=0` disables the watchdog. |
| `BEE_TEST_PROVIDER` | `stub` for canned replies, `scripted` for fixture-driven runs. |
| `BEE_TEST_SCRIPT` | Path to scripted fixture when `BEE_TEST_PROVIDER=scripted`. |
| `OPENROUTER_API_KEY` / `ANTHROPIC_API_KEY` / `OPENAI_API_KEY` / `GEMINI_API_KEY` / ... | Provider keys; resolved from `EnvKey` on the active provider block. |
