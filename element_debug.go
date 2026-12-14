package element

import (
	"bytes"
	_ "embed"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/rohanthewiz/serr"
)

const (
	concernOther   = "other"
	concernOpenTag = "open_tag"
)

//go:embed assets/debug_table.js
var tableJS string

//go:embed assets/debug_table.css
var tableCSS string

var debugMode atomic.Bool // set to true to enable debug mode

// DebugSet sets the debug mode to true.
func DebugSet() {
	debugMode.Store(true)
}

func IsDebugMode() bool {
	return debugMode.Load()
}

func DebugClear() {
	debugMode.Store(false)
	concerns.Clear() // Clear the concerns map
}

// DebugClearIssues clears only the concerns map without turning off debug mode
func DebugClearIssues() {
	concerns.Clear()
}

// debugInfo is what debug mode records about one element. It lives behind a
// pointer in Element, so production elements carry one nil word for it.
//
// name, id, function and location are set once, in newDebugInfo, before the
// element is returned, and never change after: they may be read without the
// lock. issues is shared by every copy of the Element (they all hold the same
// pointer), so it is read and written only under concerns.lock.
type debugInfo struct {
	name     string   // tag name, e.g. td, h1
	id       string   // name plus a random suffix; written as data-ele-id
	function string   // function in which the element is created
	location string   // file:line_nbr of the element creation
	issues   []string // issues found with the element, in the order found
}

// debugCallerFrame is how far up the stack, counted from inside
// serr.FunctionName/FunctionLoc, the code that asked for the element sits.
// The library adds a fixed number of frames between the two:
//
//	4  caller            b.Div(...)  b.DivClass(...)  b.Ele(...)  New(...)
//	3  entry point       (*Builder).Div / DivClass / the b.Ele closure / New
//	2  constructor       newElement / newElementWithClass
//	1  newDebugInfo
//	0  serr.FunctionName / serr.FunctionLoc  (runtime.Caller's own frame)
//
// Every entry point must call a constructor directly for this to hold. The
// Fieldset/FieldsetClass aliases do, rather than calling FieldSet/FieldSetClass,
// for that reason. runtime.Caller counts inlined calls as frames, so inlining
// does not change the numbers. TestDebugLocation pins them.
const debugCallerFrame = 4

// newDebugInfo creates the debug record for a new element named name.
// Stack walks are expensive, which is why this only runs in debug mode.
func newDebugInfo(name string) *debugInfo {
	return &debugInfo{
		name:     name,
		id:       name + "-" + genRandomId(6), // generate a random id for the element
		function: serr.FunctionName(debugCallerFrame),
		location: serr.FunctionLoc(debugCallerFrame),
	}
}

// ident returns a copy of d's immutable fields, without its issues.
func (d *debugInfo) ident() debugInfo {
	return debugInfo{name: d.name, id: d.id, function: d.function, location: d.location}
}

func (d *debugInfo) details() string {
	return fmt.Sprintf("Element %s in %s (%s)", d.id, d.function, d.location)
}

func (d *debugInfo) detailsHtml() string {
	copyIcon := `<svg class="copy-icon" onclick="copyToClipboard('` + d.location + `')" title="Copy location" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="9" y="9" width="13" height="13" rx="2" ry="2"></rect><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"></path></svg>`
	return fmt.Sprintf(`<strong>%s</strong> tag %s<br>%s (<strong>%s</strong> %s)`, d.name, d.id, d.function, d.location, copyIcon)
}

var concerns = &elementConcerns{cmap: make(map[string]debugInfo, 8)}

// elementConcerns holds what DebugShow reports: elements opened and not yet
// closed (key "open_tag-<id>") and elements with issues (key "other-<id>").
//
//	newElement   openTag(d)       cmap["open_tag-<id>"] = copy of d, no issues
//	any check    addIssue(d, s)   d.issues += s
//	                              cmap["other-<id>"] = copy of d, issues cloned
//	R/T/TE/F     closeTag(d)      delete cmap["open_tag-<id>"]
//
// The map holds debugInfo values, never the *debugInfo an element carries,
// and an entry is never modified once stored: a change stores a fresh copy.
// Two reasons:
//
//  1. Escape analysis. It does not tell struct fields apart, so storing el.dbg
//     (let alone el) in a global map counts as the whole Element escaping,
//     including attrPairs, which points at the caller's variadic slice. That
//     slice would then be heap-allocated on every builder call, in production
//     too, because escape analysis is static and ignores the debug-only
//     branch. Copying out of *el.dbg leaks only what it points to, and the
//     caller's slice stays on the caller's stack.
//  2. Concurrency. DebugShow reads entries while other goroutines are still
//     rendering. Immutable entries can be handed out by a shallow copy of the
//     map; the one piece of mutable state, the issues behind an element's own
//     pointer, is only touched under the lock.
//
// Because every copy of an Element shares its *debugInfo, an issue found when
// the element is created (an odd attribute count) and one found in R (an
// unwrapped child) accumulate in the same list, and each addIssue stores the
// whole list: none is lost and none repeats.
//
// Each method does nothing while debug mode is off, as UpsertConcern did, so
// elements still open when DebugClear runs do not report a close for a tag
// the cleared map no longer has.
type elementConcerns struct {
	cmap map[string]debugInfo
	lock sync.Mutex // mutex to protect the map and every debugInfo.issues
}

