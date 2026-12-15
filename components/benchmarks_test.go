package components

import (
	"strconv"
	"testing"

	"github.com/rohanthewiz/element"
)

// The component benchmarks render into a pooled builder, as a server would,
// so allocs/op counts the component's own work rather than NewBuilder's.

// benchTable is a 50-row, 5-column table with every cell kind renderCell
// formats itself (string, int, int64, float64, bool) and per-column class and
// alignment, so the per-cell attribute and number formatting paths both run.
func benchTable() Table {
	rows := make([][]any, 50)
	for i := range rows {
		rows[i] = []any{"item-" + strconv.Itoa(i), i, int64(i) * 1000, float64(i) * 1.25, i%2 == 0}
	}
	return Table{
		Columns: []Column{
			{Header: "Name"},
			{Header: "Qty", Align: "right"},
			{Header: "Bytes", Align: "right", Class: "num"},
			{Header: "Price", Align: "right", Class: "num"},
			{Header: "Active", Align: "center"},
		},
		Rows:       rows,
		FooterRows: [][]any{{"Total", 1225, int64(1225000), 1531.25, true}},
		Striped:    true,
	}
}

func BenchmarkTableRender(b *testing.B) {
	t := benchTable()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bld := element.AcquireBuilder()
		t.Render(bld)
		element.ReleaseBuilder(bld)
	}
}

// BenchmarkTableRenderHeaders builds its columns from Headers, the form that
// allocates a []Column per render.
func BenchmarkTableRenderHeaders(b *testing.B) {
	t := benchTable()
	t.Headers = []string{"Name", "Qty", "Bytes", "Price", "Active"}
	t.Columns = nil
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bld := element.AcquireBuilder()
		t.Render(bld)
		element.ReleaseBuilder(bld)
	}
}

func BenchmarkMultiCheckboxRender(b *testing.B) {
	opts := make([]CheckOption, 40)
	for i := range opts {
		opts[i] = CheckOption{Value: "acme/prod/" + strconv.Itoa(i), Count: i * 3}
	}
	m := MultiCheckbox{ID: "folders", Name: "folder", Options: opts, CountNoun: "DAG", Selected: []string{"acme/prod/3"}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bld := element.AcquireBuilder()
		m.Render(bld)
		element.ReleaseBuilder(bld)
	}
}

func BenchmarkPaginationRender(b *testing.B) {
	p := Pagination{CurrentPage: 5, TotalPages: 20, BaseURL: "/items?page=%d", ShowFirst: true, ShowLast: true}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bld := element.AcquireBuilder()
		p.Render(bld)
		element.ReleaseBuilder(bld)
	}
}
