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

**Next ID:** N-037

## Open

- **N-036** · raised `2026-1218-1354-n035-panic-marks` · value low
  **Panic marks are function-level until yaegi reports the line.** Since
  N-035 a panic marks the `func` line of the function it panicked in,
  because v0's trace gives each frame's entry, not the panic site
  (traefik/yaegi#1266, open since 2021). Two triggers:
  - A v0 bump that fixes #1266 makes `TestYaegiPanicTraceShowsFunctionEntry`
    fail. Then mark the innermost user frame's own position, and drop
    `exact line unknown` from the message. Check the frame *names* too. With
    only #1266's one-character diff (`exec :=` → `exec =` in `runCfg`),
    lines become right (`10:3`, `19:2`), but a panic in `element.Div` is
    named `element.Figure`. `originalExecNode` matches nodes by closure code
    pointer, which a #1266 comment also suspects.
  - The move to v2 (N-034). Its trace is Go's own, with exact lines
    (`main.f(...)` / `p7.go:10`), so `panicpos.go` is rewritten for that
    format.

  Adding the `element.Figure` finding to #1266 is the user's call.

## Validate

Items whose remaining work is purely testing: run, look, hear, measure, or
write or repair a test. No product change is planned unless the check finds a
defect.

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
  not cover components. The form components' `Value`s share the gap (found
  in N-012): `TextAreaField.Value` is written raw as content (a `</textarea>`
  in it ends the element), and the rest (`FormField`, `CheckboxField`, select
  and radio options) get only the core quote escaping, so entity-like data
  such as `a &amp; b` does not round-trip. `MultiCheckbox` escapes its own.
- **N-011** · raised `2026-0706-1835-go-learn worker runner backport` · value low
  Extract the web-worker runner shared by the playgrounds (copied per repo;
  globals and payloads differ slightly). The doc's trigger, a third
  playground, has since arrived (go-styl), and the call then was to keep
  copying until a fourth.
- **N-026** · raised `2026-1214-1215-relia-perf-phase2` · value low
  *Optional idea:* `NewBuilder` at 3 allocs by giving the buffer an initial
  array inside the Builder. This trades +256 B per Builder and needs care with
  copying; only worth it if unpooled builders matter.
