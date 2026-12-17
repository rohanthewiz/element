# Element Reliability & Performance Improvement Plan

## Goal Description

Improve **reliability** (eliminating panics, concurrency races, memory leaks, and ARIA/URL edge-case bugs) and **rendering performance** (eliminating ~80–95% of heap allocations on pooled renders and removing the single largest CPU bottleneck) across the `element` core library and `components/` package — with **no breaking changes to the public API** (one deliberate output change: `Pagination.BaseURL` stops going through `fmt`, see Phase 4) and full **yaegi WASM playground compatibility** (currently broken — see Phase 0).

### Status: Complete (2026-12-17)

All five phases are done (each has a "Done" note below with its own numbers and departures), every target in the baseline table is met, and the Verification Plan, manual items included, has been run on the final code. Shipping the Phase 4 release note with the next tag is tracked as N-030 in `ai_docs/todo/next-list.md`.

**Final results against the original baselines.** The baselines were measured on an Apple M1 Pro, and so were these final numbers (`-count=6`, means), so they compare directly; the per-phase notes used an M3.

| Benchmark | ns/op | B/op | allocs/op | Target allocs/op |
|---|---:|---:|---:|---:|
| `BenchmarkDivRenderPooled` | 425 → 192 | 448 → 96 | 7 → **1** | 1 ✓ |
| `BenchmarkBuilderLargePagePooled` | 4,827 → 2,155 | 3,506 → 1,024 | 62 → **1** | 1 ✓ |
| `BenchmarkComponent` | 861 → 375 | 672 → 160 | 13 → **1** | 1 ✓ |
| `BenchmarkBuilderAllocation` | 742 → 380 | 728 → 480 | 13 → **5** | ≤ 5 ✓ |
| `BenchmarkAttrValueNoQuote` | 308 → 207 | 520 → 368 | 7 → **4** | ≤ 4 ✓ |

Same run, the benchmarks added by the plan: `PrettyHTML` 10.1 µs, 1 alloc; `TableRender` 19.9 µs, 15 allocs; `TableRenderHeaders` 2 allocs; `MultiCheckboxRender` 44 allocs (43 on the M3, a fixed per-render cost; allocations stay independent of the option count); `PaginationRender` 9 allocs.

**`BuilderLargePagePooled` reached 1 by fixing the benchmark, not the library (N-021).** Phase 1 left it at 5 because `buildLargePage` passed its two `b.Meta(...)` to `R` unterminated, which boxes each Element and its attribute slice into an `any` (the case Phase 1 puts outside the target). The benchmark now terminates them with `.R()`, as CLAUDE.md recommends for void tags, so it measures the recommended usage. The unpooled `BuilderLargePage` went from 11 to 7 allocs for the same reason; its other 6 are `NewBuilder` plus buffer growth.

**Final verification (2026-12-17, HEAD after Phase 4 plus the benchmark change):** `go vet ./...` is clean; `go test ./...` (headless-Chrome `TestMultiCheckbox_Browser` ran, not skipped) and `go test -race -short ./...` pass; the escape check (Verification step 2) prints nothing; every example builds. The playground check (step 5) last ran in Phase 4. No staged (non-test) source has changed since, so it was not repeated.

### Review Revisions (2026-12-14)

The plan was reviewed against the code; these corrections are folded in below:
- **Phase 0 added:** the playground cannot load current sources (`html` missing from the yaegi symbols). Fix lands first, on its own.
- **Escape analysis:** a second leak (`fmt.Sprintf("%q", items)` in `normalizeAttrPairs`) also forces attribute slices onto the heap; the zero-alloc target depends on fixing it.
- **Shared `*debugInfo`:** the element and its map entries share one pointer, so issue writes must happen under the lock, snapshots must deep-copy, and the proposed "append instead of overwrite" merge is dropped (it would duplicate issues).
- **Void-tag `.T()`/`.TE()`/`.F()`:** keep writing the text (consistent with `.R()`, which cannot suppress children); only the 0-arg false positive is fixed.
- **`arrayAttrs`** is not dead: it carries the `"t"` pseudo-element (`b.Ele("t", ...)`, `New(s, "t", ...)`); that behaviour is kept.
- **Pool cap** raised from 64 KiB to 1 MiB; **`WriteTo`** included; **debug-location**, `"t"`, and `TE`-equivalence tests added; the playground check now runs the snippets instead of an empty `go test`.

### Measured Baselines (Apple M1 Pro, `go test -bench=. -benchmem`)

Re-measured 2026-12-14 on an Apple M3: allocs/op are identical (7 / 62 / 13 / 13 / 7) and B/op matches within 1 byte, so the baselines stand.

| Benchmark | Current ns/op | Current B/op | Current allocs/op | Target allocs/op |
|---|---:|---:|---:|---:|
| `BenchmarkDivRenderPooled` | 425 | 448 | 7 | 1 (`b.String()`) |
| `BenchmarkBuilderLargePagePooled` | 4,827 | 3,506 | 62 | 1 (`b.String()`) |
| `BenchmarkComponent` | 861 | 672 | 13 | 1 (`b.String()`) |
| `BenchmarkBuilderAllocation` | 742 | 728 | 13 | ≤ 5 |
| `BenchmarkAttrValueNoQuote` | 308 | 520 | 7 | ≤ 4 |

Profiling (`pprof` + `go build -gcflags='-m'`) established three root causes behind current overhead:
1. **`normalizeAttrPairs` accounts for 79.2% of all allocated objects**, allocating a `[]string` slice on every element even with zero attributes. Separately, two flow-insensitive escapes force every caller's variadic `attrs...` slice onto the heap:
   - `concerns.UpsertConcern(..., el)` stores the whole `Element` in a global map.
   - The odd-count debug message passes the slice itself to `fmt.Sprintf("%q", items)` (`go build -gcflags=-m`: `helpers.go:59: items escapes to heap`, `leaking param: items`). Escape analysis does not care that this branch only runs for odd counts, so this leak alone defeats the zero-alloc goal unless it is fixed (Phase 1, `helpers.go` item 2).
