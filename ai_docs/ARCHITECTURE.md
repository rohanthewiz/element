# Element Library Architecture Review

> A deep dive into the architecture of Element, a Go library for programmatic HTML generation.

## Executive Summary

Element is a Go library that generates HTML programmatically without templates. Its core innovation is leveraging Go's natural function execution order (AST) to create an intuitive API that mirrors HTML's tree structure. With 7+ years of production use and ~3,800 lines of code, Element provides a type-safe, high-performance alternative to traditional templating engines.

---

## Core Architecture

### Design Philosophy

1. **Code as Templates** - HTML structure is expressed as Go code, not template strings
2. **Natural Nesting** - Go's function execution order matches HTML's tree structure
3. **Single-Pass Rendering** - HTML written to buffer immediately; no multi-pass compilation
4. **Zero Reflection** - Pure compiled Go for maximum performance
5. **Minimal Surface Area** - Small, focused API that's easy to learn

### The Execution Order Insight

The fundamental insight of Element is that Go's function argument evaluation order naturally creates parent-child relationships:

```go
b.Div().R(           // 1. Opens <div>
    b.P().T("text"), // 2. Opens <p>, renders "text", closes </p>
)                    // 3. Closes </div>

// Result: <div><p>text</p></div>
```

This eliminates the need for template syntax while maintaining readability.

---

## Module Architecture

```
element/
├── Core Layer
│   ├── element.go          - Element struct & rendering logic
│   ├── builder.go          - Builder container & string accumulator
│   ├── component.go        - Component interface for composition
│   └── tags.go             - Single-tag element definitions
│
├── API Layer
│   ├── builder_elements.go           - 84 element creation methods
│   ├── builder_elements_with_class.go - 90+ class convenience methods
│   ├── builder_funcs.go              - Functional helpers (Wrap, HtmlPage)
│   └── element_funcs.go              - Global helpers (ForEach, Vars)
│
├── Support Layer
│   ├── helpers.go          - Utility functions
│   ├── element_debug.go    - Debug system & visual reporting
│   └── assets/             - Embedded CSS/JS for debug UI
│
└── Tests & Examples
    ├── *_test.go           - Comprehensive test coverage
    └── example/            - Integration examples
```

### Layer Responsibilities

| Layer | Purpose | Key Principle |
|-------|---------|---------------|
| **Core** | Element lifecycle and rendering | Minimal, stable foundation |
| **API** | Developer-facing convenience methods | Ergonomic, discoverable |
| **Support** | Debug tools and utilities | Optional, non-intrusive |

---

## Core Components

### Element Struct

The `Element` struct represents an HTML element during construction:

```go
type Element struct {
    sb        *bytes.Buffer // Reference to builder's buffer
    name      string        // Tag name (div, p, span, etc.)
    attrPairs []string      // Key/value pairs, insertion order
    class     string        // Class from a *Class method (written first when hasClass)
    dbg       *debugInfo    // nil unless created in debug mode
    hasClass  bool
}
```

80 bytes on 64-bit platforms. Elements are passed by value at every call, so
everything only debug mode needs (id, function, location, issues) sits behind
the one `dbg` pointer.

**Lifecycle:**
1. `newElement()` / `newElementWithClass()` - Creates element, writes opening tag immediately.
   Every builder method, `b.Ele` and `New` call one of these directly (one frame deep;
   debug locations rely on that, see `debugCallerFrame`).
2. Attributes written as part of opening tag
3. Children rendered via termination methods
4. `R()`/`T()`/`TE()`/`F()` - Writes closing tag

**Zero-allocation rendering:** `attrPairs` aliases the caller's variadic slice
when it needs no normalizing (even count, no duplicate keys, not debug mode),
so that slice stays on the caller's stack and a rendered element costs no heap
allocation. That holds only while nothing reachable from an Element escapes:
Go's escape analysis is neither field- nor flow-sensitive, so storing `el.dbg`,
passing `e.name` to something that keeps it, or `fmt.Fprintf(el.sb, ...)` (an
interface call) would send every caller's attribute slice to the heap, even in
production. `TestRenderDoesNotAllocate` guards this; check with
`go build -gcflags=-m . 2>&1 | grep -E 'leaking param: (items|attrs|attrPairs)$'`
(no output expected).

### Builder Struct

The `Builder` is the primary API entry point:

```go
type Builder struct {
    Ele  elementFunc         // Element creation function
    Text textFunc            // Text node function
    s    *bytes.Buffer    // Internal HTML accumulator
}
```

**Key Methods:**
- `NewBuilder()` - Factory for fresh builder
- `String()` - Returns accumulated HTML
- `Reset()` - Clears buffer for reuse
- 84+ element methods (`Div()`, `P()`, `A()`, etc.)

### Component Interface

Simple interface enabling composition:

```go
type Component interface {
    Render(b *Builder) (x any)
}
```

Components can be rendered inline: `b.Div().R(myComponent.Render(b))`

---

## Termination Pattern

Every non-single element must be terminated. This is enforced by the API design:
Single tags are not required to be terminated, but for consistency just terminate with an R().

| Method | Use Case | Example |
|--------|----------|---------|
| `R(children...)` | Mixed/multiple children | `b.Div().R(b.P(), b.Span())` |
| `T(texts...)` | Text-only content | `b.P().T("Hello")` |
| `F(fmt, args)` | Formatted text | `b.Span().F("Count: %d", 42)` |
| `R()` (recommended) | Single-tag elements | `b.Br().R()`, `b.Img("src", "x.png").R()` |

This pattern prevents unclosed tags and provides clear semantics.

---

## Debug System

The debug system (`element_debug.go`) provides runtime issue detection:

**Tracked Issues:**
- Unclosed tags
- Unwrapped text content
- Children on single-tag elements
- Malformed attribute pairs

**Debug State:** each debug-mode element holds a `*debugInfo` shared by all
copies of the Element. The `concerns` map stores immutable `debugInfo` *values*
(open tags under `open_tag-<id>`, issues under `other-<id>`), never that pointer:
storing it would make Elements escape (see above), and immutable entries let
`DebugShow` read a shallow snapshot while other goroutines render. Issues are
appended to the shared pointer under the map's lock, and each write stores the
whole list, so issues found at creation and in `R()` are each kept once.

**Debug UI Features:**
- Tabbed HTML/Markdown views
- Copy-to-clipboard for element locations
- Issue deduplication by location
- Terminal output for CI integration

---

*Document last updated: December 2026*
