package pdf

import "testing"

// shrinkDoc returns a document with the system font active at 10 pt and the
// given SpaceShrinkage.
func shrinkDoc(t *testing.T, shrink float64) *Document {
	t.Helper()
	doc, err := New(Config{PageSize: PageSizeA4, SpaceShrinkage: shrink})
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

// With SpaceShrinkage a line may overrun the width by that fraction of each
// space on it, as reportlab's rl_config.spaceShrinkage: a line just too wide
// for the width stays one line, a clearly too wide one still wraps.
func TestSpaceShrinkage(t *testing.T) {
	text := "een twee drie vier vijf"
	plain := shrinkDoc(t, 0)
	full, err := plain.MeasureText(text)
	if err != nil {
		t.Fatal(err)
	}
	space, err := plain.MeasureText(" ")
	if err != nil {
		t.Fatal(err)
	}
	// Four spaces: 5% of them is 0.2 space; overrun by 0.1 space.
	width := full - 0.1*space
	for _, tc := range []struct {
		shrink float64
		width  float64
		lines  int
	}{
		{0, width, 2},
		{0.05, width, 1},
		{0.05, full - 0.3*space, 2},
	} {
		doc := shrinkDoc(t, tc.shrink)
		lines, err := doc.WrapLine(text, tc.width)
		if err != nil {
			t.Fatal(err)
		}
		spans, err := doc.WrapSpans([]RichSpan{{Text: "een twee "}, {Text: "drie vier vijf"}}, tc.width, 10, "regular")
		if err != nil {
			t.Fatal(err)
		}
		if len(lines) != tc.lines || len(spans) != tc.lines {
			t.Errorf("shrink %v, width %.2f of %.2f: %d lines, %d span lines, want %d",
				tc.shrink, tc.width, full, len(lines), len(spans), tc.lines)
		}
	}
	if _, err := New(Config{SpaceShrinkage: -1}); err == nil {
		t.Error("negative SpaceShrinkage accepted")
	}
}
