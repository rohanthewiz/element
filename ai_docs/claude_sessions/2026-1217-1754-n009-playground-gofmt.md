# N-009: playground gofmt (fmt button, Cmd/Ctrl+S)

**Session:** `bd09fbce-1dae-4ea7-89d8-55f73b0fd81f`
**Date:** 2026-12-17
**Repo:** `~/projs/go/element` (branch `master`)
**Previous:** `2026-1217-1733-n008-n031-forms-lesson-ci-checks`

## What happened

1. **The size question first.** The item assumed `go/format` would cost a
   lot of wasm. `GOOS=js GOARCH=wasm go list -deps` showed yaegi already links
   `go/token`, `go/scanner`, `go/ast`, `go/parser`, `go/doc` and `go/build`.
   That leaves `go/printer` and `go/format` as the only new code. Measured with
   real usage: 13,360,523 → 13,745,998 bytes raw (+385 KB), 3.11 → 3.21 MB
   gzipped (+93 KB), about 3%. A `var _ = format.Source` probe showed 0
   bytes because the linker dropped it; only a real call measures the cost.

2. **Go side** (`0b41f3d`):
   - `playground/wasm/runner/format.go`: `runner.Format(src) FormatResult`
     `{Src, Err, Line, Col}`. On a parse failure it takes the position from the first
     `scanner.ErrorList` entry. The message drops the `line:col:` prefix, so
     the page does not print "line 4:13 — 4:13: …". The count of further
     errors is kept as " (and N more)".
   - `runner/format_test.go`: reformat and import sort, idempotence, the
     syntax error position, and a message without a position. This is the
     first test file in the wasm module.
   - `main_js.go`: `eleGo.fmt(src)` → `{src} | {error, line, col}`.
   - `main_native.go`: `-fmt` prints the same JSON (exit 2 on error).

3. **Page side:**
   - `worker.js` takes an `op` field (`'fmt'` → `eleGo.fmt`). `runner.js`
     moves its request/watchdog logic into `request(msg, timeoutMsg)`, and
     adds `eleRun.fmt`. It shares the worker and FIFO with `run`: a second
     wasm instance would double the memory for a job that takes a few ms.
   - `highlight.js`: `eleHi.replaceText(ta, text)` applies a format as one
     undoable edit. It selects only the span between the common prefix and
     suffix and types over it with `execCommand('insertText')`; assigning to
     `ta.value` would wipe the undo stack, so that is only the fallback. The
     caret is carried over as "after the Nth non-whitespace character". It
     returns false and does nothing when the text is unchanged.
   - `index.html`: a **fmt** header button (`playctl`, so playground only),
     and a document-level Cmd/Ctrl+S that formats the visible editor (the
     tutorial bench when that tab is showing) and suppresses Save Page.
     The format is followed by an immediate `run()`, which is what "save"
     means in this page: the draft write.
   - `tutorial.js`: `format()` with the same rules, a **fmt** footer button
     (`#tut-fmt`), and `format` exported for the page's shortcut.
   - Both drop a result if the text changed while the worker was busy (the
     tutorial also drops it after a lesson switch). On a syntax error both
     show `gofmt: line L:C — msg` in the error box and mark the line.

4. **Checks:**
   - `check.js` has a new **gofmt** phase: every shipped program (8 snippets,
     29 lesson starters/solutions, 4 extras) must come back from `-fmt`
     unchanged. All already did, so pressing fmt on a starter never changes
     it.
   - The wasm phase now compares `eleGo.fmt` with native `-fmt` on each
     program and on a de-indented copy of it (so real reformatting is
     covered, not only fixed points). Outside the harness, de-indented
     copies of 10 of the 12 snippets and extras formatted back to the
     original byte for byte. The other two contain multi-line raw strings,
     which de-indenting changes.
   - A local test slip, not a code bug: BSD `sed` reads `[ \t]` as space or
     the letter `t`, which turned `type` into `ype`. The harness uses a JS
     regex, which is not affected.
   - `node playground/check/check.js`: all checks passed. `go test ./...` at
     the root is green.
   - Headless Chrome (playwright-core, scripted UI test in the scratchpad):
     17 checks pass. They cover Cmd+S formatting, the caret staying before
     `NewBuilder`, overlay sync, a run after the format, the draft saved
     formatted, one Cmd+Z restoring the pre-format text, fmt on clean text
     doing nothing, a syntax error leaving the text alone with the line 4
     band, Save Page prevented with focus outside the editor, the tutorial
     bench via Cmd+S from the prose pane and via the button, the tutorial
     draft saved, and no page errors.

5. **Found along the way (N-033):** a run's syntax error comes from yaegi as
   `_.go:4:13: …`. `runner.errPosition` parses only a leading `line:col:`,
   so syntax errors from a run carry no `line` and get no editor band.
   Only type and runtime errors are marked. `fmt` marks syntax errors, so the
   two now disagree.

6. README: `runner/format.go` and `eleGo.fmt` under Pieces, `-fmt`, a new
   **Keys** section (Cmd/Ctrl+Enter, Cmd/Ctrl+S, Tab), and the gofmt phase
   and wasm fmt comparison under Checks.

## Next

Closed: N-009. Declined: None. Raised: N-033. Deferred: None.
Promoted: None. Moved: None. Updated: None.
Full list: `ai_docs/todo/next-list.md`.
