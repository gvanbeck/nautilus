package pdf_test

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"testing"

	"github.com/gvanbeck/nautilus/pdf"
)

// TestSetHeader_calledOnEveryPage verifies that the header function is invoked
// once for each AddPage call.
func TestSetHeader_calledOnEveryPage(t *testing.T) {
	fontPath := systemFont(t)

	doc, _ := pdf.New(pdf.Config{PageSize: pdf.PageSizeA4})
	if err := doc.RegisterFont("regular", fontPath); err != nil {
		t.Fatalf("RegisterFont: %v", err)
	}

	calls := 0
	doc.SetHeader(func(d *pdf.Document, info pdf.PageInfo) {
		calls++
	})

	for range 3 {
		doc.AddPage()
	}

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatalf("Output: %v", err)
	}

	if calls != 3 {
		t.Errorf("header called %d times, want 3", calls)
	}
}

// TestSetFooter_calledOnEveryPage verifies that the footer function is invoked
// once per page.
func TestSetFooter_calledOnEveryPage(t *testing.T) {
	fontPath := systemFont(t)

	doc, _ := pdf.New(pdf.Config{PageSize: pdf.PageSizeA4})
	if err := doc.RegisterFont("regular", fontPath); err != nil {
		t.Fatalf("RegisterFont: %v", err)
	}

	calls := 0
	doc.SetFooter(func(d *pdf.Document, info pdf.PageInfo) {
		calls++
	})

	for range 4 {
		doc.AddPage()
	}

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatalf("Output: %v", err)
	}

	if calls != 4 {
		t.Errorf("footer called %d times, want 4", calls)
	}
}

// TestSetHeader_pageNumbers verifies that PageInfo.Number increments correctly
// and that PageInfo.Total matches SetTotalPages.
func TestSetHeader_pageNumbers(t *testing.T) {
	fontPath := systemFont(t)

	const total = 5
	doc, _ := pdf.New(pdf.Config{PageSize: pdf.PageSizeA4})
	if err := doc.RegisterFont("regular", fontPath); err != nil {
		t.Fatalf("RegisterFont: %v", err)
	}

	doc.SetTotalPages(total)

	var numbers []int
	var totals []int
	doc.SetHeader(func(d *pdf.Document, info pdf.PageInfo) {
		numbers = append(numbers, info.Number)
		totals = append(totals, info.Total)
	})

	for range total {
		doc.AddPage()
	}

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatalf("Output: %v", err)
	}

	for i, n := range numbers {
		want := i + 1
		if n != want {
			t.Errorf("header[%d].Number = %d, want %d", i, n, want)
		}
		if totals[i] != total {
			t.Errorf("header[%d].Total = %d, want %d", i, totals[i], total)
		}
	}
}

// TestBuild_totalPagesKnown verifies that Build correctly determines the total
// page count and passes it to header/footer functions.
func TestBuild_totalPagesKnown(t *testing.T) {
	fontPath := systemFont(t)

	doc, _ := pdf.New(pdf.Config{PageSize: pdf.PageSizeA4})
	if err := doc.RegisterFont("regular", fontPath); err != nil {
		t.Fatalf("RegisterFont: %v", err)
	}

	const pageCount = 3
	var headerInfos []pdf.PageInfo

	doc.SetHeader(func(d *pdf.Document, info pdf.PageInfo) {
		headerInfos = append(headerInfos, info)
	})

	doc.Build(func() {
		for range pageCount {
			doc.AddPage()
			// Content is laid out in both passes.
			doc.SetFont("regular", 12)  //nolint
			doc.WriteText("body", 50, 60, 495) //nolint
		}
	})

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatalf("Output: %v", err)
	}

	// Once per page in the counting pass (Total still 0), once per page in
	// the rendering pass.
	if len(headerInfos) != 2*pageCount {
		t.Fatalf("header called %d times, want %d", len(headerInfos), 2*pageCount)
	}
	for i, info := range headerInfos {
		want := pdf.PageInfo{Number: i%pageCount + 1}
		if i >= pageCount {
			want.Total = pageCount
		}
		if info != want {
			t.Errorf("headerInfos[%d] = %+v, want %+v", i, info, want)
		}
	}
}

