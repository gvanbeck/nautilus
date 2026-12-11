package gopdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"runtime"
)

// alphaSplit separates the alpha channel of a PNG from its colour channels
// (splitAlpha): inflate the image data, split every row, deflate both. It is
// the costly part of embedding a PNG with transparency, so it may run on a
// goroutine of its own from the moment the image is drawn, overlapping with
// the layout of the rest of the document; the image and its soft mask wait
// for it when they are written.
type alphaSplit struct {
	done         chan struct{}
	color, alpha []byte // deflated, each row with its filter byte
	err          error
	panicked     bool
	panicVal     any
}

// imageSlots bounds the images read on goroutines of their own (alpha splits
// and GIFs) at the same time, over all documents.
var imageSlots = make(chan struct{}, runtime.GOMAXPROCS(0))

// newAlphaSplit splits data, the deflated rows of a w×h PNG with alpha (gray
// with alpha when gray, RGBA otherwise), now or, with async, on another
// goroutine. data is not used by anything else afterwards.
func newAlphaSplit(data []byte, w, h int, gray, async bool) *alphaSplit {
	a := &alphaSplit{done: make(chan struct{})}
	if !async {
		a.run(data, w, h, gray)
		return a
	}
	go func() {
		imageSlots <- struct{}{}
		defer func() { <-imageSlots }()
		a.run(data, w, h, gray)
	}()
	return a
}

func (a *alphaSplit) run(data []byte, w, h int, gray bool) {
	defer close(a.done)
	defer func() {
		if v := recover(); v != nil {
			a.panicked, a.panicVal = true, v
		}
	}()
	a.color, a.alpha, a.err = splitAlpha(data, w, h, gray)
}

// result waits for the split and returns the deflated colour and alpha. A
// panic in the split is raised again here, on the goroutine that writes the
// image.
func (a *alphaSplit) result() (color, alpha []byte, err error) {
	<-a.done
	if a.panicked {
		panic(a.panicVal)
	}
	return a.color, a.alpha, a.err
}

var errPngDataShort = errors.New("png: image data shorter than its size")

// splitAlpha inflates data, splits each row of w pixels of 2 (gray, alpha) or
// 4 (RGBA) bytes into its colour and its alpha, both keeping the row's filter
// byte, and deflates the two.
func splitAlpha(data []byte, w, h int, gray bool) (color, alpha []byte, err error) {
	zipReader, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}
	defer zipReader.Close()
	// Room for the rows up front spares the reader its regrowing, tens of
	// megabytes for a large image; capped at what the compressed data can
	// inflate to, whatever the header claims.
	channels := 4
	if gray {
		channels = 2
	}
	var inflated bytes.Buffer
	inflated.Grow(pngRowsSize(w, h, channels, len(data)) + bytes.MinRead)
	if _, err := inflated.ReadFrom(zipReader); err != nil {
		return nil, nil, err
	}
	afterZipData := inflated.Bytes()
	// A truncated image indexed past the data here.
	if w < 0 || h < 0 || w > 1<<24 || h > 1<<24 || len(afterZipData) < h*(1+channels*w) {
		return nil, nil, errPngDataShort
	}

	// Both streams keep each row's filter byte; their sizes are known.
	colorRows := make([]byte, 0, pngRowsSize(w, h, channels-1, len(data)))
	alphaRows := make([]byte, 0, pngRowsSize(w, h, 1, len(data)))
	if gray {
		// Gray image
		length := 2 * w
		i := 0
		for i < h {
			pos := (1 + length) * i
			colorRows = append(colorRows, afterZipData[pos])
			alphaRows = append(alphaRows, afterZipData[pos])
			line := afterZipData[pos+1 : pos+length+1]
			j := 0
			max := len(line)
			for j < max {
				colorRows = append(colorRows, line[j])
				j++
				alphaRows = append(alphaRows, line[j])
				j++
			}
			i++
		}
	} else {
		// RGB image
		length := 4 * w
		i := 0
		for i < h {
			pos := (1 + length) * i
			colorRows = append(colorRows, afterZipData[pos])
			alphaRows = append(alphaRows, afterZipData[pos])
			line := afterZipData[pos+1 : pos+length+1]
			j := 0
			max := len(line)
			for j < max {
				colorRows = append(colorRows, line[j:j+3]...)
				alphaRows = append(alphaRows, line[j+3])
				j = j + 4
			}
			i++
		}
	}

	if alpha, err = compress(alphaRows); err != nil {
		return nil, nil, err
	}
	if color, err = compress(colorRows); err != nil {
		return nil, nil, err
	}
	return color, alpha, nil
}
