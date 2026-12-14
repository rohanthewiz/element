# relia-perf Phase 2 (builder, pool, Cached, DebugShow)

**Session:** `e6281f46-458f-4c6c-be0f-0d369afa78bc`
**Date:** 2026-12-14
**Repo:** `~/projs/go/element` (branch `master`)
**Plan:** `ai_docs/plans/neon/relia-perf.md` (Phase 2 note added: results and departures)
**Previous:** `2026-1214-1153-relia-perf-phase0-phase1`

## What happened

Implemented Phase 2 of the plan on top of Phase 1 (`003ebd6`): builder, pool, component and
debug-mode reliability. Committed with this doc.

## What changed

- **`Builder`** (`builder.go`)
  - The `bytes.Buffer` is embedded (`buf`), and `s` always points at it.
  - `noDebug` and `newSilentBuilder()`; `debugOn()` returns `!b.noDebug && debugMode.Load()`.
  - New `Len()`, `Grow(n)` and `WriteTo(w)`. `WriteTo` does not drain the builder; a short
    write with no error becomes `io.ErrShortWrite`.
  - In `NewBuilder`, `b` is now a local instead of a named result (see Decisions).
- **`builder_funcs.go`**
  - `Builder.F` uses `b.s.Write(fmt.Appendf(b.s.AvailableBuffer(), ...))`.
  - `Builder.TE` uses `writeEscapedHTML`, so the `html` import is gone.
  - `RenderComps` skips nil entries. `HtmlPage` renders its body through
    `b.RenderComps(body)`, so a nil body gives an empty `<body>`.
- **Pool** (`builder_pool.go`)
  - `maxPooledBufferCap = 1 << 20`.
  - `ReleaseBuilder` resets, then pools only if `keepInPool(b)`: not debug mode, not a silent
    builder, and capacity ≤ the cap.
  - `AcquireBuilder` resets what it gets.
- **`component.go`:** `RenderComponents` skips nil.
- **`Cached`** (`component_cached.go`)
  - `done atomic.Bool` + `mu sync.Mutex` + `fill()` replace `sync.Once`, so a first render
    that panics leaves nothing cached and the next `Render` retries.
  - The fill renders into a silent builder.
  - The debug bypass checks `b.debugOn()`.
  - `Cached(nil)` renders nothing.
- **`DebugShow`** (`element_debug.go`)
  - Renders with `newSilentBuilder()`, and the `debugMode.Store(false)` pause is gone.
  - Keys are sorted once (`sort.Strings`). Dedup and all three views (terminal, HTML,
    Markdown) follow that order.
  - The Markdown tab is plain Markdown built with `fmt.Fprintf`, using `el.details()` rather
    than `detailsHtml()`, and is written into the `<pre>` with `TE`.
  - New `markdownCell`: collapses whitespace, escapes `|`.
  - `detailsHtml` escapes every field. The location in the copy icon's `onclick` goes
    through `jsStringEscaper`, then HTML escaping.
  - The `elementCompat` patterns (`_ "embed"`, both `//go:embed` lines, `\tclear(con.cmap)`)
    are untouched.
- **Debug issues are plain text** (`element.go`)
  - `checkDebugChildren` records `%v` for a non-element child and `Element.details()` for an
    element child. `Element.details()` replaces `Element.detailsHtml()`.
  - The HTML report escapes issues and keys with `TE`.
- **Tests**
  - `builder_test.go`: `Len`/`Grow`/`WriteTo` (short and failing writers),
    `TestNewBuilderAllocs` (≤ 4), silent builder, nil components.
  - `builder_pool_test.go`: oversized and silent builders never come back;
    `TestReleaseBuilderPoolable` (the rule, deterministic); `AcquireBuilder` resets.
  - `component_cached_test.go`: `Cached(nil)`, retry after panic, the cache never holds
    debug output.
  - `element_debug_test.go`: Markdown tab, sorted and stable report,
    `TestDebugShowWhileRendering`, `detailsHtml` escaping, `markdownCell`. Two Phase 1 tests
    now check plain-text issues.
  - `element_core_test.go`: `TestRenderDoesNotAllocate` also covers `b.F` and `b.TE`.
  - New `race_on_test.go` / `race_off_test.go`: a `raceEnabled` const.
