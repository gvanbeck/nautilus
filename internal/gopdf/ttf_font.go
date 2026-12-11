package gopdf

import (
	"os"

	"github.com/gvanbeck/nautilus/internal/gopdf/fontmaker/core"
)

// TTFFont is a parsed TrueType font. Nothing changes it once it is parsed,
// so any number of documents can embed it, also at the same time: each keeps
// its own record of the glyphs it uses and subsets the font from that.
type TTFFont struct {
	ttfp   core.TTFParser
	option TtfOption
}

// ParseTTFFont parses a TrueType font with the given options.
func ParseTTFFont(data []byte, option TtfOption) (*TTFFont, error) {
	f := &TTFFont{option: option}
	f.ttfp.SetUseKerning(option.UseKerning)
	if err := f.ttfp.ParseFontData(data); err != nil {
		return nil, err
	}
	return f, nil
}

// ParseTTFFontFile parses the TrueType font file at path with the options
// AddTTFFont uses.
func ParseTTFFontFile(path string) (*TTFFont, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseTTFFont(data, defaultTtfFontOption())
}

// AddTTFFontParsed registers f under family, as AddTTFFontDataWithOption
// does with the data and option f was parsed from, without parsing again.
func (gp *GoPdf) AddTTFFontParsed(family string, f *TTFFont) error {
	subsetFont := new(SubsetFontObj)
	subsetFont.init(func() *GoPdf {
		return gp
	})
	subsetFont.SetTtfFontOption(f.option)
	subsetFont.SetFamily(family)
	// A copy of the parser shares its tables, slices and maps with every
	// other document using f; they are only read from here on.
	subsetFont.ttfp = f.ttfp
	return gp.setSubsetFontObject(subsetFont, family, f.option)
}

// AddFontsFrom registers every font of src in gp under the same family and
// style, in the same order, sharing src's parsed font data: text measures
// the same in both documents.
func (gp *GoPdf) AddFontsFrom(src *GoPdf) error {
	for _, obj := range src.pdfObjs {
		if s, ok := obj.(*SubsetFontObj); ok {
			if err := gp.AddTTFFontParsed(s.GetFamily(), &TTFFont{ttfp: s.ttfp, option: s.ttfFontOption}); err != nil {
				return err
			}
		}
	}
	return nil
}
