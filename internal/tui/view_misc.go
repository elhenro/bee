package tui

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/elhenro/bee/internal/cost"

	"github.com/charmbracelet/lipgloss"
)

// osUserHome is a tiny indirection so tests can override $HOME for cwd
// prettifying without touching the global env.
var osUserHome = func() (string, error) { return os.UserHomeDir() }

// prettyCwd shortens $HOME to ~ for a tidier status line.
func prettyCwd(p string) string {
	// match whole path elements: /Users/henry must not claim /Users/henryx
	if home, err := osUserHome(); err == nil && home != "" {
		if rest, ok := strings.CutPrefix(p, home); ok && (rest == "" || rest[0] == '/') {
			return "~" + rest
		}
	}
	return p
}

// middle-truncate keeping the root and last two parts: ~/…/projects/bee
func shortCwd(p string, limit int) string {
	if limit <= 0 || lipgloss.Width(p) <= limit {
		return p
	}
	head, rest := "", strings.Split(p, "/")
	if rest[0] == "" && len(rest) > 1 { // absolute: keep the root component
		head, rest = "/"+rest[1], rest[2:]
	} else {
		head, rest = rest[0], rest[1:]
	}
	if len(rest) <= 2 {
		return p
	}
	return head + "/…/" + strings.Join(rest[len(rest)-2:], "/")
}

// renderIntro draws the static startup banner until it is anchored in
// scrollback on the first flush. Empty before width is known or when the
// banner is disabled.
func (m Model) renderIntro() string {
	if m.showBanner && !m.bannerDone && m.width > 0 {
		return buildIntroBannerLine(m.width, true)
	}
	return ""
}

// buildIntroBannerLine renders the centered "⬢ bee v<x>" label. "bee" is
// bold honey when bold==true (the settled/flash state), slim honey when
// false (the off-phase of the pulse). The version stays faint. Every glyph
// is one cell wide, so centering is plain arithmetic.
func buildIntroBannerLine(width int, bold bool) string {
	beeStyle := lipgloss.NewStyle().Foreground(accentHoney)
	if bold {
		beeStyle = beeStyle.Bold(true)
	}
	dim := lipgloss.NewStyle().Foreground(fgOyster)
	label := beeStyle.Render(glyphBee+" bee") + " " + dim.Render("v"+Version)
	if suf := lifetimeTokensTrailer(); suf != "" {
		label += dim.Render(suf)
	}
	if w := lipgloss.Width(label); width > w {
		label = strings.Repeat(" ", (width-w)/2) + label
	}
	return label
}

// maxWarningRows caps a wrapped notice so a verbose one can't eat the live
// region; the last row is ellipsized when text is cut.
const maxWarningRows = 3

// renderWarning returns a tiny dim notice for transient engine events (stream
// retry, watchdog stall), wrapped under a hanging indent so every row fits the
// terminal. Empty when no warning is active.
func (m Model) renderWarning() string {
	if m.warning == "" {
		return ""
	}
	bee := lipgloss.NewStyle().Foreground(accentHoney).Render("◌")
	style := lipgloss.NewStyle().Foreground(semWarning).Italic(true)
	rows := strings.Split(wrapText(m.warning, max(m.width-2, minTextWidth)), "\n")
	if len(rows) > maxWarningRows {
		rows = rows[:maxWarningRows]
		rows[maxWarningRows-1] = truncateVisible(rows[maxWarningRows-1]+" …", lipgloss.Width(rows[maxWarningRows-1]))
	}
	for i, r := range rows {
		prefix := "  "
		if i == 0 {
			prefix = bee + " "
		}
		rows[i] = prefix + style.Render(r)
	}
	return strings.Join(rows, "\n")
}

type gitBranchEntry struct {
	branch string
	at     time.Time
}

var (
	gitBranchMu    sync.Mutex
	gitBranchCache = map[string]gitBranchEntry{}
)

// gitBranchTTL bounds how stale the cached branch label may get. renderTopBar
// runs at the stream frame rate (~120Hz); re-statting .git/HEAD every frame is
// pure syscall overhead for a label that almost never changes mid-turn.
const gitBranchTTL = 5 * time.Second

// gitBranch returns the current branch for cwd, refreshing at most once per
// gitBranchTTL. See gitBranchUncached for the actual repo walk.
func gitBranch(cwd string) string {
	now := time.Now()
	gitBranchMu.Lock()
	e, ok := gitBranchCache[cwd]
	gitBranchMu.Unlock()
	if ok && now.Sub(e.at) < gitBranchTTL {
		return e.branch
	}
	br := gitBranchUncached(cwd)
	gitBranchMu.Lock()
	gitBranchCache[cwd] = gitBranchEntry{branch: br, at: now}
	gitBranchMu.Unlock()
	return br
}

// gitBranchUncached returns the current branch name when cwd lives inside a git
// repo. Walks up looking for .git (handles worktree pointer files too) and
// reads HEAD. Returns the branch name from "ref: refs/heads/<name>", or a
// 7-char short sha when HEAD is detached. Empty string when cwd is not in a repo.
func gitBranchUncached(cwd string) string {
	if cwd == "" {
		return ""
	}
	dir := cwd
	for range 32 {
		gitPath := filepath.Join(dir, ".git")
		st, err := os.Stat(gitPath)
		if err == nil {
			gitDir := gitPath
			if !st.IsDir() {
				// worktree pointer: ".git" file with "gitdir: <path>"
				b, err := os.ReadFile(gitPath) //nolint:gosec // reads .git metadata within the workspace
				if err != nil {
					return ""
				}
				gd, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
				if !ok {
					return ""
				}
				gitDir = gd
				if !filepath.IsAbs(gd) {
					gitDir = filepath.Join(dir, gd)
				}
			}
			head, err := os.ReadFile(filepath.Join(gitDir, "HEAD")) //nolint:gosec // reads .git metadata within the workspace
			if err != nil {
				return ""
			}
			s := strings.TrimSpace(string(head))
			if rest, ok := strings.CutPrefix(s, "ref: refs/heads/"); ok {
				return rest
			}
			return s[:min(len(s), 7)]
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

// lifetimeTokensTrailer is the "  1.2M tok" trailer on the intro banner line.
// Empty until the counter file accumulates a non-zero total so fresh installs
// stay uncluttered.
func lifetimeTokensTrailer() string {
	in, out := cost.LifetimeTotals()
	total := in + out
	if total <= 0 {
		return ""
	}
	return "  " + cost.FormatLifetimeTokens(total) + " tok"
}
