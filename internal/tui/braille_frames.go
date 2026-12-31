package tui

// Braille-rendered pinned loader: one bee silhouette that beats its wings.

// brailleLoaderMinCells / Max keep the canvas inside sane bounds even on
// tiny or huge terminals.
const (
	brailleLoaderMinCells = 8
	brailleLoaderMaxCells = 240
)

// clampCells clips a requested cell-width to [Min, Max].
func clampCells(cells int) int {
	if cells < brailleLoaderMinCells {
		return brailleLoaderMinCells
	}
	if cells > brailleLoaderMaxCells {
		return brailleLoaderMaxCells
	}
	return cells
}

// newLoaderCanvas clamps cells and returns a one-row canvas with its pixel
// width.
func newLoaderCanvas(cells int) (*DrawilleCanvas, int) {
	w := clampCells(cells) * braillePxW
	return NewDrawilleCanvas(w, braillePxH), w
}

var brailleBeeIdle = []byte{
	0, 1, 1, 0,
	1, 1, 1, 1,
	1, 1, 1, 1,
	0, 1, 1, 0,
}

var brailleBeeFlap = []byte{
	1, 0, 0, 1,
	1, 1, 1, 1,
	1, 1, 1, 1,
	1, 0, 0, 1,
}

// renderBraillePulse — a stylized bee silhouette (4×4 px) that beats its
// wings on a 6-frame cadence. Centered horizontally, gentle.
func renderBraillePulse(frame, cells int) string {
	c, w := newLoaderCanvas(cells)
	sprite := brailleBeeIdle
	if (frame/6)%2 == 0 {
		sprite = brailleBeeFlap
	}
	c.DrawSprite(sprite, 4, 4, w/2-2, 0)
	return c.ToBraille()
}
