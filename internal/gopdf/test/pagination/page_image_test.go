package pagination

import (
	"log"
	"path/filepath"
	"testing"

	"github.com/gvanbeck/nautilus/internal/gopdf"
)

func TestPageWithImage(t *testing.T) {
	var err error
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4})
	pdf.SetMargins(0, 20, 0, 10)
	pdf.AddPage()

	var x float64 = 100
	var y float64 = 20
	imgRect := &gopdf.Rect{
		W: 354 * 72 / 120,
		H: 241 * 72 / 120,
	}
	for i := 0; i < 10; i++ {
		var imgHeight float64 = 241 * 72 / 120
		pdf.SetNewYIfNoOffset(y, imgHeight)
		y = pdf.GetY()
		err = pdf.Image("../res/gopher01.jpg", x, y, imgRect)
		if err != nil {
			log.Fatal(err)
		}
		y += imgHeight
	}

	err = pdf.WritePdf(filepath.Join(t.TempDir(), "page_image.pdf"))
	if err != nil {
		log.Fatalln(err)
	}

}
