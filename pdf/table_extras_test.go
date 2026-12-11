package pdf

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"testing"
)

// onePixelPNG returns a valid 1×1 PNG.
func onePixelPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 200, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

// KeepWithNext keeps a row with the next N rows in one group, also when a row
// inside that run opens a rowspan group of its own.
func TestBuildRowGroups_keepWithNext(t *testing.T) {
	doc := newTestTableDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{50, 50}})
	tbl.AddRow(Row{Height: 10, KeepWithNext: 1, Cells: []Cell{{Text: "a"}, {Text: "b"}}})
	tbl.AddRow(Row{Height: 10, Cells: []Cell{{Text: "c", RowSpan: 2}, {Text: "d"}}})
	tbl.AddRow(Row{Height: 10, Cells: []Cell{{Text: "e"}}})
	tbl.AddRow(Row{Height: 10, Cells: []Cell{{Text: "f"}, {Text: "g"}}})

	placed, err := tbl.resolveGrid()
	if err != nil {
		t.Fatalf("resolveGrid: %v", err)
	}
	got := tbl.buildRowGroups(placed)
	want := []rowGroup{{0, 2}, {3, 3}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groups = %v, want %v", got, want)
	}
}

// KeepWithNext past the last row is clamped to the table.
func TestBuildRowGroups_keepWithNextClamped(t *testing.T) {
	doc := newTestTableDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{50}})
	tbl.AddRow(Row{Height: 10, Cells: []Cell{{Text: "a"}}})
	tbl.AddRow(Row{Height: 10, KeepWithNext: 5, Cells: []Cell{{Text: "b"}}})

	placed, err := tbl.resolveGrid()
	if err != nil {
		t.Fatalf("resolveGrid: %v", err)
	}
	got := tbl.buildRowGroups(placed)
	want := []rowGroup{{0, 0}, {1, 1}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groups = %v, want %v", got, want)
	}
}

// Prepare exposes the row groups with their heights.
func TestPrepare_groups(t *testing.T) {
	doc := newTestTableDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{60, 40}})
	for i := range 6 {
		row := Row{Height: 20, Cells: []Cell{{Text: "a"}, {Text: "b"}}}
		if i == 2 {
			row.KeepWithNext = 2
		}
		tbl.AddRow(row)
	}
	p, err := tbl.Prepare()
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	want := []RowGroup{{0, 0, 20}, {1, 1, 20}, {2, 4, 60}, {5, 5, 20}}
	if !reflect.DeepEqual(p.Groups(), want) {
		t.Errorf("groups = %v, want %v", p.Groups(), want)
	}
	if p.Width() != 100 {
		t.Errorf("width = %v, want 100", p.Width())
	}
}

// DrawGroups draws a run of groups anywhere and reports the height drawn.
func TestPrepare_drawGroups(t *testing.T) {
	doc := newTestTableDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{60}})
	for range 4 {
		tbl.AddRow(Row{Height: 15, Cells: []Cell{{Text: "x"}}})
	}
	p, err := tbl.Prepare()
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	h, err := p.DrawGroups(1, 2, 200, 300, false, true)
	if err != nil || h != 30 {
		t.Errorf("DrawGroups = %v, %v; want 30, nil", h, err)
	}
	if h, _ := p.DrawGroups(3, 1, 0, 0, true, true); h != 0 {
		t.Errorf("empty range drew %v", h)
	}
}

func TestPrepare_noColumns(t *testing.T) {
	doc := newTestTableDoc(t)
	if _, err := doc.NewTable(TableConfig{}).Prepare(); err == nil {
		t.Error("Prepare without column widths must fail")
	}
}

func TestResolveStyle_underlineNoWrap(t *testing.T) {
	doc := newTestTableDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{50}, DefaultCellStyle: CellStyle{NoWrap: true}})
	s := tbl.resolveStyle(Cell{Style: CellStyle{Underline: true}}, nil)
	if !s.Underline || !s.NoWrap {
		t.Errorf("style = %+v, want Underline from the cell and NoWrap from the default", s)
	}
}

