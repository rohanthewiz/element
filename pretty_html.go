package element

import "strings"

// PrettyHTML formats HTML with proper indentation and line breaks.
// It parses the HTML and adds newlines and indentation for readability.
//
// It is a display aid, not a reformatter whose output means the same thing:
// it adds and drops whitespace between elements, which inline layout can
// notice. Content whose whitespace or markup must survive is copied as-is
// (see "Verbatim content" below). It never panics, whatever the input:
// unbalanced closing tags, unterminated tags, quotes or comments included.
//
// # Layout rules
//
// One pass over the input, tracking the nesting depth (2 spaces per level),
// whether the last thing written was text, whether it was inline content
// (text or an inline tag), and whether the current line holds a block
// element opened on it with nothing since that broke the line:
//
//   - A block opening tag (anything not in isInlineElement) starts a new line
//     at the current depth, unless it directly follows text, and then nests
//     one level deeper, unless it is void (isSingleTag) or self-closing
//     ("<path .../>").
//   - A block closing tag steps back one level (never below 0, so stray
//     closing tags are harmless) and starts a new line unless it directly
//     follows text or closes the element opened on the current line
//     ("<li><a>Home</a></li>" stays whole rather than putting "</li>" on a
//     line of its own). Closing a void element ("</br>") changes no depth:
//     there is no level to leave.
//   - Inline tags (<span>, <a>, <strong>, …) stay on the line they are on.
//   - Comments, <!DOCTYPE …> and other <!…>/<?…> markup are laid out like
//     void elements: on their own line, indented, no depth change.
//   - Text is written exactly as it is. Text that is only HTML whitespace
//     (space, tab, LF, FF, CR) is dropped, since the layout supplies its own,
//     except between inline content and an inline tag on the same line:
//     there it is a word space the page renders ("<b>a</b> <i>b</i>" reads
//     "a b"; dropping it would show "ab"), so it is kept, as one space,
//     which renders the same as any whitespace run.
//
// For example, the first line below becomes the rest:
//
//	<div class="c"><h2>T</h2><ul><li>a</li></ul></div>
//
//	<div class="c">
//	  <h2>T</h2>
//	  <ul>
//	    <li>a</li>
//	  </ul>
//	</div>
//
// # Tokenizing
//
// Tags are recognised the way the HTML tokenizer recognises them, so markup
// that renders correctly also pretty-prints correctly:
//
//   - '<' starts a tag only before an ASCII letter, "/" + letter, '!' or '?';
//     otherwise it is text ("a < b").
//   - Inside a tag, a quote opens a value only right after '=', and the tag
//     ends at the first '>' outside quotes (scanTag), so title="a > b" does
//     not end the tag early.
//   - Comments end at "-->" (also the abrupt "<!-->" and "<!--->"); other
//     "<!…>" and "<?…>" markup ends at the first '>'.
//   - Anything left unterminated at the end of the input is written out
//     verbatim, as the browser would swallow it whole.
//
// # Verbatim content
//
// The content of <script>, <style>, <textarea>, <title> and <pre> is copied
// unchanged up to the element's own closing tag, matched ASCII
// case-insensitively (indexEndTag). Script and style content is not HTML,
// so '<' in "if (a < b)" must not be read as a tag; textarea and title
// content is text even when it looks like a tag; and whitespace inside
// <pre> and <textarea> is what the user sees. Re-indenting any of them would
// change the page.
//
// # Cost
//
// One allocation in the common case: the result is pre-sized from the
// input's length and tag count, and everything else reads substrings of the
// input. Tag names are
// lowercased without allocating unless they contain uppercase (lowerName),
// and indentation is sliced from a constant (writeIndent).
func PrettyHTML(html string) string {
	if html == "" {
		return ""
	}

	// Size the result once. Everything PrettyHTML adds is a "\n" plus 2
	// spaces per level in front of a tag, and only about half the tags get
	// one (a closing tag after text does not), so the growth per tag is about
	// the average depth, not a fraction of the input: measured, 0 bytes per
	// tag for plain text, up to 3.6 for the playground's lesson and snippet
	// pages (1.44× their size, past the 1.25× first planned), and 6.9 for
	// the 6-deep table in BenchmarkPrettyHTML (1.57×). 8 bytes per '<' covers
	// average depths up to about 7; deeper pages grow the builder once more.
	// The +1 is the final newline, so plain text is sized exactly.
	// strings.Count of one byte is vectorised, cheap next to the main pass.
	var result strings.Builder
	result.Grow(len(html) + 1 + 8*strings.Count(html, "<"))

	depth := 0
	lastWasText := false
	// midInline: the last thing written was text or an inline tag, so the
	// line ends in inline content. Whitespace after it can be significant.
	midInline := false
	// openRun/runDepth: a block element was opened on the current line and
	// nothing since has started a new line; runDepth is the depth inside it.
	// Its closing tag then stays on the same line. Every prettyNewLine call
	// clears openRun.
	openRun := false
	runDepth := 0

	i := 0
	for i < len(html) {
		// Text: everything up to the next real tag start. A '<' that is not
		// a tag start is part of the text, so the scan continues past it.
		if !isTagStart(html, i) {
			start := i
			i = nextTagStart(html, i+1)
			text := html[start:i]
			if !isHTMLSpaceOnly(text) {
				result.WriteString(text) // as-is, to preserve meaningful spaces
				lastWasText = true
				midInline = true
			} else if midInline && i < len(html) && isInlineElement(lowerName(tagNameAt(html, i))) {
				// A word space between inline content and an inline tag:
				// the browser renders it, so it must survive.
				result.WriteByte(' ')
				lastWasText = true
			}
			continue
		}

		switch html[i+1] {
		case '!', '?':
			// Comment, DOCTYPE, CDATA or processing instruction: a leaf.
			end := markupDeclEnd(html, i)
			if !lastWasText {
				prettyNewLine(&result, depth)
				openRun = false
			}
			result.WriteString(html[i:end])
			i = end
			lastWasText = false
			midInline = false

		case '/':
			// Closing tag.
			name, end, _ := scanTag(html, i)
			if end < 0 {
				result.WriteString(html[i:]) // unterminated: keep the rest as-is
				i = len(html)
				break // leaves the switch; i = len(html) ends the loop
			}
			lower := lowerName(name)
			inline := isInlineElement(lower)
			if !inline {
				// Closing the element opened on this line (only inline
				// content since): keep "<li><a>x</a></li>" on one line.
				// Checked before the depth changes, since runDepth is the
				// depth inside that element.
				sameLine := openRun && depth == runDepth
				// Void elements have no level to leave ("</br>" is even read
				// as "<br>" by browsers); the clamp keeps stray closing tags
				// from driving depth negative.
				if depth > 0 && !isSingleTag(lower) {
					depth--
				}
				if !lastWasText && !sameLine {
					prettyNewLine(&result, depth)
				}
				// The element is finished; whatever closes next was opened
				// on an earlier line.
				openRun = false
			}
			result.WriteString(html[i : end+1])
			i = end + 1
			lastWasText = false
			midInline = inline

		default:
			// Opening tag.
			name, end, selfClosing := scanTag(html, i)
			if end < 0 {
				result.WriteString(html[i:]) // unterminated: keep the rest as-is
				i = len(html)
				break // leaves the switch; i = len(html) ends the loop
			}
			lower := lowerName(name) // once per tag, used by every check below
			inline := isInlineElement(lower)
			void := selfClosing || isSingleTag(lower)

			if !inline && !lastWasText {
				prettyNewLine(&result, depth)
				openRun = false
			}
			result.WriteString(html[i : end+1])
			i = end + 1
			lastWasText = false
			midInline = inline

			if !void && !inline {
				depth++
				openRun, runDepth = true, depth
			}

			// Verbatim content runs from here to the element's own closing
			// tag, which the next iteration handles like any other. Marking
			// it as text (even when empty) keeps that closing tag right after
			// it: a newline and indent there would land inside the element,
			// visible in <pre> and <textarea>.
			if !void && isVerbatimElement(lower) {
				stop := indexEndTag(html, i, lower)
				if stop < 0 {
					stop = len(html) // never closed: the rest is its content
				}
				result.WriteString(html[i:stop])
				i = stop
				lastWasText = true
			}
		}
	}

	// Add final newline
	if result.Len() > 0 {
		result.WriteByte('\n')
	}

	return result.String()
}

