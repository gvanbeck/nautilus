package gopdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"

	// Packages image/jpeg and image/png are not used explicitly in the code below,
	// but are imported for their initialization side-effect, which allows
	// image.Decode to understand JPEG formatted images.
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"os"
)

// ImageObj image object
type ImageObj struct {
	//imagepath string
	IsMask        bool
	SplittedMask  bool
	rawImgReader  *bytes.Reader
	imginfo       imgInfo
	pdfProtection *PDFProtection
	// pending, for an image read on another goroutine (a GIF, see
	// parseAsync), gives the parsed imginfo; until then imginfo holds
	// only what drawing needs and the object numbers drawing gives.
	pending *imageParse
	//getRoot func() *GoPdf
}

func (i *ImageObj) init(funcGetRoot func() *GoPdf) {

}

func (i *ImageObj) setProtection(p *PDFProtection) {
	i.pdfProtection = p
}

func (i *ImageObj) protection() *PDFProtection {
	return i.pdfProtection
}

func (i *ImageObj) write(w io.Writer, objID int) error {
	info, err := i.info()
	if err != nil {
		return err
	}
	data, smask := info.data, info.smask
	if info.alpha != nil {
		if data, smask, err = info.alpha.result(); err != nil {
			return err
		}
	}

	if i.IsMask {
		data = smask
		if err := writeMaskImgProps(w, info); err != nil {
			return err
		}
	} else {
		if err := writeImgProps(w, info, i.SplittedMask); err != nil {
			return err
		}
	}

	if _, err := fmt.Fprintf(w, "\t/Length %d\n>>\n", len(data)); err != nil {
		return err
	}

	if _, err := io.WriteString(w, "stream\n"); err != nil {
		return err
	}

	if i.protection() != nil {
		tmp, err := rc4Cip(i.protection().objectkey(objID), data)
		if err != nil {
			return err
		}

		if _, err := w.Write(tmp); err != nil {
			return err
		}
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
	} else {
		if _, err := w.Write(data); err != nil {
			return err
		}
	}

	if _, err := io.WriteString(w, "\nendstream\n"); err != nil {
		return err
	}

	return nil
}

func (i *ImageObj) isColspaceIndexed() bool {
	return isColspaceIndexed(i.imginfo)
}

func (i *ImageObj) haveSMask() bool {
	return haveSMask(i.imginfo)
}

func (i *ImageObj) createSMask() (*SMask, error) {
	var smk SMask
	smk.setProtection(i.protection())
	smk.w = i.imginfo.w
	smk.h = i.imginfo.h
	smk.colspace = "DeviceGray"
	smk.bitsPerComponent = "8"
	smk.filter = i.imginfo.filter
	smk.data = i.imginfo.smask
	smk.alpha = i.imginfo.alpha
	smk.decodeParms = fmt.Sprintf("/Predictor 15 /Colors 1 /BitsPerComponent 8 /Columns %d", i.imginfo.w)
	return &smk, nil
}

func (i *ImageObj) createDeviceRGB() (*DeviceRGBObj, error) {
	var dRGB DeviceRGBObj
	dRGB.data = i.imginfo.pal
	if i.pending != nil {
		dRGB.img = i // the palette is known once the image is read
	}
	return &dRGB, nil
}

func (i *ImageObj) getType() string {
	return "Image"
}

// SetImagePath set image path
func (i *ImageObj) SetImagePath(path string) error {

	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	err = i.SetImage(file)
	if err != nil {
		return err
	}
	return nil
}

// SetImage set image
func (i *ImageObj) SetImage(r io.Reader) error {
	// A holder of this package has the data in memory already: using it
	// saves a copy of every image. Nothing writes to it afterwards.
	if ib, ok := r.(*imageBuff); ok {
		i.rawImgReader = bytes.NewReader(ib.Bytes())
		return nil
	}

	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	i.rawImgReader = bytes.NewReader(data)

	return nil
}

// GetRect get rect of img
func (i *ImageObj) GetRect() *Rect {

	rect, err := i.getRect()
	if err != nil {
		log.Fatalf("%+v", err)
	}
	return rect
}

