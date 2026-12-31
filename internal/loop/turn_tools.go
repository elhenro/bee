package loop

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/elhenro/bee/internal/jsonmode"
	"github.com/elhenro/bee/internal/safety"
	"github.com/elhenro/bee/internal/tools"
	"github.com/elhenro/bee/internal/tools/escalate"
	"github.com/elhenro/bee/internal/types"
)

// hardResultCapTokens is the universal context-safety floor for a single tool
// result (chars/4 heuristic; ~100k chars). Far above any per-tool
// cap so it only catches results that bypassed runOne's truncation.
const hardResultCapTokens = 25_000

// safeParallelTools lists read-only tools that can run concurrently within
// one turn. Mutators (shell, apply_patch, edit_diff, hashline_edit, write)
// stay serial to preserve happens-before and avoid sandbox contention.
var safeParallelTools = map[string]bool{
	"read":             true,
	"search":           true,
	"glob":             true,
	"ls":               true,
	"knowledge_search": true,
}

// dispatchTools runs read-only tools concurrently and mutators serially.
// Order in the returned slice matches the input order so UseIDs line up
// with the original ToolUse blocks. A serial tool acts as a barrier:
// all in-flight parallel tools complete before it runs, and nothing starts
// after it until it finishes. ctx cancellation short-circuits, but the
// returned slice is always complete: tools that never started get a
// synthetic canceled result, finished ones keep theirs, so the caller can
// persist a tool message that answers every tool_use.
func (e *Engine) dispatchTools(ctx context.Context, uses []types.ToolUse) ([]types.ToolResult, error) {
	defer e.earlyDrain()
	results := make([]types.ToolResult, len(uses))
	started := make([]bool, len(uses))
	var wg sync.WaitGroup
	flush := func() { wg.Wait() }
	canceled := func() ([]types.ToolResult, error) {
		flush()
		for i, u := range uses {
			if !started[i] {
				results[i] = types.ToolResult{UseID: u.ID, Content: "canceled before this tool ran", IsError: true}
			}
		}
		return results, ctx.Err()
	}
	for i, u := range uses {
		if ctx.Err() != nil {
			return canceled()
		}
		if safeParallelTools[u.Name] {
			started[i] = true
			wg.Add(1)
			if c := e.earlyTake(i, u); c != nil {
				// already running (or done) since the stream delivered it
				go func(idx int, c *earlyCall) {
					defer wg.Done()
					<-c.done
					results[idx] = c.res
				}(i, c)
				continue
			}
			go func(idx int, use types.ToolUse) {
				defer wg.Done()
				results[idx] = e.runOneTrapped(ctx, use)
			}(i, u)
			continue
		}
		// mutator / shell — drain pending parallel work first, run serially
		flush()
		if ctx.Err() != nil {
			return canceled()
		}
		started[i] = true
		results[i] = e.runOneTrapped(ctx, u)
	}
	flush()
	e.observeWaggle(uses, results)
	e.replayFollow(ctx, uses, results)
	// universal context-safety floor: independent of the per-tool caps applied
	// in runOne, no single result (a Go-level error body, replay-appended route
	// output, or a tool whose name carries no per-tool limit) may balloon the
	// transcript and evict turn history on a tiny-context model. head-tail so
	// an error block at the tail survives. ~100k chars, well above any
	// per-tool cap so it only bites the paths that bypassed runOne's truncation.
	for i := range results {
		if capped, did := tools.TruncateHeadTailWithLimit("", results[i].Content, hardResultCapTokens, -1); did {
			results[i].Content = capped
		}
	}
	for _, r := range results {
		if e.JSONEmitter != nil {
			e.JSONEmitter.Emit(jsonmode.Event{
				Type:    "tool_result",
				UseID:   r.UseID,
				Content: r.Content,
				Error:   r.IsError,
			})
		}
	}
	return results, nil
}

// runOneTrapped wraps runOne so ctx cancel propagates while ordinary tool
// errors are folded into a ToolResult the model can react to. Used by the
// parallel dispatcher where caller can't directly return an err. The escalate
// tool is special: its typed *escalate.Error stashes a Run-level signal on
// the Engine so dispatchTools can surface ErrEscalate to the main loop after
// all in-flight results land.
func (e *Engine) runOneTrapped(ctx context.Context, u types.ToolUse) types.ToolResult {
	res, err := e.runOne(ctx, u)
	if err != nil {
		if esc, ok := errors.AsType[*escalate.Error](err); ok {
			// stash so dispatchTools can return ErrEscalate post-flush; also
			// surface a synthetic tool_result so the transcript records why.
			e.run.escalateErr = esc
			// `[escalate]` tag already labels the block; esc.Error() self-
			// prefixes "escalate:" too, so build the body bare to avoid the
			// doubled word in transcript + display.
			msg := "[escalate] " + esc.Reason
			if esc.NextAction != "" {
				msg += " — next: " + esc.NextAction
			}
			return types.ToolResult{
				UseID:   u.ID,
				Content: msg,
				IsError: true,
			}
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return types.ToolResult{UseID: u.ID, Content: err.Error(), IsError: true}
		}
		return types.ToolResult{
			UseID:   u.ID,
			Content: formatToolError(u.Name, err),
			IsError: true,
		}
	}
	return res
}

// sanitizeToolInput drops underscore-prefixed keys from model-supplied tool
// input. Those keys are internal channels set only by trusted wrappers
// (_orig_command from the sandbox wrap) or the arg parser (_parse_error); a
// model must never set one, or it could desync the shell safety classifier
// (display vs executed command). Returns a fresh map.
func sanitizeToolInput(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if strings.HasPrefix(k, "_") {
			continue
		}
		out[k] = v
	}
	return out
}

