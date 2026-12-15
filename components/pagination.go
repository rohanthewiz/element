package components

import (
	"strconv"
	"strings"

	"github.com/rohanthewiz/element"
)

// -----------------------------------------------------------------------------
// Pagination Component
// -----------------------------------------------------------------------------

// Pagination renders page navigation controls.
type Pagination struct {
	CurrentPage int    // Current page number (1-based)
	TotalPages  int    // Total number of pages
	BaseURL     string // Page URL: the first %d is replaced with the page number; the rest is literal (no fmt verbs or %% escaping)
	ShowFirst   bool   // Show "First" link
	ShowLast    bool   // Show "Last" link
	Class       string // Additional CSS classes
}

// Render implements the element.Component interface.
func (p Pagination) Render(b *element.Builder) (x any) {
	if p.TotalPages <= 1 {
		return // Don't render if only one page
	}

	// An out-of-range page (0, negative, or past the end) would otherwise
	// show no page numbers and link "Prev" to a page that does not exist.
	// Clamp it the way ProgressBar and Tabs clamp their values. TotalPages is
	// at least 2 here, so the range is never empty.
	cur := min(max(p.CurrentPage, 1), p.TotalPages)

	navClass := "pagination"
	if p.Class != "" {
		navClass += " " + p.Class
	}

	b.NavClass(navClass, "aria-label", "Page navigation").R(
		b.UlClass("pagination-list").R(
			// First page link
			func() (x any) {
				if p.ShowFirst && cur > 1 {
					b.Li().R(
						b.AClass("pagination-link", "href", p.pageURL(1)).T("« First"),
					)
				}
				return
			}(),
			// Previous page link
			func() (x any) {
				if cur > 1 {
					b.Li().R(
						b.AClass("pagination-link", "href", p.pageURL(cur-1), "rel", "prev").T("‹ Prev"),
					)
				}
				return
			}(),
			// Page numbers (show current and neighbors)
			func() (x any) {
				start := max(1, cur-2)
				end := min(p.TotalPages, cur+2)

				for i := start; i <= end; i++ {
					liClass := "pagination-item"
					if i == cur {
						liClass += " active"
						b.LiClass(liClass).R(
							b.SpanClass("pagination-current", "aria-current", "page").T(strconv.Itoa(i)),
						)
					} else {
						b.LiClass(liClass).R(
							b.AClass("pagination-link", "href", p.pageURL(i)).T(strconv.Itoa(i)),
						)
					}
				}
				return
			}(),
			// Next page link
			func() (x any) {
				if cur < p.TotalPages {
					b.Li().R(
						b.AClass("pagination-link", "href", p.pageURL(cur+1), "rel", "next").T("Next ›"),
					)
				}
				return
			}(),
			// Last page link
			func() (x any) {
				if p.ShowLast && cur < p.TotalPages {
					b.Li().R(
						b.AClass("pagination-link", "href", p.pageURL(p.TotalPages)).T("Last »"),
					)
				}
				return
			}(),
		),
	)
	return
}

// pageURL returns BaseURL with its first "%d" replaced by page n.
//
// It deliberately does not use fmt.Sprintf: BaseURL is a URL, and URLs carry
// percent-encoding that fmt reads as verbs. With fmt, "/q?s=a%20b&page=%d"
// became "/q?s=a                  10&page=%!d(MISSING)" ("%20b" is a 20-wide
// binary verb that swallows the page number), and an empty BaseURL became
// "%!(EXTRA int=1)". Plain replacement keeps every other byte literal and
// skips fmt's formatting machinery.
//
// Callers who doubled their percent signs for fmt ("a%%20b") now get "%%20"
// verbatim, and other verbs ("%03d", "%v") are no longer substituted: only
// "%d" was ever documented.
func (p Pagination) pageURL(n int) string {
	return strings.Replace(p.BaseURL, "%d", strconv.Itoa(n), 1)
}