- **Docs**
  - `ai_docs/ARCHITECTURE.md`: Builder struct and methods, pooling, Cached, plain-text
    issues, DebugShow.
  - `relia-perf.md`: Phase 2 "Done" note.

## Decisions (and where they depart from the plan)

- **Named result vs local in `NewBuilder`.** Embedding the buffer alone left 5 allocations:
  the named result `b`, captured by the `Ele`/`Text` closures, was boxed (`moved to heap: b`).
  The variants were measured in a scratch copy:

  | Variant | `NewBuilder` allocs |
  |---|---:|
  | Phase 1 (separate buffer, named result) | 5 |
  | Embedded buffer, named result | 5 |
  | Separate buffer, local | 5 |
  | Embedded buffer, local (shipped) | **4** |

- **`Cached` fills with a silent builder, not `AcquireBuilder()` as planned.** A pooled
  builder follows the global flag. If debug mode is switched on during the single fill,
  `data-ele-id` would stay in the cache for the life of the process.
- **Issues are stored as plain text and escaped at render.** Phase 1 stored HTML (escaped
  child text, `detailsHtml()` with its SVG icon), which cannot produce clean Markdown, and the
  odd-attribute message was never escaped. R's message contains a newline, which broke
  Markdown table rows, so `markdownCell` exists.
- **The pool rule is a predicate, `keepInPool`,** so it can be tested deterministically. It
  also refuses silent builders.
- **`WriteTo` does not drain,** consistent with `String`/`Bytes`.
- **Allocation-count tests skip under `-race`.** With the race detector on, `sync.Pool.Put`
  drops a random quarter of puts, so `fmt`'s printer pool misses. Phase 1's
  `TestRenderDoesNotAllocate` was already marginal there (one `F`, about 0.5 allocs/run,
  floored to 0). Adding `b.F` made it fail in 12 of 30 isolated runs.

## Verified (with how)

- **Benchmarks** (`go test -run='^$' -bench=. -benchmem -count=6 .`, means, M3; Phase 1 → Phase 2, allocs/op):
  - `BuilderAllocation`: 6 → 5 (target ≤ 5)
  - `AttrValueNoQuote` / `AttrValueWithQuote`: 5 → 4 (target ≤ 4)
  - `DivRender`: 6 → 5
  - `BuilderLargePage`: 12 → 11
  - `BuilderAllocationParallel`: 6 → 5
  - Pooled benchmarks unchanged at 1. ns/op is unchanged within noise; B/op is +8 (`noDebug`).
  - Raw output is in the session scratchpad (`p2-before.txt` / `p2-after.txt`), not committed.
- **Tests:** `go vet ./...` is clean. `go test ./...` and `go test -race ./...` pass; `-race`
  passed 4 runs in a row after the skip. `-fuzz=FuzzEscapeHTML -fuzztime=15s` passes. The
  escape check (Verification step 2) prints nothing.
- **Concurrency test has teeth.** The first `TestDebugShowWhileRendering` passed even with
  the old pause put back: its 20 reports finished before the renderers started. It was
  reworked to wait for renders, then report until the renderers had done 5000 more. With the
  old pause it now fails 3/3 runs (13 concerns left behind); with the new code it passes.
- **Examples:** all build (Verification step 4).
- **Playground (step 5):**
  - `./playground/build.sh stage`, then all 8 snippets pass through the native runner.
    `08_debug_mode` renders a correct report.
  - A program exercising every Phase 2 API (`F`/`TE`/`Grow`/`WriteTo`/`Len`, nil components,
    `Cached` panic retry and nil, `HtmlPage(nil)`, the HTML `DebugShow`) runs under yaegi
    byte-identical to native Go.
  - The rebuilt `ele.wasm` (13 MB, gitignored), loaded in Node 22 via `wasm_exec.js`, runs
    all 8 embedded examples, all 14 tutorial lessons (every starter runs, every solution
    passes its `check`) and that program, still byte-identical to native.
  - The harnesses (`wasmcheck.js`, `lessons.js`) were recreated in the session scratchpad and
    are still not in the repo.

