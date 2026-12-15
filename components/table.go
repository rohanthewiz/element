package components

import (
	"fmt"
	"strconv"

	"github.com/rohanthewiz/element"
)

// -----------------------------------------------------------------------------
// Table Component
// -----------------------------------------------------------------------------

// Column describes a single table column when more control than a plain
// header string is needed. Use Table.Columns (instead of Table.Headers)
// to get per-column alignment and classes.
type Column struct {
	Header      string // Header text
	Align       string // "left", "center", or "right" — applied to header and body cells
	Class       string // Optional class applied to every body cell in this column
	HeaderClass string // Optional class applied to the header cell
}

// Table renders an HTML table with customizable headers and data rows.
//
// Cells in Rows and FooterRows may be:
//   - element.Component — rendered in place (links, buttons, badges, etc.)
//   - string, ints, floats, bool — written directly without reflection
//   - fmt.Stringer — its String() output
//   - anything else — formatted with %v
type Table struct {
	Headers      []string // Simple column headers (use Columns for more control)
	Columns      []Column // Full column definitions — takes precedence over Headers
	Rows         [][]any  // Table body data (2D array)
	FooterRows   [][]any  // Optional footer rows rendered in <tfoot>
	Caption      string   // Optional <caption> text
	EmptyMessage string   // Shown in a single row spanning all columns when Rows is empty
	Class        string   // Optional CSS class for the table (default "table")
	Striped      bool     // Whether to add striped row styling
	Bordered     bool     // Whether to add borders
	Hover        bool     // Whether to add row hover styling
	Responsive   bool     // Wrap the table in a horizontally scrollable container
	Attrs        []string // Extra attribute pairs for the <table> element
	// RowClass, if set, returns a class for each body row (empty string for none)
	RowClass func(rowIndex int, row []any) string
}

// Render implements the element.Component interface.
func (t Table) Render(b *element.Builder) (x any) {
	cols := t.Columns
	if len(cols) == 0 && len(t.Headers) > 0 {
		// Sized once, rather than grown by append one header at a time
		cols = make([]Column, len(t.Headers))
		for i, h := range t.Headers {
			cols[i].Header = h
		}
	}

	// Build table classes
	tableClass := t.Class
	if tableClass == "" {
		tableClass = "table"
	}
	if t.Striped {
		tableClass += " table-striped"
	}
	if t.Bordered {
		tableClass += " table-bordered"
	}
	if t.Hover {
		tableClass += " table-hover"
	}

	if t.Responsive {
		b.DivClass("table-responsive").R(
			t.renderTable(b, cols, tableClass),
		)
	} else {
		t.renderTable(b, cols, tableClass)
	}
	return
}

func (t Table) renderTable(b *element.Builder, cols []Column, tableClass string) (x any) {
	// Each column's <td> attributes are the same on every row, so they are
	// built once here instead of once per cell: per cell, that was a slice
	// and a "text-align:" string for every aligned or classed column, which
	// made them most of the table's allocations.
	colAttrs := bodyCellAttrs(cols)

	b.TableClass(tableClass, t.Attrs...).R(
		b.Wrap(func() {
			if t.Caption != "" {
				b.Caption().T(t.Caption)
			}

			// Header — rendered when any column has header text
			if hasHeader(cols) {
				b.THead().R(
					b.Tr().R(
						element.ForEach(cols, func(c Column) {
							b.Th(cellAttrs(c.HeaderClass, c.Align)...).T(c.Header)
						}),
					),
				)
			}

			// Body
			b.TBody().R(
				b.Wrap(func() {
					if len(t.Rows) == 0 && t.EmptyMessage != "" {
						span := max(len(cols), 1)
						b.Tr().R(
							b.TdClass("table-empty", "colspan", strconv.Itoa(span)).T(t.EmptyMessage),
						)
						return
					}

					for i, row := range t.Rows {
						rowCls := ""
						if t.RowClass != nil {
							rowCls = t.RowClass(i, row)
						}

						// Elements open as soon as they are created,
						// so choose the row's form before creating it
						if rowCls != "" {
							b.TrClass(rowCls).R(renderCells(b, colAttrs, row))
						} else {
							b.Tr().R(renderCells(b, colAttrs, row))
						}
					}
				}),
			)

			// Footer
			if len(t.FooterRows) > 0 {
				b.TFoot().R(
					b.Wrap(func() {
						for _, row := range t.FooterRows {
							b.Tr().R(renderCells(b, colAttrs, row))
						}
					}),
				)
			}
		}),
	)
	return
}

