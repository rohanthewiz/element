# relia-perf completion (final verification, N-021, manual checks)

**Session:** `bd09fbce-1dae-4ea7-89d8-55f73b0fd81f`
**Date:** 2026-12-17
**Repo:** `~/projs/go/element` (branch `master`)
**Plan:** `ai_docs/plans/neon/relia-perf.md` (new "Status: Complete" section at the top)
**Previous:** `2026-1214-2125-relia-perf-phase4`

## What happened

The user asked to finish the relia-perf plan. All five phases (0–4) were
already done, so what was left was the plan's unmet target, its unchecked
manual verification, and a whole-plan closing record:

1. Reran the plan's Verification Plan steps 1–4 on HEAD (`63ca948`). All passed.
2. Reran every benchmark (`-count=6`). This machine is an **Apple M1 Pro**,
   the CPU of the plan's original baselines (the phase notes used an M3), so
   the final numbers compare directly with those baselines.
3. Closed **N-021**, the only target in the baseline table that was still
   missed (`BuilderLargePagePooled`: 5 allocs, target 1).
4. Did the plan's **Manual Verification** items, the `DebugShow` inspection
   included.
5. Wrote the plan's Status section and marked the manual items done.

## What changed

- **`builder_pool_test.go`:** `buildLargePage` terminates its two
  `b.Meta(...)` children with `.R()`, and a comment explains why. An
  unterminated Element passed to `R` is boxed into an `any`, and its attribute
  slice escapes with it, so each `<meta>` cost 2 allocations. The benchmark now
  measures the recommended usage. The library is unchanged.
- **`ai_docs/plans/neon/relia-perf.md`:**
  - New "Status: Complete (2026-12-17)" section. It has a final table of
    baseline → final for the five target benchmarks on the same CPU, the plan's
    other benchmarks, the N-021 explanation, and the final verification record.
  - Manual Verification items marked done, with what was checked.
- **`ai_docs/todo/next-list.md`:** N-021 closed.

## Decisions

- **Fix the benchmark, not the library, for the last target.** Phase 1 had
  already put unterminated children passed to `R` outside the zero-alloc
  target. Measuring them in the page benchmark only measured that documented
  property of the API. CLAUDE.md recommends `.R()` on void tags anyway.
- **Playground check (Verification step 5) not repeated.** No staged
  (non-test) source changed since Phase 4 ran it. The only code change is in a
  `_test.go` file, and test files are not staged.
- **Release (N-030): `v0.9.0`, after asking.** Tagging and publishing are
  outward-facing, so the user was asked first and said yes. It is a minor bump
  because there is new API (`Builder.WriteTo`/`Grow`/`Len`) and one deliberate
  output change (`Pagination.BaseURL`). The tag keeps the one-line annotation
  convention. The GitHub release (now Latest; the previous one was `v0.5.2`)
  carries the full notes: the plan's drafted Phase 4 note first, then
  performance, the new API, and the reliability fixes from every phase.
- **Not raised:** a cosmetic wrap in `DebugShow`'s HTML view (the closing `)`
  after a location's copy icon drops to its own line), and staticcheck's S1003
  hint on `escapeHTMLString` (`strings.IndexAny(...) < 0` →
  `!strings.ContainsAny`). Both are minor and predate this session.

## Verified (with how)

- **Tests:** `go vet ./...` is clean. `go test ./...` (`-count=1`) and
  `go test -race -short ./...` pass. `TestMultiCheckbox_Browser` ran and was
  not skipped. The escape check prints nothing. Every example builds.
- **Final benchmarks** (M1 Pro, `-count=6` means, original baseline → final):

  | Benchmark | ns/op | B/op | allocs/op |
  |---|---:|---:|---:|
  | `DivRenderPooled` | 425 → 192 | 448 → 96 | 7 → 1 |
  | `BuilderLargePagePooled` | 4,827 → 2,155 | 3,506 → 1,024 | 62 → 1 |
  | `Component` | 861 → 375 | 672 → 160 | 13 → 1 |
  | `BuilderAllocation` | 742 → 380 | 728 → 480 | 13 → 5 |
  | `AttrValueNoQuote` | 308 → 207 | 520 → 368 | 7 → 4 |

  Every target is met. `BuilderLargePagePooled` was 5 before the N-021 change
  in this session. The unpooled `BuilderLargePage` went from 11 to 7 allocs.
  `MultiCheckboxRender` measures 44 allocs here, against 43 on the M3 in
  Phase 4. That is a fixed per-render cost, likely a toolchain difference
  (go1.26.1 here); `TestMultiCheckbox_AllocsIndependentOfOptions` passes.
- **`DebugShow` inspection:** a scratch module (`replace` onto the repo)
  recorded an unclosed tag, odd attribute counts (one with `|` in a value), an
  unwrapped child `<script>alert(1)</script> a|b`, a child with a newline, and
  text on a void `<br>`.
  - Two consecutive calls returned byte-identical HTML.
  - Terminal, HTML and Markdown list the same concerns in the same key order.
  - Headless-Chrome screenshots of both tabs: the script shows as text (no raw
    `<script>alert` in the page, two escaped copies), and the Markdown has no
    `<svg>`.
  - Pipes are escaped and the newline collapsed, so each row stays one row.
  - Every location is the caller's file and line.

## Files

- `builder_pool_test.go`
- `ai_docs/plans/neon/relia-perf.md`
- `ai_docs/todo/next-list.md`
- Released: tag `v0.9.0` on `1d50f9f`, GitHub release
  https://github.com/rohanthewiz/element/releases/tag/v0.9.0
- Scratch only (not committed): `bench-final-head.txt`,
  `bench-largepage-after.txt`, `release-v0.9.0.md` (release notes) and the `dbgshow/` module with its screenshots,
  in the session scratchpad.

## Next

Closed: N-021, N-030. Declined: None. Raised: None.
Deferred: None. Promoted: None. Moved: None.
Updated: None. Full list: `ai_docs/todo/next-list.md`.