2. **`Element` is 144 bytes (18 words)** due to always-carried debug fields and the `arrayAttrs` slice, so every by-value `New`/`R`/`T`/`TE`/`F` call copies 18 words. At 80 bytes (10 words) the copy roughly halves everywhere; on arm64 (16 integer argument registers) the receiver also fits in registers, on amd64 (9) it is still passed on the stack.
3. **`IsSingleTag()` performs a runtime map hash lookup (`mapaccess2_faststr`) twice per element**, consuming ~16% of active rendering CPU.

---

## Decisions (resolved in review)

> [!IMPORTANT]
> 1. **`Builder.WriteTo(w io.Writer)`, `Grow(n int)`, `Len() int`: include all three.**
>    - `WriteTo(w io.Writer) (int64, error)` adds an `"io"` import to `builder.go`. Phase 0 already has to edit [playground/wasm/symbols/gen.sh](../../../playground/wasm/symbols/gen.sh) to add `html`, so `io` goes in at the same time (small WASM binary growth).
>
> 2. **Single-tag `.T()` / `.TE()` / `.F()`: keep writing the text; fix only the false debug concern.**
>    - Today `b.Br().T("oops")` writes `<br>oops`, and `b.Br().T()` (0 args) falsely logs a 1-child debug concern because `T` always passes one `Text(...)` result to `R`.
>    - The original proposal (write nothing on void tags, "matching `.R()`") was rejected: `.R()` cannot suppress anything, because its arguments are evaluated before it runs, so `b.Br().R(b.Span().T("x"))` already emits `<br><span>x</span>`. Dropping `T`'s text would make `T` inconsistent with `R` and silently lose content in production, while `<br>oops` is valid HTML (the text is a sibling).
>    - New behaviour: on a void tag, `.T()` / `.TE()` / `.F()` write their text after the tag exactly as today, write no closing tag, and log a debug concern only when content was actually passed (`len(texts) > 0`; for `F`, `format != ""`). No existing code or tests call `.T()`/`.TE()`/`.F()` on void tags.

---

## Open Questions

> [!NOTE]
> Both earlier questions are resolved:
> - `WriteTo` is included (see Decisions 1).
> - `playground/ele.wasm` is rebuilt as part of this work: it cannot run current sources (Phase 0), so re-stage, run every snippet natively, and rebuild (Verification step 5).

---

## Architecture Overview

```mermaid
flowchart LR
    subgraph Before["Before (144 B Element, 7–62 allocs/page)"]
        B1["b.DivClass(c, attrs...)"] -->|"append alloc (1-2)"| N1["New()"]
        N1 -->|"make([]string) alloc"| NA1["normalizeAttrPairs()"]
        N1 -->|"Element leaks to global map"| C1["concerns.cmap[key] = Element\n(pins *bytes.Buffer!)"]
        N1 -->|"mapaccess2_faststr ×2"| ST1["singleTags map"]
    end

    subgraph After["After (80 B Element, 1 alloc/page for b.String())"]
        B2["b.DivClass(c, attrs...)"] -->|"0 allocs"| N2["newElementWithClass()"]
        N2 -->|"0 allocs if no dupes & !debug"| NA2["no-alloc fast path"]
        N2 -->|"dbg == nil in prod;\nonly *debugInfo in debug"| C2["concerns.cmap[key] = *debugInfo\n(no *bytes.Buffer, no attrPairs leak)"]
        N2 -->|"inline switch ×1"| ST2["isSingleTag(name)"]
    end
```

---

## Proposed Changes

Changes are grouped into **a Phase 0 prerequisite plus 4 independent, logically ordered phases** so each phase can be verified and benchmarked cleanly.

---

### Phase 0: Unbreak the Playground (prerequisite, separate commit)

> **Done 2026-12-14.** `html` and `io` added to `gen.sh`; only `html.go` and `io.go` were new, the other extracts regenerated byte-identical. Verified: all 8 snippets in the native runner; all 14 tutorial lessons (every starter runs, every solution passes its check); a program using `TE`, `html.EscapeString`, `io.Copy` and `MultiCheckbox` produces output byte-identical to native Go; the rebuilt `ele.wasm` (13.29 MB, was 12.98 MB) loaded in Node via `wasm_exec.js` runs all 8 embedded examples and that program. `playground/README.md` now lists `html`/`io` and explains why a missing package only shows up at run time.

The playground cannot load the current sources. The `TE` commit (bab73b8) added `import "html"` to `element.go` and `builder_funcs.go`, and `components/multi_checkbox.go` imports it too, but `html` is not in the yaegi symbol table. Verified 2026-12-14: after `./playground/build.sh stage`, `go run . snippets/01_hello/main.go` fails with `import "html" error: unable to find source related to: "html"`. A wasm built from sources staged before bab73b8 still works; a fresh build compiles but fails on every snippet.

#### [MODIFY] [playground/wasm/symbols/gen.sh](../../../playground/wasm/symbols/gen.sh)
1. Add `html` and `io` (for `Builder.WriteTo`) to the package list and regenerate the extracts with `./gen.sh`.
2. Confirm every snippet runs (Verification step 5), including `07_table`, which loads the whole `components` package and so covers `multi_checkbox.go`'s `html` import.

Removing `html` from `element.go` / `builder_funcs.go` in Phases 1–2 is therefore a performance change only, not a compatibility requirement. `multi_checkbox.go` keeps its `html` import.

---

### Phase 1: Core Element Layout, Zero-Alloc Fast Path & Single-Tag Switch

