package gopdf

import (
	"compress/zlib"
	"io"
	"sync"
)

// zlibWriters holds reusable zlib writers per compression level
// (zlib.HuffmanOnly..zlib.BestCompression, at index level+2). A writer keeps
// about a megabyte of compressor state; without reuse every page content
// stream and font program allocated its own. sync.Pool is safe for
// concurrent use, so the parallel object writers share these pools.
var zlibWriters [zlib.BestCompression - zlib.HuffmanOnly + 1]sync.Pool

// getZlibWriter returns a zlib writer at level that writes to w. Give it back
// with putZlibWriter after Close.
func getZlibWriter(w io.Writer, level int) (*zlib.Writer, error) {
	if level < zlib.HuffmanOnly || level > zlib.BestCompression {
		return zlib.NewWriterLevel(w, level)
	}
	if zw, ok := zlibWriters[level-zlib.HuffmanOnly].Get().(*zlib.Writer); ok {
		zw.Reset(w)
		return zw, nil
	}
	return zlib.NewWriterLevel(w, level)
}

// putZlibWriter makes zw, created at level, available for reuse.
func putZlibWriter(zw *zlib.Writer, level int) {
	if level < zlib.HuffmanOnly || level > zlib.BestCompression {
		return
	}
	zw.Reset(io.Discard)
	zlibWriters[level-zlib.HuffmanOnly].Put(zw)
}