// prettyIndentSpaces is sliced by writeIndent: one WriteString covers up to
// 16 levels of 2-space indentation without building a string per call (the
// old strings.Repeat allocated on every line).
const prettyIndentSpaces = "                                " // 32 spaces

// writeIndent writes depth levels of 2-space indentation. Deeper nesting than
// prettyIndentSpaces covers takes more than one write; a negative depth
// writes nothing rather than panicking.
func writeIndent(sb *strings.Builder, depth int) {
	for n := depth * 2; n > 0; {
		k := n
		if k > len(prettyIndentSpaces) {
			k = len(prettyIndentSpaces)
		}
		sb.WriteString(prettyIndentSpaces[:k])
		n -= k
	}
}

// prettyNewLine starts a new line indented to depth. The very first thing
// written gets no newline, so the output never begins with a blank line
// (also when the input begins with whitespace).
func prettyNewLine(sb *strings.Builder, depth int) {
	if sb.Len() > 0 {
		sb.WriteByte('\n')
	}
	writeIndent(sb, depth)
}

// isInlineElement reports whether a (lowercase) element stays on the same line
// as its content. A switch rather than a map lookup, like isSingleTag: the Go
// compiler turns it into a length-then-value search with no hashing.
func isInlineElement(name string) bool {
	switch name {
	case "a", "abbr", "b", "bdi", "bdo",
		"cite", "code", "data", "dfn", "em",
		"i", "kbd", "mark", "q", "s",
		"samp", "small", "span", "strong", "sub",
		"sup", "time", "u", "var":
		return true
	}
	return false
}

