package runner

import (
	"bytes"
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/traefik/yaegi/interp"
)

// The programs below are written with explicit "\n\t" so their line and
// column numbers can be read off the string; the comment beside each
// names the line the test expects marked.

// TestRunPanicMarksFunction pins N-035 end to end: a panic marks the `func`
// line of the innermost user function, skipping library frames, names that
// function in the message, and the trace's user frames point at the same
// place.
func TestRunPanicMarksFunction(t *testing.T) {
	for _, tc := range []struct {
		name      string
		src       string
		line, col int
		msg       string // the whole message, panic value first
		stderr    string // the whole rewritten trace; "" skips the check
	}{
		{
			// The panic is on line 7, and yaegi's trace says 4:7 (f's
			// first expression) and 13:2: neither is marked.
			name: "panic deep inside a function",
			src: "package main\n\n" +
				"func f(n int) int {\n" + // 3
				"\ta := n + 1\n" + // 4
				"\tb := a * 2\n" +
				"\tif b > 3 {\n" +
				"\t\tpanic(\"boom\")\n" + // 7
				"\t}\n" +
				"\treturn b\n" +
				"}\n\n" +
				"func main() {\n" + // 12
				"\tx := 1\n" +
				"\tf(x + 1)\n" +
				"}\n",
			line: 3, col: 1,
			msg:    "boom (panicked in f; exact line unknown)",
			stderr: "3:1: panic: main.f(...)\n12:1: panic: main.main(...)\n",
		},
		{
			// A nil *Builder panics inside element: the library frame is
			// named but skipped, and main is marked.
			name: "panic inside element",
			src: "package main\n\n" +
				"import (\n\t\"fmt\"\n\n\t\"github.com/rohanthewiz/element\"\n)\n\n" +
				"func main() {\n" + // 9
				"\tvar b *element.Builder\n" +
				"\tb.Div(\"class\", \"x\").R()\n" +
				"\tfmt.Println(b.String())\n" +
				"}\n",
			line: 9, col: 1,
			msg: "reflect: call of reflect.Value.Field on zero Value " +
				"(panicked in element.Div, called from main; exact line unknown)",
		},
		{
			// A component's Render, called back by element: the method is
			// named with its receiver type, which yaegi's trace drops.
			name: "panic in a component method",
			src: "package main\n\n" +
				"import (\n\t\"fmt\"\n\n\t\"github.com/rohanthewiz/element\"\n)\n\n" +
				"type Card struct{ items []string }\n\n" +
				"func (c *Card) Render(b *element.Builder) any {\n" + // 11
				"\tb.P().T(c.items[3])\n" +
				"\treturn nil\n" +
				"}\n\n" +
				"func main() {\n" +
				"\tb := element.NewBuilder()\n" +
				"\telement.RenderComponents(b, &Card{})\n" +
				"\tfmt.Println(b.String())\n" +
				"}\n",
			line: 11, col: 1,
			msg: "reflect: slice index out of range (panicked in Card.Render; exact line unknown)",
		},
		{
			name: "panic in a func literal",
			src: "package main\n\n" +
				"func main() {\n" +
				"\tx := 0\n" +
				"\tdo := func() {\n" + // 5, the literal at col 8
				"\t\tvar m map[string]int\n" +
				"\t\tm[\"a\"] = x\n" +
				"\t}\n" +
				"\tdo()\n" +
				"}\n",
			line: 5, col: 8,
			msg:    "assignment to entry in nil map (panicked in a func literal in main; exact line unknown)",
			stderr: "5:8: panic: main.main.func(...)\n3:1: panic: main.main(...)\n",
		},
		{
			// A panic value is not parsed: it must not become a position.
			name: "panic value that looks like a position",
			src: "package main\n\n" +
				"func main() {\n" + // 3
				"\tpanic(\"4:17: bad\")\n" +
				"}\n",
			line: 3, col: 1,
			msg: "4:17: bad (panicked in main; exact line unknown)",
		},
		{
			// Package initialization calls f: f is marked, and the
			// package-level frame ("main") keeps yaegi's position.
			name: "panic in a function called during initialization",
			src: "package main\n\n" +
				"var x = f()\n\n" +
				"func f() int {\n" + // 5
				"\tpanic(\"init\")\n" +
				"}\n\n" +
				"func main() { _ = x }\n",
			line: 5, col: 1,
			msg:    "init (panicked in f; exact line unknown)",
			stderr: "5:1: panic: main.f(...)\n3:9: panic: main(...)\n",
		},
		{
			// The innermost user frame is package initialization itself:
			// no function to point at, so nothing is marked.
			name: "panic in a package-level initializer",
			src: "package main\n\n" +
				"var a = 1\n\n" +
				"var x = []int{}[a]\n\n" +
				"func main() { _ = x }\n",
			msg: "reflect: slice index out of range",
		},
		{
			// A recovered panic leaves g's frame ahead of main's in the
			// trace, so the first user frame is not the final panic's. The
			// source calls recover: nothing is marked, frames still move.
			name: "source that recovers",
			src: "package main\n\n" +
				"func g() { panic(\"first\") }\n\n" + // 3
				"func safe() {\n" +
				"\tdefer func() { recover() }()\n" +
				"\tg()\n" +
				"}\n\n" +
				"func main() {\n" + // 10
				"\tsafe()\n" +
				"\tvar m map[string]int\n" +
				"\tm[\"a\"] = 1\n" +
				"}\n",
			msg:    "assignment to entry in nil map",
			stderr: "3:1: panic: main.g(...)\n10:1: panic: main.main(...)\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			res := Run(ctx, tc.src)
			if res.Err == nil {
				t.Fatal("Run did not panic")
			}
			if _, ok := errors.AsType[interp.Panic](res.Err); !ok {
				t.Errorf("error %T no longer wraps interp.Panic", res.Err)
			}
			if res.Line != tc.line || res.Col != tc.col || res.Err.Error() != tc.msg {
				t.Errorf("got %d:%d %q\nwant %d:%d %q", res.Line, res.Col, res.Err, tc.line, tc.col, tc.msg)
			}
			if tc.stderr != "" && res.Stderr != tc.stderr {
				t.Errorf("stderr\n%s\nwant\n%s", res.Stderr, tc.stderr)
			}
		})
	}
}

