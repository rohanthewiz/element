package element

import (
	"bytes"
	"errors"
	"io"
	"regexp"
	"testing"
)

func TestNewBuilder(t *testing.T) {
	tests := []struct {
		name  string
		wantB *Builder
	}{
		{name: "New Builder", wantB: &Builder{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if gotB := NewBuilder(); gotB == nil {
				t.Errorf("NewBuilder() = %v, want not nil", gotB)
			}
		})
	}
}

func TestBuilder_WriteString(t *testing.T) {
	const want = `<span.*>Testing, testing</span>`
	t.Run("Builder WriteString()", func(t *testing.T) {
		b := NewBuilder()
		b.Ele("span").R(
			b.WriteString("Testing, testing"),
		)
		got := b.String()
		if !regexp.MustCompile(want).MatchString(got) {
			t.Errorf("String() = %v, want %v", got, want)
		}
	})
}

func TestBuilder_WriteBytes(t *testing.T) {
	const want = `<span.*>MyDoc: Test this</span>`
	t.Run("Builder WriteBytes()", func(t *testing.T) {
		b := NewBuilder()
		b.Ele("span").R(
			b.WriteBytes([]byte("MyDoc: Test this")),
		)

		got := b.String()
		if !regexp.MustCompile(want).MatchString(got) {
			t.Errorf("String() = %v, want %v", got, want)
		}
	})
}

func TestBuilder_F(t *testing.T) {
	tests := []struct {
		name         string
		formatString string
		args         []any
		expected     string
	}{
		{
			name:         "simple string",
			formatString: "Hello",
			args:         nil,
			expected:     "Hello",
		},
		{
			name:         "string with one argument",
			formatString: "Hello, %s!",
			args:         []any{"world"},
			expected:     "Hello, world!",
		},
		{
			name:         "multiple arguments",
			formatString: "%s %d %s",
			args:         []any{"test", 123, "abc"},
			expected:     "test 123 abc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuilder()
			b.F(tt.formatString, tt.args...)

			result := b.String() // Assuming Builder has a String() method to get the content
			if result != tt.expected {
				t.Errorf("F() = %q, want %q", result, tt.expected)
			}
		})
	}
}

// BodyComponent implements Component interface for testing
type BodyComponent struct{}

func (tc BodyComponent) Render(b *Builder) any {
	b.Div().T("Test Content")
	return nil
}

func TestBuilder_HtmlPage(t *testing.T) {
	tests := []struct {
		name             string
		styles           string
		headWithoutStyle string
		body             Component
		want             string
	}{
		{
			name:             "Basic HTML page",
			styles:           "body { color: black; }",
			headWithoutStyle: "<title>Test</title>",
			body:             BodyComponent{},
			want:             "<!DOCTYPE html><html><head><title>Test</title><style>body { color: black; }</style></head><body><div>Test Content</div></body></html>",
		},
		{
			name:             "HTML page without styles",
			styles:           "",
			headWithoutStyle: "<title>Test</title>",
			body:             BodyComponent{},
			want:             "<!DOCTYPE html><html><head><title>Test</title></head><body><div>Test Content</div></body></html>",
		},
		{
			name:             "HTML page without head content",
			styles:           "body { color: tan; }",
			headWithoutStyle: "",
			body:             BodyComponent{},
			want:             "<!DOCTYPE html><html><head><style>body { color: tan; }</style></head><body><div>Test Content</div></body></html>",
		},
		{
			name:             "HTML page without styles and head content",
			styles:           "",
			headWithoutStyle: "",
			body:             BodyComponent{},
			want:             "<!DOCTYPE html><html><head></head><body><div>Test Content</div></body></html>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := NewBuilder()
			got := b.HtmlPage(tt.styles, tt.headWithoutStyle, tt.body)
			if got != tt.want {
				t.Errorf("HtmlPage() = %v, want %v", got, tt.want)
			}
		})
	}
}

func generateList(b *Builder) any {
	b.Ul().R(
		b.Li().T("Item 1"),
		b.Li().T("Item 2"),
	)
	return nil
}

