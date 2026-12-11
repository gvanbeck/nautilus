package gopdf

import (
	"fmt"
	"io"
)

// DeviceRGBObj  DeviceRGB
type DeviceRGBObj struct {
	data []byte
	// img, when set, gives data: the palette of an image read on another
	// goroutine.
	img     *ImageObj
	getRoot func() *GoPdf
}

func (d *DeviceRGBObj) init(funcGetRoot func() *GoPdf) {
	d.getRoot = funcGetRoot
}

func (d *DeviceRGBObj) protection() *PDFProtection {
	return d.getRoot().protection()
}

func (d *DeviceRGBObj) getType() string {
	return "devicergb"
}

// สร้าง ข้อมูลใน pdf
func (d *DeviceRGBObj) write(w io.Writer, objID int) error {
	data := d.data
	if d.img != nil {
		info, err := d.img.info()
		if err != nil {
			return err
		}
		data = info.pal
	}

	io.WriteString(w, "<<\n")
	fmt.Fprintf(w, "/Length %d\n", len(data))
	io.WriteString(w, ">>\n")
	io.WriteString(w, "stream\n")
	if d.protection() != nil {
		tmp, err := rc4Cip(d.protection().objectkey(objID), data)
		if err != nil {
			return err
		}
		w.Write(tmp)
		io.WriteString(w, "\n")
	} else {
		w.Write(data)
	}
	io.WriteString(w, "endstream\n")

	return nil
}