// NoWrap keeps an explicit line on one line: the auto height counts lines, not
// wrapped lines.
func TestMeasureCellHeight_noWrap(t *testing.T) {
	doc := newTestTableDoc(t)
	long := "a fairly long text that would certainly wrap in a narrow cell"
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{40}})
	tbl.AddRow(Row{Cells: []Cell{{Text: long, Style: CellStyle{NoWrap: true}}}})
	tbl.AddRow(Row{Cells: []Cell{{Text: long}}})
	placed, err := tbl.resolveGrid()
	if err != nil {
		t.Fatalf("resolveGrid: %v", err)
	}
	noWrap, wrapped := tbl.measureCellHeight(&placed[0]), tbl.measureCellHeight(&placed[1])
	if noWrap != doc.lineHeight() || wrapped <= noWrap {
		t.Errorf("noWrap = %v (want one line, %v), wrapped = %v (want more)", noWrap, doc.lineHeight(), wrapped)
	}
}

// truncateLine shortens a line until it fits.
func TestTruncateLine(t *testing.T) {
	doc := newTestTableDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{40}})
	got := tbl.truncateLine("a fairly long text that would certainly wrap", 40)
	if w, _ := doc.measureWord(got); w > 40 || got == "" {
		t.Errorf("truncateLine = %q (width %v), want a non-empty prefix of at most 40pt", got, w)
	}
	if got := tbl.truncateLine("ok", 40); got != "ok" {
		t.Errorf("a fitting line must stay whole, got %q", got)
	}
}

func TestDraw_cellImage(t *testing.T) {
	doc := newTestTableDoc(t)
	tbl := doc.NewTable(TableConfig{X: 10, Y: 10, ColWidths: []float64{40}})
	tbl.AddRow(Row{Height: 20, Cells: []Cell{{Image: onePixelPNG(t), Style: CellStyle{HAlign: HAlignCenter, VAlign: VAlignMiddle}}}})
	if err := tbl.Draw(); err != nil {
		t.Fatalf("Draw: %v", err)
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatalf("Output: %v", err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("/Subtype /Image")) {
		t.Error("no image object in the PDF")
	}
}

func TestDraw_cellImageInvalid(t *testing.T) {
	doc := newTestTableDoc(t)
	tbl := doc.NewTable(TableConfig{X: 10, Y: 10, ColWidths: []float64{40}})
	tbl.AddRow(Row{Height: 20, Cells: []Cell{{Image: []byte("not an image")}}})
	if err := tbl.Draw(); err == nil {
		t.Error("an undecodable cell image must fail the draw")
	}
}

// Overflow keeps a NoWrap line whole, with its runs of spaces; without it the
// line is truncated to the cell, and without NoWrap it wraps.
func TestCellLines_overflow(t *testing.T) {
	doc := newTestTableDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{40}})
	text := "handtekening leerkracht      handtekening directeur\nnamen"
	got, err := tbl.cellLines(text, 40, CellStyle{NoWrap: true, Overflow: true})
	if err != nil || len(got) != 2 || got[0] != "handtekening leerkracht      handtekening directeur" || got[1] != "namen" {
		t.Errorf("overflow: %q %v", got, err)
	}
	cut, _ := tbl.cellLines(text, 40, CellStyle{NoWrap: true})
	wrapped, _ := tbl.cellLines(text, 40, CellStyle{})
	if len(cut) != 2 || len(cut[0]) >= len(got[0]) || len(wrapped) <= 2 {
		t.Errorf("truncated %q, wrapped %q", cut, wrapped)
	}
	if s := tbl.resolveStyle(Cell{Style: CellStyle{NoWrap: true, Overflow: true}}, nil); !s.Overflow {
		t.Error("Overflow lost in resolveStyle")
	}
}

func TestDraw_underlineAndNoWrap(t *testing.T) {
	doc := newTestTableDoc(t)
	tbl := doc.NewTable(TableConfig{X: 10, Y: 10, ColWidths: []float64{40}})
	tbl.AddRow(Row{Height: 20, Cells: []Cell{{Text: "underlined text that is too long", Style: CellStyle{Underline: true, NoWrap: true}}}})
	if err := tbl.Draw(); err != nil {
		t.Fatalf("Draw: %v", err)
	}
}

func TestDrawImageBytes(t *testing.T) {
	doc := newTestTableDoc(t)
	if err := doc.DrawImageBytes(onePixelPNG(t), 10, 10, 20, 20); err != nil {
		t.Fatalf("DrawImageBytes: %v", err)
	}
	if err := doc.DrawImageBytes([]byte("nope"), 10, 10, 20, 20); err == nil {
		t.Error("invalid bytes must fail")
	}
}
