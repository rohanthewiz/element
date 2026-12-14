# relia-perf Phase 3 (`PrettyHTML` hardening and performance)

**Session:** `dedfbdfc-5b1e-4f51-8103-55f820a24fd9`
**Date:** 2026-12-14
**Repo:** `~/projs/go/element` (branch `master`)
**Plan:** `ai_docs/plans/neon/relia-perf.md` (Phase 3 note added: results and departures)
**Previous:** `2026-1214-1403-next-list-seed` (last code session: `2026-1214-1215-relia-perf-phase2`)

## What happened

Implemented Phase 3 of the plan (N-015): `PrettyHTML` rewritten so that it never
panics or hangs, recognises tags the way the HTML tokenizer does, and copies
raw and preformatted content unchanged. It now makes 1 allocation instead
of 13, and runs 2.9× faster. Along the way, the old function turned out
to hang on any input that ends in `<`, and yaegi turned out to mis-evaluate one
switch form, now guarded by a test. Committed with this doc.

## What changed

- **`pretty_html.go` (new):** `PrettyHTML` and its helpers, moved out of `helpers.go`.
  - **Layout** (unchanged for existing output): block tags get their own line
    unless they follow text, inline tags stay on the line, and whitespace-only text
    is dropped.
  - **Robustness:** depth is clamped at 0. A void end tag (`</br>`) changes no
    depth. Anything unterminated (a tag, quote, comment or raw element) is written
    out verbatim.
  - **`isTagStart`:** `<` starts markup only before a letter, `/` + letter,
    `!` or `?`. Any other `<` is text.
  - **`scanTag`:** follows the tokenizer's attribute states. Quotes open a value
    only right after `=`. `/>` is self-closing only outside an unquoted value
    (`<a href=/x/>` is not). Returns the name, the end and `selfClosing` in one
    scan.
  - **`markupDeclEnd`:** comments end at `-->`, searched from the first dash, so
    the abrupt `<!-->` and `<!--->` end where browsers end them. Other `<!…>`
    and `<?…>` end at `>`. Both are laid out like void elements: indented, on
    their own line.
  - **Verbatim elements** (`isVerbatimElement`): `script`, `style`, `textarea`,
    `title`, `pre`. Their content is copied up to the ASCII case-insensitive end
    tag (`indexEndTag`, which needs whitespace, `/` or `>` after the name, so
    `</scripts>` does not match). The closing tag stays on the content's line,
    even when the element is empty.
  - **Speed:** `writeIndent` slices a 32-space constant (and loops past 16
    levels). Names are lowercased once per tag (`lowerName`). `isInlineElement`
    is a switch, replacing the `inlineElements` map. Whitespace means HTML
    whitespace only (`isHTMLSpaceOnly`), so U+00A0 is kept.
  - **Pre-size:** `len + 1 + 8 × strings.Count(html, "<")`.
