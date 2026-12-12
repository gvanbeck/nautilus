package pdf

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/gvanbeck/nautilus/pdf/emoji"
	"github.com/gvanbeck/nautilus/pdf/rtl"
	"github.com/gvanbeck/nautilus/internal/gopdf"
)

// WriteLine renders text on a single line starting at (x, y).
//
// The text may contain any Unicode characters including emoji.  Emoji
// grapheme clusters are replaced with PNG images when an EmojiResolver is
// configured; otherwise they are silently skipped.
//
// Returns the X coordinate immediately after the last rendered element,
// which can be used to continue writing on the same line.
//
func (d *Document) WriteLine(text string, x, y float64) (float64, error) {
	segments := emoji.Split(text)
	currentX := x

	for _, seg := range segments {
		var err error
		switch seg.Kind {
		case emoji.KindText:
			currentX, err = d.renderText(seg.Value, currentX, y)
		case emoji.KindEmoji:
			currentX, err = d.renderEmoji(seg.Value, currentX, y)
		}
		if err != nil {
			return currentX, err
		}
	}

	return currentX, nil
}

// LineShrink returns the natural width lw of a wrapped line and ws, by how
// much each of its spaces shrinks when the line is wider than width: as
// reportlab draws a line with negative extra space (_leftDrawParaLine:
// setWordSpace(extraspace / nSpaces), a no-break space counted as a space).
// ws is 0 when the line fits or has no space between words. Such a line
// comes from SpaceShrinkage, or from SplitLongWords when no character of the
// long word fits after the line's last space: that space ends the line, counts
// in its width, but is no gap (reportlab keeps no empty word).
func (d *Document) LineShrink(line string, width float64) (lw, ws float64, err error) {
	lw, err = d.measureWord(line)
	if err != nil {
		return 0, 0, err
	}
	words := strings.TrimSuffix(line, " ")
	n := strings.Count(words, " ") + strings.Count(words, "\u00a0")
	if width-lw > -1e-8 || n == 0 {
		return lw, 0, nil
	}
	return lw, (width - lw) / float64(n), nil
}

// WriteLineSpaced draws line from x as WriteLine, with ws added after every
// space and no-break space between words (a negative ws shrinks them, see
// LineShrink); a space that ends the line is not drawn. Returns the X
// coordinate after the line.
func (d *Document) WriteLineSpaced(line string, x, y, ws float64) (float64, error) {
	if ws == 0 {
		return d.WriteLine(line, x, y)
	}
	line = strings.TrimSuffix(line, " ")
	start := 0
	for i, r := range line {
		if r != ' ' && r != '\u00a0' {
			continue
		}
		end := i + len(string(r))
		var err error
		if x, err = d.WriteLine(line[start:end], x, y); err != nil {
			return x, err
		}
		x += ws
		start = end
	}
	return d.WriteLine(line[start:], x, y)
}

// WriteBaseline draws text with its baseline at y, as reportlab's drawString
// does; WriteLine takes the top of the line instead. Emoji are not resolved.
func (d *Document) WriteBaseline(text string, x, y float64) error {
	if text == "" {
		return nil
	}
	d.pdf.SetX(x)
	d.pdf.SetY(y)
	if err := d.pdf.Text(text); err != nil {
		return fmt.Errorf("pdf: write baseline %q: %w", text, err)
	}
	return nil
}

// WriteText renders text with automatic word wrapping within maxWidth points.
//
// Explicit newline characters (\n) are always honoured.  Long lines are broken
// at word boundaries (spaces).  The Y position is advanced by one line height
// after each rendered line.
//
// Returns the Y coordinate immediately below the last rendered line.  This
// value can be used to continue writing content below the text block.
//
// When maxWidth is 0 or negative, no wrapping is applied and the text is
// rendered as-is (newlines still apply).
func (d *Document) WriteText(text string, x, y, maxWidth float64) (float64, error) {
	// Honour explicit newlines first.
	paragraphs := strings.Split(text, "\n")
	currentY := y

	for _, para := range paragraphs {
		lines, err := d.wrapLine(para, maxWidth)
		if err != nil {
			return currentY, err
		}
		for _, line := range lines {
			if _, err := d.WriteLine(line, x, currentY); err != nil {
				return currentY, err
			}
			currentY += d.lineHeight()
		}
	}

	return currentY, nil
}

