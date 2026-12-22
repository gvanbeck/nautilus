# Changelog

All notable changes to this project will be documented in this file.

---

## v0.6.0 — 2026-12-22

### New features

#### Layout (`pdf/layout`)

- `ParagraphStyle.FontSizeBaseline` puts the first baseline of each line one
  font size below its top, as a ReportLab `Paragraph` does, instead of at the
  font's typographic ascent. Plain text and spans both follow it; wrapping,
  heights and `Split` stay unchanged and emoji still draw as images.

#### Text (`pdf`)

- `Document.TypoAscender` returns the typographic ascent of the active font at
  its current size: the shift `TableConfig.FontSizeBaseline` and
  `ParagraphStyle.FontSizeBaseline` apply.

### Documentation

- The layout guide lists `ParagraphStyle.FontSizeBaseline`.

---

## v0.5.0 — 2026-12-21

### New features

#### Tables (`pdf`)

- `CellStyle.LineHeight`: per-cell line spacing (measure, draw, rotate,
  split), for cells in another font size than their table.

---

## v0.4.0 — 2026-12-16

### New features

#### Tables (`pdf`)

- `Cell.Image` draws a PNG or JPEG inside the cell's content area, scaled to
  fit with its aspect ratio kept and placed by `HAlign`/`VAlign`.
- `Document.DrawImageBytes` draws an image held in memory, next to the
  path-based `DrawImage`.
- `CellStyle.Underline` underlines each text line; `CellStyle.NoWrap` keeps
  each explicit line on one line, truncated to the cell width.
- `Row.KeepWithNext` keeps a row and the next N rows in one row group, so a
  page break never falls between them.
- `Table.Prepare` returns a `PreparedTable`: the resolved row groups with their
  heights (`Groups`) and `DrawGroups` to draw any run of groups at any
  position. `Table.Draw` is built on it.

#### Text (`pdf`)

- `Document.WriteBaseline` draws text with its baseline at y (reportlab's
  `drawString`), next to `WriteLine`, which takes the top of the line.

#### Page numbers (`pdf`)

- `Document.SetPageOverlay` draws on every page when the document is written,
  with `PageInfo.Total` known: "Page N of M" with one layout pass instead of
  `Build`'s two. What it draws lies on top of the page, blank pages included.

#### Many documents and concurrency (`pdf`)

- `Save` and `Output` build and compress the page contents, embedded fonts
  and ToUnicode maps on up to `runtime.GOMAXPROCS(0)` goroutines while the
  objects are still written in order; the bytes do not change. Set
  `Config.Workers` to cap the goroutines (1 writes on the calling goroutine).
- `FontCache` (`Config.FontCache`) parses a font file once for all documents
  that share the cache, also when they are made on different goroutines.

#### Layout (`pdf/layout`)

- `layout.Table` turns a `pdf.Table` into a flowable that splits only between
  row groups (never inside a rowspan or a `KeepWithNext` run), so tables
  paginate inside a `DocTemplate` like any other content.
- `layout.Table.SplitTallerThan` with `pdf.Row.SplitInRow` splits a row that
  does not fit any frame at a line boundary (`PreparedTable.SplitRow`),
  reportlab's splitInRow for a tall row.
- `pdf.NoBorder` (a `BorderSpec` with negative thickness) draws no line, also
  where the table default would draw one.

#### ReportLab compatibility (`pdf`, `pdf/layout`)

Options and behaviour that let a document match a ReportLab (platypus)
rendering line for line; most are opt-in, so existing output does not change.

