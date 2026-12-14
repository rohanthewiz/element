# relia-perf Phase 0 (playground) and Phase 1 (core element layout, zero-alloc)

**Session:** `53b6c37c-1b11-4c2b-8208-45d05dc53848`
**Date:** 2026-12-14
**Repo:** `~/projs/go/element` (branch `master`)
**Plan:** `ai_docs/plans/neon/relia-perf.md` (reviewed in `2026-1214-1024-relia-perf-plan-review`)

## What happened

1. **Phase 0: unbreak the playground.** Committed and pushed as `e0650d6`.
   - Reproduced first: after `./playground/build.sh stage`, `go run . snippets/01_hello/main.go`
     failed with `import "html" error: unable to find source related to: "html"`.
   - Added `html` and `io` to `playground/wasm/symbols/gen.sh` and regenerated. Only
     `html.go` and `io.go` were new; the other 18 extracts came out byte-identical. The wasm
     module's `go 1.26` makes the toolchain switch automatically (local Go is 1.25.4), so the
     `//go:build go1.26` tags stayed the same.
   - `playground/README.md`: lists `html`/`io`, explains that a stdlib package missing from
     `gen.sh` only fails at run time (never in `go build`/`go test`), and gives the snippet
     loop. It also had the wrong deploy branch (`main`); `pages.yml` deploys on `master`.
2. **Phase 1: core element layout, zero-alloc fast path, single-tag switch.** Committed
   with this doc.

## Phase 1: what changed

- **`Element`** went from 144 B to 80 B: `sb, name, attrPairs, class, dbg *debugInfo, hasClass`.
  `arrayAttrs` is gone; the `"t"` pseudo-element writes its "attrs" verbatim inside
  `newElement`.
- **`newElement` / `newElementWithClass`** replace `New` as the real constructors. Every
  builder method, the `b.Ele` closure and `New` call one of them directly.
  - `*Class` fast path: `class` is kept in its own field, so no `append([]string{"class", class}, ...)`.
    The fallback (a `"class"` key or duplicate keys in attrs, or debug mode) builds the
    combined list as before.
- **`normalizeAttrPairs(dbg, items)`** returns `items` itself when it is valid (even count, no
  duplicate keys, not debug). Its odd-count message is built from a copy
  (`append([]string(nil), items...)`).
- **`isSingleTag`** is now a string switch (inlineable), replacing the `singleTags` map; `PrettyHTML` uses it too.
- **`T` / `TE` / `F`** write straight to the buffer, then call `finishText`. On a void tag that
  means no closing tag, and a debug concern only if there was content.
  - `TE` uses `writeEscapedHTML`, a byte-identical twin of `html.EscapeString` that doesn't
    allocate, so `element.go` no longer imports `html`.
  - `F` uses `el.sb.Write(fmt.Appendf(el.sb.AvailableBuffer(), ...))`.
- **Debug:** a `*debugInfo` holds name, id, function, location and issues. `concerns.cmap`
  is `map[string]debugInfo` (values). `UpsertConcern` became `openTag` / `closeTag` / `addIssue`.
  - `debugCallerFrame = 4`. The `Fieldset`/`FieldsetClass` aliases call the constructors directly.
  - `Builder.debugOn()` is the one switch the builder methods consult. Phase 2 adds `noDebug` there.
  - `checkDebugChildren` escapes raw (non-Element) children for the HTML report.
- **Nil safety:** `String()`/`S()` return `""` on a zero Element; `close()` and `writeOpeningTag()` skip a nil buffer.
- `Html()` writes the doctype with `b.s.WriteString`. `genRandomId` uses `RawURLEncoding`.

## Decisions (and where they depart from the plan)

All three departures were found by checking `go build -gcflags=-m`. A scratch module
confirmed that Go's escape analysis is **neither field- nor flow-sensitive**:

