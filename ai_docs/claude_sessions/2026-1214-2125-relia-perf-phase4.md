# relia-perf Phase 4 (component reliability and hot-loop performance)

**Session:** `ec91e61f-6c7c-47d9-bc27-7ef51bbcd9d2`
**Date:** 2026-12-14
**Repo:** `~/projs/go/element` (branch `master`)
**Plan:** `ai_docs/plans/neon/relia-perf.md` (Phase 4 note added: results, departures, release note)
**Previous:** `2026-1214-1434-relia-perf-phase3`

## What happened

Implemented Phase 4, the last phase of the plan (N-016), in the `components`
package: Pagination, Modal, RadioGroup, ProgressBar, Table, MultiCheckbox and
Alert. Benchmarks were written first and run against the old code, so the
before/after numbers are real. A scratch program snapshotted the HTML of 45
component configurations before any edit; after the edits it differed only
where intended. Two of the plan's premises turned out incomplete (ProgressBar,
MultiCheckbox; see Decisions). Committed with this doc.

## What changed

- **`components/pagination.go`**
  - `CurrentPage` clamped to `[1, TotalPages]` (`cur`). Page 0 used to show no
    current page; page 99 of 10 linked "Prev" to 98 and showed no numbers.
  - `pageURL(n)`: `strings.Replace(BaseURL, "%d", strconv.Itoa(n), 1)` instead
    of `fmt.Sprintf`. With fmt, `/q?s=a%20b&page=%d` became
    `/q?s=a                  10&page=%!d(MISSING)` (`%20b` is a 20-wide binary
    verb) and an empty `BaseURL` became `%!(EXTRA int=1)`. Field comment
    updated. **Deliberate output change:** `%%` is no longer unescaped and
    other verbs are not substituted.
- **`components/modal.go`:** `aria-labelledby` only with a `Title`
  (constant-capacity attribute slice, stays on the stack).
- **`components/radio_group.go`:** `<fieldset>` gets
  `describedByAttrs(Name, HelpText, Error)` when `Name` is set; switched to
  `FieldSetClass`.
- **`components/progress_bar.go`:** `percentOf(val, maxVal)`: int64 product up
  to `MaxInt64/100`, past it divides `maxVal` by 100 first (off by at most one
  there, never above 100).
- **`components/table.go`**
  - `cols` sized once from `Headers`.
  - `bodyCellAttrs`: every column's `<td>` attributes built once per render,
    in one shared backing array, each column's slice capped with a
    three-index slice.
  - `renderCells` is now a plain function (the method's value receiver copied
    the ~190-byte `Table` per row).
  - `renderCell`: numbers via `strconv.Append*` into a `[32]byte` +
    `b.WriteBytes`.
- **`components/multi_checkbox.go`:** `countStr` computed once per option,
  `attrs := make([]string, 0, 14)`, `T("(", countStr, ")")`, and
  `b.Input(attrs...).R()` (see Decisions).
- **`components/alert.go`:** `"alert alert-" + string(alertType)`; `fmt`
  import dropped.
- **Tests**
  - `components/benchmarks_test.go` (new): `BenchmarkTableRender`,
    `BenchmarkTableRenderHeaders`, `BenchmarkMultiCheckboxRender`,
    `BenchmarkPaginationRender` (pooled builder).
  - `components/race_on_test.go` / `race_off_test.go` (new): `raceEnabled`,
    as in the root package.
  - `pagination_test.go`: `TestPagination_BaseURLIsLiteral` (percent-encoded,
    empty, only first `%d`, `%%`, `%03d`, no placeholder; no fmt error markers),
    `TestPagination_ClampsCurrentPage` (0, -4, 99).
  - `modal_test.go`: `TestModal_NoTitleOmitsLabelledBy`.
  - `form_controls_test.go`: `TestRadioGroup_DescribedBy` (error, help, neither,
    no name; the referenced id must be rendered).
  - `button_badge_progress_test.go`: `TestProgressBar_HugeValues`,
    `TestPercentOf` (edges plus 100,000 seeded random pairs across magnitudes).
  - `table_test.go`: `TestTable_NumericCellsFormatting` (matches the old
    `strconv.Format*` text, `1e308` included), `TestTable_ColumnAttrsPerColumn`,
    `TestRenderCell_NumbersDoNotAllocate`, `TestTable_AllocsIndependentOfRows`.
  - `multi_checkbox_test.go`: `TestMultiCheckbox_AllocsIndependentOfOptions`.
