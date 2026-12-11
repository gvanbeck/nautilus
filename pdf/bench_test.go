package pdf

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

const benchText = "Go is an open source programming language that makes it simple to build secure, scalable software. Developed at Google, Go combines the simplicity of scripting with the performance of compiled languages."

func newBenchDoc(tb testing.TB) *Document {
	tb.Helper()
	doc, err := New(Config{PageSize: PageSizeA4, Margins: UniformMargins(40)})
	if err != nil {
		tb.Fatal(err)
	}
	font := systemFont(tb)
	if err := doc.RegisterFont("regular", font); err != nil {
		tb.Fatal(err)
	}
	if err := doc.RegisterFont("bold", font); err != nil {
		tb.Fatal(err)
	}
	return doc
}

func benchTable(doc *Document, rows int) error {
	doc.AddPage()
	tbl := doc.NewTable(TableConfig{
		X: 40, Y: 40,
		ColWidths:  []float64{40, 120, 200, 80, 75},
		RepeatRows: 1,
		DefaultCellStyle: CellStyle{
			FontName: "regular", FontSize: 9,
			Padding: UniformPadding(3),
			Border:  NewUniformBorder(BorderSpec{Thickness: 0.5, Color: ColorLightGray}),
		},
		PageBottom: PageSizeA4.Height - 40,
	})
	tbl.AddRow(Row{Cells: []Cell{
		{Text: "#", Style: CellStyle{FontName: "bold"}},
		{Text: "Name", Style: CellStyle{FontName: "bold"}},
		{Text: "Description", Style: CellStyle{FontName: "bold"}},
		{Text: "Amount", Style: CellStyle{FontName: "bold", HAlign: HAlignRight}},
		{Text: "Status", Style: CellStyle{FontName: "bold"}},
	}})
	for i := range rows {
		tbl.AddRow(Row{Cells: []Cell{
			{Text: fmt.Sprint(i + 1)},
			{Text: fmt.Sprintf("Item number %d", i)},
			{Text: benchText[:40+i%120]},
			{Text: fmt.Sprintf("%d.%02d", i*37%10000, i%100), Style: CellStyle{HAlign: HAlignRight}},
			{Text: "open"},
		}})
	}
	return tbl.Draw()
}

func benchText1(doc *Document, paras int) error {
	doc.AddPage()
	if err := doc.SetFont("regular", 10); err != nil {
		return err
	}
	y := doc.ContentY()
	for range paras {
		if y > doc.ContentBottomY()-60 {
			doc.AddPage()
			y = doc.ContentY()
		}
		var err error
		if y, err = doc.WriteText(benchText+" "+benchText, doc.ContentX(), y, doc.ContentWidth()); err != nil {
			return err
		}
		y += 6
	}
	return nil
}

func BenchmarkTable(b *testing.B) {
	for _, rows := range []int{250, 1000, 4000} {
		b.Run(fmt.Sprintf("rows=%d", rows), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				doc := newBenchDoc(b)
				if err := benchTable(doc, rows); err != nil {
					b.Fatal(err)
				}
				if err := doc.Output(io.Discard); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkWriteText(b *testing.B) {
	for _, paras := range []int{100, 400, 1600} {
		b.Run(fmt.Sprintf("paras=%d", paras), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				doc := newBenchDoc(b)
				if err := benchText1(doc, paras); err != nil {
					b.Fatal(err)
				}
				if err := doc.Output(io.Discard); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkSmallDocParallel is the server case: many small documents, each
// with its own fonts, generated side by side.
func BenchmarkSmallDocParallel(b *testing.B) {
	b.ReportAllocs()
	font := systemFont(b)
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			doc, err := New(Config{PageSize: PageSizeA4, Margins: UniformMargins(40)})
			if err == nil {
				err = doc.RegisterFont("regular", font)
			}
			if err == nil {
				err = doc.RegisterFont("bold", font)
			}
			if err == nil {
				err = benchTable(doc, 30)
			}
			if err == nil {
				err = doc.Output(io.Discard)
			}
			if err != nil {
				b.Error(err)
				return
			}
		}
	})
}

func BenchmarkRepeatedImage(b *testing.B) {
	img, err := os.ReadFile("../assets/images/gopher.png")
	if err != nil {
		b.Skip(err)
	}
	path := "../assets/images/gopher.png"
	b.ReportAllocs()
	for b.Loop() {
		doc := newBenchDoc(b)
		for range 100 {
			doc.AddPage()
			if err := doc.DrawImage(path, 40, 40, 40, 40); err != nil {
				b.Fatal(err)
			}
			if err := doc.DrawImageBytes(img, 100, 40, 40, 40); err != nil {
				b.Fatal(err)
			}
		}
		if err := doc.Output(io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMeasureWrap(b *testing.B) {
	doc := newBenchDoc(b)
	doc.AddPage()
	if err := doc.SetFont("regular", 10); err != nil {
		b.Fatal(err)
	}
	text := strings.Repeat(benchText+" ", 4)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := doc.WrapLine(text, 300); err != nil {
			b.Fatal(err)
		}
	}
}
