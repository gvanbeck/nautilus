package pdf

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // Cell.Image: decode JPEG dimensions
	_ "image/png"  // Cell.Image: decode PNG dimensions
	"math"
	"sort"
	"strings"

	"github.com/gvanbeck/nautilus/pdf/emoji"
)

// ─── Alignment ─────────────────────────────────────────────────────────────

// HAlign specifies the horizontal alignment of text within a cell.
type HAlign int

const (
	// HAlignDefault inherits the alignment from the table's DefaultCellStyle.
	// When the table default is also HAlignDefault, text is left-aligned.
	HAlignDefault HAlign = iota
	// HAlignLeft aligns text to the left edge of the content area.
	HAlignLeft
	// HAlignCenter centres each line of text horizontally.
	HAlignCenter
	// HAlignRight aligns text to the right edge of the content area.
	// Use this for numeric columns or for a visual right-to-left feel.
	HAlignRight
)

// VAlign specifies the vertical alignment of text within a cell.
type VAlign int

const (
	// VAlignDefault inherits the alignment from the table's DefaultCellStyle.
	// When the table default is also VAlignDefault, text is top-aligned.
	VAlignDefault VAlign = iota
	// VAlignTop places text at the top of the content area (default).
	VAlignTop
	// VAlignMiddle centres text vertically within the cell.
	VAlignMiddle
	// VAlignBottom places text at the bottom of the content area.
	VAlignBottom
)

// ─── Cell style ────────────────────────────────────────────────────────────

// CellStyle defines the visual appearance of a table cell.
// All fields are optional; zero values fall back to the table's
// DefaultCellStyle and ultimately to built-in defaults.
type CellStyle struct {
	// Padding is the inner spacing between the cell edge and its text.
	Padding Padding

	// Border draws lines around the cell.  Each side is merged independently
	// with the table's DefaultCellStyle: a non-nil side in the cell's own
	// Border overrides the corresponding default side.
	Border Border

	// Background fills the cell with a solid colour.
	// When nil the row's Background (if any) is used, then the table default.
	Background *Color

	// TextColor is the colour of the cell text.  Defaults to black when nil.
	TextColor *Color

	// FontName selects a font registered with Document.RegisterFont.
	// If empty the table's DefaultCellStyle.FontName is used.
	FontName string

	// FontSize sets the font size in points.
	// If 0 the table's DefaultCellStyle.FontSize (or the document default) is used.
	FontSize float64

	// LineHeight, when > 0, is the distance between two lines of this cell's
	// text. It overrides TableConfig.LineHeight and the document's line
	// height when the cell is measured, drawn, rotated or split, like a
	// ReportLab Paragraph with its own leading in a table of another size.
	LineHeight float64

	// HAlign sets the horizontal text alignment within the cell.
	// HAlignDefault (zero value) inherits from the table's DefaultCellStyle.
	// When the table default is also HAlignDefault, text is left-aligned.
	HAlign HAlign

	// VAlign sets the vertical text alignment within the cell.
	// VAlignDefault (zero value) inherits from the table's DefaultCellStyle.
	// When the table default is also VAlignDefault, text is top-aligned.
	VAlign VAlign

	// Underline draws a line under each rendered text line.
	Underline bool

	// NoWrap renders each explicit line on a single line, truncated to the
	// content width instead of word-wrapped.
	NoWrap bool

	// Overflow, with NoWrap, draws each explicit line in full, spaces and
	// all, past the cell edge when it is too wide, as a reportlab Paragraph
	// of non-breaking spaces does, instead of truncating it.
	Overflow bool

	// FragParagraph: the cell's text stands for a ReportLab paragraph of
	// several fragments (markup, an entity, a line break): when no character
	// of a long word fits after a line's last space, that space does not end
	// the line, so the line does not shrink (see LineShrink).
	FragParagraph bool

	// NoEmoji measures and draws the cell's text without the EmojiResolver:
	// an emoji is text in the cell's font, as a ReportLab Paragraph without
	// an emoji converter draws it.
	NoEmoji bool

	// Rotate90 draws the text turned 90° counter-clockwise, read from bottom
	// to top: lines wrap at the content height and stack from left to right.
	// VAlign places each line along the cell (bottom = from the content
	// bottom, top = up to the content top, middle = centred) and
	// RotatedLeft places the block of lines across it.  A Rotate90 cell does
	// not size an automatic row: give the row a Height.
	Rotate90 bool

	// RotatedLeft is the distance from the left edge of the content area to
	// the left edge of a Rotate90 block (its lines × the line height); it
	// may be negative or reach past the cell.
	RotatedLeft float64
}

// ─── Cell ──────────────────────────────────────────────────────────────────

// RichSpan is a run of styled text within a table cell.
//
// When a Cell's Spans field is non-nil the table renders those runs with
// per-span font and colour overrides instead of the plain Cell.Text field.
// Consecutive spans with the same FontName and Color are merged into a single
// rendering segment for efficiency.
//
// Build a []RichSpan manually or use Document.TableFromHTML which creates
// them automatically from parsed HTML.
type RichSpan struct {
	// Text is the content of this run.
	// Explicit \n characters are treated as paragraph breaks within the cell,
	// identical to how \n works in Cell.Text.
	Text string

	// FontName selects a font previously registered with Document.RegisterFont.
	// When empty the cell style's FontName (or the document's active font) is used.
	FontName string

	// Color overrides the text colour for this run.
	// When nil the cell style's TextColor (defaulting to black) is used.
	Color *Color

	// Underline draws a line under this run (the cell style's Underline
	// underlines every run).
	Underline bool
}

// Cell is a single table cell with text content and optional style overrides.
//
// Cells within a row must collectively fill all table columns, accounting for
// ColSpan values.  Column positions already covered by a rowspan from a
// previous row must be omitted.
type Cell struct {
	// Text is the cell content.  Word wrapping is applied automatically.
	// Explicit \n newlines are honoured as paragraph breaks.
	// Ignored when Spans is non-nil.
	Text string

	// Spans holds styled text runs for rich cell content.
	// When non-nil, Spans is rendered instead of Text.
	// Each run may select its own font and colour; word wrapping is applied
	// across span boundaries.
	// Use Document.TableFromHTML to populate Spans automatically from HTML,
	// or build the slice manually for custom rich-text cells.
	Spans []RichSpan

	// Image, when non-nil, is a PNG or JPEG drawn inside the content area,
	// scaled to fit with its aspect ratio kept and placed by HAlign/VAlign.
	// It is drawn before Text/Spans.
	Image []byte

	// ImageWidth and ImageHeight, when both > 0, are the size in points the
	// Image is drawn at instead of fitted: placed by HAlign/VAlign in the
	// content area, past its edges when larger (as a reportlab Image in a
	// table cell).
	ImageWidth, ImageHeight float64

	// ColSpan is the number of columns this cell occupies.  Defaults to 1.
	ColSpan int

	// RowSpan is the number of rows this cell occupies.  Defaults to 1.
	// Rows joined by a rowspan are kept together during page overflow
	// (they are never split across a page break).
	RowSpan int

	// Style overrides the table DefaultCellStyle for this cell.
	// Zero-valued fields inherit from the default.
	Style CellStyle

	// Draw, when non-nil, draws its own content in the cell after the text
	// (as a ReportLab Flowable in a table cell).  It takes no part in the
	// row height.
	Draw CellDrawer

	// wrapped are the lines of Text as a row split cut them: measured and
	// drawn as they are, not wrapped again (a line ended by an empty split
	// piece keeps its space, see LineShrink). wrappedBreak tells per line
	// whether an explicit line break ends it (TableConfig.SplitAfterBreakBlank).
	wrapped      []string
	wrappedBreak []bool
}

// CellDrawer draws content of its own into a table cell: x, y is the top-left
// corner of the cell, w and h its size, all in points; style is the cell's
// resolved style (padding, alignment, font).
type CellDrawer interface {
	DrawCell(d *Document, x, y, w, h float64, style CellStyle) error
}

// ─── Row ───────────────────────────────────────────────────────────────────

// Row is a single table row.
type Row struct {
	// Cells defines the cell content.  See Cell.ColSpan and Cell.RowSpan for
	// details on spanning.
	Cells []Cell

	// Overlays are drawn on top of the row's cells, each from its own
	// column (see Overlay).
	Overlays []Overlay

	// Height is the fixed row height in points.  When 0, the height is
	// calculated automatically from the tallest cell content in the row.
	//
	// Note: auto-height calculation requires an active font.  When using
	// Document.Build, set a fixed Height or ensure fonts are registered
	// and the table's DefaultCellStyle.FontName is set before calling Draw.
	Height float64

	// Background fills all cells in this row that have no per-cell background.
	Background *Color

	// KeepWithNext keeps this row and the next KeepWithNext rows in one row
	// group, so they are never split across a page break.
	KeepWithNext int

	// SplitInRow lets layout.Table split this row at a line boundary when it
	// is taller than layout.Table.SplitTallerThan (reportlab's splitInRow for
	// an isolated tall row). Only for a row without rowspan cells.
	SplitInRow bool
}