- **Docs:** `relia-perf.md` Phase 4 "Done" note (benchmarks, verification,
  departures, release note). README needed nothing: it already said form
  errors are wired with `aria-describedby`, which RadioGroup now actually does.
- **Next list:** N-016 and N-018 closed, N-020 updated, N-029 and N-030 raised.

## Decisions (and where they depart from the plan)

- **ProgressBar overflowed on 64-bit too.** The baseline showed
  `ProgressBar{Value: math.MaxInt, Max: math.MaxInt}` rendering `width:0%`:
  `(2^63-1)*100 ≡ -100 (mod 2^64)`. The plan's `int64(val)*100` only fixes
  32-bit builds. Exact 128-bit math (`math/bits`) was ruled out because
  `math/bits` is not in the playground's yaegi symbols. The two-branch
  `percentOf` is exact below `MaxInt64/100` and off by at most one above it
  (`MaxInt/2` of `MaxInt` gives 50, exact is 49.99…).
- **MultiCheckbox's per-option cost was the `<input>`, not the concatenation.**
  `-gcflags=-m=2` showed the attribute slice escaping via
  `newElement → ~r0 (interface-converted)`: the unterminated `b.Input(attrs...)`
  passed to the label's `R(...)` is boxed into an `any`, taking `attrs` with
  it. That is the case Phase 1 put outside the zero-alloc target. `.R()` on the
  void input writes nothing and keeps it on the stack. In debug mode
  `R()` on a void tag with no args records nothing, the same as an unterminated
  void child, so there is no new issue. The count span keeps its `b.Wrap`: a
  conditional child inside `R(...)` needs one (elements open when created),
  and the closure does not allocate.
- **Shared backing array for column attributes** (two allocations plus one
  `text-align:` string per aligned column). Checked first that element never
  writes into a caller's attribute slice: `normalizeAttrPairs` returns it
  as is, or dedups into a fresh `make`.
- **Constant-capacity slices** (`make([]string, 0, N)`) for Modal, RadioGroup
  and MultiCheckbox attributes, so they stay on the stack (confirmed with
  `-gcflags=-m`).
- **Benchmarks in their own file,** not `table_test.go`. They use `b.N`, not
  `b.Loop`: the module is `go 1.22` (gopls flagged `b.Loop` as 1.24+), so the
  baseline was rerun after switching.
- **Pagination stays at 9 allocs** (one URL string per link, as with fmt).
  It is a correctness change, not a speed one.
- **Release note** drafted in the plan rather than a CHANGELOG: there is none,
  tags carry a one-line annotation, and the last GitHub release is v0.5.2.
  Shipping it is N-030.
