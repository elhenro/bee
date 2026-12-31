//go:build !browser

package browser

import (
	"fmt"

	"github.com/elhenro/bee/internal/tools"
)

// Options mirrors the chromedp-backed implementation's options so callers
// compile without the browser build tag.
type Options struct {
	ChromePath     string
	Headless       bool
	VisionModel    string
	VisionEndpoint string
	Confined       bool
}

// DetectChrome reports that browser tools were not compiled in this build.
func DetectChrome(string) (string, error) {
	return "", fmt.Errorf("browser tools were not built; run with -tags browser")
}

// New returns no tools in a default build.
func New(Options) []tools.Tool {
	return nil
}
