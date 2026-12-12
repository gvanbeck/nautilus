package pdf

import (
	"bytes"
	"compress/zlib"
	"io"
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

// TableConfig.FontSizeBaseline puts the first baseline one font size below the
// top of the text instead of the typographic ascent: horizontal lines shift
// down by the difference, and a Rotate90 line lies one font size from the left
// of its block (without it, one ascent).
func TestFontSizeBaseline(t *testing.T) {
	doc := spanDoc(t)
	st := CellStyle{FontName: "regular", FontSize: 10}
	plain := doc.NewTable(TableConfig{ColWidths: []float64{60}, DefaultCellStyle: st})
	rl := doc.NewTable(TableConfig{ColWidths: []float64{60}, DefaultCellStyle: st, FontSizeBaseline: true})
	if err := doc.SetFont("regular", 10); err != nil {
		t.Fatal(err)
	}
	ascent := doc.pdf.TypoAscender()
	if s := plain.baselineShift(10); s != 0 {
		t.Errorf("shift without FontSizeBaseline = %v, want 0", s)
	}
	if s := rl.baselineShift(10); math.Abs(s-(10-ascent)) > 1e-9 || s <= 0 {
		t.Errorf("shift = %v, want 10 - ascent %v", s, ascent)
	}
	rot := CellStyle{Rotate90: true, VAlign: VAlignBottom, FontName: "regular", FontSize: 10}
	lines, err := rl.rotatedLines("aaa", 100, 10, 50, rot)
	if err != nil || len(lines) != 1 || math.Abs(lines[0].x-110) > 1e-9 {
		t.Errorf("rotated line = %+v %v, want x at 100 + font size", lines, err)
	}
	if lines, err = plain.rotatedLines("aaa", 100, 10, 50, rot); err != nil || len(lines) != 1 || math.Abs(lines[0].x-(100+ascent)) > 1e-9 {
		t.Errorf("rotated line without FontSizeBaseline = %+v %v, want x at 100 + ascent", lines, err)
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

// An image with ImageWidth and ImageHeight is drawn even when the padding
// leaves no content width, past the cell edge, as ReportLab draws a fixed
// Image flowable; a fitted image (no fixed size) is not.
func TestDraw_fixedImageWithoutContentWidth(t *testing.T) {
	count := func(c Cell) int {
		doc := spanDoc(t)
		doc.AddPage()
		tbl := doc.NewTable(TableConfig{X: 20, Y: 20, ColWidths: []float64{10, 40}})
		c.Style.Padding = Padding{Left: 12}
		tbl.AddRow(Row{Height: 20, Cells: []Cell{c, {Text: "x"}}})
		if err := tbl.Draw(); err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := doc.Output(&buf); err != nil {
			t.Fatal(err)
		}
		return bytes.Count(buf.Bytes(), []byte("/Subtype /Image"))
	}
	img := onePixelPNG(t)
	if n := count(Cell{Image: img, ImageWidth: 8, ImageHeight: 8, Style: CellStyle{HAlign: HAlignLeft}}); n != 1 {
		t.Errorf("fixed-size image: %d image objects, want 1", n)
	}
	if n := count(Cell{Image: img}); n != 0 {
		t.Errorf("fitted image: %d image objects, want 0", n)
	}
}

// Row.Overlays draw a cell on top of the row from a given column, over the
// cells beneath (as ReportLab draws a later SPAN that starts inside an
// earlier one): it takes no grid position and does not change row heights.
func TestOverlay(t *testing.T) {
	doc := spanDoc(t)
	doc.AddPage()
	tbl := doc.NewTable(TableConfig{X: 20, Y: 20, ColWidths: []float64{40, 40, 40}, DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(Row{
		Cells:    []Cell{{Text: "onder", ColSpan: 3}},
		Overlays: []Overlay{{Col: 1, Cell: Cell{Text: "boven een twee drie vier vijf zes zeven", ColSpan: 2}}},
	})
	tbl.AddRow(Row{Cells: []Cell{{Text: "a"}, {Text: "b"}, {Text: "c"}}})
	prep, err := tbl.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if prep.rowH[0] != prep.rowH[1] {
		t.Errorf("row heights %v: the overlay changed the first row", prep.rowH)
	}
	n := 0
	for _, pc := range prep.placed {
		if pc.overlay {
			n++
			if pc.col != 1 || pc.colSpan != 2 || pc.width != 80 {
				t.Errorf("overlay placed at col %d span %d width %v", pc.col, pc.colSpan, pc.width)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d overlays placed, want 1", n)
	}
	if err := tbl.Draw(); err != nil {
		t.Fatal(err)
	}
	// Cells and overlays are drawn in column order, as ReportLab draws its
	// cells: the overlay comes after the cell it covers, before later ones.
	tbl = doc.NewTable(TableConfig{ColWidths: []float64{40, 40, 40}, DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(Row{
		Cells:    []Cell{{Text: "DW", ColSpan: 2}, {Text: "TO"}},
		Overlays: []Overlay{{Col: 1, Cell: Cell{Text: "DW"}}},
	})
	if prep, err = tbl.Prepare(); err != nil {
		t.Fatal(err)
	}
	var cols []int
	for _, pc := range prep.placed {
		cols = append(cols, pc.col)
	}
	if len(cols) != 3 || cols[0] != 0 || cols[1] != 1 || cols[2] != 2 {
		t.Errorf("draw order by column = %v, want [0 1 2]", cols)
	}
}

// NoWrap + Overflow text is drawn even in a column without content width,
// past the cell edge, as a ReportLab Paragraph of non-breaking spaces.
func TestDraw_overflowWithoutContentWidth(t *testing.T) {
	doc := spanDoc(t)
	doc.AddPage()
	tbl := doc.NewTable(TableConfig{X: 20, Y: 20, ColWidths: []float64{0, 40}, DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(Row{Height: 14, Cells: []Cell{{Text: "Handtekening Directeur", Style: CellStyle{NoWrap: true, Overflow: true}}, {}}})
	if err := tbl.Draw(); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(inflatedStreams(buf.Bytes()), []byte(" Tf ")) {
		t.Error("the overflowing text of a zero-width column was not drawn")
	}
}

type recordDrawer struct{ x, y, w, h float64 }

func (r *recordDrawer) DrawCell(d *Document, x, y, w, h float64, _ CellStyle) error {
	r.x, r.y, r.w, r.h = x, y, w, h
	d.StrokeCircle(x+w/2, y+h/2, 5, 1, ColorBlack)
	return nil
}

// Cell.Draw gets the cell's rectangle; StrokeCircle strokes a circle there.
func TestCellDraw(t *testing.T) {
	doc := spanDoc(t)
	doc.AddPage()
	tbl := doc.NewTable(TableConfig{X: 20, Y: 30, ColWidths: []float64{40, 25}, DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	rd := &recordDrawer{}
	tbl.AddRow(Row{Height: 18, Cells: []Cell{{Text: "a"}, {Draw: rd}}})
	if err := tbl.Draw(); err != nil {
		t.Fatal(err)
	}
	if rd.x != 60 || rd.y != 30 || rd.w != 25 || rd.h != 18 {
		t.Errorf("DrawCell got (%v, %v) %vx%v, want (60, 30) 25x18", rd.x, rd.y, rd.w, rd.h)
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(inflatedStreams(buf.Bytes()), []byte(" c\n")) {
		t.Error("no curve in the PDF for the circle")
	}
}

// inflatedStreams: the content of every Flate stream of a PDF, joined.
func inflatedStreams(pdf []byte) []byte {
	var out []byte
	for rest := pdf; ; {
		i := bytes.Index(rest, []byte("stream\n"))
		if i < 0 {
			return out
		}
		rest = rest[i+len("stream\n"):]
		r, err := zlib.NewReader(bytes.NewReader(rest))
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(r)
		out = append(out, b...)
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
