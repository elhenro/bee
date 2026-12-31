package tui

import (
	"strings"
	"testing"
)

func TestDrawilleCanvas_EmptyIsAllSpaces(t *testing.T) {
	c := NewDrawilleCanvas(8, 4)
	got := c.ToBraille()
	want := strings.Repeat(string(brailleBase), 4)
	if got != want {
		t.Fatalf("empty 8×4 canvas: got %q want %q", got, want)
	}
}

func TestDrawilleCanvas_AllOnIsFullDots(t *testing.T) {
	c := NewDrawilleCanvas(2, 4)
	for y := range 4 {
		for x := range 2 {
			c.SetPixel(x, y, true)
		}
	}
	got := c.ToBraille()
	if got != "⣿" {
		t.Fatalf("all-on 2×4 canvas: got %q want ⣿", got)
	}
}

func TestDrawilleCanvas_PixelBits(t *testing.T) {
	// Each pixel maps to a distinct braille bit per the layout.
	cases := []struct {
		x, y int
		want rune
	}{
		{0, 0, '⠁'},
		{0, 1, '⠂'},
		{0, 2, '⠄'},
		{0, 3, '⡀'},
		{1, 0, '⠈'},
		{1, 1, '⠐'},
		{1, 2, '⠠'},
		{1, 3, '⢀'},
	}
	for _, tc := range cases {
		c := NewDrawilleCanvas(2, 4)
		c.SetPixel(tc.x, tc.y, true)
		got := []rune(c.ToBraille())[0]
		if got != tc.want {
			t.Errorf("pixel (%d,%d): got %q want %q", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestDrawilleCanvas_OutOfBoundsIsNoOp(t *testing.T) {
	c := NewDrawilleCanvas(4, 4)
	// must not panic.
	c.SetPixel(-1, 0, true)
	c.SetPixel(0, -5, true)
	c.SetPixel(99, 0, true)
	c.SetPixel(0, 99, true)
	// canvas still blank.
	want := strings.Repeat(string(brailleBase), 2)
	if got := c.ToBraille(); got != want {
		t.Fatalf("expected blank canvas, got %q", got)
	}
}

func TestBrailleSparkline_FlatZero(t *testing.T) {
	got := BrailleSparkline([]float64{0, 0, 0, 0}, 2)
	// each pixel column at row 3 → bit 0x40 (col0) / 0x80 (col1) → ⡀ + ⢀ = ⣀
	if !strings.ContainsRune(got, '⣀') {
		t.Fatalf("flat-zero sparkline should baseline-render ⣀, got %q", got)
	}
}

func TestBrailleSparkline_Empty(t *testing.T) {
	if got := BrailleSparkline(nil, 4); got != "" {
		t.Errorf("empty input should return empty string, got %q", got)
	}
	if got := BrailleSparkline([]float64{1, 2}, 0); got != "" {
		t.Errorf("zero cells should return empty string, got %q", got)
	}
}

func TestBraillePulse_FixedWidthAndAnimates(t *testing.T) {
	for _, cells := range []int{8, 20, 40, 120} {
		for frame := range 80 {
			got := renderBraillePulse(frame, cells)
			if r := []rune(got); len(r) != cells {
				t.Fatalf("frame %d cells=%d: width %d runes, want %d", frame, cells, len(r), cells)
			}
		}
	}
	if r := []rune(renderBraillePulse(0, 1)); len(r) != brailleLoaderMinCells {
		t.Fatalf("cells=1 should clamp to %d, got %d", brailleLoaderMinCells, len(r))
	}
	if renderBraillePulse(0, 20) == renderBraillePulse(6, 20) {
		t.Fatal("bee should flap between frames 0 and 6")
	}
}
