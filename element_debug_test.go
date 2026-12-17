package element

import (
	"bytes"
	"html"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// callerLine returns the line it was called from, so a test can compute the
// location an element made on the same line should record.
func callerLine() int {
	_, _, line, _ := runtime.Caller(1)
	return line
}

// Debug mode records where each element was made: the caller's file:line and
// function, found at a fixed depth on the stack (debugCallerFrame). Every way
// of making an element must land on the caller, not on library code.
func TestDebugLocation(t *testing.T) {
	DebugSet()
	defer DebugClear()

	b := NewBuilder()
	var s bytes.Buffer

	type made struct {
		via  string
		el   Element
		line int
	}
	var all []made
	add := func(via string, el Element, line int) { all = append(all, made{via, el, line}) }

	add("b.Div", b.Div(), callerLine())
	add("b.DivClass", b.DivClass("c"), callerLine())
	add("b.Ele", b.Ele("section"), callerLine())
	add("New", New(&s, "div"), callerLine())
	add("b.Fieldset", b.Fieldset(), callerLine())
	add("b.FieldsetClass", b.FieldsetClass("c"), callerLine())
	add("b.Img (single tag)", b.Img("src", "x"), callerLine())

	for _, m := range all {
		if m.el.dbg == nil {
			t.Errorf("%s: no debug info", m.via)
			continue
		}
		wantLoc := "element/element_debug_test.go:" + strconv.Itoa(m.line)
		if m.el.dbg.location != wantLoc {
			t.Errorf("%s: location %q, want %q", m.via, m.el.dbg.location, wantLoc)
		}
		if want := "rohanthewiz/element.TestDebugLocation"; m.el.dbg.function != want {
			t.Errorf("%s: function %q, want %q", m.via, m.el.dbg.function, want)
		}
		m.el.R()
	}
}

// An element can collect issues at two moments: when it is made (an odd
// attribute count) and in R (an unwrapped child). Both must end up in its
// report, each once. They used to be recorded on separate copies of the
// Element, and R's copy, which lacked the first issue, overwrote the other.
func TestDebugKeepsEveryIssueOnce(t *testing.T) {
	DebugSet()
	defer DebugClear()

	b := NewBuilder()
	el := b.Div("class", "row", "dangling")
	el.R("unwrapped text", "more text")

	entry, ok := concerns.snapshot()[buildConcernKey(concernOther, el.dbg.id)]
	if !ok {
		t.Fatal("no concern recorded")
	}
	want := []string{"Even number of arguments", "1st child is not properly rendered", "2nd child is not properly rendered"}
	if len(entry.issues) != len(want) {
		t.Fatalf("got %d issues %q, want %d", len(entry.issues), entry.issues, len(want))
	}
	for i, w := range want {
		if !strings.Contains(entry.issues[i], w) {
			t.Errorf("issue %d = %q, want it to contain %q", i, entry.issues[i], w)
		}
	}
}

// The same, through a *Class method: its odd-count message shows the class as
// part of the arguments, as it did when the class was prepended to them.
func TestDebugClassMethodOddCount(t *testing.T) {
	DebugSet()
	defer DebugClear()

	b := NewBuilder()
	el := b.DivClass("row", "id")
	el.R()

	issues := concerns.snapshot()[buildConcernKey(concernOther, el.dbg.id)].issues
	if len(issues) != 1 || !strings.Contains(issues[0], `Args: ["class" "row" "id"] dropping "id"`) {
		t.Errorf("got issues %q", issues)
	}
	if got := b.String(); !strings.HasPrefix(got, `<div class="row" data-ele-id="div-`) {
		t.Errorf("got %q, want class then data-ele-id", got)
	}
}

// An unwrapped child is recorded as plain text, as it is, and escaped where
// the report shows it as HTML. It is arbitrary data that may contain markup.
func TestDebugEscapesUnwrappedChild(t *testing.T) {
	DebugSet()
	defer DebugClear()

	b := NewBuilder()
	el := b.Div()
	el.R(`<img src=x onerror=alert(1)>`)

	issues := concerns.snapshot()[buildConcernKey(concernOther, el.dbg.id)].issues
	if len(issues) != 1 {
		t.Fatalf("got issues %q, want 1", issues)
	}
	if !strings.HasSuffix(issues[0], "Child: <img src=x onerror=alert(1)>") {
		t.Errorf("issue does not hold the child as plain text: %q", issues[0])
	}

	html := DebugShow()
	if strings.Contains(html, "<img src=x") {
		t.Error("DebugShow rendered the unwrapped child as live markup")
	}
	if !strings.Contains(html, "&lt;img src=x onerror=alert(1)&gt;") {
		t.Error("DebugShow does not show the unwrapped child, escaped")
	}
}

// An element passed to R without being terminated is reported with its own
// details, and a single tag passed that way is not reported at all.
func TestDebugUnterminatedElementChild(t *testing.T) {
	DebugSet()
	defer DebugClear()

	b := NewBuilder()
	parent := b.Div()
	child := b.Span()
	parent.R(child, b.Br())

	issues := concerns.snapshot()[buildConcernKey(concernOther, parent.dbg.id)].issues
	if len(issues) != 1 {
		t.Fatalf("got issues %q, want 1 (the br needs no R)", issues)
	}
	if !strings.Contains(issues[0], child.dbg.details()) {
		t.Errorf("issue %q does not describe the span", issues[0])
	}
}

// Many goroutines add issues while others read the report. Every Element
// copy shares its *debugInfo, so its issues may only be touched under the
// lock; run with -race to check.
func TestDebugConcurrentIssuesAndReport(t *testing.T) {
	DebugSet()
	defer DebugClear()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				b := NewBuilder()
				b.Div("class", "row", "dangling").R(
					"unwrapped",
					b.Span().T("ok"),
				)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 10; j++ {
			for _, entry := range concerns.snapshot() {
				_ = strings.Join(entry.issues, ";")
			}
		}
	}()
	wg.Wait()

	for key, entry := range concerns.snapshot() {
		if strings.HasPrefix(key, concernOpenTag) {
			t.Errorf("element left open: %s", entry.details())
			continue
		}
		if len(entry.issues) != 2 {
			t.Errorf("%s: got %d issues %q, want 2", key, len(entry.issues), entry.issues)
		}
	}
}

