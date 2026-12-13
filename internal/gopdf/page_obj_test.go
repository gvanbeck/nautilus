package gopdf

import (
	"bytes"
	"strings"
	"testing"
)

// A page without a content stream (nothing drawn on it) gets no /Contents
// key: an empty value is a malformed dictionary, and poppler then shows the
// next page's content on it.
func TestPageObjWrite_NoContents(t *testing.T) {
	for _, c := range []struct {
		contents string
		want     bool
	}{{"", false}, {" 8 0 R ", true}} {
		p := &PageObj{Contents: c.contents, ResourcesRelate: "4 0 R"}
		var b bytes.Buffer
		if err := p.write(&b, 1); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(b.String(), "/Contents"); got != c.want {
			t.Errorf("contents %q: /Contents present %v, want %v:\n%s", c.contents, got, c.want, b.String())
		}
	}
}