// ─── TableConfig ───────────────────────────────────────────────────────────

// TableConfig configures the position, column layout, and overall appearance
// of a Table.
type TableConfig struct {
	// X, Y is the top-left corner of the table in page coordinates (points).
	X, Y float64

	// ColWidths defines the width of each column in points.
	// The number of elements determines the column count.
	// Column widths are required; there is no auto-sizing.
	ColWidths []float64

	// Border is drawn around the table on each page segment.
	// First-page segment: top + left + right.
	// Middle segments:    left + right only.
	// Last segment:       bottom + left + right.
	// Set to a zero-value Border for no outer border.
	Border Border

	// DefaultCellStyle is applied to every cell before the cell's own Style
	// overrides are merged in.  Set FontName and FontSize here to avoid
	// repeating them on every cell.
	DefaultCellStyle CellStyle

	// LineHeight, when > 0, is the distance between two lines of cell text
	// in this table, in points, instead of the document's line height
	// (font size × LineHeightFactor).
	LineHeight float64

	// FontSizeBaseline puts the first baseline of cell text one font size
	// below the top of the text, as a ReportLab Paragraph does by default
	// (rl_config.paraFontSizeHeightOffset), instead of the font's typographic
	// ascent below it.  Row heights do not change; the text moves down by
	// font size minus ascent.  In a Rotate90 cell the first baseline lies one
	// font size from the left of the rotated block (the top of the turned
	// Paragraph) instead of one ascent.
	FontSizeBaseline bool

	// SplitAfterBreakBlank: when a row split (Row.SplitInRow) cuts a cell's
	// text right after an explicit line break (\n), the moved part starts
	// with an empty line, as ReportLab's Paragraph.split does: it rebuilds
	// the second part from the fragments of its lines, and the break that
	// ended the first part opens it again.
	SplitAfterBreakBlank bool

	// SplitNoOrphans: a row split (Row.SplitInRow) leaves a cell whose lines
	// do not all fit at least two of them in the first part, or the row does
	// not split, as ReportLab's Paragraph.split with allowOrphans=0 (its
	// default): with room for one line (s <= 1) the paragraph refuses to
	// split and the whole row moves on.
	SplitNoOrphans bool

	// PageBottom is the lowest Y coordinate content may occupy before the
	// table flows to the next page.  Typically doc.PageHeight() - bottomMargin.
	// Defaults to doc.PageHeight() - 60 when 0.
	PageBottom float64

	// ContinuationY is the Y position on continuation pages where the table
	// resumes after a page overflow.  Defaults to cfg.Y when 0.
	ContinuationY float64

	// RepeatRows is the number of leading rows to repeat at the top of each
	// continuation page after a page overflow.  Use this for header rows.
	// Defaults to 0 (no repetition).
	RepeatRows int

	// MinOrphanRows prevents header rows from being stranded alone at the
	// bottom of a page.  When RepeatRows > 0, the first RepeatRows rows are
	// grouped together with the following MinOrphanRows data rows so the
	// page-overflow logic keeps them on the same page.
	//
	// Example: RepeatRows=1, MinOrphanRows=2 means the header can never
	// appear on a page without at least 2 data rows following it.
	//
	// Has no effect when RepeatRows is 0.
	MinOrphanRows int
}

// tableWidth returns the total width of the table (sum of all column widths).
func (cfg *TableConfig) tableWidth() float64 {
	w := 0.0
	for _, cw := range cfg.ColWidths {
		w += cw
	}
	return w
}

// ─── Table ─────────────────────────────────────────────────────────────────

// Table is a grid-based content layout element for PDF pages, similar to an
// HTML table.
//
// Build the table by calling AddRow, then call Draw to render it.
//
// # Column widths
//
// All column widths must be specified explicitly in TableConfig.ColWidths.
// There is no auto-sizing: the caller is responsible for ensuring widths sum
// to the desired table width.
//
// # Cell merging
//
// Horizontal merging (colspan) and vertical merging (rowspan) are both
// supported.  Rows joined by a rowspan are kept together during page overflow.
//
// # Page overflow
//
// When a row group does not fit in the remaining space on the current page,
// the table automatically calls Document.AddPage and continues at
// TableConfig.ContinuationY.  This triggers any registered header/footer
// callbacks.
//
// # Auto row heights and Build
//
// Auto row heights are measured by temporarily setting the cell font and
// measuring wrapped text, in both passes of Build, so the counting pass
// breaks the pages where the rendering pass does.
//
// # Example
//
//	tbl := doc.NewTable(pdf.TableConfig{
//	    X: 50, Y: 100,
//	    ColWidths: []float64{120, 260, 115},
//	    PageBottom: doc.PageHeight() - 60,
//	    DefaultCellStyle: pdf.CellStyle{
//	        Padding:  pdf.UniformPadding(5),
//	        Border:   pdf.NewUniformBorder(pdf.BorderSpec{Thickness: 0.5, Color: pdf.ColorLightGray}),
//	        FontName: "regular",
//	        FontSize: 10,
//	    },
//	})
//	// Header row
//	tbl.AddRow(pdf.Row{
//	    Height: 22,
//	    Cells: []pdf.Cell{
//	        {Text: "Name",        Style: pdf.CellStyle{Background: &pdf.ColorNavy, TextColor: &pdf.ColorWhite, FontName: "bold"}},
//	        {Text: "Description", Style: pdf.CellStyle{Background: &pdf.ColorNavy, TextColor: &pdf.ColorWhite}},
//	        {Text: "Value",       Style: pdf.CellStyle{Background: &pdf.ColorNavy, TextColor: &pdf.ColorWhite}},
//	    },
//	})
//	// Data row with rowspan
//	tbl.AddRow(pdf.Row{Cells: []pdf.Cell{
//	    {Text: "Widget", RowSpan: 2},
//	    {Text: "First variant"},
//	    {Text: "42.00"},
//	}})
//	tbl.AddRow(pdf.Row{Cells: []pdf.Cell{
//	    // first column occupied by rowspan above — omit it
//	    {Text: "Second variant"},
//	    {Text: "99.00"},
//	}})
//	if err := tbl.Draw(); err != nil { log.Fatal(err) }
type Table struct {
	doc      *Document
	cfg      TableConfig
	rows     []Row
	currentY float64 // Y position immediately below the last drawn row
}

// CurrentY returns the Y coordinate immediately below the bottom of the table
// after Draw has been called.  Use this to position content that follows the
// table (e.g. a caption).  Returns 0 before Draw is called.
func (t *Table) CurrentY() float64 { return t.currentY }

// NewTable creates a new Table.  Add rows with AddRow, then call Draw.
func (d *Document) NewTable(cfg TableConfig) *Table {
	return &Table{doc: d, cfg: cfg}
}

// AddRow appends row to the table.  Returns the Table to allow chaining.
func (t *Table) AddRow(row Row) *Table {
	t.rows = append(t.rows, row)
	return t
}

// AddRows appends multiple rows at once.  Returns the Table.
func (t *Table) AddRows(rows ...Row) *Table {
	t.rows = append(t.rows, rows...)
	return t
}

// ─── Rendering ─────────────────────────────────────────────────────────────

// Draw renders the table to the document starting at TableConfig.X/Y.
//
// Draw calls Document.AddPage when a row group does not fit on the current
// page, which triggers any registered header/footer callbacks.
func (t *Table) Draw() error {
	if len(t.cfg.ColWidths) == 0 {
		return fmt.Errorf("pdf: table: no column widths defined")
	}
	if len(t.rows) == 0 {
		return nil
	}

	// ── Steps 1-4: grid, styles, row heights and row groups ─────────────
	p, err := t.Prepare()
	if err != nil {
		return err
	}
	placed, rowH := p.placed, p.rowH
	colX := t.colPositions()

	// ── Step 5: paginate and render ──────────────────────────────────────
	contY := t.continuationY()
	pageBottom := t.bottomLimit()
	curY := t.cfg.Y
	segTopY := curY // top Y of the current page segment (for outer border)
	isFirst := true

	for _, g := range p.groups {
		grp := rowGroup{startRow: g.Start, endRow: g.End}
		grpH := g.Height

		// Page overflow: start new page when group doesn't fit and we're not
		// already at the top of the page (contY).  Using contY rather than
		// segTopY allows the very first group of a table to overflow when the
		// table starts partway down a page and the group (e.g. a merged
		// header+data block via MinOrphanRows) doesn't fit in the remaining
		// space.
		if curY+grpH > pageBottom && curY > contY {
			// Draw outer border for the segment we're closing.
			if err := t.drawSegmentBorder(segTopY, curY-segTopY, isFirst, false); err != nil {
				return err
			}
			t.doc.AddPage()
			curY = contY
			segTopY = curY
			isFirst = false

			// Re-render header rows on the new page, but only when the
			// overflowing group does not already include those rows (which
			// happens when MinOrphanRows merges the header into the first
			// group — re-rendering would produce a duplicate header).
			if rr := t.cfg.RepeatRows; rr > 0 && rr <= len(t.rows) && grp.startRow >= rr {
				repeatH := sumF(rowH[0:rr])
				if err := t.renderRowRange(placed, rowH, colX, curY, 0, rr-1); err != nil {
					return err
				}
				curY += repeatH
			}
		}

		if err := t.renderCellGroup(placed, rowH, colX, curY, grp.startRow, grp.endRow); err != nil {
			return err
		}

		curY += grpH
	}

	// ── Step 6: outer border for last (or only) segment ─────────────────
	if curY > segTopY {
		if err := t.drawSegmentBorder(segTopY, curY-segTopY, isFirst, true); err != nil {
			return err
		}
	}

	t.currentY = curY
	return nil
}

