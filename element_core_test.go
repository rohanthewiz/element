package element

import (
	"bytes"
	"strings"
	"testing"
)

// A zero Element, or one made on a nil buffer, has nowhere to write. Every
// method must then do nothing rather than panic.
func TestZeroElementDoesNotPanic(t *testing.T) {
	var zero Element
	if got := zero.String(); got != "" {
		t.Errorf("Element{}.String() = %q, want empty", got)
	}
	if got := zero.S(); got != "" {
		t.Errorf("Element{}.S() = %q, want empty", got)
	}
	zero.R()
	zero.T("x")
	zero.TE("<x>")
	zero.F("%d", 1)

	New(nil, "div").R()
	New(nil, "div", "class", "x").T("text")
	Text(nil, "text")
}

// The *Class methods no longer build a "class", class + attrs slice; they keep
// class in its own field when they can. Whatever path is taken, the output and
// HasAttribute must match what the combined slice produced through the plain
// method, which is what every *Class method used to do.
func TestClassMethodsMatchPrependedClass(t *testing.T) {
	cases := []struct {
		name  string
		class string
		attrs []string
	}{
		{"no attrs", "row", nil},
		{"empty class", "", nil},
		{"pairs", "row", []string{"id", "main", "title", "t"}},
		{"odd count drops last", "row", []string{"id", "main", "dangling"}},
		{"one dangling item", "row", []string{"dangling"}},
		{"class overridden", "a", []string{"id", "x", "class", "b"}},
		{"class overridden twice", "a", []string{"class", "b", "class", "c"}},
		{"duplicate other key", "row", []string{"id", "1", "title", "t", "id", "2"}},
		{"quote in class", `a"b`, []string{"id", "x"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			viaClass := NewBuilder()
			el := viaClass.DivClass(tc.class, tc.attrs...)
			el.R()

			viaPlain := NewBuilder()
			plain := viaPlain.Div(append([]string{"class", tc.class}, tc.attrs...)...)
			plain.R()

			if got, want := viaClass.String(), viaPlain.String(); got != want {
				t.Errorf("DivClass wrote %q, Div with class prepended wrote %q", got, want)
			}

			// HasAttribute must agree for every pair either element could hold.
			probes := append([]string{"class", tc.class, "class", "b", "class", "c", "id", "x"}, tc.attrs...)
			for i := 0; i+1 < len(probes); i += 2 {
				k, v := probes[i], probes[i+1]
				if got, want := el.HasAttribute(k, v), plain.HasAttribute(k, v); got != want {
					t.Errorf("HasAttribute(%q, %q) = %v via DivClass, %v via Div", k, v, got, want)
				}
			}
		})
	}
}

func TestClassMethodDuplicateClassLastWins(t *testing.T) {
	b := NewBuilder()
	el := b.DivClass("a", "id", "x", "class", "b")
	el.R()

	if want, got := `<div class="b" id="x"></div>`, b.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if !el.HasAttribute("class", "b") {
		t.Error(`HasAttribute("class", "b") = false, want true`)
	}
	if el.HasAttribute("class", "a") {
		t.Error(`HasAttribute("class", "a") = true, want false (it was replaced)`)
	}
}

func TestClassMethodEmptyClass(t *testing.T) {
	b := NewBuilder()
	el := b.DivClass("")
	el.R()

	if want, got := `<div class=""></div>`, b.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if !el.HasAttribute("class", "") {
		t.Error(`HasAttribute("class", "") = false, want true`)
	}
}