func TestBuilder_Pretty(t *testing.T) {
	tests := []struct {
		name string
		html func() *Builder
		want string
	}{
		{
			name: "Simple nested structure",
			html: func() *Builder {
				b := NewBuilder()
				b.DivClass("container").R(
					b.H2().T("Section 1"),
					generateList(b),
				)
				return b
			},
			want: `<div class="container">
  <h2>Section 1</h2>
  <ul>
    <li>Item 1</li>
    <li>Item 2</li>
  </ul>
</div>
`,
		},
		{
			name: "Inline elements",
			html: func() *Builder {
				b := NewBuilder()
				b.P().R(
					b.Text("This is "),
					b.Strong().T("bold"),
					b.Text(" and "),
					b.Em().T("italic"),
					b.Text(" text."),
				)
				return b
			},
			want: `<p>This is <strong>bold</strong> and <em>italic</em> text.</p>
`,
		},
		{
			name: "Complex nested structure",
			html: func() *Builder {
				b := NewBuilder()
				b.Html().R(
					b.Head().R(
						b.Title().T("Test Page"),
					),
					b.Body().R(
						b.Div().R(
							b.H1().T("Title"),
							b.P().T("Paragraph"),
						),
					),
				)
				return b
			},
			want: `<!DOCTYPE html>
<html>
  <head>
    <title>Test Page</title>
  </head>
  <body>
    <div>
      <h1>Title</h1>
      <p>Paragraph</p>
    </div>
  </body>
</html>
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := tt.html()
			got := b.Pretty()
			if got != tt.want {
				t.Errorf("Pretty() = \n%q\n, want \n%q", got, tt.want)
			}
		})
	}
}

// shortWriter accepts at most max bytes per Write and reports no error, which
// io.Writer's contract forbids; WriteTo must turn it into io.ErrShortWrite.
type shortWriter struct {
	max int
	got bytes.Buffer
}

func (w *shortWriter) Write(p []byte) (int, error) {
	if len(p) > w.max {
		p = p[:w.max]
	}
	return w.got.Write(p)
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestBuilderLenGrowWriteTo(t *testing.T) {
	b := NewBuilder()
	b.Div("id", "x").T("hello")
	const want = `<div id="x">hello</div>`

	if b.Len() != len(want) {
		t.Errorf("Len() = %d, want %d", b.Len(), len(want))
	}

	var out bytes.Buffer
	n, err := b.WriteTo(&out)
	if err != nil || n != int64(len(want)) || out.String() != want {
		t.Errorf("WriteTo = (%d, %v), wrote %q; want (%d, nil), %q", n, err, out.String(), len(want), want)
	}
	// Unlike bytes.Buffer.WriteTo, the output stays in the builder.
	if b.String() != want || b.Len() != len(want) {
		t.Errorf("WriteTo drained the builder: String() = %q", b.String())
	}

	sw := &shortWriter{max: 3}
	if n, err := b.WriteTo(sw); n != 3 || !errors.Is(err, io.ErrShortWrite) {
		t.Errorf("short write: got (%d, %v), want (3, io.ErrShortWrite)", n, err)
	}
	if _, err := b.WriteTo(failingWriter{}); err == nil || err.Error() != "disk full" {
		t.Errorf("failing writer: got err %v, want the writer's own", err)
	}

	// Grow only reserves room: nothing is written, and the next writes fit.
	b.Reset()
	b.Grow(4096)
	if b.Len() != 0 || b.s.Cap() < 4096 {
		t.Errorf("after Grow(4096): Len %d, Cap %d", b.Len(), b.s.Cap())
	}

	var _ io.WriterTo = b // a Builder can be handed to anything taking an io.WriterTo
}

// A new builder costs the Builder itself (buffer embedded), its first 256
// bytes of buffer and the b.Ele and b.Text closures: four allocations. It was
// five, with the bytes.Buffer allocated on its own and the closures' captured
// variable boxed on the heap (see NewBuilder); measured, either fix alone
// still leaves five, so this pins both.
func TestNewBuilderAllocs(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector adds an allocation to NewBuilder")
	}
	var sink *Builder
	allocs := testing.AllocsPerRun(100, func() { sink = NewBuilder() })
	if allocs > 4 {
		t.Errorf("NewBuilder allocated %.0f times, want at most 4", allocs)
	}
	_ = sink
}

// A silent builder records nothing in debug mode, and does not turn debug mode
// off for anyone else: a normal builder alongside it still records.
func TestSilentBuilderIgnoresDebugMode(t *testing.T) {
	DebugSet()
	defer DebugClear()

	silent := newSilentBuilder()
	el := silent.Div("id", "x")
	el.R("unwrapped")
	if el.dbg != nil {
		t.Error("silent builder's element has debug info")
	}
	if got := silent.String(); got != `<div id="x"></div>` {
		t.Errorf("silent builder output %q, want no data-ele-id", got)
	}
	if !IsDebugMode() {
		t.Error("a silent builder switched debug mode off")
	}

	normal := NewBuilder()
	if el := normal.Div(); el.dbg == nil {
		t.Error("normal builder's element has no debug info while debug mode is on")
	} else {
		el.R()
	}

	if n := len(concerns.snapshot()); n != 0 {
		t.Errorf("got %d concerns, want 0 (the silent element's unwrapped child must not be reported)", n)
	}
}

// A nil component renders nothing, wherever components are accepted.
func TestNilComponents(t *testing.T) {
	comp := CompFunc(func(b *Builder) (x any) {
		b.P().T("hi")
		return
	})

	b := NewBuilder()
	b.Div().R(
		b.RenderComps(nil, comp, nil),
		RenderComponents(b, nil, comp),
	)
	if got, want := b.String(), "<div><p>hi</p><p>hi</p></div>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	b = NewBuilder()
	if got, want := b.HtmlPage("", "", nil), "<!DOCTYPE html><html><head></head><body></body></html>"; got != want {
		t.Errorf("HtmlPage with nil body = %q, want %q", got, want)
	}
}