// TestYaegiPanicTraceShowsFunctionEntry pins the yaegi behaviour panicpos.go
// works around: each trace line gives the frame's entry, not the line that
// panicked (traefik/yaegi#1266). When a yaegi bump makes this fail, the
// trace's position is the panic site: mark it, instead of the function.
func TestYaegiPanicTraceShowsFunctionEntry(t *testing.T) {
	const src = "package main\n\n" +
		"func f(n int) int {\n" +
		"\ta := n + 1\n" + // 4: the entry, n at col 7
		"\tif a > 1 {\n" +
		"\t\tpanic(\"boom\")\n" + // 6: the panic
		"\t}\n" +
		"\treturn a\n" +
		"}\n\n" +
		"func main() { f(1) }\n"
	var stderr bytes.Buffer
	i := interp.New(interp.Options{Stderr: &stderr, Stdout: &bytes.Buffer{}})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := i.EvalWithContext(ctx, src); err == nil {
		t.Fatal("no panic")
	}
	first, _, _ := strings.Cut(stderr.String(), "\n")
	switch first {
	case "4:7: panic: main.f(...)":
		// The known behaviour.
	case "6:3: panic: main.f(...)":
		t.Fatal("yaegi now reports the panicking line (traefik/yaegi#1266 fixed): " +
			"mark the innermost user frame's own position (panicpos.go)")
	default:
		t.Fatalf("yaegi's panic trace changed shape: %q (parsePanicFrame reads it)", first)
	}
}

