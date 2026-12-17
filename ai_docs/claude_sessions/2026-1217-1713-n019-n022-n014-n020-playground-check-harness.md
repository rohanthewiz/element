# /work-next-list run, part 1: N-019, N-022, N-014, N-020 (playground check harness)

**Session:** `1ac939a5-6512-49f2-92f6-12d9573c988c`
**Date:** 2026-12-17
**Repo:** `~/projs/go/element` (branch `master`)
**Previous:** `2026-1217-1353-relia-perf-complete`

## What happened

`/work-next-list` over the whole Open + Validate list. Triage:

- Doable: N-020, N-023, N-014, N-019, N-022, N-025, N-029, N-024, N-027,
  N-007, N-006, N-005, N-008.
- Skipped, needs the user: N-009 (wasm size vs gofmt trade-off, no default
  named), N-012 (contingent on quote-only escaping proving insufficient),
  N-028 (filing an upstream yaegi issue is outward-facing).

Done in this part (one commit each, pushed):

1. **N-019** (`470e9ff`): `go mod tidy` in `playground/wasm`, so `serr` is a
   direct requirement.
2. **N-022** (`c79dc07`): gofmt `examples/form_example/contact_form.go`.
3. **N-014** (`a6edca9`): `TE` in CLAUDE.md (Termination Methods, Element
   Structure) and in the ARCHITECTURE.md termination table, plus a short
   T-vs-TE note.
4. **N-020** (`9ec5748`, `cd965a3`): `playground/check/check.js`, the
   in-repo playground harness (details below).

## The harness (`playground/check/check.js`)

The harness uses Node only, with no npm packages. Phases:

- **build:** runs `build.sh` (or `build.sh stage` with `--no-wasm`), then
  `go build` of the native runner into a temp dir.
- **native:** every snippet (from `runner -examples`), lesson starter and
  solution (`tutorial.js` `LESSONS`), and `check/testdata/extras/*.go`.
  Starters must run but must *not* pass the lesson check. Solutions must
  pass it.
- **compiled:** writes each program to `playground/wasm/.check/<key>/main.go`
  (inside the module, so `replace ../..` resolves element; gitignored and
  removed afterwards), compiles them all with one `go build -o <dir>/`, and
  compares stdout with the yaegi html.
- **wasm:** `require('wasm_exec.js')`, resolves `eleGoReady` via
  `setTimeout(…,0)`, runs `eleGo.run` and compares `html` and `pretty` with
  the native runner's output.
- **Normalisation:** debug ids `<tag>-<8 b64url>` become `<tag>-#`. Debug
  programs are compared as sorted lines, because report rows sort by random
  id. Debug-report locations (markdown and HTML forms) are masked only in
  the compiled-vs-yaegi comparison.

Result: 38 programs (8 snippets, 14 starters, 13 solutions, 3 extras), all
phases pass, about 24 s. Negative test: a temporary extra with
`switch { case a, b: }` (a=false, b=true) printed `default` under yaegi and
`taken` compiled, so the compiled phase caught it. This also confirms N-028's
bug on the pinned yaegi.

Mistake fixed in the same run: the extras first lived in
`playground/check/extras/`, a package of the **root** module with three
`main`s, which broke `go vet ./...` at the root. They moved to
`playground/check/testdata/extras/` (`cd965a3`), which the go tool ignores.
Lesson: anything `.go` placed under `playground/` outside `wasm/` belongs to
the root module.

The local `.claude/skills/verify/SKILL.md` (gitignored) now points to the
harness.

## Next

Closed: N-019, N-022, N-014, N-020. Declined: None. Raised: N-031.
Deferred: None. Promoted: None. Moved: None.
Updated: None. Full list: `ai_docs/todo/next-list.md`.