// T, TE and F on a void element keep writing their text after the tag, as
// they always did (and as R cannot avoid doing: its arguments run first). They
// never write a closing tag.
func TestVoidElementText(t *testing.T) {
	cases := []struct {
		name   string
		render func(b *Builder)
		want   string
	}{
		{"T", func(b *Builder) { b.Br().T("oops") }, `<br>oops`},
		{"T no args", func(b *Builder) { b.Br().T() }, `<br>`},
		{"TE", func(b *Builder) { b.Br().TE("<x>") }, `<br>&lt;x&gt;`},
		{"F", func(b *Builder) { b.Br().F("%d items", 3) }, `<br>3 items`},
		{"F empty", func(b *Builder) { b.Br().F("") }, `<br>`},
		{"with attrs", func(b *Builder) { b.Img("src", "a.png").T("x") }, `<img src="a.png">x`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := NewBuilder()
			tc.render(b)
			if got := b.String(); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// In debug mode, text on a void element is reported, but only when there was
// some: b.Br().T() used to report a child because T always passed one to R.
func TestVoidElementTextDebugConcern(t *testing.T) {
	cases := []struct {
		name       string
		render     func(b *Builder) Element
		wantIssues int
	}{
		{"T with text", func(b *Builder) Element { el := b.Br(); el.T("x"); return el }, 1},
		{"T no args", func(b *Builder) Element { el := b.Br(); el.T(); return el }, 0},
		{"TE with text", func(b *Builder) Element { el := b.Hr(); el.TE("x"); return el }, 1},
		{"F with format", func(b *Builder) Element { el := b.Input(); el.F("%d", 1); return el }, 1},
		{"F empty format", func(b *Builder) Element { el := b.Input(); el.F(""); return el }, 0},
		{"R with child", func(b *Builder) Element { el := b.Br(); el.R(b.Span().T("x")); return el }, 1},
		{"R no children", func(b *Builder) Element { el := b.Br(); el.R(); return el }, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			DebugSet()
			defer DebugClear()

			el := tc.render(NewBuilder())
			issues := concerns.snapshot()[buildConcernKey(concernOther, el.dbg.id)].issues
			if len(issues) != tc.wantIssues {
				t.Fatalf("got %d issues %q, want %d", len(issues), issues, tc.wantIssues)
			}
			if tc.wantIssues > 0 && !strings.Contains(issues[0], "single tag") {
				t.Errorf("issue %q does not say the element is a single tag", issues[0])
			}
		})
	}
}

// "t" is a pseudo-element whose "attributes" are text written verbatim. It
// used to ride on a field of its own (arrayAttrs); it must survive that
// field's removal, through both ways of making one.
func TestTextPseudoElement(t *testing.T) {
	b := NewBuilder()
	b.Div().R(
		b.Ele("t", "a", "b<i>"),
	)
	if want, got := `<div>ab<i></div>`, b.String(); got != want {
		t.Errorf("b.Ele(\"t\", ...) in a div: got %q, want %q", got, want)
	}

	var s bytes.Buffer
	el := New(&s, "t", "a", "b")
	el.R() // a single tag: no closing tag
	if want, got := "ab", s.String(); got != want {
		t.Errorf("New(s, \"t\", ...): got %q, want %q", got, want)
	}
	if !el.IsText() || !el.IsSingleTag() {
		t.Errorf("IsText() = %v, IsSingleTag() = %v, want both true", el.IsText(), el.IsSingleTag())
	}
}

// isSingleTag replaced a map; it must answer exactly as the map did.
func TestIsSingleTag(t *testing.T) {
	single := []string{"img", "br", "hr", "meta", "input", "link", "t",
		"area", "base", "col", "embed", "keygen", "param", "source", "track", "wbr"}
	for _, name := range single {
		if !isSingleTag(name) {
			t.Errorf("isSingleTag(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"", "div", "span", "a", "p", "td", "textarea", "IMG", "br ", "colgroup", "tt"} {
		if isSingleTag(name) {
			t.Errorf("isSingleTag(%q) = true, want false", name)
		}
	}
}

// Rendering into a builder must not allocate: every element's attributes stay
// in the caller's variadic slice on the stack, and T, TE and F write straight
// into the buffer. One stray escape (say, passing a field of an Element to
// something that keeps it) silently brings back an allocation per element, so
// this pins it.
func TestRenderDoesNotAllocate(t *testing.T) {
	if IsDebugMode() {
		t.Skip("debug mode allocates by design")
	}
	if raceEnabled {
		// sync.Pool drops a random quarter of Puts under the race detector,
		// so fmt's printer pool misses and F allocates a new printer.
		t.Skip("allocation counts are not meaningful under the race detector")
	}
	b := NewBuilder()
	render := func() {
		b.Reset()
		b.Div("class", "row", "id", "main").R(
			b.SpanClass("cell", "title", "x").T("hello"),
			b.P().F("%d items", 3),
			b.Td().TE("a<b"),
			b.Ul().R(
				b.Li().T("one"),
				b.LiClass("last").T("two"),
			),
			b.Br().R(),
			b.F("%d more", 4), // Builder.F formats into the buffer's spare capacity
			b.TE("x & y"),     // Builder.TE escapes without building a string
		)
	}
	render() // grow the buffer once, outside the measurement
	if allocs := testing.AllocsPerRun(100, render); allocs != 0 {
		t.Errorf("rendering allocated %.1f times per run, want 0", allocs)
	}
}
