package gopdf

import (
	"io"
)

type cacheContentLineType struct {
	lineType string
}

func (c *cacheContentLineType) write(w io.Writer, protection *PDFProtection) error {
	var err error
	switch c.lineType {
	case "dashed":
		_, err = io.WriteString(w, "[5] 2 d\n")
	case "dotted":
		_, err = io.WriteString(w, "[2 3] 11 d\n")
	default:
		_, err = io.WriteString(w, "[] 0 d\n")
	}
	return err
}
