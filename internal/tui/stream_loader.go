package tui

import (
	"os"
	"slices"
	"strings"
)

// LoaderStats carries the live turn figures the busy row renders.
type LoaderStats struct {
	InTokens  int
	OutTokens int
	// RateTokS is the windowed generation throughput in tok/s.
	RateTokS float64
	// Seed picks the per-turn flavor word.
	Seed int64
	// figure visibility toggles (/settings).
	ShowIn   bool
	ShowOut  bool
	ShowRate bool
}

// charsPerToken is the rough chars-per-token divisor for live estimates.
const charsPerToken = 4.0

// LoaderStyle selects how a running turn signals work. Default is the busy
// row: one spinner line with elapsed time, token figures and the interrupt
// hint (see RenderSpinner). LoaderStyleBee pins the single-bee animation
// (tui.loader / BEE_LOADER) in place of the busy row.
type LoaderStyle int

const (
	LoaderStyleDefault LoaderStyle = iota // busy-row spinner
	LoaderStyleBee                        // pinned bee animation
)

// legacyLoaderNames are retired loader styles kept as aliases to the pinned
// bee loader so existing configs keep working.
var legacyLoaderNames = strings.Fields("strip stream tokens phased braille random rand ? " +
	"pulse bee bees bee-flap swarm comb wave comet trail hex hexagon ripple rings " +
	"rain drip honey drip2 droplet honey-drop orbit dance waggle breath breathe " +
	"stars starfield cosmic forage hive foraging figure8 fig8 lemniscate " +
	"vortex spin tornado gust wind breeze scatter alarm disperse flock cluster boids " +
	"dna helix double-helix matrix cascade rain2 heartbeat ekg pulse-line " +
	"lightning bolt strike snake serpent chase fireworks burst explosion " +
	"drunk tipsy fermented jar trapped stuck conga line party queen royal procession " +
	"marathon race finish wagglerun run directed")

// ParseLoaderStyle maps BEE_LOADER / tui.loader values to a style. Unset,
// "default", "spinner" or "auto" is the busy-row spinner; retired style names
// map to the pinned bee loader; unknown names fall back to the spinner.
func ParseLoaderStyle(s string) LoaderStyle {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "", "default", "spinner", "auto":
		return LoaderStyleDefault
	}
	if slices.Contains(legacyLoaderNames, s) {
		return LoaderStyleBee
	}
	return LoaderStyleDefault
}

// SetLoader applies the configured loader name (tui.loader); BEE_LOADER, when
// set, wins so a one-off launch can still try another style.
func (r *StreamRenderer) SetLoader(name string) {
	if env := os.Getenv("BEE_LOADER"); env != "" {
		name = env
	}
	r.loaderStyle = ParseLoaderStyle(name)
}

// loaderCells returns the canvas width in braille cells. The loader sits
// after a leading glyph + space (and a 1-col outer gutter in clean mode),
// so we deduct those before clamping. Tiny terminals fall back to the
// minimum cell count.
func (r *StreamRenderer) loaderCells() int {
	prefix := 4 // glyph + 2 spaces + right margin
	if !r.compact {
		prefix++ // outer gutter
	}
	return max(r.width-prefix, brailleLoaderMinCells)
}

// renderLoader draws the pinned bee animation.
func (r *StreamRenderer) renderLoader(frame int) string {
	nf := max(frame, -frame)
	return r.styles.RoleBee.Render(renderBraillePulse(nf, r.loaderCells()))
}

// isDefaultLoader reports whether the active style is the busy-row spinner
// (vs the pinned bee animation).
func (r *StreamRenderer) isDefaultLoader() bool {
	return r.loaderStyle == LoaderStyleDefault
}

// RenderCompacting draws the /compact loader for the pinned style.
func (r *StreamRenderer) RenderCompacting(frame int) string {
	nf := max(frame, -frame)
	art := renderBraillePulse(nf, r.loaderCells())
	body := r.styles.RoleBee.Render("⬢") + " " + r.styles.RoleBee.Render(art)
	if r.compact {
		return body
	}
	return outerGutter + body
}
