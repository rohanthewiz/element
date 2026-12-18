#!/usr/bin/env node
// Playground verification harness: runs every program the playground ships
// (examples-menu snippets, each tutorial lesson's starter and solution, and
// the extra programs in ./testdata/extras) through every way the playground can run
// them, and checks the results agree.
//
//   node playground/check/check.js            # all phases (builds ele.wasm)
//   node playground/check/check.js --no-wasm  # skip the wasm build and phase
//   node playground/check/check.js -v         # list every program checked
//   node playground/check/check.js --no-build # use the ele.wasm and srcfs
//                                             # already built (CI builds first)
//
// Exit status 0 when every check passes, 1 otherwise. Needs Go and Node 18+
// (Node 22 tested); no npm packages.
//
// Phases
//
//   build     playground/build.sh (full, or `stage` with --no-wasm), then the
//             native runner: `go build` of playground/wasm into a temp dir.
//             The runner is the same yaegi interpreter as ele.wasm, as a CLI
//             that prints eleGo.run's JSON.
//
//   native    every program through the native runner.
//               snippet / extra       must run without error
//               lesson starter        must run, and must NOT pass the
//                                     lesson's check (else the task is moot)
//               lesson solution       must run AND pass the check
//             Checks get (html, flat) exactly as tutorial.js's page code
//             builds them: flat = html with whitespace runs collapsed.
//
//   gofmt     every program through the native runner's -fmt (go/format,
//             what the page's fmt button and Cmd/Ctrl+S use): each must
//             already be gofmt-clean, so formatting a starter, solution or
//             example in the page never churns it.
//
//   errors    a few broken programs (inline in this file) through the
//             native runner: each must fail at its expected line:col, with
//             a message that does not repeat the position (the page prints
//             "line L:C — message" and marks line L), and a syntax error
//             must read the same from the run and from -fmt. A panic must
//             mark its function's `func` line, with the expected message
//             and (where it holds no library line) trace.
//
//   compiled  every program compiled with the Go toolchain against the same
//             element checkout, and its stdout compared with the
//             interpreter's html. This is what catches interpreter bugs
//             (a yaegi mis-evaluation yields different HTML, not an error).
//             Programs are written under playground/wasm/.check/ so that
//             module's `replace ../..` resolves element; the dot prefix keeps
//             them out of `./...`, and the folder is removed afterwards.
//
//   wasm      ele.wasm loaded in Node through Go's wasm_exec.js; each program
//             run through eleGo.run and its html AND pretty compared with the
//             native runner's, byte for byte. Same interpreter, different
//             GOOS/GOARCH: this catches js/wasm-only breakage (syscall/js
//             plumbing, the symbols tables, 32-bit int differences).
//             eleGo.fmt is held to the native -fmt output the same way, on
//             each program and on a de-indented copy of it (so the check
//             exercises real reformatting, not only fixed points). The
//             errors phase's broken programs must fail in eleGo.run exactly
//             as natively: same message, line and col (and trace, for a
//             panic).
//
// Normalisation before comparing (debug mode is the only nondeterminism):
//   - debug ids are `<tag>-<8 base64url chars>` (`br-mh0LNdJf`, from
//     genRandomId(6)), random per run. They are replaced with `<tag>-#` .
//     A mask written for a literal `tag-` prefix would miss them.
//   - the debug report orders rows by id, so with ids masked two rows of the
//     same tag may swap between runs; programs that call DebugSet are
//     compared as sorted lines.
//   - compiled vs interpreted only: debug reports name each element's
//     creation function and file:line when compiled, and nothing under the
//     playground runner (which blanks them: the only frame yaegi can see is
//     its own), so those parts are stripped from the compiled output.
'use strict';

const fs = require('fs');
const os = require('os');
const path = require('path');
const { execFileSync, spawnSync } = require('child_process');

