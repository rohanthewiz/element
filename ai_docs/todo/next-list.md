# Next list

The project's living list of open follow-ups. Sessions edit it in place rather
than copying a list forward from one session doc to the next: `/sess-save`
updates it and records only that session's changes (`Closed: … Raised: …`)
under the session doc's `## Next`. `/next-list` reviews it: it dates each item,
re-checks its premise against the code, and looks for items that left without
a trace.

Seeded 2026-12-14 (`2026-1214-1403-next-list-seed`) from all 10 session docs (`2026-0701-2033` …
`2026-1214-1215`). Earlier closures live in the session docs themselves.

## Conventions

- **IDs are permanent and never reused.** `N-###`, assigned in order. A merged
  or closed item keeps its ID in Closed.
- **`raised`** is the stem of the session doc an item first appeared in.
- **Age is computed, never stored:** the number of session docs since `raised`
  (an item raised in the newest doc has age 0).
- **Value** is the payoff of doing it, not the effort:
  - `high`: something is being worked around today, or a second independent
    consumer has arrived.
  - `medium`: it blocks one named thing, or it is a visible defect nobody has
    to route around yet.
  - `low`: a gap nobody has bumped into, or contingent on something that does
    not exist.
- **Sections:**
  - **Open:** the next build work (code to write, a defect to fix, a decision
    to make).
  - **Validate:** the next testing. The remaining work is only a check: run,
    look, hear, measure, or write or repair a test. No product change is
    planned unless the check finds a defect.
  - **Roadmap:** wanted, but later.
  - **Non-goals:** likely never, with the reason.
- **Nothing leaves Open, Validate or Roadmap without a line in another
  section** (Closed, Non-goals, or one of the three).
- **Open, Validate and Roadmap stay in ID order.**

**Next ID:** N-031

## Open

- **N-005** · raised `2026-0706-1357-playground-yaegi-wasm-tutorial` · value low
  Playground: editor gutter markers from the runner's `{line, col}` error
  position. The position is already returned (`main_js.go` sets `line`/`col`);
  nothing in `index.html` marks it yet.
- **N-006** · raised `2026-0706-1357-playground-yaegi-wasm-tutorial` · value low
  Playground: shareable URLs (program source in the URL hash). No hash
  handling exists today. Would share a hash router with N-007.
- **N-007** · raised `2026-0706-1357-playground-yaegi-wasm-tutorial` · value low
  Tutorial: lesson deep-links (`#tut/<id>`). Lessons already have stable `id`s
  in `tutorial.js`.
- **N-008** · raised `2026-0706-1357-playground-yaegi-wasm-tutorial` · value low
  Tutorial: a forms lesson (`FormField`, `SelectField`, …). Today the `uikit`
  lesson only names the form controls in a bullet.
- **N-009** · raised `2026-0706-1357-playground-yaegi-wasm-tutorial` · value low
  Playground: gofmt-on-save. yaegi has no formatter, so the wasm would need
  `go/format` compiled in, at a size cost.
- **N-012** · raised `2026-0817-1155-attribute-value-escaping-and-TE` · value low
  **`TE` does not help attributes.** There is no escaped-attribute affordance;
  callers use `html.EscapeString`. Revisit only if the quote-only escaping
  proves insufficient.
- **N-024** · raised `2026-1214-1215-relia-perf-phase2` · value low
  **Debug locations under the playground:** in yaegi every element reports
  `yaegi/interp.runCfg (interp/run.go:234)`, because `debugCallerFrame` counts
  compiled frames. The `debug` lesson already says locations are shown "when
  compiled natively". What remains: find the user's frame under the
  interpreter, or leave the location out of the report there.
- **N-025** · raised `2026-1214-1215-relia-perf-phase2` · value low
  **`DebugShow` always prints to stdout:** `TestDebugShowWhileRendering` calls
  it hundreds of times, so `go test -v` output is noisy. Consider a quiet
  option, or accept the noise.
- **N-027** · raised `2026-1214-1434-relia-perf-phase3` · value low
  **`PrettyHTML` inline whitespace:** whitespace-only text is dropped even
  between inline elements, so `<strong>a</strong> <em>b</em>` pretty-prints as
  `…</strong><em>…` and renders "ab" instead of "a b". Related cosmetic quirk:
  a block closing tag after an inline closing tag gets its own line
  (`<li><a>Home</a>\n</li>`). Both predate Phase 3, which kept the layout
  rules unchanged. A fix needs a rule for when whitespace is significant
  (inline on both sides), and changes pretty output in the playground.
