package pdf

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// A NoEmoji cell draws an emoji as text in its font, not as the resolver's
// image; another cell of the same table still gets the image.
func TestTable_NoEmoji(t *testing.T) {
	png := filepath.Join(t.TempDir(), "e.png")
	if err := os.WriteFile(png, onePixelPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, noEmoji := range []bool{true, false} {
		doc, err := New(Config{PageSize: PageSizeA4, EmojiResolver: setResolver{png, map[string]bool{"🍀": true}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := doc.RegisterFont("regular", systemFont(t)); err != nil {
			t.Fatal(err)
		}
		if err := doc.SetFont("regular", 10); err != nil {
			t.Fatal(err)
		}
		doc.AddPage()
		tbl := doc.NewTable(TableConfig{X: 20, Y: 20, ColWidths: []float64{200},
			DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
		tbl.AddRow(Row{Height: 20, Cells: []Cell{{Text: "succes 🍀", Style: CellStyle{NoEmoji: noEmoji}}}})
		if err := tbl.Draw(); err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := doc.Output(&buf); err != nil {
			t.Fatal(err)
		}
		if got := bytes.Contains(buf.Bytes(), []byte("/Subtype /Image")); got == noEmoji {
			t.Errorf("NoEmoji %v: image in the PDF %v", noEmoji, got)
		}
	}
}
