package element

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// TestStagedSourcesAvoidYaegiPitfalls rejects Go constructs that the
// playground's interpreter (yaegi) runs differently from the compiler, in
// every file playground/build.sh stages: the non-test .go files of this
// package and of components.
//
// The runner's elementCompat already refuses what yaegi cannot load at all
// (//go:embed, clear, min, max). This catches what loads fine but computes
// the wrong answer, which otherwise shows up only as wrong output in the
// browser:
//
//   - A tagless switch with a multi-expression case,
//     "switch { case a, b: }": yaegi tests only a. (A tagged switch,
//     "switch x { case 1, 2: }", is fine.) Found in relia-perf Phase 3,
//     where it made PrettyHTML print comments as text in the playground.
//     Reported upstream as traefik/yaegi#1789 (present in v0.16.3; yaegi
//     v2 is correct). This check can go once the playground pins a yaegi
//     with the fix.
func TestStagedSourcesAvoidYaegiPitfalls(t *testing.T) {
	var files []string
	for _, dir := range []string{".", "components"} {
		matches, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range matches {
			if !strings.HasSuffix(m, "_test.go") {
				files = append(files, m)
			}
		}
	}
	if len(files) == 0 {
		t.Fatal("no sources found")
	}

	fset := token.NewFileSet()
	for _, path := range files {
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok || sw.Tag != nil {
				return true
			}
			for _, st := range sw.Body.List {
				if cc := st.(*ast.CaseClause); len(cc.List) > 1 {
					t.Errorf("%s: tagless switch with a multi-expression case; yaegi tests only the first (use ||)",
						fset.Position(cc.Pos()))
				}
			}
			return true
		})
	}
}
