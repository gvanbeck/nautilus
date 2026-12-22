package layout

import (
	"bytes"
	"compress/zlib"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gvanbeck/nautilus/pdf"
)

// pdfStreams decompresses every Flate content stream in a rendered PDF and
// concatenates them, so a single regexp can scan across page boundaries.
func pdfStreams(t *testing.T, b []byte) []byte {
	t.Helper()
	var out []byte
	for rest := b; ; {
		i := bytes.Index(rest, []byte("stream\n"))
		if i < 0 {
			return out
		}
		rest = rest[i+len("stream\n"):]
		r, err := zlib.NewReader(bytes.NewReader(rest))
		if err != nil {
			continue
		}
		part, err := io.ReadAll(r)
		if err != nil {
			continue
		}
		out = append(out, part...)
	}
}

// baselines returns, in drawing order, the top-based Y (points from the top
// of the page) of every "x y TD\n/Fn <size> Tf" text position gopdf writes
// for Document.WriteLine (the Cell codepath Paragraph.Draw uses).
func baselines(t *testing.T, doc *pdf.Document, b []byte, fontSize float64) []float64 {
	t.Helper()
	size := strconv.FormatFloat(fontSize, 'f', -1, 64)
	re := regexp.MustCompile(`[-\d.]+ ([-\d.]+) TD\n/F\d+ ` + regexp.QuoteMeta(size) + ` Tf`)
	var out []float64
	for _, m := range re.FindAllSubmatch(pdfStreams(t, b), -1) {
		y, err := strconv.ParseFloat(string(m[1]), 64)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, doc.PageHeight()-y)
	}
	return out
}

// Without FontSizeBaseline, a Paragraph's first line sits where WriteLine
// (the Cell codepath) always put it: the font's typographic ascent below the
// top passed to Draw — unchanged by this option. With it, the baseline is
// exactly top + FontSize, as ReportLab's Paragraph draws it by default: the
// same FontSize-minus-ascent shift pdf/table.go's baselineShift uses for a
// cell, added to lineY before WriteLineSpaced draws (so emoji still resolve
// to images — WriteLineSpaced/WriteLine, never WriteBaseline). This catches
// both a no-op implementation (third baseline would equal the second) and a
// wrong offset (third baseline would not equal top+size).
func TestParagraphFontSizeBaseline(t *testing.T) {
	doc := newDoc(t)
	doc.AddPage()
	const size, top = 10.0, 100.0

	// Reference: WriteLine's own (ascent-based) placement at the same top.
	if _, err := doc.WriteLine("ref", 20, top); err != nil {
		t.Fatal(err)
	}

	plain := &Paragraph{Text: "plain", Style: ParagraphStyle{FontName: "regular", FontSize: size, Leading: size + 2}}
	plain.Wrap(doc, 200, 1000)
	if err := plain.Draw(doc, 20, top); err != nil {
		t.Fatal(err)
	}

	rl := &Paragraph{Text: "baseline", Style: ParagraphStyle{FontName: "regular", FontSize: size, Leading: size + 2, FontSizeBaseline: true}}
	rl.Wrap(doc, 200, 1000)
	if err := rl.Draw(doc, 20, top); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	ys := baselines(t, doc, buf.Bytes(), size)
	if len(ys) != 3 {
		t.Fatalf("baselines = %v, want 3 (ref, plain, FontSizeBaseline)", ys)
	}
	ref, got, withOpt := ys[0], ys[1], ys[2]
	if math.Abs(got-ref) > 1e-6 {
		t.Errorf("without FontSizeBaseline: baseline %v, want unchanged (ref %v)", got, ref)
	}
	if math.Abs(withOpt-(top+size)) > 1e-6 {
		t.Errorf("with FontSizeBaseline: baseline %v, want top+size %v", withOpt, top+size)
	}
	if math.Abs(withOpt-ref) < 1e-6 {
		t.Error("with FontSizeBaseline: baseline unchanged from the ascent-based reference, want a real shift")
	}
}

