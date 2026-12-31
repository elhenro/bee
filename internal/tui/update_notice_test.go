package tui

import (
	"strings"
	"testing"

	"github.com/elhenro/bee/internal/update"
)

func TestOnUpdateAvailableWarnsWithoutModal(t *testing.T) {
	m := newTestModel(t)
	nm, cmd := m.onUpdateAvailable(updateAvailableMsg{Info: update.Info{
		CurrentSHA: "6921bd9", LatestSHA: "17b2542abcdef", ShortSHA: "17b2542", Ahead: 3,
	}})
	got := nm.(Model)
	if cmd == nil {
		t.Fatal("expected a fade command for the update warning")
	}
	if !strings.Contains(got.warning, "update available") || !strings.Contains(got.warning, "bee update") {
		t.Fatalf("warning = %q, want update hint pointing at `bee update`", got.warning)
	}
	if strings.Contains(got.warning, "behind") && !strings.Contains(got.warning, "3 commits behind") {
		t.Fatalf("warning = %q", got.warning)
	}
	if !got.updateSeenSession {
		t.Fatal("must mark the notice seen for this session")
	}

	// second probe in the same session must stay quiet
	nm2, cmd2 := got.onUpdateAvailable(updateAvailableMsg{Info: update.Info{Ahead: 1}})
	if cmd2 != nil {
		t.Fatal("second probe must not re-warn")
	}
	if nm2.(Model).warning != got.warning {
		t.Fatal("second probe must not overwrite the warning")
	}
}