- **`helpers.go`:** old `PrettyHTML` and the `inlineElements` map removed (the
  map's only user was `PrettyHTML`).
- **Tests**
  - `pretty_html_test.go`:
    - `TestPrettyHTML`: 41 cases, among them the plan's list, the tokenizer
      edge cases and the trailing-`<` hang.
    - `TestPrettyHTMLDeepNesting` (40 levels), `TestWriteIndent`, `TestScanTag`,
      `TestIndexEndTag`.
    - `TestPrettyHTMLTruncations`: every prefix of a torture document.
    - `FuzzPrettyHTML`: the output may differ from the input only in HTML
      whitespace.
    - `TestPrettyHTMLAllocs`: exactly 1; skipped under `-race`.
    - `BenchmarkPrettyHTML`.
  - `yaegi_compat_test.go`: `TestStagedSourcesAvoidYaegiPitfalls` parses every
    staged source (root and `components`, non-test) and rejects a tagless switch
    with a multi-expression case.
- **Docs**
  - `ai_docs/ARCHITECTURE.md`: `pretty_html.go` in the module map, plus a
    "Pretty output" paragraph.
  - `relia-perf.md`: Phase 3 "Done" note.
  - `playground/tutorial.js`: the Pretty lesson's tip now says
    `pre`/`textarea`/`script`/`style` content is kept, and that whitespace
    between other elements can still matter.
- **Next list:** N-015 closed, N-018 and N-020 updated, N-027 and N-028 raised.

## Decisions (and where they depart from the plan)

- **New file rather than `helpers.go`:** about 200 lines of tokenizer, paired
  with `pretty_html_test.go`. All root `.go` files are staged for the
  playground, so it needed no build change.
- **Pre-size from the tag count, not `len + len/4`.** What `PrettyHTML` adds is a
  newline plus indent in front of tags, so the growth is per tag (about the
  average depth), not per byte:

  | Output | ratio | extra bytes per `<` |
  |---|---:|---:|
  | plain text (debug report) | 1.00 | 0 |
  | lesson/snippet pages, max (`07_table`, lesson `table`) | 1.34–1.44 | 3.4–3.6 |
  | `BenchmarkPrettyHTML` page (6 deep) | 1.57 | ~6.9 |

  At 1.25× the table pages and the bench page would regrow. 8 per `<` covers
  average depths up to about 7, and plain text is sized exactly.
- **Tokenizer-accurate rather than "skip quotes":** a quote counts only after `=`,
  and an unquoted value may contain `/` and quotes, as in browsers. This is what
  makes the fuzz invariant hold on arbitrary input.
- **`<title>` added to the verbatim set** (it is escapable raw text, like
  `textarea`).
- **Comments laid out like void elements** (indented, own line) instead of the
  old "write it, then a newline", which left a blank line before the next
  closing tag.
- **Verbatim elements mark their content as text even when empty,** so no newline
  or indent is ever written inside `<pre>`/`<textarea>`. `<script src=x></script>`
  and `<pre></pre>` now stay on one line.
- **Layout rules otherwise unchanged:** the dropped space between inline elements
  and the newline after an inline close are pre-existing, and are now N-027,
  not part of this phase.
- **The guard is a test, not an `elementCompat` rule.** The runner's byte scan
  can only refuse what yaegi cannot load. An AST test catches what loads but
  computes wrong, at `go test` time instead of in the browser.

## Verified (with how)

- **Benchmarks** (`-count=6`, means, M3): `BenchmarkPrettyHTML` 25,296 → 8,771 ns/op,
  24,816 → 6,528 B/op, 13 → 1 allocs/op. Every other benchmark (root and
  `components`, `-count=3`) has the same allocs/op as Phase 2. Raw output is in
  the session scratchpad (`p3-before.txt`, `p3-after.txt`), not committed.
- **Tests:** `go vet ./...` is clean. `go test ./...` and `go test -race ./...`
  pass (with `-count=1`), as does `TestMultiCheckbox_Browser`.
  `-fuzz=FuzzPrettyHTML -fuzztime=60s` ran 9M executions clean. The escape check
  prints nothing, and all examples build.
- **Tests have teeth.** The new tests were run against the old `PrettyHTML` in a
  scratch copy of the package (with its `strings.Repeat` panic clamped, so every
  case reports):
  - 28 of the 39 table cases fail there (the trailing-`<` cases hang it, so they
    were left out of that run), and so does the alloc pin (13 vs 1).
  - Five cases first passed on the old code by luck (style, title, `</scripts>`,
    `a < b`, `</>`). Each was reworked with a later sibling or a block-level
    tag, so a depth error now shows.
  - The 11 cases still passing are deliberate regression guards (uppercase, plain
    text, unterminated tag, and so on). "Extra closing tag" panics in the real old
    code.
  - The guard test, run on a scratch copy with the bad switch restored, fails and
    names `pretty_html.go`.
- **Old vs new on real output:** a scratch module held the old function verbatim.
  On all 35 playground outputs (8 snippets, 14 lesson starters, 13 solutions,
  run through the native runner), old and new `PrettyHTML` agree byte for byte.
  Every lesson solution passes its check.
- **yaegi parity:** one program runs `PrettyHTML` over the 41 table inputs and
  every prefix of the torture document (407 outputs). Under the runner (yaegi)
  it is byte-identical to `go run`. It was not the first time: see Incidents.
- **`ele.wasm`** rebuilt (13.34 MB, gitignored) and loaded in Node 22 through
  `wasm_exec.js`. All 36 programs (8 embedded examples, 27 lesson starters and
  solutions, the parity program) give the same `html` and `pretty` as the
  native runner, and every solution passes its check. Random debug ids
  (`br-3WGJoT8t`) differ between any two runs, natively too, so the comparison
  masks them.

## Incidents

- **The old `PrettyHTML` hung on a trailing `<`.** The first teeth run against the
  old code timed out. With `<` as the last byte, neither tag branch matched
  (`i+1 < len(html)` false), and the text loop stopped at once on `<`, so `i`
  never advanced. Confirmed with `"<"`, `"a <"` and `"<div><"`. The background
  run was stopped by its task id. Two cases now pin it.
- **yaegi took comments for text.** The first parity run differed on every
  comment and `<?xml?>`. The cause was `isTagStart`'s
  `switch c := s[i+1]; { case isASCIIAlpha(c), c == '!', c == '?': … }`, because
  yaegi tests only the first expression of a multi-expression case in a tagless
  switch. A minimal repro confirmed it (tagged switches are fine). The function
  was rewritten with `||`, and the guard test was added. An AST scan found no
  other use in the staged sources.
- **One `TestScanTag` expectation was off by one** (`<p\tid=a\n>` ends at 8): a
  wrong test, not wrong code.
- **The first teeth run showed lucky passes:** see Verified.

## Files

- Library: `pretty_html.go` (new), `helpers.go`
- Tests: `pretty_html_test.go` (new), `yaegi_compat_test.go` (new)
- Docs and playground: `ai_docs/ARCHITECTURE.md`, `ai_docs/plans/neon/relia-perf.md`,
  `ai_docs/todo/next-list.md`, `playground/tutorial.js`

## Next

Closed: N-015. Declined: None. Raised: N-027, N-028.
Deferred: None. Promoted: None. Moved: None.
Updated: N-018, N-020. Full list: `ai_docs/todo/next-list.md`.
