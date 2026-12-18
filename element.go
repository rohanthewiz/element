package element

import (
	"bytes"
	"fmt"
	"strings"
)

// isSingleTag reports whether name is a void element (no children, no closing
// tag) or "t", the pseudo-element for raw text.
//
// A switch rather than the map it replaces: every element asks this at least
// twice (once when opened, once when closed), and a map lookup hashes the name
// each time, which profiled at ~16% of rendering CPU. The compiler turns a
// string switch into a length check plus a few comparisons, with no hashing
// and no memory access beyond the name itself.
func isSingleTag(name string) bool {
	switch name {
	case "img", "br", "hr", "meta", "input", "link", "t",
		"area", "base", "col", "embed", "keygen", "param", "source", "track", "wbr":
		return true
	}
	return false
}

// Element is an HTML element whose opening tag has already been written.
// R, T, TE or F write its children (or text) and its closing tag.
//
// Elements are passed and returned by value at every New/R/T call, so the
// struct's size is the cost of each of those calls. It is kept to 80 bytes on
// 64-bit platforms (it was 144) by moving everything only debug mode needs
// behind one pointer:
//
//	sb        *bytes.Buffer   8  where the tags are written
//	name      string         16  lowercased tag name
//	attrPairs []string       24  key/value pairs, insertion order
//	class     string         16  the class of a *Class method (see hasClass)
//	dbg       *debugInfo      8  nil unless created in debug mode
//	hasClass  bool            1  (+7 padding)
//
// attrPairs usually aliases the caller's variadic slice rather than a copy of
// it (see newElement). That is what makes an element allocation-free, and it
// holds only as long as nothing reachable from an Element is stored anywhere
// that outlives the call — the reason debug mode copies out of dbg rather than
// storing it (see elementConcerns).
type Element struct {
	sb        *bytes.Buffer
	name      string // just the base of the element e.g. td, h1
	attrPairs []string
	// class is written first, before attrPairs, when hasClass is set. It is a
	// separate field so the *Class methods need not build a new slice to put
	// "class", class in front of the caller's attributes. hasClass is needed
	// because an empty class is still a class: b.DivClass("") writes class="".
	class    string
	dbg      *debugInfo
	hasClass bool
}

func (el Element) Name() string {
	return el.name
}

// New creates a new element
//
// Prefer the Builder (element.NewBuilder()): its methods do the same thing and
// keep the buffer out of sight.
func New(s *bytes.Buffer, el string, attrs ...string) (e Element) {
	if s == nil {
		fmt.Println("Please supply a pointer to a string builder to element.New():", el)
	}
	return newElement(s, el, IsDebugMode(), attrs)
}

// newElement creates an element and writes its opening tag.
//
// Every public way of making an element (the builder methods, b.Ele, New) is
// exactly one call above newElement or newElementWithClass. That fixed depth is
// how newDebugInfo finds the caller's own code on the stack; see
// debugCallerFrame before adding a layer in between.
//
// debug is passed in rather than read here so the caller decides it once: the
// builder reads it per builder (see Builder.debugOn), New from the global flag.
//
// When the attributes need no normalizing (even count, no duplicate keys, not
// debug mode), attrPairs keeps the caller's slice as is. The variadic slice of
// a call like b.Div("class", "row") is then built on the caller's stack and an
// element costs no heap allocation at all.
func newElement(s *bytes.Buffer, name string, debug bool, attrs []string) Element {
	// newDebugInfo gets the local name, never e.name. Escape analysis tracks
	// neither struct fields nor statement order: passing e.name to something
	// that keeps it would mark all of e as escaping, attrPairs included, and
	// with it the caller's attrs, on every call, debug or not.
	name = lowerName(name)
	e := Element{sb: s, name: name}
	if debug {
		e.dbg = newDebugInfo(name)
	}

	// "t" is a pseudo-element: b.Ele("t", "a", "b") and New(s, "t", "a", "b")
	// write their "attributes" verbatim as text. It is a single tag, so R on
	// it stays a no-op, as it always was.
	if e.name == "t" {
		if s != nil {
			for _, a := range attrs {
				s.WriteString(a)
			}
		}
		return e
	}

	e.attrPairs = normalizeAttrPairs(e.dbg, attrs)
	e.writeOpeningTag()

	if e.dbg != nil && !isSingleTag(e.name) {
		concerns.openTag(e.dbg) // tracked until R/T/TE/F closes it
	}
	return e
}

