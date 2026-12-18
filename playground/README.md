# element playground

A browser playground + interactive tutorial for
[element](https://github.com/rohanthewiz/element): write a Go program on the
left, see the HTML it prints on the right (as highlighted source or a live
preview) — no server, no toolchain, entirely client-side.

Since element's API *is* Go, the playground embeds the
[yaegi](https://github.com/traefik/yaegi) interpreter compiled to
WebAssembly. The element and serr **sources** ship inside the wasm binary and
are interpreted on demand, so what runs in the page is the real library —
generics, components package, debug mode and all.

## Pieces

- `wasm/` — its own Go module (keeps yaegi out of element's dependency tree).
  - `runner/` — builds a virtual GOPATH from embedded element + serr sources
    (staged into `runner/srcfs/` by `build.sh`; two mechanical rewrites make
    `element_debug.go` interpretable: `//go:embed` assets become string
    literals, and the Go 1.21 `clear`/`min`/`max` builtins yaegi lacks get
    shims) and interprets one user program per call with a 5s timeout.
  - `runner/format.go` — `runner.Format`: gofmt via `go/format` (the
    page's **fmt** button and Cmd/Ctrl+S). yaegi already links go/parser
    and go/ast, so this adds only go/printer + go/format: ~3% of the
    binary (+93 KB gzipped).
  - `main_js.go` — the browser API: `eleGo.fmt(src)` → `{src} | {error,
    line, col}`, and `eleGo.run(src)` →
    `{html, pretty, stderr, ms} | {error, line, col}`, `eleGo.examples()`,
    `eleGo.version`. Stdout is the output; `pretty` is the same output
    re-indented with `element.PrettyHTML` (the page's "pretty" checkbox,
    on by default — previews and lesson checks use the raw `html`).
  - `main_native.go` — the same runner as a CLI (`go run ./wasm < prog.go`;
    `-fmt` prints `eleGo.fmt`'s JSON instead of running),
    used by the verification harness.
  - `snippets/*/main.go` — the examples menu; each is a standalone,
    *compilable* main package, so `go build ./...` in `wasm/` keeps the
    examples honest against the real library.
  - `symbols/` — trimmed stdlib symbol extracts for the interpreter
    (regenerate with `symbols/gen.sh`; the full yaegi stdlib would triple
    the binary).
- `index.html` — the page: Playground + Tutorial tabs, overlay editors,
  html/preview output panes, token palettes for dark & light themes.
- `highlight.js` — dependency-free tokenizers (Go, HTML, CSS) + the overlay
  editor. Invariant: highlighted HTML's text content is character-identical
  to the input, so the transparent-textarea overlay stays column-aligned.
- `tutorial.js` — 15 interactive lessons with live checks; lesson data is
  Node-requirable for batch verification.
- `serve/` — tiny static file server for local development.
- `check/` — the verification harness (see *Checks* below); not deployed.

## Keys

In either editor (playground or tutorial bench):

- **Cmd/Ctrl+Enter** runs now (edits also run on a short debounce). A run
  that fails at a known position (a syntax or type error) marks that line
  and prints `line L:C — message`. A panic marks the `func` line of the
  function it panicked in, not the line: yaegi's trace gives only each
  frame's first statement (traefik/yaegi#1266). The message names the
  function (`boom (panicked in f; exact line unknown)`), or the library
  function and the caller (`… (panicked in element.Div, called from main;
  …)`), and the trace's own lines point at the same `func` lines. A program
  that calls `recover` gets no mark: an earlier, recovered panic's frames
  can come first in the trace.
- **Cmd/Ctrl+S** gofmts the visible editor and runs, from anywhere in the
  page (the browser's Save Page is suppressed). The **fmt** buttons do the
  same. A format is one undo step, and the caret stays on the same code. A
  syntax error leaves the text alone and marks the line.
- **Tab** inserts a tab.

## Links

The URL hash picks where the page starts:

- `#tut/<lesson id>` opens that tutorial lesson (ids are in `tutorial.js`;
  the hash follows the lesson as the reader moves on). `#tutorial` opens the
  tutorial at the last lesson viewed.
- `#z=<data>` opens the playground with a shared program. The **share**
  button writes it and copies the link: the UTF-8 source, deflate-raw
  compressed (`CompressionStream`), base64url. `#src=<data>` is the same
  uncompressed. A program opened from a link is not saved over the reader's
  own playground draft until they edit it, and editing drops the hash.

## Build & run locally

```sh
./playground/build.sh          # stages srcfs, builds ele.wasm (~12 MB, ~3 MB gzipped)
go run ./playground/serve      # http://localhost:8080
```

`./playground/build.sh stage` refreshes only the embedded sources — enough
for the native runner: `cd playground/wasm && go run . < prog.go`.

## Checks

```sh
node playground/check/check.js            # build, then every phase below
node playground/check/check.js --no-wasm  # skip the ele.wasm build and phase
node playground/check/check.js -v         # name every program checked
node playground/check/check.js --no-build # reuse the current build (CI)
```

The Pages workflow runs it after building, so a failing check stops the deploy.

Runs every snippet, every lesson's starter and solution, and the programs
in `check/testdata/extras/` (every component, `PrettyHTML` edge cases, escaping):

- **native**: through the native runner. Each one must run; a lesson's
  starter must *not* pass its check and its solution must.
- **compiled**: built with the Go toolchain and compared byte for byte with
  the interpreter's output, which catches yaegi mis-evaluations that
  produce wrong HTML rather than an error.
- **gofmt**: every program must already be gofmt-clean (the native runner's
  `-fmt` returns it unchanged), so pressing fmt never churns shipped code.
- **errors**: a few broken programs, inline in `check.js` (a `.go` file
  that does not parse would trip `gofmt -l .`). Each must fail at its
  expected `line:col` with a message that does not repeat the position, and
  a syntax error must read the same from a run and from `-fmt`. A panic
  must mark its function's `func` line with the expected message (and
  trace, unless it holds a library line).
- **wasm**: `ele.wasm` loaded in Node through `wasm_exec.js`, with `html` and
  `pretty` compared with the native runner's, and `eleGo.fmt` compared with
  `-fmt` on each program and on a de-indented copy of it. The broken
  programs must fail in `eleGo.run` exactly as natively (a panic's trace
  included).

Debug ids (`br-mh0LNdJf`) are masked, and so are debug-report locations
when compiled output is compared with interpreted output. Needs Go and Node 18+,
and no npm packages. Add a program to `check/testdata/extras/` to pin an interpreter
behaviour.

## Deploy

`.github/workflows/pages.yml` builds and publishes to GitHub Pages on pushes
to `master` that touch the library or the playground. One-time setup:
repo **Settings → Pages → Build and deployment → Source: GitHub Actions**.

## Interpreter limits

- yaegi is pinned past v0.16.1 (a named-return bug there zeroed every
  `element.New` result); the pin is in `wasm/go.mod`.
- The Go 1.21+ builtins `min`, `max`, `clear` are unavailable in user code.
- Two forms run silently wrong or fail where compiled Go is fine:
  - A tagless switch with several expressions in one case
    (`switch { case a, b: … }`) skips that case whenever its first
    expression is false, and goes on to the next case or `default`
    ([traefik/yaegi#1789](https://github.com/traefik/yaegi/issues/1789),
    open). Write `case a || b:`.
  - A type parameter that only a function argument fixes is not inferred:
    with `func mapOf[T, U any](s []T, f func(T) U) []U`, `mapOf(xs,
    strconv.Itoa)` fails with `undefined type for U`, and a func literal
    argument infers the wrong type. Instantiate explicitly:
    `mapOf[int, string](xs, strconv.Itoa)`.
- yaegi v2 (a rewrite on go/types and a bytecode VM) has none of the
  language limits above and runs element's sources unmodified, but it
  cannot run in a browser yet: it has no standard library types for
  js/wasm ([traefik/yaegi#1787](https://github.com/traefik/yaegi/issues/1787)).
  N-034 in `ai_docs/todo/next-list.md` records the trial and what moving
  to v2 would take.
- Available stdlib in user programs: bytes, errors, fmt, html, io, math,
  math/rand, path/filepath, regexp, runtime, sort, strconv, strings, sync,
  sync/atomic, time, unicode, unicode/utf8, encoding/base64, encoding/json
  (see `symbols/gen.sh`).
- The same list bounds what the library itself may import: a stdlib package
  element or components imports that is missing from `symbols/gen.sh` still
  builds natively, but every program then fails in the playground with
  `unable to find source related to: "<pkg>"`. `go build`/`go test` cannot
  catch this, so after touching imports, run every snippet:

  ```sh
  ./playground/build.sh stage
  (cd playground/wasm && for s in snippets/*/main.go; do
    out=$(go run . "$s"); case "$out" in *'"error"'*) echo "FAIL $s: $out";; esac
  done)
  ```
- A program runs for at most 5 seconds — runaway loops are cancelled.
