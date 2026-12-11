package emoji

import (
	"unicode/utf8"

	"github.com/forPelevin/gomoji"
	"github.com/rivo/uniseg"
)

// SegmentKind identifies the content type of a Segment.
type SegmentKind int

const (
	// KindText represents a run of plain Unicode text (no emoji).
	KindText SegmentKind = iota

	// KindEmoji represents a single emoji grapheme cluster.
	// The cluster may span multiple Unicode codepoints (e.g. skin-tone
	// modifiers or zero-width-joiner sequences such as 👨‍👩‍👧).
	KindEmoji
)

// Segment is a contiguous run of either plain text or a single emoji.
type Segment struct {
	// Kind indicates whether this segment is plain text or an emoji.
	Kind SegmentKind

	// Value is the raw UTF-8 string for this segment.
	// For KindEmoji it contains the full grapheme cluster including any
	// combining codepoints (modifiers, ZWJ, variation selectors).
	Value string
}

// Split breaks s into a slice of Segment values by iterating over Unicode
// grapheme clusters.  Adjacent text clusters are merged into a single
// Segment; every emoji cluster is a Segment of its own, so that a resolver
// sees one emoji at a time and each one is measured and drawn separately.
//
// The function correctly handles:
//   - Multi-codepoint emoji sequences joined by U+200D (ZWJ): 👨‍👩‍👧
//   - Skin-tone modifier sequences: 👍🏼
//   - Variation-selector sequences: ❤️
//   - Keycap sequences: 1️⃣
//   - Standard ASCII and Unicode text
func Split(s string) []Segment {
	if !MayContainEmoji(s) {
		if s == "" {
			return nil
		}
		return []Segment{{Kind: KindText, Value: s}}
	}

	var segments []Segment
	start, pos := 0, 0 // the pending text run is s[start:pos]
	state := -1
	for rest := s; rest != ""; {
		var cluster string
		// FirstGraphemeClusterInString finds only grapheme boundaries;
		// uniseg.Graphemes also works out word, sentence and line breaks
		// for every cluster, which cost several times as much.
		cluster, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
		if couldBeEmoji(cluster) && gomoji.ContainsEmoji(cluster) {
			if pos > start {
				segments = append(segments, Segment{Kind: KindText, Value: s[start:pos]})
			}
			segments = append(segments, Segment{Kind: KindEmoji, Value: cluster})
			start = pos + len(cluster)
		}
		pos += len(cluster)
	}
	if pos > start {
		segments = append(segments, Segment{Kind: KindText, Value: s[start:pos]})
	}
	return segments
}

// MayContainEmoji reports whether Split could find an emoji in s: whether a
// grapheme cluster of s can pass couldBeEmoji, having a rune in an emoji
// range, or a '#', '*' or digit followed by a non-ASCII rune (the start of a
// keycap sequence; an ASCII rune never extends a cluster). When it reports
// false, s and every prefix of s are a single text segment, which is the
// case for most text; Split then skips the grapheme scan.
func MayContainEmoji(s string) bool {
	keycapBase := false
	for _, r := range s {
		if r >= 0x80 && (keycapBase || inEmojiRange(r)) {
			return true
		}
		keycapBase = r == '#' || r == '*' || (r >= '0' && r <= '9')
	}
	return false
}

// couldBeEmoji is a fast pre-check that returns false when the first rune of
// cluster is definitely not an emoji.  It checks common emoji Unicode ranges
// to short-circuit the more expensive gomoji.ContainsEmoji call for plain
// ASCII and most ordinary text.
func couldBeEmoji(cluster string) bool {
	r, _ := utf8.DecodeRuneInString(cluster)
	if r == utf8.RuneError {
		return false
	}
	// Fast reject: plain ASCII printable text (and control chars) below
	// the handful of ASCII-range emoji codepoints.
	// Known ASCII-range emoji: #(0x23), *(0x2A), 0-9 (0x30-0x39) — these
	// only become emoji when followed by U+FE0F U+20E3 (keycap sequence),
	// but the grapheme cluster will contain those extra runes, so len > 1.
	if r < 0x80 {
		if len(cluster) > 1 && (r == '#' || r == '*' || (r >= '0' && r <= '9')) {
			return true
		}
		return false
	}
	// Common emoji ranges (non-exhaustive but covers the vast majority):
	//   U+00A9, U+00AE                 — © ®
	//   U+200D                         — ZWJ (shouldn't appear alone but be safe)
	//   U+203C - U+3299                — misc symbols
	//   U+FE0F                         — variation selector
	//   U+1F000 - U+1FAFF              — main emoji blocks
	//   U+E0020 - U+E007F              — tag sequences
	return inEmojiRange(r)
}

// inEmojiRange reports whether a non-ASCII rune lies in one of the ranges
// listed in couldBeEmoji.
func inEmojiRange(r rune) bool {
	return r == 0xA9 || r == 0xAE ||
		(r >= 0x200D && r <= 0x3299) ||
		(r >= 0xFE00 && r <= 0xFE0F) ||
		(r >= 0x1F000 && r <= 0x1FAFF) ||
		(r >= 0xE0020 && r <= 0xE007F)
}