// ─── Prepared table ────────────────────────────────────────────────────────

// RowGroup is a run of rows that must stay on one page (rowspans and
// Row.KeepWithNext), with its total height in points.
type RowGroup struct {
	Start, End int // inclusive
	Height     float64
}

// PreparedTable is a table with its grid, styles, row heights and row groups
// resolved, so a layout engine can paginate it by group and draw any run of
// groups at any position. Table.Draw uses it as well.
type PreparedTable struct {
	t      *Table
	placed []placedCell
	rowH   []float64
	groups []RowGroup
}

// Prepare resolves the table. Auto row heights are measured with the
// document's fonts: call it after fonts are registered.
func (t *Table) Prepare() (*PreparedTable, error) {
	if len(t.cfg.ColWidths) == 0 {
		return nil, fmt.Errorf("pdf: table: no column widths defined")
	}
	placed, err := t.resolveGrid()
	if err != nil {
		return nil, err
	}
	// Pre-compute resolved styles once per cell.
	for i := range placed {
		placed[i].style = t.resolveStyle(placed[i].cell, t.rows[placed[i].row].Background)
	}
	rowH, err := t.resolveRowHeights(placed)
	if err != nil {
		return nil, err
	}
	p := &PreparedTable{t: t, placed: placed, rowH: rowH}
	for _, g := range t.buildRowGroups(placed) {
		p.groups = append(p.groups, RowGroup{Start: g.startRow, End: g.endRow, Height: sumF(rowH[g.startRow : g.endRow+1])})
	}
	return p, nil
}

// Groups returns the row groups in order.
func (p *PreparedTable) Groups() []RowGroup { return p.groups }

// Width is the sum of the column widths.
func (p *PreparedTable) Width() float64 { return p.t.cfg.tableWidth() }

// DrawGroups draws groups [from, to] (inclusive) with the table's top-left
// corner at (x, y), plus the outer border of that segment: Top only when
// firstSegment, Bottom only when lastSegment. Returns the height drawn; an
// empty or out-of-range run draws nothing.
func (p *PreparedTable) DrawGroups(from, to int, x, y float64, firstSegment, lastSegment bool) (float64, error) {
	if from < 0 || to >= len(p.groups) || from > to {
		return 0, nil
	}
	colX := p.t.colPositionsAt(x)
	curY := y
	for _, g := range p.groups[from : to+1] {
		if err := p.t.renderCellGroup(p.placed, p.rowH, colX, curY, g.Start, g.End); err != nil {
			return 0, err
		}
		curY += g.Height
	}
	if err := p.t.drawSegmentBorderAt(x, y, curY-y, firstSegment, lastSegment); err != nil {
		return 0, err
	}
	return curY - y, nil
}

// SplitRow splits single-row group g so that its first part is at most availH
// high: each cell keeps the wrapped lines (of its Text or Spans) that fit, the
// rest moves to a second
// row; an image stays in the first part. The two parts become one-row tables
// with this table's configuration: the first fixed at the height its lines
// take, the second at the height of the remaining lines and still SplitInRow
// so it can split again. The first part has no bottom border, the second no
// top border. ok is false when g is not one SplitInRow row without rowspan,
// when not even one line fits, or when nothing would move.
func (p *PreparedTable) SplitRow(g int, availH float64) (head, tail *Table, ok bool) {
	if g < 0 || g >= len(p.groups) {
		return nil, nil, false
	}
	grp := p.groups[g]
	r := grp.Start
	if grp.End != r || !p.t.rows[r].SplitInRow {
		return nil, nil, false
	}
	var cells []placedCell
	for _, pc := range p.placed {
		if pc.row == r {
			if pc.rowSpan != 1 {
				return nil, nil, false
			}
			cells = append(cells, pc)
		}
	}
	src := p.t.rows[r]
	hr := Row{Background: src.Background}
	tr := Row{Background: src.Background, SplitInRow: true}
	headH, tailH, moved := 0.0, 0.0, false
	for _, pc := range cells {
		st := pc.style
		fn, fs := p.t.effectiveFont(st)
		if fn != "" {
			p.t.doc.SetFont(fn, fs) //nolint:errcheck
		}
		lh := p.t.cellLineHeight(st)
		pad := st.Padding.Top + st.Padding.Bottom
		hc, tc := pc.cell, pc.cell
		hc.RowSpan, tc.RowSpan = 1, 1
		hc.Style.Border.Bottom, tc.Style.Border.Top = NoBorder, NoBorder
		tc.Image, tc.Text, tc.Spans = nil, "", nil
		if pc.cell.Image == nil && pc.cell.Spans != nil {
			lines, breaks, err := p.t.doc.wrapSpansBreaks(pc.cell.Spans, pc.width-st.Padding.Left-st.Padding.Right, fs, fn)
			if err != nil {
				return nil, nil, false
			}
			n := int((availH - pad) / lh)
			if n < 1 || p.orphan(n, len(lines)) {
				return nil, nil, false
			}
			n = min(n, len(lines))
			hc.Spans = spansOfLines(lines[:n])
			headH = max(headH, float64(n)*lh+pad)
			if len(lines) > n {
				rest := lines[n:]
				if p.t.cfg.SplitAfterBreakBlank && breaks[n-1] {
					rest = append([][]spanRun{nil}, rest...)
				}
				tc.Spans = spansOfLines(rest)
				tailH = max(tailH, float64(len(rest))*lh+pad)
				moved = true
			}
		} else if pc.cell.Image == nil && pc.cell.Text != "" {
			lines, breaks := pc.cell.wrapped, pc.cell.wrappedBreak
			paras := strings.Split(pc.cell.Text, "\n")
			for i, para := range paras {
				if pc.cell.wrapped != nil {
					break
				}
				var wl []string
				if st.NoWrap {
					wl = []string{para}
				} else {
					var err error
					wl, err = p.t.doc.wrapLineFrags(para, cellWrapWidth(pc.width-st.Padding.Left-st.Padding.Right), st.FragParagraph)
					if err != nil || len(wl) == 0 {
						wl = []string{para}
					}
				}
				lines = append(lines, wl...)
				for j := range wl {
					breaks = append(breaks, j == len(wl)-1 && i < len(paras)-1)
				}
			}
			n := int((availH - pad) / lh)
			if n < 1 || p.orphan(n, len(lines)) {
				return nil, nil, false
			}
			n = min(n, len(lines))
			rest, restBreak := lines[n:], breaks[n:]
			if len(rest) > 0 && p.t.cfg.SplitAfterBreakBlank && n <= len(breaks) && breaks[n-1] {
				rest = append([]string{""}, rest...)
				restBreak = append([]bool{true}, restBreak...)
			}
			hc.Text = strings.Join(lines[:n], "\n")
			tc.Text = strings.Join(rest, "\n")
			if !st.NoWrap {
				hc.wrapped, tc.wrapped = lines[:n:n], rest
				hc.wrappedBreak, tc.wrappedBreak = breaks[:n:n], restBreak
			}
			headH = max(headH, float64(n)*lh+pad)
			if len(rest) > 0 {
				tailH = max(tailH, float64(len(rest))*lh+pad)
				moved = true
			}
		}
		hr.Cells = append(hr.Cells, hc)
		tr.Cells = append(tr.Cells, tc)
	}
	if !moved {
		return nil, nil, false
	}
	hr.Height, tr.Height = headH, tailH
	head, tail = p.t.doc.NewTable(p.t.cfg), p.t.doc.NewTable(p.t.cfg)
	head.AddRow(hr)
	tail.AddRow(tr)
	return head, tail, true
}

