package gopdf

import (
	"bytes"
	"fmt"
	"io"
)

// ProcSetObj is a PDF procSet object.
type ProcSetObj struct {
	//Font
	Relates             RelateFonts
	RelateColorSpaces   RelateColorSpaces
	RelateXobjs         RelateXobjects
	ExtGStates          []ExtGS
	ImportedTemplateIds map[string]int
	getRoot             func() *GoPdf
}

func (pr *ProcSetObj) init(funcGetRoot func() *GoPdf) {
	pr.getRoot = funcGetRoot
	pr.ImportedTemplateIds = make(map[string]int, 0)
	pr.ExtGStates = make([]ExtGS, 0)
}

func (pr *ProcSetObj) write(w io.Writer, objID int) error {
	// One buffer: concatenating strings per entry was quadratic in the
	// number of images and fonts, every one of which has an entry here.
	var b bytes.Buffer
	b.WriteString("<<\n")
	b.WriteString("\t/ProcSet [/PDF /Text /ImageB /ImageC /ImageI]\n")

	b.WriteString("\t/Font <<\n")
	drawn := pr.getRoot().drawnFonts
	for _, relate := range pr.Relates {
		// A font that was set (to measure with) but never drew text is
		// not referenced, as ReportLab embeds only the fonts it uses.
		if !drawn[relate.CountOfFont+1] {
			continue
		}
		fmt.Fprintf(&b, "\t\t/F%d %d 0 R\n", relate.CountOfFont+1, relate.IndexOfObj+1)
	}
	b.WriteString("\t>>\n")

	b.WriteString("\t/ColorSpace <<\n")
	for _, relate := range pr.RelateColorSpaces {
		fmt.Fprintf(&b, "\t\t/CS%d %d 0 R\n", relate.CountOfColorSpace+1, relate.IndexOfObj+1)
	}
	b.WriteString("\t>>\n")

	b.WriteString("\t/XObject <<\n")
	for _, XObject := range pr.RelateXobjs {
		fmt.Fprintf(&b, "\t\t/I%d %d 0 R\n", XObject.IndexOfObj+1, XObject.IndexOfObj+1)
	}
	// Write imported template name and their ids
	for tplName, objID := range pr.ImportedTemplateIds {
		fmt.Fprintf(&b, "\t\t%s %d 0 R\n", tplName, objID)
	}
	b.WriteString("\t>>\n")

	b.WriteString("\t/ExtGState <<\n")
	for _, extGState := range pr.ExtGStates {
		fmt.Fprintf(&b, "\t\t/GS%d %d 0 R\n", extGState.Index+1, extGState.Index+1)
	}
	b.WriteString("\t>>\n")

	b.WriteString(">>\n")

	_, err := b.WriteTo(w)
	return err
}

func (pr *ProcSetObj) getType() string {
	return "ProcSet"
}

// RelateFonts is a slice of RelateFont.
type RelateFonts []RelateFont

// IsContainsFamily checks if font family exists.
func (re *RelateFonts) IsContainsFamily(family string) bool {
	for _, rf := range *re {
		if rf.Family == family {
			return true
		}
	}
	return false
}

// IsContainsFamilyAndStyle checks if font with same name and style already exists .
func (re *RelateFonts) IsContainsFamilyAndStyle(family string, style int) bool {
	for _, rf := range *re {
		if rf.Family == family && rf.Style == style {
			return true
		}
	}
	return false
}

// RelateFont is a metadata index for fonts?
type RelateFont struct {
	Family string
	//etc /F1
	CountOfFont int
	//etc  5 0 R
	IndexOfObj int
	Style      int // Regular|Bold|Italic
}

type RelateColorSpaces []RelateColorSpace

type RelateColorSpace struct {
	Name string
	//etc /CS1
	CountOfColorSpace int
	//etc  5 0 R
	IndexOfObj int
}

// RelateXobjects is a slice of RelateXobject.
type RelateXobjects []RelateXobject

// RelateXobject is an index for ???
type RelateXobject struct {
	IndexOfObj int
}

// ExtGS is ???
type ExtGS struct {
	Index int
}

// markFontDrawn records that font resource /F<n> drew text.
func (gp *GoPdf) markFontDrawn(n int) {
	if gp.drawnFonts == nil {
		gp.drawnFonts = map[int]bool{}
	}
	gp.drawnFonts[n] = true
}
