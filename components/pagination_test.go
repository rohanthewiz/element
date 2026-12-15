package components

import (
	"strings"
	"testing"

	"github.com/rohanthewiz/element"
)

func TestPagination_Render(t *testing.T) {
	tests := []struct {
		name     string
		pg       Pagination
		contains []string
	}{
		{
			name: "basic pagination",
			pg: Pagination{
				CurrentPage: 3,
				TotalPages:  10,
				BaseURL:     "/page/%d",
			},
			contains: []string{
				"<nav",
				`class="pagination"`,
				`aria-label="Page navigation"`,
				`class="pagination-list"`,
				`href="/page/2"`, // Prev
				"‹ Prev",
				`href="/page/4"`, // Next
				"Next ›",
				`class="pagination-item active"`,
				`class="pagination-current"`,
				">3<", // Current page
			},
		},
		{
			name: "first page - no prev",
			pg: Pagination{
				CurrentPage: 1,
				TotalPages:  5,
				BaseURL:     "/page/%d",
			},
			contains: []string{
				"Next ›",
			},
		},
		{
			name: "last page - no next",
			pg: Pagination{
				CurrentPage: 5,
				TotalPages:  5,
				BaseURL:     "/page/%d",
			},
			contains: []string{
				"‹ Prev",
			},
		},
		{
			name: "with first and last links",
			pg: Pagination{
				CurrentPage: 5,
				TotalPages:  10,
				BaseURL:     "/page/%d",
				ShowFirst:   true,
				ShowLast:    true,
			},
			contains: []string{
				"« First",
				`href="/page/1"`,
				"Last »",
				`href="/page/10"`,
			},
		},
		{
			name: "page numbers shown",
			pg: Pagination{
				CurrentPage: 5,
				TotalPages:  10,
				BaseURL:     "/page/%d",
			},
			contains: []string{
				`href="/page/3"`, // CurrentPage - 2
				`href="/page/4"`, // CurrentPage - 1
				// Page 5 is current (no href)
				`href="/page/6"`, // CurrentPage + 1
				`href="/page/7"`, // CurrentPage + 2
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := element.NewBuilder()
			tt.pg.Render(b)
			got := b.String()

			for _, want := range tt.contains {
				if !strings.Contains(got, want) {
					t.Errorf("Pagination.Render() missing %q\ngot: %s", want, got)
				}
			}
		})
	}
}

func TestPagination_Render_SinglePage(t *testing.T) {
	b := element.NewBuilder()
	pg := Pagination{
		CurrentPage: 1,
		TotalPages:  1,
		BaseURL:     "/page/%d",
	}
	pg.Render(b)
	got := b.String()

	if got != "" {
		t.Errorf("Pagination with single page should render nothing, got: %s", got)
	}
}

func TestPagination_Render_ZeroPages(t *testing.T) {
	b := element.NewBuilder()
	pg := Pagination{
		CurrentPage: 1,
		TotalPages:  0,
		BaseURL:     "/page/%d",
	}
	pg.Render(b)
	got := b.String()

	if got != "" {
		t.Errorf("Pagination with zero pages should render nothing, got: %s", got)
	}
}

func TestPagination_Render_FirstPage_NoFirstLink(t *testing.T) {
	b := element.NewBuilder()
	pg := Pagination{
		CurrentPage: 1,
		TotalPages:  5,
		BaseURL:     "/page/%d",
		ShowFirst:   true,
	}
	pg.Render(b)
	got := b.String()

	if strings.Contains(got, "« First") {
		t.Errorf("First page should not show 'First' link, got: %s", got)
	}
}

func TestPagination_Render_LastPage_NoLastLink(t *testing.T) {
	b := element.NewBuilder()
	pg := Pagination{
		CurrentPage: 5,
		TotalPages:  5,
		BaseURL:     "/page/%d",
		ShowLast:    true,
	}
	pg.Render(b)
	got := b.String()

	if strings.Contains(got, "Last »") {
		t.Errorf("Last page should not show 'Last' link, got: %s", got)
	}
}

func TestPagination_Render_FirstPage_NoPrev(t *testing.T) {
	b := element.NewBuilder()
	pg := Pagination{
		CurrentPage: 1,
		TotalPages:  5,
		BaseURL:     "/page/%d",
	}
	pg.Render(b)
	got := b.String()

	if strings.Contains(got, "‹ Prev") {
		t.Errorf("First page should not show 'Prev' link, got: %s", got)
	}
}

func TestPagination_Render_LastPage_NoNext(t *testing.T) {
	b := element.NewBuilder()
	pg := Pagination{
		CurrentPage: 5,
		TotalPages:  5,
		BaseURL:     "/page/%d",
	}
	pg.Render(b)
	got := b.String()

	if strings.Contains(got, "Next ›") {
		t.Errorf("Last page should not show 'Next' link, got: %s", got)
	}
}

