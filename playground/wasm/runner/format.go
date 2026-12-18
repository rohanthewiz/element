package runner

import (
	"go/format"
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
		// Parse failures come back as a scanner.ErrorList sorted by
		// position. go/format parses src with an empty filename, so
		// Pos.Line/Column are positions in src itself, and "" is the
		// user's file for splitErrPosition, which Run shares: a syntax
		// error reads the same from the run and from the fmt button.
		//
		// The message drops the "line:col: " prefix ErrorList.Error()
		// would carry: the page prints the position from Line/Col itself,
		// and keeping both read "line 4:13 — 4:13: missing ','".
		res := FormatResult{}
		res.Err, res.Line, res.Col = splitErrPosition(err, "")
		return res
	}
	return FormatResult{Src: string(out)}
}
