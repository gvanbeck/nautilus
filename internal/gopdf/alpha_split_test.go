package gopdf

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"io"
	"testing"
)

// alphaPNG encodes a w×h RGBA PNG with transparency, its pixels varying
// with seed.
func alphaPNG(t testing.TB, w, h, seed int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * seed), uint8(y), uint8(x ^ y), uint8(x + y*seed)})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// alphaDoc draws several PNGs with transparency, each on several pages.
func alphaDoc(t testing.TB, imgs [][]byte, workers int, protect bool) []byte {
	t.Helper()
	var pdf GoPdf
	cfg := Config{PageSize: *PageSizeA4}
	if protect {
		cfg.Protection = PDFProtectionConfig{UseProtection: true, Permissions: PermissionsPrint, UserPass: []byte("u"), OwnerPass: []byte("o")}
	}
	pdf.Start(cfg)
	pdf.SetWriteWorkers(workers)
	for p := range 6 {
		pdf.AddPage()
		for i, img := range imgs {
			h, err := ImageHolderByBytes(img)
			if err != nil {
				t.Fatal(err)
			}
			if err := pdf.ImageByHolder(h, float64(20+i*60), float64(20+p*10), &Rect{W: 50, H: 50}); err != nil {
				t.Fatal(err)
			}
		}
	}
	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The colour and alpha split on other goroutines give the same PDF as split
// while drawing, also with documents made at the same time.
func TestAlphaSplitAsyncSameBytes(t *testing.T) {
	var imgs [][]byte
	for i := range 5 {
		imgs = append(imgs, alphaPNG(t, 120+i*37, 90+i*11, i+1))
	}
	imgs = append(imgs, grayAlphaPNG(t, 70, 40))
	for _, protect := range []bool{false, true} {
		want := alphaDoc(t, imgs, 1, protect)
		if !bytes.Contains(want, []byte("/SMask")) {
			t.Fatal("no soft mask in the document")
		}
		errs := make(chan error, 6)
		for g := range 6 {
			go func() {
				var buf bytes.Buffer
				var pdf GoPdf
				cfg := Config{PageSize: *PageSizeA4}
				if protect {
					cfg.Protection = PDFProtectionConfig{UseProtection: true, Permissions: PermissionsPrint, UserPass: []byte("u"), OwnerPass: []byte("o")}
				}
				pdf.Start(cfg)
				pdf.SetWriteWorkers(2 + g)
				for p := range 6 {
					pdf.AddPage()
					for i, img := range imgs {
						h, err := ImageHolderByBytes(img)
						if err == nil {
							err = pdf.ImageByHolder(h, float64(20+i*60), float64(20+p*10), &Rect{W: 50, H: 50})
						}
						if err != nil {
							errs <- err
							return
						}
					}
				}
				if _, err := pdf.WriteTo(&buf); err != nil {
					errs <- err
					return
				}
				if !bytes.Equal(buf.Bytes(), want) {
					errs <- fmt.Errorf("workers=%d, protect=%v: %d bytes, want %d", 2+g, protect, buf.Len(), len(want))
					return
				}
				errs <- nil
			}()
		}
		for range 6 {
			if err := <-errs; err != nil {
				t.Error(err)
			}
		}
	}
}

// grayAlphaPNG builds a w×h PNG of colour type 4 (gray with alpha), which
// image/png does not write.
func grayAlphaPNG(t testing.TB, w, h int) []byte {
	t.Helper()
	var rows bytes.Buffer
	for y := range h {
		rows.WriteByte(0) // filter: none
		for x := range w {
			rows.Write([]byte{uint8(x * 5), uint8(255 - x - y)})
		}
	}
	return rawPNG(t, w, h, 4, rows.Bytes())
}

// rawPNG writes a PNG of 8-bit colour type ct around the given rows.
func rawPNG(t testing.TB, w, h int, ct byte, rows []byte) []byte {
	t.Helper()
	return rawPNGLevel(t, w, h, ct, rows, 6)
}

// rawPNGLevel is rawPNG with the rows deflated at the given zlib level.
func rawPNGLevel(t testing.TB, w, h int, ct byte, rows []byte, level int) []byte {
	t.Helper()
	var out bytes.Buffer
	out.Write(pngMagicNumber)
	chunk := func(typ string, data []byte) {
		binary.Write(&out, binary.BigEndian, uint32(len(data)))
		c := crc32.NewIEEE()
		io.WriteString(c, typ)
		c.Write(data)
		out.WriteString(typ)
		out.Write(data)
		binary.Write(&out, binary.BigEndian, c.Sum32())
	}
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(h))
	ihdr[8], ihdr[9] = 8, ct
	chunk("IHDR", ihdr)
	var z bytes.Buffer
	zw, _ := getZlibWriter(&z, level)
	zw.Write(rows)
	zw.Close()
	chunk("IDAT", z.Bytes())
	chunk("IEND", nil)
	return out.Bytes()
}

// A PNG whose image data is shorter than its size is an error, drawing it
// with one worker and writing it with more; it used to index past the data
// and panic.
func TestAlphaSplitShortData(t *testing.T) {
	var rows bytes.Buffer
	for range 10 { // 10 rows of an image that claims 40
		rows.WriteByte(0)
		rows.Write(bytes.Repeat([]byte{1, 2, 3, 4}, 30))
	}
	short := rawPNG(t, 30, 40, 6, rows.Bytes())
	for _, workers := range []int{1, 4} {
		var pdf GoPdf
		pdf.Start(Config{PageSize: *PageSizeA4})
		pdf.SetWriteWorkers(workers)
		pdf.AddPage()
		h, err := ImageHolderByBytes(short)
		if err != nil {
			t.Fatal(err)
		}
		err = pdf.ImageByHolder(h, 10, 10, &Rect{W: 30, H: 40})
		if workers == 1 {
			if !errors.Is(err, errPngDataShort) {
				t.Fatalf("workers=1: draw error %v, want %v", err, errPngDataShort)
			}
			continue
		}
		if err != nil {
			t.Fatalf("workers=%d: draw: %v", workers, err)
		}
		if _, err := pdf.WriteTo(io.Discard); !errors.Is(err, errPngDataShort) {
			t.Fatalf("workers=%d: write error %v, want %v", workers, err, errPngDataShort)
		}
	}
}

func BenchmarkAlphaImages(b *testing.B) {
	var imgs [][]byte
	for i := range 4 {
		imgs = append(imgs, alphaPNG(b, 900, 700, i+1))
	}
	for _, workers := range []int{1, 0} {
		b.Run(fmt.Sprintf("workers=%d", workers), func(b *testing.B) {
			for b.Loop() {
				alphaDoc(b, imgs, workers, false)
			}
		})
	}
}
