package gopdf

import (
	"io"
)

type cacheContentPolygon struct {
	pageHeight float64
	style      string
	points     []Point
	opts       polygonOptions
}

func (c *cacheContentPolygon) write(w io.Writer, protection *PDFProtection) error {

	b := append(streamBuf(w), "q\n"...)
	b = appendGS(b, c.opts.extGStateIndexes)

	for i, point := range c.points {
		b = appendF2(b, point.X)
		b = append(b, ' ')
		b = appendF2(b, c.pageHeight-point.Y)
		if i == 0 {
			b = append(b, " m "...)
		} else {
			b = append(b, " l "...)
		}

	}

	if c.style == "F" {
		b = append(b, " f\n"...)
	} else if c.style == "FD" || c.style == "DF" {
		b = append(b, " b\n"...)
	} else {
		b = append(b, " s\n"...)
	}

	b = append(b, "Q\n"...)
	_, err := w.Write(b)
	return err
}