- **Not done here:** other unterminated void children outside the hot loops
  (MultiCheckbox's filter `<input>`, one allocation per render), and
  MultiCheckbox's per-render `styleRules` allocations (~20). Both are fixed
  costs per render; neither was raised as an item.

## Verified (with how)

- **Benchmarks** (`-count=6`, means, M3, pooled builder):

  | Benchmark | ns/op | B/op | allocs/op |
  |---|---:|---:|---:|
  | `TableRender` | 26,603 → 16,294 | 15,597 → 617 | 519 → 15 |
  | `TableRenderHeaders` | 13,604 → 12,289 | 1,256 → 344 | 56 → 2 |
  | `MultiCheckboxRender` | 17,274 → 14,505 | 19,632 → 4,873 | 169 → 43 |
  | `PaginationRender` | 1,354 → 1,377 | 152 → 152 | 9 → 9 |

  Root benchmarks (`-count=3`) are unchanged from Phase 3. A memprofile of
  MultiCheckbox showed no per-option allocations left.
- **Tests:** `go vet ./...` is clean; `go test ./...` and
  `go test -race -short ./...` pass; `TestMultiCheckbox_Browser` ran (not
  skipped). The escape check prints nothing, and all examples build.
  `gofmt -l .` lists only `examples/form_example/contact_form.go` (N-022).
- **Tests have teeth.** With `.R()` removed from the MultiCheckbox input,
  `renderCell` back on `FormatInt`, and a per-cell copy of the column
  attributes, the three allocation pins failed (57 vs 117 allocs for 10 vs 40
  options, 1 vs 0 for `int64`, 44 vs 269 for 5 vs 50 rows); the files were
  restored from copies and the tests passed again.
- **Golden diff:** a scratch module (`replace` onto the repo) rendered 45
  configurations, Pretty-printed, before and after. The only differences were
  the intended ones: percent-encoded and empty `BaseURL`, pages 0/-4/99, an
  untitled Modal, RadioGroup with error or help, and `MaxInt` progress (0% →
  100%, and the half bar 0% → 50%).
- **Playground:** staged, built the native runner, and ran 36 programs (8
  snippets, 14 lesson starters, 13 solutions, plus the golden program) through
  it with a Node harness that evals `tutorial.js`'s `LESSONS`. All ran and every
  solution passed its check. The golden program under yaegi is byte-identical
  to compiled Go. `ele.wasm` rebuilt (13 MB, gitignored) and loaded in Node 22
  via `wasm_exec.js`: all 36 programs give the native runner's `html` (debug
  ids masked), with `pretty` present.

## Incidents

- **`b.Loop` on a go 1.22 module:** the first benchmark run used `b.Loop`;
  gopls flagged it, and the benchmarks were switched to `b.N` and rerun before
  any code change, so the baseline is valid.
- **Random-pair test overflowed its own bound:** the first `TestPercentOf`
  loop called `Int63n(maxVal + 1)` with `maxVal` possibly `MaxInt64`, and
  assumed a 64-bit `int`. Rewritten before it ran wrong: bounds from
  `int64(math.MaxInt)`, `Int63()` when `maxVal` is `MaxInt64`.
- **Wasm check reported 2 diffs (snippet `08_debug_mode`, lesson `debug`
  starter).** Only the random debug ids differed: the mask expected a literal
  `tag-` prefix, but ids are `<tagname>-<8 chars>`. Fixed the mask; 0 diffs.
  Recorded in N-020 so the next harness gets it right.
- **First draft of the plan note said 60 configurations;** the program has 45.
  Corrected.

## Files

- Components: `alert.go`, `modal.go`, `multi_checkbox.go`, `pagination.go`,
  `progress_bar.go`, `radio_group.go`, `table.go`
- Tests: `benchmarks_test.go` (new), `race_on_test.go` (new),
  `race_off_test.go` (new), `button_badge_progress_test.go`,
  `form_controls_test.go`, `modal_test.go`, `multi_checkbox_test.go`,
  `pagination_test.go`, `table_test.go`
- Docs: `ai_docs/plans/neon/relia-perf.md`, `ai_docs/todo/next-list.md`
- Scratch only (not committed): the golden module, `bench-comp-before/after.txt`,
  and the playground harness (`pg/collect.js`, `pg/wasmcheck.js`,
  `pg/extras/`) in the session scratchpad.

## Next

Closed: N-016, N-018. Declined: None. Raised: N-029, N-030.
Deferred: None. Promoted: None. Moved: None.
Updated: N-020. Full list: `ai_docs/todo/next-list.md`.
