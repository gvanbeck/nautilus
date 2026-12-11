package gopdf

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
)

// The content stream operators append their text with strconv instead of
// fmt, which took a quarter of the time spent writing a PDF. Each helper
// produces exactly what the fmt verb in its comment produced, so the streams
// keep their bytes.

// streamBuf returns an empty slice to append an operator to: the free
// capacity of w when it is a *bytes.Buffer, which content streams always are,
// so the append allocates nothing. Hand the result to w.Write.
func streamBuf(w io.Writer) []byte {
	if b, ok := w.(*bytes.Buffer); ok {
		return b.AvailableBuffer()
	}
	return nil
}

// appendF2 appends v as %.2f.
func appendF2(b []byte, v float64) []byte {
	return strconv.AppendFloat(b, v, 'f', 2, 64)
}

// appendF3 appends v as %.3f.
func appendF3(b []byte, v float64) []byte {
	return strconv.AppendFloat(b, v, 'f', 3, 64)
}

// appendF5 appends v as %.5f.
func appendF5(b []byte, v float64) []byte {
	return strconv.AppendFloat(b, v, 'f', 5, 64)
}

// appendInt appends v as %d.
func appendInt(b []byte, v int) []byte {
	return strconv.AppendInt(b, int64(v), 10)
}

// appendHex04 appends v as %04X.
func appendHex04(b []byte, v uint) []byte {
	const digits = "0123456789ABCDEF"
	if v > 0xFFFF {
		return fmt.Appendf(b, "%04X", v)
	}
	return append(b, digits[v>>12], digits[v>>8&0xF], digits[v>>4&0xF], digits[v&0xF])
}

// appendFloatTrim appends v as FormatFloatTrim.
func appendFloatTrim(b []byte, v float64) []byte {
	const precisionFactor = 1000.0
	return strconv.AppendFloat(b, math.Round(precisionFactor*v)/precisionFactor, 'f', -1, 64)
}

// appendGS appends "/GS<n> gs\n" for each ExtGState index.
func appendGS(b []byte, indexes []int) []byte {
	for _, i := range indexes {
		b = append(b, "/GS"...)
		b = appendInt(b, i)
		b = append(b, " gs\n"...)
	}
	return b
}

// appendSegment appends "%0.2f %0.2f m %0.2f %0.2f l <op>\n".
func appendSegment(b []byte, x1, y1, x2, y2 float64, op string) []byte {
	b = appendF2(b, x1)
	b = append(b, ' ')
	b = appendF2(b, y1)
	b = append(b, " m "...)
	b = appendF2(b, x2)
	b = append(b, ' ')
	b = appendF2(b, y2)
	b = append(b, " l "...)
	b = append(b, op...)
	return append(b, '\n')
}

// appendRect appends "%0.2f %0.2f %0.2f %0.2f re <op>\n".
func appendRect(b []byte, x, y, w, h float64, op string) []byte {
	b = appendF2(b, x)
	b = append(b, ' ')
	b = appendF2(b, y)
	b = append(b, ' ')
	b = appendF2(b, w)
	b = append(b, ' ')
	b = appendF2(b, h)
	b = append(b, " re "...)
	b = append(b, op...)
	return append(b, '\n')
}

// appendRGB appends "%.3f %.3f %.3f <op>\n" with each component over 255.
func appendRGB(b []byte, r, g, bl uint8, op string) []byte {
	b = appendF3(b, float64(r)/255)
	b = append(b, ' ')
	b = appendF3(b, float64(g)/255)
	b = append(b, ' ')
	b = appendF3(b, float64(bl)/255)
	b = append(b, ' ')
	b = append(b, op...)
	return append(b, '\n')
}
