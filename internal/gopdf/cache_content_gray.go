package gopdf

import (
	"io"
)

const grayTypeFill = "g"
const grayTypeStroke = "G"

type cacheContentGray struct {
	grayType string
	scale    float64
}

func (c *cacheContentGray) write(w io.Writer, protection *PDFProtection) error {
	b := appendF2(streamBuf(w), c.scale)
	b = append(b, ' ')
	b = append(b, c.grayType...)
	_, err := w.Write(append(b, '\n'))
	return err
}