// orphan: with SplitNoOrphans, a cell of total lines that would keep only fit
// (< 2) of them in the first part of a split, while not all fit.
func (p *PreparedTable) orphan(fit, total int) bool {
	return p.t.cfg.SplitNoOrphans && fit < 2 && total > fit
}

// ─── Internal helpers ──────────────────────────────────────────────────────

// placedCell is a cell with its resolved grid position and geometry.
type placedCell struct {
	row, col int
	rowSpan  int
	colSpan  int
	cell     Cell
	width    float64   // sum of column widths for colSpan columns
	style    CellStyle // resolved style (computed once, reused across passes)
	overlay  bool      // from Row.Overlays: no part in the row heights
	// lines are cell.Text wrapped to the content width by measureCellHeight,
	// kept for renderCellText so the text is wrapped once. Only set when the
	// style names the font and its size: otherwise both depend on the font
	// active at the time, which can differ between measuring and drawing.
	lines []string
}

// textLines are the lines renderCellText draws without wrapping again: those
// measureCellHeight kept, or those a row split cut (a row of fixed height is
// never measured).
func (pc placedCell) textLines() []string {
	if pc.lines != nil {
		return pc.lines
	}
	return pc.cell.wrapped
}

// Overlay is a cell drawn on top of a row from column Col (0-based), over
// whatever cells lie beneath, after them: its background, text and borders
// cover theirs.  It spans Cell.ColSpan columns and Cell.RowSpan rows (cut at
// the table's edges), takes no position in the grid and does not change any
// row height.  ReportLab draws a cell like this when a later SPAN starts
// inside an earlier one.
type Overlay struct {
	Col  int
	Cell Cell
}

// rowGroup is a set of consecutive rows that must land on the same page.
type rowGroup struct {
	startRow, endRow int // inclusive
}

// resolveGrid builds the occupancy grid and returns all placed cells.
func (t *Table) resolveGrid() ([]placedCell, error) {
	numCols := len(t.cfg.ColWidths)
	numRows := len(t.rows)

	// occupied[r][c] = true when that position is claimed by a spanning cell.
	occupied := make([][]bool, numRows)
	for i := range occupied {
		occupied[i] = make([]bool, numCols)
	}

	n := 0
	for _, row := range t.rows {
		n += len(row.Cells) + len(row.Overlays)
	}
	placed := make([]placedCell, 0, n)

	for rowIdx, row := range t.rows {
		rowStart := len(placed)
		col := 0
		for _, cell := range row.Cells {
			// Advance past positions occupied by rowspan cells from above.
			for col < numCols && occupied[rowIdx][col] {
				col++
			}
			if col >= numCols {
				return nil, fmt.Errorf("pdf: table row %d: more cells than columns (%d)", rowIdx, numCols)
			}

			cs := cell.ColSpan
			rs := cell.RowSpan
			if cs <= 0 {
				cs = 1
			}
			if rs <= 0 {
				rs = 1
			}
			if col+cs > numCols {
				return nil, fmt.Errorf("pdf: table row %d, col %d: colspan %d exceeds column count %d",
					rowIdx, col, cs, numCols)
			}
			if rowIdx+rs > numRows {
				return nil, fmt.Errorf("pdf: table row %d, col %d: rowspan %d exceeds row count %d",
					rowIdx, col, rs, numRows)
			}

			// Mark all spanned positions as occupied.
			for dr := 0; dr < rs; dr++ {
				for dc := 0; dc < cs; dc++ {
					occupied[rowIdx+dr][col+dc] = true
				}
			}

			// Calculate cell width.
			w := 0.0
			for dc := 0; dc < cs; dc++ {
				w += t.cfg.ColWidths[col+dc]
			}

			placed = append(placed, placedCell{
				row: rowIdx, col: col,
				rowSpan: rs, colSpan: cs,
				cell:  cell,
				width: w,
			})
			col += cs
		}
		for _, ov := range row.Overlays {
			if ov.Col < 0 || ov.Col >= numCols {
				return nil, fmt.Errorf("pdf: table row %d: overlay column %d outside the %d columns", rowIdx, ov.Col, numCols)
			}
			cs := min(max(ov.Cell.ColSpan, 1), numCols-ov.Col)
			rs := min(max(ov.Cell.RowSpan, 1), numRows-rowIdx)
			w := 0.0
			for dc := 0; dc < cs; dc++ {
				w += t.cfg.ColWidths[ov.Col+dc]
			}
			// In column order among the row's cells, after the cell it
			// covers (ReportLab draws its cells by column).
			i := len(placed)
			for i > rowStart && placed[i-1].col > ov.Col {
				i--
			}
			placed = append(placed, placedCell{})
			copy(placed[i+1:], placed[i:])
			placed[i] = placedCell{
				row: rowIdx, col: ov.Col,
				rowSpan: rs, colSpan: cs,
				cell:    ov.Cell,
				width:   w,
				overlay: true,
			}
		}
	}

	return placed, nil
}

// buildRowGroups returns the minimal set of row groups that must not be split
// across page breaks (due to rowspan constraints).
func (t *Table) buildRowGroups(placed []placedCell) []rowGroup {
	n := len(t.rows)
	if n == 0 {
		return nil
	}

	// groupEnd[i] = the latest row that row i must stay with on the same page.
	groupEnd := make([]int, n)
	for i := range groupEnd {
		groupEnd[i] = i
	}
	for _, pc := range placed {
		if pc.rowSpan > 1 {
			end := pc.row + pc.rowSpan - 1
			for r := pc.row; r <= end; r++ {
				if end > groupEnd[r] {
					groupEnd[r] = end
				}
			}
		}
	}
	// Row.KeepWithNext: every row of the run points at its end, so the
	// transitive pass below also merges a rowspan that starts inside it.
	for i, row := range t.rows {
		if row.KeepWithNext <= 0 {
			continue
		}
		end := min(i+row.KeepWithNext, n-1)
		for r := i; r <= end; r++ {
			if end > groupEnd[r] {
				groupEnd[r] = end
			}
		}
	}
	// Keep header rows together with the first MinOrphanRows data rows so
	// that the header is never stranded alone at the bottom of a page.
	if rr := t.cfg.RepeatRows; rr > 0 && t.cfg.MinOrphanRows > 0 {
		minEnd := rr + t.cfg.MinOrphanRows - 1
		if minEnd >= n {
			minEnd = n - 1
		}
		for r := 0; r < rr; r++ {
			if groupEnd[r] < minEnd {
				groupEnd[r] = minEnd
			}
		}
	}

	// Propagate transitively.
	for changed := true; changed; {
		changed = false
		for i := range groupEnd {
			if groupEnd[groupEnd[i]] > groupEnd[i] {
				groupEnd[i] = groupEnd[groupEnd[i]]
				changed = true
			}
		}
	}

	var groups []rowGroup
	for i := 0; i < n; {
		end := groupEnd[i]
		groups = append(groups, rowGroup{startRow: i, endRow: end})
		i = end + 1
	}
	return groups
}

// resolveRowHeights computes the height of every row.
// Fixed rows use Row.Height; auto rows are measured from cell content.
func (t *Table) resolveRowHeights(placed []placedCell) ([]float64, error) {
	heights := make([]float64, len(t.rows))

	// Initialize with fixed heights.
	for i, row := range t.rows {
		heights[i] = row.Height
	}

	// Pass 1: cells with rowSpan == 1 drive individual row heights.
	// Fixed-height rows (Row.Height > 0) are left unchanged; only auto rows
	// are sized by their content.
	for i := range placed {
		pc := &placed[i]
		if pc.rowSpan != 1 || pc.overlay {
			continue
		}
		if t.rows[pc.row].Height > 0 {
			continue // row has a fixed height — honour it exactly
		}
		h := t.measureCellHeight(pc)
		if h > heights[pc.row] {
			heights[pc.row] = h
		}
	}

	// Pass 2: cells with rowSpan > 1 may require extra height distributed
	// over the last of the spanned rows — only when all spanned rows are auto.
	for i := range placed {
		pc := &placed[i]
		if pc.rowSpan <= 1 || pc.overlay {
			continue
		}
		// If any of the spanned rows has a fixed height, skip expansion.
		allAuto := true
		for r := pc.row; r < pc.row+pc.rowSpan; r++ {
			if t.rows[r].Height > 0 {
				allAuto = false
				break
			}
		}
		if !allAuto {
			continue
		}
		needed := t.measureCellHeight(pc)
		current := sumF(heights[pc.row : pc.row+pc.rowSpan])
		if needed > current {
			// Add the deficit to the last spanned row (deterministic).
			heights[pc.row+pc.rowSpan-1] += needed - current
		}
	}

	// Guarantee a sensible minimum for every auto-height row.
	minH := t.lineHeight() + 4
	for i := range heights {
		if t.rows[i].Height > 0 {
			continue // fixed — do not alter
		}
		if heights[i] < minH {
			heights[i] = minH
		}
	}

	return heights, nil
}