const args = new Set(process.argv.slice(2));
const WANT_WASM = !args.has('--no-wasm');
const VERBOSE = args.has('-v') || args.has('--verbose');
const BUILD = !args.has('--no-build');

const PG = path.resolve(__dirname, '..'); // playground/
const WASM_MOD = path.join(PG, 'wasm');   // the playground's Go module

let failures = 0;
const fail = (what, msg) => { failures++; console.log(`FAIL ${what}: ${msg}`); };
const ok = (what) => { if (VERBOSE) console.log(`ok   ${what}`); };
const phase = (name) => console.log(`\n== ${name}`);

// ---------------------------------------------------------------- build ----
phase('build');
if (BUILD) execFileSync('./build.sh', WANT_WASM ? [] : ['stage'], { cwd: PG, stdio: 'inherit' });
else console.log('build.sh skipped (--no-build): using the staged srcfs and ele.wasm as they are');

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'ele-pgcheck-'));
const runnerBin = path.join(tmp, 'runner');
execFileSync('go', ['build', '-o', runnerBin, '.'], { cwd: WASM_MOD, stdio: 'inherit' });

// ------------------------------------------------------------- programs ----
// Each program: { key, src, kind, lesson? }. kind drives the native
// expectations above; key names it in output and as its build directory.
const programs = [];

const examples = JSON.parse(execFileSync(runnerBin, ['-examples'], { encoding: 'utf8' }));
for (const ex of examples) programs.push({ key: `snippet-${ex.name}`, src: ex.source, kind: 'snippet' });

const { LESSONS } = require(path.join(PG, 'tutorial.js'));
for (const l of LESSONS) {
  if (!l.code) continue; // a prose-only lesson (e.g. "next") has nothing to run
  programs.push({ key: `lesson-${l.id}-starter`, src: l.code, kind: 'starter', lesson: l });
  if (l.solution) programs.push({ key: `lesson-${l.id}-solution`, src: l.solution, kind: 'solution', lesson: l });
}

// Under testdata/ so the root module's `./...` skips them: each file is its
// own main package, which would not build as one package.
const extrasDir = path.join(__dirname, 'testdata', 'extras');
for (const f of fs.readdirSync(extrasDir).filter((f) => f.endsWith('.go')).sort()) {
  programs.push({ key: `extra-${path.basename(f, '.go')}`, src: fs.readFileSync(path.join(extrasDir, f), 'utf8'), kind: 'extra' });
}
console.log(`${programs.length} programs: ${examples.length} snippets, ` +
  `${programs.filter((p) => p.lesson).length} lesson starters/solutions, ` +
  `${programs.filter((p) => p.kind === 'extra').length} extras`);