// measureWord returns the width in points of word, accounting for any emoji
// segments within the word.  Each emoji is assumed to be a square with side
// equal to the current font size.
func (d *Document) measureWord(word string) (float64, error) {
	segments := emoji.Split(word)
	total := 0.0

	for _, seg := range segments {
		switch seg.Kind {
		case emoji.KindText:
			w, err := d.pdf.MeasureTextWidth(seg.Value)
			if err != nil {
				return 0, fmt.Errorf("pdf: measure word %q: %w", word, err)
			}
			total += w
		case emoji.KindEmoji:
			// Emoji are rendered as squares sized to the current font size.
			if d.resolver == nil {
				total += d.fontSize
				continue
			}
			for _, p := range d.emojiPieces(seg.Value) {
				if p.path != "" || p.skip {
					total += d.fontSize
					continue
				}
				w, err := d.pdf.MeasureTextWidth(p.text)
				if err != nil {
					return 0, fmt.Errorf("pdf: measure word %q: %w", word, err)
				}
				total += w
			}
		}
	}

	return total, nil
}

// emojiPiece is part of an emoji cluster as it is drawn: an image (path),
// text, or nothing (skip: an emoji without an image, measured as a square).
type emojiPiece struct {
	text, path string
	skip       bool
}

// emojiPieces: a cluster the resolver knows is one image; an unknown ZWJ
// sequence is its parts, each resolved on its own, with the joiner as text
// between them (as a renderer whose set has no ZWJ sequences, e.g. emojipy);
// any other unknown cluster is skipped.
func (d *Document) emojiPieces(cluster string) []emojiPiece {
	if p, ok := d.resolver.Resolve(cluster); ok {
		return []emojiPiece{{text: cluster, path: p}}
	}
	if d.emojiTextFallbk {
		return d.emojiRuns(cluster)
	}
	if !strings.Contains(cluster, "\u200d") {
		return []emojiPiece{{text: cluster, skip: true}}
	}
	var out []emojiPiece
	for i, part := range strings.Split(cluster, "\u200d") {
		if i > 0 {
			out = append(out, emojiPiece{text: "\u200d"})
		}
		if part != "" {
			out = append(out, d.emojiPieces(part)...)
		}
	}
	return out
}

// knowsNoEmoji is an EmojiResolver without any emoji.
type knowsNoEmoji struct{}

func (knowsNoEmoji) Resolve(string) (string, bool) { return "", false }

// withoutEmoji, when on, makes every emoji text until the returned function
// restores the resolver (CellStyle.NoEmoji): a resolver without emoji and
// EmojiTextFallback, so each rune is measured and drawn in the font.
func (d *Document) withoutEmoji(on bool) func() {
	if !on || d.resolver == nil {
		return func() {}
	}
	res, fb := d.resolver, d.emojiTextFallbk
	d.resolver, d.emojiTextFallbk = knowsNoEmoji{}, true
	return func() { d.resolver, d.emojiTextFallbk = res, fb }
}

// emojiRuns splits a cluster the resolver does not know whole as emojipy
// matches text (Config.EmojiTextFallback): from each position the longest run
// of runes the resolver knows is an image; a rune that starts no such run is
// text.
func (d *Document) emojiRuns(cluster string) []emojiPiece {
	r := []rune(cluster)
	var out []emojiPiece
	var text []rune
	for i := 0; i < len(r); {
		j := len(r)
		for ; j > i; j-- {
			if p, ok := d.resolver.Resolve(string(r[i:j])); ok {
				if len(text) > 0 {
					out = append(out, emojiPiece{text: string(text)})
					text = nil
				}
				out = append(out, emojiPiece{text: string(r[i:j]), path: p})
				break
			}
		}
		if j > i {
			i = j
			continue
		}
		text = append(text, r[i])
		i++
	}
	if len(text) > 0 {
		out = append(out, emojiPiece{text: string(text)})
	}
	return out
}

// isBreakSpace reports whether r separates words for wrapping: Unicode
// white space except the no-break space, as reportlab (its _wsc).
func isBreakSpace(r rune) bool { return r != '\u00a0' && unicode.IsSpace(r) }

// wrapLine splits a single line of text (no newlines) into a slice of lines
// that each fit within maxWidth.  When maxWidth is 0 or negative, the
// original text is returned unchanged.  Words are separated by white space
// other than the no-break space; with SplitLongWords a word wider than
// maxWidth is split by character.
func (d *Document) wrapLine(text string, maxWidth float64) ([]string, error) {
	return d.wrapLineFrags(text, maxWidth, false)
}