- **N-034** · raised `2026-1217-1947-n028-yaegi-switch-upstream` · value low
  **Move the playground to yaegi v2 once it runs in a browser.** Tried
  2026-12-18 (`2026-1218-1135-n034-yaegi-v2-trial`). Natively, v2.0.2 runs
  all 41 playground programs (snippets, lesson starters and solutions,
  extras) byte for byte like compiled Go, from element's unmodified
  sources: no `elementCompat`, no min/max shim, and debug reports get real
  creation locations (`main.main (main.go:14)`). User code also gets
  `min`/`max`/`clear`, `iter`, the #1789 switch and generic inference
  right, which v0 does not.
  It cannot run in the page yet: (1) it has no stdlib types for js/wasm, so
  `vm.Load` and `vm.NewSession` refuse at run time (traefik/yaegi#1787: open,
  with a working patch from another browser playground); (2) its loader
  reads only the real disk (`os.OpenRoot`, `os.Stat`), so the embedded
  sources would need an in-memory `fs` behind `wasm_exec.js`; (3)
  `vm.RunMain` shells out to `go list`, a `Session` imports only the stdlib
  (#1768), and `vm.Load` calls a package's exported functions, so
  `package main` needs an adapter; (4) native-to-interpreted callbacks are
  ~85× slower on wasm (#1786). Cost today: 66.7 MB raw / 11.3 MB gzipped
  against 13.7 / 3.2 MB, before the js types data (~0.9 MB gz). A warm
  native `vm.Load` + call takes ~70 ms (first 172 ms) against 15–30 ms for
  a v0 run. Trigger: a v2 release with #1787. The smaller step is a v0
  release with the #1789 fix: bump the pin and drop
  `TestStagedSourcesAvoidYaegiPitfalls`. v2 also reports a panic's exact
  lines in Go's trace format (checked 2026-12-18 with the v2.0.2 CLI), where
  v0 gives only the function (N-035). The move rewrites
  `runner/panicpos.go` for that format (N-036).

## Non-goals

- **N-001** · declined `2026-0701-2033-perf-low-hanging-fruit` — Pointer
  receivers for `Element` (it is passed by value into `R()`/`T()` etc.). It
  would change the API feel, and Phase 1 cut the copy cost instead (144 → 80 B).
- **N-012** · declined `2026-1217-1904-n012-attribute-escaping-affordance` — an escaped-attribute API (a `TE` for
  attributes). The trigger did fire, for fidelity rather than safety: the
  browser decodes entities in attribute values, so data such as
  `Tom &amp; Jerry` arrives as `Tom & Jerry` (checked in headless Chrome), and
  `MultiCheckbox` already wrapped its values to avoid this. The fix is
  `html.EscapeString` on the value, and a library helper could only be that
  function renamed, because the `...string` pairs cannot carry a per-value
  flag. It composes with the quote escaping and allocates nothing when there
  is nothing to escape (measured). Now documented in `writeAttrValue`, `TE`,
  the README, ARCHITECTURE and the tutorial, whose attributes tip still said
  there was no attribute escaping and whose text tip never mentioned `TE`.
  Pinned by `TestHTMLEscapedAttributeValueSurvivesDecoding`.
- **N-013** · declined `2026-0817-1155-attribute-value-escaping-and-TE` —
  Encoding `&` in attribute values. Deliberate, and documented in
  `writeAttrValue`, so as not to double-encode callers' entities.

## Closed

Closures before the seed are recorded in the session docs.

- **N-035** · raised `2026-1218-1337-n033-run-error-marks` · closed
  2026-12-18, `2026-1218-1354-n035-panic-marks` — the premise was wrong:
  yaegi's trace gives each frame's entry (its first expression), not where
  the panic happened (traefik/yaegi#1266). So marking the innermost frame
  would mark the wrong line. `runner.explainPanic` (`panicpos.go`) marks
  the `func` line of the innermost user function, skipping library frames
  (`src/github.com/rohanthewiz/element/builder_elements.go:163:20: panic:
  github.com/rohanthewiz/element.Div(...)`), once the frame's name matches.
  The message names the function: `boom (panicked in f; exact line
  unknown)`, or `… (panicked in element.Div, called from main; …)`. The
  trace's user frames are rewritten to the same lines. A source that calls
  `recover` gets no mark, because a recovered panic's frames come first.
  Pinned by runner tests (including a tripwire for #1266 and a no-`recover`
  check on the staged sources), two `check.js` panics (native and wasm),
  and headless Chrome.
- **N-033** · raised `2026-1217-1754-n009-playground-gofmt` · closed
  2026-12-18, `2026-1218-1337-n033-run-error-marks` — yaegi returns a syntax error as go/parser's
  `scanner.ErrorList` (file `_.go`), so the fix reads the structured
  position, not the text. `runner.splitErrPosition`, shared by `Run` and
  `Format`, takes the first entry's position when it is in the user's file
  (or a leading `line:col: ` in yaegi's own errors) and returns the message
  without it. Only the user's file name is stripped, so a library file's
  error never marks a user line. Type errors no longer print their position
  twice, and run and fmt now give the same line and words. Pinned by runner
  unit tests and a new `check.js` errors phase (native, run = fmt, wasm =
  native), which fails on the old runner. Headless Chrome: 11 checks pass
  (band and text in both editors, fmt agreement, band off once fixed).
- **N-028** · raised `2026-1214-1434-relia-perf-phase3` · closed
  2026-12-17, `2026-1217-1947-n028-yaegi-switch-upstream` — filed as
  traefik/yaegi#1789, with a fix to `interp/cfg.go` and a `_test/switch41.go`
  regression test. The bug is still in v0.16.3 (= `master`): `switchIfStmt`
  wiring uses only `c.child[0]` as a clause's condition, so it can also run
  the *wrong* clause, not only `default`. Not affected: tagged switches and
  `switch true { case a, b: }`. yaegi v2.0.2 (the experimental rewrite) is
  correct. Keep `TestStagedSourcesAvoidYaegiPitfalls` until the playground
  pins a yaegi that has the fix (see N-034).
- **N-009** · raised `2026-0706-1357-playground-yaegi-wasm-tutorial` · closed
  2026-12-17, `2026-1217-1754-n009-playground-gofmt` — the size cost was small: yaegi already links
  go/scanner, go/parser and go/ast, so `go/format` adds only go/printer +
  go/format, +385 KB raw / +93 KB gzipped (~3%). `runner.Format` →
  `eleGo.fmt` (and the native runner's `-fmt`), run in the worker beside
  `run`. Both editors get a **fmt** button, and Cmd/Ctrl+S anywhere in the
  page formats the visible editor and runs it (Save Page is suppressed).
  `eleHi.replaceText` applies the result as one undoable edit over the
  changed span only, keeps the caret on the same code, and leaves a clean
  buffer untouched. A syntax error leaves the text alone and marks the line.
  `check.js` gains a gofmt phase (every shipped program must be gofmt-clean;
  all already were) and compares wasm `fmt` with native on every program and
  a de-indented copy of each. Headless Chrome: 17 UI checks pass (format,
  caret, overlay sync, one-step undo, draft save, error mark, tutorial bench).

- **N-031** · raised
  `2026-1217-1713-n019-n022-n014-n020-playground-check-harness` · closed
  2026-12-17, `2026-1217-1733-n008-n031-forms-lesson-ci-checks` — the Pages workflow runs `node
  playground/check/check.js --no-build` (Node 22 through
  `actions/setup-node@v4`) after "Build playground" and before the upload, so a
  failing snippet or lesson stops the deploy. The new `--no-build` flag skips
  `build.sh` so CI builds once. Verified locally, and by the green workflow run
  on this commit (see the session doc).
- **N-008** · raised `2026-0706-1357-playground-yaegi-wasm-tutorial` · closed
  2026-12-17, `2026-1217-1733-n008-n031-forms-lesson-ci-checks` — new `forms` lesson (11 of 15, after `uikit`):
  `FormField`, `TextAreaField`, `SelectField`, `CheckboxField`, `RadioGroup`,
  and their shared fields (`Required`, `HelpText`→`aria-describedby`,
  `Error`→`has-error`/`aria-invalid`, `Attrs`, `Selected`), plus a tip that
  label text is not escaped. Task: add a checked "Remember me" `CheckboxField`.
  `check.js` passes all three phases for its starter (fails the check) and
  solution (passes). In headless Chrome `#tut/forms` shows "not yet" for the
  starter and "task complete" for the solution, with a correct preview.
- **N-005** · raised `2026-0706-1357-playground-yaegi-wasm-tutorial` · closed
  2026-12-17, `2026-1217-1729-n007-n006-n005-playground-links-error-mark` — the editor has no gutter, so the marker is a band
  behind the error line with a red left edge (`eleHi.errorMark` in
  `highlight.js`), used by the playground and tutorial editors. It is placed
  from the textarea's padding and line height, follows scrolling, and is
  cleared by typing or by a clean run. It is a separate element, so the
  overlay's text invariant is untouched; it marks the line only, not the
  column. Headless Chrome: on an error at 6:14 the band is placed within 0.5px
  of line 6; typing, a clean run and a lesson reset clear it; no page errors;
  checked in a screenshot.
- **N-006** · raised `2026-0706-1357-playground-yaegi-wasm-tutorial` · closed
  2026-12-17, `2026-1217-1729-n007-n006-n005-playground-links-error-mark` — a **share** button writes `#z=<deflate-raw +
  base64url source>` (`#src=` uncompressed fallback) and copies the link.
  Opening one loads the program without overwriting the reader's saved draft
  until they edit, and editing drops the hash. Headless checks: round trip with
  Unicode, clipboard, draft preserved, corrupt link shows an error, `#src=`
  link runs, no page errors. Header checked in dark/1200px and light/480px
  screenshots. Shares the router with N-007; both are documented in
  `playground/README.md` (Links).
- **N-007** · raised `2026-0706-1357-playground-yaegi-wasm-tutorial` · closed
  2026-12-17, `2026-1217-1729-n007-n006-n005-playground-links-error-mark` — `#tut/<id>` opens the tutorial at that lesson, and
  the hash follows the lesson as the reader moves (`replaceState`, no history
  spam). `tutorial.js`'s `init` takes `{lessonId, onOpen}` and returns
  `openId`/`current`; routing stays in `index.html`. Headless Chrome against a
  local serve checked a deep link, next-lesson hash updates, a typed
  `hashchange`, the tab-click hashes, and an unknown id leaving the lesson as
  it was.
- **N-027** · raised `2026-1214-1434-relia-perf-phase3` · closed 2026-12-17,
  `2026-1217-1725-n024-n027-debug-locations-pretty-inline` — two layout rules in `pretty_html.go`: whitespace-only text
  between inline content and an inline tag is kept as one space
  (`<strong>a</strong> <em>b</em>` keeps its space), and a block closing tag
  stays on the line its element opened on when only inline content came between
  (`<li><a>Home</a></li>`, `<div></div>`). Thirteen new `TestPrettyHTML` cases;
  two expectations changed to the one-line form. Still 1 alloc, and benchstat
  shows no time change (p=0.185). In the playground only the `components`
  snippet's pretty output changed, as intended; full `check.js` and `go test
  -race ./...` pass.
- **N-024** · raised `2026-1214-1215-relia-perf-phase2` · closed 2026-12-17,
  `2026-1217-1725-n024-n027-debug-locations-pretty-inline` — location left out under the interpreter (finding the user's frame
  would need yaegi internals it does not expose): `elementCompat` in
  `runner.go` now blanks `newDebugInfo`'s function/location, and the library's
  `details`/`detailsHtml`/Markdown row show the id alone when both are empty
  (new `hasWhere`, `TestDebugDetailsWithoutLocation`). The `debug` lesson says
  so. `check.js` strips compiled locations before comparing, and a new
  `testdata/extras/debug.go` covers the HTML report. Full `check.js` (with
  wasm) and `go test -race ./...` pass.
- **N-029** · raised `2026-1214-2125-relia-perf-phase4` · closed 2026-12-17,
  `2026-1217-1718-n023-n025-n032-n029-live-check-lint-modal` — new `Modal.AriaLabel`, written as the dialog's `aria-label` when
  `Title` is empty (ignored with a title, which names it via
  `aria-labelledby`); no invented default when both are empty.
  `TestModal_AriaLabel` covers both cases, including quote escaping. The
  playground extras render it too; `go test -race ./...` and `check.js
  --no-wasm` pass.
- **N-032** · raised `2026-1217-1718-n023-n025-n032-n029-live-check-lint-modal` · closed 2026-12-17, `2026-1217-1718-n023-n025-n032-n029-live-check-lint-modal` —
  `escapeHTMLString` uses `!strings.ContainsAny` (S1003); the table test's
  `-0.0` case is written `0.0` with a note that negative zero needs
  `math.Copysign` (SA4026). Both code findings are gone. The "VCS status" error
  was the environment, not the repo: the installed staticcheck v0.6.1 was built
  with go1.24 and cannot load go1.26's stdlib (`GOFLAGS=-buildvcs=false`
  exposes the real error). Reinstall it with go1.26 to clear it. Tests and
  `check.js --no-wasm` pass.
- **N-025** · raised `2026-1214-1215-relia-perf-phase2` · closed 2026-12-17,
  `2026-1217-1718-n023-n025-n032-n029-live-check-lint-modal` — quieted in the test rather than the API:
  `TestDebugShowWhileRendering` points `os.Stdout` at the null device via a new
  `silenceStdout(t)` helper (safe: no `t.Parallel` in the package, swap
  precedes the renderer goroutines). Its `-v` output went from ~10,140 lines to
  4; `go test -race ./...` passes.
- **N-023** · raised `2026-1214-1153-relia-perf-phase0-phase1` · closed
  2026-12-17, `2026-1217-1718-n023-n025-n032-n029-live-check-lint-modal` — headless Chrome (playwright-core from a scratch dir)
  on https://rohanthewiz.github.io/element/, deployed `build cd965a3`: every
  examples-menu snippet runs and its OUT pane matches the native runner's
  `pretty` (debug ids masked); `debug_mode` shows the ELEMENT CONCERNS report
  (2 rows); no page errors or console errors.
- **N-020** · raised `2026-1214-1153-relia-perf-phase0-phase1` · closed
  2026-12-17, `2026-1217-1713-n019-n022-n014-n020-playground-check-harness` — `playground/check/check.js` (no npm deps): runs
  `build.sh`, builds the native runner, then runs every snippet, lesson
  starter/solution and `check/testdata/extras/*.go` (components, PrettyHTML edge cases,
  escaping) natively with the lesson checks, compiled with `go build` and
  compared with yaegi, and through `ele.wasm` in Node compared with native
  (`html` and `pretty`), with debug ids and report locations masked. Documented
  in `playground/README.md`. All 38 programs pass; a temporary extra with
  `switch { case a, b: }` failed the compiled phase as it should.
- **N-014** · raised `2026-0817-1155-attribute-value-escaping-and-TE` · closed
  2026-12-17, `2026-1217-1713-n019-n022-n014-n020-playground-check-harness` — CLAUDE.md's Termination Methods list and Element
  Structure note now name `.TE()` (escaping, plus builder-level `b.TE`);
  ARCHITECTURE.md's termination table has a `TE` row and a note on when to use
  `T` vs `TE`, matching the README.
- **N-022** · raised `2026-1214-1153-relia-perf-phase0-phase1` · closed
  2026-12-17, `2026-1217-1713-n019-n022-n014-n020-playground-check-harness` — `gofmt -w` on `examples/form_example/contact_form.go`
  (one stray blank line); `gofmt -l .` is now empty and the example builds.
- **N-019** · raised `2026-1214-1153-relia-perf-phase0-phase1` · closed
  2026-12-17, `2026-1217-1713-n019-n022-n014-n020-playground-check-harness` — `go mod tidy` in `playground/wasm` dropped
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
