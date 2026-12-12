package pdf

import (
	"bytes"
	"regexp"
	"strconv"
	"testing"
)

// A character the font lacks is drawn as glyph 0 (.notdef) and, as in
// ReportLab, gets no ToUnicode entry: one rune for every missing character
// would put a wrong one in the extracted text. The bfrange count matches its
// entries.
func TestToUnicode_NoNotdef(t *testing.T) {
	doc, err := New(Config{PageSize: PageSizeA4})
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.RegisterFont("regular", systemFont(t)); err != nil {
		t.Fatal(err)
	}
	if err := doc.SetFont("regular", 10); err != nil {
		t.Fatal(err)
	}
	doc.AddPage()
	if _, err := doc.WriteLine("abc", 20, 20); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	streams := inflatedStreams(buf.Bytes())
	all := append(streams, buf.Bytes()...)
	m := regexp.MustCompile(`(\d+) beginbfrange\n((?:<[0-9A-F]+><[0-9A-F]+><[0-9A-F]+>\n)*)endbfrange`).FindSubmatch(all)
	if m == nil {
		t.Fatal("no ToUnicode bfrange found")
	}
	entries := regexp.MustCompile(`<([0-9A-F]+)><[0-9A-F]+><([0-9A-F]+)>`).FindAllSubmatch(m[2], -1)
	if n, _ := strconv.Atoi(string(m[1])); n != len(entries) {
		t.Errorf("bfrange count %d, %d entries", n, len(entries))
	}
	for _, e := range entries {
		if string(e[1]) == "0000" {
			t.Errorf("glyph 0 mapped to %s", e[2])
		}
	}
}
