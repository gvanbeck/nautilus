package gopdf

import (
	"io"
)

type cacheContentLineWidth struct {
	width float64
}

func (c *cacheContentLineWidth) write(w io.Writer, protection *PDFProtection) error {
	_, err := w.Write(append(appendF2(streamBuf(w), c.width), " w\n"...))
	return err
}
