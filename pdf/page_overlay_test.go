package pdf

import (
	"bytes"
	"fmt"
	"slices"
	"testing"
)

type overlayCall struct{ number, total int }

// overlayDoc sets an overlay that writes "Page N of M" right-aligned and
// records its calls.
func overlayDoc(t *testing.T) (*Document, *[]overlayCall) {
	doc := newBenchDoc(t)
	calls := &[]overlayCall{}
	doc.SetPageOverlay(func(d *Document, info PageInfo) {
		*calls = append(*calls, overlayCall{info.Number, info.Total})
		if err := d.SetFont("regular", 8); err != nil {
			t.Error(err)
		}
		label := fmt.Sprintf("Page %d of %d", info.Number, info.Total)
		w, err := d.MeasureText(label)
		if err != nil {
			t.Error(err)
		}
		if _, err := d.WriteLine(label, d.ContentRightX()-w, d.PageHeight()-25); err != nil {
			t.Error(err)
		}
	})
	return doc, calls
}

// pagesText lays out text that paginates on WriteText's y.
func pagesText(t *testing.T, doc *Document, paras int) {
	doc.AddPage()
	if err := doc.SetFont("regular", 11); err != nil {
		t.Fatal(err)
	}
	y := doc.ContentY()
	for range paras {
		if y > doc.ContentBottomY()-60 {
			doc.AddPage()
			y = doc.ContentY()
		}
		var err error
		if y, err = doc.WriteText(benchText+" "+benchText, doc.ContentX(), y, doc.ContentWidth()); err != nil {
			t.Fatal(err)
		}
	}
}

func wantCalls(from, to, total int) []overlayCall {
	var c []overlayCall
	for n := from; n <= to; n++ {
		c = append(c, overlayCall{n, total})
	}
	return c
}

// The overlay runs once per page when the document is written, with the
// final total; writing again neither runs it again nor changes the PDF.
func TestPageOverlay(t *testing.T) {
	doc, calls := overlayDoc(t)
	pagesText(t, doc, 40)
	doc.AddPage() // a blank last page
	pages := doc.PageCount()
	if pages < 4 {
		t.Fatalf("only %d pages", pages)
	}
	if len(*calls) != 0 {
		t.Fatalf("overlay ran while laying out: %v", *calls)
	}
	var first, second bytes.Buffer
	if err := doc.Output(&first); err != nil {
		t.Fatal(err)
	}
	if err := doc.Output(&second); err != nil {
		t.Fatal(err)
	}
	if want := wantCalls(1, pages, pages); !slices.Equal(*calls, want) {
		t.Fatalf("overlay calls %v, want %v", *calls, want)
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("the second Output differs")
	}
	if !bytes.Contains(first.Bytes(), []byte(fmt.Sprintf("/Count %d\n", pages))) {
		t.Fatalf("the PDF does not hold %d pages", pages)
	}
}

// Pages added after a write get the overlay at the next write.
func TestPageOverlayPagesAddedLater(t *testing.T) {
	doc, calls := overlayDoc(t)
	doc.AddPage()
	doc.AddPage()
	if err := doc.Output(&bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	doc.AddPage()
	if err := doc.Output(&bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	want := append(wantCalls(1, 2, 2), overlayCall{3, 3})
	if !slices.Equal(*calls, want) {
		t.Fatalf("overlay calls %v, want %v", *calls, want)
	}
}

// With Build the overlay still runs once per page, at the write, and not in
// the counting pass.
func TestPageOverlayWithBuild(t *testing.T) {
	doc, calls := overlayDoc(t)
	doc.Build(func() { pagesText(t, doc, 30) })
	pages := doc.PageCount()
	if err := doc.Output(&bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if want := wantCalls(1, pages, pages); !slices.Equal(*calls, want) {
		t.Fatalf("overlay calls %v, want %v", *calls, want)
	}
}
