# Review of the reliability & performance plan

**Session:** `53b6c37c-1b11-4c2b-8208-45d05dc53848`
**Date:** 2026-12-14
**Repo:** `~/projs/go/element` (branch `master`)
**Subject:** `ai_docs/plans/neon/relia-perf.md`, a plan written in an earlier
session (another tool, another machine) and committed in 612c010

## What happened

1. Asked whether the plan was sound and whether Claude agreed with it.
   Claude checked its claims against the code, the escape analysis, the
   benchmarks and the yaegi playground. Verdict: the direction is right and the
   numbers are real, but it found three problems that had to be fixed first and
   several smaller wrong claims.
2. Asked to fold the corrections into the plan. Done: 101 insertions and
   56 deletions in `relia-perf.md`. No code changed.

## Verified facts (with how)

- **Baselines reproduce.** `go test -run='^$' -bench=... -benchmem` on an M3:
  allocs/op 7 / 62 / 13 / 13 / 7 and B/op exactly match the plan's M1 Pro table.
  `go test -short ./...` passes.
- **The playground is broken on current sources.** bab73b8 (`TE`) added
  `import "html"` to `element.go` and `builder_funcs.go`. `components/multi_checkbox.go`
  imports it too. `html` is not in `playground/wasm/symbols/gen.sh`. Ran
  `./playground/build.sh stage`, then `go run . snippets/01_hello/main.go` in
  `playground/wasm`: `import "html" error: unable to find source related to: "html"`.
  The plan had treated dropping `html` as "cleaner" compatibility. It is in fact
  a breakage, and dropping it from the root package alone would not fix it
  (`07_table` loads the whole components package). `playground/wasm` has no tests,
  so the plan's `go test ./...` check would have passed anyway.
  - `srcfs` (gitignored) was backed up to the session scratchpad before staging and
    restored afterwards, so the local staged tree is as it was (pre-bab73b8 sources).
- **A second escape leak.** `go build -gcflags=-m .` shows
  `helpers.go:59: items escapes to heap` / `leaking param: items`. The cause is
  `fmt.Sprintf("%q", items)` in `normalizeAttrPairs`'s odd-count branch. Escape
  analysis ignores that the branch only runs for odd counts, so every builder call's
  variadic slice goes to the heap whatever happens to `UpsertConcern`. Every
  builder method currently shows a bare `leaking param: attrPairs`.
- **No `.T`/`.TE`/`.F` calls on void tags** anywhere in the repo (grep).
- **No tests cover debug locations** (`grep location|FrameLevel` in `*_test.go`).

## Corrections folded into the plan

- **Phase 0 (new, its own commit):** add `html` and `io` to `gen.sh`, regenerate,
  run every snippet natively, rebuild `ele.wasm`.
- **Decisions resolved:** `WriteTo` is included. On void tags, `.T`/`.TE`/`.F`
  keep writing their text (`.R` cannot suppress children, because its arguments
  are evaluated first), and only the 0-arg false debug concern is fixed.
- **Shared `*debugInfo`:** the element and its map entries share one pointer, so:
  issue writes go through a locked `concerns.addIssue`, `snapshot()` deep-copies,
  and the proposed "append instead of overwrite" merge is dropped (it would
  duplicate issues).
- **`arrayAttrs` is not dead:** it carries the `"t"` pseudo-element
  (`b.Ele("t", ...)`, `New(s, "t", ...)`); that behaviour is kept and tested.
- **`New` → `newElement` adds a stack frame:** pass the frame level explicitly,
  and add a location test for `b.Div`, `b.DivClass`, `b.Ele`, `New`.
- **Odd-count message:** built only in debug, from `append([]string(nil), items...)`
  (not `slices.Clone`, because `slices` is not in the playground symbols).
- **Pool cap:** 1 MiB, not 64 KiB (full pages exceed 64 KiB and would never pool).
- **Pagination `BaseURL`:** marked as the one output change (`%%` and other verbs
  stop working). Needs a doc-comment update and a release note.
- **Smaller fixes:**
  - Register-passing claim corrected (an 80 B receiver still uses the stack on amd64).
  - ProgressBar reason corrected (`int` is 64-bit on wasm).
  - `writeIndent` loops past 16 levels.
- **Tests added:** `"t"` path, debug location, and a `FuzzEscapeHTML` check against
  `html.EscapeString`. The race test now also checks that each issue appears once.
- **Verification:**
  - Step 2 greps for a bare `leaking param: (items|attrs|attrPairs)$`. It prints
    matches today, which shows the check can fail.
  - Step 5 runs the snippets through the native runner.
- **Links:** absolute file links (another machine's home dir) were changed to
  relative paths.

## Files

- `ai_docs/plans/neon/relia-perf.md`: revised as above
- `ai_docs/claude_sessions/2026-1214-1024-relia-perf-plan-review.md`: this doc

## Next

- **Phase 0: unbreak the playground.** Add `html` and `io` to
  `playground/wasm/symbols/gen.sh`, regenerate, run all `snippets/*/main.go`
  through `go run .`, and rebuild `ele.wasm`. This is broken today, independently
  of the rest of the plan.
- **Implement `relia-perf.md` Phases 1–4** as revised (core element layout and
  zero-alloc path; builder/pool/cached/debug reliability; `PrettyHTML`;
  components).
- **Pagination `BaseURL` output change:** update the field comment and write
  the release note when Phase 4 lands.
- **`TE` does not help attributes** (carried from 2026-0817). There is no
  escaped-attribute affordance; callers use `html.EscapeString`. Revisit only if the
  quote-only escaping proves insufficient.
- *Non-goal:* encoding `&` in attribute values (carried from 2026-0817). Deliberate,
  and documented in `writeAttrValue`, so as not to double-encode callers' entities.

**Validate**

- After each phase: the `-race` suite, the escape-analysis grep (expect no
  output), before/after benchmarks against the baselines, and the playground
  snippet run.