// TestBuild_footerReceivesTotal verifies that footer functions also receive the
// correct Total via Build.
func TestBuild_footerReceivesTotal(t *testing.T) {
	fontPath := systemFont(t)

	doc, _ := pdf.New(pdf.Config{PageSize: pdf.PageSizeA4})
	if err := doc.RegisterFont("regular", fontPath); err != nil {
		t.Fatalf("RegisterFont: %v", err)
	}

	const pageCount = 2
	var footerTotals []int

	doc.SetFooter(func(d *pdf.Document, info pdf.PageInfo) {
		footerTotals = append(footerTotals, info.Total)
	})

	doc.Build(func() {
		for range pageCount {
			doc.AddPage()
		}
	})

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatalf("Output: %v", err)
	}

	// Once per page in the counting pass (Total still 0), once per page in
	// the rendering pass.
	if len(footerTotals) != 2*pageCount {
		t.Fatalf("footer called %d times, want %d", len(footerTotals), 2*pageCount)
	}
	for i, tot := range footerTotals {
		want := 0
		if i >= pageCount {
			want = pageCount
		}
		if tot != want {
			t.Errorf("footerTotals[%d] = %d, want %d", i, tot, want)
		}
	}
}

// TestSetHeader_rendersText is an integration test that writes page number text
// inside a header and verifies the resulting PDF is valid.
func TestSetHeader_rendersText(t *testing.T) {
	fontPath := systemFont(t)

	doc, _ := pdf.New(pdf.Config{PageSize: pdf.PageSizeA4})
	if err := doc.RegisterFont("regular", fontPath); err != nil {
		t.Fatalf("RegisterFont: %v", err)
	}

	doc.Build(func() {
		doc.SetHeader(func(d *pdf.Document, info pdf.PageInfo) {
			d.SetFont("regular", 9)   //nolint
			d.SetTextColor(120, 120, 120)
			label := fmt.Sprintf("Page %d of %d", info.Number, info.Total)
			d.WriteLine(label, 50, 15) //nolint
		})

		for range 3 {
			doc.AddPage()
			doc.SetFont("regular", 12)   //nolint
			doc.WriteText("Content", 50, 60, 495) //nolint
		}
	})

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatalf("Output: %v", err)
	}
	if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
		t.Fatal("output is not a valid PDF")
	}
}

// TestPageCount verifies that PageCount returns the number of AddPage calls.
func TestPageCount(t *testing.T) {
	doc, _ := pdf.New(pdf.Config{})
	for i := range 5 {
		doc.AddPage()
		if got := doc.PageCount(); got != i+1 {
			t.Errorf("after %d AddPage calls: PageCount = %d, want %d", i+1, got, i+1)
		}
	}
}

// TestSetHeader_nil verifies that setting header to nil removes it without panic.
func TestSetHeader_nil(t *testing.T) {
	doc, _ := pdf.New(pdf.Config{})
	doc.SetHeader(func(d *pdf.Document, info pdf.PageInfo) {})
	doc.SetHeader(nil)
	doc.AddPage() // must not panic
}

// TestSetFooter_nil verifies that setting footer to nil removes it without panic.
func TestSetFooter_nil(t *testing.T) {
	doc, _ := pdf.New(pdf.Config{})
	doc.SetFooter(func(d *pdf.Document, info pdf.PageInfo) {})
	doc.SetFooter(nil)
	doc.AddPage()

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatalf("Output after nil footer: %v", err)
	}
}

// The counting pass of Build passes Total 0 to the footer, also when a total
// was set before or an earlier Build computed one.
func TestBuild_countingPassTotalZero(t *testing.T) {
	doc, _ := pdf.New(pdf.Config{PageSize: pdf.PageSizeA4})
	var totals []int
	doc.SetFooter(func(d *pdf.Document, info pdf.PageInfo) {
		totals = append(totals, info.Total)
	})
	doc.SetTotalPages(7)
	for range 2 {
		totals = totals[:0]
		doc.Build(func() {
			doc.AddPage()
			doc.AddPage()
		})
		if err := doc.Output(io.Discard); err != nil {
			t.Fatal(err)
		}
		if want := []int{0, 0, 2, 2}; !slices.Equal(totals, want) {
			t.Fatalf("footer totals %v, want %v", totals, want)
		}
	}
}
