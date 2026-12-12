package gopdf

import (
	"math"
	"testing"
)

// A character outside the cmap is drawn with the glyph of U+0000 when the
// font maps it (else glyph 0), and measured with glyph 0's width, as
// ReportLab: it puts the character on code 0 of its subset but measures it
// with defaultWidth.
func TestMissingCharacter(t *testing.T) {
	pdf := GoPdf{}
	pdf.Start(Config{Unit: UnitPT, PageSize: *PageSizeA4})
	pdf.AddPage()
	if err := pdf.AddTTFFont("f", "test/res/LiberationSerif-Regular.ttf"); err != nil {
		t.Fatal(err)
	}
	if err := pdf.SetFont("f", "", 10); err != nil {
		t.Fatal(err)
	}
	sub := pdf.curr.FontISubset
	if _, err := sub.AddChars(""); err != nil {
		t.Fatal(err)
	}
	want := uint(0)
	if g, err := sub.CharCodeToGlyphIndex(0); err == nil {
		want = g
	}
	if g, _ := sub.CharacterToGlyphIndex.Val(''); g != want {
		t.Errorf("drawn as glyph %d, want %d (U+0000, else 0)", g, want)
	}
	if w, _ := sub.CharWidth(''); w != sub.DefaultWidth() {
		t.Errorf("CharWidth = %v, want glyph 0's %v", w, sub.DefaultWidth())
	}
	if mw, err := pdf.MeasureTextWidth(""); err != nil || math.Abs(mw-sub.DefaultWidth()*10/1000) > 1e-9 {
		t.Errorf("MeasureTextWidth = %v %v, want %v", mw, err, sub.DefaultWidth()*10/1000)
	}
}