// newElementWithClass is newElement for the *Class builder methods. The
// result is the same as passing "class", class in front of attrs (class
// first, a later "class" in attrs replacing its value in place, an odd count
// dropping the last item), without building that combined slice.
//
// Fast path (production, no "class" key and no duplicate keys in attrs): keep
// class in its own field and attrs as is, so the element allocates nothing.
// Otherwise fall back to building the combined, normalized list, which is what
// every *Class method did before.
func newElementWithClass(s *bytes.Buffer, name, class string, debug bool, attrs []string) Element {
	name = lowerName(name) // and not e.name below: see newElement
	e := Element{sb: s, name: name}
	if debug {
		e.dbg = newDebugInfo(name)
	}

	if len(attrs)%2 != 0 {
		if e.dbg != nil {
			// The message shows the list as the caller effectively wrote it,
			// class included, as it did when the class was prepended.
			reportOddAttrs(e.dbg, append([]string{"class", class}, attrs...))
		}
		attrs = attrs[:len(attrs)-1]
	}

	if e.dbg == nil && !hasAttrKey(attrs, "class") && !hasDuplicateAttrKey(attrs) {
		e.class, e.hasClass = class, true
		e.attrPairs = attrs
	} else {
		pairs := make([]string, 0, len(attrs)+4) // +4: class pair, data-ele-id pair
		pairs = append(pairs, "class", class)
		e.attrPairs = appendAttrPairs(pairs, e.dbg, attrs)
	}
	e.writeOpeningTag()

	if e.dbg != nil && !isSingleTag(e.name) {
		concerns.openTag(e.dbg)
	}
	return e
}

func (el Element) HasAttribute(key, value string) bool {
	if el.hasClass && key == "class" && value == el.class {
		return true
	}
	for i := 0; i+1 < len(el.attrPairs); i += 2 {
		if el.attrPairs[i] == key && el.attrPairs[i+1] == value {
			return true
		}
	}
	return false
}

// writeAttrValue writes an attribute value into the double quotes the renderer
// has already opened, escaping the one character that cannot appear there: a
// double quote, which would close the attribute early and let everything after
// it be read as further attributes on the element.
//
// This is the only escaping element performs, and it is deliberate on both
// counts — that it happens at all, and that it stops here.
//
// Why it happens: element is otherwise a raw writer, and that is the right
// default for element *content*, where callers legitimately emit markup —
// b.Style().T(css) and b.Script().T(js) both depend on it. Attribute values have
// no equivalent case. A raw double quote inside one is not a stylistic choice,
// it is broken output, every time. Escaping it therefore cannot change what any
// correct program renders, only what an incorrect one does.
//
// Why only the double quote:
//
//   - The angle brackets do not terminate a quoted attribute value. The
//     tokenizer is looking for the closing quote and nothing else, so a "<" or
//     ">" is inert here.
//   - A single quote cannot close a value the renderer opened with a double one.
//   - The ampersand is the interesting omission. Encoding it would be more
//     correct in the strict sense — a bare "&" ought to be "&amp;" — but it
//     would also silently double-encode every caller who already passes
//     character references, which is exactly what a careful caller does when
//     building a JS string literal for an inline handler. Their "&#39;" would
//     render as "&amp;#39;" and appear on screen as text. That is a real
//     regression traded for a cosmetic fix, and a bare "&" cannot break out of
//     an attribute value.
//
// Callers wanting full entity encoding still have html.EscapeString, and
// applying it stays correct under this change: an already escaped value has no
// double quotes left for this function to find.
//
// When to want it: escaping the quote keeps a value inside its attribute, but
// it does not keep the value intact. The browser decodes character references
// in attribute values, so data that merely contains one changes on the way:
// "Tom &amp; Jerry" reaches the DOM as "Tom & Jerry", "a &lt; b" as "a < b",
// "&copy;" as "©". A value the program wrote means what its author typed,
// entities included; a value from outside (a form being shown again, a
// database field) does not, so wrap it:
//
//	b.Input("type", "text", "name", "q", "value", html.EscapeString(query)).R()
//
// That is the attribute counterpart of TE, and it is deliberately not a library
// function. Attributes arrive as plain ...string pairs, so an "escaped
// attribute" helper could only be a string-to-string function, which is
// html.EscapeString under a second name. Escaping at write time instead would
// need a per-value flag the pairs cannot carry without a key-naming convention
// or a second, typed attribute API. html.EscapeString needs neither, composes
// with this function as above, and costs nothing when there is nothing to
// escape: it returns its argument without allocating.
//
// The fast path matters — this runs for every attribute of every element, and
// almost no value contains a quote — so a value needing no work is written
// straight through after a single scan, with no allocation.
func writeAttrValue(sb *bytes.Buffer, val string) {
	idx := strings.IndexByte(val, '"')
	if idx < 0 { // the common case
		sb.WriteString(val)
		return
	}

	for {
		sb.WriteString(val[:idx])
		sb.WriteString("&#34;")
		val = val[idx+1:]

		idx = strings.IndexByte(val, '"')
		if idx < 0 {
			sb.WriteString(val)
			return
		}
	}
}

