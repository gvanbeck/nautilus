package gopdf

import (
	"io"
)

type cacheContentLine struct {
	pageHeight float64
	x1         float64
	y1         float64
	x2         float64
	y2         float64
	opts       lineOptions
}

func (c *cacheContentLine) write(w io.Writer, protection *PDFProtection) error {
	b := append(streamBuf(w), "q\n"...)
	b = appendGS(b, c.opts.extGStateIndexes)
	b = appendSegment(b, c.x1, c.pageHeight-c.y1, c.x2, c.pageHeight-c.y2, "S")
	b = append(b, "Q\n"...)
	_, err := w.Write(b)
	return err
}
