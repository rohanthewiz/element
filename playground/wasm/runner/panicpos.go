package runner

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

// Panic positions (N-035).
//
// A panic in interpreted code comes back from EvalWithContext as
// interp.Panic, whose Error() is only the panic value ("boom"). Where it
// happened is only in the trace yaegi writes to Stderr while the panic
// unwinds: one line per interpreted frame, innermost first.
//
//	<pos>: panic: <func>(...)
//
//	6:7: panic: main.f(...)                user file (yaegi trims "_.go:")
//	src/github.com/rohanthewiz/element/builder_elements.go:163:20: panic: github.com/rohanthewiz/element.Div(...)
//	16:2: panic: main.main(...)
//	3:5: panic: main(...)                  package initialization (var x = f())
//
// <pos> is not the line that panicked. yaegi's runCfg (interp/run.go)
// declares the running builtin with := in its loop, shadowing the variable
// its recover handler reads, so the handler always falls back to the
// frame's entry node: the first expression the function evaluates
// (traefik/yaegi#1266, open since 2021). For
//
//	5  func f(n int) int {
//	6  	a := n + 1          <- the trace says 6:7
//	   	…
//	10 	panic("boom")       <- the panic
//
// so marking <pos> would point at the wrong line in any function whose panic
// is not its first statement, and an outer frame's <pos> is that caller's
// first statement, not its call. What the trace does tell reliably is which
// function each frame is. The runner therefore marks a function, not a line:
//
//   - the frame's <pos> is resolved to the innermost function of the user's
//     source whose body holds it, which must agree with the frame's name
//     (main.f is a func declaration named f, main.main.func a literal);
//   - every user frame that resolves has its <pos> rewritten to that
//     function's `func` keyword, so the trace names no line that did not
//     panic, and agrees with the band;
//   - the innermost user frame, skipping library frames, is marked: the
//     editor band goes on its `func` line and the message says which
//     function panicked and that the line inside it is unknown.
//
// yaegi v2 reports real lines (Go's own trace format), so this goes, or is
// redone, with the move to v2 (N-034). TestYaegiPanicTraceShowsFunctionEntry
// fails as soon as a v0 bump fixes #1266, at which point the frame position
// itself is worth marking.

// panicFrame is one line of yaegi's panic trace.
type panicFrame struct {
	name      string // yaegi's frame name: "main.f", "main.main.func", "github.com/rohanthewiz/element.Div", "main"
	user      bool   // the position is in the user's source
	line, col int    // that position (the frame's entry, see above); 0 when not user
}

// parsePanicFrame parses one trace line; ok is false for any other text.
// A frame whose position names another file, or none ("-", when a node has
// no position), comes back with user false: it can never be marked, but
// still counts as a frame, so it is never mistaken for the absence of one.
func parsePanicFrame(text, userFile string) (fr panicFrame, ok bool) {
	pos, rest, ok := strings.Cut(text, ": panic: ")
	if !ok || !strings.HasSuffix(rest, "(...)") {
		return panicFrame{}, false
	}
	fr.name = strings.TrimSuffix(rest, "(...)")

	// pos is "L:C" in the user's file (yaegi trims its name, but accept it
	// untrimmed too) or "<file>:L:C". Split from the right: a library path
	// holds no colon today, but the line and column are always the last two
	// fields.
	c := strings.LastIndexByte(pos, ':')
	if c < 0 {
		return fr, true
	}
	head, colText := pos[:c], pos[c+1:]
	file, lineText := "", head
	if l := strings.LastIndexByte(head, ':'); l >= 0 {
		file, lineText = head[:l], head[l+1:]
	}
	if file != "" && file != userFile {
		return fr, true
	}
	line, err1 := strconv.Atoi(lineText)
	col, err2 := strconv.Atoi(colText)
	if err1 != nil || err2 != nil || line < 1 || col < 1 {
		return fr, true
	}
	fr.user, fr.line, fr.col = true, line, col
	return fr, true
}