// wrapLineFrags is wrapLine; with frags the text stands for a ReportLab
// paragraph of several fragments (CellStyle.FragParagraph), where an empty
// first piece of a split long word does not end the line with its space.
func (d *Document) wrapLineFrags(text string, maxWidth float64, frags bool) ([]string, error) {
	if maxWidth <= 0 || text == "" {
		return []string{text}, nil
	}

	words := strings.FieldsFunc(text, isBreakSpace)
	if len(words) == 0 {
		return []string{""}, nil
	}

	spaceWidth, err := d.pdf.MeasureTextWidth(" ")
	if err != nil {
		return nil, fmt.Errorf("pdf: measure space: %w", err)
	}

	var lines []string
	var currentWords []string
	currentWidth := 0.0
	flush := func() {
		lines = append(lines, strings.Join(currentWords, " "))
		currentWords = currentWords[:0]
		currentWidth = 0
	}
	// place puts a word that is not split any further.
	place := func(word string, wordWidth float64) {
		switch {
		case len(currentWords) == 0:
			// First word on a fresh line — always placed even if it overflows.
			currentWords = append(currentWords, word)
			currentWidth = wordWidth
		case currentWidth+spaceWidth+wordWidth <= maxWidth+d.spaceShrinkage*spaceWidth*float64(len(currentWords)):
			// Word fits on the current line.
			currentWords = append(currentWords, word)
			currentWidth += spaceWidth + wordWidth
		default:
			// Word does not fit — start a new line.
			flush()
			currentWords = append(currentWords, word)
			currentWidth = wordWidth
		}
	}

	for i := 0; i < len(words); i++ {
		word := strings.ReplaceAll(words[i], softHyphen, "")
		wordWidth, err := d.measureWord(word)
		if err != nil {
			return nil, err
		}
		newWidth := wordWidth
		if len(currentWords) > 0 {
			newWidth = currentWidth + spaceWidth + wordWidth
		}
		limit := maxWidth + d.spaceShrinkage*spaceWidth*float64(len(currentWords))
		// A soft hyphen is a break point (reportlab __shysplit__): the
		// longest prefix that still fits with a hyphen ends this line, the
		// rest starts the next one.
		if newWidth > limit && strings.Contains(words[i], softHyphen) {
			base := 0.0
			if len(currentWords) > 0 {
				base = currentWidth + spaceWidth
			}
			left, rest, ok, err := d.softHyphenSplit(words[i], base, limit)
			if err != nil {
				return nil, err
			}
			if ok {
				currentWords = append(currentWords, left+"-")
				flush()
				words = append(words[:i+1], append([]string{rest}, words[i+1:]...)...)
				continue
			}
		}
		if d.splitLongWords && newWidth > limit && wordWidth > maxWidth {
			// The first piece fills the rest of this line, which then ends;
			// the other pieces follow as ordinary words.
			lineWidth := 0.0
			if len(currentWords) > 0 {
				lineWidth = currentWidth + spaceWidth
			}
			pieces, err := d.splitWord(word, lineWidth, maxWidth)
			if err != nil {
				return nil, err
			}
			// An empty first piece stays as a word, as in reportlab: the line
			// then ends with its space and may be wider than maxWidth
			// (LineShrink).
			if pieces[0] != "" || len(currentWords) > 0 && !frags {
				currentWords = append(currentWords, pieces[0])
			}
			flush()
			for _, p := range pieces[1:] {
				pw, err := d.measureWord(p)
				if err != nil {
					return nil, err
				}
				place(p, pw)
			}
			continue
		}
		place(word, wordWidth)
	}

	if len(currentWords) > 0 {
		flush()
	}

	return lines, nil
}

// softHyphen (U+00AD) is not drawn and takes no width; a line may break there,
// with a hyphen.
const softHyphen = "\u00ad"

// softHyphenSplit finds the longest part of word up to a soft hyphen that,
// with a hyphen, fits after base within limit; rest is what follows that soft
// hyphen (with its own soft hyphens).  ok is false when no part fits.
func (d *Document) softHyphenSplit(word string, base, limit float64) (left, rest string, ok bool, err error) {
	hyw, err := d.measureWord("-")
	if err != nil {
		return "", "", false, err
	}
	parts := strings.Split(word, softHyphen)
	for n := len(parts) - 1; n >= 1; n-- {
		left = strings.Join(parts[:n], "")
		w, err := d.measureWord(left)
		if err != nil {
			return "", "", false, err
		}
		if base+w+hyw-1e-8 <= limit {
			return left, strings.Join(parts[n:], softHyphen), true, nil
		}
	}
	return "", "", false, nil
}

// splitWord cuts word by character as reportlab's _splitWord: a piece ends
// where the next character would pass maxWidth, the first measured from
// lineWidth (the rest of the current line, so it may be empty), the others
// from the start of a line.
func (d *Document) splitWord(word string, lineWidth, maxWidth float64) ([]string, error) {
	var pieces []string
	var cur strings.Builder
	for _, r := range word {
		cw, err := d.measureWord(string(r))
		if err != nil {
			return nil, err
		}
		if lineWidth+cw > maxWidth && (cur.Len() > 0 || cw <= maxWidth) {
			pieces = append(pieces, cur.String())
			cur.Reset()
			lineWidth = 0
		}
		cur.WriteRune(r)
		lineWidth += cw
	}
	return append(pieces, cur.String()), nil
}

