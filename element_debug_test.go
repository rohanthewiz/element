package element

import (
	"bytes"
	"runtime"
	"strconv"
	"strings"
	"sync"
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

// An unwrapped child is shown in the HTML report. It is arbitrary data, so it
// must be escaped there; an element child is shown as the report's own markup.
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
	if strings.Contains(issues[0], "<img") || !strings.Contains(issues[0], "&lt;img src=x onerror=alert(1)&gt;") {
		t.Errorf("unwrapped child not escaped: %q", issues[0])
	}

	if html := DebugShow(); strings.Contains(html, "<img src=x") {
		t.Error("DebugShow rendered the unwrapped child as live markup")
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
	if !strings.Contains(issues[0], "<strong>span</strong> tag "+child.dbg.id) {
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
