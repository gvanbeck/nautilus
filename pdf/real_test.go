package pdf

import (
	"bytes"
	"regexp"
	"testing"
)

// The text position and the MediaBox are written as reportlab writes them
// (fp_str, four decimals between 100 and 1000): with %.2f a glyph 0.005pt
// from the page edge lands on the other side of it.
func TestRealPrecision(t *testing.T) {
	doc, err := New(Config{PageSize: PageSize{Width: 210 * 72 / 25.4, Height: 297 * 72 / 25.4}})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.RegisterFont("regular", systemFont(t)); err != nil {
		t.Fatal(err)
	}
	if err := doc.SetFont("regular", 9); err != nil {
		t.Fatal(err)
	}
	doc.AddPage()
	if _, err := doc.WriteLine("Jar", 585.77485, 100.123456); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("/MediaBox [ 0 0 595.2756 841.8898 ]")) {
		t.Errorf("MediaBox not as fp_str: %q", regexp.MustCompile(`/MediaBox \[[^\]]*\]`).Find(buf.Bytes()))
	}
	if td := regexp.MustCompile(`(?m)^(\S+) (\S+) TD$`).FindSubmatch(inflatedStreams(buf.Bytes())); td == nil || string(td[1]) != "585.7749" {
		t.Errorf("TD = %q, want x 585.7749", td)
	}
}
