package pdf

import (
	"strings"
	"testing"
)

// splitDoc returns a document with the system font active at 10 pt and
// SplitLongWords on.
func splitDoc(t *testing.T) *Document {
	t.Helper()
	doc, err := New(Config{PageSize: PageSizeA4, SplitLongWords: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.RegisterFont("regular", systemFont(t)); err != nil {
		t.Fatal(err)
	}
	if err := doc.SetFont("regular", 10); err != nil {
		t.Fatal(err)
	}
	return doc
}

// A word wider than the line is split by character, as reportlab's
// splitLongWords: the first piece fills the rest of the current line, every
// next piece a full line, and the text after the word continues on the line
// of the last piece. Without SplitLongWords the word overflows on its own line.
func TestWrapLine_SplitLongWords(t *testing.T) {
	doc := splitDoc(t)
	word := strings.Repeat("abcdefghij", 6)
	ww, _ := doc.MeasureText(word)
	width := ww/2 + 1 // the word needs two lines and a bit
	lines, err := doc.WrapLine("ab "+word+" cd", width)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(strings.Join(lines, ""), " ", "") != "ab"+word+"cd" {
		t.Fatalf("text lost: %q", lines)
	}
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "ab ab") || !strings.HasSuffix(lines[2], " cd") {
		t.Errorf("lines = %q, want ab+first piece | full piece | last piece+cd", lines)
	}
	for i, l := range lines[:2] {
		if w, _ := doc.MeasureText(l); w > width {
			t.Errorf("line %d %q is %.1f wide, more than %.1f", i, l, w, width)
		}
	}
	plain := shrinkDoc(t, 0)
	if lines, _ := plain.WrapLine("ab "+word+" cd", width); len(lines) != 3 || lines[1] != word {
		t.Errorf("without SplitLongWords: %q, want the word whole on its own line", lines)
	}
}

// A no-break space joins words: the line breaks at ordinary spaces only (and
// a no-break run longer than the line is split like a long word).
func TestWrapLine_NoBreakSpace(t *testing.T) {
	doc := splitDoc(t)
	text := "een twee\u00a0drie"
	w, _ := doc.MeasureText("twee drie")
	lines, err := doc.WrapLine(text, w+1)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0] != "een" || lines[1] != "twee\u00a0drie" {
		t.Errorf("lines = %q, want een | twee drie", lines)
	}
	spans, err := doc.WrapSpans([]RichSpan{{Text: text}}, w+1, 10, "regular")
	if err != nil {
		t.Fatal(err)
	}
	if len(spans) != 2 || lineText(spans[1]) != "twee\u00a0drie" {
		t.Errorf("spans = %+v", spans)
	}
}

// A soft hyphen (U+00AD) is not drawn and takes no width; it is a break point,
// as in reportlab: a word that does not fit is split at its longest prefix
// that still fits with a hyphen, and the rest starts the next line.
func TestWrapLine_SoftHyphen(t *testing.T) {
	doc := splitDoc(t)
	text := "een duidelijkere cijfer\u00advorming."
	full, _ := doc.MeasureText("een duidelijkere cijfervorming.")
	lines, err := doc.WrapLine(text, full+1)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0] != "een duidelijkere cijfervorming." {
		t.Errorf("wide: %q, want the word whole without the soft hyphen", lines)
	}
	part, _ := doc.MeasureText("een duidelijkere cijfer-")
	lines, err = doc.WrapLine(text, part+1)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0] != "een duidelijkere cijfer-" || lines[1] != "vorming." {
		t.Errorf("narrow: %q, want \u2026cijfer- | vorming.", lines)
	}
	spans, err := doc.WrapSpans([]RichSpan{{Text: text}}, full+1, 10, "regular")
	if err != nil || len(spans) != 1 || lineText(spans[0]) != "een duidelijkere cijfervorming." {
		t.Errorf("spans: %+v %v, want the soft hyphen dropped", spans, err)
	}
}

// Spans split a long word by character too, each piece keeping the font of
// its characters.
func TestWrapSpans_SplitLongWords(t *testing.T) {
	doc := splitDoc(t)
	if err := doc.RegisterFont("other", systemFont(t)); err != nil {
		t.Fatal(err)
	}
	half := strings.Repeat("abcdefghij", 3)
	ww, _ := doc.MeasureText(half + half)
	lines, err := doc.WrapSpans([]RichSpan{{Text: half}, {Text: half + " x", FontName: "other"}}, ww/2+1, 10, "regular")
	if err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, l := range lines {
		all = append(all, lineText(l))
	}
	if strings.ReplaceAll(strings.Join(all, ""), " ", "") != half+half+"x" || len(lines) < 2 {
		t.Fatalf("lines = %q", all)
	}
	if last := lines[len(lines)-1]; last[len(last)-1].FontName != "other" {
		t.Errorf("last run font = %q", last[len(last)-1].FontName)
	}
}
