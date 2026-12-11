package pdf

import (
	"os"
	"sync"

	"github.com/gvanbeck/nautilus/internal/gopdf"
)

// FontCache keeps the fonts that documents register, parsed, so that every
// later document registering the same file reuses them instead of reading
// and parsing the file again. A program that makes many documents shares
// one cache between all of them, also when they are made on different
// goroutines at the same time:
//
//	fonts := pdf.NewFontCache()
//	...
//	doc, err := pdf.New(pdf.Config{FontCache: fonts})
//	doc.RegisterFont("regular", "/fonts/NotoSans-Regular.ttf")
//
// A font file that changes on disk (size or modification time) is parsed
// again. The cache holds every font it parsed for as long as it is in use.
type FontCache struct {
	mu    sync.Mutex
	fonts map[string]*cachedFont // by path
}

// cachedFont is a font file parsed once, as it was when parsed.
type cachedFont struct {
	size    int64
	modTime int64
	once    sync.Once
	font    *gopdf.TTFFont
	err     error
}

// NewFontCache returns an empty FontCache.
func NewFontCache() *FontCache {
	return &FontCache{fonts: map[string]*cachedFont{}}
}

// font returns the parsed font at path, parsing it if it is not in the cache
// or changed since. Concurrent calls for the same file parse it once.
func (c *FontCache) font(path string) (*gopdf.TTFFont, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	size, modTime := info.Size(), info.ModTime().UnixNano()

	c.mu.Lock()
	if c.fonts == nil {
		c.fonts = map[string]*cachedFont{}
	}
	e := c.fonts[path]
	if e == nil || e.size != size || e.modTime != modTime {
		e = &cachedFont{size: size, modTime: modTime}
		c.fonts[path] = e
	}
	c.mu.Unlock()

	e.once.Do(func() { e.font, e.err = gopdf.ParseTTFFontFile(path) })
	if e.err != nil {
		// Not kept: the next call tries the file again.
		c.mu.Lock()
		if c.fonts[path] == e {
			delete(c.fonts, path)
		}
		c.mu.Unlock()
		return nil, e.err
	}
	return e.font, nil
}
