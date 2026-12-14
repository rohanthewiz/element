package element

import (
	"bytes"
)

// Builder has everything we need for building and rendering HTML
type Builder struct {
	Ele  elementFunc   // function for building an element
	Text textFunc      // function for rendering literal text
	s    *bytes.Buffer // accumulates our output
}

// NewBuilder returns a builder for creating our HTML
func NewBuilder() (b *Builder) {
	b = &Builder{}
	b.s = bytes.NewBuffer(make([]byte, 0, 256))

	// Calls newElement directly, not New, so b.Ele sits at the same stack
	// depth as the builder methods for debug locations (see debugCallerFrame).
	b.Ele = func(el string, attrPairs ...string) Element {
		return newElement(b.s, el, b.debugOn(), attrPairs)
	}
	b.Text = func(attrPairs ...string) (x any) {
		return Text(b.s, attrPairs...)
	}
	return
}

// debugOn reports whether elements made by this builder record debug
// information. The builder methods pass it to newElement, which then needs no
// global lookups of its own; one place to change if a builder should ever be
// exempt from debug mode.
func (b *Builder) debugOn() bool {
	return debugMode.Load()
}

// B is a convenience function for NewBuilder
func B() (b *Builder) {
	return NewBuilder()
}

// Input / 0utput

// WriteString writes directly to the string builder
func (b *Builder) WriteString(s string) (err error) {
	_, err = b.s.WriteString(s)
	return
}

// WriteBytes writes bytes directly to the string builder
func (b *Builder) WriteBytes(byts []byte) (err error) {
	_, err = b.s.Write(byts)
	return
}

// String returns the accumulated string output
func (b *Builder) String() string {
	return b.s.String()
}

// Bytes returns the accumulated buffer as bytes
func (b *Builder) Bytes() []byte {
	return b.s.Bytes()
}

// Reset clears the internal bytes.Buffer
func (b *Builder) Reset() {
	b.s.Reset()
}

// Pretty returns the HTML with pretty formatting (indentation and line breaks)
// This is useful for debugging or when you need human-readable HTML output
func (b *Builder) Pretty() string {
	return PrettyHTML(b.s.String())
}