- **N-028** · raised `2026-1214-1434-relia-perf-phase3` · value low
  **Report the yaegi switch bug upstream:** in a tagless switch, yaegi tests
  only the first expression of a multi-expression case
  (`switch { case a, b: }` with `b` true and `a` false takes no branch).
  Minimal repro written this session (tagged `switch x { case 1, 2: }` is
  fine). `TestStagedSourcesAvoidYaegiPitfalls` keeps the construct out of the
  staged sources meanwhile.

- **N-029** · raised `2026-1214-2125-relia-perf-phase4` · value low
  **`Modal` without a `Title` has no accessible name.** Phase 4 stopped it
  pointing `aria-labelledby` at a title that is not rendered, which was a
  dangling reference; a `role="dialog"` still needs a name. Option: an
  `AriaLabel` field (or default) used when `Title` is empty.

## Validate

Items whose remaining work is purely testing: run, look, hear, measure, or
write or repair a test. No product change is planned unless the check finds a
defect.

- **N-020** · raised `2026-1214-1153-relia-perf-phase0-phase1` · value high
  **Put the playground checks in the repo:** a script that stages, runs every
  snippet, runs every tutorial lesson's starter and solution (via
  `tutorial.js`'s `LESSONS`), and loads the built `ele.wasm` in Node. The Node
  harnesses were written from scratch in `2026-1214-1153`, again in
  `2026-1214-1215`, a third time in `2026-1214-1434-relia-perf-phase3`, and a fourth in
  `2026-1214-2125-relia-perf-phase4`, each time left in the session
  scratchpad. The third version is worth keeping as the model (the fourth
  follows it, plus an `extras/` folder of programs whose yaegi output is
  compared with compiled Go):
  `collect.js` builds the native runner once (`go build -o runner .` in
  `playground/wasm`), evals `tutorial.js`'s `LESSONS`, and runs every snippet
  and lesson starter/solution through it, checking each solution; `wasmcheck.js`
  loads `ele.wasm` via `wasm_exec.js` and an `eleGoReady` callback that defers
  with `setTimeout(…, 0)`, runs the same programs plus extra files through
  `eleGo.run`, and compares `html` and `pretty` to the native runner byte for
  byte, with random debug ids masked. The ids are `<tagname>-<8 base64url
  chars>` (`br-mh0LNdJf`), not a literal `tag-` prefix: a mask written for
  `tag-` misses them.
- **N-023** · raised `2026-1214-1153-relia-perf-phase0-phase1` · value medium
  **Live playground:** open the deployed site and confirm it runs the snippets
  and the debug report. It failed on every snippet before Phase 0. The Pages
  workflow is green for `e0650d6`, `003ebd6` and `03fac1c` (checked
  2026-12-14); only the in-browser check remains.

## Roadmap

Wanted, but deferred: not the next thing to pick up. Promote an item to Open
or Validate when it is next.

- **N-002** · raised `2026-0701-2033-perf-low-hanging-fruit` · value low
  `Cached` has no invalidation; add `Invalidate()` if dynamic-but-mostly-static
  components need it. Since Phase 2 (`done atomic.Bool` + `mu`), that is a
  locked `done.Store(false)`.
- **N-004** · raised `2026-0704-1219-components-overhaul` · value medium
  **Escaping in components:** like core `T()`, component text (table cells,
  alert messages, …) is written unescaped; only `MultiCheckbox` escapes.
  Escape-by-default for data-driven fields was deliberately deferred as worth a
  dedicated decision. Core `T` stays raw (`2026-0817`), but that decision did
  not cover components.
- **N-011** · raised `2026-0706-1835-go-learn worker runner backport` · value low
  Extract the web-worker runner shared by the playgrounds (copied per repo;
  globals and payloads differ slightly). The doc's trigger, a third
  playground, has since arrived (go-styl), and the call then was to keep
  copying until a fourth.
- **N-026** · raised `2026-1214-1215-relia-perf-phase2` · value low
  *Optional idea:* `NewBuilder` at 3 allocs by giving the buffer an initial
  array inside the Builder. This trades +256 B per Builder and needs care with
  copying; only worth it if unpooled builders matter.

## Non-goals

- **N-001** · declined `2026-0701-2033-perf-low-hanging-fruit` — Pointer
  receivers for `Element` (it is passed by value into `R()`/`T()` etc.). It
  would change the API feel, and Phase 1 cut the copy cost instead (144 → 80 B).
