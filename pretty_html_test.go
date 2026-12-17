package element

import (
	"strings"
	"testing"
)

// TestPrettyHTML pins the layout of each construct PrettyHTML had to learn in
// relia-perf Phase 3. TestBuilder_Pretty (builder_test.go) keeps the original
// three cases, which must not change.
func TestPrettyHTML(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		// Unbalanced closing tags used to drive depth negative and panic in
		// strings.Repeat. Depth is clamped at 0, and nesting resumes normally.
		{"stray closing tag", "</div>", "</div>\n"},
		{"extra closing tag", "<div></div></div>", "<div></div>\n</div>\n"},
		{"closing void tag", "</br>", "</br>\n"},
		{"nesting after stray close",
			"</div><div><p>x</p></div>",
			"</div>\n<div>\n  <p>x</p>\n</div>\n"},
		// A void element has no level to leave, so "</br>" must not pull the
		// following siblings out a level.
		{"void close keeps depth",
			"<div><br></br><p>x</p></div>",
			"<div>\n  <br>\n  </br>\n  <p>x</p>\n</div>\n"},

		// Tags end at the first '>' outside a quoted value.
		{"double-quoted >",
			`<div title="a > b"><p>hi</p></div>`,
			"<div title=\"a > b\">\n  <p>hi</p>\n</div>\n"},
		{"single-quoted >",
			`<div title='a > b'><p>hi</p></div>`,
			"<div title='a > b'>\n  <p>hi</p>\n</div>\n"},
		{"spaces around =",
			`<div title = "a > b"><p>hi</p></div>`,
			"<div title = \"a > b\">\n  <p>hi</p>\n</div>\n"},
		// A quote opens a value only right after '='; elsewhere it is part of
		// a name, as in the HTML tokenizer.
		{"quote in attribute name",
			`<div a"b><p>x</p></div>`,
			"<div a\"b>\n  <p>x</p>\n</div>\n"},

		// Raw text: '<' and '>' in script and style are not markup, and a
		// closing tag of another element inside a string does not end it.
		{"script with < and tags in strings",
			`<div><script>if (a<b && c > d) { x = "</div>"; }</script><p>x</p></div>`,
			"<div>\n  <script>if (a<b && c > d) { x = \"</div>\"; }</script>\n  <p>x</p>\n</div>\n"},
		{"style with <p> in content",
			`<head><style>.q::before { content: "<p>" } .a > .b { color: red }</style></head>`,
			"<head>\n  <style>.q::before { content: \"<p>\" } .a > .b { color: red }</style>\n</head>\n"},
		{"end tag is case-insensitive",
			"<SCRIPT>a<b</SCRIPT><p>x</p>",
			"<SCRIPT>a<b</SCRIPT>\n<p>x</p>\n"},
		{"longer name is not the end tag",
			`<div><script>x = "</scripts>";</script><p>y</p></div>`,
			"<div>\n  <script>x = \"</scripts>\";</script>\n  <p>y</p>\n</div>\n"},
		{"empty script stays on one line",
			`<head><script src="a.js"></script></head>`,
			"<head>\n  <script src=\"a.js\"></script>\n</head>\n"},

		// Preformatted and text-only content is copied as-is: no indentation
		// is added inside, and the closing tag follows the content directly.
		{"pre whitespace",
			"<div><pre>  line 1\n    line 2\n</pre></div>",
			"<div>\n  <pre>  line 1\n    line 2\n</pre>\n</div>\n"},
		{"pre with markup inside",
			"<div><pre><b>bold</b>\n  <i>x</i></pre></div>",
			"<div>\n  <pre><b>bold</b>\n  <i>x</i></pre>\n</div>\n"},
		{"empty pre gets no inner newline",
			"<div><pre></pre></div>",
			"<div>\n  <pre></pre>\n</div>\n"},
		{"textarea",
			"<form><textarea name=\"t\">  keep\n  this <b>text</b></textarea></form>",
			"<form>\n  <textarea name=\"t\">  keep\n  this <b>text</b></textarea>\n</form>\n"},
		{"title text that looks like a tag",
			"<head><title>a <p> c</title></head>",
			"<head>\n  <title>a <p> c</title>\n</head>\n"},

		// Comments end at "-->", not at the first '>', and are indented like
		// a void element.
		{"comment with >",
			"<div><!-- a > b --><p>x</p></div>",
			"<div>\n  <!-- a > b -->\n  <p>x</p>\n</div>\n"},
		{"comment with markup",
			"<div><!-- <p>old</p> --></div>",
			"<div>\n  <!-- <p>old</p> -->\n</div>\n"},
		{"abrupt empty comments",
			"<div><!--><!---><p>x</p></div>",
			"<div>\n  <!-->\n  <!--->\n  <p>x</p>\n</div>\n"},
		{"processing instruction",
			`<?xml version="1.0"?><svg><g></g></svg>`,
			"<?xml version=\"1.0\"?>\n<svg>\n  <g></g>\n</svg>\n"},

		// "/>" ends a self-closing tag, which opens no level.
		{"self-closing svg children",
			`<svg><path d="M0 0"/><circle r="1" /></svg>`,
			"<svg>\n  <path d=\"M0 0\"/>\n  <circle r=\"1\" />\n</svg>\n"},
		{"self-closing br",
			"<div><br/><p>x</p></div>",
			"<div>\n  <br/>\n  <p>x</p>\n</div>\n"},
		// In an unquoted value '/' is part of the value: not self-closing.
		{"slash in unquoted value",
			"<div data-x=a/><p>x</p></div>",
			"<div data-x=a/>\n  <p>x</p>\n</div>\n"},

		// '<' starts a tag only before a letter, '/'+letter, '!' or '?'.
		{"less-than in text",
			"<div><p>a < b, x <= y, 1 <2</p><p>c</p></div>",
			"<div>\n  <p>a < b, x <= y, 1 <2</p>\n  <p>c</p>\n</div>\n"},
		{"empty end tag is text",
			"<div><p>a </> b</p><p>c</p></div>",
			"<div>\n  <p>a </> b</p>\n  <p>c</p>\n</div>\n"},

		// Names are matched case-insensitively.
		{"uppercase block tags", "<DIV><P>x</P></DIV>", "<DIV>\n  <P>x</P>\n</DIV>\n"},
		{"uppercase inline tag", "<P>a <SPAN>b</SPAN> c</P>", "<P>a <SPAN>b</SPAN> c</P>\n"},

		// Whatever is unterminated at the end is kept verbatim.
		{"unclosed quote", `<div><p title="x>y</p></div>`, "<div><p title=\"x>y</p></div>\n"},
		{"unterminated tag", "<div><p", "<div><p\n"},
		{"unterminated comment", "<div><!-- open<p>x</p>", "<div>\n  <!-- open<p>x</p>\n"},
		{"unclosed script", "<script>a<b", "<script>a<b\n"},

		// Whitespace between inline content and an inline tag is a word
		// space the page renders: kept, collapsed to one space. Elsewhere
		// the layout replaces it.
		{"space between inline elements",
			"<p><strong>a</strong> <em>b</em></p>",
			"<p><strong>a</strong> <em>b</em></p>\n"},
		{"newline run between inline elements",
			"<p><a>x</a>\n    <a>y</a></p>",
			"<p><a>x</a> <a>y</a></p>\n"},
		{"space before inline closing tag",
			"<p><span>a <b>b</b> </span></p>",
			"<p><span>a <b>b</b> </span></p>\n"},
		{"space before uppercase inline tag",
			"<P><B>a</B> <I>b</I></P>",
			"<P><B>a</B> <I>b</I></P>\n"},
		{"space after block open dropped",
			"<div> <span>a</span></div>",
			"<div><span>a</span></div>\n"},
		{"space before block dropped",
			"<div><span>a</span> <p>b</p></div>",
			"<div><span>a</span>\n  <p>b</p>\n</div>\n"},
		{"space after block close dropped",
			"<div><p>a</p> <span>b</span></div>",
			"<div>\n  <p>a</p><span>b</span>\n</div>\n"},
		{"space before comment dropped",
			"<p><b>a</b> <!-- c --></p>",
			"<p><b>a</b>\n  <!-- c -->\n</p>\n"},
		{"trailing space dropped", "<b>a</b> ", "<b>a</b>\n"},

		// A block closing tag stays on the line its element opened on.
		{"inline-only block stays on one line",
			"<ul><li><a href=\"/\">Home</a></li><li><a>X</a></li></ul>",
			"<ul>\n  <li><a href=\"/\">Home</a></li>\n  <li><a>X</a></li>\n</ul>\n"},
		{"block opened on an earlier line closes on its own",
			"<div><p>x</p><span>a</span></div>",
			"<div>\n  <p>x</p><span>a</span>\n</div>\n"},
		// The look-ahead reads the whole name: "b-x" is a (block) custom
		// element, not the inline "b".
		{"custom element name read whole",
			"<p><b>a</b> <b-x>c</b-x></p>",
			"<p><b>a</b>\n  <b-x>c</b-x>\n</p>\n"},

		// A non-breaking space is content, not layout whitespace.
		{"nbsp-only cell",
			"<table><tr><td> </td></tr></table>",
			"<table>\n  <tr>\n    <td> </td>\n  </tr>\n</table>\n"},
		{"leading whitespace", "\n  <div><p>x</p></div>", "<div>\n  <p>x</p>\n</div>\n"},
		{"plain text", "No element concerns found.", "No element concerns found.\n"},
		{"whitespace only", " \n\t ", ""},
		{"empty", "", ""},

		// A '<' as the last byte used to match neither tag branch nor advance
		// the text scan, so the old loop never ended.
		{"trailing less-than", "<p>a <", "<p>a <\n"},
		{"lone less-than", "<", "<\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PrettyHTML(tt.in); got != tt.want {
				t.Errorf("PrettyHTML(%q) =\n%q\nwant\n%q", tt.in, got, tt.want)
			}
		})
	}
}

