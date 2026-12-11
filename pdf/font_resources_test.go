package pdf

import (
	"bytes"
	"regexp"
	"testing"
)

// The page resources name only the fonts that drew text: a font that was
// registered and set (to measure with) but never drawn is not listed, as
// ReportLab embeds a font only when it is used.
func TestFontResourcesOnlyDrawn(t *testing.T) {
	doc := spanDoc(t)
	doc.AddPage()
	if err := doc.SetFont("other", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.MeasureText("measured only"); err != nil {
		t.Fatal(err)
	}
	if err := doc.SetFont("regular", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := doc.WriteLine("drawn", 50, 50); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`/Font <<([^>]*)>>`).FindSubmatch(buf.Bytes())
	if m == nil {
		t.Fatal("no /Font resource dictionary")
	}
	if n := len(regexp.MustCompile(`/F\d+ \d+ 0 R`).FindAll(m[1], -1)); n != 1 {
		t.Errorf("font resources = %q, want only the drawn font", m[1])
	}
}