// ------------------------------------------------------------ normalise ----
// See the header for why each mask exists.
const maskIds = (s) => s.replace(/\b([a-z][a-z0-9]*)-[A-Za-z0-9_-]{8}(?![A-Za-z0-9_-])/g, '$1-#');
// The playground runner blanks creation locations (they would all name the
// interpreter's frame; see elementCompat in runner.go), so interpreted
// reports carry the id alone. Compiled reports carry "function (file:line)":
// strip those parts so the two compare equal.
const maskLocations = (s) => s
  // markdown report row: "**div** tag div-# - <function> (<location>) |"
  .replace(/( tag \S+) - .*? \(.*?\) \|/g, '$1 |')
  // details() in the HTML report's Markdown copy: "Element div-# in <function> (<location>)"
  .replace(/(Element [a-z][a-z0-9]*-#) in [^ |]* \([^)|]*\)/g, '$1')
  // HTML report cell: "tag div-#<br>func (<strong>loc</strong> <svg class="copy-icon" …</svg>)"
  .replace(/(tag [^<]+)<br>[^<]*\(<strong>[^<]*<\/strong> <svg class="copy-icon"[\s\S]*?<\/svg>\)/g, '$1');
const usesDebug = (p) => /DebugSet\s*\(/.test(p.src);
const norm = (p, s, { locations = false } = {}) => {
  let out = maskIds(s);
  if (locations) out = maskLocations(out);
  if (usesDebug(p)) out = out.split('\n').sort().join('\n');
  return out;
};

// Shows where two strings first differ, with a little context.
const firstDiff = (a, b) => {
  let i = 0;
  while (i < a.length && i < b.length && a[i] === b[i]) i++;
  const ctx = (s) => JSON.stringify(s.slice(Math.max(0, i - 60), i + 60));
  return `first difference at byte ${i}\n       want ${ctx(a)}\n       got  ${ctx(b)}`;
};

// --------------------------------------------------------------- native ----
phase('native (yaegi, native runner)');
const native = new Map(); // key -> runner result
for (const p of programs) {
  const r = spawnSync(runnerBin, [], { input: p.src, encoding: 'utf8' });
  let res;
  try { res = JSON.parse(r.stdout); } catch { fail(p.key, `runner printed no JSON (exit ${r.status}): ${r.stderr}`); continue; }
  native.set(p.key, res);
  if (res.error) { fail(p.key, `${res.error}${res.line ? ` (line ${res.line}:${res.col})` : ''}`); continue; }
  if (p.lesson && p.lesson.check) {
    const passed = !!p.lesson.check(res.html, res.html.replace(/\s+/g, ' '));
    if (p.kind === 'starter' && passed) { fail(p.key, 'starter already passes the lesson check'); continue; }
    if (p.kind === 'solution' && !passed) { fail(p.key, 'solution does not pass the lesson check'); continue; }
  }
  ok(p.key);
}

// ---------------------------------------------------------------- gofmt ----
phase('gofmt (native runner -fmt)');
const nativeFmt = (src) => {
  const r = spawnSync(runnerBin, ['-fmt'], { input: src, encoding: 'utf8' });
  try { return JSON.parse(r.stdout); } catch { return { error: `runner -fmt printed no JSON (exit ${r.status}): ${r.stderr}` }; }
};
// deindent strips every line's leading whitespace: a cheap way to make a
// program gofmt has to re-indent. Raw strings spanning lines would change
// meaning, but only formatter agreement (native vs wasm) is checked on it.
const deindent = (src) => src.replace(/^[ \t]+/gm, '');
for (const p of programs) {
  const res = nativeFmt(p.src);
  if (res.error) { fail(p.key, `gofmt: ${res.error}${res.line ? ` (line ${res.line}:${res.col})` : ''}`); continue; }
  if (res.src !== p.src) { fail(p.key, `not gofmt-clean (want = shipped, got = formatted)\n       ${firstDiff(p.src, res.src)}`); continue; }
  ok(p.key);
}

// --------------------------------------------------------------- errors ----
phase('errors (broken programs through the native runner)');
// Inline rather than files: a .go file that does not parse would trip
// `gofmt -l .` at the repo root, testdata/ or not.
const BROKEN = [
  { key: 'syntax-missing-paren', line: 6, col: 18, syntax: true,
    src: 'package main\n\nimport "fmt"\n\nfunc main() {\n\tfmt.Println("hi"\n}\n' },
  { key: 'syntax-missing-operand', line: 5, col: 1, syntax: true,
    src: 'package main\n\nfunc main() {\n\tx :=\n}\n' },
  { key: 'type-mismatch', line: 4, col: 17,
    src: 'package main\n\nfunc main() {\n\tvar s string = 1\n\t_ = s\n}\n' },
  // Panics (N-035): yaegi's trace gives each frame's entry, not the line
  // that panicked (traefik/yaegi#1266), so the runner marks the innermost
  // user function's `func` line, skipping library frames, and moves the
  // trace's user frames there too. f panics on line 6; its entry is 4:7.
  { key: 'panic-in-function', line: 3, col: 1, panic: true,
    msg: 'boom (panicked in f; exact line unknown)',
    stderr: '3:1: panic: main.f(...)\n10:1: panic: main.main(...)\n',
    src: 'package main\n\nfunc f(n int) {\n\tm := n + 1\n\tif m > 1 {\n\t\tpanic("boom")\n\t}\n}\n\nfunc main() {\n\tf(1)\n}\n' },
  // A nil *Builder panics inside element.Div. The library frame's line is
  // element's own, so this trace is held only to native = wasm.
  { key: 'panic-in-element', line: 5, col: 1, panic: true,
    msg: 'reflect: call of reflect.Value.Field on zero Value (panicked in element.Div, called from main; exact line unknown)',
    src: 'package main\n\nimport "github.com/rohanthewiz/element"\n\nfunc main() {\n\tvar b *element.Builder\n\tb.Div().R()\n}\n' },
];
// A position left in the message: "6:18: …", or yaegi's "_.go:6:18: …".
const POSITIONED = /^(\S*\.go:)?\d+:\d+: /;
const errKey = (r) => `error ${r.line}:${r.col} ${r.error}`;
const brokenNative = new Map(); // key -> runner result, for the wasm phase
for (const b of BROKEN) {
  const r = spawnSync(runnerBin, [], { input: b.src, encoding: 'utf8' });
  let res;
  try { res = JSON.parse(r.stdout); } catch { fail(b.key, `runner printed no JSON (exit ${r.status}): ${r.stderr}`); continue; }
  brokenNative.set(b.key, res);
  if (!res.error) { fail(b.key, 'ran without an error'); continue; }
  // The editor marks res.line; the page prints "line L:C — <error>".
  if (res.line !== b.line || res.col !== b.col) { fail(b.key, `position ${res.line}:${res.col}, want ${b.line}:${b.col} (${res.error})`); continue; }
  if (POSITIONED.test(res.error)) { fail(b.key, `message repeats the position: ${res.error}`); continue; }
  if (b.msg !== undefined && res.error !== b.msg) { fail(b.key, `message ${JSON.stringify(res.error)}, want ${JSON.stringify(b.msg)}`); continue; }
  if (b.stderr !== undefined && res.stderr !== b.stderr) { fail(b.key, `trace ${JSON.stringify(res.stderr)}, want ${JSON.stringify(b.stderr)}`); continue; }
  // The run and the fmt button parse the same text: a syntax error must
  // mark the same line with the same words from both (N-033).
  if (b.syntax) {
    const f = nativeFmt(b.src);
    if (errKey(f) !== errKey(res)) { fail(b.key, `run and fmt disagree\n       run ${errKey(res)}\n       fmt ${errKey(f)}`); continue; }
  }
  ok(b.key);
}

// ------------------------------------------------------------- compiled ----
phase('compiled (go build vs yaegi)');
const buildRoot = path.join(WASM_MOD, '.check');
fs.rmSync(buildRoot, { recursive: true, force: true });
try {
  const compiled = programs.filter((p) => native.get(p.key) && !native.get(p.key).error);
  for (const p of compiled) {
    fs.mkdirSync(path.join(buildRoot, p.key), { recursive: true });
    fs.writeFileSync(path.join(buildRoot, p.key, 'main.go'), p.src);
  }
  const binDir = path.join(tmp, 'bin') + path.sep;
  fs.mkdirSync(binDir);
  // One `go build` for all of them: a directory -o writes one binary per
  // main package, and the shared compile of element happens once.
  const b = spawnSync('go', ['build', '-o', binDir, ...compiled.map((p) => './.check/' + p.key)],
    { cwd: WASM_MOD, encoding: 'utf8' });
  if (b.status !== 0) {
    fail('go build', b.stderr.trim());
  } else {
    for (const p of compiled) {
      const r = spawnSync(path.join(binDir, p.key), [], { encoding: 'utf8', timeout: 10000 });
      if (r.status !== 0) { fail(p.key, `compiled program exited ${r.status}: ${r.stderr}`); continue; }
      const want = norm(p, r.stdout, { locations: true });
      const got = norm(p, native.get(p.key).html, { locations: true });
      if (want !== got) { fail(p.key, `interpreted output differs from compiled (want = compiled)\n       ${firstDiff(want, got)}`); continue; }
      ok(p.key);
    }
  }
} finally {
  fs.rmSync(buildRoot, { recursive: true, force: true });
}

// ----------------------------------------------------------------- wasm ----
async function wasmPhase() {
  phase('wasm (ele.wasm in Node vs native runner)');
  // wasm_exec.js defines globalThis.Go; it is a script, not a module.
  require(path.join(PG, 'wasm_exec.js'));
  const go = new globalThis.Go();
  // main_js.go calls eleGoReady synchronously from Go's main, before
  // `select {}` parks it. Calling back into Go from inside that callback
  // would re-enter the runtime mid-call, so resolve on the next tick.
  const ready = new Promise((resolve) => { globalThis.eleGoReady = () => setTimeout(resolve, 0); });
  const { instance } = await WebAssembly.instantiate(fs.readFileSync(path.join(PG, 'ele.wasm')), go.importObject);
  go.run(instance); // never resolves: main blocks forever on purpose
  await ready;
  console.log(`eleGo.version = ${globalThis.eleGo.version}`);

  for (const p of programs) {
    const want = native.get(p.key);
    if (!want || want.error) continue; // already reported by the native phase
    const got = globalThis.eleGo.run(p.src);
    if (got.error) { fail(p.key, `wasm: ${got.error}`); continue; }
    let bad = false;
    for (const field of ['html', 'pretty']) {
      const a = norm(p, want[field]);
      const b = norm(p, got[field]);
      if (a !== b) { bad = true; fail(p.key, `wasm ${field} differs from native (want = native)\n       ${firstDiff(a, b)}`); }
    }
    if (!bad) ok(p.key);
  }

  // The broken programs' errors, positions included, against the native
  // runner's (the errors phase already held those to their expectations).
  for (const b of BROKEN) {
    const want = brokenNative.get(b.key);
    if (!want || !want.error) continue; // already reported by the errors phase
    const got = globalThis.eleGo.run(b.src);
    if (errKey(got) !== errKey(want)) fail(b.key, `wasm error differs from native\n       want ${errKey(want)}\n       got  ${errKey(got)}`);
    // A panic's trace is shown under the message: it must match too.
    else if (b.panic && got.stderr !== want.stderr) fail(b.key, `wasm trace differs from native\n       want ${JSON.stringify(want.stderr)}\n       got  ${JSON.stringify(got.stderr)}`);
    else ok(`${b.key} (wasm)`);
  }

  // eleGo.fmt against the native -fmt, on the program as shipped and on a
  // de-indented copy. Errors must agree too (a de-indented raw string can
  // still parse, so most copies format; any that do not must fail alike).
  for (const p of programs) {
    for (const [label, src] of [['fmt', p.src], ['fmt(deindented)', deindent(p.src)]]) {
      const want = nativeFmt(src);
      const got = globalThis.eleGo.fmt(src);
      const a = want.error ? `error ${want.line}:${want.col} ${want.error}` : want.src;
      const b = got.error ? `error ${got.line}:${got.col} ${got.error}` : got.src;
      if (a !== b) fail(p.key, `wasm ${label} differs from native (want = native)\n       ${firstDiff(a, b)}`);
      else ok(`${p.key} ${label}`);
    }
  }
}

(async () => {
  try {
    if (WANT_WASM) await wasmPhase();
    else console.log('\n== wasm: skipped (--no-wasm)');
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
  console.log(failures ? `\n${failures} check(s) failed` : '\nall checks passed');
  // The Go runtime keeps the event loop alive (main never returns): exit.
  process.exit(failures ? 1 : 0);
})().catch((e) => { console.error(e); process.exit(1); });
