package pdf

import (
	"bytes"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// CellStyle.LineHeight geeft één cel haar eigen regelafstand, zoals een
// ReportLab-Paragraph met eigen leading in een tabel met een andere
// lettergrootte: een automatische rij van twee regels is twee van die
// regels hoog; een cel zonder blijft op de regelhoogte van de tabel.
func TestCellLineHeight_Measure(t *testing.T) {
	doc := spanDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{200}, LineHeight: 12, DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(Row{Cells: []Cell{{Text: "een\ntwee", Style: CellStyle{FontSize: 13, LineHeight: 16.6}}}})
	tbl.AddRow(Row{Cells: []Cell{{Text: "een\ntwee"}}})
	prep, err := tbl.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if h := prep.rowH[0]; math.Abs(h-2*16.6) > 1e-9 {
		t.Errorf("rij met eigen regelafstand = %v, want 2 × 16,6", h)
	}
	if h := prep.rowH[1]; math.Abs(h-2*12) > 1e-9 {
		t.Errorf("rij zonder = %v, want 2 × 12", h)
	}
}

// Bij het tekenen liggen de basislijnen LineHeight uit elkaar.
func TestCellLineHeight_Draw(t *testing.T) {
	doc := spanDoc(t)
	doc.AddPage()
	tbl := doc.NewTable(TableConfig{X: 20, Y: 20, ColWidths: []float64{200}, LineHeight: 12, DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(Row{Height: 60, Cells: []Cell{{Text: "een\ntwee", Style: CellStyle{FontSize: 13, LineHeight: 20}}}})
	if err := tbl.Draw(); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`([-\d.]+) ([-\d.]+) TD\n/F\d+ 13 Tf`)
	var ys []float64
	for _, m := range re.FindAllSubmatch(inflatedStreams(buf.Bytes()), -1) {
		y, _ := strconv.ParseFloat(string(m[2]), 64)
		ys = append(ys, y)
	}
	if len(ys) != 2 {
		t.Fatalf("%d regels op 13 pt getekend, want 2", len(ys))
	}
	sort.Float64s(ys)
	if d := ys[1] - ys[0]; math.Abs(d-20) > 0.01 {
		t.Errorf("afstand tussen de basislijnen = %v, want 20", d)
	}
}

// Een rijsplitsing telt de regels die passen op de regelafstand van de cel.
func TestCellLineHeight_Split(t *testing.T) {
	doc := spanDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{200}, LineHeight: 12, DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(Row{SplitInRow: true, Cells: []Cell{{Text: "a\nb\nc\nd", Style: CellStyle{LineHeight: 20}}}})
	prep, err := tbl.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	head, _, ok := prep.SplitRow(0, 45)
	if !ok {
		t.Fatal("rij splitst niet")
	}
	if got := head.rows[0].Cells[0].Text; strings.Count(got, "\n") != 1 {
		t.Errorf("eerste deel = %q, want 2 regels (45 / 20)", got)
	}
}
