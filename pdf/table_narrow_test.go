package pdf

import (
	"bytes"
	"regexp"
	"slices"
	"testing"
)

// A cell narrower than its padding still draws its text, from the content
// edge past the cell, as a ReportLab Paragraph whose word does not fit; it
// wraps as such a Paragraph (with SplitLongWords "10" is "1", "0").
func TestTable_NarrowerThanPadding(t *testing.T) {
	doc := splitDoc(t)
	tbl := doc.NewTable(TableConfig{X: 20, Y: 20, ColWidths: []float64{50, 4.5},
		DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10, Padding: Padding{Left: 3, Right: 2}}})
	tbl.AddRow(Row{Height: 12, Cells: []Cell{{Text: "a"}, {Text: "/"}}})
	doc.AddPage()
	if err := tbl.Draw(); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	xs := regexp.MustCompile(`(?m)^(\S+) \S+ TD$`).FindAllSubmatch(inflatedStreams(buf.Bytes()), -1)
	if len(xs) != 2 || string(xs[1][1]) != "73" {
		t.Errorf("text positions %q, want a second one at x = 20+50+3", xs)
	}
}

func TestCellLines_NarrowerThanPadding(t *testing.T) {
	doc := splitDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{4.5}})
	for text, want := range map[string][]string{"10": {"1", "0"}, "ab cd": {"a", "b c", "d"}} {
		if lines, err := tbl.cellLines(text, -0.5, CellStyle{}); err != nil || !slices.Equal(lines, want) {
			t.Errorf("%q: %q %v, want %q", text, lines, err, want)
		}
	}
}
