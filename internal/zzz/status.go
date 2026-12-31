package zzz

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Status drives the single-line live status display + final summary. No
// TUI — just carriage-return overwrites to stderr so piping stdout still
// works (the engine's text deltas already go to stdout).
type Status struct {
	mu        sync.Mutex
	out       io.Writer
	startedAt time.Time
	iter      int
	maxIter   int
	phase     string
	tokens    TokenStat
	commits   int
}

// NewStatus returns a status renderer writing to w. Pass os.Stderr in
// normal CLI use, io.Discard in tests.
func NewStatus(w io.Writer) *Status {
	return &Status{out: w, startedAt: time.Now()}
}

func (s *Status) SetIter(n, max int) {
	s.mu.Lock()
	s.iter = n
	s.maxIter = max
	s.mu.Unlock()
	s.render()
}

func (s *Status) SetPhase(p string) {
	s.mu.Lock()
	s.phase = p
	s.mu.Unlock()
	s.render()
}

func (s *Status) SetTokens(t TokenStat) {
	s.mu.Lock()
	s.tokens = t
	s.mu.Unlock()
	s.render()
}

func (s *Status) IncCommits() {
	s.mu.Lock()
	s.commits++
	s.mu.Unlock()
	s.render()
}

// Println prints msg on its own line, leaving the status line intact below.
func (s *Status) Println(msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = fmt.Fprintf(s.out, "\r\033[K%s\n", msg)
	s.renderLocked()
}

func (s *Status) render() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.renderLocked()
}

func (s *Status) renderLocked() {
	elapsed := time.Since(s.startedAt).Truncate(time.Second)
	_, _ = fmt.Fprintf(s.out, "\r\033[K[zzz] iter=%d/%d phase=%s commits=%d tok=%d/%d  $%.4f  t+%s",
		s.iter, s.maxIter, s.phase, s.commits, s.tokens.Input, s.tokens.Output, s.tokens.USD, elapsed)
}

// RenderSummary prints the multi-line exit summary. Called once at end.
func (s *Status) RenderSummary(r *Run) {
	_, _ = fmt.Fprintln(s.out)
	dur := r.EndedAt.Sub(r.StartedAt).Truncate(time.Second)
	w := s.out
	if w == nil {
		w = os.Stderr
	}
	_, _ = fmt.Fprintln(w, "")
	_, _ = fmt.Fprintln(w, "═══════════════ zzz summary ═══════════════")
	_, _ = fmt.Fprintf(w, "  id        : %s\n", r.ID)
	_, _ = fmt.Fprintf(w, "  branch    : %s\n", r.Branch)
	_, _ = fmt.Fprintf(w, "  mode      : %s\n", r.Mode)
	_, _ = fmt.Fprintf(w, "  status    : %s\n", r.Status)
	_, _ = fmt.Fprintf(w, "  cause     : %s\n", r.StopCause)
	_, _ = fmt.Fprintf(w, "  iters     : %d\n", r.IterCount)
	_, _ = fmt.Fprintf(w, "  commits   : %d\n", len(r.Commits))
	_, _ = fmt.Fprintf(w, "  tokens    : %d in / %d out  ($%.4f)\n", r.Tokens.Input, r.Tokens.Output, r.Tokens.USD)
	_, _ = fmt.Fprintf(w, "  duration  : %s\n", dur)
	_, _ = fmt.Fprintf(w, "  inspect   : ~/.bee/zzz/runs/%s/\n", r.ID)
	_, _ = fmt.Fprintln(w, "═══════════════════════════════════════════")
}