// measureCellHeight returns the required outer height (including padding) for pc.
func (t *Table) measureCellHeight(pc *placedCell) float64 {
	style := t.resolveStyle(pc.cell, t.rows[pc.row].Background)
	defer t.doc.withoutEmoji(style.NoEmoji)()
	contentW := pc.width - style.Padding.Left - style.Padding.Right
	vPad := style.Padding.Top + style.Padding.Bottom
	fn, fs := t.effectiveFont(style)

	// Rich-span content: wrap spans and count lines.
	if pc.cell.Spans != nil {
		if contentW <= 0 {
			return t.cellLineHeight(style) + vPad
		}
		if fn != "" && fs > 0 {
			t.doc.SetFont(fn, fs) //nolint:errcheck
		}
		lines, err := t.doc.wrapSpans(pc.cell.Spans, contentW, fs, fn)
		if err != nil || len(lines) == 0 {
			return t.cellLineHeight(style) + vPad
		}
		// Restore font so lineHeight() uses the right size.
		if fn != "" && fs > 0 {
			t.doc.SetFont(fn, fs) //nolint:errcheck
		}
		return float64(len(lines))*t.cellLineHeight(style) + vPad
	}

	if pc.cell.Text == "" || contentW <= 0 {
		return t.cellLineHeight(style) + vPad
	}

	// Temporarily set the cell font so MeasureTextWidth has valid metrics.
	if fn != "" {
		t.doc.SetFont(fn, fs) //nolint:errcheck
	}

	if style.NoWrap {
		return float64(strings.Count(pc.cell.Text, "\n")+1)*t.cellLineHeight(style) + vPad
	}

	// Lines cut by a row split are drawn as they are.
	if pc.cell.wrapped != nil {
		pc.lines = pc.cell.wrapped
		return float64(len(pc.lines))*t.cellLineHeight(style) + vPad
	}

	// The lines renderCellText draws, which measureLines counted.
	lines, err := t.cellLines(pc.cell.Text, contentW, style)
	n := len(lines)
	if err != nil || n == 0 {
		n = strings.Count(pc.cell.Text, "\n") + 1
	} else if style.FontName != "" && style.FontSize > 0 {
		pc.lines = lines
	}
	return float64(n)*t.cellLineHeight(style) + vPad
}

// resolveStyle merges the cell's own CellStyle with the table DefaultCellStyle.
// The row background is considered after the cell's own background.
func (t *Table) resolveStyle(cell Cell, rowBg *Color) CellStyle {
	s := t.cfg.DefaultCellStyle // start from table defaults

	cs := cell.Style

	// Merge scalar fields: cell wins over default when non-zero/non-nil.
	if cs.FontName != "" {
		s.FontName = cs.FontName
	}
	if cs.FontSize > 0 {
		s.FontSize = cs.FontSize
	}
	if cs.LineHeight > 0 {
		s.LineHeight = cs.LineHeight
	}
	if cs.TextColor != nil {
		s.TextColor = cs.TextColor
	}
	if cs.Background != nil {
		s.Background = cs.Background
	} else if s.Background == nil {
		s.Background = rowBg // row background as fallback
	}
	if cs.Padding != (Padding{}) {
		s.Padding = cs.Padding
	}

	// Merge border per side so a cell can override individual sides.
	if cs.Border.Top != nil {
		s.Border.Top = cs.Border.Top
	}
	if cs.Border.Right != nil {
		s.Border.Right = cs.Border.Right
	}
	if cs.Border.Bottom != nil {
		s.Border.Bottom = cs.Border.Bottom
	}
	if cs.Border.Left != nil {
		s.Border.Left = cs.Border.Left
	}

	// Alignment: HAlignDefault / VAlignDefault (0) means "inherit from table
	// default"; any other value explicitly overrides it.
	if cs.HAlign != HAlignDefault {
		s.HAlign = cs.HAlign
	}
	if cs.VAlign != VAlignDefault {
		s.VAlign = cs.VAlign
	}
	if cs.Underline {
		s.Underline = true
	}
	if cs.NoWrap {
		s.NoWrap = true
	}
	if cs.Overflow {
		s.Overflow = true
	}
	if cs.NoEmoji {
		s.NoEmoji = true
	}
	if cs.FragParagraph {
		s.FragParagraph = true
	}
	if cs.Rotate90 {
		s.Rotate90 = true
		s.RotatedLeft = cs.RotatedLeft
	}

	return s
}

// effectiveFont returns the font name and size to use for style, falling back
// to the document's currently active font when style fields are zero.
func (t *Table) effectiveFont(style CellStyle) (name string, size float64) {
	name = style.FontName
	size = style.FontSize
	if name == "" {
		name = t.doc.currentFont
	}
	if size == 0 {
		size = t.doc.fontSize
	}
	return
}

// colPositions returns the absolute x position of each column's left edge.
func (t *Table) colPositions() []float64 { return t.colPositionsAt(t.cfg.X) }

// colPositionsAt is colPositions for a table whose left edge is at x.
func (t *Table) colPositionsAt(x float64) []float64 {
	pos := make([]float64, len(t.cfg.ColWidths))
	for i, w := range t.cfg.ColWidths {
		pos[i] = x
		x += w
	}
	return pos
}

// bottomLimit returns the Y coordinate below which no content may be placed
// on a single page before overflowing to the next.
func (t *Table) bottomLimit() float64 {
	if t.cfg.PageBottom > 0 {
		return t.cfg.PageBottom
	}
	return t.doc.PageHeight() - 60
}

// continuationY returns the Y position on subsequent pages.
func (t *Table) continuationY() float64 {
	if t.cfg.ContinuationY > 0 {
		return t.cfg.ContinuationY
	}
	return t.cfg.Y
}

// drawSegmentBorder draws the outer border rectangle for one page segment.
// isFirst and isLast control which sides of the table Border are drawn:
//   - First segment only: Top side.
//   - Last segment only:  Bottom side.
//   - Every segment:      Left and Right sides.
func (t *Table) drawSegmentBorder(topY, height float64, isFirst, isLast bool) error {
	return t.drawSegmentBorderAt(t.cfg.X, topY, height, isFirst, isLast)
}

// drawSegmentBorderAt is drawSegmentBorder for a table whose left edge is at x.
func (t *Table) drawSegmentBorderAt(x, topY, height float64, isFirst, isLast bool) error {
	b := t.cfg.Border
	seg := Border{}
	if isFirst {
		seg.Top = b.Top
	}
	if isLast {
		seg.Bottom = b.Bottom
	}
	seg.Left = b.Left
	seg.Right = b.Right

	return t.doc.DrawBorder(x, topY, t.cfg.tableWidth(), height, seg)
}

// renderRowRange renders the cells in rows [startRow, endRow] (inclusive) at
// the given topY position.  Used to re-draw header rows after page overflow.
func (t *Table) renderRowRange(placed []placedCell, rowH []float64, colX []float64, topY float64, startRow, endRow int) error {
	return t.renderCellGroup(placed, rowH, colX, topY, startRow, endRow)
}

