package pdf

import (
	"bytes"
	"strings"
	"testing"
)

// spanDoc returns a document with the system font registered as "regular" and
// "other", active at 10 pt.
func spanDoc(t *testing.T) *Document {
	t.Helper()
	doc, err := New(Config{PageSize: PageSizeA4})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"regular", "other"} {
		if err := doc.RegisterFont(name, systemFont(t)); err != nil {
			t.Fatal(err)
		}
	}
	if err := doc.SetFont("regular", 10); err != nil {
		t.Fatal(err)
	}
	return doc
}

// lineText joins the runs of one WrapSpans line.
func lineText(line []RichSpan) string {
	var b strings.Builder
	for _, r := range line {
		b.WriteString(r.Text)
	}
	return b.String()
}

// Whitespace keeps the style of the span it is in, as reportlab keeps it with
// its fragment: "a<i> </i>b" draws the space on its own in the other font.
func TestWrapSpans_SpaceKeepsItsStyle(t *testing.T) {
	doc := spanDoc(t)
	lines, err := doc.WrapSpans([]RichSpan{{Text: "facilement."}, {Text: " ", FontName: "other"}, {Text: "Nous"}}, 1000, 10, "regular")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || len(lines[0]) != 3 || lines[0][1].Text != " " || lines[0][1].FontName != "other" || lines[0][2].Text != "Nous" {
		t.Errorf("lines = %+v, want \"facilement.\", \" \" in other, \"Nous\"", lines)
	}
}

// A style change inside a word, or before punctuation, adds no space: only
// whitespace in the text separates words, as in a reportlab Paragraph.
func TestWrapSpans_GlueAcrossSpans(t *testing.T) {
	doc := spanDoc(t)
	lines, err := doc.WrapSpans([]RichSpan{
		{Text: "Let op", FontName: "other"}, {Text: ": vet"}, {Text: "ge", FontName: "other"}, {Text: "drukt", Underline: true},
		{Text: " en "}, {Text: "los", FontName: "other"},
	}, 1000, 10, "regular")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lineText(lines[0]) != "Let op: vetgedrukt en los" {
		t.Fatalf("lines = %+v", lines)
	}
	l := lines[0]
	if l[0].FontName != "other" || l[1].FontName != "regular" || l[1].Text != ": vet" {
		t.Errorf("runs = %+v", l)
	}
	// The space before "los" is in the regular span: it stays there.
	if last, prev := l[len(l)-1], l[len(l)-2]; last.Text != "los" || last.FontName != "other" || !strings.HasSuffix(prev.Text, "en ") || prev.FontName != "regular" {
		t.Errorf("last runs = %+v %+v, want \"… en \" in regular and \"los\" in other", prev, last)
	}
	var underlined []string
	for _, r := range l {
		if r.Underline {
			underlined = append(underlined, r.Text)
		}
	}
	if len(underlined) != 1 || underlined[0] != "drukt" {
		t.Errorf("underlined runs = %q", underlined)
	}
}

// One font across the spans wraps exactly like WrapLine on the joined text;
// explicit newlines are paragraph breaks, also inside a span.
func TestWrapSpans_LikeWrapLine(t *testing.T) {
	doc := spanDoc(t)
	text := "De toets ging wat moeilijk voor jou. Oefen de woordenschat goed en oefen zeker nog op het schrijven."
	want, err := doc.WrapLine(text, 120)
	if err != nil {
		t.Fatal(err)
	}
	got, err := doc.WrapSpans([]RichSpan{{Text: text[:30]}, {Text: text[30:]}}, 120, 10, "regular")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("%d lines, want %d", len(got), len(want))
	}
	for i := range want {
		if lineText(got[i]) != want[i] {
			t.Errorf("line %d = %q, want %q", i, lineText(got[i]), want[i])
		}
	}
	breaks, err := doc.WrapSpans([]RichSpan{{Text: "a\n\nb"}, {Text: "c\n"}}, 120, 10, "regular")
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, l := range breaks {
		texts = append(texts, lineText(l))
	}
	if strings.Join(texts, "|") != "a||bc|" {
		t.Errorf("lines = %q, want a, \"\", bc, \"\"", texts)
	}
}

// An underlined span draws more than the same span without underline.
func TestRenderCellSpans_Underline(t *testing.T) {
	render := func(underline bool) int {
		doc := spanDoc(t)
		doc.AddPage()
		tbl := doc.NewTable(TableConfig{X: 20, Y: 20, ColWidths: []float64{200}, DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
		tbl.AddRow(Row{Cells: []Cell{{Spans: []RichSpan{{Text: "niet"}, {Text: " wel", Underline: underline}}}}})
		if err := tbl.Draw(); err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := doc.Output(&buf); err != nil {
			t.Fatal(err)
		}
		return buf.Len()
	}
	if with, without := render(true), render(false); with <= without {
		t.Errorf("no underline drawn: %d bytes with, %d without", with, without)
	}
}

// SplitRow splits a span cell at a line boundary like a text cell: the runs
// keep their fonts, and head and tail together hold every line.
func TestSplitRow_Spans(t *testing.T) {
	doc := spanDoc(t)
	var spans []RichSpan
	for i := range 40 {
		font := "regular"
		if i%2 == 1 {
			font = "other"
		}
		spans = append(spans, RichSpan{Text: "regel\n", FontName: font})
	}
	spans[len(spans)-1].Text = "regel"
	tbl := doc.NewTable(TableConfig{ColWidths: []float64{200, 100}, DefaultCellStyle: CellStyle{FontName: "regular", FontSize: 10}})
	tbl.AddRow(Row{SplitInRow: true, Cells: []Cell{{Spans: spans}, {Text: "kort"}}})
	prep, err := tbl.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	head, tail, ok := prep.SplitRow(0, 100)
	if !ok {
		t.Fatal("not split")
	}
	if err := doc.SetFont("regular", 10); err != nil {
		t.Fatal(err)
	}
	hl, err := doc.WrapSpans(head.rows[0].Cells[0].Spans, 196, 10, "regular")
	if err != nil {
		t.Fatal(err)
	}
	tl, err := doc.WrapSpans(tail.rows[0].Cells[0].Spans, 196, 10, "regular")
	if err != nil {
		t.Fatal(err)
	}
	if len(hl)+len(tl) != 40 || float64(len(hl))*doc.lineHeight() > 100 {
		t.Errorf("lines: head %d, tail %d", len(hl), len(tl))
	}
	if hl[1][0].FontName != "other" || tl[0][0].FontName != []string{"regular", "other"}[len(hl)%2] {
		t.Errorf("fonts lost: head %+v, tail %+v", hl[1], tl[0])
	}
	if tail.rows[0].Cells[0].Text != "" || head.rows[0].Cells[1].Text != "kort" {
		t.Errorf("cells: %+v / %+v", head.rows[0].Cells, tail.rows[0].Cells)
	}
}