- Text: `Config.SpaceShrinkage` lets a line overrun its width by a fraction of its
  spaces, and a wrapped line that is still too wide shrinks its spaces from
  the left edge (reportlab's negative word space); `Config.SplitLongWords` splits a
  word wider than the column by character, where a no-break space does not
  break; a soft hyphen is not drawn and is a break point with a hyphen.
- Tables: `TableConfig.LineHeight` and `TableConfig.FontSizeBaseline` (first
  baseline one font size down, also for `Rotate90` text); `CellStyle.Rotate90`
  with `CellStyle.RotatedLeft`; `CellStyle.Overflow` draws a `NoWrap` line whole past
  the cell edge; `Cell.ImageWidth`/`ImageHeight` draw an image at a fixed
  size; `Row.Overlays` draw a cell on top of a row from its own column, as a
  later ReportLab SPAN; `Cell.Draw` lets a cell draw content of its own, with
  `Document.StrokeCircle` for a Bézier circle.
- Table row splits (`Row.SplitInRow`): spans glue across style changes and
  keep their underline (`PreparedTable.SplitRow`); a split keeps the lines it
  wrapped, also in a row of fixed height; `TableConfig.SplitAfterBreakBlank`
  starts the moved part after an explicit break with an empty line, as
  `Paragraph.split`; `TableConfig.SplitNoOrphans` splits a cell that does not
  fit whole only when at least two of its lines stay (allowOrphans=0).
- Cell paragraphs: `CellStyle.FragParagraph` (a paragraph of several
  fragments: an empty split piece leaves no space at the line's end) and
  `CellStyle.NoEmoji` (emoji measured and drawn as text); a cell narrower than
  its padding wraps and draws its text past the cell, as a ReportLab
  Paragraph.
- Emoji: `Config.EmojiTextFallback` splits an unknown emoji cluster the way
  emojipy matches text (the longest known runs as images, the other runes as
  text); an unresolved ZWJ sequence is drawn as its resolved parts.
- Layout: `ParagraphStyle.NoOrphans` keeps a paragraph whole when only one
  line fits; `Paragraph.Spans` renders styled runs, wrapped and split by line;
  a flowable may overshoot the frame by 1e-6 pt (ReportLab's `_FUZZ`), so a
  float sum a hair short of an exact fit no longer opens an empty page.
- Fonts: a character outside the font is drawn as U+0000 when the font maps
  it (else glyph 0) and measured with glyph 0's width; the ToUnicode map has
  no entry for glyph 0 and writes a rune beyond the BMP as a surrogate pair;
  text positions and `/MediaBox` use ReportLab's `fp_str` instead of `%.2f`.

### Performance

The output stays byte for byte the same; measured on tables, long text,
repeated images and small documents, the time drops by 81–93 % and the
memory allocated by 59–92 %.

- Drawing a table no longer scans all cells for every row group (quadratic in
  the number of rows), and a cell's text is wrapped once instead of when it
  is measured and again when it is drawn.
- `emoji.Split` skips the grapheme scan for text that holds no emoji
  candidate and finds only grapheme boundaries otherwise (about 90× faster
  for plain text); it ran for every measured word.
- `SetFont` finds the font in a map instead of scanning every PDF object.
- Content streams are formatted with `strconv` instead of `fmt`, and zlib
  writers are reused instead of allocating a compressor per page and font.
- Measuring text no longer allocates per word or looks every glyph up twice;
  coordinates no longer allocate on every conversion.
- An image file drawn again is not read from disk again; the image cache is
  a map instead of a scan.
- `DrawImageBytes` recognises data it drew before by comparing it with the
  document's copy instead of hashing and copying it on every call: drawing
  a 640 KB PNG 200 times (an image in every table cell) takes 17 ms instead
  of 312 ms. Images are no longer copied a second time when embedded.
- PNGs with transparency are split into colour and alpha without growing the
  buffers pixel by pixel, and on a goroutine of their own from the moment
  they are drawn, overlapping with the layout of the rest of the document
  (unless `Config.Workers` is 1); GIFs are decoded and converted the same
  way. An error in such an image's data is then reported by `Save`/`Output`
  instead of the drawing call.
- A `NoWrap` cell is truncated with one measurement of its text instead of
  one per character taken off (quadratic in its length);
  `emoji.MayContainEmoji` tells when every prefix of a text is plain text.
- The font subset copies glyphs instead of appending them byte by byte, and
  the ToUnicode map is built in linear time; the resource dictionary is built
  in one buffer instead of a string concatenated per image and font.

### Fixes

- A page without a content stream (nothing drawn on it) was written with an
  empty `/Contents` value, a malformed dictionary: poppler then showed the
  next page's content on it. Such a page now has no `/Contents` key.
- `Build` gave the wrong total in "page N of M" when the page breaks
  depended on text or tables: its counting pass did not measure text
  (`WriteText` returned y unchanged, `MeasureText` 0) and gave every table
  row one line. The demo said "Page 25 of 24". The counting pass now lays
  the pages out on a scratch PDF exactly as the rendering pass does. Header
  and footer callbacks also run in it, with `PageInfo.Total` 0 as
  `PageInfo` documented, since a font they set changes the layout after
  them.
- A PNG with transparency whose image data is shorter than its size is an
  error instead of a panic.
- Writing a document a second time (`Save` and then `Output`) produced a
  broken PDF: the pages were added to the page tree again.
- `Save` and `Output` return an error from building an object or from the
  destination instead of dropping it and writing a broken PDF.
- The RC4 object key of an encrypted PDF was built in a slice shared between
  calls; harmless while one goroutine wrote the PDF, a data race with
  several.
- Interlaced (Adam7) and 16-bit PNGs no longer fail with "Interlacing not
  supported" / "16-bit depth not supported": they are decoded and re-encoded
  as a plain 8-bit PNG before embedding (the same pixels; 16-bit channels
  round down to 8 bits).
- `emoji.Split` returns one segment per emoji cluster, as `KindEmoji`
  documents: consecutive emojis (`🎅🎆`) used to merge into one segment, which
  the resolver could not find and which measured as a single emoji.

---

## v0.2.0 — 2026-03-27

### New features

#### RML — XML-based document description (`pdf/rml`)

A new package that lets you define complete PDF documents in XML without writing
Go rendering code.  Declare fonts, page templates, paragraph styles, table
styles, and story content in a single `.rml` file.

- `rml.ParseFile(path, opts)` and `rml.Parse(r, opts)` return a ready-to-save
  `*pdf.Document`.
- Supports `<registerTTFont>` and `<registerFontFamily>` in `<docinit>`.
- Full page template support: `<pageTemplate>`, `<frame>`, `<pageGraphics>`
  with drawing commands (`<drawString>`, `<lines>`, `<rect>`, `<setFont>`,
  `<fill>`, `<stroke>`, `<saveState>`, `<restoreState>`, etc.).
- Stylesheet: `<paraStyle>` and `<blockTableStyle>` with line styling,
  background colors, alignment, and padding.
- Story elements: `<para>`, `<blockTable>`, `<image>`, `<ul>`, `<ol>`,
  `<spacer>`, `<hr>`, `<indent>`, `<keepTogether>`, `<condPageBreak>`,
  `<pageBreak>`, `<frameBreak>`, `<nextPageTemplate>`.
- Inline markup in paragraphs: `<b>`, `<i>`, `<u>`.
- Page number variable `%p` in page graphics.
- New example: [`examples/rml`](examples/rml/main.go) with a full invoice
  template ([`examples/rml/invoice.rml`](examples/rml/invoice.rml)).
- New documentation: [docs/rml-guide.en.md](docs/rml-guide.en.md) /
  [docs/rml-guide.md](docs/rml-guide.md).

#### HTML table parsing and rendering (`pdf/html`, `pdf`)

- New `html.ParseTable(string)` function parses a `<table>` element into an
  `html.HtmlTable` structure.
- Supported structural elements: `<table>`, `<caption>`, `<thead>`, `<tbody>`,
  `<tfoot>`, `<tr>`, `<th>`, `<td>`.
- Supported attributes: `colspan`, `rowspan`, `align`, `valign`, `bgcolor`,
  `nowrap`, `width`, and inline `style` properties (`background-color`,
  `color`, `text-align`, `vertical-align`, `font-weight`).
- Cell content supports inline HTML tags and `<br>`.
- New `doc.TableFromHTML(htmlTable, TableConfig, HtmlTableOptions)` converts a
  parsed `HtmlTable` to a `pdf.Table` with full colspan/rowspan and rich-span
  support.
- New `pdf.HtmlTableOptions` with `SpanFontFor`, `HeaderStyle`, `FooterStyle`.
- New `doc.WriteHTMLSpans(spans, fontFor, fontSize, x, y)` renders a
  `[]html.Span` inline, including automatic underline and strikethrough
  decoration.
- Color parsing in table attributes supports named colors, `#RRGGBB`, `#RGB`,
  and `rgb(r,g,b)`.

#### Extended inline HTML tag support (`pdf/html`)

The `html.Style` struct and `html.Parse` gained two new formatting flags:

- `Strikethrough` — set by `<s>`, `<strike>`, `<del>`
- `Monospace` — set by `<code>`, `<tt>`, `<kbd>`, `<samp>`

Additional italic aliases recognized: `<cite>`, `<var>`, `<dfn>`.
Additional underline alias: `<ins>`.

#### Struct-driven table cells (`pdf`)

New `pdf.CellsFromStruct` and `pdf.HeaderCellsFromStruct` generate table cells
directly from exported struct fields, driven by the `cell` struct tag.

Tag syntax supports: `text`, `format`, `header`, `halign`, `valign`, `bold`,
`font`, `size`, `bg`, `color`, `border`, `colspan`, `rowspan`, and `-` to skip
a field.

```go
type Item struct {
    Name  string  `cell:"halign=left"`
    Price float64 `cell:"halign=right;format=%.2f"`
    Stock int     `cell:"halign=center"`
}
cells := pdf.CellsFromStruct(item)
```

New example: [`examples/celltag`](examples/celltag/main.go).

### Improvements

#### Table (`pdf/table.go`)

Significant internal improvements and additions to the `pdf.Table` rendering
engine (396 lines added), including improved row-span handling, continuation
page logic, and support for the rich-span cells used by `TableFromHTML`.

#### Layout guide updated (`docs/layout-guide.md`)

The Dutch layout guide received 124 lines of additions keeping it in sync with
the English version.

### New documentation

- [docs/chart-guide.en.md](docs/chart-guide.en.md) — complete chart developer
  guide covering all 20 chart types with configuration reference and examples.
- [docs/chart-guide.md](docs/chart-guide.md) — Dutch version.
- [docs/html-guide.en.md](docs/html-guide.en.md) — inline HTML and HTML table
  rendering guide.
- [docs/html-guide.md](docs/html-guide.md) — Dutch version.
- [docs/rml-guide.en.md](docs/rml-guide.en.md) — RML user guide (English).
- [docs/rml-guide.md](docs/rml-guide.md) — RML user guide (Dutch).

### Examples

| Example | What's new |
|---------|-----------|
| [`examples/rml`](examples/rml/main.go) | New — full invoice rendered from an `.rml` file |
| [`examples/celltag`](examples/celltag/main.go) | New — struct-driven table generation |
| [`examples/html`](examples/html/main.go) | Extended to cover HTML table parsing and `WriteHTMLSpans` |
| All examples | Output PDFs committed alongside source |

---

## v0.1.0 — 2026-03-19

Initial public release.

- Core `pdf.Document` with text, borders, frames, tables, images, drawing
  primitives, headers/footers, two-pass `Build`, emoji, and RTL support.
- Layout engine: `DocTemplate`, `PageTemplate`, `LayoutFrame`, `Paragraph`,
  `Spacer`, `HRFlowable`, `KeepTogether`, action flowables.
- 20 chart types with Highcharts-style declarative API and `chart.NewFlowable`
  integration.
- Inline HTML span parsing (`<b>`, `<i>`, `<u>`, class attributes).
- Examples: `basic`, `html`, `layout`, `rtl`, `chart`.
- Documentation: [docs/layout-guide.en.md](docs/layout-guide.en.md) /
  [docs/layout-guide.md](docs/layout-guide.md).
