# /work-next-list run, part 4: N-007, N-006 (playground links), N-005 (error line marker)

**Session:** `1ac939a5-6512-49f2-92f6-12d9573c988c`
**Date:** 2026-12-17
**Repo:** `~/projs/go/element` (branch `master`)
**Previous:** `2026-1217-1725-n024-n027-debug-locations-pretty-inline`

## What happened

1. **N-007 + N-006** (`d65339f`, one commit because they share the router),
   all in `index.html`:
   - `route(hash)` runs at load, after the localStorage tab restore, and on
     `hashchange`. Routes are `#tut/<id>`, `#tutorial`, `#z=` and `#src=`.
   - The page keeps the hash current with `history.replaceState`, which
     fires no hashchange and adds no history entries. Opening a lesson
     writes `#tut/<id>`, but only while the tutorial tab is showing, so
     building the tutorial on boot can't replace a program link. The
     Playground tab clears the hash unless a program link is showing.
   - `tutorial.js` `init(opts)` takes `{lessonId, onOpen}` and returns
     `openId` and `current`. The tutorial never touches the URL.
   - The **share** button encodes the source as UTF-8, compresses it with
     `CompressionStream('deflate-raw')` and writes `#z=<base64url>`, then
     copies the link. An 86-char program gave a 148-char URL. `#src=` is
     the uncompressed fallback.
   - `fromLink` keeps a linked program from overwriting the reader's
     `go-ele-src` draft until they edit. Editing, picking an example or
     "open in playground" all call `leaveLink()`, which drops the hash.
   - A corrupt link shows "This link does not hold a readable program".
2. **N-005** (`c4696bc`): `eleHi.errorMark(ta)` in `highlight.js`. It's a
   `.errline` element inserted first in the `.editor`, behind the
   transparent textarea and the overlay, and it works with highlighting off.
   It's positioned from the textarea's computed `paddingTop`/`lineHeight`
   and scroll offset, follows scrolling, and clears on input. Both run
   loops call it with `r.line` or 0. It marks the line only: placing the
   column would need tab-aware character widths.

Verified in headless Chrome (playwright-core in the scratchpad) against
`playground/serve` on 127.0.0.1:8099:

- Router: deep link, next-lesson hash, typed hashchange, tab hashes,
  unknown id, share round trip with Unicode, clipboard, draft preserved,
  edit clears the link, corrupt `#z=`, a plain `#src=` link. The only FAIL
  came from a wrong regex in the test itself (the `lists` lesson's nav
  label is "Slices & ForEach").
- Error marker: the band sits within 0.5px of line 6 for a 6:14 error,
  typing, a clean run and a lesson reset clear it, and there were no page
  errors.
- Screenshots of the header (dark at 1200px, light at 480px) and of the
  marker looked right.
- `check.js --no-wasm` passes.

## Next

Closed: N-007, N-006, N-005. Declined: None. Raised: None.
Deferred: None. Promoted: None. Moved: None.
Updated: None. Full list: `ai_docs/todo/next-list.md`.