| Variant | Effect on the caller's variadic attrs |
|---|---|
| Store `e.dbg` (the pointer) in a global map, as the plan's `map[string]*debugInfo` does | `leaking param: e`, and the attrs go to the heap |
| Store a copy of `*e.dbg` | `leaking param content: e`; the attrs stay on the stack |
| `fmt.Fprintf(e.sb, …)`, as the plan's `Element.F` does | `leaking param: e` (interface call) |
| `e.sb.Write(fmt.Appendf(e.sb.AvailableBuffer(), …))` | `e does not escape` |

- **The concerns map stores immutable `debugInfo` values**, and every `addIssue` stores a
  fresh copy with the whole issue list.
  - No deep-copying snapshot is needed, and no issue is duplicated.
  - This fixes the lost-issue bug: an odd attribute count found at creation was overwritten
    when `R` later recorded an unwrapped child.
- **Phase 2's `element_debug.go` items 1–3 were pulled into Phase 1.** Once `Element` holds
  the shared pointer, the map has to change in the same step, or Phase 1 would add a race.
  Phase 2's DebugShow item 4 (silent builder, sorting, Markdown tab, location escaping)
  remains.
- **`newDebugInfo(name)` gets the local `name`, never `e.name`.** Passing a field of `e`
  leaked `attrs`, even though the call comes before the assignment.
