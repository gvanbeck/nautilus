package pdf

import (
	"math"
	"testing"
)

// A Rotate90 cell wraps its text at the content height and lays the lines
// out from RotatedLeft to the right, one line height apart, each baseline
// the typographic ascent right of its line's edge; VAlign places a line
// along the cell: bottom = start at the content bottom, top = end at the
// content top, middle = centred.
func TestRotatedLines(t *testing.T) {
	doc := spanDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{60}})
	const cellH, padB = 50.0, 1.0
	innerH := cellH - padB
	ascent := doc.pdf.TypoAscender()
	lh := doc.lineHeight()
	if ascent <= 0 {
		t.Fatalf("ascent = %v", ascent)
	}
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
	for _, tc := range []struct {
		valign VAlign
		start  func(lw float64) float64 // y of the baseline start
	}{
		{VAlignBottom, func(float64) float64 { return 10 + innerH }},
		{VAlignTop, func(lw float64) float64 { return 10 + lw }},
		{VAlignMiddle, func(lw float64) float64 { return 10 + innerH - (innerH-lw)/2 }},
	} {
		st := CellStyle{Rotate90: true, RotatedLeft: 7, VAlign: tc.valign, Padding: Padding{Bottom: padB}}
		lines, err := tbl.rotatedLines("aaa bbb ccc ddd eee fff", 100, 10, cellH, st)
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) < 2 {
			t.Fatalf("lines = %+v, want the text wrapped at %.1f", lines, innerH)
		}
		for i, l := range lines {
			lw, _ := doc.MeasureText(l.text)
			if lw > innerH {
				t.Errorf("line %q is %.1f long, more than %.1f", l.text, lw, innerH)
			}
			if !near(l.x, 100+7+ascent+float64(i)*lh) || !near(l.y, tc.start(lw)) {
				t.Errorf("valign %v line %d at (%.2f, %.2f), want (%.2f, %.2f)", tc.valign, i, l.x, l.y, 100+7+ascent+float64(i)*lh, tc.start(lw))
			}
		}
	}
	if s := tbl.resolveStyle(Cell{Style: CellStyle{Rotate90: true, RotatedLeft: 3}}, nil); !s.Rotate90 || s.RotatedLeft != 3 {
		t.Errorf("resolveStyle lost the rotation: %+v", s)
	}
}

// A table with a Rotate90 cell draws without error.
func TestDraw_rotate90(t *testing.T) {
	doc := spanDoc(t)
	doc.AddPage()
	tbl := doc.NewTable(TableConfig{X: 20, Y: 20, ColWidths: []float64{40, 40}, DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(Row{Height: 56, Cells: []Cell{{Text: "Dagelijks werk", Style: CellStyle{Rotate90: true}}, {Text: "gewoon"}}})
	if err := tbl.Draw(); err != nil {
		t.Fatalf("Draw: %v", err)
	}
}

// TableConfig.LineHeight replaces the document's line height for the table's
// cell text: an automatic row of two lines is two of them high.
func TestTableLineHeight(t *testing.T) {
	doc := spanDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{200}, LineHeight: 20, DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(Row{Cells: []Cell{{Text: "een\ntwee"}}})
	prep, err := tbl.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if h := prep.rowH[0]; math.Abs(h-40) > 1e-9 {
		t.Errorf("row height = %v, want 2 × 20", h)
	}
}

// With ImageWidth and ImageHeight the image keeps that size, centred past the
// cell when larger; without them it is fitted into the content area.
func TestCellImagePlace(t *testing.T) {
	img := onePixelPNG(t)
	st := CellStyle{HAlign: HAlignCenter, VAlign: VAlignMiddle}
	x, y, w, h, err := cellImagePlace(Cell{Image: img, ImageWidth: 24, ImageHeight: 20}, 100, 50, 10, 8, st)
	if err != nil || w != 24 || h != 20 || x != 100+(10-24)/2.0 || y != 50+(8-20)/2.0 {
		t.Errorf("fixed size: (%v, %v) %vx%v %v", x, y, w, h, err)
	}
	_, _, w, h, _ = cellImagePlace(Cell{Image: img}, 100, 50, 10, 8, st)
	if w != 8 || h != 8 {
		t.Errorf("fitted: %vx%v, want 8x8", w, h)
	}
}
