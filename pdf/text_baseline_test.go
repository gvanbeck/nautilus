package pdf

import (
	"bytes"
	"testing"
)

// WriteBaseline draws text on a baseline (the content stream grows), also
// inside Build, whose counting pass draws on a scratch PDF.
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
	if err := doc.RegisterFont("regular", systemFont(t)); err != nil {
		t.Fatal(err)
	}
	var errs []error
	doc.Build(func() {
		doc.AddPage()
		if err := doc.SetFont("regular", 7); err != nil {
			errs = append(errs, err)
		}
		if err := doc.WriteBaseline("x", 20, 800); err != nil {
			errs = append(errs, err)
		}
	})
	if len(errs) != 0 {
		t.Errorf("Build: %v", errs)
	}
}
