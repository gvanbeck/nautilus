package layout

import (
	"strings"
	"testing"

	"github.com/gvanbeck/nautilus/pdf"
)

// A Paragraph with Spans wraps its styled runs across their boundaries (as
// Document.WrapSpans), measures one leading per line, and splits between
// lines into two paragraphs that wrap to the same lines.
func TestParagraphSpans(t *testing.T) {
	doc := newDoc(t)
	doc.AddPage()
	spans := []pdf.RichSpan{{Text: "Denk eraan dat examens nieuw zijn ", FontName: "regular"}, {Text: "en dat leren plannen een proces is.", FontName: "regular", Underline: true}}
	p := &Paragraph{Spans: spans, Style: ParagraphStyle{FontName: "regular", FontSize: 10, Leading: 12}}
	full, _ := doc.MeasureText("Denk eraan dat examens nieuw zijn en dat leren plannen een proces is.")
	w, h := p.Wrap(doc, full/2+20, 1000)
	if w != full/2+20 || h < 24 || int(h)%12 != 0 {
		t.Fatalf("Wrap = %v x %v, want at least two lines of 12", w, h)
	}
	n := int(h / 12)
	parts := p.Split(doc, full/2+20, 12)
	if len(parts) != 2 {
		t.Fatalf("Split = %d parts, want 2", len(parts))
	}
	_, h1 := parts[0].Wrap(doc, full/2+20, 1000)
	_, h2 := parts[1].Wrap(doc, full/2+20, 1000)
	if h1 != 12 || h2 != float64(n-1)*12 {
		t.Errorf("parts %v + %v, want 12 + %v", h1, h2, float64(n-1)*12)
	}
	var text []string
	for _, part := range parts {
		for _, s := range part.(*Paragraph).Spans {
			text = append(text, s.Text)
		}
	}
	if got := strings.Join(strings.Fields(strings.Join(text, " ")), " "); got != "Denk eraan dat examens nieuw zijn en dat leren plannen een proces is." {
		t.Errorf("text after split = %q", got)
	}
	if err := p.Draw(doc, 20, 20); err != nil {
		t.Fatal(err)
	}
}

// NoOrphans (ReportLab's allowOrphans=0): a paragraph is not split when only
// its first line would fit; with two lines it is.
func TestParagraphNoOrphans(t *testing.T) {
	doc := newDoc(t)
	text := strings.Repeat("een twee drie vier vijf zes zeven acht negen tien ", 6)
	for _, tc := range []struct {
		noOrphans bool
		avail     float64
		want      int
	}{{true, 12, 0}, {true, 24, 2}, {false, 12, 2}} {
		p := &Paragraph{Text: text, Style: ParagraphStyle{FontName: "regular", FontSize: 10, Leading: 12, NoOrphans: tc.noOrphans}}
		p.Wrap(doc, 120, 1000)
		if got := len(p.Split(doc, 120, tc.avail)); got != tc.want {
			t.Errorf("NoOrphans %v, %v pt: %d parts, want %d", tc.noOrphans, tc.avail, got, tc.want)
		}
	}
}