// snapshot returns a copy of the concerns map, taken under the lock. Entries
// are immutable once stored, so copying the map is enough.
func (con *elementConcerns) snapshot() map[string]debugInfo {
	con.lock.Lock()
	defer con.lock.Unlock()

	m := make(map[string]debugInfo, len(con.cmap))
	for k, v := range con.cmap {
		m[k] = v
	}
	return m
}

// openTag records d's element as open until closeTag. Callers skip single
// tags, which are never closed.
func (con *elementConcerns) openTag(d *debugInfo) {
	if !IsDebugMode() {
		return
	}
	key := buildConcernKey(concernOpenTag, d.id)
	entry := d.ident()

	con.lock.Lock()
	con.cmap[key] = entry
	con.lock.Unlock()
}

// closeTag removes the open-tag record of d's element.
func (con *elementConcerns) closeTag(d *debugInfo) {
	if !IsDebugMode() {
		return
	}
	key := buildConcernKey(concernOpenTag, d.id)

	con.lock.Lock()
	_, ok := con.cmap[key]
	if ok { // if the element exists in the map
		delete(con.cmap, key) // remove it from the map
	}
	con.lock.Unlock()

	if !ok {
		fmt.Println("No open tag found for element (that's weird)", d.details())
	}
}

// addIssue appends issue to d's element and stores its full issue list.
func (con *elementConcerns) addIssue(d *debugInfo, issue string) {
	if !IsDebugMode() {
		return
	}
	fmt.Printf("![%s] %s\n", d.id, issue)
	key := buildConcernKey(concernOther, d.id)

	con.lock.Lock()
	defer con.lock.Unlock() // Ensure the lock is released after the function returns

	d.issues = append(d.issues, issue)
	entry := d.ident()
	entry.issues = append([]string(nil), d.issues...) // a clone: the entry must not change later
	con.cmap[key] = entry
}

// Clear clears the concerns map
func (con *elementConcerns) Clear() {
	con.lock.Lock()
	defer con.lock.Unlock() // Ensure the lock is released after the function returns
	clear(con.cmap)
}

type DebugOptions struct {
	TextOnly bool // Default output is HTML
}

