package gopdf

import (
	"bytes"
	"compress/zlib"
	"io"
	"testing"
)

func countImages(pdf *GoPdf) int {
	n := 0
	for _, obj := range pdf.pdfObjs {
		if _, ok := obj.(*ImageObj); ok {
			n++
		}
	}
	return n
}

// ImageByBytes embeds an image once however often its data is drawn, and
// tells data apart by its bytes, also when the caller reuses a slice.
func TestImageByBytes(t *testing.T) {
	// Two images of the same length, as the cache groups data by length:
	// stored, not deflated, so the length depends on the size only.
	rgba := func(seed byte) []byte {
		var rows bytes.Buffer
		for y := range 30 {
			rows.WriteByte(0)
			for x := range 40 {
				rows.Write([]byte{byte(x) * seed, byte(y), seed, byte(x + y)})
			}
		}
		return rawPNGLevel(t, 40, 30, 6, rows.Bytes(), zlib.NoCompression)
	}
	a, b := rgba(1), rgba(2)
	if len(a) != len(b) || bytes.Equal(a, b) {
		t.Fatal("want two images of the same length")
	}
	draw := func(pdf *GoPdf, data []byte) {
		t.Helper()
		if err := pdf.ImageByBytes(data, 10, 10, &Rect{W: 20, H: 20}); err != nil {
			t.Fatal(err)
		}
	}
	newPdf := func() *GoPdf {
		var pdf GoPdf
		pdf.Start(Config{PageSize: *PageSizeA4})
		pdf.AddPage()
		return &pdf
	}

	pdf := newPdf()
	for range 5 {
		draw(pdf, a)
	}
	draw(pdf, bytes.Clone(a)) // other slice, same data
	if n := countImages(pdf); n != 1 {
		t.Fatalf("same data: %d images, want 1", n)
	}

	draw(pdf, b) // same length, other data
	reused := bytes.Clone(a)
	draw(pdf, reused)
	copy(reused, b) // the caller overwrites its slice
	draw(pdf, reused)
	if n := countImages(pdf); n != 2 {
		t.Fatalf("two images drawn: %d images, want 2", n)
	}

	// The same as drawing through holders.
	byHolder := newPdf()
	for _, data := range [][]byte{a, a, a, a, a, a, b, a, b} {
		h, err := ImageHolderByBytes(data)
		if err != nil {
			t.Fatal(err)
		}
		if err := byHolder.ImageByHolder(h, 10, 10, &Rect{W: 20, H: 20}); err != nil {
			t.Fatal(err)
		}
	}
	var got, want bytes.Buffer
	if _, err := pdf.WriteTo(&got); err != nil {
		t.Fatal(err)
	}
	if _, err := byHolder.WriteTo(&want); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		t.Fatalf("ImageByBytes: %d bytes, ImageByHolder: %d", got.Len(), want.Len())
	}
}

func BenchmarkImageByBytes(b *testing.B) {
	img := alphaPNG(b, 300, 300, 1)
	b.Run("bytes", func(b *testing.B) {
		for b.Loop() {
			var pdf GoPdf
			pdf.Start(Config{PageSize: *PageSizeA4})
			pdf.AddPage()
			for range 200 {
				pdf.ImageByBytes(img, 10, 10, &Rect{W: 20, H: 20}) //nolint:errcheck
			}
			pdf.WriteTo(io.Discard) //nolint:errcheck
		}
	})
	b.Run("holder", func(b *testing.B) {
		for b.Loop() {
			var pdf GoPdf
			pdf.Start(Config{PageSize: *PageSizeA4})
			pdf.AddPage()
			for range 200 {
				h, _ := ImageHolderByBytes(img)
				pdf.ImageByHolder(h, 10, 10, &Rect{W: 20, H: 20}) //nolint:errcheck
			}
			pdf.WriteTo(io.Discard) //nolint:errcheck
		}
	})
}
