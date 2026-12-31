package tui

import "testing"

// every legacy style name still parses, mapping to the pinned bee loader.
func TestParseLoaderStyle_LegacyAliasesMapToBee(t *testing.T) {
	for _, in := range []string{
		"strip", "tokens", "phased", "braille", "random", "pulse", "swarm",
		"wave", "comet", "hex", "ripple", "rain", "orbit", "breath", "stars",
		"forage", "figure8", "vortex", "gust", "wagglerun", "bee", "comb",
	} {
		if got := ParseLoaderStyle(in); got != LoaderStyleBee {
			t.Errorf("ParseLoaderStyle(%q) = %v, want LoaderStyleBee", in, got)
		}
	}
}
