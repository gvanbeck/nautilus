package pdf

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// partsResolver knows 👨 and 🏫 but not the ZWJ sequence 👨‍🏫, as a set
// without ZWJ sequences (emojipy's).
type partsResolver struct{ path string }

func (r partsResolver) Resolve(cluster string) (string, bool) {
	if cluster == "👨" || cluster == "🏫" {
		return r.path, true
	}
	return "", false
}

// An unresolved ZWJ sequence is drawn as its parts, each resolved on its own
// with the joiner as text between them; another unresolved emoji is not
// drawn and measures as a square, as before.
func TestEmojiFallback(t *testing.T) {
	png := filepath.Join(t.TempDir(), "e.png")
	if err := os.WriteFile(png, onePixelPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := New(Config{PageSize: PageSizeA4, EmojiResolver: partsResolver{png}})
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
	zwj, _ := doc.pdf.MeasureTextWidth("‍")
	w, err := doc.measureWord("👨‍🏫")
	if err != nil || math.Abs(w-(10+zwj+10)) > 1e-9 {
		t.Errorf("width = %v %v, want 10 + joiner + 10", w, err)
	}
	if w, _ := doc.measureWord("🦔"); w != 10 {
		t.Errorf("unresolved emoji width = %v, want the font size", w)
	}
	end, err := doc.WriteLine("a👨‍🏫b", 20, 20)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := doc.pdf.MeasureTextWidth("a")
	b, _ := doc.pdf.MeasureTextWidth("b")
	if math.Abs(end-(20+a+10+zwj+10+b)) > 1e-6 {
		t.Errorf("WriteLine ends at %v, want %v", end, 20+a+10+zwj+10+b)
	}
	var buf bytes.Buffer
	if err := doc.Output(&buf); err != nil {
		t.Fatal(err)
	}
	// One image object, drawn twice.
	if n := bytes.Count(buf.Bytes(), []byte("/Subtype /Image")); n != 1 {
		t.Errorf("%d image objects, want 1", n)
	}
}