// WrapLine splits a single line of text (no newlines) into a slice of lines
// that each fit within maxWidth using the current font.
// When maxWidth is 0 or negative the original text is returned unchanged.
// This is the exported version of wrapLine for use by layout packages.
func (d *Document) WrapLine(text string, maxWidth float64) ([]string, error) {
	return d.wrapLine(text, maxWidth)
}

// measureLines counts how many lines text would occupy when wrapped to
// maxWidth using the current font.  Explicit newlines are counted as paragraph
// breaks.  Returns at least 1 even for empty text.
//
// A font must be set before calling this method.
func (d *Document) measureLines(text string, maxWidth float64) (int, error) {
	if text == "" {
		return 1, nil
	}
	total := 0
	for _, para := range strings.Split(text, "\n") {
		lines, err := d.wrapLine(para, maxWidth)
		if err != nil {
			return 0, fmt.Errorf("pdf: measure lines: %w", err)
		}
		if len(lines) == 0 {
			total++ // empty paragraph counts as one blank line
		} else {
			total += len(lines)
		}
	}
	return total, nil
}

// WriteLineRTL renders a single line of right-to-left text with its right
// edge at rightX.
//
// The text must already be in visual (display) order.  Use rtl.Shape before
// calling this method to apply Arabic contextual shaping and BiDi reordering.
//
//	shaped := rtl.Shape("مرحبا بالعالم")
//	doc.WriteLineRTL(shaped, rightEdge, y)
//
// Returns the left-edge X of the rendered text.
func (d *Document) WriteLineRTL(text string, rightX, y float64) (float64, error) {
	w, err := d.MeasureText(text)
	if err != nil {
		return rightX, err
	}
	if _, err := d.WriteLine(text, rightX-w, y); err != nil {
		return rightX - w, err
	}
	return rightX - w, nil
}

// WriteTextRTL renders text with automatic word wrapping for right-to-left
// scripts, right-aligned within maxWidth points to the left of rightX.
//
// The text must be in its original (logical) form — WriteTextRTL calls
// rtl.ShapeOnly and rtl.Reorder internally on each wrapped line so that
// word order across line breaks is preserved correctly.
//
// Explicit newline characters (\n) are treated as paragraph breaks.
//
// Returns the Y coordinate below the last rendered line.
func (d *Document) WriteTextRTL(text string, rightX, y, maxWidth float64) (float64, error) {
	currentY := y
	for _, para := range strings.Split(text, "\n") {
		// Shape Arabic in logical order first, then wrap by width.
		shaped := rtl.ShapeOnly(para)
		lines, err := d.wrapLine(shaped, maxWidth)
		if err != nil {
			return currentY, err
		}
		for _, line := range lines {
			visual := rtl.Reorder(line)
			w, err := d.MeasureText(visual)
			if err != nil {
				return currentY, err
			}
			if _, err := d.WriteLine(visual, rightX-w, currentY); err != nil {
				return currentY, err
			}
			currentY += d.lineHeight()
		}
	}
	return currentY, nil
}

// renderText writes a plain-text string at (x, y) using the current font and
// returns the X position after the text.
func (d *Document) renderText(text string, x, y float64) (float64, error) {
	d.pdf.SetX(x)
	d.pdf.SetY(y)

	if err := d.pdf.Cell(nil, text); err != nil {
		return x, fmt.Errorf("pdf: render text %q: %w", text, err)
	}

	return d.pdf.GetX(), nil
}

// renderEmoji places the PNG image for the emoji at (x, y) and returns the X
// position after the image.  The image is sized as a square with side equal to
// the current font size so that it visually matches surrounding text.
//
// If no resolver is set or the emoji cannot be resolved, the function returns
// x unchanged (the emoji is silently skipped).
func (d *Document) renderEmoji(cluster string, x, y float64) (float64, error) {
	if d.resolver == nil {
		return x, nil
	}

	size := d.fontSize
	for _, p := range d.emojiPieces(cluster) {
		if p.skip {
			continue
		}
		if p.path == "" {
			var err error
			if x, err = d.renderText(p.text, x, y); err != nil {
				return x, err
			}
			continue
		}
		if !d.countingMode { // the counting pass embeds no images
			if err := d.pdf.Image(p.path, x, y, &gopdf.Rect{W: size, H: size}); err != nil {
				return x, fmt.Errorf("pdf: render emoji %q from %q: %w", p.text, p.path, err)
			}
		}
		x += size
	}
	return x, nil
}
