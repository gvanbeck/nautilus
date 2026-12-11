package emoji

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/forPelevin/gomoji"
	"github.com/rivo/uniseg"
)

// splitReference is Split as it was before the fast path: every grapheme
// cluster through uniseg.Graphemes. Split must return the same segments.
func splitReference(s string) []Segment {
	var segments []Segment
	var buf strings.Builder
	currentKind := KindText
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		cluster := g.Str()
		kind := KindText
		if couldBeEmoji(cluster) && gomoji.ContainsEmoji(cluster) {
			kind = KindEmoji
		}
		if (kind != currentKind || kind == KindEmoji) && buf.Len() > 0 {
			segments = append(segments, Segment{Kind: currentKind, Value: buf.String()})
			buf.Reset()
		}
		currentKind = kind
		buf.WriteString(cluster)
	}
	if buf.Len() > 0 {
		segments = append(segments, Segment{Kind: currentKind, Value: buf.String()})
	}
	return segments
}

// splitPieces are the runes and sequences that make grapheme clustering and
// emoji detection hard: keycaps, ZWJ sequences, skin tones, flags, tags,
// variation selectors, combining marks, CR LF, Hangul jamo, invalid UTF-8,
// and symbols in the emoji ranges that are not emoji.
var splitPieces = []string{
	"a", "Z", " ", " ", "\r", "\n", "\r\n", "#", "*", "0", "7", "⃣", "️", "︎",
	"1️⃣", "#⃣", "*️", "9́", "é", "́", "‍", "‌",
	"😀", "👍", "🏼", "👨", "👩", "👧", "👨‍👩‍👧", "🏳️‍🌈", "🇧🇪", "🇧", "🇪",
	"🏴\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f", "\U000e0067",
	"©", "®", "™", "€", "—", "…", "→", "☺", "☺️", "❤", "❤️", "✓", "〒", "㊗", "東京",
	"é", "ß", "Ω", "ع", "ש", "ᄀ", "ᅡ", "ᆨ", "각", "\xff", "\xe2\x82", "🪿", "🫠",
}

func TestSplitMatchesReference(t *testing.T) {
	fixed := []string{
		"", "plain ascii text", "naïve café — 10 €", "Hello 👋 World", "😀😂🎉", "1️⃣2️⃣#️⃣*️⃣",
		"👨‍👩‍👧 family", "flags 🇧🇪🇳🇱", "x́̂y", "9́", "#⃣", "a\r\nb",
		"東京 ㊗ 〒", "\xff\xfe broken", "©®™", "❤️❤", "👍🏼👍🏿",
	}
	for _, s := range fixed {
		if got, want := Split(s), splitReference(s); !reflect.DeepEqual(got, want) {
			t.Errorf("Split(%q) = %+v, want %+v", s, got, want)
		}
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 20000; i++ {
		var b strings.Builder
		for n := r.Intn(12); n >= 0; n-- {
			b.WriteString(splitPieces[r.Intn(len(splitPieces))])
		}
		s := b.String()
		if got, want := Split(s), splitReference(s); !reflect.DeepEqual(got, want) {
			t.Fatalf("Split(%q) = %+v, want %+v", s, got, want)
		}
	}
}

func FuzzSplit(f *testing.F) {
	for _, p := range splitPieces {
		f.Add(p + " x " + p)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := Split(s), splitReference(s); !reflect.DeepEqual(got, want) {
			t.Fatalf("Split(%q) = %+v, want %+v", s, got, want)
		}
	})
}

func BenchmarkSplit(b *testing.B) {
	for name, s := range map[string]string{
		"ascii":  "Developed at Google, Go combines the simplicity of scripting",
		"latin1": "Développé chez Google, naïve café et crème brûlée",
		"emoji":  "Hello 👋 World 👍🏼 and 👨‍👩‍👧 with ❤️",
	} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				Split(s)
			}
		})
	}
}