func DebugShow(opts ...DebugOptions) (out string) {
	if !IsDebugMode() {
		msg := "Debug mode is not enabled. Set debug mode to true to see element concerns."
		fmt.Println(msg)

		// Still return HTML for backward compatibility
		b := NewBuilder()
		b.Body().R(
			b.P("style", "font-weight:bold").T(msg),
		)
		return b.String()
	}

	// Pause Debug mode so we can check the current concerns
	debugMode.Store(false)
	defer debugMode.Store(true) // Restore debug mode after checking

	currentConcerns := concerns.snapshot()

	if len(currentConcerns) <= 0 {
		msg := "No element concerns found."
		fmt.Println(msg)
		return msg // No concerns to report
	}

	// Deduplicate concerns
	seenIssues := make(map[string]bool)
	dedupedConcerns := make(map[string]debugInfo)

	for key, el := range currentConcerns {
		dedupKey := buildDedupKey(el, key)
		if !seenIssues[dedupKey] {
			seenIssues[dedupKey] = true
			dedupedConcerns[key] = el
		}
	}

	// Always output markdown to terminal
	fmt.Printf("\n## ELEMENT CONCERNS: %d issues\n\n", len(dedupedConcerns))
	fmt.Println("| Details | Issues |")
	fmt.Println("|---------|--------|")

	for key, el := range dedupedConcerns {
		details := fmt.Sprintf("**%s** tag %s - %s (%s)", el.name, el.id, el.function, el.location)

		var issues string
		if strings.HasPrefix(key, concernOpenTag) {
			issues = fmt.Sprintf("**%s** tag not closed", el.name)
		} else {
			if len(el.issues) > 0 {
				issueList := make([]string, len(el.issues))
				for i, issue := range el.issues {
					issueList[i] = "• " + issue
				}
				issues = strings.Join(issueList, "; ")
			}
		}

		fmt.Printf("| %s | %s |\n", details, issues)
	}
	fmt.Println()

	if len(opts) > 0 && opts[0].TextOnly {
		// TextOnly mode - just return empty string since we already printed to terminal
		return ""
	} else {
		b := NewBuilder()

		// Build markdown content
		var markdownContent bytes.Buffer
		markdownContent.WriteString("## Element Concerns\n\n")
		markdownContent.WriteString(fmt.Sprintf("Total issues: %d\n\n", len(dedupedConcerns)))
		markdownContent.WriteString("| Key | Details | Issues |\n")
		markdownContent.WriteString("|-----|---------|--------|\n")

		for key, el := range dedupedConcerns {
			var issuesText string
			if strings.HasPrefix(key, concernOpenTag) {
				issuesText = fmt.Sprintf("**%s** tag not closed", el.name)
			} else {
				if len(el.issues) > 0 {
					issuesText = strings.Join(el.issues, ", ")
				}
			}
			markdownContent.WriteString(fmt.Sprintf("| %s | %s | %s |\n", key, el.detailsHtml(), issuesText))
		}

		b.Html().R(
			b.Head().R(
				b.Title().T("Element Concerns Report"),
				b.Style().T(tableCSS),
			),
			b.Body().R(
				b.Script().T(tableJS),
				b.H2().T("Element Concerns"),
				b.P().R(
					b.F("Total issues: %d", len(dedupedConcerns)),
				),
				b.ButtonClass("clear-button", "onclick", "clearIssues()").T("Clear Issues"),

				// Tab navigation
				b.DivClass("tabs").R(
					b.DivClass("tab active", "id", "html-tab", "onclick", "switchTab('html')").T("HTML"),
					b.DivClass("tab", "id", "markdown-tab", "onclick", "switchTab('markdown')").T("Markdown"),
				),

				// HTML content (default active)
				b.DivClass("tab-content active", "id", "html-content").R(
					b.TableClass("tbl-element-concerns").R(
						b.THead().R(
							b.Tr().R(
								b.Th().T("Key"),
								b.Th().T("Details"),
								b.Th().T("Issues"),
							),
						),
						b.TBody().R(
							b.Wrap(func() {
								for key, el := range dedupedConcerns {
									b.Tr().R(
										b.Td().T(key),
										b.Td().T(el.detailsHtml()),
										b.Td().R(
											b.Wrap(func() {
												if strings.HasPrefix(key, concernOpenTag) {
													b.F("<strong>%s</strong> tag not closed", el.name)
												} else {
													b.Ul().R(
														ForEach(el.issues, func(issue string) {
															b.Li().T(issue)
														}),
													)
												}
											}),
										),
									)
								}
							}),
						),
					),
				),

				// Markdown content
				b.DivClass("tab-content", "id", "markdown-content").R(
					b.DivClass("markdown-view").R(
						b.ButtonClass("markdown-copy-button", "onclick", "copyMarkdownContent()").R(
							b.F(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M16 1H4c-1.1 0-2 .9-2 2v14h2V3h12V1zm3 4H8c-1.1 0-2 .9-2 2v14c0 1.1.9 2 2 2h11c1.1 0 2-.9 2-2V7c0-1.1-.9-2-2-2zm0 16H8V7h11v14z"/></svg>`),
							b.F("Copy"),
						),
						b.Pre("id", "markdown-content-pre").T(markdownContent.String()),
					),
				),
			),
		)

		out = b.String()
	}

	return
}

func buildConcernKey(concernType, id string) string {
	return concernType + "-" + id
}

// buildDedupKey creates a composite key for deduplication based on location, element name, and issue
func buildDedupKey(el debugInfo, concernKey string) string {
	// For open tag issues
	if strings.HasPrefix(concernKey, concernOpenTag) {
		return el.location + "|" + el.name + "|open_tag_not_closed"
	}

	// For other issues, concatenate all issue texts
	if len(el.issues) > 0 {
		issueText := strings.Join(el.issues, ";")
		return el.location + "|" + el.name + "|" + issueText
	}

	// Fallback
	return el.location + "|" + el.name + "|unknown"
}
