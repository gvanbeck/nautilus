package pdf

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// setResolver knows a fixed set of clusters, all drawn from one PNG.
type setResolver struct {
	path  string
	known map[string]bool
}

func (r setResolver) Resolve(cluster string) (string, bool) {
	return r.path, r.known[cluster]
}

// With EmojiTextFallback an unknown cluster is split as emojipy matches text:
// the longest known run from each position is an image, any other rune is
// text (❤ + U+FE0F: image + text; 🦔 and #️⃣ wholly text; 👨‍🏫: two images
// with the joiner as text).
func TestEmojiTextFallback(t *testing.T) {
	png := filepath.Join(t.TempDir(), "e.png")
	if err := os.WriteFile(png, onePixelPNG(t), 0o644); err != nil {
		t.Fatal(err)
	}
	res := setResolver{png, map[string]bool{"❤": true, "👨": true, "🏫": true, "#⃣": true}}
	doc, err := New(Config{PageSize: PageSizeA4, EmojiResolver: res, EmojiTextFallback: true})
	if err != nil {
		t.Fatal(err)
	}
	type piece struct {
		Text  string
		Image bool
	}
	for cluster, want := range map[string][]piece{
		"❤️":       {{"❤", true}, {"️", false}},
		"🦔":             {{"🦔", false}},
		"#️⃣": {{"#️⃣", false}},
		"👨‍🏫":      {{"👨", true}, {"‍", false}, {"🏫", true}},
	} {
		var got []piece
		for _, p := range doc.emojiPieces(cluster) {
			got = append(got, piece{p.text, p.path != ""})
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v, want %+v", cluster, got, want)
		}
	}
}