func TestPagination_Render_PageRangeAtStart(t *testing.T) {
	b := element.NewBuilder()
	pg := Pagination{
		CurrentPage: 1,
		TotalPages:  10,
		BaseURL:     "/page/%d",
	}
	pg.Render(b)
	got := b.String()

	// Should show pages 1, 2, 3 (current-2 to current+2, but min is 1)
	if !strings.Contains(got, `href="/page/2"`) {
		t.Errorf("Should show page 2, got: %s", got)
	}
	if !strings.Contains(got, `href="/page/3"`) {
		t.Errorf("Should show page 3, got: %s", got)
	}
}

func TestPagination_Render_PageRangeAtEnd(t *testing.T) {
	b := element.NewBuilder()
	pg := Pagination{
		CurrentPage: 10,
		TotalPages:  10,
		BaseURL:     "/page/%d",
	}
	pg.Render(b)
	got := b.String()

	// Should show pages 8, 9, 10 (current-2 to current+2, but max is 10)
	if !strings.Contains(got, `href="/page/8"`) {
		t.Errorf("Should show page 8, got: %s", got)
	}
	if !strings.Contains(got, `href="/page/9"`) {
		t.Errorf("Should show page 9, got: %s", got)
	}
}

func TestPagination_AriaCurrentAndRel(t *testing.T) {
	b := element.NewBuilder()
	Pagination{CurrentPage: 3, TotalPages: 10, BaseURL: "/page/%d", Class: "compact"}.Render(b)
	got := b.String()

	for _, want := range []string{
		`aria-current="page"`, `rel="prev"`, `rel="next"`, `class="pagination compact"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Pagination.Render() missing %q\ngot: %s", want, got)
		}
	}
}

// BaseURL is literal apart from its first %d. It used to go through
// fmt.Sprintf, which read percent-encoding as verbs ("%20b" swallowed the
// page number) and turned an empty BaseURL into "%!(EXTRA int=1)".
func TestPagination_BaseURLIsLiteral(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		want    []string
	}{
		{"percent-encoded", "/q?s=a%20b&page=%d",
			[]string{`href="/q?s=a%20b&page=1"`, `href="/q?s=a%20b&page=3"`}},
		{"empty", "", []string{`href=""`}},
		{"only the first %d", "/p/%d?from=%d", []string{`href="/p/1?from=%d"`, `href="/p/3?from=%d"`}},
		{"doubled percent is not unescaped", "/q?s=a%%20b&page=%d", []string{`href="/q?s=a%%20b&page=1"`}},
		{"other verbs are not substituted", "/p/%03d", []string{`href="/p/%03d"`}},
		{"no placeholder", "/all", []string{`href="/all"`}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := element.NewBuilder()
			Pagination{CurrentPage: 2, TotalPages: 3, BaseURL: tt.baseURL}.Render(b)
			got := b.String()

			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q\ngot: %s", want, got)
				}
			}
			// Any fmt error marker means the URL went through fmt
			for _, bad := range []string{"%!", "MISSING", "EXTRA"} {
				if strings.Contains(got, bad) {
					t.Errorf("fmt error marker %q in output\ngot: %s", bad, got)
				}
			}
		})
	}
}

// An out-of-range CurrentPage is clamped to [1, TotalPages]. Unclamped, page
// 0 showed no current page and page 99 linked "Prev" to page 98 and showed
// no page numbers at all.
func TestPagination_ClampsCurrentPage(t *testing.T) {
	tests := []struct {
		name    string
		current int
		want    []string
		notWant []string
	}{
		{"zero is page 1", 0,
			[]string{`aria-current="page">1</span>`, `href="/page/2" rel="next"`, `href="/page/3"`, `href="/page/10">Last`},
			[]string{"‹ Prev", "« First", `href="/page/-`, `href="/page/0"`}},
		{"negative is page 1", -4,
			[]string{`aria-current="page">1</span>`, `href="/page/2" rel="next"`},
			[]string{"‹ Prev", `href="/page/-`}},
		{"past the end is the last page", 99,
			[]string{`aria-current="page">10</span>`, `href="/page/9" rel="prev"`, `href="/page/8"`, `href="/page/1">« First`},
			[]string{"Next ›", "Last »", `href="/page/98"`, `href="/page/11"`}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := element.NewBuilder()
			Pagination{CurrentPage: tt.current, TotalPages: 10, BaseURL: "/page/%d", ShowFirst: true, ShowLast: true}.Render(b)
			got := b.String()

			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q\ngot: %s", want, got)
				}
			}
			for _, bad := range tt.notWant {
				if strings.Contains(got, bad) {
					t.Errorf("should not contain %q\ngot: %s", bad, got)
				}
			}
		})
	}
}
