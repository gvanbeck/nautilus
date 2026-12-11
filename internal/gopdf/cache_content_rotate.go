package gopdf

import (
	"io"
	"math"
)

type cacheContentRotate struct {
	isReset     bool
	pageHeight  float64
	angle, x, y float64
}

func (cc *cacheContentRotate) write(w io.Writer, protection *PDFProtection) error {
	if cc.isReset == true {
		if _, err := io.WriteString(w, "Q\n"); err != nil {
			return err
		}

		return nil
	}

	b := append(streamBuf(w), "q\n "...)
	_, err := w.Write(appendRotateMatrix(b, cc.x, cc.y, cc.angle, cc.pageHeight))
	return err
}

func computeRotateTransformationMatrix(x, y, degreeAngle, pageHeight float64) string {
	return string(appendRotateMatrix(nil, x, y, degreeAngle, pageHeight))
}

// appendRotateMatrix appends
// "%.5f %.5f %.5f\n %.5f %.2f %.2f cm\n 1 0 0\n 1 %.2f %.2f cm\n".
func appendRotateMatrix(b []byte, x, y, degreeAngle, pageHeight float64) []byte {
	radianAngle := degreeAngle * (math.Pi / 180)

	c := math.Cos(radianAngle)
	s := math.Sin(radianAngle)
	cy := pageHeight - y

	b = appendF5(b, c)
	b = append(b, ' ')
	b = appendF5(b, s)
	b = append(b, ' ')
	b = appendF5(b, -s)
	b = append(b, "\n "...)
	b = appendF5(b, c)
	b = append(b, ' ')
	b = appendF2(b, x)
	b = append(b, ' ')
	b = appendF2(b, cy)
	b = append(b, " cm\n 1 0 0\n 1 "...)
	b = appendF2(b, -x)
	b = append(b, ' ')
	b = appendF2(b, -cy)
	return append(b, " cm\n"...)
}
