package pdf

import (
	"bytes"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// When not even the first character of a long word fits after the line's
// last space, reportlab ends the line there: its width counts that space, so
// it is wider than the width, and it is drawn with every space between its
// words shrunk by the excess / number of those spaces (setWordSpace), from
// the left edge; the space at the end is no gap.
func TestWrapLine_EmptyFirstPiece(t *testing.T) {
	doc := splitDoc(t)
	head := "Utilise le dossier"
	hw, _ := doc.MeasureText(head)
	sw, _ := doc.MeasureText(" ")
	width := hw + sw/2 // the space fits only half; no character after it
	lines, err := doc.WrapLine(head+" "+strings.Repeat("d", 40), width)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) < 2 || lines[0] != head+" " {
		t.Fatalf("lines = %q, want %q first", lines, head+" ")
	}
	lw, ws, err := doc.LineShrink(lines[0], width)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(lw-(hw+sw)) > 1e-9 || math.Abs(ws-(width-lw)/2) > 1e-9 {
		t.Errorf("LineShrink = %v, %v, want %v, %v", lw, ws, hw+sw, (width-lw)/2)
	}
	if _, ws, _ := doc.LineShrink(head, width); ws != 0 {
		t.Errorf("a line that fits shrinks by %v", ws)
	}
	doc.AddPage()
	end, err := doc.WriteLineSpaced(lines[0], 20, 20, ws)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(end-(20+width-sw)) > 1e-6 {
		t.Errorf("shrunk line ends at %v, want %v", end, 20+width-sw)
	}
}

// A row split keeps the wrapped lines of both parts: the line that ends with
// the space before a split long word is not wrapped again (which would drop
// that space, and with it the shrink).
func TestSplitRow_KeepsWrappedLines(t *testing.T) {
	doc := splitDoc(t)
	head := "Utilise le dossier"
	hw, _ := doc.MeasureText(head)
	sw, _ := doc.MeasureText(" ")
	contentW := hw + sw/2
	text := strings.Repeat("een twee drie ", 12) + head + " " + strings.Repeat("d", 40)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{contentW + 4},
		DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10, Padding: Padding{Left: 2, Right: 2}}})
	tbl.AddRow(Row{SplitInRow: true, Cells: []Cell{{Text: text}}})
	prep, err := tbl.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	h, tl, ok := prep.SplitRow(0, 3*doc.lineHeight())
	if !ok {
		t.Fatal("not split")
	}
	if !slices.Contains(tl.rows[0].Cells[0].wrapped, head+" ") || len(h.rows[0].Cells[0].wrapped) != 3 {
		t.Errorf("head %q, tail %q: want 3 lines and %q kept", h.rows[0].Cells[0].wrapped, tl.rows[0].Cells[0].wrapped, head+" ")
	}
	// Also in a row of fixed height, which is never measured, the tail draws
	// those lines.
	tl.rows[0].Height = 100
	tp, err := tl.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if lines := tp.placed[0].textLines(); !slices.Contains(lines, head+" ") {
		t.Errorf("drawn lines of the tail %q, want %q kept", lines, head+" ")
	}
}

// A table cell draws a wrapped line wider than its content width with shrunk
// spaces from the left edge, also when centred.
func TestRenderCellText_ShrunkLine(t *testing.T) {
	doc := splitDoc(t)
	head := "Utilise le dossier"
	hw, _ := doc.MeasureText(head)
	sw, _ := doc.MeasureText(" ")
	contentW := hw + sw/2
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{contentW}})
	doc.AddPage()
	st := CellStyle{HAlign: HAlignCenter}
	if err := tbl.renderCellText("", []string{head + " "}, 30, 30, contentW, 20, st); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	xs := regexp.MustCompile(`(?m)^(\S+) \S+ TD$`).FindAllSubmatch(inflatedStreams(buf.Bytes()), -1)
	if len(xs) == 0 || string(xs[0][1]) != "30" {
		t.Errorf("text positions %q, want the shrunk centred line to start at x=30", xs)
	}
}

// In a FragParagraph cell (a ReportLab paragraph of several fragments) the
// empty first piece leaves no space at the line's end: the line fits and does
// not shrink.
func TestCellLines_FragParagraph(t *testing.T) {
	doc := splitDoc(t)
	head := "Utilise le dossier"
	hw, _ := doc.MeasureText(head)
	sw, _ := doc.MeasureText(" ")
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{hw + sw/2}})
	text := head + " " + strings.Repeat("d", 40)
	for frags, want := range map[bool]string{false: head + " ", true: head} {
		lines, err := tbl.cellLines(text, hw+sw/2, CellStyle{FragParagraph: frags})
		if err != nil || len(lines) < 2 || lines[0] != want {
			t.Errorf("FragParagraph %v: %q %v, want %q first", frags, lines, err, want)
		}
	}
}