// TestPrettyHTMLDeepNesting covers depths past the 16 levels a single write
// from prettyIndentSpaces covers.
func TestPrettyHTMLDeepNesting(t *testing.T) {
	const levels = 40
	var in, want strings.Builder
	for d := 0; d < levels; d++ {
		in.WriteString("<div>")
		want.WriteString(strings.Repeat("  ", d) + "<div>\n")
	}
	in.WriteString("x")
	for d := levels - 1; d >= 0; d-- {
		in.WriteString("</div>")
	}
	// The innermost text sits on the last <div>'s line, and so does its
	// closing tag; every other closing tag gets its own line.
	w := strings.TrimSuffix(want.String(), "\n") + "x</div>\n"
	for d := levels - 2; d >= 0; d-- {
		w += strings.Repeat("  ", d) + "</div>\n"
	}
	if got := PrettyHTML(in.String()); got != w {
		t.Errorf("PrettyHTML(40 nested divs) =\n%s\nwant\n%s", got, w)
	}
}

func TestWriteIndent(t *testing.T) {
	for _, depth := range []int{-3, -1, 0, 1, 15, 16, 17, 32, 33, 100} {
		var sb strings.Builder
		writeIndent(&sb, depth)
		want := ""
		if depth > 0 {
			want = strings.Repeat("  ", depth)
		}
		if sb.String() != want {
			t.Errorf("writeIndent(%d) wrote %d bytes, want %d", depth, sb.Len(), len(want))
		}
	}
}

