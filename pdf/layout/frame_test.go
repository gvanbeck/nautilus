package layout

import "testing"

// Like ReportLab's Frame._add (y < p - _FUZZ), a flowable that overshoots
// the remaining height by at most 1e-6 pt still fits: a 3 mm spacer in
// exactly 3 mm of room that float sums leave a hair short stays on the page.
func TestFrame_AddFuzz(t *testing.T) {
	doc := newDoc(t)
	for _, c := range []struct {
		over float64
		want bool
	}{{0, true}, {1e-9, true}, {9e-7, true}, {2e-6, false}} {
		f := &LayoutFrame{Width: 100, Height: 50}
		f.reset()
		ok, err := f.add(&Spacer{Height: 50 + c.over}, doc)
		if err != nil {
			t.Fatal(err)
		}
		if ok != c.want {
			t.Errorf("over %g: fits %v, want %v", c.over, ok, c.want)
		}
	}
}