// Text is an element core function which creates a new text element in the string builder
//
// The texts are written straight to s: a text node has no tags, so there is no
// Element to build.
func Text(s *bytes.Buffer, texts ...string) (x any) {
	if s == nil {
		fmt.Println("Please supply a pointer to a string builder to element.Text()")
		return
	}
	for _, t := range texts {
		s.WriteString(t)
	}
	return
}

// R renders children of the element and any closing tag if applicable
// The element's opening tag will be already in the render tree (string builder)
// because New() [element] is called before R (Render)
// So, essentially this is just to allow any children to render and let us add our ending tag if applicable
// The return is just to have some value to pass back as an argument of the parent R()
//
// Debug checks key off el.dbg, not the global debug flag: an element made
// while debugging is checked even if debug mode has since been switched off,
// and one made before it was switched on is not (it has no id to report).
func (el Element) R(args ...any) (x any) {
	if isSingleTag(el.name) {
		if el.dbg != nil && len(args) > 0 { // We tried to render children on a single tag -- we shouldn't do that.
			concerns.addIssue(el.dbg, fmt.Sprintf(
				`The element is a single tag, but yet has %d child(ren). It should have none.`, len(args)))
		}
		return // Single tags should not have children, so just return
	}

	if el.dbg != nil {
		checkDebugChildren(el.dbg, args)
	}

	el.close()

	if el.dbg != nil {
		concerns.closeTag(el.dbg) // Remove the open tag from concerns
	}
	return
}

// checkDebugChildren records an issue for each argument of R that is not a
// rendered child.
//
// Our standard is for children to return an empty value of type any (i.e. nil)
// to the parent R(). Anything else, bar struct{} and single-tag elements (which
// need no R), is most likely literal text that was not wrapped in T()/Text().
//
// Issues are plain text: a non-element child is recorded as fmt prints it, an
// element child by its debug details. DebugShow escapes issues when it puts
// them in its HTML view (the child is arbitrary data that may itself contain
// markup) and uses them as they are in the terminal and Markdown views.
func checkDebugChildren(dbg *debugInfo, args []any) {
	for i, arg := range args {
		if arg == nil {
			continue
		}
		if _, isStruct := arg.(struct{}); isStruct { // Not sure, but we may want to deprecate this
			continue
		}

		var strArg string
		if child, isElement := arg.(Element); isElement {
			if isSingleTag(child.name) {
				continue // single tags need not be rendered
			}
			strArg = child.details() // Get details of the element
		} else {
			strArg = fmt.Sprintf("%v", arg) // Convert to string representation
		}

		concerns.addIssue(dbg, fmt.Sprintf(`The %s child is not properly rendered.
		Did you forget to wrap with builder.Text()? Child: %s`,
			ToOrdinal(i+1), strArg))
	}
}

// T renders a list of text-only children on an Element
// Use this when an element has only text children
//
// T writes its arguments verbatim. That is what makes b.Style().T(css) and
// b.Script().T(js) work, and it is why T stays this way. Use TE for text that
// came from outside the program.
func (el Element) T(texts ...string) (x any) {
	if el.sb != nil {
		for _, t := range texts {
			el.sb.WriteString(t)
		}
	}
	el.finishText(len(texts) > 0)
	return
}