// isVerbatimElement reports whether a (lowercase) element's content is copied
// unchanged up to its closing tag. script and style are raw text (their
// content is never HTML), textarea and title escapable raw text (markup there
// is text), and pre is preformatted (its whitespace is displayed).
func isVerbatimElement(name string) bool {
	switch name {
	case "script", "style", "textarea", "title", "pre":
		return true
	}
	return false
}

// isASCIIAlpha reports whether c is an ASCII letter, the only byte that can
// begin a tag name.
func isASCIIAlpha(c byte) bool {
	return (c|0x20) >= 'a' && (c|0x20) <= 'z'
}

// isHTMLSpace reports whether c is HTML whitespace (the tokenizer's set).
// Narrower than unicode.IsSpace on purpose: a non-breaking space (U+00A0) is
// content in HTML, and an empty-looking <td> </td> must keep it.
func isHTMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

// isHTMLSpaceOnly reports whether s holds nothing but HTML whitespace.
func isHTMLSpaceOnly(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isHTMLSpace(s[i]) {
			return false
		}
	}
	return true
}

// isTagNameEnd reports whether c ends a tag or attribute name: whitespace,
// '/' or '>'.
func isTagNameEnd(c byte) bool {
	return isHTMLSpace(c) || c == '/' || c == '>'
}

// isTagStart reports whether the '<' at s[i] begins markup, following the
// HTML tokenizer's tag-open state: a letter (start tag), '/' and a letter
// (end tag), '!' (comment or declaration) or '?' (processing instruction).
// Any other '<' is literal text, as in "a < b" or "x <= y".
//
// Written with || rather than a tagless switch with a multi-expression case
// ("case isASCIIAlpha(c), c == '!':"): the playground's yaegi tests only the
// first expression of such a case, which made comments plain text there
// (traefik/yaegi#1789). TestStagedSourcesAvoidYaegiPitfalls keeps the
// construct out.
func isTagStart(s string, i int) bool {
	if s[i] != '<' || i+1 >= len(s) {
		return false
	}
	c := s[i+1]
	if c == '/' {
		return i+2 < len(s) && isASCIIAlpha(s[i+2])
	}
	return isASCIIAlpha(c) || c == '!' || c == '?'
}

// tagNameAt returns the name of the tag starting at s[i] (a tag start, see
// isTagStart) as written, without the '/' of a closing tag; "" for comments
// and other "<!…>"/"<?…>" markup. It ends the name where scanTag does, so
// "h1" and custom elements ("my-el") come back whole. It only reads the name:
// scanTag would scan the attributes too, and PrettyHTML calls this to look
// ahead from whitespace, before the main loop scans that tag properly.
func tagNameAt(s string, i int) string {
	j := i + 1
	if j < len(s) && (s[j] == '!' || s[j] == '?') {
		return ""
	}
	if j < len(s) && s[j] == '/' {
		j++
	}
	start := j
	for j < len(s) && !isTagNameEnd(s[j]) {
		j++
	}
	return s[start:j]
}

