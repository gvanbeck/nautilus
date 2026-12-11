package gopdf

import (
	"bytes"
	"crypto/md5"
	"fmt"
	"io"
	"os"
)

// ImageHolder hold image data
type ImageHolder interface {
	ID() string
	io.Reader
}

// ImageHolderByBytes create ImageHolder by []byte
func ImageHolderByBytes(b []byte) (ImageHolder, error) {
	return newImageBuff(b)
}

// ImageHolderByPath create ImageHolder by image path
func ImageHolderByPath(path string) (ImageHolder, error) {
	return newImageBuffByPath(path)
}

// ImageHolderByReader create ImageHolder by io.Reader
func ImageHolderByReader(r io.Reader) (ImageHolder, error) {
	return newImageBuffByReader(r)
}

// imageBuff image holder (impl ImageHolder)
type imageBuff struct {
	id string
	bytes.Buffer
}

func newImageBuff(b []byte) (*imageBuff, error) {
	h := md5.New()
	_, err := h.Write(b)
	if err != nil {
		return nil, err
	}
	var i imageBuff
	i.id = fmt.Sprintf("%x", h.Sum(nil))
	i.Write(b)
	return &i, nil
}

func newImageBuffByPath(path string) (*imageBuff, error) {
	var i imageBuff
	i.id = path
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	i.Write(b)
	return &i, nil
}

func newImageBuffByReader(r io.Reader) (*imageBuff, error) {

	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	h := md5.New()
	_, err = h.Write(b)
	if err != nil {
		return nil, err
	}
	var i imageBuff
	i.id = fmt.Sprintf("%x", h.Sum(nil))
	i.Write(b)
	return &i, nil
}

func (i *imageBuff) ID() string {
	return i.id
}

// cachedImage stands for an image that the document already holds under this
// ID (a path, or the md5 of the data); it is never read.
type cachedImage string

func (p cachedImage) ID() string { return string(p) }

func (p cachedImage) Read([]byte) (int, error) { return 0, io.EOF }

// bytesImage is image data drawn with ImageByBytes: the document's copy of
// it and its ID, the md5 of the data.
type bytesImage struct {
	id   string
	data []byte
}

// ImageByBytes draws the PNG, JPEG or GIF data b as ImageByHolder does with
// ImageHolderByBytes(b). Data drawn before is recognised by comparing it with
// the document's copy, much cheaper than hashing and copying it again on
// every draw (a logo on every page, an image in every table cell); b may
// change between calls.
func (gp *GoPdf) ImageByBytes(b []byte, x float64, y float64, rect *Rect) error {
	for _, c := range gp.curr.imgBytes[len(b)] {
		if bytes.Equal(c.data, b) {
			if _, ok := gp.curr.imgIndexByID[c.id]; ok {
				return gp.ImageByHolder(cachedImage(c.id), x, y, rect)
			}
		}
	}
	h, err := newImageBuff(b)
	if err != nil {
		return err
	}
	if err := gp.ImageByHolder(h, x, y, rect); err != nil {
		return err
	}
	if gp.curr.imgBytes == nil {
		gp.curr.imgBytes = map[int][]bytesImage{}
	}
	gp.curr.imgBytes[len(b)] = append(gp.curr.imgBytes[len(b)], bytesImage{id: h.id, data: h.Bytes()})
	return nil
}