// markdownPre returns the text of the report's Markdown <pre>, still escaped
// as it is in the page.
func markdownPre(t *testing.T, page string) string {
	t.Helper()
	const open = `<pre id="markdown-content-pre">`
	i := strings.Index(page, open)
	if i < 0 {
		t.Fatal("report has no Markdown <pre>")
	}
	rest := page[i+len(open):]
	j := strings.Index(rest, "</pre>")
	if j < 0 {
		t.Fatal("Markdown <pre> is not closed")
	}
	return rest[:j]
}

// The Markdown tab holds plain Markdown: no report markup (the details used
// to be detailsHtml, SVG copy icon included), one table row per line even for
// a multi-line issue, a caller's pipe escaped so it stays in its cell, and
// all of it escaped in the page so caller data cannot become markup.
func TestDebugShowMarkdownTab(t *testing.T) {
	DebugSet()
	defer DebugClear()

	b := NewBuilder()
	parent := b.Div()
	child := b.Span()                         // left open: reported, and its details go in parent's issue
	parent.R(child, "a|b <script>x</script>") // two issues; R's message spans lines

	page := DebugShow()
	pre := markdownPre(t, page)
	if strings.ContainsAny(pre, "<>") {
		t.Fatalf("Markdown <pre> contains raw markup: %q", pre)
	}

	md := html.UnescapeString(pre) // what the copy button puts on the clipboard
	if strings.Contains(md, "<svg") || strings.Contains(md, "<strong>") {
		t.Errorf("Markdown holds report markup:\n%s", md)
	}
	if !strings.Contains(md, child.dbg.details()) {
		t.Errorf("Markdown does not describe the open span as plain text:\n%s", md)
	}
	if !strings.Contains(md, `a\|b <script>x</script>`) {
		t.Errorf("unwrapped child not shown with its pipe escaped:\n%s", md)
	}

	// Every row has the same cells as the header: a line break or a bare pipe
	// in a cell would change the count.
	rows := 0
	for _, line := range strings.Split(md, "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		rows++
		if cells := strings.Count(strings.ReplaceAll(line, `\|`, ""), "|"); cells != 4 {
			t.Errorf("row has %d pipes, want 4: %q", cells, line)
		}
	}
	if want := 1 + 2; rows != want { // header + the span's open tag + the div's issues
		t.Errorf("got %d table rows, want %d:\n%s", rows, want, md)
	}
}

