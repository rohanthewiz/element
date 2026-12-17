// Debug mode end to end: the HTML report DebugShow returns (detailsHtml and
// the Markdown copy, both with locations when compiled and without them
// under the playground runner), the data-ele-id attributes, and an element
// left unclosed.
package main

import (
	"fmt"

	"github.com/rohanthewiz/element"
)

func main() {
	element.DebugSet()
	defer element.DebugClear()

	b := element.NewBuilder()
	b.Div().R(
		b.Br().R(b.T("child of a void tag")),
		b.P().R("bare string"),
		b.Span(), // never terminated
	)
	fmt.Println(b.String())
	fmt.Println(element.DebugShow())
}
