package pdf

import "fmt"

// PageInfo holds the page numbering context passed to header and footer
// functions.
type PageInfo struct {
	// Number is the 1-based index of the current page.
	Number int

	// Total is the total number of pages in the document.
	// It is 0 when the total is not yet known (e.g. during the counting pass
	// of Build, or when SetTotalPages has not been called).
	Total int
}

// HeaderFunc is a callback invoked at the start of every page, before any
// user content is written.  Use it to draw logos, document titles, or
// decorative rules in the top margin area.
//
// The function receives the Document (so it can call SetFont, WriteLine, etc.)
// and a PageInfo with the current and total page counts.
type HeaderFunc func(doc *Document, info PageInfo)

// FooterFunc is a callback invoked at the end of every page, after all user
// content has been written for that page.  Use it to render page numbers,
// dates, or horizontal rules in the bottom margin area.
type FooterFunc func(doc *Document, info PageInfo)

// SetHeader registers fn as the header callback.  It is called automatically
// each time AddPage is invoked.  Pass nil to remove a previously set header.
//
// Example – centred page title:
//
//	doc.SetHeader(func(d *pdf.Document, info pdf.PageInfo) {
//	    d.SetFont("regular", 9)
//	    d.SetTextColor(120, 120, 120)
//	    d.WriteLine("My Document", 50, 15)
//	})
func (d *Document) SetHeader(fn HeaderFunc) {
	d.header = fn
}

// SetFooter registers fn as the footer callback.  It is called automatically
// at the end of each page (when the next page begins, or at save time for the
// last page).  Pass nil to remove a previously set footer.
//
// Example – right-aligned "Page N of M":
//
//	doc.SetFooter(func(d *pdf.Document, info pdf.PageInfo) {
//	    d.SetFont("regular", 9)
//	    d.SetTextColor(120, 120, 120)
//	    label := fmt.Sprintf("Page %d of %d", info.Number, info.Total)
//	    d.WriteLine(label, 50, d.PageHeight()-20)
//	})
func (d *Document) SetFooter(fn FooterFunc) {
	d.footer = fn
}

// OverlayFunc draws on a page once the document is complete; see
// SetPageOverlay.
type OverlayFunc func(doc *Document, info PageInfo)

// SetPageOverlay registers fn to draw on every page when the document is
// written (Save, Output), with PageInfo.Total the number of pages: "Page N
// of M" in a single pass, without Build.  fn runs once per page, in page
// order, and what it draws lies on top of the page, in the graphics state the
// page's content left behind (as for a footer): set the font and the colours
// it uses.  It runs after the
// layout, so state from laying a page out (a chapter title, say) has to be
// kept per page by the caller.  Pages added after a write get the overlay at
// the next write.  Pass nil to remove it.
//
// Example – right-aligned "Page N of M":
//
//	doc.SetPageOverlay(func(d *pdf.Document, info pdf.PageInfo) {
//	    d.SetFont("regular", 8)
//	    d.SetTextColor(120, 120, 120)
//	    label := fmt.Sprintf("Page %d of %d", info.Number, info.Total)
//	    w, _ := d.MeasureText(label)
//	    d.WriteLine(label, d.ContentRightX()-w, d.PageHeight()-20)
//	})
func (d *Document) SetPageOverlay(fn OverlayFunc) {
	d.overlay = fn
}

// renderOverlays runs the overlay on the pages it has not drawn on yet, and
// then returns drawing to the last page.
func (d *Document) renderOverlays() error {
	total := d.pdf.GetNumberOfPages()
	if d.overlay == nil || d.overlaid >= total {
		return nil
	}
	for n := d.overlaid + 1; n <= total; n++ {
		if err := d.pdf.DrawOnPage(n); err != nil {
			return fmt.Errorf("pdf: page overlay: %w", err)
		}
		d.overlay(d, PageInfo{Number: n, Total: total})
	}
	d.overlaid = total
	if err := d.pdf.DrawOnPage(total); err != nil {
		return fmt.Errorf("pdf: page overlay: %w", err)
	}
	return nil
}

// SetTotalPages explicitly sets the total page count used in PageInfo.Total.
// Call this when you know the page count upfront and do not need the two-pass
// Build approach.
//
// SetTotalPages and Build are mutually exclusive; Build overwrites the value
// set here.
func (d *Document) SetTotalPages(n int) {
	d.totalPages = n
}

// Build executes fn twice to support headers and footers that display the
// total page count ("Page N of M").
//
// First pass (counting): fn lays the pages out on a scratch PDF that is
// thrown away, exactly as in the second pass: text is measured and wrapped,
// tables are sized, and headers and footers run (with PageInfo.Total 0),
// so the pages break where they will in the PDF.  Only images are not
// embedded.  The number of pages it adds becomes the total.  fn must make
// the same layout both times and must not rely on side-effects that persist
// between passes.
//
// Second pass (rendering): fn is called again, from the state the document
// had before the first pass, with the total page count available in every
// PageInfo.Total field.
//
// Fonts must be registered with RegisterFont before calling Build (or inside
// fn, which registers them in both passes).
//
// Example:
//
//	doc.SetHeader(func(d *pdf.Document, info pdf.PageInfo) {
//	    d.SetFont("regular", 9)
//	    d.WriteLine(fmt.Sprintf("Page %d of %d", info.Number, info.Total), 50, 15)
//	})
//
//	doc.Build(func() {
//	    for _, section := range sections {
//	        doc.AddPage()
//	        doc.SetFont("regular", 12)
//	        doc.WriteText(section.Body, 50, 60, 495)
//	    }
//	})
//
//	doc.Save("report.pdf")
func (d *Document) Build(fn func()) {
	// ── Phase 1: counting pass ──────────────────────────────────────────
	// On a scratch PDF with the same fonts; the document's own state (the
	// active font, the line height, the callbacks) is put back afterwards.
	saved := *d
	scratch := d.newPDF()
	scratch.AddFontsFrom(d.pdf) //nolint:errcheck // never fails for registered fonts
	d.pdf = scratch
	d.countingMode = true
	d.totalPages = 0 // not known yet, also after SetTotalPages or a Build before
	d.pageCount = 0
	d.lastFooterPage = 0
	fn()
	d.renderFooterIfNeeded()
	total := d.pageCount

	// ── Phase 2: rendering pass ─────────────────────────────────────────
	*d = saved
	d.totalPages = total
	d.countingMode = false
	d.pageCount = 0
	d.lastFooterPage = 0
	fn()
}