## Incidents

- **The first at-cap pool test was wrong, not the code.** `sync.Pool.Get` returns the per-P
  private slot before the shared list, so `Put(x); Get()` can return an older builder. The
  retry loop then released `x` again while it was still pooled (a double Put). Replaced by
  the `keepInPool` predicate test, plus "never comes back" checks, which cannot flake.
- **The first `NewBuilderAllocs` comment claimed 6 → 4.** The measurement showed Phase 1 made
  5, and the comment was corrected.
- **The first `DebugShow` doc comment described the wrong race.** An element opened during
  the old pause has no debug info, so it never closes a record. The real failure is an
  element opened before the pause and closed during it. Corrected.

## Files

- Library: `builder.go`, `builder_funcs.go`, `builder_pool.go`, `component.go`,
  `component_cached.go`, `element.go`, `element_debug.go`
- Tests: `builder_test.go`, `builder_pool_test.go`, `component_cached_test.go`,
  `element_core_test.go`, `element_debug_test.go`, `race_on_test.go`, `race_off_test.go`
- Docs: `ai_docs/ARCHITECTURE.md`, `ai_docs/plans/neon/relia-perf.md`

## Next

- **Implement `relia-perf.md` Phase 3:** `PrettyHTML` hardening and performance, with the new
  `pretty_html_test.go`.
- **Implement Phase 4:** components (Pagination, Modal, RadioGroup, ProgressBar, Table,
  MultiCheckbox, Alert), plus `BenchmarkTableRender`.
- **Pagination `BaseURL` output change:** update the field comment and write the release note
  when Phase 4 lands.
- **`playground/wasm/go.mod`:** drop `// indirect` from `github.com/rohanthewiz/serr`
  (`runner/runner.go` imports it directly; `go mod tidy` makes this change).
- **Put the playground checks in the repo:** a script that stages, runs every snippet, runs
  every tutorial lesson's starter and solution (via `tutorial.js`'s `LESSONS`), and loads the
  built `ele.wasm` in Node. The Node harnesses were rewritten again this session and again
  left only in the scratchpad. Each is about 25 lines: `eleGo.examples()` / `eleGo.run(src)`
  called from an `eleGoReady` callback that defers with `setTimeout(…, 0)`.
- **`BuilderLargePagePooled`:** decide whether its `b.Meta(...)` children should get `.R()`.
  That would measure the recommended usage (1 alloc) rather than unterminated void tags (5).
- **`examples/form_example/contact_form.go`:** not gofmt-clean (pre-existing).
- **Debug locations under the playground** (new): in yaegi every element reports
  `yaegi/interp.runCfg (interp/run.go:234)`, because `debugCallerFrame` counts compiled
  frames. Pre-existing. Either find the user's frame under the interpreter or say so in the
  playground's debug lesson and snippet.
- **`DebugShow` always prints to stdout** (new, minor): `TestDebugShowWhileRendering` calls
  it hundreds of times, so `go test -v` output is noisy. Consider a quiet option, or accept
  the noise.
- *Optional idea* (new): `NewBuilder` at 3 allocs by giving the buffer an initial array
  inside the Builder. This trades +256 B per Builder and needs care with copying; only worth
  it if unpooled builders matter.
- **`TE` does not help attributes** (carried from 2026-0817). There is no escaped-attribute
  affordance; callers use `html.EscapeString`. Revisit only if the quote-only escaping proves
  insufficient.
- *Non-goal:* encoding `&` in attribute values (carried from 2026-0817). Deliberate, and
  documented in `writeAttrValue`, so as not to double-encode callers' entities.

**Validate**

- **After each remaining phase:** run `go test` and `go test -race`, the escape-analysis grep
  (expect no output), before/after benchmarks against the Phase 2 numbers above, and the
  playground snippet, lesson and `ele.wasm` checks. Allocation pins only run without `-race`.
- **Live playground:** confirm the GitHub Pages workflow ran for `e0650d6` (and for this
  push) and the deployed playground runs the snippets and the debug report. It failed on
  every snippet before Phase 0.
