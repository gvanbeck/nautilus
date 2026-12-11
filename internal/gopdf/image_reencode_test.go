package gopdf

import (
	"bytes"
	"image/png"
	"os"
	"testing"
)

// parsePng rejects interlaced and 16-bit PNGs; parseImg re-encodes them as a
// plain 8-bit PNG first, keeping the size and the pixels (16-bit channels
// rounded down to 8 bits).
func TestParseImg_InterlacedAnd16BitPNG(t *testing.T) {
	for _, name := range []string{"interlaced_rgba.png", "depth16_rgb.png"} {
		raw, err := os.ReadFile("test/res/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if !pngNeedsReencode(bytes.NewReader(raw)) {
			t.Fatalf("%s: expected the fixture to need re-encoding", name)
		}
		info, err := parseImg(bytes.NewReader(raw), false)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if info.w != 7 || info.h != 5 {
			t.Errorf("%s: size %dx%d, want 7x5", name, info.w, info.h)
		}

		plain, err := reencodePng(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if pngNeedsReencode(bytes.NewReader(plain)) {
			t.Errorf("%s: re-encoded PNG is still interlaced or 16-bit", name)
		}
		orig, _ := png.Decode(bytes.NewReader(raw))
		got, _ := png.Decode(bytes.NewReader(plain))
		for y := range 5 {
			for x := range 7 {
				r1, g1, b1, a1 := orig.At(x, y).RGBA()
				r2, g2, b2, a2 := got.At(x, y).RGBA()
				if r1>>8 != r2>>8 || g1>>8 != g2>>8 || b1>>8 != b2>>8 || a1>>8 != a2>>8 {
					t.Fatalf("%s: pixel (%d,%d) changed", name, x, y)
				}
			}
		}
	}
}

// A plain 8-bit PNG keeps the direct path.
func TestPngNeedsReencode_PlainPNG(t *testing.T) {
	raw, err := os.ReadFile("test/res/Color_circle_(hue-sat)_trans.png")
	if err != nil {
		t.Fatal(err)
	}
	if pngNeedsReencode(bytes.NewReader(raw)) {
		t.Error("plain PNG should not be re-encoded")
	}
}
