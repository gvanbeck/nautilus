package gopdf

type imgInfo struct {
	w, h int
	//src              string
	formatName       string
	colspace         string
	bitsPerComponent string
	filter           string
	decodeParms      string
	trns             []byte
	smask            []byte
	smarkObjID       int
	pal              []byte
	deviceRGBObjID   int
	data             []byte
	// alpha, for a PNG with transparency, gives data (the colour) and the
	// soft mask once split; data and smask are empty then.
	alpha *alphaSplit
}