func TestScanTag(t *testing.T) {
	tests := []struct {
		in          string
		name        string
		end         int // index of the '>' that ends the tag, -1 if none
		selfClosing bool
	}{
		{"<div>", "div", 4, false},
		{"</div>", "div", 5, false},
		{"</div >", "div", 6, false},
		{"<br/>", "br", 4, true},
		{"<br />", "br", 5, true},
		{`<p a="x>y">`, "p", 10, false},
		{`<p a='x"y'>`, "p", 10, false},
		{`<p a = "x>y">`, "p", 12, false},
		{`<path d="M0 0"/>`, "path", 15, true},
		{"<a href=/x/>", "a", 11, false}, // '/' belongs to the unquoted value
		{"<a href=/>", "a", 9, false},
		{"<input disabled/>", "input", 16, true},
		{"<input disabled>", "input", 15, false},
		{"<p a=>", "p", 5, false},  // missing value
		{`<p a"b>`, "p", 6, false}, // quote inside a name
		{`<p "a">`, "p", 6, false}, // quote starting a name
		{"<p / a>", "p", 6, false}, // stray '/' between attributes
		{"<DIV CLASS=X>", "DIV", 12, false},
		{"<p\tid=a\n>", "p", 8, false},
		{`<p a="x>`, "p", -1, false}, // unclosed quote
		{"<p a", "p", -1, false},
		{"<p", "p", -1, false},
		{"</p", "p", -1, false},
	}
	for _, tt := range tests {
		name, end, sc := scanTag(tt.in, 0)
		if name != tt.name || end != tt.end || sc != tt.selfClosing {
			t.Errorf("scanTag(%q) = (%q, %d, %v), want (%q, %d, %v)",
				tt.in, name, end, sc, tt.name, tt.end, tt.selfClosing)
		}
	}
}

func TestIndexEndTag(t *testing.T) {
	tests := []struct {
		in, name string
		want     int
	}{
		{"a</script>", "script", 1},
		{"a</SCRIPT>", "script", 1},
		{"a</Script >", "script", 1},
		{"a</script/>", "script", 1},
		{"a</scripts></script>", "script", 11},
		{"a</scrip></script>", "script", 9},
		{"a</script", "script", -1}, // the tokenizer needs a delimiter after the name
		{"a</style>", "script", -1},
		{"no end", "pre", -1},
		{"</pre>", "pre", 0},
		// Unicode folding would accept the Kelvin sign (U+212A) for 'k'.
		{"</Kbd>", "kbd", -1},
	}
	for _, tt := range tests {
		if got := indexEndTag(tt.in, 0, tt.name); got != tt.want {
			t.Errorf("indexEndTag(%q, %q) = %d, want %d", tt.in, tt.name, got, tt.want)
		}
	}
}