// renderCellGroup is the shared 3-pass rendering helper used by both Draw
// (for each row group) and renderRowRange (for repeated header rows).
// It renders backgrounds, then text, then borders for all placed cells whose
// starting row falls within [startRow, endRow].  topY is the Y coordinate
// of the first row; per-row Y positions are computed from rowH.
func (t *Table) renderCellGroup(placed []placedCell, rowH []float64, colX []float64, topY float64, startRow, endRow int) error {
	// The cells that start within the range: placed is in row order
	// (resolveGrid fills it row by row), so they are one run, found by
	// binary search. Scanning all cells for every group made a table
	// quadratic in its number of rows.
	lo := sort.Search(len(placed), func(i int) bool { return placed[i].row >= startRow })
	hi := lo + sort.Search(len(placed)-lo, func(i int) bool { return placed[lo+i].row > endRow })
	cells := placed[lo:hi]

	// Build per-row Y positions as a slice with offset indexing.
	rowYSlice := make([]float64, endRow-startRow+1)
	y := topY
	for i := range rowYSlice {
		rowYSlice[i] = y
		y += rowH[startRow+i]
	}

	// Pass 1: backgrounds.
	for i := range cells {
		pc := &cells[i]
		style := pc.style
		if style.Background == nil {
			continue
		}
		cellY := rowYSlice[pc.row-startRow]
		cellH := sumF(rowH[pc.row : pc.row+pc.rowSpan])
		t.doc.pdf.SetFillColor(style.Background.R, style.Background.G, style.Background.B)
		t.doc.pdf.RectFromUpperLeftWithStyle(colX[pc.col], cellY, pc.width, cellH, "F")
	}
	// Pass 2: text.
	for i := range cells {
		pc := &cells[i]
		style := pc.style
		cellY := rowYSlice[pc.row-startRow]
		cellH := sumF(rowH[pc.row : pc.row+pc.rowSpan])
		contentX := colX[pc.col] + style.Padding.Left
		contentY := cellY + style.Padding.Top
		contentW := pc.width - style.Padding.Left - style.Padding.Right
		if fn, fs := t.effectiveFont(style); fn != "" {
			t.doc.SetFont(fn, fs) //nolint:errcheck
		}
		if style.TextColor != nil {
			t.doc.SetTextColor(style.TextColor.R, style.TextColor.G, style.TextColor.B)
		} else {
			t.doc.SetTextColor(0, 0, 0)
		}
		// An image of a fixed size is drawn even without content width,
		// past the cell edge, as ReportLab draws a fixed Image flowable.
		if pc.cell.Image != nil && (contentW > 0 || pc.cell.ImageWidth > 0 && pc.cell.ImageHeight > 0) {
			if err := t.renderCellImage(pc.cell, contentX, contentY, contentW, cellH, style); err != nil {
				return err
			}
		}
		switch {
		case contentW > 0 && pc.cell.Spans != nil:
			if err := t.renderCellSpans(pc.cell.Spans, contentX, contentY, contentW, cellH, style); err != nil {
				return err
			}
		case contentW > 0 && pc.cell.Text != "" && style.Rotate90:
			if err := t.renderCellRotated(pc.cell.Text, contentX, contentY, cellH, style); err != nil {
				return err
			}
		case pc.cell.Text != "" && pc.cell.Spans == nil && (contentW > 0 || !style.Rotate90):
			// Also without content width (a cell narrower than its padding,
			// or NoWrap with Overflow) the text is drawn from the content
			// edge, past the cell, as a ReportLab Paragraph whose word does
			// not fit its width.
			if err := t.renderCellText(pc.cell.Text, pc.textLines(), contentX, contentY, contentW, cellH, style); err != nil {
				return err
			}
		}
		if pc.cell.Draw != nil {
			if err := pc.cell.Draw.DrawCell(t.doc, colX[pc.col], cellY, pc.width, cellH, style); err != nil {
				return err
			}
		}
	}
	// Pass 3: borders.
	for i := range cells {
		pc := &cells[i]
		style := pc.style
		cellY := rowYSlice[pc.row-startRow]
		cellH := sumF(rowH[pc.row : pc.row+pc.rowSpan])
		if err := t.doc.DrawBorder(colX[pc.col], cellY, pc.width, cellH, style.Border); err != nil {
			return err
		}
	}
	return nil
}

// renderCellText renders text within a cell's content area, applying both
// horizontal and vertical alignment.
//
//   - contentX, contentY: top-left corner of the content area (after padding).
//   - contentW: available horizontal space for text (cell width minus h-padding).
//   - cellH: total outer cell height (including padding), used for VAlign.
//   - style: resolved cell style, used for alignment and padding values.
//   - lines: text already split into lines (placedCell.lines), or nil.
func (t *Table) renderCellText(text string, lines []string, contentX, contentY, contentW, cellH float64, style CellStyle) error {
	defer t.doc.withoutEmoji(style.NoEmoji)()
	if lines == nil {
		var err error
		if lines, err = t.cellLines(text, contentW, style); err != nil {
			return err
		}
	}
	if len(lines) == 0 {
		return nil
	}

	lh := t.cellLineHeight(style)
	totalH := float64(len(lines)) * lh

	// ── Vertical start position ───────────────────────────────────────────
	// contentY is already offset by padding.Top; available space is the inner
	// height (cellH minus both vertical padding values).
	startY := contentY // VAlignTop / VAlignDefault
	switch style.VAlign {
	case VAlignMiddle:
		innerH := cellH - style.Padding.Top - style.Padding.Bottom
		startY = contentY + (innerH-totalH)/2
	case VAlignBottom:
		innerH := cellH - style.Padding.Top - style.Padding.Bottom
		startY = contentY + innerH - totalH
	}
	_, fs := t.effectiveFont(style)
	startY += t.baselineShift(fs)

	// ── Render each line with horizontal alignment ────────────────────────
	for _, line := range lines {
		lineX := contentX // HAlignLeft / HAlignDefault
		// A wrapped line wider than the cell shrinks its spaces and starts
		// at the left edge, whatever the alignment (LineShrink); a NoWrap
		// line, or one without content width, keeps its own width.
		w, ws := 0.0, 0.0
		var err error
		switch {
		case !style.NoWrap && contentW > 0:
			w, ws, err = t.doc.LineShrink(line, contentW)
		case style.HAlign == HAlignCenter || style.HAlign == HAlignRight:
			w, err = t.doc.measureWord(line)
		}
		if err != nil {
			return fmt.Errorf("pdf: table cell measure line: %w", err)
		}
		if ws == 0 {
			switch style.HAlign {
			case HAlignCenter:
				lineX = contentX + (contentW-w)/2
			case HAlignRight:
				lineX = contentX + contentW - w
			}
		}
		if _, err := t.doc.WriteLineSpaced(line, lineX, startY, ws); err != nil {
			return err
		}
		if style.Underline && line != "" {
			t.underline(line, lineX, startY, style)
		}
		startY += lh
	}
	return nil
}

// underline draws a 0.5 pt line under a rendered text line. gopdf puts the
// top of the line at y; one font size lower lies just below the baseline.
// An approximation, not Platypus parity.
func (t *Table) underline(line string, x, y float64, style CellStyle) {
	w, err := t.doc.measureWord(line)
	if err != nil {
		return
	}
	_, fs := t.effectiveFont(style)
	col := ColorBlack
	if style.TextColor != nil {
		col = *style.TextColor
	}
	t.doc.DrawLine(x, y+fs, x+w, y+fs, 0.5, col)
}

// underlineRun draws a 0.5 pt line under one rendered span run from x to
// endX, after its separating space, at the same height as underline. The
// run's font is still active.
func (t *Table) underlineRun(run spanRun, x, endX, y, fs float64, style CellStyle) {
	if strings.HasPrefix(run.text, " ") {
		if w, err := t.doc.pdf.MeasureTextWidth(" "); err == nil {
			x += w
		}
	}
	if endX <= x {
		return
	}
	col := ColorBlack
	switch {
	case run.color != nil:
		col = *run.color
	case style.TextColor != nil:
		col = *style.TextColor
	}
	t.doc.DrawLine(x, y+fs, endX, y+fs, 0.5, col)
}

// baselineShift is how far cell text in the active font of size fs moves down
// with FontSizeBaseline: the font size minus the typographic ascent at which
// WriteLine puts the baseline; 0 without it.
func (t *Table) baselineShift(fs float64) float64 {
	if !t.cfg.FontSizeBaseline {
		return 0
	}
	return fs - t.doc.pdf.TypoAscender()
}

// lineHeight is the distance between two lines of cell text: the table's
// LineHeight, or the document's line height at the active font size.
func (t *Table) lineHeight() float64 {
	if t.cfg.LineHeight > 0 {
		return t.cfg.LineHeight
	}
	return t.doc.lineHeight()
}

// cellLineHeight is the line height of a cell with resolved style st: its
// own LineHeight, else the table's (lineHeight, at the active font).
func (t *Table) cellLineHeight(st CellStyle) float64 {
	if st.LineHeight > 0 {
		return st.LineHeight
	}
	return t.lineHeight()
}

// rotatedLine is one line of a Rotate90 cell: its text and the start of its
// baseline, which is also the point the line is turned around.
type rotatedLine struct {
	text string
	x, y float64
}

// rotatedLines lays out a Rotate90 cell (see CellStyle.Rotate90): the lines
// wrap at the content height; line i lies i line heights right of
// RotatedLeft, its baseline the font's typographic ascent further, as a
// reportlab Paragraph turned by 90°.  contentY is the top of the content
// area.
func (t *Table) rotatedLines(text string, contentX, contentY, cellH float64, style CellStyle) ([]rotatedLine, error) {
	innerH := cellH - style.Padding.Top - style.Padding.Bottom
	lines, err := t.cellLines(text, innerH, style)
	if err != nil {
		return nil, err
	}
	lh := t.cellLineHeight(style)
	ascent := t.doc.pdf.TypoAscender()
	if t.cfg.FontSizeBaseline {
		_, ascent = t.effectiveFont(style)
	}
	bottom := contentY + innerH
	out := make([]rotatedLine, 0, len(lines))
	for i, line := range lines {
		lw, err := t.doc.measureWord(line)
		if err != nil {
			return nil, err
		}
		along := 0.0 // from the content bottom to the start of the line
		switch style.VAlign {
		case VAlignTop:
			along = innerH - lw
		case VAlignMiddle:
			along = (innerH - lw) / 2
		}
		out = append(out, rotatedLine{text: line, x: contentX + style.RotatedLeft + ascent + float64(i)*lh, y: bottom - along})
	}
	return out, nil
}

