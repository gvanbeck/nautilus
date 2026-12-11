package pdf

import (
	"bytes"
	"math"
	"regexp"
	"strings"
	"testing"
)

// When not even the first character of a long word fits after the line's
// last space, reportlab keeps the empty first piece: the line ends with its
// space, is wider than the width, and is drawn with every space shrunk by the
// excess / number of spaces (setWordSpace), from the left edge.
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
	if math.Abs(lw-(hw+sw)) > 1e-9 || math.Abs(ws-(width-lw)/3) > 1e-9 {
		t.Errorf("LineShrink = %v, %v, want %v, %v", lw, ws, hw+sw, (width-lw)/3)
	}
	if _, ws, _ := doc.LineShrink(head, width); ws != 0 {
		t.Errorf("a line that fits shrinks by %v", ws)
	}
	doc.AddPage()
	end, err := doc.WriteLineSpaced(lines[0], 20, 20, ws)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(end-(20+width)) > 1e-6 {
		t.Errorf("shrunk line ends at %v, want %v", end, 20+width)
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
