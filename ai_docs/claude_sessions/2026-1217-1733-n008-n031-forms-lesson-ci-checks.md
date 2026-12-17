# /work-next-list run, part 5 (final): N-008 forms lesson, N-031 playground checks in CI

**Session:** `1ac939a5-6512-49f2-92f6-12d9573c988c`
**Date:** 2026-12-17
**Repo:** `~/projs/go/element` (branch `master`)
**Previous:** `2026-1217-1729-n007-n006-n005-playground-links-error-mark`

## What happened

1. **N-008** (`268063f`): a new `forms` lesson in `tutorial.js`, inserted
   after `uikit` as lesson 11 of 15.
   - It covers `FormField`, `TextAreaField`, `SelectField`, `CheckboxField`
   and `RadioGroup`, and their shared fields: `Required`, `HelpText` →
   `aria-describedby`, `Error` → `has-error`/`aria-invalid`, `Attrs`,
   `Selected`, `ID`. A tip says label, help and error text are not escaped
   (component escaping is still Roadmap N-004).
   - The starter is a signup form. The task is to add a checked "Remember
   me" `CheckboxField`, and the check is a regex on
   `type="checkbox" … name="remember" … checked`.
   - Inserting mid-list shifts a reader's stored `go-ele-tut-cur` index by
   one past lesson 10. Completion is stored by id, so it's unaffected.
   - `playground/README.md` now says 15 lessons.
   - Verified: `check.js` passes all phases. In headless Chrome, `#tut/forms`
   shows "○ not yet" for the starter and "✓ task complete" for the
   solution, and the preview looked right in a screenshot. The prose
   snippet's comments were shortened to fit the column.
2. **N-031** (`22e0a43`, raised in part 1): `check.js --no-build` skips
   `build.sh`. The Pages workflow now runs `actions/setup-node@v4` (Node 22)
   and `node playground/check/check.js --no-build` after "Build playground"
   and before the upload, so a failing check stops the deploy. Run
   `50183914702` was green on every step: 41 programs (8 snippets, 29 lesson
   starters/solutions, 4 extras) passed and the site deployed.

## Whole run (parts 1–5)

- Closed: N-019, N-022, N-014, N-020, N-023, N-025, N-032, N-029, N-024,
  N-027, N-007, N-006, N-005, N-008, N-031.
- Raised and closed in the same run: N-031 and N-032.
- Open and needing the user:
  - N-009: weigh gofmt-on-save against the wasm size cost.
  - N-012: contingent; revisit only if quote-only escaping proves
    insufficient.
  - N-028: filing the yaegi issue upstream is outward-facing.
- Validate is empty.
- Environment note: the local staticcheck (v0.6.1, built with go1.24)
  can't load go1.26's stdlib. Reinstalling it with go1.26 fixes the "VCS
  status" error.

## Next

Closed: N-008, N-031. Declined: None. Raised: None.
Deferred: None. Promoted: None. Moved: None.
Updated: None. Full list: `ai_docs/todo/next-list.md`.