// renderCellRotated draws a Rotate90 cell, line by line turned around the
// start of its baseline.
func (t *Table) renderCellRotated(text string, contentX, contentY, cellH float64, style CellStyle) error {
	lines, err := t.rotatedLines(text, contentX, contentY, cellH, style)
	if err != nil {
		return err
	}
	for _, l := range lines {
		t.doc.pdf.Rotate(90, l.x, l.y)
		err := t.doc.WriteBaseline(l.text, l.x, l.y)
		t.doc.pdf.RotateReset()
		if err != nil {
			return err
		}
	}
	return nil
}

// cellLines splits text into the lines a cell draws: explicit newlines first,
// then each paragraph word-wrapped to contentW, or with NoWrap truncated to it
// (kept whole with Overflow).
func (t *Table) cellLines(text string, contentW float64, style CellStyle) ([]string, error) {
	var lines []string
	for _, para := range strings.Split(text, "\n") {
		if style.NoWrap {
			para = strings.ReplaceAll(para, softHyphen, "")
		}
		switch {
		case style.NoWrap && style.Overflow:
			lines = append(lines, para)
		case style.NoWrap:
			lines = append(lines, t.truncateLine(para, contentW))
		default:
			wrapped, err := t.doc.wrapLineFrags(para, cellWrapWidth(contentW), style.FragParagraph)
			if err != nil {
				return nil, err
			}
			lines = append(lines, wrapped...)
		}
	}
	return lines, nil
}

// cellWrapWidth is the width a cell wraps its text to: a cell narrower than
// its padding still wraps as a ReportLab Paragraph does (every word on its own
// line, and with SplitLongWords every character), not "no wrapping" as
// wrapLine takes a width of 0 or less.
func cellWrapWidth(w float64) float64 { return max(w, 1e-9) }

// truncateLine shortens line rune by rune until it fits maxW (NoWrap).
func (t *Table) truncateLine(line string, maxW float64) string {
	r := []rune(line)
	// Without emoji every prefix is one text segment, so its width is a
	// running sum of one measurement, instead of measuring the line again
	// for every rune taken off (quadratic in its length).
	if !emoji.MayContainEmoji(line) {
		if n, err := t.doc.pdf.FitTextRunes(line, maxW); err == nil {
			return string(r[:n])
		}
	}
	for len(r) > 0 {
		if w, err := t.doc.measureWord(string(r)); err == nil && w <= maxW {
			break
		}
		r = r[:len(r)-1]
	}
	return string(r)
}

// renderCellImage draws the cell's image at ImageWidth × ImageHeight, or
// fitted into the content area with its aspect ratio kept, and aligns it
// with HAlign/VAlign.
func (t *Table) renderCellImage(c Cell, contentX, contentY, contentW, cellH float64, style CellStyle) error {
	x, y, w, h, err := cellImagePlace(c, contentX, contentY, contentW, cellH, style)
	if err != nil {
		return err
	}
	return t.doc.DrawImageBytes(c.Image, x, y, w, h)
}

// cellImagePlace is where renderCellImage draws the cell's image.
func cellImagePlace(c Cell, contentX, contentY, contentW, cellH float64, style CellStyle) (x, y, w, h float64, err error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(c.Image))
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("pdf: table cell image: %w", err)
	}
	if cfg.Width == 0 || cfg.Height == 0 {
		return 0, 0, 0, 0, fmt.Errorf("pdf: table cell image: empty image")
	}
	innerH := cellH - style.Padding.Top - style.Padding.Bottom
	if c.ImageWidth > 0 && c.ImageHeight > 0 {
		w, h = c.ImageWidth, c.ImageHeight
	} else {
		scale := math.Min(contentW/float64(cfg.Width), innerH/float64(cfg.Height))
		w, h = float64(cfg.Width)*scale, float64(cfg.Height)*scale
	}
	x, y = contentX, contentY
	switch style.HAlign {
	case HAlignCenter:
		x = contentX + (contentW-w)/2
	case HAlignRight:
		x = contentX + contentW - w
	}
	switch style.VAlign {
	case VAlignMiddle:
		y = contentY + (innerH-h)/2
	case VAlignBottom:
		y = contentY + innerH - h
	}
	return x, y, w, h, nil
}

// ─── Rich-span layout ──────────────────────────────────────────────────────

// spanRun is an internal segment produced by wrapSpans. A run that starts a
// new word on its line (not the first word) begins with the separating " ";
// a run that continues a word across a style change has none.
type spanRun struct {
	text      string
	fontName  string
	color     *Color
	underline bool
}

// spanFrag is the part of a word that lies in one span.
type spanFrag struct {
	text      string
	fontName  string
	color     *Color
	underline bool
}

// spanWord is a word of one or more fragments with no whitespace between
// them, or a hard newline.  split marks a piece of a long word that was
// split by character, so it is not split again.
type spanWord struct {
	frags   []spanFrag
	isBreak bool
	split   bool
	// sep is the style of the whitespace before the word, which reportlab
	// keeps with the fragment it is in ("a<i> </i>b" draws an italic
	// space); nil = the style of the word's first fragment.
	sep *spanFrag
}

// sepStyle is the style the separating space before w is measured and drawn in.
func (w spanWord) sepStyle() spanFrag {
	if w.sep != nil {
		return *w.sep
	}
	return w.frags[0]
}

func sameStyle(a, b spanFrag) bool {
	return a.fontName == b.fontName && colorEqual(a.color, b.color) && a.underline == b.underline
}

// spanWordWidth measures w, each fragment in its own font at size.
func (d *Document) spanWordWidth(w spanWord, size float64) float64 {
	width := 0.0
	for _, f := range w.frags {
		if f.fontName != "" && size > 0 {
			d.SetFont(f.fontName, size) //nolint:errcheck
		}
		if fw, err := d.measureWord(f.text); err == nil {
			width += fw
		}
	}
	return width
}

// appendSpanWord adds w to line, with a separating space when the line is
// not empty, merging runs of the same style.
func (d *Document) appendSpanWord(line *[]spanRun, w spanWord) {
	add := func(text string, f spanFrag) {
		if n := len(*line); n > 0 {
			last := &(*line)[n-1]
			if last.fontName == f.fontName && colorEqual(last.color, f.color) && last.underline == f.underline {
				last.text += text
				return
			}
		}
		*line = append(*line, spanRun{text: text, fontName: f.fontName, color: f.color, underline: f.underline})
	}
	for i, f := range w.frags {
		text := f.text
		if i == 0 && len(*line) > 0 {
			if sep := w.sepStyle(); !sameStyle(sep, f) {
				add(" ", sep)
			} else {
				text = " " + text
			}
		}
		add(text, f)
	}
}

// splitSpanWord cuts w by character as reportlab's _splitFragWord: a piece
// ends where the next character would pass maxWidth, the first measured from
// lineWidth (so it may be empty), the others from the start of a line; each
// character keeps the style of its fragment.  Every piece is marked split.
func (d *Document) splitSpanWord(w spanWord, lineWidth, maxWidth, size float64) []spanWord {
	var pieces []spanWord
	cur := spanWord{split: true}
	for _, f := range w.frags {
		if f.fontName != "" && size > 0 {
			d.SetFont(f.fontName, size) //nolint:errcheck
		}
		for _, r := range f.text {
			cw, err := d.measureWord(string(r))
			if err != nil {
				cw = 0
			}
			if lineWidth+cw > maxWidth && (len(cur.frags) > 0 || cw <= maxWidth) {
				pieces = append(pieces, cur)
				cur = spanWord{split: true}
				lineWidth = 0
			}
			if n := len(cur.frags); n > 0 && cur.frags[n-1].fontName == f.fontName && colorEqual(cur.frags[n-1].color, f.color) && cur.frags[n-1].underline == f.underline {
				cur.frags[n-1].text += string(r)
			} else {
				g := f
				g.text = string(r)
				cur.frags = append(cur.frags, g)
			}
			lineWidth += cw
		}
	}
	return append(pieces, cur)
}

// wrapSpans lays out a []RichSpan into wrapped lines suitable for rendering
// inside a table cell.  Each line is a []spanRun.  Only whitespace in the text
// separates words: a style change inside a word or before punctuation adds no
// space (as in a reportlab Paragraph).  Runs on the same line with the same
// FontName, Color and Underline are merged to reduce PDF draw calls.
//
//   - contentW: available horizontal width in points.
//   - defSize:  font size to use for measurement (should be positive).
//   - defFont:  fallback font name for runs that have no FontName set.
//
// The active font is left at the last measured run.
func (d *Document) wrapSpans(spans []RichSpan, contentW, defSize float64, defFont string) ([][]spanRun, error) {
	lines, _, err := d.wrapSpansBreaks(spans, contentW, defSize, defFont)
	return lines, err
}

