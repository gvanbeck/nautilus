package pdf

import (
	"strings"
	"testing"
)

func splitRowTable(t *testing.T, n int) (*Document, *PreparedTable) {
	t.Helper()
	doc, err := New(Config{PageSize: PageSizeA4})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.RegisterFont("regular", systemFont(t)); err != nil {
		t.Fatal(err)
	}
	if err := doc.SetFont("regular", 10); err != nil {
		t.Fatal(err)
	}
	lines := make([]string, n)
	for i := range lines {
		lines[i] = "line"
	}
	line := &BorderSpec{Thickness: 0.5}
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{200, 100},
		DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(Row{SplitInRow: true, Cells: []Cell{
		{Text: strings.Join(lines, "\n"), Style: CellStyle{Border: Border{Top: line, Bottom: line}}},
		{Text: "short"}}})
	prep, err := tbl.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	return doc, prep
}

// SplitRow keeps the lines that fit availH in the first part and moves the
// rest to a second, still splittable part; the short cell stays in the first
// part. The bottom border moves to the second part, the top stays first.
func TestSplitRow(t *testing.T) {
	doc, prep := splitRowTable(t, 40)
	head, tail, ok := prep.SplitRow(0, 100)
	if !ok {
		t.Fatal("not split")
	}
	h, tt := head.rows[0].Cells, tail.rows[0].Cells
	nh := strings.Count(h[0].Text, "\n") + 1
	nt := strings.Count(tt[0].Text, "\n") + 1
	if nh+nt != 40 || float64(nh)*doc.lineHeight() > 100 {
		t.Errorf("lines: head %d, tail %d", nh, nt)
	}
	if h[1].Text != "short" || tt[1].Text != "" {
		t.Errorf("second cell: head %q, tail %q", h[1].Text, tt[1].Text)
	}
	if !tail.rows[0].SplitInRow || head.rows[0].Height > 100 {
		t.Errorf("head height %v, tail splittable %v", head.rows[0].Height, tail.rows[0].SplitInRow)
	}
	if b := h[0].Style.Border; b.Top == nil || b.Top.Thickness != 0.5 || b.Bottom == nil || b.Bottom.Thickness >= 0 {
		t.Errorf("head border: %+v", b)
	}
	if b := tt[0].Style.Border; b.Top == nil || b.Top.Thickness >= 0 || b.Bottom == nil || b.Bottom.Thickness != 0.5 {
		t.Errorf("tail border: %+v", b)
	}
	if _, _, ok := prep.SplitRow(0, 1); ok {
		t.Error("split although not one line fits")
	}
}

// A row without SplitInRow, or one that needs no split, is left alone.
func TestSplitRow_NotSplittable(t *testing.T) {
	_, prep := splitRowTable(t, 3)
	if _, _, ok := prep.SplitRow(0, 1000); ok {
		t.Error("split a row that fits")
	}
	prep.t.rows[0].SplitInRow = false
	if _, _, ok := prep.SplitRow(0, 10); ok {
		t.Error("split a row without SplitInRow")
	}
}