func (e *Engine) runOne(ctx context.Context, u types.ToolUse) (types.ToolResult, error) {
	if e.Tools == nil {
		return types.ToolResult{UseID: u.ID, Content: "no tools registered", IsError: true}, nil
	}
	// short-circuit on upstream parse failure so the model sees a clean
	// diagnostic (with the raw args) instead of the tool running on `{}` and
	// returning a generic "missing field" error.
	if pe, ok := u.Input["_parse_error"].(string); ok && pe != "" {
		raw, _ := u.Input["_raw_args"].(string)
		msg := fmt.Sprintf("tool args failed to parse: %s\nemit args as a single JSON object, no extra markup or trailing tokens.", pe)
		if raw != "" {
			msg += fmt.Sprintf("\nraw=%q", clipRunes(raw, 240, "…"))
		}
		return types.ToolResult{UseID: u.ID, Content: msg, IsError: true}, nil
	}
	// gate against the surface advertised this turn. a tool stripped by the
	// role/posture filter (e.g. write on a read-only scout turn) must be
	// rejected even if a local model calls it unprompted — otherwise read-only
	// is advisory, not enforced. nil set = no gate (legacy/test engines that
	// bypass Run and call runOne directly).
	if e.run != nil && e.run.allowedTools != nil && !e.run.allowedTools[u.Name] {
		if len(e.run.allowedTools) == 0 {
			return types.ToolResult{UseID: u.ID, Content: "tool use is disabled for this turn; answer the latest user message directly without tools", IsError: true}, nil
		}
		return types.ToolResult{UseID: u.ID, Content: unknownToolMsg(u.Name, e.allowedNames()), IsError: true}, nil
	}
	t, ok := e.Tools.Get(u.Name)
	if !ok {
		return types.ToolResult{UseID: u.ID, Content: unknownToolMsg(u.Name, e.allowedNames()), IsError: true}, nil
	}
	// schema validation BEFORE Run: catches `{"cmd":"x"}` vs `{"command":"x"}`
	// with a corrected example envelope, instead of the tool's own "missing
	// field" generic. Tiny local models lock onto literal example shapes.
	// the call label is for the card, not the tool: drop it before validating
	// and running so a tool never sees an arg it did not declare.
	args := u.Args()
	if err := tools.ValidateInput(t.Spec(), args); err != nil {
		//nolint:nilerr // validation errors are surfaced to the model as a tool result
		return types.ToolResult{UseID: u.ID, Content: err.Error(), IsError: true}, nil
	}
	// strip model-supplied internal-channel keys (underscore-prefixed) before
	// dispatch. these are reserved for trusted wrappers (e.g. _orig_command set
	// by wrapShellInput); a model that sets one itself could spoof the shell
	// safety classifier into vetting a decoy while a different command runs.
	// the parse-error channels (_parse_error/_raw_args) are consumed above.
	input := sanitizeToolInput(args)
	if u.Name == "bash" {
		input = wrapShellInput(input, e.Cfg.Sandbox, e.Cwd)
	}
	out, err := t.Run(e.withToolTail(ctx, u.ID), input)
	if err != nil {
		return types.ToolResult{}, err
	}
	content, truncated := e.shapeOutput(u.Name, out.Content)
	if truncated && e.JSONEmitter != nil {
		e.JSONEmitter.Emit(jsonmode.Event{Type: "tool_truncated", Name: u.Name, UseID: u.ID})
	}
	return types.ToolResult{UseID: u.ID, Content: content, IsError: out.IsError, Images: out.Images}, nil
}

// shapeOutput is what every tool output goes through before it reaches the
// model: scrub obvious secrets, then cap the size. redaction runs on confined
// scopes only: under danger-full-access the operator opted out of restriction
// layers, and redaction silently corrupts legitimate credential reads.
func (e *Engine) shapeOutput(tool, content string) (string, bool) {
	if e.Cfg.Sandbox.Confined() {
		content = safety.Redact(content)
	}
	return tools.TruncateWithLimit(tool, content, e.Cfg.ToolOutputTokens)
}

// allowedNames returns the tool names advertised this turn, sorted, for the
// unknown-tool diagnostic. Falls back to the full registry when no per-turn
// surface was recorded (legacy/test engines that never ran filterToolSpecs).
func (e *Engine) allowedNames() []string {
	if len(e.run.allowedTools) == 0 {
		if e.Tools != nil {
			return e.Tools.Names()
		}
		return nil
	}
	names := make([]string, 0, len(e.run.allowedTools))
	for n := range e.run.allowedTools {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// unknownToolMsg builds a diagnostic the model can act on. It surfaces a
// likely-cause hint when the bad name looks like markup leakage (the
// deepseek-v4 "DSML" failure mode) so the model knows to re-emit a plain
// identifier, plus the actual available tool names.
func unknownToolMsg(bad string, available []string) string {
	hint := ""
	if looksLikeMarkupLeak(bad) {
		hint = "\nname contains chat-template markup — emit the tool name as a plain identifier in function.name, with all args inside function.arguments JSON."
	}
	list := strings.Join(available, ", ")
	return fmt.Sprintf("unknown tool %q.%s\navailable: %s", bad, hint, list)
}

// looksLikeMarkupLeak flags tool names that smuggle in chat-template tokens
// or arg syntax. used only for picking the hint above.
func looksLikeMarkupLeak(s string) bool {
	return strings.ContainsAny(s, "<>\"'\n ｜")
}
