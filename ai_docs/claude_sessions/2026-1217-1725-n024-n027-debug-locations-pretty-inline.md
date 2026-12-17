# /work-next-list run, part 3: N-024 (debug locations under yaegi), N-027 (PrettyHTML inline whitespace)

**Session:** `1ac939a5-6512-49f2-92f6-12d9573c988c`
**Date:** 2026-12-17
**Repo:** `~/projs/go/element` (branch `master`)
**Previous:** `2026-1217-1718-n023-n025-n032-n029-live-check-lint-modal`

## What happened

1. **N-024** (`edf67d2`): **the creation location is left out under the
   interpreter.** Interpreted code has no runtime frames of its own, so the
   frame `runtime.Caller` sees is always yaegi's (`interp.runCfg`). Finding
   the user's line would need yaegi internals that it doesn't expose.
   - The runner's `elementCompat` already rewrites `element_debug.go`. It now
     also replaces `newDebugInfo`'s `serr.FunctionName/FunctionLoc` calls
     with `""`. It keeps the import used by appending `var _ =
     serr.FunctionName`, and it fails loudly if the pattern disappears.
   - The library got `debugInfo.hasWhere()`. `details()`, `detailsHtml()`
     and the Markdown row print the id alone when both fields are empty,
     with no copy icon. This also covers a `runtime.Caller` failure, and it
     keeps interpreter knowledge out of the core package.
   - `check.js` now strips compiled-side locations, covering the Markdown
     row, the `details()` text in the HTML report's Markdown copy, and the
     HTML cell up to `</svg>)`. A new `testdata/extras/debug.go` prints
     `DebugShow()`'s HTML. The `debug` lesson's prose now says the
     playground shows the id alone.
   - The dedup key includes the location. That key was already identical
     for every element under yaegi, so dedup behaviour there is unchanged
     (by name and issue).
2. **N-027** (`d0d53f5`): two `PrettyHTML` layout rules, each tracked with
   one or two flags:
   - `midInline`: whitespace-only text is kept as `" "` when the line ends
     in inline content and the next tag is inline. A new `tagNameAt` does a
     name-only look-ahead, ending names where `scanTag` does, so `b-x` isn't
     read as `b`.
   - `openRun`/`runDepth`: a block closing tag stays on its line when its
     element opened on that line and no newline has been written since.
   - Two existing expectations changed: `<div></div>` and `<g></g>` now stay
     on one line. Thirteen cases were added.
   - benchstat over 8 runs each showed no significant time change
     (10.02 → 10.14 µs, p=0.185), still 1 alloc.
   - Across the playground snippets, only `components` changed
     (`<li>…</span></li>` on one line).

Checks: `go test -race ./...`, gofmt, and a full `node
playground/check/check.js` including wasm, all passing.

## Next

Closed: N-024, N-027. Declined: None. Raised: None.
Deferred: None. Promoted: None. Moved: None.
Updated: None. Full list: `ai_docs/todo/next-list.md`.