// GetRect get rect of img
func (i *ImageObj) getRect() (*Rect, error) {

	i.rawImgReader.Seek(0, 0)
	// The header gives the size; decoding all pixels for it took as long
	// as embedding the image.
	cfg, _, err := image.DecodeConfig(i.rawImgReader)
	if err != nil {
		return nil, err
	}

	imageRect := image.Rect(0, 0, cfg.Width, cfg.Height)
	k := 1
	w := -128 //init
	h := -128 //init
	if w < 0 {
		w = -imageRect.Dx() * 72 / w / k
	}
	if h < 0 {
		h = -imageRect.Dy() * 72 / h / k
	}
	if w == 0 {
		w = h * imageRect.Dx() / imageRect.Dy()
	}
	if h == 0 {
		h = w * imageRect.Dy() / imageRect.Dx()
	}

	var rect = new(Rect)
	rect.H = float64(h)
	rect.W = float64(w)

	return rect, nil
}

func (i *ImageObj) parse() error {
	return i.parseAsync(false)
}

// parseAsync parses the image, with async the costly part on another
// goroutine: splitting the alpha of a PNG with transparency (see alphaSplit),
// or decoding a GIF and converting it to PNG. A GIF always becomes an
// indexed PNG without alpha channel (image/png writes a *image.Paletted with
// its palette), so the objects it needs are known before it is read. Errors
// in what runs on another goroutine show when the image is written.
func (i *ImageObj) parseAsync(async bool) error {

	if async {
		i.rawImgReader.Seek(0, 0)
		if _, format, err := image.DecodeConfig(i.rawImgReader); err == nil && format == "gif" {
			i.imginfo = imgInfo{formatName: format, colspace: "Indexed"}
			i.pending = startImageParse(i.rawImgReader)
			return nil
		}
	}

	i.rawImgReader.Seek(0, 0)
	imginfo, err := parseImg(i.rawImgReader, async)
	if err != nil {
		return err
	}
	i.imginfo = imginfo

	return nil
}

// Parse parse img
func (i *ImageObj) Parse() error {
	return i.parse()
}

// info returns the parsed image, with the object numbers drawing gave it;
// for an image read on another goroutine it waits for that.
func (i *ImageObj) info() (imgInfo, error) {
	if i.pending == nil {
		return i.imginfo, nil
	}
	info, err := i.pending.result()
	if err != nil {
		return imgInfo{}, err
	}
	info.smarkObjID, info.deviceRGBObjID = i.imginfo.smarkObjID, i.imginfo.deviceRGBObjID
	return info, nil
}

// imageParse is an image read on a goroutine of its own.
type imageParse struct {
	done     chan struct{}
	info     imgInfo
	err      error
	panicked bool
	panicVal any
}

var errGifNotIndexed = errors.New("gif: not converted to an indexed image without alpha")

// startImageParse reads the GIF in raw on another goroutine. raw is not read
// by anything else.
func startImageParse(raw *bytes.Reader) *imageParse {
	p := &imageParse{done: make(chan struct{})}
	data := make([]byte, raw.Size())
	raw.ReadAt(data, 0) //nolint:errcheck // a bytes.Reader holds all of it
	go func() {
		imageSlots <- struct{}{}
		defer func() { <-imageSlots }()
		defer close(p.done)
		defer func() {
			if v := recover(); v != nil {
				p.panicked, p.panicVal = true, v
			}
		}()
		p.info, p.err = parseImg(bytes.NewReader(data), false)
		if p.err == nil && (!isColspaceIndexed(p.info) || haveSMask(p.info)) {
			p.err = errGifNotIndexed // drawing made the objects of an indexed image
		}
	}()
	return p
}

// result waits for the image; a panic in reading it is raised again here, on
// the goroutine that writes the image.
func (p *imageParse) result() (imgInfo, error) {
	<-p.done
	if p.panicked {
		panic(p.panicVal)
	}
	return p.info, p.err
}