// renderCells writes the <td> cells for one row, with each column's
// precomputed attributes. A cell past the last column gets none.
//
// A plain function rather than a Table method: a method's value receiver
// would copy the whole Table (about 190 bytes) once per row.
func renderCells(b *element.Builder, colAttrs [][]string, row []any) (x any) {
	for j, cell := range row {
		var attrs []string
		if j < len(colAttrs) {
			attrs = colAttrs[j]
		}
		b.Td(attrs...).R(
			renderCell(b, cell),
		)
	}
	return
}

// bodyCellAttrs returns the <td> attribute pairs for each column: class,
// then text-align, as cellAttrs builds them for a header cell.
//
// All columns share one backing array, so the whole set costs two
// allocations plus one string per aligned column, whatever the row count:
//
//	backing:  [class q-cell style text-align:right | style text-align:center | …]
//	colAttrs: [ []  |  backing[0:4:4]  |  backing[4:6:6]  | … ]
//
// Each column's slice is capped at its own length (the three-index slice),
// so an append through one column's slice reallocates instead of writing
// over the next column's pairs. Nothing appends to them today: element's
// attribute handling only reads the caller's slice, and builds a new one
// when it has to change anything (debug ids, duplicate keys).
func bodyCellAttrs(cols []Column) [][]string {
	n := 0
	for _, c := range cols {
		if c.Class != "" {
			n += 2
		}
		if c.Align != "" {
			n += 2
		}
	}
	if n == 0 {
		return nil // no column has attributes: every cell gets none
	}

	backing := make([]string, 0, n)
	colAttrs := make([][]string, len(cols))
	for j, c := range cols {
		start := len(backing)
		if c.Class != "" {
			backing = append(backing, "class", c.Class)
		}
		if c.Align != "" {
			backing = append(backing, "style", "text-align:"+c.Align)
		}
		end := len(backing)
		if end > start {
			colAttrs[j] = backing[start:end:end]
		}
	}
	return colAttrs
}

// cellAttrs builds the attribute pairs for a th/td from a class and alignment
func cellAttrs(class, align string) (attrs []string) {
	if class != "" {
		attrs = append(attrs, "class", class)
	}
	if align != "" {
		attrs = append(attrs, "style", "text-align:"+align)
	}
	return
}

// hasHeader reports whether any column has header text
func hasHeader(cols []Column) bool {
	for _, c := range cols {
		if c.Header != "" {
			return true
		}
	}
	return false
}

// renderCell writes a single cell value to the builder.
// Components render themselves; common scalar types avoid fmt allocations.
//
// Numbers are formatted with strconv.Append* into num, a stack array, and
// written as bytes, so a numeric cell allocates nothing; strconv.Format*
// would return a new string per cell. 32 bytes is enough for most values
// (an int64 needs at most 20); a float in 'f' form can need over 300
// (1e308), and then Append* grows past num onto the heap, as Format* would.
func renderCell(b *element.Builder, v any) (x any) {
	var num [32]byte
	switch c := v.(type) {
	case nil:
	case element.Component:
		c.Render(b)
	case string:
		b.T(c)
	case int:
		_ = b.WriteBytes(strconv.AppendInt(num[:0], int64(c), 10))
	case int64:
		_ = b.WriteBytes(strconv.AppendInt(num[:0], c, 10))
	case uint64:
		_ = b.WriteBytes(strconv.AppendUint(num[:0], c, 10))
	case float64:
		_ = b.WriteBytes(strconv.AppendFloat(num[:0], c, 'f', -1, 64))
	case float32:
		_ = b.WriteBytes(strconv.AppendFloat(num[:0], float64(c), 'f', -1, 32))
	case bool:
		b.T(strconv.FormatBool(c)) // returns the constants "true"/"false": no allocation
	case fmt.Stringer:
		b.T(c.String())
	default:
		b.F("%v", c)
	}
	return
}