// TE renders text-only children with HTML escaping applied — T, for text the
// program did not author.
//
// The difference between T and TE is one character on purpose, because the cost
// of picking wrong is not symmetric. Reaching for T on a database value, an API
// response or a request body is how markup in that data becomes markup in the
// page, and nothing about the output looks wrong until someone puts a tag in it.
// Reaching for TE on markup you meant to inline fails loudly and immediately —
// the tags appear on screen as text.
//
// There is deliberately no FE counterpart to F. Escaping a format string is
// ambiguous: the caller means "escape the arguments, not the template", and an
// API that guesses would be worse than one that makes the intent explicit.
//
//	b.Td().TE(fmt.Sprintf("%s (%s)", name, email))
//
// TE covers element content only. Attribute values get one escape of their own,
// the double quote (see writeAttrValue); wrap an attribute value that holds data
// in html.EscapeString so it reaches the page unchanged.
func (el Element) TE(texts ...string) (x any) {
	if el.sb != nil {
		for _, t := range texts {
			writeEscapedHTML(el.sb, t) // escapes as html.EscapeString does, without its allocation
		}
	}
	el.finishText(len(texts) > 0)
	return
}

// F renders a formatted text-only child on an Element
// This eliminates the need to use fmt.Sprintf()
// Use this when an element has only a single text child
func (el Element) F(format string, args ...any) (x any) {
	if el.sb != nil {
		// Format straight into the buffer's spare capacity: no intermediate
		// string, as fmt.Sprintf would make. Not fmt.Fprintf(el.sb, ...): that
		// calls through an io.Writer, which makes escape analysis treat el as
		// escaping, and with it the attribute slice el.attrPairs points at.
		el.sb.Write(fmt.Appendf(el.sb.AvailableBuffer(), format, args...))
	}
	el.finishText(format != "")
	return
}

// finishText closes an element whose text content T, TE or F has just written.
//
// On a void element the text has already gone out after the tag (b.Br().T("x")
// writes <br>x, valid HTML with the text as a sibling), and there is no closing
// tag to write. That matches R, which cannot suppress children either, since
// they are evaluated before R runs. Debug mode reports it only when there was
// content: b.Br().T() passes nothing, so there is nothing to complain about.
func (el *Element) finishText(hasContent bool) {
	if isSingleTag(el.name) {
		if el.dbg != nil && hasContent {
			concerns.addIssue(el.dbg, `The element is a single tag, but yet has 1 child(ren). It should have none.`)
		}
		return
	}

	el.close()
	if el.dbg != nil {
		concerns.closeTag(el.dbg)
	}
}

func (el *Element) writeOpeningTag() {
	if el.sb == nil {
		return
	}
	el.sb.WriteByte('<')
	el.sb.WriteString(el.name)
	if el.hasClass {
		writeAttr(el.sb, "class", el.class)
	}
	for i := 0; i+1 < len(el.attrPairs); i += 2 {
		writeAttr(el.sb, el.attrPairs[i], el.attrPairs[i+1])
	}
	el.sb.WriteByte('>')
}

// writeAttr writes one ` key="value"` attribute.
func writeAttr(sb *bytes.Buffer, key, val string) {
	sb.WriteByte(' ')
	sb.WriteString(key)
	sb.WriteString(`="`)
	writeAttrValue(sb, val)
	sb.WriteByte('"')
}

// close writes the closing tag. Callers have already checked that the element
// is not a single tag. A zero Element (or one from New(nil, ...)) has no
// buffer, and closing it does nothing rather than panic.
func (el *Element) close() {
	if el.sb == nil {
		return
	}
	el.sb.WriteString("</")
	el.sb.WriteString(el.name)
	el.sb.WriteByte('>')
}

// details describes the element in an issue of its parent (see
// checkDebugChildren). An element made outside debug mode has no debug info,
// so only its name can be shown.
func (el Element) details() string {
	if el.dbg != nil {
		return el.dbg.details()
	}
	return "Element " + el.name
}
