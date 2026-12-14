package pdf

import (
	"strings"
	"testing"
)

// With SplitNoOrphans a cell whose lines do not all fit needs at least two of
// them in the first part, as ReportLab's Paragraph.split with allowOrphans=0
// (s <= 1 → no split): with room for one line the row does not split. A cell
// that fits whole on one line still lets the row split.
func TestSplitRow_NoOrphans(t *testing.T) {
	split := func(noOrphans bool, lines int, availLines float64) bool {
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
		text := strings.TrimSuffix(strings.Repeat("line\n", lines), "\n")
		tbl := doc.NewTable(TableConfig{ColWidths: []float64{200, 100}, SplitNoOrphans: noOrphans,
			DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
		tbl.AddRow(Row{SplitInRow: true, Cells: []Cell{{Text: text}, {Text: "short"}}})
		prep, err := tbl.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		_, _, ok := prep.SplitRow(0, availLines*doc.lineHeight()+0.1)
		return ok
	}
	for _, c := range []struct {
		noOrphans bool
		avail     float64
		want      bool
	}{{false, 1, true}, {true, 1, false}, {true, 2, true}} {
		if got := split(c.noOrphans, 5, c.avail); got != c.want {
			t.Errorf("noOrphans %v, room for %v lines: split %v, want %v", c.noOrphans, c.avail, got, c.want)
		}
	}
}
