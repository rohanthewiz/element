package runner

import (
	"strings"
	"testing"
)

func TestFormatReindentsAndSortsImports(t *testing.T) {
	in := "package main\nimport (\n\"strings\"\n\"fmt\"\n)\nfunc main(){\nfmt.Println(strings.ToUpper(\"x\"))\n}\n"
	want := "package main\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n\nfunc main() {\n\tfmt.Println(strings.ToUpper(\"x\"))\n}\n"
	res := Format(in)
	if res.Err != nil {
		t.Fatalf("Format: %v", res.Err)
	}
	if res.Src != want {
		t.Fatalf("Format:\n got %q\nwant %q", res.Src, want)
	}
	// Already formatted source is a fixed point: the editor relies on this
	// to leave a clean buffer (and its undo history) untouched.
	if again := Format(res.Src); again.Err != nil || again.Src != res.Src {
		t.Fatalf("Format is not idempotent: %q, %v", again.Src, again.Err)
	}
}

func TestFormatSyntaxErrorPosition(t *testing.T) {
	// Line 4 is missing its closing paren.
	in := "package main\n\nfunc main() {\n\tprintln(\"x\"\n}\n"
	res := Format(in)
	if res.Err == nil {
		t.Fatal("Format accepted a syntax error")
	}
	if res.Src != "" {
		t.Errorf("Src = %q on error, want empty", res.Src)
	}
	if res.Line != 4 || res.Col < 1 {
		t.Errorf("position = %d:%d, want line 4", res.Line, res.Col)
	}
}

func TestFormatErrorMessageHasNoPosition(t *testing.T) {
	res := Format("package main\n\nfunc main() {\n\tprintln(\"x\"\n}\n")
	if res.Err == nil {
		t.Fatal("Format accepted a syntax error")
	}
	// The page prints "line L:C — <message>"; a message that repeated the
	// position would read "line 4:13 — 4:13: ...".
	if msg := res.Err.Error(); strings.HasPrefix(msg, "4:") {
		t.Errorf("message %q repeats the position", msg)
	}
}