// The report lists concerns in key order, identically in every view and every
// time for the same state. It used to follow map iteration order.
func TestDebugShowIsSortedAndStable(t *testing.T) {
	DebugSet()
	defer DebugClear()

	b := NewBuilder()
	for i := 0; i < 8; i++ {
		b.Div().R("unwrapped " + strconv.Itoa(i)) // a separate concern each, distinct issue text
	}

	first := DebugShow()
	for i := 0; i < 5; i++ {
		if again := DebugShow(); again != first {
			t.Fatal("two reports of the same concerns differ")
		}
	}

	var keys []string
	for key := range concerns.snapshot() {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	md := markdownPre(t, first)
	htmlTab := first[:strings.Index(first, `<pre id="markdown-content-pre">`)]
	for _, view := range []struct{ name, text string }{{"HTML", htmlTab}, {"Markdown", md}} {
		last := -1
		for _, key := range keys {
			at := strings.Index(view.text, key)
			if at < last {
				t.Errorf("%s view: %s is out of key order", view.name, key)
			}
			last = at
		}
	}
}

// DebugShow no longer switches debug mode off while it runs. It used to, and
// an element opened by another goroutine before a report and closed during it
// then skipped its close (debug mode was off), leaving its open tag recorded
// for good: reported as never closed. Reports run here until the renderers
// have done thousands of renders under them, which with the old pause left
// open tags behind on every run tried. Run with -race too: the report reads
// the concerns map other goroutines are writing.
func TestDebugShowWhileRendering(t *testing.T) {
	silenceStdout(t) // thousands of DebugShow reports otherwise flood `go test -v`
	DebugSet()
	defer DebugClear()

	var (
		wg      sync.WaitGroup
		renders atomic.Int64
		stop    atomic.Bool
	)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !stop.Load() {
				b := NewBuilder()
				b.Div().R(
					b.Ul().R(b.Li().T("a"), b.Li().T("b")),
					b.Span().T("ok"),
				)
				renders.Add(1)
			}
		}()
	}

	for renders.Load() == 0 { // let the renderers start before reporting
		runtime.Gosched()
	}
	for start := renders.Load(); renders.Load()-start < 5000; {
		_ = DebugShow()
		if !IsDebugMode() {
			t.Fatal("DebugShow left debug mode off")
		}
	}
	stop.Store(true)
	wg.Wait()

	for key := range concerns.snapshot() {
		t.Errorf("concern left behind by a finished render: %s", key)
	}
}

// silenceStdout points os.Stdout at the null device until the test ends.
//
// DebugShow always prints its Markdown report to stdout (that is its job in an
// app), and TestDebugShowWhileRendering calls it thousands of times, which
// buried the rest of `go test -v` under ~10k lines. Quieting it here rather
// than giving DebugShow a quiet option keeps the public API unchanged for a
// test-only problem.
//
// fmt.Print* read the os.Stdout variable on every call, so swapping it works.
// The swap is process-wide: it is safe because this package's tests do not
// call t.Parallel, and the caller must swap before starting any goroutine
// that prints, so the assignment happens-before their reads (race detector).
func silenceStdout(t *testing.T) {
	t.Helper()
	null, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	orig := os.Stdout
	os.Stdout = null
	t.Cleanup(func() {
		os.Stdout = orig
		_ = null.Close()
	})
}

// detailsHtml escapes every field for HTML, and the location also for the
// single-quoted JS string in the copy icon's onclick attribute.
func TestDebugDetailsHtmlEscapes(t *testing.T) {
	d := &debugInfo{
		name:     `x<y`,
		id:       `x<y-1`,
		function: `pkg.F[T<any>]`,
		location: `dir/it's\a"b.go:7`,
	}
	out := d.detailsHtml()

	for _, raw := range []string{`x<y`, `F[T<any>]`, `it's`} {
		if strings.Contains(out, raw) {
			t.Errorf("unescaped %q in %s", raw, out)
		}
	}

	const attrStart = `onclick="`
	i := strings.Index(out, attrStart)
	if i < 0 {
		t.Fatal("no onclick attribute")
	}
	attr := out[i+len(attrStart):]
	attr = attr[:strings.IndexByte(attr, '"')] // a raw " here would end the attribute early
	want := `copyToClipboard('dir/it\'s\\a"b.go:7')`
	if got := html.UnescapeString(attr); got != want {
		t.Errorf("onclick as JS sees it: %s, want %s", got, want)
	}
}

func TestMarkdownCell(t *testing.T) {
	for in, want := range map[string]string{
		"plain":                     "plain",
		"a|b":                       `a\|b`,
		"line one\n\t\tline two  x": "line one line two x",
		"":                          "",
	} {
		if got := markdownCell(in); got != want {
			t.Errorf("markdownCell(%q) = %q, want %q", in, got, want)
		}
	}
}

// An element whose creation site is unknown (runtime.Caller failed, or the
// playground runner blanked it) is described by its id alone: no empty
// "in  ()" and no copy-location icon with nothing to copy.
func TestDebugDetailsWithoutLocation(t *testing.T) {
	d := &debugInfo{name: "br", id: "br-abcdefgh"}
	if got, want := d.details(), "Element br-abcdefgh"; got != want {
		t.Errorf("details() = %q, want %q", got, want)
	}
	if got, want := d.detailsHtml(), "<strong>br</strong> tag br-abcdefgh"; got != want {
		t.Errorf("detailsHtml() = %q, want %q", got, want)
	}

	d.function, d.location = "main.main", "app/main.go:12"
	if got, want := d.details(), "Element br-abcdefgh in main.main (app/main.go:12)"; got != want {
		t.Errorf("details() with location = %q, want %q", got, want)
	}
	if !strings.Contains(d.detailsHtml(), "copyToClipboard('app/main.go:12')") {
		t.Errorf("detailsHtml() with location lacks the copy icon: %s", d.detailsHtml())
	}
}
