package tui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/elhenro/bee/internal/update"
)

// Commit is the build-time short sha of the running binary. cmd/bee sets it
// at process start; "" or "dev" disables the upstream probe (developer
// builds shouldn't auto-prompt against main).
var Commit = ""

// updateCheckConfig is what the goroutine needs to do its job. Constructed
// from cfg.UpdateCheck / cfg.UpdateRepo / cfg.UpdateBranch in app_run.
type updateCheckConfig struct {
	repo     string
	branch   string
	interval time.Duration
	disabled bool
}

// updateAvailableMsg surfaces a probed update into the bubbletea loop. The
// TUI only warns; applying is the user's job via `bee update`.
type updateAvailableMsg struct{ Info update.Info }

// startUpdateChecker spawns a hourly probe goroutine. Exits on ctx.Done.
// First probe happens after a short warmup so it doesn't compete with intro
// frames + the live model-catalogue pre-warm.
func startUpdateChecker(ctx context.Context, p *tea.Program, cfg updateCheckConfig) {
	if Commit == "" || Commit == "dev" {
		return
	}
	if cfg.disabled {
		return
	}
	if cfg.interval <= 0 {
		cfg.interval = time.Hour
	}
	go func() {
		// initial warmup — give the TUI room to settle before the first probe.
		select {
		case <-time.After(15 * time.Second):
		case <-ctx.Done():
			return
		}
		t := time.NewTicker(cfg.interval)
		defer t.Stop()
		probeOnce(ctx, p, cfg)
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				probeOnce(ctx, p, cfg)
			}
		}
	}()
}

func probeOnce(ctx context.Context, p *tea.Program, cfg updateCheckConfig) {
	if cfg.disabled {
		return
	}
	pctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	info, err := update.Probe(pctx, cfg.repo, cfg.branch, Commit)
	if err != nil || !info.Available() {
		return
	}
	p.Send(updateAvailableMsg{Info: info})
}