// TestStagedSourcesNeverRecover backs explainPanic's assumption that every
// frame of a recovered panic in the trace comes from a recover in the
// user's own source, which it can see. A recover in a staged library would
// put an unrelated frame ahead of the final panic's and get it marked.
func TestStagedSourcesNeverRecover(t *testing.T) {
	gofs, err := gopathFS()
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	n := 0
	err = fs.WalkDir(gofs, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		data, err := fs.ReadFile(gofs, path)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(fset, path, data, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		n++
		if callsRecover(f) {
			t.Errorf("%s calls recover: explainPanic would need to tell its frames apart", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no staged sources")
	}
}

func TestParsePanicFrame(t *testing.T) {
	user := interp.DefaultSourceName
	for _, tc := range []struct {
		text      string
		ok, isUsr bool
		name      string
		line, col int
	}{
		{"6:7: panic: main.f(...)", true, true, "main.f", 6, 7},
		{"_.go:6:7: panic: main.f(...)", true, true, "main.f", 6, 7},
		{"3:5: panic: main(...)", true, true, "main", 3, 5},
		{"src/github.com/rohanthewiz/element/builder_elements.go:163:20: panic: github.com/rohanthewiz/element.Div(...)",
			true, false, "github.com/rohanthewiz/element.Div", 0, 0},
		{"other.go:6:7: panic: main.f(...)", true, false, "main.f", 0, 0},
		{"-: panic: main.f(...)", true, false, "main.f", 0, 0},
		{"0:0: panic: main.f(...)", true, false, "main.f", 0, 0},
		{"6:7: panic: main.f", false, false, "", 0, 0},
		{"boom", false, false, "", 0, 0},
		{"", false, false, "", 0, 0},
	} {
		fr, ok := parsePanicFrame(tc.text, user)
		if ok != tc.ok || fr.user != tc.isUsr || fr.name != tc.name || fr.line != tc.line || fr.col != tc.col {
			t.Errorf("%q: got ok=%v %+v", tc.text, ok, fr)
		}
	}
}

// TestExplainPanicRefusesWhatItCannotVouchFor feeds explainPanic traces
// yaegi would not write today: each must leave the error and the trace as
// they were rather than mark a function the frame does not name.
func TestExplainPanicRefusesWhatItCannotVouchFor(t *testing.T) {
	const src = "package main\n\n" +
		"func f() {\n" + // 3
		"\tpanic(\"boom\")\n" +
		"}\n\n" +
		"func main() {\n" + // 7
		"\tf()\n" +
		"}\n"
	boom := interp.Panic{Value: "boom"}
	for _, tc := range []struct{ name, trace string }{
		{"frame names another function", "4:2: panic: main.g(...)\n8:2: panic: main.main(...)\n"},
		{"frame names a literal, position is in a declaration", "4:2: panic: main.f.func(...)\n"},
		{"position outside every function", "1:1: panic: main.f(...)\n"},
		{"position past the end of the file", "40:2: panic: main.f(...)\n"},
		{"column past the end of the file", "9:80: panic: main.f(...)\n"},
		{"no frames", ""},
		{"library frames only", "src/github.com/rohanthewiz/element/element.go:3:2: panic: github.com/rohanthewiz/element.X(...)\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err, line, col, _ := explainPanic(boom, src, tc.trace, interp.DefaultSourceName)
			if line != 0 || col != 0 || err.Error() != "boom" {
				t.Errorf("got %d:%d %q, want no mark", line, col, err)
			}
		})
	}

	// A frame that does not resolve keeps its line, even when an outer
	// frame resolves (and is rewritten, but not marked).
	err, line, _, trace := explainPanic(boom, src, "4:2: panic: main.g(...)\n8:2: panic: main.main(...)\n", interp.DefaultSourceName)
	if line != 0 || err.Error() != "boom" || trace != "4:2: panic: main.g(...)\n7:1: panic: main.main(...)\n" {
		t.Errorf("got %d %q, trace %q", line, err, trace)
	}
}

// TestEnclosingFunc covers the position rules frameFunc relies on.
func TestEnclosingFunc(t *testing.T) {
	const src = "package main\n\n" +
		"func main() {\n" + // 3
		"\tdo := func() {\n" + // 4: the literal's func at col 8
		"\t\tprintln(1)\n" + // 5
		"\t}\n" +
		"\tdo()\n" + // 7
		"}\n"
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "_.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	tf := fset.File(file.Pos())
	name := func(decl *ast.FuncDecl, lit *ast.FuncLit) string {
		var s string
		if decl != nil {
			s = decl.Name.Name
		}
		if lit != nil {
			s += "+lit@" + fset.Position(lit.Pos()).String()
		}
		return s
	}
	for _, tc := range []struct {
		line, col int
		want      string
	}{
		{5, 3, "main+lit@_.go:4:8"}, // inside the literal's body
		{4, 8, "main"},              // on the literal's func keyword: main's body
		{7, 2, "main"},
		{3, 1, ""}, // on main's func keyword: in no body
	} {
		pos, ok := filePos(tf, tc.line, tc.col)
		if !ok {
			t.Fatalf("%d:%d not in the file", tc.line, tc.col)
		}
		if got := name(enclosingFunc(file, pos)); got != tc.want {
			t.Errorf("%d:%d: got %q, want %q", tc.line, tc.col, got, tc.want)
		}
	}
}