// The same option, applied to the Spans draw path (drawSpans): a single-run
// line's baseline moves to top + FontSize exactly as the plain-text path.
func TestParagraphSpansFontSizeBaseline(t *testing.T) {
	doc := newDoc(t)
	doc.AddPage()
	const size, top = 10.0, 100.0

	if _, err := doc.WriteLine("ref", 20, top); err != nil {
		t.Fatal(err)
	}

	plain := &Paragraph{Spans: []pdf.RichSpan{{Text: "plain", FontName: "regular"}}, Style: ParagraphStyle{FontSize: size, Leading: size + 2}}
	plain.Wrap(doc, 200, 1000)
	if err := plain.Draw(doc, 20, top); err != nil {
		t.Fatal(err)
	}

	rl := &Paragraph{Spans: []pdf.RichSpan{{Text: "baseline", FontName: "regular"}}, Style: ParagraphStyle{FontSize: size, Leading: size + 2, FontSizeBaseline: true}}
	rl.Wrap(doc, 200, 1000)
	if err := rl.Draw(doc, 20, top); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	ys := baselines(t, doc, buf.Bytes(), size)
	if len(ys) != 3 {
		t.Fatalf("baselines = %v, want 3 (ref, plain spans, FontSizeBaseline spans)", ys)
	}
	ref, got, withOpt := ys[0], ys[1], ys[2]
	if math.Abs(got-ref) > 1e-6 {
		t.Errorf("spans without FontSizeBaseline: baseline %v, want unchanged (ref %v)", got, ref)
	}
	if math.Abs(withOpt-(top+size)) > 1e-6 {
		t.Errorf("spans with FontSizeBaseline: baseline %v, want top+size %v", withOpt, top+size)
	}
}

// A line LineShrink finds wider than its width (ws != 0 — here with
// SplitLongWords, a long word whose first character does not even fit after
// the line's last space, so the line ends on that space and WriteLineSpaced
// shrinks it) still moves to top+FontSize under FontSizeBaseline: the shift
// is added to lineY once, before WriteLineSpaced splits the line into its
// per-space segments, so every segment's baseline lands there — not only the
// first. Catches a baseline-only side path (like the former
// writeBaselineLine) that forgets the shrink branch.
func TestParagraphFontSizeBaseline_Shrink(t *testing.T) {
	doc := newDocConfig(t, pdf.Config{PageSize: pdf.PageSizeA4, SplitLongWords: true})
	doc.AddPage()
	const size, top = 10.0, 100.0
	if err := doc.SetFont("regular", size); err != nil {
		t.Fatal(err)
	}
	head := "Utilise le dossier"
	hw, err := doc.MeasureText(head)
	if err != nil {
		t.Fatal(err)
	}
	sw, err := doc.MeasureText(" ")
	if err != nil {
		t.Fatal(err)
	}
	width := hw + sw/2 // the trailing space fits only half: no room for a character after it

	p := &Paragraph{Text: head + " " + strings.Repeat("d", 40),
		Style: ParagraphStyle{FontName: "regular", FontSize: size, Leading: size + 2, FontSizeBaseline: true}}
	p.Wrap(doc, width, 1000)
	if len(p.lines) < 2 || p.lines[0] != head+" " {
		t.Fatalf("lines = %q, want %q first (shrunk, not split onto its own line)", p.lines, head+" ")
	}
	if lw, ws, err := doc.LineShrink(p.lines[0], width); err != nil || ws == 0 {
		t.Fatalf("LineShrink(%q) = %v, %v, %v, want a nonzero shrink", p.lines[0], lw, ws, err)
	}
	if err := p.Draw(doc, 20, top); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	ys := baselines(t, doc, buf.Bytes(), size)
	// WriteLineSpaced draws line 0 as one WriteLine per space plus the final
	// word: as many segments as spaces in the trimmed line, plus one. The
	// paragraph's later lines (the split long word) are drawn too, each one
	// leading further down — expected, and not what this test checks.
	segments := strings.Count(strings.TrimSuffix(p.lines[0], " "), " ") + 1
	if len(ys) < segments {
		t.Fatalf("baselines = %v, want at least %d segments for line 0 (%q)", ys, segments, p.lines[0])
	}
	for i := range segments {
		if math.Abs(ys[i]-(top+size)) > 1e-6 {
			t.Errorf("shrunk-line segment %d: baseline %v, want top+size %v", i, ys[i], top+size)
		}
	}
}
