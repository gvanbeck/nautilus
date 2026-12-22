package layout

import (
	"os"
	"strings"
	"testing"

	"github.com/gvanbeck/nautilus/pdf"
)

// newDoc returns an A4 document with a system font active, or skips the test
// when no candidate font is found (same candidates as the pdf package tests).
func newDoc(t *testing.T) *pdf.Document {
	t.Helper()
	return newDocConfig(t, pdf.Config{PageSize: pdf.PageSizeA4})
}

// newDocConfig is newDoc with a caller-chosen Config, e.g. to also set
// SplitLongWords.
func newDocConfig(t *testing.T, cfg pdf.Config) *pdf.Document {
	t.Helper()
	doc, err := pdf.New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	for _, path := range []string{
		"/Library/Fonts/Arial.ttf",
		"/System/Library/Fonts/Supplemental/Arial.ttf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		"/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
		"/usr/share/fonts/truetype/freefont/FreeSans.ttf",
	} {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if err := doc.RegisterFont("regular", path); err != nil {
			t.Fatalf("RegisterFont: %v", err)
		}
		if err := doc.SetFont("regular", 10); err != nil {
			t.Fatalf("SetFont: %v", err)
		}
		return doc
	}
	t.Skip("no system TTF font found")
	return nil
}

// tenRows: ten rows of 20 pt; row 2 keeps `keep` following rows with it.
func tenRows(doc *pdf.Document, keep int) *pdf.Table {
	tbl := doc.NewTable(pdf.TableConfig{ColWidths: []float64{100}})
	for i := range 10 {
		row := pdf.Row{Height: 20, Cells: []pdf.Cell{{Text: "r"}}}
		if i == 2 {
			row.KeepWithNext = keep
		}
		tbl.AddRow(row)
	}
	return tbl
}

func height(t *testing.T, doc *pdf.Document, f Flowable) float64 {
	t.Helper()
	_, h := f.Wrap(doc, 500, 10000)
	return h
}

// Split cuts at group boundaries: 10 rows of 20 pt in 95 pt → 4 rows fit.
func TestTable_SplitAtGroups(t *testing.T) {
	doc := newDoc(t)
	lt := NewTable(tenRows(doc, 0))
	if h := height(t, doc, lt); h != 200 {
		t.Fatalf("Wrap height = %v, want 200", h)
	}
	if w, _ := lt.Wrap(doc, 500, 1000); w != 100 {
		t.Errorf("Wrap width = %v, want 100", w)
	}
	parts := lt.Split(doc, 500, 95)
	if len(parts) != 2 {
		t.Fatalf("parts = %d, want 2", len(parts))
	}
	if h := height(t, doc, parts[0]); h != 80 {
		t.Errorf("head = %v, want 80", h)
	}
	if h := height(t, doc, parts[1]); h != 120 {
		t.Errorf("tail = %v, want 120", h)
	}
	// The tail splits again from where the head stopped.
	again := parts[1].Split(doc, 500, 50)
	if len(again) != 2 || height(t, doc, again[0]) != 40 || height(t, doc, again[1]) != 80 {
		t.Errorf("second split: %d parts", len(again))
	}
}

// Row 2 keeps the 2 following rows with it: in 95 pt only rows 0-1 fit.
func TestTable_SplitKeepsGroupsWhole(t *testing.T) {
	doc := newDoc(t)
	parts := NewTable(tenRows(doc, 2)).Split(doc, 500, 95)
	if len(parts) != 2 {
		t.Fatalf("parts = %d, want 2", len(parts))
	}
	if h := height(t, doc, parts[0]); h != 40 {
		t.Errorf("head = %v, want 40 (group 2-4 no longer fits)", h)
	}
}

// Nothing fits, or everything fits: no split.
func TestTable_SplitNothingOrAll(t *testing.T) {
	doc := newDoc(t)
	lt := NewTable(tenRows(doc, 0))
	if parts := lt.Split(doc, 500, 10); parts != nil {
		t.Errorf("first group does not fit: %d parts, want nil", len(parts))
	}
	if parts := lt.Split(doc, 500, 1000); parts != nil {
		t.Errorf("all groups fit: %d parts, want nil", len(parts))
	}
}

// Through the DocTemplate: 10 rows of 20 pt in a 110 pt frame → 2 pages.
func TestTable_InDocTemplate(t *testing.T) {
	doc := newDoc(t)
	dt := NewDocTemplate(doc)
	dt.AddPageTemplate(&PageTemplate{ID: "p", Frames: []*LayoutFrame{{X: 50, Y: 50, Width: 400, Height: 110}}})
	if err := dt.Build([]Flowable{NewTable(tenRows(doc, 0))}); err != nil {
		t.Fatalf("Build: %v", err)
	}
	if n := doc.PageCount(); n != 2 {
		t.Errorf("pages = %d, want 2", n)
	}
}

// A table without column widths reports its error at Draw time.
func TestTable_PrepareErrorSurfacesInDraw(t *testing.T) {
	doc := newDoc(t)
	lt := NewTable(doc.NewTable(pdf.TableConfig{}))
	if _, h := lt.Wrap(doc, 500, 500); h != 0 {
		t.Errorf("Wrap height = %v, want 0", h)
	}
	if err := lt.Draw(doc, 0, 0); err == nil {
		t.Error("Draw must return the Prepare error")
	}
}

// A row taller than any frame, marked SplitInRow, paginates at line
// boundaries when SplitTallerThan is set.
func TestTable_TallRowSplits(t *testing.T) {
	doc := newDoc(t)
	lines := make([]string, 120)
	for i := range lines {
		lines[i] = "line"
	}
	tbl := doc.NewTable(pdf.TableConfig{ColWidths: []float64{200},
		DefaultCellStyle: pdf.CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(pdf.Row{Height: 2000, SplitInRow: true, Cells: []pdf.Cell{{Text: strings.Join(lines, "\n")}}})
	lt := NewTable(tbl)
	lt.SplitTallerThan = 400
	dt := NewDocTemplate(doc)
	dt.AddPageTemplate(&PageTemplate{ID: "p", Frames: []*LayoutFrame{{X: 20, Y: 20, Width: 300, Height: 400}}})
	if err := dt.Build([]Flowable{&Spacer{Height: 50}, lt}); err != nil {
		t.Fatalf("Build: %v", err)
	}
	if dt.pageNum < 4 {
		t.Errorf("%d pages, want the row spread over at least 4 pages", dt.pageNum)
	}
}

// Without SplitTallerThan the same row cannot be placed.
func TestTable_TallRowWithoutSplitFails(t *testing.T) {
	doc := newDoc(t)
	tbl := doc.NewTable(pdf.TableConfig{ColWidths: []float64{200},
		DefaultCellStyle: pdf.CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(pdf.Row{Height: 2000, SplitInRow: true, Cells: []pdf.Cell{{Text: "x"}}})
	dt := NewDocTemplate(doc)
	dt.AddPageTemplate(&PageTemplate{ID: "p", Frames: []*LayoutFrame{{X: 20, Y: 20, Width: 300, Height: 400}}})
	if err := dt.Build([]Flowable{NewTable(tbl)}); err == nil {
		t.Error("Build placed a row taller than the frame")
	}
}
