package components

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/rohanthewiz/element"
)

func TestTable_Render(t *testing.T) {
	tests := []struct {
		name     string
		table    Table
		contains []string
	}{
		{
			name: "basic table with headers and rows",
			table: Table{
				Headers: []string{"Name", "Age"},
				Rows: [][]any{
					{"Alice", 30},
					{"Bob", 25},
				},
			},
			contains: []string{
				"<table",
				"<thead>",
				"<th>Name</th>",
				"<th>Age</th>",
				"</thead>",
				"<tbody>",
				"<tr>",
				"<td>Alice</td>",
				"<td>30</td>",
				"<td>Bob</td>",
				"<td>25</td>",
				"</tbody>",
				"</table>",
			},
		},
		{
			name: "table without headers",
			table: Table{
				Rows: [][]any{
					{"Cell1", "Cell2"},
				},
			},
			contains: []string{
				"<table",
				"<tbody>",
				"<td>Cell1</td>",
				"<td>Cell2</td>",
				"</tbody>",
			},
		},
		{
			name: "striped table",
			table: Table{
				Headers: []string{"Col1"},
				Rows:    [][]any{{"Data"}},
				Striped: true,
			},
			contains: []string{
				`class="table table-striped"`,
			},
		},
		{
			name: "bordered table",
			table: Table{
				Headers:  []string{"Col1"},
				Rows:     [][]any{{"Data"}},
				Bordered: true,
			},
			contains: []string{
				`class="table table-bordered"`,
			},
		},
		{
			name: "custom class table",
			table: Table{
				Headers: []string{"Col1"},
				Rows:    [][]any{{"Data"}},
				Class:   "custom-table",
			},
			contains: []string{
				`class="custom-table"`,
			},
		},
		{
			name: "striped and bordered table",
			table: Table{
				Headers:  []string{"Col1"},
				Rows:     [][]any{{"Data"}},
				Striped:  true,
				Bordered: true,
			},
			contains: []string{
				"table-striped",
				"table-bordered",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := element.NewBuilder()
			tt.table.Render(b)
			got := b.String()

			for _, want := range tt.contains {
				if !strings.Contains(got, want) {
					t.Errorf("Table.Render() missing %q\ngot: %s", want, got)
				}
			}
		})
	}
}

func TestTable_Render_NoHeaders(t *testing.T) {
	b := element.NewBuilder()
	table := Table{
		Rows: [][]any{{"A", "B"}},
	}
	table.Render(b)
	got := b.String()

	if strings.Contains(got, "<thead>") {
		t.Errorf("Table without headers should not render thead, got: %s", got)
	}
}

type tdLink struct{ href, label string }

func (l tdLink) Render(b *element.Builder) (x any) {
	b.A("href", l.href).T(l.label)
	return
}

func TestTable_Render_Advanced(t *testing.T) {
	tests := []struct {
		name        string
		table       Table
		contains    []string
		notContains []string
	}{
		{
			name: "columns with alignment and classes",
			table: Table{
				Columns: []Column{
					{Header: "Item"},
					{Header: "Qty", Align: "right", Class: "qty-cell", HeaderClass: "qty-head"},
				},
				Rows: [][]any{{"Widget", 42}},
			},
			contains: []string{
				`<th class="qty-head" style="text-align:right">Qty</th>`,
				`<td class="qty-cell" style="text-align:right">42</td>`,
				"<td>Widget</td>",
			},
		},
		{
			name: "caption and footer rows",
			table: Table{
				Headers:    []string{"Product", "Price"},
				Rows:       [][]any{{"Widget", 9.99}},
				FooterRows: [][]any{{"Total", 9.99}},
				Caption:    "Q3 Sales",
			},
			contains: []string{
				"<caption>Q3 Sales</caption>",
				"<tfoot>",
				"<td>Total</td>",
				"</tfoot>",
			},
		},
		{
			name: "empty message when no rows",
			table: Table{
				Headers:      []string{"A", "B", "C"},
				EmptyMessage: "No records found",
			},
			contains: []string{
				`<td class="table-empty" colspan="3">No records found</td>`,
			},
		},
		{
			name: "component cells render in place",
			table: Table{
				Headers: []string{"Name", "Action"},
				Rows: [][]any{
					{"Alice", tdLink{href: "/users/1", label: "Edit"}},
				},
			},
			contains: []string{
				`<td><a href="/users/1">Edit</a></td>`,
			},
		},
		{
			name: "row class hook",
			table: Table{
				Headers: []string{"Status"},
				Rows:    [][]any{{"ok"}, {"failed"}},
				RowClass: func(i int, row []any) string {
					if row[0] == "failed" {
						return "row-error"
					}
					return ""
				},
			},
			contains: []string{
				`<tr class="row-error">`,
				"<tr>",
			},
		},
		{
			name: "responsive wrapper and hover",
			table: Table{
				Headers:    []string{"A"},
				Rows:       [][]any{{"x"}},
				Hover:      true,
				Responsive: true,
			},
			contains: []string{
				`<div class="table-responsive">`,
				"table-hover",
			},
		},
		{
			name: "extra attrs pass through",
			table: Table{
				Headers: []string{"A"},
				Rows:    [][]any{{"x"}},
				Attrs:   []string{"id", "results", "data-page", "2"},
			},
			contains: []string{
				`id="results"`,
				`data-page="2"`,
			},
		},
		{
			name: "scalar cell types render without quotes or padding",
			table: Table{
				Rows: [][]any{{int64(7), 3.14, true, nil}},
			},
			contains: []string{
				"<td>7</td>",
				"<td>3.14</td>",
				"<td>true</td>",
				"<td></td>",
			},
			notContains: []string{"<thead>"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := element.NewBuilder()
			tt.table.Render(b)
			got := b.String()

			for _, want := range tt.contains {
				if !strings.Contains(got, want) {
					t.Errorf("Table.Render() missing %q\ngot: %s", want, got)
				}
			}
			for _, bad := range tt.notContains {
				if strings.Contains(got, bad) {
					t.Errorf("Table.Render() should not contain %q\ngot: %s", bad, got)
				}
			}
		})
	}
}

