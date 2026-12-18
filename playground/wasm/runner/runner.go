// Package runner executes user Go programs that import
// github.com/rohanthewiz/element (and .../element/components) using the
// yaegi interpreter. The element and serr sources are embedded at build time
// (see playground/build.sh, which stages them into srcfs/) and exposed to
// the interpreter through a virtual GOPATH filesystem, so the playground
// needs no network and no Go toolchain at runtime — it works the same
// compiled to WebAssembly in a browser as it does natively.
package runner

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"go/scanner"
	"io/fs"
	"strconv"
	"strings"
	"sync"
	"testing/fstest"
	"time"

	"github.com/traefik/yaegi/interp"

	"github.com/rohanthewiz/element/playground/wasm/symbols"
)

// srcfs is staged by playground/build.sh:
//
//	srcfs/element/*.go + assets/debug_table.{js,css}
//	srcfs/element/components/*.go
//	srcfs/serr/*.go
//
//go:embed all:srcfs
var rawFS embed.FS

const (
	elementMod    = "github.com/rohanthewiz/element"
	componentsMod = "github.com/rohanthewiz/element/components"
	serrMod       = "github.com/rohanthewiz/serr"
)

var (
	gopathOnce sync.Once
	gopath     fstest.MapFS
	gopathErr  error
)

// gopathFS lazily assembles the virtual GOPATH the interpreter resolves
// imports against. Built once; yaegi only reads from it.
func gopathFS() (fstest.MapFS, error) {
	gopathOnce.Do(func() {
		gopath, gopathErr = buildGopathFS()
	})
	return gopath, gopathErr
}

