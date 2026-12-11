package pdf

import (
	"math/rand"
	"strings"
	"testing"
)

// truncateReference is truncateLine as it was: measure the line, then each
// shorter prefix, until one fits.
func (t *Table) truncateReference(line string, maxW float64) string {
	r := []rune(line)
	for len(r) > 0 {
		if w, err := t.doc.measureWord(string(r)); err == nil && w <= maxW {
			break
		}
		r = r[:len(r)-1]
	}
	return string(r)
}

// truncateLine keeps the prefix the rune-by-rune search kept, also with
// characters the font lacks, invalid UTF-8 and emoji.
func TestTruncateLineMatchesReference(t *testing.T) {
	doc := newTestTableDoc(t)
	tbl := doc.NewTable(simpleTableCfg())
	pieces := []string{"a", "W", "i", " ", "é", "東", " ", "—", "€", "1", "#", "\xff", "👍", "❤️", "Ω", "ﬁ"}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 3000; i++ {
		var b strings.Builder
		for n := r.Intn(40); n >= 0; n-- {
			b.WriteString(pieces[r.Intn(len(pieces))])
		}
		line := b.String()
		size := []float64{6, 9, 12}[i%3]
		if err := doc.SetFont("regular", size); err != nil {
			t.Fatal(err)
		}
		maxW := r.Float64() * 200
		if got, want := tbl.truncateLine(line, maxW), tbl.truncateReference(line, maxW); got != want {
			t.Fatalf("truncateLine(%q, %g) = %q, want %q", line, maxW, got, want)
		}
	}
}

func BenchmarkTruncateLine(b *testing.B) {
	doc := newBenchDoc(b)
	doc.AddPage()
	if err := doc.SetFont("regular", 9); err != nil {
		b.Fatal(err)
	}
	tbl := doc.NewTable(simpleTableCfg())
	line := strings.Repeat(benchText+" ", 3)
	b.ReportAllocs()
	for b.Loop() {
		tbl.truncateLine(line, 80)
	}
}