> **Done 2026-12-14.** Allocations per op, before → after (Apple M3, mean of 6 runs):
>
> | Benchmark | ns/op | allocs/op |
> |---|---:|---:|
> | `DivRenderPooled` | 343 → 152 | 7 → **1** |
> | `Component` | 663 → 282 | 13 → **1** |
> | `BuilderLargePagePooled` | 4,702 → 1,594 | 62 → **5** |
> | `BuilderAllocation` | 573 → 256 | 13 → **6** |
> | `AttrValueNoQuote` | 198 → 130 | 7 → **5** |
>
> `BuilderLargePagePooled` stays at 5, not 1: four of them come from the benchmark passing `b.Meta(...)` to `R` unterminated, which boxes the 80-byte Element into an `any` and its attribute slice with it (the case this plan already puts outside the target; `.R()` on them would make it 1). `BuilderAllocation` and `AttrValueNoQuote` are now all `NewBuilder` allocations (Phase 2). The escape check (Verification step 2) prints nothing; `TestRenderDoesNotAllocate` pins 0 allocs for a render with plain, `*Class`, `T`, `TE`, `F` and void elements.
>
> **Where the implementation departs from the text below**, each found by checking `-gcflags=-m`:
> - **Phase 2's `element_debug.go` items 1–3 moved here, as a value map.** Once `Element` holds a shared `*debugInfo`, the concerns map has to change in the same step. It stores immutable `debugInfo` **values** (`map[string]debugInfo`), not `*debugInfo`: escape analysis is not field-sensitive, so storing `el.dbg` makes the whole Element escape, attrs included (verified in a scratch module: storing the pointer → `leaking param: e`, storing a copy → `leaking param content: e`). Issues are appended to the shared pointer under the lock and each `addIssue` stores a fresh copy with the whole list, so no snapshot deep copy is needed and the lost-issue bug is fixed (`TestDebugKeepsEveryIssueOnce`). `UpsertConcern` became `openTag` / `closeTag` / `addIssue`.
> - **`Element.F` uses `el.sb.Write(fmt.Appendf(el.sb.AvailableBuffer(), ...))`, not `fmt.Fprintf(el.sb, ...)`**: the io.Writer interface call makes `el` escape.
> - **`newDebugInfo(name)` takes the local `name`, never `e.name`**: escape analysis is also not flow-sensitive, so passing a field of `e` to the heap-allocated record made `attrs` leak.
> - **Frame depth is a constant, `debugCallerFrame = 4`** (caller → entry point → constructor → `newDebugInfo` → serr), since every entry point, `New` included, now calls a constructor directly. Direct `New(...)` callers now get their own location; before, they recorded their caller's caller. The `Fieldset`/`FieldsetClass` aliases call the constructor directly too (they used to record a library line). `TestDebugLocation` pins all of them.
> - **No `noDebug` field yet.** Builder methods pass `b.debugOn()`, one method that today returns the global flag; Phase 2 adds `noDebug` there.
> - `Element.attrPairs` now aliases the caller's slice, so `HasAttribute` sees later writes to a slice the caller passed with `attrs...` (rendering is unaffected: the tag is already written).

#### [MODIFY] [element.go](../../../element.go)
1. **Replace `singleTags` map lookup with inlineable `isSingleTag(name string) bool` switch** (keep `IsSingleTag()` method calling `isSingleTag(el.name)`). Remove the redundant `if !el.IsSingleTag()` check inside `close()` (which is only invoked after `IsSingleTag()` already returned `false`).
2. **Slim down `Element` and isolate debug metadata into `*debugInfo`:**
   ```go
   type debugInfo struct {
   	name     string
   	id       string
   	function string
   	location string
   	issues   []string
   }

   type Element struct {
   	sb        *bytes.Buffer
   	name      string
   	attrPairs []string
   	class     string
   	dbg       *debugInfo
   	hasClass  bool
   }
   ```
   - Drop the `arrayAttrs` field. It is **not** dead: it carries the `"t"` pseudo-element, which is public behaviour (`b.Ele("t", "a", "b")` and `New(s, "t", "a", "b")` write `ab` verbatim). `newElement` must keep that path: when the lowered name is `"t"`, write `attrs` straight to `s` and return an `Element{sb: s, name: "t"}` (still a single tag, so `.R()` stays a no-op). Covered by a new test.
   - Move `details()` / `detailsHtml()` onto `*debugInfo`.
   - `New(s, el, attrs...)` delegates to `newElement(...)` while keeping exact `serr.FrameLevels.FrameLevel3` caller attribution when called via `(*Builder).*` methods (capture `serr.FunctionName`/`FunctionLoc` at the same stack depth in `newElement` and `newElementWithClass`). Delegating from `New` adds a stack frame for direct `New` callers and for the `b.Ele` closure, so pass the frame level into `newElement` (or capture it in `New` itself) rather than assuming one depth fits all. Nothing tests debug locations today; a new test pins them for `b.Div`, `b.DivClass`, `b.Ele` and `New`.
3. **Add `newElementWithClass(s *bytes.Buffer, el, class string, debug bool, attrs []string) Element`:**
   - Fast path (`!debug`, no `"class"` key in `attrs`, no duplicate keys in `attrs`): sets `e.hasClass = true`, `e.class = class`, `e.attrPairs = attrs` (0 heap allocations!).
   - Fallback (`"class"` overridden in `attrs`, duplicate keys, or `debug`): builds normalized `pairs` starting with `"class", class` and upserting remaining pairs so duplicate last-wins at first position is preserved identically.
   - Update `writeOpeningTag()` and `HasAttribute(key, value)` to inspect `el.hasClass`/`el.class` before `el.attrPairs`.
4. **Nil-safe `close()` and direct `Text()`, `T()`, `TE()`, `F()`:**
   - Guard `if el.sb != nil` in `close()`.
   - `Text(s, texts...)`: write `texts` directly to `s` without constructing an `Element`.
   - `Element.T(texts...)`: write `texts` straight to `el.sb`. Then, on a void tag, log a debug concern only if `len(texts) > 0` and return without a closing tag (see Decisions 2); otherwise call `el.close()` and update `concernClosedTag` only if `el.dbg != nil` (eliminates 2 atomic loads and the `[]any{nil}` variadic call to `R`).
   - `Element.TE(texts...)`: same direct path using new zero-alloc `writeEscapedHTML(el.sb, t)` helper (matching `html.EscapeString` byte-for-byte: `&`→`&amp;`, `<`→`&lt;`, `>`→`&gt;`, `"`→`&#34;`, `'`→`&#39;`). This removes the `"html"` import from `element.go`; that is a performance win only, since Phase 0 makes `html` available to the playground anyway.
   - `Element.F(format, args...)`: call `fmt.Fprintf(el.sb, format, args...)` directly (no intermediate `fmt.Sprintf` string allocation); then the same void-tag rule as `T` (concern only if `format != ""`), else close.
   - `Element.R(args...)`: check `el.dbg != nil` instead of `IsDebugMode()` (eliminating 2–3 atomic loads per element and respecting silent builders), delegate debug child validation to an unexported helper `checkDebugChildren(args)` that escapes raw unwrapped non-`Element` child values via `escapeHTMLString` so debug output is safe against HTML injection, and remove the redundant `arg.(Element)` assertion on line 178.

