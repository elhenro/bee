package tui

import (
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) onLoaderTick(msg loaderTickMsg) (tea.Model, tea.Cmd) {
	// a tick from a chain that lost the race to a newer one dies here, without
	// sampling (a second sample in the same instant reads as a stalled stream)
	if !msg.live(m) {
		return m, nil
	}
	// Only animate while a turn or async compact is in flight. Letting the
	// tick die when we leave streaming/compacting/judging keeps idle terminals quiet.
	if m.state != StateStreaming && !m.compacting && !m.goalJudging {
		return m, nil
	}
	// inactivity watchdog: a streaming turn that has shown activity and then
	// gone silent (no stream/think/tool/warn delta) for watchdogStall is
	// treated as stalled — cancel it and wait for the cancelled turn to land
	// before resubmitting (so two eng.Run calls never overlap). Held off until
	// the turn's first sign of life (turnSawActivity): a queued or prefilling
	// request on a busy local model is silent for a while, and resubmitting it
	// only deepens the server queue — a turn that never produces anything is
	// caught by the provider-level stall guard instead. Suppressed while the
	// user is mid-steer (typing) and once a stall-resume is already pending.
	// A running tool is silent by design (long build, batch job) and bounded by
	// its own timeout: cancelling it here kills the work and the resumed model
	// just re-runs the same call.
	if m.state == StateStreaming && m.watchdogEnabled && !m.watchdogDisabled &&
		!m.stallResumePending && len(m.pendingTools) == 0 && m.turnSawActivity &&
		time.Since(m.lastActivityAt) >= m.watchdogStall && strings.TrimSpace(m.input.Value()) == "" {
		// continue from partial output when the turn produced any, else
		// re-send the original instruction.
		text := resumeContinueText
		if m.turnOutChars == 0 {
			text = lastUserText(m.messages)
		}
		// cancel the hang even at the resume cap — retrigger parks it in
		// StateError ("gave up") rather than leaving the turn wedged.
		if strings.TrimSpace(text) != "" {
			if m.cancelRun != nil {
				m.cancelRun()
				m.cancelRun = nil
			}
			m.stallResumePending = true
			m.stallResumeText = text
			m.stallResumeReason = "stalled"
			m = m.withWarn("bee stalled — auto-resuming…")
			return m, tea.Batch(warningFadeCmd(), m.loaderTick())
		}
	}
	m.loaderFrame++
	// sample output throughput once per tick. Clamp to 0 so a partial reset
	// on a tool boundary never yields a negative rate.
	d := max(m.turnOutChars-m.loaderSampleChars, 0)
	m.loaderSampleChars = m.turnOutChars
	// sliding 10s window for the tok/s readout. Push a sample only when
	// this tick actually produced chars, then drop anything older than 10s.
	// Idle gaps contribute no samples, so the window reflects only the last
	// 10s of active generation — no spikes, no slow EMA bleed.
	now := time.Now()
	if d > 0 {
		m.loaderRateSamples = append(m.loaderRateSamples, rateSample{at: now, chars: d})
	}
	cutoff := now.Add(-10 * time.Second)
	m.loaderRateSamples = slices.DeleteFunc(m.loaderRateSamples, func(s rateSample) bool { return !s.at.After(cutoff) })
	var winChars int
	for _, s := range m.loaderRateSamples {
		winChars += s.chars
	}
	m.loaderRateTokS = float64(winChars) / 10.0 / charsPerToken
	return m, m.loaderTick()
}

// onGlowTick advances the rainbow input animation. Self-rearms only while the
// queen role is active so switching it off lets the tick die and leaves
// idle terminals quiet.
func (m Model) onGlowTick(msg glowTickMsg) (tea.Model, tea.Cmd) {
	if m.role != "queen" || (msg.keyed && msg.frame != m.glowFrame) {
		return m, nil
	}
	m.glowFrame++
	return m, m.glowTick()
}

func (m Model) onCostTick(_ costTickMsg) (tea.Model, tea.Cmd) {
	if m.costFlashFrame >= m.costFlashUntil {
		m.costFlashUntil = 0
		return m, nil
	}
	m.costFlashFrame++
	return m, costTickCmd()
}
