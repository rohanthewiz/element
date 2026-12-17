package runner

import (
	"errors"
	"fmt"
	"go/format"
	"go/scanner"
)

// FormatResult is the outcome of gofmt-formatting one user program.
type FormatResult struct {
	Src string // the formatted source; empty when Err is set
	Err error  // nil on success; a syntax error when the source does not parse
	// Position of Err within the source (1-based; 0 if unknown).
	Line, Col int
}

// Format gofmt-formats src, exactly as `gofmt` would (go/format also sorts
// each import block, like gofmt and unlike plain go/printer).
//
// Why go/format and not a JS formatter or a round-trip to a server: the
// playground is toolchain-free and offline, and yaegi already links
// go/scanner, go/parser and go/ast for its own front end, so the only new
// code in ele.wasm is go/printer, go/format and the tabwriter they use:
// measured (2026-12) at +385 KB raw / +93 KB gzipped on a 13.4 MB /
// 3.1 MB binary, about 3% of the download.
//
// Format never interprets anything, so unlike Run it needs no interpreter,
// no virtual GOPATH and no timeout: printing is linear in the source size.
// It accepts what go/format accepts — a full file, or a fragment of
// declarations or statements — though the playground only sends full files.
func Format(src string) FormatResult {
	out, err := format.Source([]byte(src))
	if err != nil {
		res := FormatResult{Err: err}
		// Parse failures come back as a scanner.ErrorList sorted by
		// position; the first entry is the one worth pointing at (the
		// rest are usually fallout from it). The filename is empty, so
		// Pos.Line/Column are positions in src itself.
		//
		// The message drops the "line:col: " prefix ErrorList.Error()
		// would carry: the page prints the position from Line/Col itself,
		// and keeping both read "line 4:13 — 4:13: missing ','".
		var list scanner.ErrorList
		if errors.As(err, &list) && len(list) > 0 {
			res.Line, res.Col = list[0].Pos.Line, list[0].Pos.Column
			msg := list[0].Msg
			if n := len(list) - 1; n > 0 {
				msg += fmt.Sprintf(" (and %d more)", n)
			}
			res.Err = errors.New(msg)
		} else {
			res.Line, res.Col = errPosition(err.Error())
		}
		return res
	}
	return FormatResult{Src: string(out)}
}
