package gopdf

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// pageContents returns the content stream operators of each page, in page
// order, as the page's /Contents references them.
func pageContents(t *testing.T, pdf *GoPdf) []string {
	t.Helper()
	pdf.prepare()
	var pages []string
	for _, obj := range pdf.pdfObjs {
		page, ok := obj.(*PageObj)
		if !ok {
			continue
		}
		var all strings.Builder
		for _, ref := range strings.Fields(page.Contents) {
			if ref == "0" || ref == "R" {
				continue
			}
			id, err := strconv.Atoi(ref)
			if err != nil {
				t.Fatalf("contents %q", page.Contents)
			}
			var b bytes.Buffer
			if err := pdf.pdfObjs[id-1].(*ContentObj).listCache.write(&b, nil); err != nil {
				t.Fatal(err)
			}
			all.Write(b.Bytes())
		}
		pages = append(pages, all.String())
	}
	return pages
}

// DrawOnPage draws on an earlier page: on top of its content stream, or on
// a new one tied to that page when it has none yet (a blank page).
func TestDrawOnPage(t *testing.T) {
	var pdf GoPdf
	pdf.Start(Config{PageSize: *PageSizeA4})
	pdf.AddPage()
	pdf.Line(10, 10, 20, 20) // page 1 has content
	pdf.AddPage()            // page 2 stays blank
	pdf.AddPage()
	pdf.Line(30, 30, 40, 40) // page 3
	for n := 1; n <= 3; n++ {
		if err := pdf.DrawOnPage(n); err != nil {
			t.Fatal(err)
		}
		pdf.Line(float64(100+n), 100, 200, 200)
	}
	for _, n := range []int{0, 4} {
		if err := pdf.DrawOnPage(n); err == nil {
			t.Errorf("DrawOnPage(%d): no error", n)
		}
	}
	// Drawing goes on where it was: the last page.
	pdf.Line(300, 300, 310, 310)

	pages := pageContents(t, &pdf)
	if len(pages) != 3 {
		t.Fatalf("%d pages", len(pages))
	}
	for i, c := range pages {
		for n := 1; n <= 3; n++ {
			marker := fmt.Sprintf("%d.00 %.2f m", 100+n, PageSizeA4.H-100)
			if has := strings.Contains(c, marker); has != (n == i+1) {
				t.Errorf("page %d holds the line drawn for page %d: %v\n%s", i+1, n, has, c)
			}
		}
	}
	at := func(x, y float64) string { return fmt.Sprintf("%.2f %.2f m", x, PageSizeA4.H-y) }
	if !strings.Contains(pages[0], at(10, 10)) || !strings.Contains(pages[2], at(30, 30)) {
		t.Error("the earlier content of pages 1 and 3 is gone")
	}
	if !strings.Contains(pages[2], at(300, 300)) {
		t.Error("drawing after DrawOnPage did not return to the last page")
	}
	// The overlay comes after what the page held.
	if strings.Index(pages[0], at(101, 100)) < strings.Index(pages[0], at(10, 10)) {
		t.Error("page 1: the line drawn later is not on top")
	}
}
