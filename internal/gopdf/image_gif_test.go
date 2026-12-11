package gopdf

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"testing"
)

// gifDoc draws the GIFs on several pages, with an image path and with
// bytes, written with the given number of workers.
func gifDoc(t testing.TB, gifs [][]byte, workers int, protect bool) ([]byte, error) {
	var pdf GoPdf
	cfg := Config{PageSize: *PageSizeA4}
	if protect {
		cfg.Protection = PDFProtectionConfig{UseProtection: true, Permissions: PermissionsPrint, UserPass: []byte("u"), OwnerPass: []byte("o")}
	}
	pdf.Start(cfg)
	pdf.SetWriteWorkers(workers)
	for p := range 4 {
		pdf.AddPage()
		if err := pdf.Image("./test/res/gopher03.gif", 10, 10, &Rect{W: 50, H: 50}); err != nil {
			return nil, err
		}
		for i, g := range gifs {
			if err := pdf.ImageByBytes(g, float64(70+i*60), float64(10+p*5), &Rect{W: 50, H: 50}); err != nil {
				return nil, err
			}
		}
	}
	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GIFs read on other goroutines give the same PDF as read while drawing,
// also with documents made at the same time.
func TestGifAsyncSameBytes(t *testing.T) {
	var gifs [][]byte
	for _, name := range []string{"gopher03.gif", "gopher03_color.gif"} {
		b, err := os.ReadFile("./test/res/" + name)
		if err != nil {
			t.Fatal(err)
		}
		gifs = append(gifs, b)
	}
	for _, protect := range []bool{false, true} {
		want, err := gifDoc(t, gifs, 1, protect)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(want, []byte("/Indexed /DeviceRGB")) {
			t.Fatal("no indexed image in the document")
		}
		errs := make(chan error, 6)
		for g := range 6 {
			go func() {
				got, err := gifDoc(t, gifs, 2+g, protect)
				switch {
				case err != nil:
					errs <- err
				case !bytes.Equal(got, want):
					errs <- fmt.Errorf("workers=%d, protect=%v: %d bytes, want %d", 2+g, protect, len(got), len(want))
				default:
					errs <- nil
				}
			}()
		}
		for range 6 {
			if err := <-errs; err != nil {
				t.Error(err)
			}
		}
	}
}

// A GIF whose image data is cut off is an error: from drawing it with one
// worker, from writing it with more.
func TestGifAsyncBrokenData(t *testing.T) {
	full, err := os.ReadFile("./test/res/gopher03.gif")
	if err != nil {
		t.Fatal(err)
	}
	broken := full[:len(full)/2] // the header and palette, half the pixels
	for _, workers := range []int{1, 4} {
		var pdf GoPdf
		pdf.Start(Config{PageSize: *PageSizeA4})
		pdf.SetWriteWorkers(workers)
		pdf.AddPage()
		err := pdf.ImageByBytes(broken, 10, 10, &Rect{W: 50, H: 50})
		if workers == 1 {
			if err == nil {
				t.Fatal("workers=1: drawing a broken GIF: no error")
			}
			continue
		}
		if err != nil {
			t.Fatalf("workers=%d: draw: %v", workers, err)
		}
		if _, err := pdf.WriteTo(io.Discard); err == nil || errors.Is(err, errGifNotIndexed) {
			t.Fatalf("workers=%d: write error %v, want the decoder's", workers, err)
		}
	}
}