// nextTagStart returns the index of the first tag start at or after from, or
// len(s) if there is none.
func nextTagStart(s string, from int) int {
	for from < len(s) {
		k := strings.IndexByte(s[from:], '<')
		if k < 0 {
			break
		}
		j := from + k
		if isTagStart(s, j) {
			return j
		}
		from = j + 1
	}
	return len(s)
}

// markupDeclEnd returns the index just past the comment or declaration that
// starts at s[i] ("<!" or "<?"), or len(s) if it is never closed.
//
// A comment ends at the first "-->" found from the first dash of "<!--", so
// the abrupt "<!-->" and "<!--->" end where browsers end them. Everything
// else ends at the first '>'.
func markupDeclEnd(s string, i int) int {
	if strings.HasPrefix(s[i:], "<!--") {
		if k := strings.Index(s[i+2:], "-->"); k >= 0 {
			return i + 2 + k + 3
		}
		return len(s)
	}
	if k := strings.IndexByte(s[i:], '>'); k >= 0 {
		return i + k + 1
	}
	return len(s)
}

// scanTag scans the opening or closing tag starting at s[i] == '<' and returns
// its name as written (not lowercased), the index of the '>' that ends it, or
// -1 if the input ends first, and whether it ends in "/>".
//
// It follows the HTML tokenizer's attribute states, because a plain search
// for '>' is wrong in two ways:
//
//	<div title="a > b">   '>' inside a quoted value does not end the tag
//	<a href=/x/>          '/' inside an unquoted value is not self-closing
//
//	tag name ──► attributes: [space] name [space] [= value] ... [/] >
//	                                              │
//	                     "…" or '…' : up to the matching quote
//	                     unquoted   : up to whitespace or '>'
//
// A quote anywhere else (in a name, mid-value) is an ordinary character, as
// in the tokenizer. An unclosed quoted value returns -1: the browser would
// read the rest of the document as that value.
func scanTag(s string, i int) (name string, end int, selfClosing bool) {
	j := i + 1
	if j < len(s) && s[j] == '/' {
		j++ // closing tag: same scan after the '/'
	}
	nameStart := j
	for j < len(s) && !isTagNameEnd(s[j]) {
		j++
	}
	name = s[nameStart:j]

	for j < len(s) {
		c := s[j]
		switch {
		case c == '>':
			return name, j, false
		case c == '/':
			if j+1 < len(s) && s[j+1] == '>' {
				return name, j + 1, true
			}
			j++ // a stray '/' between attributes is ignored
		case isHTMLSpace(c):
			j++
		default:
			// Attribute name: at least this byte (it may be '=' or a quote,
			// which the tokenizer also takes as a name), then up to
			// whitespace, '/', '>' or '='.
			j++
			for j < len(s) && !isTagNameEnd(s[j]) && s[j] != '=' {
				j++
			}
			// Optional value: [space] = [space] value.
			k := j
			for k < len(s) && isHTMLSpace(s[k]) {
				k++
			}
			if k >= len(s) || s[k] != '=' {
				break // no value; j stays at the end of the name
			}
			k++
			for k < len(s) && isHTMLSpace(s[k]) {
				k++
			}
			if k < len(s) && (s[k] == '"' || s[k] == '\'') {
				q := strings.IndexByte(s[k+1:], s[k])
				if q < 0 {
					return name, -1, false
				}
				j = k + 1 + q + 1 // past the closing quote
			} else {
				// Unquoted: '/' and quotes are part of the value.
				for k < len(s) && !isHTMLSpace(s[k]) && s[k] != '>' {
					k++
				}
				j = k
			}
		}
	}
	return name, -1, false
}

// indexEndTag returns the index of the first "</name" at or after from whose
// name matches ASCII case-insensitively and is followed by whitespace, '/' or
// '>' (the tokenizer's "appropriate end tag", so "</scripts>" does not end a
// script), or -1. name must be lowercase.
func indexEndTag(s string, from int, name string) int {
	for from < len(s) {
		k := strings.Index(s[from:], "</")
		if k < 0 {
			break
		}
		j := from + k
		after := j + 2 + len(name)
		if after < len(s) && equalFoldASCII(s[j+2:after], name) && isTagNameEnd(s[after]) {
			return j
		}
		from = j + 2
	}
	return -1
}

// equalFoldASCII reports whether s equals lower (all lowercase ASCII) ignoring
// ASCII case. strings.EqualFold would also fold Unicode (the Kelvin sign
// matches 'k'), which tag names do not.
func equalFoldASCII(s, lower string) bool {
	if len(s) != len(lower) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}
