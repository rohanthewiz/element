package runner

import (
	"context"
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
	"strings"
	"testing"
	"time"

	"github.com/traefik/yaegi/interp"
)

// Line 6 is missing its closing paren: the parser reports the newline after
// `fmt.Println("hi"` (col 18), then a second error on line 7.
const syntaxErrSrc = "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"hi\"\n}\n"

// TestRunSyntaxErrorPosition pins N-033: yaegi returns go/parser's
// scanner.ErrorList with the user's file named "_.go", and the run must
// still report the line (the editor band) and a message without the
// position in it.
func TestRunSyntaxErrorPosition(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res := Run(ctx, syntaxErrSrc)
	if res.Err == nil {
		t.Fatal("Run accepted a syntax error")
	}
	if res.Line != 6 || res.Col != 18 {
		t.Errorf("position = %d:%d, want 6:18 (err %q)", res.Line, res.Col, res.Err)
	}
	if msg := res.Err.Error(); strings.Contains(msg, "_.go") || strings.HasPrefix(msg, "6:") {
		t.Errorf("message %q repeats the file or position", msg)
	}
}

// TestRunAndFormatAgreeOnSyntaxErrors: the run and the fmt button parse
// the same source, so they must mark the same line with the same words.
func TestRunAndFormatAgreeOnSyntaxErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, src := range []string{
		syntaxErrSrc,
		"package main\n\nfunc main() {\n\tx := \n}\n", // expected operand, found '}'
	} {
		r, f := Run(ctx, src), Format(src)
		if r.Err == nil || f.Err == nil {
			t.Fatalf("an error was not reported: run %v, fmt %v", r.Err, f.Err)
		}
		if r.Line != f.Line || r.Col != f.Col || r.Err.Error() != f.Err.Error() {
			t.Errorf("run %d:%d %q, fmt %d:%d %q", r.Line, r.Col, r.Err, f.Line, f.Col, f.Err)
		}
	}
}

// TestRunTypeErrorMessageHasNoPosition: yaegi's own errors carry
// "line:col: " in their text; it moves to Line/Col.
func TestRunTypeErrorMessageHasNoPosition(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res := Run(ctx, "package main\n\nfunc main() {\n\tvar s string = 1\n\t_ = s\n}\n")
	if res.Err == nil {
		t.Fatal("Run accepted a type error")
	}
	if res.Line != 4 || res.Col != 17 {
		t.Errorf("position = %d:%d, want 4:17 (err %q)", res.Line, res.Col, res.Err)
	}
	if msg := res.Err.Error(); strings.HasPrefix(msg, "4:") {
		t.Errorf("message %q repeats the position", msg)
	}
}

func TestSplitErrPosition(t *testing.T) {
	user := interp.DefaultSourceName
	list := func(file string, line, col int, msgs ...string) error {
		var l scanner.ErrorList
		for i, m := range msgs {
			l.Add(token.Position{Filename: file, Line: line + i, Column: col}, m)
		}
		return l
	}
	lib := "src/github.com/rohanthewiz/element/element.go"
	for _, tc := range []struct {
		name      string
		err       error
		line, col int
		msg       string
	}{
		{"syntax list, one error", list(user, 6, 18, "missing ','"), 6, 18, "missing ','"},
		{"syntax list, more errors", list(user, 6, 18, "missing ','", "expected '}'"), 6, 18, "missing ',' (and 1 more)"},
		{"syntax list in a library file", list(lib, 12, 3, "missing ','"), 0, 0, lib + ":12:3: missing ','"},
		{"type error text", errors.New("4:17: cannot convert 1 to string"), 4, 17, "cannot convert 1 to string"},
		{"text with the user's file", errors.New("_.go:4:17: cannot convert"), 4, 17, "cannot convert"},
		{"text in a library file", errors.New(lib + ":12:3: undefined: x"), 0, 0, lib + ":12:3: undefined: x"},
		{"another file name is not stripped", errors.New("other.go:4:17: x"), 0, 0, "other.go:4:17: x"},
		{"no position", errors.New("assignment to entry in nil map"), 0, 0, "assignment to entry in nil map"},
		{"message with a colon only", errors.New("import \"iter\" error: unable to find source"), 0, 0, "import \"iter\" error: unable to find source"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, line, col := splitErrPosition(tc.err, user)
			if line != tc.line || col != tc.col || got.Error() != tc.msg {
				t.Errorf("got %d:%d %q, want %d:%d %q", line, col, got, tc.line, tc.col, tc.msg)
			}
			// Unchanged means the same type too (an ErrorList stays one).
			// Not got != tc.err: an ErrorList is a slice, and comparing
			// two of them through an interface panics.
			if line == 0 && fmt.Sprintf("%T", got) != fmt.Sprintf("%T", tc.err) {
				t.Errorf("got a %T, want the %T back unchanged", got, tc.err)
			}
		})
	}
}
