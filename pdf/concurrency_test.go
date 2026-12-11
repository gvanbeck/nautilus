package pdf

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gvanbeck/nautilus/pdf/emoji"
)

// concurrencyDoc makes a document of a few pages with a table, wrapped text
// with emoji and a repeated image: most of what the library draws.
func concurrencyDoc(cfg Config, font, img string) ([]byte, error) {
	doc, err := New(cfg)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"regular", "bold"} {
		if err := doc.RegisterFont(name, font); err != nil {
			return nil, err
		}
	}
	doc.SetFooter(func(d *Document, info PageInfo) {
		d.SetFont("regular", 8)                                                 //nolint:errcheck
		d.WriteLine(fmt.Sprintf("page %d", info.Number), 40, d.PageHeight()-30) //nolint:errcheck
	})
	if err := benchTable(doc, 120); err != nil {
		return nil, err
	}
	doc.AddPage()
	if err := doc.SetFont("regular", 10); err != nil {
		return nil, err
	}
	y := doc.ContentY()
	for i := range 40 {
		if err := doc.DrawImage(img, 500, y, 12, 12); err != nil {
			return nil, err
		}
		if y, err = doc.WriteText(fmt.Sprintf("%d 👍🏼 %s ❤️", i, benchText), doc.ContentX(), y, 400); err != nil {
			return nil, err
		}
		if y > doc.ContentBottomY()-40 {
			doc.AddPage()
			y = doc.ContentY()
		}
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Documents made at the same time, sharing a FontCache and an emoji
// resolver and each written by several workers, come out byte for byte as
// one made alone without them. Run with -race.
func TestConcurrentDocuments(t *testing.T) {
	font := systemFont(t)
	img := "../assets/images/gopher.png"
	// Emoji images: the PNG under the Noto names of the emoji drawn.
	png, err := os.ReadFile(img)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, e := range []string{"👍🏼", "❤️"} {
		if err := os.WriteFile(filepath.Join(dir, emoji.ClusterToFilename(e)), png, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	resolver := &emoji.NotoResolver{Dir: dir}

	want, err := concurrencyDoc(Config{EmojiResolver: resolver, Workers: 1}, font, img)
	if err != nil {
		t.Fatal(err)
	}
	// The gopher and the two emoji, each drawn many times.
	if n := bytes.Count(want, []byte("/Subtype /Image")); n < 3 {
		t.Fatalf("%d images in the document, want the gopher and two emoji", n)
	}

	cache := NewFontCache()
	const docs = 12
	var wg sync.WaitGroup
	errs := make(chan error, docs)
	for i := range docs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := concurrencyDoc(Config{EmojiResolver: resolver, FontCache: cache, Workers: 1 + i%4}, font, img)
			switch {
			case err != nil:
				errs <- err
			case !bytes.Equal(got, want):
				errs <- fmt.Errorf("document %d differs: %d bytes, want %d", i, len(got), len(want))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if n := len(cache.fonts); n != 1 {
		t.Errorf("cache holds %d fonts, want 1", n)
	}
}

// A font file that changes on disk is parsed again; a failed parse is not
// kept.
func TestFontCacheReloadsChangedFile(t *testing.T) {
	data, err := os.ReadFile(systemFont(t))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "font.ttf")
	cache := NewFontCache()

	if _, err := cache.font(path); err == nil {
		t.Fatal("missing file: no error")
	}
	if len(cache.fonts) != 0 {
		t.Fatal("failed parse kept in the cache")
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := cache.font(path)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := cache.font(path); again != first {
		t.Fatal("unchanged file parsed again")
	}

	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	if changed, _ := cache.font(path); changed == first {
		t.Fatal("changed file not parsed again")
	}
}

func BenchmarkSmallDocFontCache(b *testing.B) {
	font := systemFont(b)
	cache := NewFontCache()
	for _, c := range []struct {
		name  string
		cache *FontCache
	}{{"nocache", nil}, {"cache", cache}} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					doc, err := New(Config{FontCache: c.cache, Workers: 1})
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
						err = doc.Output(&bytes.Buffer{})
					}
					if err != nil {
						b.Error(err)
						return
					}
				}
			})
		})
	}
}