// Numeric cells are formatted with strconv.Append* into a stack buffer. The
// text must be exactly what strconv.Format* gave before, including values
// longer than the 32-byte buffer (1e308 is 309 digits in 'f' form).
func TestTable_NumericCellsFormatting(t *testing.T) {
	tests := []struct {
		v    any
		want string
	}{
		{0, "0"}, {-1, "-1"}, {math.MaxInt, strconv.Itoa(math.MaxInt)}, {math.MinInt, strconv.Itoa(math.MinInt)},
		{int64(math.MaxInt64), "9223372036854775807"}, {int64(math.MinInt64), "-9223372036854775808"},
		{uint64(math.MaxUint64), "18446744073709551615"},
		// Negative zero needs math.Copysign: in Go the literal -0.0 is +0.
		{3.14, "3.14"}, {0.0, "0"}, {math.Copysign(0, -1), "-0"}, {1e21, "1000000000000000000000"},
		{5e-324, strconv.FormatFloat(5e-324, 'f', -1, 64)},
		{1e308, strconv.FormatFloat(1e308, 'f', -1, 64)},
		{math.NaN(), "NaN"}, {math.Inf(1), "+Inf"}, {math.Inf(-1), "-Inf"},
		{float32(0.1), "0.1"}, {float32(16777217), "16777216"},
		{true, "true"}, {false, "false"},
	}
	for _, tt := range tests {
		b := element.NewBuilder()
		Table{Rows: [][]any{{tt.v}}}.Render(b)
		if want := "<td>" + tt.want + "</td>"; !strings.Contains(b.String(), want) {
			t.Errorf("cell %#v: want %s\ngot: %s", tt.v, want, b.String())
		}
	}
}

// Column attributes are built once per render and shared by every row; each
// column keeps its own pairs, and a cell past the last column gets none.
func TestTable_ColumnAttrsPerColumn(t *testing.T) {
	b := element.NewBuilder()
	Table{
		Columns: []Column{
			{Header: "plain"},
			{Header: "class", Class: "c1"},
			{Header: "align", Align: "right"},
			{Header: "both", Class: "c3", Align: "center"},
		},
		Rows: [][]any{{"a", "b", "c", "d", "extra"}, {"a2", "b2", "c2", "d2"}},
	}.Render(b)
	got := b.String()

	want := `<tr><td>a</td><td class="c1">b</td><td style="text-align:right">c</td>` +
		`<td class="c3" style="text-align:center">d</td><td>extra</td></tr>` +
		`<tr><td>a2</td><td class="c1">b2</td><td style="text-align:right">c2</td>` +
		`<td class="c3" style="text-align:center">d2</td></tr>`
	if !strings.Contains(got, want) {
		t.Errorf("body rows:\nwant %s\ngot  %s", want, got)
	}
}

// renderCell formats the common numeric kinds without allocating. The
// values are boxed into the []any up front, as a caller's rows are.
func TestRenderCell_NumbersDoNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("allocation counts differ under -race")
	}
	b := element.NewBuilder()
	b.Grow(4 << 10) // the buffer never grows during the runs
	for _, v := range []any{12345, int64(-9876543210), uint64(math.MaxUint64), 3.25, float32(1.5), true} {
		allocs := testing.AllocsPerRun(100, func() {
			b.Reset()
			renderCell(b, v)
		})
		if allocs != 0 {
			t.Errorf("renderCell(%T) allocates %v times, want 0", v, allocs)
		}
	}
}

// A table's allocations are per render, never per row or cell: column
// attributes are built once, and cells format into stack buffers. The same
// table with 5 and with 50 rows must allocate the same number of times.
func TestTable_AllocsIndependentOfRows(t *testing.T) {
	if raceEnabled {
		t.Skip("allocation counts differ under -race")
	}
	allocsFor := func(rows int) float64 {
		tbl := benchTable() // shared with the benchmarks: aligned and classed columns, every scalar kind
		tbl.Rows = tbl.Rows[:rows]
		b := element.NewBuilder()
		b.Grow(64 << 10) // pre-grown, so buffer growth is not counted
		return testing.AllocsPerRun(50, func() {
			b.Reset()
			tbl.Render(b)
		})
	}
	if few, many := allocsFor(5), allocsFor(50); few != many {
		t.Errorf("allocations grow with rows: %v for 5 rows, %v for 50", few, many)
	}
}