// wrapSpansBreaks is wrapSpans, and per line whether an explicit line break
// (\n) ends it.
func (d *Document) wrapSpansBreaks(spans []RichSpan, contentW, defSize float64, defFont string) ([][]spanRun, []bool, error) {
	// ── Step 1: words of fragments, split at whitespace and newlines ──────
	var words []spanWord
	open := false       // the last word continues into the next span
	var space *spanFrag // the style of the whitespace since the last word
	for _, sp := range spans {
		f := spanFrag{fontName: sp.FontName, color: sp.Color, underline: sp.Underline}
		if f.fontName == "" {
			f.fontName = defFont
		}
		var b strings.Builder
		flush := func() {
			if b.Len() == 0 {
				return
			}
			f.text = b.String()
			b.Reset()
			if open {
				w := &words[len(words)-1]
				w.frags = append(w.frags, f)
			} else {
				words = append(words, spanWord{frags: []spanFrag{f}, sep: space})
				space = nil
			}
			open = true
		}
		for _, r := range sp.Text {
			switch {
			case r == '\n':
				flush()
				words = append(words, spanWord{isBreak: true})
				open = false
				space = nil
			case isBreakSpace(r):
				flush()
				open = false
				sf := f
				sf.text = ""
				space = &sf
			case r == '\u00ad':
				// A soft hyphen is not drawn (and here not a break point).
			default:
				b.WriteRune(r)
			}
		}
		flush()
	}

	if len(words) == 0 {
		return [][]spanRun{nil}, []bool{false}, nil
	}

	// ── Step 2: word-wrap into lines ──────────────────────────────────────
	var lines [][]spanRun
	var breaks []bool
	var curLine []spanRun
	curWidth := 0.0
	spacesWidth := 0.0 // the separating spaces on the current line

	// hard: an explicit line break ends the line.
	flushLine := func(hard bool) {
		lines = append(lines, curLine)
		breaks = append(breaks, hard)
		curLine = nil
		curWidth = 0.0
		spacesWidth = 0.0
	}

	for i := 0; i < len(words); i++ {
		w := words[i]
		if w.isBreak {
			flushLine(true)
			continue
		}

		wordWidth := d.spanWordWidth(w, defSize)

		// The separating space is measured in the font of the whitespace
		// before the word (see spanWord.sep).
		spaceWidth := 0.0
		if len(curLine) > 0 {
			if fn := w.sepStyle().fontName; fn != "" && defSize > 0 {
				d.SetFont(fn, defSize) //nolint:errcheck
			}
			spaceWidth, _ = d.pdf.MeasureTextWidth(" ")
		}
		// Wrap when the word would exceed the available width, plus the
		// SpaceShrinkage of the spaces the line would have.
		tooWide := curWidth+spaceWidth+wordWidth > contentW+d.spaceShrinkage*(spacesWidth+spaceWidth)
		if tooWide && d.splitLongWords && !w.split && wordWidth > contentW {
			// A long word: the first piece fills the rest of this line,
			// which then ends; the others follow as ordinary words.
			lineWidth := 0.0
			if len(curLine) > 0 {
				lineWidth = curWidth + spaceWidth
			}
			pieces := d.splitSpanWord(w, lineWidth, contentW, defSize)
			pieces[0].sep = w.sep
			first := pieces[0]
			if len(first.frags) > 0 {
				first.split = true
				words[i] = first
				w, wordWidth = first, d.spanWordWidth(first, defSize)
				d.appendSpanWord(&curLine, w)
			}
			flushLine(false)
			rest := make([]spanWord, 0, len(pieces)-1+len(words)-i-1)
			rest = append(rest, pieces[1:]...)
			rest = append(rest, words[i+1:]...)
			words = append(words[:i+1], rest...)
			continue
		}
		if len(curLine) > 0 && tooWide {
			flushLine(false)
			spaceWidth = 0
		}

		d.appendSpanWord(&curLine, w)
		curWidth += spaceWidth + wordWidth
		spacesWidth += spaceWidth
	}

	flushLine(false)
	return lines, breaks, nil
}

// WrapSpans lays out spans as a table cell does at maxWidth: one entry per
// line, each the runs of that line (a run that starts a new word after the
// first begins with its separating space).  Spans without a FontName use
// defFont; every run is measured at fontSize.  Explicit newlines are
// paragraph breaks; a trailing newline gives an empty last line.  The active
// font changes.
func (d *Document) WrapSpans(spans []RichSpan, maxWidth, fontSize float64, defFont string) ([][]RichSpan, error) {
	lines, err := d.wrapSpans(spans, maxWidth, fontSize, defFont)
	if err != nil {
		return nil, err
	}
	out := make([][]RichSpan, len(lines))
	for i, line := range lines {
		for _, r := range line {
			out[i] = append(out[i], RichSpan{Text: r.text, FontName: r.fontName, Color: r.color, Underline: r.underline})
		}
	}
	return out, nil
}

// spansOfLines turns wrapped lines back into spans that wrap to the same
// lines at the same width: a newline ends every line but the last.
func spansOfLines(lines [][]spanRun) []RichSpan {
	var out []RichSpan
	for i, line := range lines {
		for _, r := range line {
			out = append(out, RichSpan{Text: r.text, FontName: r.fontName, Color: r.color, Underline: r.underline})
		}
		if i < len(lines)-1 {
			if len(line) == 0 {
				out = append(out, RichSpan{Text: "\n"})
			} else {
				out[len(out)-1].Text += "\n"
			}
		}
	}
	return out
}

// renderCellSpans renders a []RichSpan inside the cell content area with the
// same vertical- and horizontal-alignment logic used by renderCellText.
func (t *Table) renderCellSpans(spans []RichSpan, contentX, contentY, contentW, cellH float64, style CellStyle) error {
	defFont, defSize := t.effectiveFont(style)

	// Activate default font so lineHeight() is consistent.
	if defFont != "" && defSize > 0 {
		if err := t.doc.SetFont(defFont, defSize); err != nil {
			return err
		}
	}

	lines, err := t.doc.wrapSpans(spans, contentW, defSize, defFont)
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		return nil
	}

	// Restore default font after wrapSpans may have changed it.
	if defFont != "" && defSize > 0 {
		t.doc.SetFont(defFont, defSize) //nolint:errcheck
	}

	lh := t.cellLineHeight(style)
	totalH := float64(len(lines)) * lh

	// ── Vertical start position ──────────────────────────────────────────
	startY := contentY
	switch style.VAlign {
	case VAlignMiddle:
		innerH := cellH - style.Padding.Top - style.Padding.Bottom
		startY = contentY + (innerH-totalH)/2
	case VAlignBottom:
		innerH := cellH - style.Padding.Top - style.Padding.Bottom
		startY = contentY + innerH - totalH
	}

	// ── Render each line ─────────────────────────────────────────────────
	for _, line := range lines {
		// Measure total line width for horizontal alignment.
		lineW := 0.0
		for _, run := range line {
			fn := run.fontName
			if fn == "" {
				fn = defFont
			}
			if fn != "" && defSize > 0 {
				t.doc.SetFont(fn, defSize) //nolint:errcheck
			}
			w, _ := t.doc.measureWord(run.text)
			lineW += w
		}

		lineX := contentX
		switch style.HAlign {
		case HAlignCenter:
			lineX = contentX + (contentW-lineW)/2
		case HAlignRight:
			lineX = contentX + contentW - lineW
		}

		// Render each run on this line.
		for _, run := range line {
			fn := run.fontName
			if fn == "" {
				fn = defFont
			}
			if fn != "" && defSize > 0 {
				if err := t.doc.SetFont(fn, defSize); err != nil {
					return fmt.Errorf("pdf: table span font %q: %w", fn, err)
				}
			}

			if run.color != nil {
				t.doc.SetTextColor(run.color.R, run.color.G, run.color.B)
			} else if style.TextColor != nil {
				t.doc.SetTextColor(style.TextColor.R, style.TextColor.G, style.TextColor.B)
			} else {
				t.doc.SetTextColor(0, 0, 0)
			}

			runY := startY + t.baselineShift(defSize)
			endX, err := t.doc.WriteLine(run.text, lineX, runY)
			if err != nil {
				return err
			}
			if run.underline || style.Underline {
				t.underlineRun(run, lineX, endX, runY, defSize, style)
			}
			lineX = endX
		}

		startY += lh
	}

	return nil
}

// sumF returns the sum of a float64 slice.
// colorEqual reports whether two *Color pointers represent the same color.
// Two nil pointers are equal; a nil and non-nil pointer are not.
func colorEqual(a, b *Color) bool {
	if a == b {
		return true // same pointer (including both nil)
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func sumF(values []float64) float64 {
	s := 0.0
	for _, v := range values {
		s += v
	}
	return s
}
