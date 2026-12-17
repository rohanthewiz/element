// Escaping paths: TE on text, quote escaping in attribute values, F with
// format verbs, and builder-level T/TE.
package main

import (
	"fmt"

	"github.com/rohanthewiz/element"
)

func main() {
	b := element.NewBuilder()
	name := `<script>alert("x")</script> & 'co'`
	b.Div("title", `say "hi" & 'bye'`, "data-v", `a<b>c`).R(
		b.P().T("<em>raw</em>"),
		b.P().TE(name),
		b.Span().F("%d%% of %s", 42, "<all>"),
		b.TE(" & more "),
		b.T("<i>end</i>"),
	)
	fmt.Println(b.String())
}
