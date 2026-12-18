# N-012: the attribute counterpart of TE

**Session:** `880e7b35-d900-4bdc-bfb3-561c398707ae`
**Date:** 2026-12-17
**Repo:** `~/projs/go/element` (branch `master`)
**Previous:** `2026-1217-1754-n009-playground-gofmt`

## What happened

1. **The premise was contingent, and it had fired.** N-012 said "revisit only
   if the quote-only escaping proves insufficient." `MultiCheckbox` had already
   found it insufficient: it wraps `Value` and `Title` in `html.EscapeString`,
   with a comment saying quote-only escaping is "not enough for a value like
   `a&amp` to survive the round trip unchanged." So the item was worked rather
   than skipped as contingent.

2. **Insufficient for fidelity, not for safety.** The double quote is the only
   character that ends a double-quoted attribute value, so `writeAttrValue`
   already prevents breakout. Full HTML escaping adds no safety there (it does
   nothing for `javascript:` URLs or inline handlers either, because the
   browser decodes entities before the URL or JS parser sees the value). What
   it adds is fidelity. Checked in headless Chrome with `--dump-dom` and a
   script that reports `input.value`:
   - raw `value="Tom &amp; Jerry, a &lt; b, &copy; 2026, ?x=1&copy=2"` gives
     `Tom & Jerry, a < b, © 2026, ?x=1&copy=2`. Entities in the data are
     decoded. The unterminated `&copy=` is left alone by the legacy attribute
     rule.
   - the same value through `html.EscapeString` comes back exactly.

3. **Decision: no new API.** `html.EscapeString` on the value is the
   affordance:
   - Attributes are plain `...string` pairs, so an "escaped attribute" helper
     could only be a string-to-string function. That is `html.EscapeString`
     renamed, which `2026-0817` already rejected for content.
   - Escaping at write time (to save the allocation) would need a per-value
     flag. The pairs cannot carry one without a key-naming convention or a
     second, typed attribute API. A post-hoc `el.AttrE(k, v)` cannot work
     either, because the opening tag is written when the element is created.
     Rewinding the buffer to insert before `>` is the kind of "weird rule" the
     library avoids.
   - `html.EscapeString` composes with `writeAttrValue` (it leaves no `"` for
     it to escape twice). Measured with `testing.AllocsPerRun`: 0 allocations
     for a plain value, 1 when something is escaped.
   - Changing the default (encoding `&`) is N-013, already declined.

4. **Made it discoverable**, since the gap was in what people are told:
   - `element.go`: `writeAttrValue`'s doc gains "when to want it" (the
     decoding examples and the `html.EscapeString` pattern) and why there is
     no library helper. `Element.TE` notes that it covers content only and
     points to `html.EscapeString` for attribute values. `Builder.TE` already
     defers to `Element.TE`.
   - README, *Escaping untrusted text*: a new bullet, "Attribute values that
     hold data", with an example.
   - `ai_docs/ARCHITECTURE.md`: a paragraph after the termination table.
   - `playground/tutorial.js`, three tips. Two were stale and one was
     inaccurate:
     - *attributes*: it said "There is no attribute escaping or validation …
       quote-free strings only", which has been false since `2026-0817`. It now
       describes the quote escaping and the `html.EscapeString` pattern.
     - *text*: it said "element does not escape text" and never mentioned
       `TE`, which no lesson taught. It now says `T` and `F` do not escape, and
       recommends `TE` (or `b.TE`) for outside data, with
       `TE(fmt.Sprintf(…))` for formatted text.
     - *forms*: it said "Attribute values such as `Value` are quoted safely",
       but `TextAreaField.Value` is raw content, not an attribute. It now
       separates the two and recommends `html.EscapeString` for user data.

5. **Test.** `TestHTMLEscapedAttributeValueSurvivesDecoding` in
   `escaping_test.go` uses `html.UnescapeString` as a stand-in for the
   browser's attribute decoding (identical for `;`-terminated references, the
   only kind used). It pins both halves: the raw value decodes lossily to
   `Tom & Jerry, a < b, © "quoted"`, and the `html.EscapeString`'d value comes
   back exactly.

6. **Found along the way, folded into N-004** (component escaping, Roadmap)
   rather than fixed here, because escape-by-default in components is the
   dedicated decision N-004 reserves:
   - `TextAreaField.Value` goes through `T`, so a `</textarea>` in it ends the
     element (injection, not just fidelity).
   - `FormField.Value`, `CheckboxField.Value`, and the select and radio option
     values get only the quote escaping.

## Verification

- `gofmt -l .` is empty. `go vet ./...` is clean. `go test -race ./...` is
  green, including the new test.
- `node playground/check/check.js --no-wasm`: all 41 programs pass (native,
  gofmt and compiled phases). Only prose changed in `tutorial.js`.
- The three tips rendered in headless Chrome (lesson prose pulled from
  `tutorial.js` in Node). Their `textContent` reads as intended: `&#34;`,
  `Tom &amp; Jerry` and `Tom & Jerry` are shown literally where meant.
- staticcheck still fails with "error obtaining VCS status". This is the
  environment issue recorded in N-032 (binary built with go1.24), not this
  change.

Committed and pushed as `b2d4c52`.

## Next

Closed: None. Declined: N-012 (no escaped-attribute API; the docs, tutorial
and test landed). Raised: None. Deferred: None. Promoted: None. Moved: None.
Updated: N-004 (the form components' `Value` gap).
Full list: `ai_docs/todo/next-list.md`.