#### [MODIFY] [helpers.go](../../../helpers.go)
1. **Nil-safe `Element.String()` and `Element.S()`:** return `""` if `el.sb == nil`.
2. **Zero-alloc `normalizeAttrPairs` fast path:**
   - Accept `dbg *debugInfo` instead of value-copied `Element` (fixing the lost odd-attribute issue bug!).
   - When `!debug`:
     - `len(items) == 0` → return `nil` (0 allocs).
     - `len(items) == 2` → return `items` (0 allocs).
     - `len(items) >= 4 && !hasDuplicateAttrKey(items)` → return `items` (0 allocs).
     - Otherwise allocate and deduplicate with `upsertPair`.
   - When `debug`: allocate `len(items)+2`, deduplicate, append `"data-ele-id", dbg.id`.
   - **Odd-count message must not take `items` itself.** Today `fmt.Sprintf("... %q dropping %q", items, ...)` makes `items` escape on every call (see Root cause 1). Build the message only when `debug`, from a copy: `shown := append([]string(nil), items...)`, then `fmt.Sprintf(..., shown, ...)`. Use `append` rather than `slices.Clone`, because `slices` is not in the playground symbol table. Verification step 2 checks that `items` no longer leaks.
   - Elements passed directly as `R` children (for example `b.Img("src", x)` inside `R(...)`) are converted to `any`, so their attribute slices still go to the heap at that call site. That is expected and outside the zero-alloc target.
3. **Add `writeEscapedHTML(sb *bytes.Buffer, s string)` and `escapeHTMLString(s string) string`** (zero-alloc buffer writer for `TE`, plus string form for debug HTML escaping).
4. **Update `IsSingleTag()`** to call `isSingleTag(el.name)` (`switch` statement).
5. **Simplify `genRandomId`** to use `base64.RawURLEncoding.EncodeToString` (eliminates `strings.TrimRight(b64, "=")`).

#### [MODIFY] [builder_elements.go](../../../builder_elements.go)
1. **`(*Builder).Html`:** Replace `b.Text("<!DOCTYPE html>")` (which allocates through the `textFunc` closure field) with `b.s.WriteString("<!DOCTYPE html>")`.
2. Route builder element methods through `newElement(b.s, "<tag>", !b.noDebug && IsDebugMode(), attrPairs)` so silent builders (`DebugShow`) never touch global `debugMode` and frame depth stays `FrameLevel3`.

#### [MODIFY] [builder_elements_with_class.go](../../../builder_elements_with_class.go)
1. Replace `New(b.s, "<tag>", append([]string{"class", class}, attrPairs...)...)` across all `*Class` methods with `newElementWithClass(b.s, "<tag>", class, !b.noDebug && IsDebugMode(), attrPairs)`.
   - Eliminates 2–3 heap allocations per `*Class` call while preserving exact attribute order, duplicate-key last-wins, `HasAttribute`, and `FrameLevel3` debug locations.

---

### Phase 2: Builder, Pool, Component & Debug Mode Reliability

