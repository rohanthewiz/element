// PrettyHTML edge cases: raw-text elements kept verbatim, comments, void
// elements, attributes containing '>' and inline runs. PrettyHTML is
// interpreted from source in the playground, so this compares the
// interpreter's result with the compiled one.
package main

import (
	"fmt"

	"github.com/rohanthewiz/element"
)

func main() {
	inputs := []string{
		`<div><p>a</p><p>b</p></div>`,
		`<ul><li><a href="/">Home</a></li><li><a href="/x">X</a></li></ul>`,
		`<p><strong>a</strong> <em>b</em> c</p>`,
		`<script>if (a < b && c > d) { x = "</div>"; }</script><div>after</div>`,
		`<style>p > a { color: red }</style><pre>  keep
   this  </pre>`,
		`<textarea>  <b>raw</b>  </textarea><title>T &amp; t</title>`,
		`<!-- a comment --><br><img src="a.png" alt="x>y"><hr/>`,
		`<div data-x='a>b' title="c<d">text</div>`,
		`<table><tr><td>1</td><td>2</td></tr></table>`,
		`unclosed <div><span>x`,
		`</stray> text <<>> & done`,
	}
	for i, in := range inputs {
		fmt.Printf("--- %d\n%s\n", i, element.PrettyHTML(in))
	}
}