// stripHTMLSpace removes HTML whitespace (not U+00A0), which is all that
// PrettyHTML may add or drop.
func stripHTMLSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x80 && isHTMLSpace(byte(r)) {
			return -1
		}
		return r
	}, s)
}

// checkPrettyOnlyWhitespace fails if PrettyHTML(in) differs from in by
// anything other than HTML whitespace. It is the contract that makes the
// output safe to show: tags, attributes, text, comments and verbatim content
// all come through byte for byte.
func checkPrettyOnlyWhitespace(t *testing.T, in string) {
	t.Helper()
	out := PrettyHTML(in)
	if a, b := stripHTMLSpace(in), stripHTMLSpace(out); a != b {
		t.Fatalf("PrettyHTML changed more than whitespace\n in: %q\nout: %q", in, out)
	}
}

// prettyTortureDoc mixes every construct PrettyHTML special-cases, so that its
// truncations hit every "input ends here" path.
const prettyTortureDoc = `<!DOCTYPE html><?pi x?><html><head><title>a <b> c</title>` +
	`<style>.q::before{content:"<b>"}</style>` +
	`<script>if (a<b && c>d) { s = "</div>"; }</script></head>` +
	`<body><!-- a > b --><div title="x > y" data-z='q"r' u=v/w><p>a < b ` +
	`<strong>bold</strong></p><svg><path d="M0 0"/></svg><br/></br>` +
	`<pre>  keep\n  this</pre><textarea>  <i>t</i></textarea></div></div></body></html>`

// TestPrettyHTMLTruncations runs every prefix of prettyTortureDoc: none may
// panic, and each may differ from its input only in whitespace.
func TestPrettyHTMLTruncations(t *testing.T) {
	for n := 0; n <= len(prettyTortureDoc); n++ {
		checkPrettyOnlyWhitespace(t, prettyTortureDoc[:n])
	}
}

func FuzzPrettyHTML(f *testing.F) {
	for _, s := range []string{
		"", "<", "</", "<!", "<?", "<!--", "<a", `<a b="`, "<a b='", "</div",
		"<div></div></div>", "</br>", "<p>a < b</p>", "<script>a<b", "<pre>",
		prettyTortureDoc, prettyBenchPage(),
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		checkPrettyOnlyWhitespace(t, s)
	})
}

// TestPrettyHTMLAllocs pins the single allocation: the result buffer, sized
// once up front. The old version made 13 on this page (strings.Repeat per
// line, strings.ToLower per tag, and buffer regrowth).
func TestPrettyHTMLAllocs(t *testing.T) {
	if raceEnabled {
		t.Skip("allocation counts are only pinned without -race")
	}
	page := prettyBenchPage()
	allocs := testing.AllocsPerRun(100, func() { _ = PrettyHTML(page) })
	if allocs != 1 {
		t.Errorf("PrettyHTML allocated %.0f times, want 1", allocs)
	}
}

// prettyBenchPage builds a representative full page: head with meta, title
// and style, a nav list, a 20-row table, and paragraphs mixing text with
// inline elements. It avoids the constructs the pre-Phase 3 PrettyHTML
// mangled (quoted '>', '<' in raw text, comments, "/>"), so the benchmark
// compares the old and new code on the same work.
func prettyBenchPage() string {
	b := NewBuilder()
	b.Html().R(
		b.Head().R(
			b.Meta("charset", "utf-8").R(),
			b.Title().T("Bench page"),
			b.Style().T("body { margin: 0 } .row .cell { padding: 4px }"),
		),
		b.Body().R(
			b.Nav().R(
				b.Ul().R(
					b.Wrap(func() {
						for i := 0; i < 5; i++ {
							b.Li().R(b.A("href", "/page").T("Link"))
						}
					}),
				),
			),
			b.DivClass("content").R(
				b.H1().T("Report"),
				b.Table().R(
					b.THead().R(b.Tr().R(b.Th().T("A"), b.Th().T("B"), b.Th().T("C"), b.Th().T("D"))),
					b.TBody().R(
						b.Wrap(func() {
							for i := 0; i < 20; i++ {
								b.Tr("class", "row").R(
									b.Td("class", "cell").T("one"),
									b.Td("class", "cell").T("two"),
									b.Td("class", "cell").R(b.Strong().T("three")),
									b.Td("class", "cell").T("four"),
								)
							}
						}),
					),
				),
				b.Wrap(func() {
					for i := 0; i < 5; i++ {
						b.P().R(
							b.Text("Some "),
							b.Em().T("emphasised"),
							b.Text(" text and a "),
							b.A("href", "/x").T("link"),
							b.Text("."),
						)
					}
				}),
			),
		),
	)
	return b.String()
}

func BenchmarkPrettyHTML(b *testing.B) {
	page := prettyBenchPage()
	b.SetBytes(int64(len(page)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = PrettyHTML(page)
	}
}
