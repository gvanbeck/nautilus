package pdf

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// The counting pass of Build lays the pages out as the rendering pass does,
// so PageInfo.Total is the number of pages drawn: with pagination driven by
// WriteText's returned y, by tables whose rows wrap over several lines, and
// by a header that changes the font the body then measures with.
func TestBuildTotalIsPagesDrawn(t *testing.T) {
	doc := newBenchDoc(t)
	type call struct{ number, total int }
	var footers []call
	doc.SetHeader(func(d *Document, info PageInfo) {
		d.SetFont("bold", 7)          //nolint:errcheck
		d.WriteLine("header", 40, 15) //nolint:errcheck
	})
	doc.SetFooter(func(d *Document, info PageInfo) {
		footers = append(footers, call{info.Number, info.Total})
		d.WriteLine(fmt.Sprintf("page %d of %d", info.Number, info.Total), 40, d.PageHeight()-25) //nolint:errcheck
	})
	doc.Build(func() {
		doc.AddPage()
		if err := doc.SetFont("regular", 11); err != nil {
			t.Fatal(err)
		}
		y := doc.ContentY()
		for i := range 60 {
			if y > doc.ContentBottomY()-60 {
				doc.AddPage() // the header leaves 7pt bold active
				y = doc.ContentY()
			}
			var err error
			if y, err = doc.WriteText(strings.Repeat(benchText+" ", 1+i%3), doc.ContentX(), y, doc.ContentWidth()); err != nil {
				t.Fatal(err)
			}
		}
		if err := benchTable(doc, 150); err != nil {
			t.Fatal(err)
		}
	})
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}

	pages := doc.PageCount()
	if pages < 5 {
		t.Fatalf("only %d pages: the test needs content that paginates", pages)
	}
	if !bytes.Contains(buf.Bytes(), []byte(fmt.Sprintf("/Count %d\n", pages))) {
		t.Fatalf("the PDF does not hold %d pages", pages)
	}
	// The rendering pass calls the footer once per page, last.
	if len(footers) < pages {
		t.Fatalf("footer called %d times for %d pages", len(footers), pages)
	}
	for i, c := range footers[len(footers)-pages:] {
		if c.number != i+1 || c.total != pages {
			t.Errorf("footer %d: page %d of %d, want %d of %d", i, c.number, c.total, i+1, pages)
		}
	}
}