- **Debug locations:** direct `New(...)` callers now get their own location (before, they got
  their caller's caller). `Fieldset`/`FieldsetClass` no longer report a library line.
- **Behaviour note:** `attrPairs` now aliases the caller's slice, so `HasAttribute` sees later
  writes to a slice passed as `attrs...`. Rendering is unaffected.
- **`BuilderLargePagePooled` stays at 5 allocs, against a target of 1.** Four come from the
  benchmark passing `b.Meta(...)` to `R` unterminated (an 80 B Element boxed into `any`). I
  left the benchmark unchanged.

## Verified (with how)

- **Benchmarks** (`go test -run='^$' -bench=. -benchmem -count=6 .`, means, M3; before → after):
  - `DivRenderPooled`: 7 → 1 allocs, 343 → 152 ns
  - `Component`: 13 → 1, 663 → 282
  - `BuilderLargePagePooled`: 62 → 5, 4702 → 1594
  - `BuilderAllocation`: 13 → 6, 573 → 256
  - `AttrValueNoQuote`: 7 → 5, 198 → 130
  - `BuilderPooled`: 8 → 1
  - The remaining allocs in `BuilderAllocation` and `AttrValueNoQuote` are inside `NewBuilder` (Phase 2).
  - Raw output was kept in the session scratchpad (`bench-before.txt` / `bench-after.txt`), not committed.
- **Escape check (Verification step 2):** prints nothing.
- **Tests:** `go test -race ./...` passes (including the headless-Chrome test). `go vet ./...` is clean.
  `-fuzz=FuzzEscapeHTML -fuzztime=20s` passes.
- **New tests:**
  - `element_core_test.go`: nil safety; `*Class` ≡ plain with class prepended (output and
    `HasAttribute`, 9 cases); void-tag text and its debug concerns; the `"t"` pseudo-element;
    `isSingleTag`; `TestRenderDoesNotAllocate` (0 allocs).
  - `element_debug_test.go`: `TestDebugLocation` (7 entry points); every issue kept once;
    `*Class` odd-count message; unwrapped child escaped; unterminated child described; a
    concurrent issues + snapshot test under `-race`.
  - `escaping_test.go`: a table test, plus `FuzzEscapeHTML` against `html.EscapeString`.
- **Examples:** all build (Verification step 4).
- **Playground (step 5), after both phases:**
  - All 8 snippets pass through the native runner.
  - All 14 tutorial lessons pass: every starter runs, every solution passes its `check`.
  - A program using `TE` / `html.EscapeString` / `io.Copy` / `MultiCheckbox` is byte-identical
    to native Go (21,020 B).
  - The rebuilt `ele.wasm` (12.98 → 13.29 MB), loaded in Node via `wasm_exec.js`, runs every
    embedded example.
  - The lesson and wasm harnesses (`lessons.js`, `wasmcheck.js`) were scratch scripts and are
    not in the repo.

## Incidents

- **A Phase 0 test command misfired.** A bad `cd` ran `cp go.sum` + `go mod tidy` in
  `playground/wasm` and left a runner waiting on stdin.
  - Stopped only that process, reverted `go.mod`, and deleted the stray output files.
    `go.sum` came back identical.
  - The tidy change itself was correct: `runner/runner.go` imports serr directly, so its
    `// indirect` marker is stale. Raised below.
- **`benchstat` via `go run …@latest` was denied by the auto-mode check.** I averaged the runs with awk instead.

## Files

- Phase 0 (`e0650d6`): `playground/wasm/symbols/{gen.sh,html.go,io.go}`, `playground/README.md`, plan note
- Phase 1:
  - Library: `element.go`, `element_debug.go`, `helpers.go`, `builder.go`,
    `builder_elements.go`, `builder_elements_with_class.go`
  - Tests: `element_core_test.go`, `element_debug_test.go`, `escaping_test.go`
  - Docs: `ai_docs/ARCHITECTURE.md` (Element struct, zero-alloc invariant, debug state),
    `ai_docs/plans/neon/relia-perf.md` (Phase 1 results and departures; Phase 2 adjusted)

## Next

- **Implement `relia-perf.md` Phase 2:**
  - builder: embedded buffer, `noDebug` + `newSilentBuilder` wired into `Builder.debugOn()`,
    `Len`/`Grow`/`WriteTo`
  - `Builder.F` via `Appendf`; `Builder.TE` via `writeEscapedHTML`
  - pool cap of 1 MiB; nil-component guards
  - `Cached` retry after a panic
  - DebugShow item 4: silent builder, sorted keys, Markdown tab, location escaping

  Items 1–3 of the plan's `element_debug.go` part are already done.
- **Implement Phase 3:** `PrettyHTML` hardening.
- **Implement Phase 4:** components (Pagination, Modal, RadioGroup, ProgressBar, Table, MultiCheckbox, Alert).
- **Pagination `BaseURL` output change:** update the field comment and write the release note when Phase 4 lands.
- **`playground/wasm/go.mod`:** drop `// indirect` from `github.com/rohanthewiz/serr`
  (`runner/runner.go` imports it directly; `go mod tidy` makes this change).
- **Put the playground checks in the repo:** a script that stages, runs every snippet, runs
  every tutorial lesson's starter and solution (via `tutorial.js`'s `LESSONS`), and loads the
  built `ele.wasm` in Node. Today Verification step 5 runs only the snippets, and the lesson
  and wasm checks exist only as scratch scripts.
- **`BuilderLargePagePooled`:** decide whether its `b.Meta(...)` children should get `.R()`.
  That would measure the recommended usage (1 alloc) rather than unterminated void tags (5).
- **`examples/form_example/contact_form.go`:** not gofmt-clean (pre-existing).
- **`TE` does not help attributes** (carried from 2026-0817). There is no escaped-attribute
  affordance; callers use `html.EscapeString`. Revisit only if the quote-only escaping proves
  insufficient.
- *Non-goal:* encoding `&` in attribute values (carried from 2026-0817). Deliberate, and
  documented in `writeAttrValue`, so as not to double-encode callers' entities.

**Validate**

- **After each remaining phase:** run the `-race` suite, the escape-analysis grep (expect no
  output), `TestRenderDoesNotAllocate`, before/after benchmarks against the Phase 1 numbers
  above, and the playground snippet and lesson run.
- **Live playground:** confirm the GitHub Pages workflow ran for `e0650d6` and the deployed
  playground runs the snippets again. It failed on every snippet before the fix.