> **Done 2026-12-14.** Allocations per op, Phase 1 → Phase 2 (Apple M3, mean of 6 runs; ns/op unchanged within noise, B/op +8 for `noDebug`):
>
> | Benchmark | allocs/op | target |
> |---|---:|---:|
> | `BuilderAllocation` | 6 → **5** | ≤ 5 |
> | `AttrValueNoQuote` | 5 → **4** | ≤ 4 |
> | `DivRender` | 6 → **5** | |
> | `BuilderLargePage` | 12 → **11** | |
> | pooled benchmarks (`DivRenderPooled`, `BuilderPooled`, `Component`, `ComponentCached`) | 1 → 1 | 1 |
>
> `NewBuilder` itself: 5 → 4 (`TestNewBuilderAllocs`). The escape check prints nothing; the playground runs all 8 snippets natively, and the rebuilt `ele.wasm` in Node runs the 8 embedded examples and all 14 tutorial lessons (starter runs, solution passes its check), plus a program covering every Phase 2 API byte-identical to native Go.
>
> **Where the implementation departs from the text below:**
> - **`NewBuilder`'s `b` is a local, not a named result.** Measured: embedding the buffer alone leaves 5 allocations, because the named result `b`, captured by the `Ele`/`Text` closures, is boxed on the heap (`moved to heap: b`); a local that is never reassigned is captured by value. Both changes together give 4.
> - **`Cached` fills its cache with a silent builder, not `AcquireBuilder()`.** The cache lives for the process, so it must hold production output: a pooled builder follows the global flag, and debug mode switched on during the one fill would cache `data-ele-id` attributes for good. The bypass checks `b.debugOn()` (the builder's switch), not the global flag, so a silent builder in debug mode gets cached bytes.
> - **Debug issues are stored as plain text and escaped when rendered.** Phase 1 stored HTML (escaped child text, `detailsHtml()` with its SVG icon for an element child), which cannot make clean Markdown, and the odd-attribute message was not escaped at all. Now `checkDebugChildren` records `fmt`'s `%v` and `Element.details()` (plain; replaces `Element.detailsHtml`), the HTML view writes issues and keys with `TE`, and the terminal and Markdown views pass cells through `markdownCell` (whitespace collapsed, `|` escaped), since R's message contains a newline that broke table rows. `detailsHtml` escapes every field, not only the location.
> - **Dedup is in sorted key order too**, so which of several duplicates is kept no longer depends on map iteration.
> - **`ReleaseBuilder`'s rule is `keepInPool(b)`**, also refusing silent builders (a pooled one would make a later request ignore debug mode); a predicate so it can be tested deterministically, since `sync.Pool` may drop or reorder anything.
> - **`WriteTo` does not drain the builder** (unlike `bytes.Buffer.WriteTo`), like `String`/`Bytes`; a short write with no error becomes `io.ErrShortWrite`.
> - **`HtmlPage` renders its body through `b.RenderComps(body)`**, which skips nil, rather than a new `if`.
> - **Allocation tests skip under `-race`** (`race_on_test.go`/`race_off_test.go`): `sync.Pool` drops a random quarter of Puts there, so `fmt`'s printer pool misses. `TestRenderDoesNotAllocate` was already marginal under `-race` in Phase 1 (one `F` call, ~0.5 allocs/run, floored to 0); a second `F` made it fail about 40% of runs.

#### [MODIFY] [builder.go](../../../builder.go)
1. Embed `buf bytes.Buffer` by value inside `Builder` and point `b.s = &b.buf` (after `b.buf.Grow(256)`), removing 1 heap allocation per `NewBuilder()`.
2. Add unexported `noDebug bool` field and `newSilentBuilder() *Builder` helper for `DebugShow()`. Phase 1 routed every builder method through `b.debugOn()`; make it return `!b.noDebug && debugMode.Load()`.
3. Add `Len() int`, `Grow(n int)` and `WriteTo(w io.Writer) (int64, error)` on `*Builder` (Decisions 1; `io` is added to the playground symbols in Phase 0).

#### [MODIFY] [builder_funcs.go](../../../builder_funcs.go)
1. **`Builder.F`:** Use `b.s.Write(fmt.Appendf(b.s.AvailableBuffer(), format, args...))` instead of `b.WriteString(fmt.Sprintf(...))` (as `Element.F` does since Phase 1: no intermediate string, no io.Writer interface call).
2. **`Builder.TE`:** Use `writeEscapedHTML(b.s, str)` directly instead of `b.WriteString(html.EscapeString(str))` (0 allocs; removes `"html"` import).
3. **Nil-component guards:** Skip `nil` entries in `Builder.RenderComps` and guard `if body != nil` in `Builder.HtmlPage`.

#### [MODIFY] [builder_pool.go](../../../builder_pool.go)
1. Add `const maxPooledBufferCap = 1 << 20` (1 MiB). 64 KiB was proposed first but is too low: many full HTML pages are larger, and those builders would never be pooled, so every request would regrow its buffer from 256 bytes. 1 MiB still keeps a one-off huge render from staying pinned in the pool.
2. In `ReleaseBuilder(b)`: if `b.s.Cap() > maxPooledBufferCap`, do not return `b` to `builderPool` so GC reclaims oversized buffers.
3. In `AcquireBuilder()`: defensively call `b.Reset()` before returning.

#### [MODIFY] [component.go](../../../component.go)
1. Guard `if comp != nil` in `RenderComponents`.

#### [MODIFY] [component_cached.go](../../../component_cached.go)
1. Guard `if c.comp == nil { return }` in `Render`.
2. Replace `sync.Once` with `done atomic.Bool` + `mu sync.Mutex` + `init()` helper using `AcquireBuilder()` + `defer ReleaseBuilder(cb)`:
   - Prevents panic-poisoning (if `c.comp.Render` panics on first call, `done` stays `false` instead of permanently caching empty bytes).
   - Preserves lock-free atomic fast path on steady-state renders.
   - Reuses a pooled builder for the one-time render instead of allocating a fresh `NewBuilder()`.

#### [MODIFY] [element_debug.go](../../../element_debug.go)
> **Yaegi compatibility preserved:** Keep `_ "embed"`, both `//go:embed assets/debug_table.{js,css}` var declarations, and `\tclear(con.cmap)` verbatim so `playground/wasm/runner/runner.go`'s `elementCompat` continues to match without modification.
> **Items 1–3 were done in Phase 1**, as `map[string]debugInfo` (immutable values, not pointers); see the Phase 1 note. Item 4 remains.

1. Store `cmap map[string]*debugInfo` instead of `map[string]Element` — **eliminates the `*bytes.Buffer` memory leak** and prevents `Element.attrPairs`/`sb` escape.
2. **One shared `*debugInfo`, so no append-merge.** The element, its open-tag entry and its `concernOther` entry all point at the same `debugInfo`. That alone fixes the lost-issue bug (today `normalizeAttrPairs` appends the odd-attribute issue to a *copy* of the `Element`, and `R` later overwrites the map entry with an element that lacks it). The originally proposed "append new issues to the existing entry" would now duplicate issues, because the stored entry is the very pointer being appended to. `concernOther` just stores the pointer.
3. **Issue writes and snapshots go through the lock.** Because `DebugShow` can read the same `debugInfo` another goroutine is still rendering:
   - Replace direct `el.issues = append(...)` with `concerns.addIssue(dbg, issue)`, which appends to `dbg.issues` and stores the `concernOther` entry in one locked step.
   - `snapshot()` copies each `debugInfo` by value and clones its `issues` slice under the lock, so `DebugShow` never touches a live pointer.
   - `name`, `id`, `function` and `location` are written once in `newElement` before the pointer is first stored under the lock, so they can be read without it.
4. In `DebugShow()`:
   - **Remove `debugMode.Store(false)` / `defer debugMode.Store(true)`** — use `newSilentBuilder()` instead! Eliminates all concurrent debug-mode false-positive unclosed-tag races and `DebugShow`/`DebugClear` races.
   - **Deterministic ordering:** Sort `dedupedConcerns` keys with `sort.Strings(keys)` once and iterate `keys` for stdout, Markdown, and HTML views so all three match identically.
   - **Fix Markdown tab & escaping:** Write plain Markdown (`el.details()` instead of `el.detailsHtml()`) using `fmt.Fprintf(&markdownContent, ...)`, and render `<pre id="markdown-content-pre">` with `.TE(...)` instead of `.T(...)`.
   - Escape `el.location` safely inside `detailsHtml()`'s JS string literal (handle `'` and `\`).

---

### Phase 3: `PrettyHTML` Hardening & Performance

> **Done 2026-12-14.** `BenchmarkPrettyHTML` (new; a 3.6 KB page with head, nav, a 20-row table and inline text), Apple M3, mean of 6 runs:
>
> | | before | after |
> |---|---:|---:|
> | ns/op | 25,296 | **8,771** (2.9× faster) |
> | B/op | 24,816 | **6,528** |
> | allocs/op | 13 | **1** (pinned by `TestPrettyHTMLAllocs`) |
>
> Every other benchmark is unchanged from Phase 2. `go test` and `go test -race` pass (headless-Chrome test included), `go vet` is clean, the escape check prints nothing, all examples build, and `FuzzPrettyHTML` ran 9M inputs clean. On the playground's 35 real outputs (8 snippets, every lesson starter and solution), new and old `PrettyHTML` agree byte for byte, and every lesson solution passes its check. The rebuilt `ele.wasm` in Node gives the same `html` and `pretty` as the native runner for all 36 programs (debug ids masked), including one that runs every test input and every truncation of a torture document through `PrettyHTML` under yaegi: identical to compiled Go.
>
> **Where the implementation departs from the text below:**
> - **New file `pretty_html.go`** rather than `helpers.go`: about 200 lines of tokenizer belong beside `pretty_html_test.go`. `PrettyHTML` and `inlineElements` moved out of `helpers.go`; the map became `isInlineElement`, a switch like `isSingleTag`.
> - **Pre-size is `len + 1 + 8 × count('<')`, not `len + len/4`.** Measured, the growth is per tag, not per byte. Everything added is a newline plus indent in front of a tag, so the bytes per tag are about the average depth. The lesson and snippet pages grow up to 1.44× and the bench page 1.57×; both would have regrown at 1.25×. Plain text (the debug report) is now sized exactly. Deeper pages regrow once.
> - **`scanTag` replaces `findTagEnd`** and follows the tokenizer's attribute states, so quotes open a value only right after `=`, and `/>` is self-closing only outside an unquoted value (`<a href=/x/>` is not). It also returns the tag name, so each tag is scanned once.
> - **Also fixed, beyond the list below:**
>   - Any input ending in `<` hung the old function: neither tag branch matched, and the text scan did not advance. In the playground it runs after the interpreter's timeout has stopped applying.
>   - `<` starts a tag only before a letter, `/` + letter, `!` or `?`. Before, `a < b` opened a nameless tag and shifted every later line.
>   - `</br>` (and any void end tag) no longer changes depth.
>   - `<title>` content is verbatim too (it is text in HTML).
>   - Comments, `<!…>` and `<?…>` are laid out like void elements: indented on their own line. Before, they had no indent and left a blank line before the next closing tag. The abrupt `<!-->` and `<!--->` end where browsers end them.
>   - Whitespace-only text means HTML whitespace only, so `<td> </td>` keeps its non-breaking space.
>   - Leading whitespace in the input no longer gives a blank first line.
> - **Verbatim elements keep their closing tag on the content's line,** even when empty. A newline there would land inside `<pre>`/`<textarea>`, so `<script src=x></script>` and `<pre></pre>` now stay on one line.
> - **yaegi pitfall found and guarded.** yaegi evaluates only the first expression of a multi-expression case in a tagless switch (`switch { case a, b: }`). The first `isTagStart` used one, so the playground printed comments as text. It now uses `||`, and the new `TestStagedSourcesAvoidYaegiPitfalls` (`yaegi_compat_test.go`) parses every staged source and rejects the construct. No other staged code used it.
> - **The tutorial's Pretty-output tip** now says `<pre>`/`<textarea>`/`<script>`/`<style>` content is kept, and that whitespace between other elements can still matter.

#### [MODIFY] [helpers.go](../../../helpers.go)
Rewrite `PrettyHTML(html string) string` keeping 100% compatibility with existing `TestBuilder_Pretty` assertions while fixing all crash/corruption/perf issues:
1. **Zero-panic depth clamping:** `if depth > 0 { depth-- }` on closing tags, plus `writeIndent(&result, depth)` helper writing from a 32-space constant string (0 allocs, never panics on negative depth). 32 spaces cover only 16 levels at 2 spaces each, so `writeIndent` loops over the constant for deeper nesting.
2. **Pre-size builder:** `result.Grow(len(html) + len(html)/4)`.
3. **Quote-aware `findTagEnd(s string) int`:** skips `"..."` and `'...'` attribute values so `>` inside attributes (`title="a > b"`) never splits tags.
4. **Comment handling:** `<!-- ... -->` scans for `"-->"`; other `<!...>` declarations scan for `">"`.
5. **Raw-text & preformatted elements:**
   - `<script>` and `<style>`: emit inner content verbatim up to matching case-insensitive `</script>` / `</style>` without parsing `<`/`>` inside JS/CSS as HTML tags.
   - `<pre>` and `<textarea>`: preserve inner whitespace and content verbatim up to `</pre>` / `</textarea>`.
6. **Self-closing tags:** detect trailing `/` before `>` (`<path .../>`, `<br/>`), strip trailing `/` when extracting `tagName`, and do not increment `depth`.
7. **Single lowercase check:** compute `lower := lowerName(tagName)` once per tag and use `isSingleTag(lower)`.

---

### Phase 4: Component Reliability & Hot-Loop Performance

> **Done 2026-12-14.** New `components/benchmarks_test.go`, pooled builder, Apple M3, mean of 6 runs; "before" is the new benchmarks run against the old components:
>
> | Benchmark | ns/op | B/op | allocs/op |
> |---|---:|---:|---:|
> | `TableRender` (50 rows × 5 columns, 4 aligned/classed) | 26,603 → **16,294** | 15,597 → **617** | 519 → **15** |
> | `TableRenderHeaders` (same, from `Headers`) | 13,604 → 12,289 | 1,256 → 344 | 56 → **2** |
> | `MultiCheckboxRender` (40 options with counts) | 17,274 → 14,505 | 19,632 → 4,873 | 169 → **43** |
> | `PaginationRender` | 1,354 → 1,377 | 152 → 152 | 9 → 9 |
>
> Table and MultiCheckbox allocations no longer grow with rows or options (pinned by `TestTable_AllocsIndependentOfRows`, `TestMultiCheckbox_AllocsIndependentOfOptions` and `TestRenderCell_NumbersDoNotAllocate`; reverting either optimization fails them: 44 vs 269 allocs for 5 vs 50 rows, 57 vs 117 for 10 vs 40 options). MultiCheckbox's remaining 43 are per render, half of them `styleRules`. Pagination's 9 are one URL string per link, as with `fmt`; its change is correctness, not speed. Root benchmarks are unchanged from Phase 3.
>
> Verified: `go test` and `go test -race` (headless-Chrome test included), `go vet`, the escape check prints nothing, all examples build. A scratch program rendering 45 configurations of the seven components gives byte-identical HTML before and after, except the intended changes (percent-encoded/empty `BaseURL`, out-of-range pages, untitled Modal, RadioGroup with error/help, `MaxInt` progress). That program also gives byte-identical output under yaegi. The native runner runs all 8 snippets, 14 lesson starters and 13 solutions (every check passes); the rebuilt `ele.wasm` in Node gives the same `html` for all 36 programs (debug ids masked).
>
> **Where the implementation departs from the text below:**
> - **ProgressBar overflowed on 64-bit too.** The baseline showed a full bar at `math.MaxInt` rendering `width:0%` (`val*100` wraps to `-100`). `int64(val)*100` alone only fixes 32-bit builds, so `percentOf` multiplies in int64 up to `MaxInt64/100` and divides `maxVal` by 100 first past it (off by at most one there, never above 100). `TestPercentOf` checks the edges and 100,000 random pairs.
> - **The per-option MultiCheckbox cost was the `<input>` itself.** `b.Input(attrs...)` passed unterminated to the label's `R` is boxed into an `any`, taking the attribute slice to the heap (the case Phase 1 put outside the target). `b.Input(attrs...).R()` keeps it on the stack. The count span keeps its `b.Wrap`: an element opens when created, so a conditional child inside `R(...)` needs one, and the closure does not allocate. Only the concatenation went (`T("(", countStr, ")")`).
> - **Table column attributes share one backing array** (`bodyCellAttrs`: two allocations plus one `text-align:` string per aligned column), each column's slice capped with a three-index slice. Sharing is safe because element never writes into a caller's attribute slice (dedup builds a new one). `renderCells` became a plain function, since its value receiver copied the ~190-byte `Table` once per row. Numbers use `strconv.Append*` into a `[32]byte`; a float longer than that (`1e308` in `'f'` form) grows onto the heap, as `Format*` did.
> - **Constant-capacity attribute slices** in Modal (`make([]string, 0, 8)`), RadioGroup (`0, 6`) and MultiCheckbox (`0, 14`) stay on the stack, checked with `-gcflags=-m`. RadioGroup now uses `FieldSetClass`, the `*Class` fast path.
> - **Benchmarks are in `components/benchmarks_test.go`,** not `table_test.go`, beside MultiCheckbox and Pagination ones. They use `b.N` loops, because the module is `go 1.22` and `b.Loop` needs 1.24. `components` got its own `race_on_test.go`/`race_off_test.go` for the allocation pins.
>
> **Release note** (no CHANGELOG; tags carry one line, so this is for the next tag or GitHub release):
> > **`Pagination.BaseURL` is now literal apart from its first `%d`.** It no longer goes through `fmt.Sprintf`, so percent-encoded URLs work (`/q?s=a%20b&page=%d` used to come out as `/q?s=a                  10&page=%!d(MISSING)`), and an empty `BaseURL` gives `href=""` instead of `%!(EXTRA int=1)`. If you doubled percent signs for `fmt` (`a%%20b`), undo that; other verbs (`%03d`, `%v`) are no longer substituted.
> > Also: `Pagination` clamps an out-of-range `CurrentPage`; `Modal` omits `aria-labelledby` when it has no `Title`; `RadioGroup` puts `aria-invalid`/`aria-describedby` on its `<fieldset>`; `ProgressBar` no longer overflows on very large values; `Table` and `MultiCheckbox` allocate per render instead of per row/option (a 50-row table: 519 → 15 allocations).

#### [MODIFY] [components/pagination.go](../../../components/pagination.go)
1. Clamp `currentPage := min(max(p.CurrentPage, 1), p.TotalPages)` (matching `ProgressBar` and `Tabs`).
2. Replace `fmt.Sprintf(p.BaseURL, n)` with `p.pageURL(n)` using `strings.Replace(p.BaseURL, "%d", strconv.Itoa(n), 1)` (safe with percent-encoded URLs like `%20` and empty `BaseURL`, zero `fmt` overhead).
   - **This is an output change, the one exception to "no breaking changes".** Callers who followed `fmt` rules and doubled literal percent signs (`/q?s=a%%20b&page=%d` to get `%20`) will now get `%%20` in the href, and other verbs (`%03d`, `%v`) stop being substituted. It is accepted as a bug fix: the field's doc promises only a `%d` placeholder, and today an undoubled `%20` corrupts the URL. Update the `BaseURL` comment to say only the first `%d` is replaced and everything else is literal, and call it out in the release notes.

#### [MODIFY] [components/modal.go](../../../components/modal.go)
1. Only emit `"aria-labelledby", id+"-title"` when `m.Title != ""` (avoid dangling ARIA reference).

#### [MODIFY] [components/radio_group.go](../../../components/radio_group.go)
1. Attach `describedByAttrs(r.Name, r.HelpText, r.Error)` to `<fieldset>` when `r.Name != ""` so screen readers link the fieldset to its error/help text consistently with `FormField`, `SelectField`, `TextAreaField`, and `CheckboxField`.

#### [MODIFY] [components/progress_bar.go](../../../components/progress_bar.go)
1. Compute `pct := int(int64(val) * 100 / int64(maxVal))` to prevent integer overflow on large values in 32-bit builds (386, 32-bit ARM). Go's `int` is 64-bit on wasm, so the playground was never affected; the change is harmless everywhere.

#### [MODIFY] [components/table.go](../../../components/table.go)
1. Pre-size `cols := make([]Column, len(t.Headers))` when building from `Headers`.
2. Precompute `colAttrs := make([][]string, len(cols))` once before rendering `TBody`/`TFoot` instead of calling `cellAttrs` per cell (eliminates `rows × cols` slice + string allocations).
3. In `renderCell`, use `strconv.AppendInt` / `strconv.AppendUint` / `strconv.AppendFloat` with a stack `[32]byte` buffer + `b.WriteBytes(...)` for zero-alloc numeric cells.

#### [MODIFY] [components/multi_checkbox.go](../../../components/multi_checkbox.go)
1. Compute `countStr := strconv.Itoa(o.Count)` once per option (instead of twice).
2. Pre-size per-option `attrs := make([]string, 0, 14)` and avoid the inner `b.Wrap` + `"(" + countStr + ")"` concat by writing `b.SpanClass("mcb-count").T("(", countStr, ")")` conditionally.

#### [MODIFY] [components/alert.go](../../../components/alert.go)
1. Replace `fmt.Sprintf("alert alert-%s", alertType)` with `"alert alert-" + string(alertType)` (drops `"fmt"` import).

---

### New & Updated Tests

#### [MODIFY] [element_test.go](../../../element_test.go) & [element_attrs_test.go](../../../element_attrs_test.go)
- `New(nil, "div").R()` / `Element{}.String()` do not panic.
- `b.DivClass("a", "id", "x", "class", "b")` duplicate-class last-wins + `HasAttribute` returns `true` for `"b"` and `false` for `"a"`.
- `b.DivClass("")` emits `class=""` and `HasAttribute("class", "") == true`.
- Single-tag `T()`/`TE()`/`F()` write their text after the tag (output unchanged from today), never write a closing tag, and log a debug concern only when content is non-empty (`b.Br().T()` logs nothing).
- `b.Ele("t", "a", "b")` and `New(s, "t", "a", "b")` still write `ab` verbatim (the `"t"` pseudo-element survives the `arrayAttrs` removal).
- Debug location: with debug on, elements made by `b.Div`, `b.DivClass`, `b.Ele` and `New` record this test file and the calling line as their location.
- `writeEscapedHTML` / `escapeHTMLString` match `html.EscapeString` exactly: a table test plus a `FuzzEscapeHTML` fuzz target (test files may import `html`; only non-test files are staged for the playground).
- Debug mode: element with both odd attribute count AND unwrapped child retains *both* issues, each exactly once; `DebugShow` Markdown tab renders escaped Markdown without raw `<svg>` tags; `DebugShow` does not race with concurrent renders that are adding issues, or with `DebugClear`, under `-race`.

#### [MODIFY] [builder_pool_test.go](../../../builder_pool_test.go) & [component_cached_test.go](../../../component_cached_test.go)
- Oversized builder (> 1 MiB) is dropped by `ReleaseBuilder` instead of retained in the pool.
- `Cached(nil)` does not panic; `Cached` component that panics on first render retries on second render instead of permanently outputting empty bytes.
- `RenderComponents`, `Builder.RenderComps`, and `Builder.HtmlPage` handle `nil` components safely.

#### [NEW] [pretty_html_test.go](../../../pretty_html_test.go)
- Unmatched closing tags (`</div>`, `<div></div></div>`, `</br>`) do not panic.
- Quoted `>` in attribute (`<div title="a > b"><p>hi</p></div>`).
- `<script>` and `<style>` with `<` / `>` preserved verbatim.
- `<pre>` and `<textarea>` whitespace preserved.
- `<!-- a > b -->` comments and self-closing `<svg><path d="M0 0"/></svg>` tags preserve indentation.

#### [MODIFY] Component tests (`pagination_test.go`, `modal_test.go`, `form_controls_test.go`, `table_test.go`, `button_badge_progress_test.go`)
- `Pagination` with percent-encoded `BaseURL`, empty `BaseURL`, and out-of-range `CurrentPage` (`0`, `99`).
- `Modal` without `Title` omits `aria-labelledby`.
- `RadioGroup` with `Error`/`HelpText` emits `aria-invalid`/`aria-describedby` on `<fieldset>`.
- `BenchmarkTableRender` in `components/table_test.go` to verify table hot-loop allocation reduction.

---

## Verification Plan

### Automated Tests
1. **Race-enabled unit tests (all packages, skipping sandbox-blocked Chrome test with `-short` and also checking full suite):**
   ```bash
   go test -race -short ./...
   go vet ./...
   ```
2. **Escape analysis verification (confirm attribute slices no longer escape, via `concerns` or the odd-count `Sprintf`):**
   ```bash
   # Expect no output. "leaking param: X to result" is fine (the slice is returned
   # inside the Element); a bare "leaking param: X" means it still goes to the heap.
   go build -gcflags='-m' . 2>&1 | grep -E 'leaking param: (items|attrs|attrPairs)$'
   go build -gcflags='-m' . 2>&1 | grep -E 'items escapes to heap'
   ```
3. **Before/After Benchmarks:**
   ```bash
   go test -run=^$ -bench=. -benchmem -count=3 . ./components
   ```
4. **Build all examples:**
   ```bash
   for d in examples/simple_element_example examples/interfaces examples/form_example examples/using_builder_funcs; do
     (cd "$d" && go build .)
   done
   go build ./examples/builder_pool ./examples/cached_component ./examples/components
   ```
5. **Playground yaegi compatibility check (after Phase 0, and again after each later phase):**
   `playground/wasm` has no tests, so `go test ./...` there passes even while the playground is broken. Run every snippet through the native runner instead; any `"error"` in the JSON output is a failure:
   ```bash
   ./playground/build.sh stage
   (cd playground/wasm && for s in snippets/*/main.go; do
     out=$(go run . "$s"); case "$out" in *'"error"'*) echo "FAIL $s: $out";; esac
   done)
   ./playground/build.sh          # rebuild ele.wasm once all snippets pass
   ```
   This also enforces the `elementCompat` rules (no `//go:embed`, `clear`, `min`, `max` in non-debug root files; `element_debug.go` patterns intact), and it catches any stdlib import missing from `gen.sh`.

### Manual Verification
- Inspect benchmark deltas (`benchstat` or side-by-side table) in the walkthrough to confirm expected allocation and latency drops.
  - **Done 2026-12-17:** each phase's note has its before/after table, and the Status section at the top compares the final code with the original baselines on the same CPU.
- Inspect `DebugShow()` HTML & Markdown tab output to confirm deterministic sorting and clean Markdown rendering.
  - **Done 2026-12-17.** A scratch program recorded every kind of concern: an unclosed tag, odd attribute counts (one with a `|` in a value), an unwrapped child containing `<script>alert(1)</script> a|b`, a child with a newline, and text on a void tag. Two consecutive `DebugShow()` calls returned byte-identical HTML. The terminal table, the HTML table and the Markdown tab list the same concerns in the same (key) order. Headless-Chrome screenshots of both tabs showed the following:
    - The HTML view shows the script as text. The page has no raw `<script>alert` and two escaped copies (table and Markdown `<pre>`).
    - The Markdown tab is plain Markdown with no `<svg>` or HTML. Pipes are escaped (`a\|b`) and the newline is collapsed, so every row stays one table row.
    - Every location names the caller's file and line.

    Cosmetic only, not raised: in the HTML view the closing `)` after the location's copy icon wraps onto its own line.
