# Element Reliability & Performance Improvement Plan

## Goal Description

Improve **reliability** (eliminating panics, concurrency races, memory leaks, and ARIA/URL edge-case bugs) and **rendering performance** (eliminating ~80–95% of heap allocations on pooled renders and removing the single largest CPU bottleneck) across the `element` core library and `components/` package — with **zero breaking changes** to the public API and full **yaegi WASM playground compatibility**.

### Measured Baselines (Apple M1 Pro, `go test -bench=. -benchmem`)

| Benchmark | Current ns/op | Current B/op | Current allocs/op | Target allocs/op |
|---|---:|---:|---:|---:|
| `BenchmarkDivRenderPooled` | 425 | 448 | 7 | 1 (`b.String()`) |
| `BenchmarkBuilderLargePagePooled` | 4,827 | 3,506 | 62 | 1 (`b.String()`) |
| `BenchmarkComponent` | 861 | 672 | 13 | 1 (`b.String()`) |
| `BenchmarkBuilderAllocation` | 742 | 728 | 13 | ≤ 5 |
| `BenchmarkAttrValueNoQuote` | 308 | 520 | 7 | ≤ 4 |

Profiling (`pprof` + `go build -gcflags='-m'`) established three root causes behind current overhead:
1. **`normalizeAttrPairs` accounts for 79.2% of all allocated objects**, allocating a `[]string` slice on every element even with zero attributes, while flow-insensitive escape analysis on `concerns.UpsertConcern(..., el)` forces caller variadic `attrs...` slices onto the heap.
2. **`Element` is 144 bytes (18 words)** due to always-carried debug fields and a dead `arrayAttrs` slice, forcing stack spills on every `New`/`R`/`T`/`TE`/`F` call instead of passing in registers.
3. **`IsSingleTag()` performs a runtime map hash lookup (`mapaccess2_faststr`) twice per element**, consuming ~16% of active rendering CPU.

---

## User Review Required