func buildGopathFS() (fstest.MapFS, error) {
	m := fstest.MapFS{}
	stage := func(from, mod string, transform func(name string, data []byte) ([]byte, error)) error {
		entries, err := fs.ReadDir(rawFS, from)
		if err != nil {
			return fmt.Errorf("srcfs missing %s (run playground/build.sh stage): %w", from, err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			data, err := fs.ReadFile(rawFS, from+"/"+name)
			if err != nil {
				return err
			}
			if transform != nil {
				if data, err = transform(name, data); err != nil {
					return fmt.Errorf("%s/%s: %w", from, name, err)
				}
			}
			m["src/"+mod+"/"+name] = &fstest.MapFile{Data: data}
		}
		return nil
	}

	if err := stage("srcfs/element", elementMod, elementCompat); err != nil {
		return nil, err
	}
	if err := stage("srcfs/element/components", componentsMod, nil); err != nil {
		return nil, err
	}
	// yaegi (through v0.16.x master) has no min/max builtins (Go 1.21).
	// The components package uses them on ints only; a package-level shim
	// shadows the predeclared names, which is legal Go.
	m["src/"+componentsMod+"/zz_yaegi_compat.go"] = &fstest.MapFile{Data: []byte(
		"package components\n\n" +
			"func min(a, b int) int {\n\tif a < b {\n\t\treturn a\n\t}\n\treturn b\n}\n\n" +
			"func max(a, b int) int {\n\tif a > b {\n\t\treturn a\n\t}\n\treturn b\n}\n")}
	if err := stage("srcfs/serr", serrMod, nil); err != nil {
		return nil, err
	}
	return m, nil
}

// elementCompat rewrites element sources for interpretation. yaegi cannot
// process //go:embed directives or the Go 1.21 `clear` builtin, both used
// only in element_debug.go, and debug creation locations are meaningless
// under it (see the rewrite below). Each rewrite must apply — a silent no-op would
// surface later as a confusing interpreter error, so unmatched patterns fail
// the build of the virtual filesystem instead.
//
// yaegi v2 (github.com/traefik/yaegi/v2) needs none of this, nor the
// min/max shim above: natively it runs element's sources unmodified, with
// real debug creation locations. It cannot run in the browser yet, because it
// has no standard library types for js/wasm (traefik/yaegi#1787). N-034 in
// ai_docs/todo/next-list.md records the trial.
func elementCompat(name string, data []byte) ([]byte, error) {
	if name != "element_debug.go" {
		if bytes.Contains(data, []byte("//go:embed")) || containsBuiltin(data) {
			return nil, fmt.Errorf("uses //go:embed, clear, min, or max — extend elementCompat")
		}
		return data, nil
	}
	s := string(data)

	replace := func(old, new, what string) error {
		replaced := strings.Replace(s, old, new, 1)
		if replaced == s {
			return fmt.Errorf("expected %s not found — element_debug.go changed, update elementCompat", what)
		}
		s = replaced
		return nil
	}

	if err := replace("\t_ \"embed\"\n", "", `import _ "embed"`); err != nil {
		return nil, err
	}
	for _, embedded := range []struct{ file, varName string }{
		{"assets/debug_table.js", "tableJS"},
		{"assets/debug_table.css", "tableCSS"},
	} {
		asset, err := fs.ReadFile(rawFS, "srcfs/element/"+embedded.file)
		if err != nil {
			return nil, fmt.Errorf("embedded asset %s: %w", embedded.file, err)
		}
		err = replace(
			"//go:embed "+embedded.file+"\nvar "+embedded.varName+" string",
			"var "+embedded.varName+" = "+strconv.Quote(string(asset)),
			"//go:embed "+embedded.file)
		if err != nil {
			return nil, err
		}
	}
	// Creation locations: newDebugInfo asks runtime.Caller for the frame
	// debugCallerFrame levels up, which in compiled code is the user's call
	// (b.Div(...)). Interpreted code has no runtime frames of its own, so
	// under yaegi that frame is always the interpreter's (interp.runCfg,
	// interp/run.go:234), the same for every element. Blank both fields
	// instead, and the report shows the element id without a location
	// (debugInfo.hasWhere). Finding the user's line would need yaegi's
	// internal frame data, which it does not expose to interpreted code.
	// The serr import stays used through a blank-identifier reference.
	if err := replace(
		"\t\tfunction: serr.FunctionName(debugCallerFrame),\n\t\tlocation: serr.FunctionLoc(debugCallerFrame),",
		"\t\tfunction: \"\", // blanked by the playground runner (elementCompat)\n\t\tlocation: \"\",",
		"newDebugInfo's serr.FunctionName/FunctionLoc calls"); err != nil {
		return nil, err
	}
	s += "\nvar _ = serr.FunctionName // keeps the import used after elementCompat\n"
	if err := replace("\tclear(con.cmap)",
		"\tfor k := range con.cmap {\n\t\tdelete(con.cmap, k)\n\t}",
		"clear(con.cmap)"); err != nil {
		return nil, err
	}
	return []byte(s), nil
}

// containsBuiltin reports whether source calls a builtin yaegi lacks.
// Line-based and crude, but only guards library sources we control.
func containsBuiltin(data []byte) bool {
	for _, pat := range [][]byte{[]byte("\tclear("), []byte(" clear("), []byte("= min("), []byte("= max(")} {
		if bytes.Contains(data, pat) {
			return true
		}
	}
	return false
}

// Result is the outcome of interpreting one user program.
type Result struct {
	Stdout string // whatever the program printed — the playground treats it as HTML
	// Interpreter panic traces (the playground's symbols have no os or log,
	// so user code cannot write here). A user frame's position is its
	// function's `func` keyword, not yaegi's (see panicpos.go).
	Stderr string
	Ms     float64 // wall-clock interpretation time in milliseconds
	Err    error   // nil on success
	// Best-effort position of Err within the user's source (1-based; 0 if unknown).
	Line, Col int
}

// Run interprets src (a complete Go main program) with a fresh interpreter.
// The context bounds runaway programs — pass a timeout for untrusted input.
func Run(ctx context.Context, src string) Result {
	gofs, err := gopathFS()
	if err != nil {
		return Result{Err: err}
	}

	var stdout, stderr bytes.Buffer
	i := interp.New(interp.Options{
		GoPath:               ".",
		SourcecodeFilesystem: gofs,
		Stdout:               &stdout,
		Stderr:               &stderr,
	})
	if err := i.Use(symbols.Symbols); err != nil {
		return Result{Err: err}
	}

	start := time.Now()
	_, err = i.EvalWithContext(ctx, src)
	res := Result{
		Stdout: stdout.String(),
		Stderr: stderr.String(),
		Ms:     float64(time.Since(start).Microseconds()) / 1000,
		Err:    err,
	}
	if err != nil {
		if _, ok := errors.AsType[interp.Panic](err); ok {
			// A panic's message is only its value; its whereabouts are in
			// the trace on stderr, which explainPanic reads (panicpos.go).
			// It must not reach splitErrPosition: a value such as
			// "4:17: bad" would read as a position.
			res.Err, res.Line, res.Col, res.Stderr = explainPanic(err, src, res.Stderr, interp.DefaultSourceName)
		} else {
			// The position moves out of the message into Line/Col: the page
			// prints "line L:C — message" and marks line L in the editor.
			res.Err, res.Line, res.Col = splitErrPosition(err, interp.DefaultSourceName)
		}
	}
	return res
}

// splitErrPosition separates err's position in the user's source from its
// message, so the page can print "line L:C — message" (not "line 4:17 —
// 4:17: …") and mark line L. Without a position in the user's source, err
// comes back unchanged with 0, 0. Run and Format share it, so a syntax error
// reads the same, and marks the same line, from the run and the fmt button.
//
// userFile is the name the parser gave the user's source: yaegi parses it as
// interp.DefaultSourceName ("_.go"), go/format with no name ("").
//
// Errors arrive in two shapes:
//
//	scanner.ErrorList  syntax errors, from go/format and from yaegi, which
//	                   returns go/parser's list as is. Its Error() reads
//	                   "_.go:6:18: missing ',' … (and 1 more errors)"; the
//	                   positions are structured, so no text is parsed.
//	plain text         yaegi's own errors (type checks, cfgError):
//	                   "4:17: cannot convert 1 to string". yaegi trims "_.go:"
//	                   from these itself (interp/cfg.go); errPosition's caller
//	                   still accepts it, in case an error escapes that trim.
//
// An error inside a library source (src/github.com/rohanthewiz/element/…)
// keeps its whole message and gets no position: that line is not in the
// user's editor, and marking the same number there would point at the wrong
// code. Only the user's own file name is ever stripped, never any "<file>:".
func splitErrPosition(err error, userFile string) (out error, line, col int) {
	var list scanner.ErrorList
	if errors.As(err, &list) && len(list) > 0 {
		// go/parser sorts the list by position; the first entry is the one
		// worth pointing at (the rest are usually fallout from it).
		first := list[0]
		if first.Pos.Filename != userFile || first.Pos.Line < 1 {
			return err, 0, 0
		}
		msg := first.Msg
		if n := len(list) - 1; n > 0 {
			msg += fmt.Sprintf(" (and %d more)", n)
		}
		return errors.New(msg), first.Pos.Line, first.Pos.Column
	}

	text := err.Error()
	if userFile != "" {
		text = strings.TrimPrefix(text, userFile+":")
	}
	line, col, msg := errPosition(text)
	if line == 0 {
		return err, 0, 0
	}
	return errors.New(msg), line, col
}

// errPosition extracts a leading "line:col: " position from an error message
// and returns the message after it. Anything else in front of the numbers (a
// library path such as "src/github.com/...:12:3: ") fails the parse, so
// such errors carry no user position.
func errPosition(text string) (line, col int, msg string) {
	head, rest, ok := strings.Cut(text, ": ")
	if !ok {
		return 0, 0, text
	}
	l, c, ok := strings.Cut(head, ":")
	if !ok {
		return 0, 0, text
	}
	ln, err1 := strconv.Atoi(l)
	cn, err2 := strconv.Atoi(c)
	if err1 != nil || err2 != nil || ln < 1 || cn < 1 {
		return 0, 0, text
	}
	return ln, cn, rest
}
