package layout

import (
	"bytes"
	"compress/zlib"
	"io"
	"math"
	"regexp"
	"strconv"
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
// for Document.WriteLine (Cell) and Document.WriteBaseline (Text) alike —
// both go through the same cacheContentText.write, so the same pattern
// matches either source.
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
// exactly top + FontSize, as ReportLab's Paragraph draws it by default,
// Document.WriteBaseline, used directly instead of WriteLineSpaced. This
// catches both a no-op implementation (third baseline would equal the
// second) and a wrong offset (third baseline would not equal top+size).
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
