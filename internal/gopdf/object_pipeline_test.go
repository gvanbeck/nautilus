package gopdf

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// pipelineDoc builds a document with many pages of text, lines, rectangles
// and images in two fonts, so that writing it keeps several workers busy.
func pipelineDoc(t testing.TB, pages int, protect bool) *GoPdf {
	t.Helper()
	var pdf GoPdf
	cfg := Config{PageSize: *PageSizeA4}
	if protect {
		cfg.Protection = PDFProtectionConfig{UseProtection: true, Permissions: PermissionsPrint, UserPass: []byte("u"), OwnerPass: []byte("o")}
	}
	pdf.Start(cfg)
	for _, f := range []string{"a", "b"} {
		if err := pdf.AddTTFFont(f, "./test/res/LiberationSerif-Regular.ttf"); err != nil {
			t.Fatal(err)
		}
	}
	img, err := os.ReadFile("./test/res/gopher01.jpg")
	if err != nil {
		t.Fatal(err)
	}
	holder, err := ImageHolderByBytes(img)
	if err != nil {
		t.Fatal(err)
	}
	for p := 0; p < pages; p++ {
		pdf.AddPage()
		for l := 0; l < 30; l++ {
			font := []string{"a", "b"}[(p+l)%2]
			if err := pdf.SetFont(font, "", 8+l%5); err != nil {
				t.Fatal(err)
			}
			pdf.SetXY(20, float64(20+l*25))
			if err := pdf.Cell(nil, fmt.Sprintf("page %d line %d %s", p, l, strings.Repeat("ÀÉÎõü xyz ", 1+l%4))); err != nil {
				t.Fatal(err)
			}
			pdf.SetStrokeColor(uint8(l), uint8(p), 100)
			pdf.Line(20, float64(30+l*25), 500, float64(30+l*25))
			pdf.RectFromUpperLeftWithStyle(400, float64(20+l*25), 50, 10, "F")
		}
		if err := pdf.ImageByHolder(holder, 300, 700, &Rect{W: 40, H: 40}); err != nil {
			t.Fatal(err)
		}
	}
	return &pdf
}

func compileWith(t testing.TB, pdf *GoPdf, workers int) []byte {
	t.Helper()
	pdf.SetWriteWorkers(workers)
	var buf bytes.Buffer
	if _, err := pdf.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The parallel writer must produce the same bytes as writing on one
// goroutine, whatever the number of workers.
func TestWriteParallelSameBytes(t *testing.T) {
	for _, protect := range []bool{false, true} {
		t.Run(fmt.Sprintf("protect=%v", protect), func(t *testing.T) {
			want := compileWith(t, pipelineDoc(t, 40, protect), 1)
			for _, workers := range []int{2, 3, 8, 64} {
				got := compileWith(t, pipelineDoc(t, 40, protect), workers)
				if !bytes.Equal(got, want) {
					t.Fatalf("workers=%d: %d bytes differ from sequential %d bytes", workers, len(got), len(want))
				}
			}
		})
	}
}

// A document can be written more than once, with the same result: prepare
// used to append the pages to /Kids again on every write.
func TestWriteTwiceSameBytes(t *testing.T) {
	pdf := pipelineDoc(t, 3, true)
	first := compileWith(t, pdf, 4)
	second := compileWith(t, pdf, 1)
	if !bytes.Equal(first, second) {
		t.Fatalf("second write differs: %d vs %d bytes", len(first), len(second))
	}
	if !bytes.Contains(first, []byte("/Count 3\n")) {
		t.Fatalf("page count missing or wrong")
	}
}

// failCache is a content stream operator that fails or panics when written.
type failCache struct {
	err   error
	panic bool
}

func (f failCache) write(io.Writer, *PDFProtection) error {
	if f.panic {
		panic("failCache")
	}
	return f.err
}

// waitGoroutines waits until no more than n goroutines run, so a test sees
// a leaked pipeline goroutine.
func waitGoroutines(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > n {
		if time.Now().After(deadline) {
			t.Fatalf("%d goroutines still running, want at most %d", runtime.NumGoroutine(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

// An object that fails halfway stops the write with its error, and no
// worker outlives WriteTo.
func TestWriteParallelError(t *testing.T) {
	before := runtime.NumGoroutine()
	pdf := pipelineDoc(t, 30, false)
	boom := errors.New("boom")
	pdf.SetPage(12)
	pdf.getContent().listCache.append(failCache{err: boom})
	for _, workers := range []int{1, 4} {
		pdf.SetWriteWorkers(workers)
		if _, err := pdf.WriteTo(io.Discard); !errors.Is(err, boom) {
			t.Fatalf("workers=%d: err = %v, want boom", workers, err)
		}
	}
	waitGoroutines(t, before)
}

// A panic in a worker reaches the goroutine that called WriteTo, where it can
// be recovered as with a sequential write.
func TestWriteParallelPanic(t *testing.T) {
	before := runtime.NumGoroutine()
	pdf := pipelineDoc(t, 30, false)
	pdf.SetPage(20)
	pdf.getContent().listCache.append(failCache{panic: true})
	pdf.SetWriteWorkers(4)
	func() {
		defer func() {
			if v := recover(); v != "failCache" {
				t.Fatalf("recovered %v, want the worker's panic", v)
			}
		}()
		pdf.WriteTo(io.Discard)
		t.Fatal("WriteTo did not panic")
	}()
	waitGoroutines(t, before)
}

// failWriter accepts n bytes and fails after that.
type failWriter struct{ n int }

var errWriter = errors.New("disk full")

func (f *failWriter) Write(b []byte) (int, error) {
	if len(b) > f.n {
		n := f.n
		f.n = 0
		return n, errWriter
	}
	f.n -= len(b)
	return len(b), nil
}

// An error from the destination is returned instead of being dropped.
func TestWriteDestinationError(t *testing.T) {
	before := runtime.NumGoroutine()
	pdf := pipelineDoc(t, 30, false)
	for _, workers := range []int{1, 4} {
		pdf.SetWriteWorkers(workers)
		if _, err := pdf.WriteTo(&failWriter{n: 50_000}); !errors.Is(err, errWriter) {
			t.Fatalf("workers=%d: err = %v, want %v", workers, err, errWriter)
		}
	}
	waitGoroutines(t, before)
}

// Many documents written at the same time share the buffer and zlib writer
// pools; each must still come out as when written alone.
func TestWriteParallelDocuments(t *testing.T) {
	want := compileWith(t, pipelineDoc(t, 8, true), 1)
	docs := make([]*GoPdf, 8)
	for g := range docs {
		docs[g] = pipelineDoc(t, 8, true)
	}
	errs := make(chan error, len(docs))
	for _, pdf := range docs {
		go func() {
			pdf.SetWriteWorkers(3)
			var buf bytes.Buffer
			if _, err := pdf.WriteTo(&buf); err != nil {
				errs <- err
				return
			}
			if !bytes.Equal(buf.Bytes(), want) {
				errs <- fmt.Errorf("document differs: %d vs %d bytes", buf.Len(), len(want))
				return
			}
			errs <- nil
		}()
	}
	for range docs {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}

func BenchmarkWriteTo(b *testing.B) {
	for _, workers := range []int{1, 0} {
		b.Run(fmt.Sprintf("workers=%d", workers), func(b *testing.B) {
			pdf := pipelineDoc(b, 100, false)
			pdf.SetWriteWorkers(workers)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := pdf.WriteTo(io.Discard); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
