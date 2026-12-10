package layout

import "github.com/gvanbeck/nautilus/pdf"

// Table is a pdf.Table as a Flowable. It splits only between row groups —
// never inside a rowspan or a Row.KeepWithNext run — so the DocTemplate
// paginates it like any other content. A single group taller than the frame
// cannot be placed; keep groups shorter than a page.
//
// Configure the pdf.Table (ColWidths, DefaultCellStyle, Border) and add all
// rows before wrapping it. X, Y, PageBottom, ContinuationY and RepeatRows of
// its TableConfig are ignored: the frame decides the position.
type Table struct {
	tbl      *pdf.Table
	prep     *pdf.PreparedTable
	err      error
	from, to int // groups of prep this piece draws (inclusive)

	// Before and After add vertical space around the table.
	Before, After float64

	// SplitTallerThan, when > 0, lets Split cut a single pdf.Row.SplitInRow
	// row that is taller than this height (usually a full frame) at a line
	// boundary, at the height still free in the current frame (reportlab's
	// splitInRow). The parts are tables of their own: an outer
	// TableConfig.Border is drawn per part.
	SplitTallerThan float64
}

// NewTable wraps t as a flowable.
func NewTable(t *pdf.Table) *Table { return &Table{tbl: t, to: -1} }

// prepare resolves the table once; pieces made by Split share the result.
func (lt *Table) prepare() bool {
	if lt.prep == nil && lt.err == nil {
		lt.prep, lt.err = lt.tbl.Prepare()
		if lt.err == nil {
			lt.to = len(lt.prep.Groups()) - 1
		}
	}
	return lt.err == nil
}

func (lt *Table) height() float64 {
	h := 0.0
	for _, g := range lt.prep.Groups()[lt.from : lt.to+1] {
		h += g.Height
	}
	return h
}

// Wrap reports the table width and the height of the groups still to draw.
// A table that cannot be prepared reports zero; Draw returns the error.
func (lt *Table) Wrap(_ *pdf.Document, _, _ float64) (float64, float64) {
	if !lt.prepare() || lt.to < lt.from {
		return 0, 0
	}
	return lt.prep.Width(), lt.height()
}

// Split returns a head with the groups that fit in availH and a tail with the
// rest, or nil when not even the first group fits or everything fits.
func (lt *Table) Split(_ *pdf.Document, _, availH float64) []Flowable {
	if !lt.prepare() {
		return nil
	}
	h, cut := 0.0, lt.from
	for i := lt.from; i <= lt.to; i++ {
		gh := lt.prep.Groups()[i].Height
		if h+gh > availH {
			break
		}
		h += gh
		cut = i + 1
	}
	if cut == lt.from && lt.SplitTallerThan > 0 && lt.prep.Groups()[lt.from].Height > lt.SplitTallerThan {
		if head, tail, ok := lt.prep.SplitRow(lt.from, availH); ok {
			hp, tp := NewTable(head), NewTable(tail)
			hp.Before = lt.Before
			tp.SplitTallerThan = lt.SplitTallerThan
			parts := []Flowable{hp, tp}
			if lt.from < lt.to {
				rest := *lt
				rest.from, rest.Before = lt.from+1, 0
				parts = append(parts, &rest)
			} else {
				tp.After = lt.After
			}
			return parts
		}
	}
	if cut == lt.from || cut > lt.to {
		return nil
	}
	head, tail := *lt, *lt
	head.to, head.After = cut-1, 0
	tail.from, tail.Before = cut, 0
	return []Flowable{&head, &tail}
}

// Draw draws this piece's groups with the outer border of the segment: the
// top only on the table's first piece, the bottom only on its last.
func (lt *Table) Draw(_ *pdf.Document, x, y float64) error {
	if !lt.prepare() {
		return lt.err
	}
	last := lt.to == len(lt.prep.Groups())-1
	_, err := lt.prep.DrawGroups(lt.from, lt.to, x, y, lt.from == 0, last)
	return err
}

func (lt *Table) SpaceBefore() float64 { return lt.Before }
func (lt *Table) SpaceAfter() float64  { return lt.After }
func (lt *Table) KeepWithNext() bool   { return false }

// MinWidth is the table width.
func (lt *Table) MinWidth() float64 {
	if !lt.prepare() {
		return 0
	}
	return lt.prep.Width()
}