- **N-013** · declined `2026-0817-1155-attribute-value-escaping-and-TE` —
  Encoding `&` in attribute values. Deliberate, and documented in
  `writeAttrValue`, so as not to double-encode callers' entities.

## Closed

Closures before the seed are recorded in the session docs.

- **N-014** · raised `2026-0817-1155-attribute-value-escaping-and-TE` · closed
  2026-12-17, `SESSDOC` — CLAUDE.md's Termination Methods list and Element
  Structure note now name `.TE()` (escaping, plus builder-level `b.TE`);
  ARCHITECTURE.md's termination table has a `TE` row and a note on when to use
  `T` vs `TE`, matching the README.
- **N-022** · raised `2026-1214-1153-relia-perf-phase0-phase1` · closed
  2026-12-17, `SESSDOC` — `gofmt -w` on `examples/form_example/contact_form.go`
  (one stray blank line); `gofmt -l .` is now empty and the example builds.
- **N-019** · raised `2026-1214-1153-relia-perf-phase0-phase1` · closed
  2026-12-17, `SESSDOC` — `go mod tidy` in `playground/wasm` dropped
  `// indirect` from `serr`; nothing else changed. `go build ./...` and
  `go vet ./...` there are clean.
- **N-030** · raised `2026-1214-2125-relia-perf-phase4` · closed
  2026-12-17, `2026-1217-1353-relia-perf-complete` — tagged `v0.9.0` (one-line
  annotation, as before) and published a GitHub release, now Latest, with the
  full notes: the `Pagination.BaseURL` output change first, then performance,
  the new `WriteTo`/`Grow`/`Len`, and the reliability fixes from every phase.
- **N-021** · raised `2026-1214-1153-relia-perf-phase0-phase1` · closed
  2026-12-17, `2026-1217-1353-relia-perf-complete` — `buildLargePage` now terminates its
  `b.Meta(...)` children with `.R()` (the recommended usage), so
  `BuilderLargePagePooled` measures 1 alloc, meeting the plan's target
  (unpooled `BuilderLargePage`: 11 → 7). Comment in the benchmark explains why.
- **N-016** · raised `2026-1214-1024-relia-perf-plan-review` · closed
  2026-12-14, `2026-1214-2125-relia-perf-phase4` — `relia-perf.md` Phase 4: Pagination (literal
  `BaseURL`, clamped page), Modal, RadioGroup, ProgressBar (no overflow on 32-
  or 64-bit), Table and MultiCheckbox hot loops (519 → 15 and 169 → 43
  allocs), Alert; `components/benchmarks_test.go`. `BaseURL` comment updated,
  release note drafted in the plan (shipping it is N-030).
- **N-018** · raised `2026-1214-1024-relia-perf-plan-review` · closed
  2026-12-14, `2026-1214-2125-relia-perf-phase4` — the per-phase checks ran for Phase 4 too
  (tests with and without `-race`, escape grep, benchmarks, snippets, lessons,
  `ele.wasm` in Node), so every relia-perf phase has had them.
- **N-015** · raised `2026-1214-1024-relia-perf-plan-review` · closed
  2026-12-14, `2026-1214-1434-relia-perf-phase3` — `relia-perf.md` Phase 3: `PrettyHTML` rewritten in
  `pretty_html.go` (no panics or hangs, tokenizer-accurate tags, verbatim
  `script`/`style`/`textarea`/`title`/`pre`; 25.3 → 8.8 µs, 13 → 1 allocs),
  with `pretty_html_test.go` and `yaegi_compat_test.go`.
- **N-003** · raised `2026-0701-2033-perf-low-hanging-fruit` · closed 2026-12-14,
  `2026-1214-1403-next-list-seed` — staticcheck QF1012 hints (`WriteString(fmt.Sprintf(...))`) in debug
  paths. The last two went with `DebugShow`'s Markdown rewrite in
  `2026-1214-1215-relia-perf-phase2`; `staticcheck -checks QF1012 ./...` is
  clean.
- **N-010** · raised `2026-0706-1540-playground-deploy-splitter-pretty` · closed
  2026-12-14, `2026-1214-1403-next-list-seed` — tutorial pane splitter, plus pretty-printed HTML OUT with a
  per-lesson `rawOut` flag (the `debug` and `pretty` lessons set it). Done in
  `d68c2de`, minutes after the doc that requested it; never recorded in a later
  doc.
- **N-017** · raised `2026-1214-1024-relia-perf-plan-review` · closed
  2026-12-14, `2026-1214-1403-next-list-seed` — merged into N-016 (the Pagination `BaseURL` comment and
  release note ship with Phase 4).