// explainPanic turns a run's interp.Panic into what the page shows: the
// error (the panic value, plus the function it panicked in), the position
// to mark (0, 0 if none), and stderr with every user frame's position moved
// to its function's `func` keyword. See the comment at the top of the file.
//
// Without a function it can vouch for, err comes back unchanged with 0, 0,
// so a panic is never marked worse than before. The rewritten trace still
// comes back: each rewritten frame is correct on its own. Frames that do not
// resolve (library frames, package initialization's "main") keep yaegi's
// position.
func explainPanic(err error, src, stderr, userFile string) (out error, line, col int, trace string) {
	fset := token.NewFileSet()
	file, perr := parser.ParseFile(fset, userFile, src, parser.SkipObjectResolution)
	if perr != nil {
		// The program ran, so it parses; this only guards a parser that
		// disagrees with yaegi's.
		return err, 0, 0, stderr
	}
	tf := fset.File(file.Pos())

	// A recovered panic prints the frames it unwound through too, and
	// nothing in stderr separates them from the final panic's frames:
	//
	//	func g() { panic("first") }                       5:12: panic: main.g(...)    <- recovered in safe
	//	func main() { safe(); var m map[string]int        13:2: panic: main.main(...) <- the run's error
	//	              m["a"] = 1 }
	//
	// so "the first user frame" would blame g. The staged libraries never
	// recover (TestStagedSourcesNeverRecover); when the user's code can,
	// nothing is marked. The frames are still rewritten.
	markable := !callsRecover(file)

	lines := strings.Split(stderr, "\n")
	var (
		innermost  *panicFrame // the first frame of all, library or not
		markedName string      // the innermost user frame's function, once resolved
		userSeen   bool        // the innermost user frame has been looked at
	)
	for i, text := range lines {
		fr, ok := parsePanicFrame(text, userFile)
		if !ok {
			continue
		}
		if innermost == nil {
			innermost = &fr
		}
		if !fr.user {
			continue
		}
		fn, name, ok := frameFunc(file, tf, fr)
		var p token.Position
		if ok {
			p = fset.Position(fn)
			// Same shape as yaegi's own line, position replaced.
			lines[i] = fmt.Sprintf("%d:%d: panic: %s(...)", p.Line, p.Column, fr.name)
		}
		if userSeen {
			continue
		}
		// Only the innermost user frame is ever marked: if it does not
		// resolve, an outer one would be named as the panicking function,
		// which it is not.
		userSeen = true
		if ok && markable {
			line, col, markedName = p.Line, p.Column, name
		}
	}
	trace = strings.Join(lines, "\n")
	if line == 0 {
		return err, 0, 0, trace
	}

	where := markedName
	if !innermost.user {
		// The panic started in a library (element.Div, …) that the user's
		// function called: name both, since only the second is in the editor.
		where = shortFrameName(innermost.name) + ", called from " + markedName
	}
	// %w keeps the interp.Panic, and its Value, reachable for errors.As.
	return fmt.Errorf("%w (panicked in %s; exact line unknown)", err, where), line, col, trace
}

// frameFunc resolves a user frame to its function in the user's source: the
// position of its `func` keyword and a name to show ("f", "Card.Render", "a
// func literal in main"). ok is false unless the innermost function holding
// the frame's position is the kind and name the frame claims, so a frame is
// never pinned on a function it does not name.
func frameFunc(file *ast.File, tf *token.File, fr panicFrame) (fn token.Pos, name string, ok bool) {
	// "main" alone is the package's initialization: no function to point at.
	dot := strings.LastIndexByte(fr.name, '.')
	if dot < 0 {
		return token.NoPos, "", false
	}
	want := fr.name[dot+1:] // "f", "Render" (yaegi drops the receiver), or "func"

	pos, ok := filePos(tf, fr.line, fr.col)
	if !ok {
		return token.NoPos, "", false
	}
	decl, lit := enclosingFunc(file, pos)
	switch {
	case want == "func" && lit != nil:
		if decl == nil {
			return lit.Pos(), "a func literal", true
		}
		return lit.Pos(), "a func literal in " + declName(decl), true
	case want != "func" && lit == nil && decl != nil && decl.Name.Name == want:
		return decl.Pos(), declName(decl), true
	}
	return token.NoPos, "", false
}

// filePos converts a 1-based line:col (columns count bytes, as go/token's
// do, and yaegi's positions are go/token's) into a token.Pos, rejecting any
// position outside the file.
func filePos(tf *token.File, line, col int) (token.Pos, bool) {
	if line < 1 || line > tf.LineCount() || col < 1 {
		return token.NoPos, false
	}
	off := tf.Offset(tf.LineStart(line)) + col - 1
	if off >= tf.Size() {
		return token.NoPos, false
	}
	return tf.Pos(off), true
}

// enclosingFunc finds the func declaration whose body holds pos and the
// innermost func literal whose body holds pos (nil when pos is in neither).
// A position on a literal's own `func` keyword is in the enclosing body, not
// the literal's, so a function whose first statement is a literal resolves
// to the function.
func enclosingFunc(file *ast.File, pos token.Pos) (decl *ast.FuncDecl, lit *ast.FuncLit) {
	inBody := func(b *ast.BlockStmt) bool { return b != nil && b.Lbrace < pos && pos < b.Rbrace }
	ast.Inspect(file, func(n ast.Node) bool {
		// Skip subtrees that cannot hold pos. Inspect visits parents before
		// children, so the last literal assigned is the innermost.
		if n == nil || pos < n.Pos() || pos >= n.End() {
			return false
		}
		switch fn := n.(type) {
		case *ast.FuncDecl:
			if inBody(fn.Body) {
				decl = fn
			}
		case *ast.FuncLit:
			if inBody(fn.Body) {
				lit = fn
			}
		}
		return true
	})
	return decl, lit
}

// declName is a declaration's name as a reader looks for it: "f", or
// "Card.Render" for a method (the receiver's type without * or type
// parameters).
func declName(d *ast.FuncDecl) string {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return d.Name.Name
	}
	t := d.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
			continue
		case *ast.ParenExpr:
			t = x.X
			continue
		case *ast.IndexExpr:
			t = x.X
			continue
		case *ast.IndexListExpr:
			t = x.X
			continue
		case *ast.Ident:
			return x.Name + "." + d.Name.Name
		}
		return d.Name.Name
	}
}

// shortFrameName drops a library frame's import path down to its last
// element: "github.com/rohanthewiz/element.Div" reads "element.Div".
func shortFrameName(name string) string {
	return name[strings.LastIndexByte(name, '/')+1:]
}

// callsRecover reports whether the source calls the recover builtin
// anywhere. A local function named recover counts too: being conservative
// only costs a mark.
func callsRecover(file *ast.File) bool {
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "recover" {
				found = true
			}
		}
		return !found
	})
	return found
}
