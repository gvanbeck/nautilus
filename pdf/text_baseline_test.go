package pdf

import (
	"bytes"
	"testing"
)

// WriteBaseline draws text on a baseline in the drawing pass (the content
// stream grows) and does nothing in the counting pass.
func TestWriteBaseline(t *testing.T) {
	render := func(text string) []byte {
		t.Helper()
		doc, err := New(Config{PageSize: PageSizeA4})
		if err != nil {
			t.Fatal(err)
		}
		if err := doc.RegisterFont("regular", systemFont(t)); err != nil {
			t.Fatal(err)
		}
		doc.AddPage()
		if err := doc.SetFont("regular", 7); err != nil {
			t.Fatal(err)
		}
		if err := doc.WriteBaseline(text, 20, 800); err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := doc.Output(&buf); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	if with, without := render("Afdrukdatum: 9 december 2026"), render(""); len(with) <= len(without) {
		t.Errorf("no text drawn: %d bytes with text, %d without", len(with), len(without))
	}

	doc, _ := New(Config{PageSize: PageSizeA4})
	doc.countingMode = true
	if err := doc.WriteBaseline("x", 0, 0); err != nil {
		t.Errorf("counting pass: %v", err)
	}
}
