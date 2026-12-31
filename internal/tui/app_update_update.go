package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/elhenro/bee/internal/update"
)

// updateNoticeTTL keeps the one-line update hint on screen long enough to be
// noticed after the background probe fires, without holding any input focus.
const updateNoticeTTL = 15 * time.Second

// onUpdateAvailable surfaces a non-blocking warning line; it never steals
// keys or interrupts the session. Applying stays manual (`bee update`).
// Shown at most once per session.
func (m Model) onUpdateAvailable(msg updateAvailableMsg) (tea.Model, tea.Cmd) {
	if m.updateSeenSession {
		return m, nil
	}
	m.updateSeenSession = true
	m.warning = updateNotice(msg.Info)
	m.warningExpires = time.Now().Add(updateNoticeTTL)
	return m, warningFadeAfter(updateNoticeTTL)
}

// updateNotice renders the one-line hint shown in the warning strip.
func updateNotice(info update.Info) string {
	cur := shortSHA(info.CurrentSHA)
	latest := info.ShortSHA
	if latest == "" {
		latest = shortSHA(info.LatestSHA)
	}
	parts := []string{"update available"}
	if cur != "" || latest != "" {
		parts = append(parts, strings.TrimSpace(cur+" → "+latest))
	}
	if info.Ahead > 0 {
		parts = append(parts, fmt.Sprintf("(%d %s behind)", info.Ahead, pluralWord(info.Ahead, "commit")))
	}
	return strings.Join(parts, " ") + " — run `bee update`"
}

func pluralWord(n int, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

// withWarn stamps a transient notice that fades after warningTTL. Returns a
// copy so callers using value-receiver handlers can chain in `return`.
func (m Model) withWarn(text string) Model {
	m.warning = text
	m.warningExpires = time.Now().Add(warningTTL)
	return m
}

func shortSHA(s string) string { return s[:min(len(s), 7)] }
