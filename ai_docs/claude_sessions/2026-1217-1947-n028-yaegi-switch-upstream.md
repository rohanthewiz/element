# N-028: the yaegi switch bug, reported upstream

**Session:** `880e7b35-d900-4bdc-bfb3-561c398707ae`
**Date:** 2026-12-17
**Repo:** `~/projs/go/element` (branch `master`)
**Previous:** `2026-1217-1904-n012-attribute-escaping-affordance`

Filed as **https://github.com/traefik/yaegi/issues/1789**, with a cause, a fix,
and a regression test. All of the investigation happened in the scratchpad: the
repo changes are only a next-list update and two comments that point at the
issue.

## What happened

1. **Repro on the pinned version.** A scratch module that runs a file through
   `interp.New` + `stdlib.Symbols`, at the playground's pin
   (`v0.16.2-0.20260209085605-fcb76d1ece0c`). `switch { case a, b: }` with
   `a=false, b=true` printed `default`, while the compiled program printed
   `taken`. Eight variants all fail the same way: three expressions,
   constants (`case false, true:`), calls, comparisons, an init statement
   (`switch x := 3; {…}`), and no `default` (no branch taken). The one that
   works is `switch true { case a, c: }`. It is a tagged switch, so it takes
   the other code path.

2. **Still on master.** `go get …@master` resolved to v0.16.3, and v0.16.3 is
   master HEAD (`e622b4e3a12c`, tagged 2026-11-05). Same failures.

3. **yaegi v2 exists and is correct.** Tags v2.0.0–v2.0.2 (Nov 27 – Dec 9)
   come from a rewrite on branch `v2`, module `github.com/traefik/yaegi/v2`.
   It uses go/parser and go/types, an SSA form, and a bytecode VM, and it
   has no `interp` package. I built its CLI
   (`go install …/v2/cmd/yaegi@v2.0.2`), and every variant matches `go run`,
   in both the default mode and `-aot`. Its README calls v2 experimental:
   v0 stays on `master` and is still Traefik's default runtime, and v0 still
   gets fixes (v0.16.3 shipped interp fixes in November). So a v0 report is
   still worth filing. Raised N-034 to try v2 in the playground.

4. **No duplicate.** I searched the yaegi issues for switch topics. Closed
   #1126 and #1368 are about `switch true {…}` evaluation (2021–22), #537
   about a tagged switch on a call. None covers multi-expression cases in a
   tagless switch.

5. **Cause.** `ast.go`: a `*ast.SwitchStmt` with `Tag == nil` becomes a
   `switchIfStmt` node ("like an if-else chain"). In the `switchIfStmt` case
   of `cfg.go` (L2154–2162 at v0.16.3), the clause wiring takes
   `cond := c.child[0]`, sets `cond.tnext = body.start`, and sets `fnext` to
   the next clause. A `caseClause`'s children are `[expr1, …, exprN, body]`,
   so `expr2…exprN` are never wired in. This is worse than "takes no branch":
   when the first expression is false, control goes on to the *next clause*.
   So `switch { case a, b: …; case b: … }` runs the second clause.

6. **Fix (local, in a scratch copy of v0.16.3).** Chain the clause's
   conditions from last to first: each `cond.tnext = body.start`, each
   `setFNext(cond, next)`, then `next = cond.start`. The first `next` is the
   next clause's start (or the switch node for the last clause), and
   `c.start = conds[0].start`. With it, every variant matches `go run`. So
   does an order and short-circuit check: `v(name, r)` appends to a trace.
   For `case v("a",false), v("b",true), v("c",true)` the trace is `[a b]`.
   `fallthrough` into a multi-expression clause also matches. Added
   `_test/switch41.go` in yaegi's `// Output:` format. It fails unpatched
   (`default` / `default [a c]`) and passes patched.

7. **yaegi's own suite, patched vs unpatched.** On Go 1.26.1 the unpatched
   tree already fails in `cmd/yaegi` (`TestYaegiCmdCancel`), `example/pkg`,
   `extract` (`TestPackages`), and in `interp`: `Test_previousRoot`,
   `TestNoGoFiles`, 17 `TestFile` entries (composite6, d3, import3, …),
   `TestInterpConsistencyBuild`, and `TestInterpErrorConsistency`. These
   depend on the environment and the toolchain. On the first `./...` run the
   patched `interp` hit the 10-minute timeout, while unpatched finished in
   312 s. A wiring bug could cause an infinite loop, so I didn't file yet. I
   reran only `interp` with `-v -timeout 40m`, unpatched then patched, one
   after the other. Both runs gave **the same 39 failing entries** and no
   timeout. Unpatched took 590 s this time, patched 237 s, so the earlier
   timeout was load. All 43 `TestFile/switch*` pass patched, including
   switch41.

8. **Filed** (user's go-ahead, via `gh` as the user's account). The body uses
   the bug template's sections: sample, expected, got, version, and
   additional notes. The notes cover scope, unaffected forms, v2 being
   correct, the cause with a permalink, the exact `git diff` of the fix, the
   regression test, and one sentence on the suite comparison. It doesn't
   offer a PR, which is the user's call.

## Repo changes

- `yaegi_compat_test.go`: the pitfall's doc comment cites traefik/yaegi#1789,
  says the bug is present in v0.16.3 and fixed in v2, and says the check can
  go once the playground pins a yaegi with the fix.
- `pretty_html.go`: `isTagStart`'s comment cites the issue.
- `ai_docs/todo/next-list.md`: N-028 closed; N-034 raised (end of Open);
  Next ID → N-035.

## Verification

- `gofmt -l .` clean, `go vet ./...` clean, `go test -race ./...` green.
- The issue was checked after filing through the API: open, by the user's
  account, body 3425 chars.
- The scratch work stays in the session scratchpad, outside the repo. It
  includes the patched yaegi tree, its diff, and the test logs.

## Lessons

- **Check upstream's version line before a "still on master" claim.** Here
  `@master` and `@latest` on the v0 module path both resolve to v0.16.3. The
  newer v2 line can only be seen through the tags or the `/v2` module path.
- **Compare a fork's test suite with an unpatched baseline, not with
  "green".** This suite isn't green in this environment. Only a test-by-test
  diff between unpatched and patched runs showed that the patch added
  nothing. Run the two one after the other: run side by side, the timing
  noise looked like a hang.

## Next

Closed: N-028. Declined: None. Raised: N-034. Deferred: None.
Promoted: None. Moved: None. Updated: None.
Full list: `ai_docs/todo/next-list.md`.