> [!IMPORTANT]
> **Two small API/compatibility decisions to confirm before execution:**
>
> 1. **`Builder.WriteTo(w io.Writer)` & `Builder.Grow(n int)`:**
>    - Adding `Grow(n int)` and `Len() int` needs no new imports.
>    - Adding `WriteTo(w io.Writer) (int64, error)` adds an `"io"` import to `builder.go`, which also requires adding `io` to [playground/wasm/symbols/gen.sh](file:///Users/RAllison3/projs/go/element/playground/wasm/symbols/gen.sh) and regenerating the playground symbol table (small WASM binary growth).
>    - **Recommendation:** Include `Grow(n int)` and `Len() int` now; include `WriteTo(w io.Writer)` only if you want `io` added to playground symbols (otherwise skip `WriteTo` for this pass).
>
> 2. **Single-tag `.T()` / `.TE()` / `.F()` behavior:**
>    - Currently, `b.Br().T("oops")` writes `<br>oops` to the buffer *before* `el.R(nil)` checks `IsSingleTag()`, and `b.Br().T()` (0 args) falsely logs a 1-child debug concern.
>    - Under this plan, `.T()` / `.TE()` / `.F()` check `IsSingleTag()` first (matching `.R()`), writing nothing and logging a debug concern only when content arguments are actually passed. No existing tests call `.T()`/`.TE()`/`.F()` on void tags.

---

## Open Questions

> [!NOTE]
> - Should we include `Builder.WriteTo(w io.Writer)` (and update `playground/wasm/symbols/gen.sh` with `io`), or stick strictly to zero new stdlib imports (`Grow` + `Len` only)?
> - Should we re-stage/rebuild `playground/ele.wasm` via `playground/build.sh` as part of this task, or only verify native `go test` across `.`, `./components`, and `./examples/...`?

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

Changes are grouped into **4 independent, logically ordered phases** so each phase can be verified and benchmarked cleanly.

---

### Phase 1: Core Element Layout, Zero-Alloc Fast Path & Single-Tag Switch

#### [MODIFY] [element.go](file:///Users/RAllison3/projs/go/element/element.go)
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
   - Drop dead `arrayAttrs` field (only ever used by `Text()` and `New(s, "t", ...)`).
   - Move `details()` / `detailsHtml()` onto `*debugInfo`.
   - `New(s, el, attrs...)` delegates to `newElement(...)` while keeping exact `serr.FrameLevels.FrameLevel3` caller attribution when called via `(*Builder).*` methods (capture `serr.FunctionName`/`FunctionLoc` at the same stack depth in `newElement` and `newElementWithClass`).
3. **Add `newElementWithClass(s *bytes.Buffer, el, class string, debug bool, attrs []string) Element`:**
   - Fast path (`!debug`, no `"class"` key in `attrs`, no duplicate keys in `attrs`): sets `e.hasClass = true`, `e.class = class`, `e.attrPairs = attrs` (0 heap allocations!).
   - Fallback (`"class"` overridden in `attrs`, duplicate keys, or `debug`): builds normalized `pairs` starting with `"class", class` and upserting remaining pairs so duplicate last-wins at first position is preserved identically.
   - Update `writeOpeningTag()` and `HasAttribute(key, value)` to inspect `el.hasClass`/`el.class` before `el.attrPairs`.
4. **Nil-safe `close()` and direct `Text()`, `T()`, `TE()`, `F()`:**
   - Guard `if el.sb != nil` in `close()`.
   - `Text(s, texts...)`: write `texts` directly to `s` without constructing an `Element`.
   - `Element.T(texts...)`: check `IsSingleTag()` first, write `texts` straight to `el.sb`, call `el.close()`, and update `concernClosedTag` only if `el.dbg != nil` (eliminates 2 atomic loads and the `[]any{nil}` variadic call to `R`).
   - `Element.TE(texts...)`: same direct path using new zero-alloc `writeEscapedHTML(el.sb, t)` helper (matching `html.EscapeString` byte-for-byte for `&`, `<`, `>`, `"`, `'`, and removing the `"html"` import from `element.go` for cleaner yaegi compatibility!).
   - `Element.F(format, args...)`: check `IsSingleTag()` first, call `fmt.Fprintf(el.sb, format, args...)` directly (no intermediate `fmt.Sprintf` string allocation), then close.
   - `Element.R(args...)`: check `el.dbg != nil` instead of `IsDebugMode()` (eliminating 2–3 atomic loads per element and respecting silent builders), delegate debug child validation to an unexported helper `checkDebugChildren(args)` that escapes raw unwrapped non-`Element` child values via `escapeHTMLString` so debug output is safe against HTML injection, and remove the redundant `arg.(Element)` assertion on line 178.

#### [MODIFY] [helpers.go](file:///Users/RAllison3/projs/go/element/helpers.go)
1. **Nil-safe `Element.String()` and `Element.S()`:** return `""` if `el.sb == nil`.
2. **Zero-alloc `normalizeAttrPairs` fast path:**
   - Accept `dbg *debugInfo` instead of value-copied `Element` (fixing the lost odd-attribute issue bug!).
   - When `!debug`:
     - `len(items) == 0` → return `nil` (0 allocs).
     - `len(items) == 2` → return `items` (0 allocs).
     - `len(items) >= 4 && !hasDuplicateAttrKey(items)` → return `items` (0 allocs).
     - Otherwise allocate and deduplicate with `upsertPair`.
   - When `debug`: allocate `len(items)+2`, deduplicate, append `"data-ele-id", dbg.id`.
3. **Add `writeEscapedHTML(sb *bytes.Buffer, s string)` and `escapeHTMLString(s string) string`** (zero-alloc buffer writer for `TE`, plus string form for debug HTML escaping).
4. **Update `IsSingleTag()`** to call `isSingleTag(el.name)` (`switch` statement).
5. **Simplify `genRandomId`** to use `base64.RawURLEncoding.EncodeToString` (eliminates `strings.TrimRight(b64, "=")`).

#### [MODIFY] [builder_elements.go](file:///Users/RAllison3/projs/go/element/builder_elements.go)
1. **`(*Builder).Html`:** Replace `b.Text("<!DOCTYPE html>")` (which allocates through the `textFunc` closure field) with `b.s.WriteString("<!DOCTYPE html>")`.
2. Route builder element methods through `newElement(b.s, "<tag>", !b.noDebug && IsDebugMode(), attrPairs)` so silent builders (`DebugShow`) never touch global `debugMode` and frame depth stays `FrameLevel3`.

#### [MODIFY] [builder_elements_with_class.go](file:///Users/RAllison3/projs/go/element/builder_elements_with_class.go)
1. Replace `New(b.s, "<tag>", append([]string{"class", class}, attrPairs...)...)` across all `*Class` methods with `newElementWithClass(b.s, "<tag>", class, !b.noDebug && IsDebugMode(), attrPairs)`.
   - Eliminates 2–3 heap allocations per `*Class` call while preserving exact attribute order, duplicate-key last-wins, `HasAttribute`, and `FrameLevel3` debug locations.

---

### Phase 2: Builder, Pool, Component & Debug Mode Reliability

#### [MODIFY] [builder.go](file:///Users/RAllison3/projs/go/element/builder.go)
1. Embed `buf bytes.Buffer` by value inside `Builder` and point `b.s = &b.buf` (after `b.buf.Grow(256)`), removing 1 heap allocation per `NewBuilder()`.
2. Add unexported `noDebug bool` field and `newSilentBuilder() *Builder` helper for `DebugShow()`.
3. Add `Len() int` and `Grow(n int)` convenience methods on `*Builder` (and `WriteTo(w io.Writer) (int64, error)` if approved in User Review).

#### [MODIFY] [builder_funcs.go](file:///Users/RAllison3/projs/go/element/builder_funcs.go)
1. **`Builder.F`:** Use `fmt.Fprintf(b.s, format, args...)` directly instead of `b.WriteString(fmt.Sprintf(...))`.
2. **`Builder.TE`:** Use `writeEscapedHTML(b.s, str)` directly instead of `b.WriteString(html.EscapeString(str))` (0 allocs; removes `"html"` import).
3. **Nil-component guards:** Skip `nil` entries in `Builder.RenderComps` and guard `if body != nil` in `Builder.HtmlPage`.

#### [MODIFY] [builder_pool.go](file:///Users/RAllison3/projs/go/element/builder_pool.go)
1. Add `const maxPooledBufferCap = 64 * 1024` (64 KiB).
2. In `ReleaseBuilder(b)`: if `b.s.Cap() > maxPooledBufferCap`, do not return `b` to `builderPool` so GC reclaims oversized buffers.
3. In `AcquireBuilder()`: defensively call `b.Reset()` before returning.

#### [MODIFY] [component.go](file:///Users/RAllison3/projs/go/element/component.go)
1. Guard `if comp != nil` in `RenderComponents`.

#### [MODIFY] [component_cached.go](file:///Users/RAllison3/projs/go/element/component_cached.go)
1. Guard `if c.comp == nil { return }` in `Render`.
2. Replace `sync.Once` with `done atomic.Bool` + `mu sync.Mutex` + `init()` helper using `AcquireBuilder()` + `defer ReleaseBuilder(cb)`:
   - Prevents panic-poisoning (if `c.comp.Render` panics on first call, `done` stays `false` instead of permanently caching empty bytes).
   - Preserves lock-free atomic fast path on steady-state renders.
   - Reuses a pooled builder for the one-time render instead of allocating a fresh `NewBuilder()`.

#### [MODIFY] [element_debug.go](file:///Users/RAllison3/projs/go/element/element_debug.go)
> **Yaegi compatibility preserved:** Keep `_ "embed"`, both `//go:embed assets/debug_table.{js,css}` var declarations, and `\tclear(con.cmap)` verbatim so `playground/wasm/runner/runner.go`'s `elementCompat` continues to match without modification.
1. Store `cmap map[string]*debugInfo` instead of `map[string]Element` — **eliminates the `*bytes.Buffer` memory leak** and prevents `Element.attrPairs`/`sb` escape.
2. In `UpsertConcern`: for `concernOther`, if an entry already exists for `key`, append new issues instead of overwriting (matching the doc comment and preserving odd-attribute + child issues together).
3. In `DebugShow()`:
   - **Remove `debugMode.Store(false)` / `defer debugMode.Store(true)`** — use `newSilentBuilder()` instead! Eliminates all concurrent debug-mode false-positive unclosed-tag races and `DebugShow`/`DebugClear` races.
   - **Deterministic ordering:** Sort `dedupedConcerns` keys with `sort.Strings(keys)` once and iterate `keys` for stdout, Markdown, and HTML views so all three match identically.
   - **Fix Markdown tab & escaping:** Write plain Markdown (`el.details()` instead of `el.detailsHtml()`) using `fmt.Fprintf(&markdownContent, ...)`, and render `<pre id="markdown-content-pre">` with `.TE(...)` instead of `.T(...)`.
   - Escape `el.location` safely inside `detailsHtml()`'s JS string literal (handle `'` and `\`).

---

### Phase 3: `PrettyHTML` Hardening & Performance

#### [MODIFY] [helpers.go](file:///Users/RAllison3/projs/go/element/helpers.go)
Rewrite `PrettyHTML(html string) string` keeping 100% compatibility with existing `TestBuilder_Pretty` assertions while fixing all crash/corruption/perf issues:
1. **Zero-panic depth clamping:** `if depth > 0 { depth-- }` on closing tags, plus `writeIndent(&result, depth)` helper writing from a 32-space constant string (0 allocs, never panics on negative depth).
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

#### [MODIFY] [components/pagination.go](file:///Users/RAllison3/projs/go/element/components/pagination.go)
1. Clamp `currentPage := min(max(p.CurrentPage, 1), p.TotalPages)` (matching `ProgressBar` and `Tabs`).
2. Replace `fmt.Sprintf(p.BaseURL, n)` with `p.pageURL(n)` using `strings.Replace(p.BaseURL, "%d", strconv.Itoa(n), 1)` (safe with percent-encoded URLs like `%20` and empty `BaseURL`, zero `fmt` overhead).

#### [MODIFY] [components/modal.go](file:///Users/RAllison3/projs/go/element/components/modal.go)
1. Only emit `"aria-labelledby", id+"-title"` when `m.Title != ""` (avoid dangling ARIA reference).

#### [MODIFY] [components/radio_group.go](file:///Users/RAllison3/projs/go/element/components/radio_group.go)
1. Attach `describedByAttrs(r.Name, r.HelpText, r.Error)` to `<fieldset>` when `r.Name != ""` so screen readers link the fieldset to its error/help text consistently with `FormField`, `SelectField`, `TextAreaField`, and `CheckboxField`.

#### [MODIFY] [components/progress_bar.go](file:///Users/RAllison3/projs/go/element/components/progress_bar.go)
1. Compute `pct := int(int64(val) * 100 / int64(maxVal))` to prevent 32-bit/WASM integer overflow on large values.

#### [MODIFY] [components/table.go](file:///Users/RAllison3/projs/go/element/components/table.go)
1. Pre-size `cols := make([]Column, len(t.Headers))` when building from `Headers`.
2. Precompute `colAttrs := make([][]string, len(cols))` once before rendering `TBody`/`TFoot` instead of calling `cellAttrs` per cell (eliminates `rows × cols` slice + string allocations).
3. In `renderCell`, use `strconv.AppendInt` / `strconv.AppendUint` / `strconv.AppendFloat` with a stack `[32]byte` buffer + `b.WriteBytes(...)` for zero-alloc numeric cells.

#### [MODIFY] [components/multi_checkbox.go](file:///Users/RAllison3/projs/go/element/components/multi_checkbox.go)
1. Compute `countStr := strconv.Itoa(o.Count)` once per option (instead of twice).
2. Pre-size per-option `attrs := make([]string, 0, 14)` and avoid the inner `b.Wrap` + `"(" + countStr + ")"` concat by writing `b.SpanClass("mcb-count").T("(", countStr, ")")` conditionally.

#### [MODIFY] [components/alert.go](file:///Users/RAllison3/projs/go/element/components/alert.go)
1. Replace `fmt.Sprintf("alert alert-%s", alertType)` with `"alert alert-" + string(alertType)` (drops `"fmt"` import).

---

### New & Updated Tests

#### [MODIFY] [element_test.go](file:///Users/RAllison3/projs/go/element/element_test.go) & [element_attrs_test.go](file:///Users/RAllison3/projs/go/element/element_attrs_test.go)
- `New(nil, "div").R()` / `Element{}.String()` do not panic.
- `b.DivClass("a", "id", "x", "class", "b")` duplicate-class last-wins + `HasAttribute` returns `true` for `"b"` and `false` for `"a"`.
- `b.DivClass("")` emits `class=""` and `HasAttribute("class", "") == true`.
- Single-tag `T()`/`TE()`/`F()` emit no stray text and only log debug concerns when arguments are non-empty.
- Debug mode: element with both odd attribute count AND unwrapped child retains *both* issues; `DebugShow` Markdown tab renders escaped Markdown without raw `<svg>` tags; `DebugShow` does not race with concurrent renders or `DebugClear` under `-race`.

#### [MODIFY] [builder_pool_test.go](file:///Users/RAllison3/projs/go/element/builder_pool_test.go) & [component_cached_test.go](file:///Users/RAllison3/projs/go/element/component_cached_test.go)
- Oversized builder (> 64 KiB) is dropped by `ReleaseBuilder` instead of retained in the pool.
- `Cached(nil)` does not panic; `Cached` component that panics on first render retries on second render instead of permanently outputting empty bytes.
- `RenderComponents`, `Builder.RenderComps`, and `Builder.HtmlPage` handle `nil` components safely.

#### [NEW] [pretty_html_test.go](file:///Users/RAllison3/projs/go/element/pretty_html_test.go)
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
2. **Escape analysis verification (confirm variadic `attrs` no longer escape via `concerns`):**
   ```bash
   go build -gcflags='-m' . 2>&1 | grep -E "(element\.go|helpers\.go|builder_elements_with_class\.go)"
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
5. **Playground yaegi compatibility check:**
   Verify `playground/wasm/runner` `elementCompat` rules pass (no `//go:embed`, `clear`, `min`, `max` in non-debug root files; `element_debug.go` patterns intact; no new unexported stdlib imports in root `element`), and if approved, run `./playground/build.sh stage && (cd playground/wasm && go test ./...)`.

### Manual Verification
- Inspect benchmark deltas (`benchstat` or side-by-side table) in the walkthrough to confirm expected allocation and latency drops.
- Inspect `DebugShow()` HTML & Markdown tab output to confirm deterministic sorting and clean Markdown rendering.
