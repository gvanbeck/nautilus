package pdf

import (
	"strings"
	"testing"
)

func splitBreakTable(t *testing.T, blank bool, cell Cell) (*Document, *PreparedTable) {
	t.Helper()
	doc := splitDoc(t)
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{200}, SplitAfterBreakBlank: blank,
		DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(Row{SplitInRow: true, Cells: []Cell{cell}})
	prep, err := tbl.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	return doc, prep
}

// cellContent is the text of a cell, also when it is in spans.
func cellContent(c Cell) string {
	if c.Spans == nil {
		return c.Text
	}
	var b strings.Builder
	for _, sp := range c.Spans {
		b.WriteString(sp.Text)
	}
	return b.String()
}

// With SplitAfterBreakBlank a split right after an explicit line break starts
// the moved part with an empty line, as ReportLab's Paragraph.split
// ("a<br/>b<br/>c" split after b: ['', 'c']); after a soft wrap it does not.
func TestSplitRow_AfterBreakBlank(t *testing.T) {
	for i, c := range []struct {
		blank bool
		cell  Cell
		want  string
	}{
		{true, Cell{Text: "a\nb\nc\nd"}, "\nc\nd"},
		{false, Cell{Text: "a\nb\nc\nd"}, "c\nd"},
		{true, Cell{Spans: []RichSpan{{Text: "a\nb\nc\nd"}}}, "\nc\nd"},
	} {
		doc, prep := splitBreakTable(t, c.blank, c.cell)
		_, tail, ok := prep.SplitRow(0, 2*doc.lineHeight()+0.1)
		if !ok {
			t.Fatalf("case %d: not split", i)
		}
		if got := cellContent(tail.rows[0].Cells[0]); got != c.want {
			t.Errorf("case %d: tail %q, want %q", i, got, c.want)
		}
	}
	// A soft wrap at the split point: no empty line.
	doc, prep := splitBreakTable(t, true, Cell{Text: strings.Repeat("woord ", 60)})
	_, tail, ok := prep.SplitRow(0, 2*doc.lineHeight()+0.1)
	if !ok || strings.HasPrefix(tail.rows[0].Cells[0].Text, "\n") {
		t.Errorf("soft wrap: tail %q", tail.rows[0].Cells[0].Text)
	}
}
