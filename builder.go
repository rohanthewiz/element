package element

import (
	"bytes"
	"io"
)

// Builder has everything we need for building and rendering HTML
//
// The output buffer is embedded by value (buf) rather than allocated on its
// own, so NewBuilder makes one object where it made two. s always points at
// buf; every element and builder method writes through s, which is why a
// Builder must not be copied once made (the copy's s would still point at the
// original's buffer). It is only ever handed around as *Builder.
type Builder struct {
	Ele  elementFunc   // function for building an element
	Text textFunc      // function for rendering literal text
	s    *bytes.Buffer // accumulates our output; always &buf
	buf  bytes.Buffer  // the storage behind s

	// noDebug exempts this builder from debug mode: its elements record no
	// debug info even while debug mode is on. DebugShow renders its report
	// with such a builder (newSilentBuilder), so the report's own elements
	// are not reported, and debug mode no longer has to be switched off
	// globally for the duration, which raced with every other goroutine
	// rendering at the time.
	noDebug bool
}

// NewBuilder returns a builder for creating our HTML
//
// b is a local, not a named result: the b.Ele and b.Text closures capture it,
// and Go captures a variable that is never reassigned by value, but boxes a
// named result on the heap (a variable of its own) so the closures can share
// it. That was one allocation per builder for nothing.
func NewBuilder() *Builder {
	b := &Builder{}
	b.buf.Grow(256)
	b.s = &b.buf

	// Calls newElement directly, not New, so b.Ele sits at the same stack
	// depth as the builder methods for debug locations (see debugCallerFrame).
	b.Ele = func(el string, attrPairs ...string) Element {
		return newElement(b.s, el, b.debugOn(), attrPairs)
	}
	b.Text = func(attrPairs ...string) (x any) {
		return Text(b.s, attrPairs...)
	}
	return b
}

// newSilentBuilder returns a builder whose elements never record debug
// information, whatever the global debug mode (see Builder.noDebug).
func newSilentBuilder() *Builder {
	b := NewBuilder()
	b.noDebug = true
	return b
}

// debugOn reports whether elements made by this builder record debug
// information. The builder methods pass it to newElement, which then needs no
// global lookups of its own. noDebug is tested first so a silent builder
// skips the atomic load.
func (b *Builder) debugOn() bool {
	return !b.noDebug && debugMode.Load()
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

// Len returns the number of bytes written so far.
func (b *Builder) Len() int {
	return b.s.Len()
}

// Grow makes room for at least n more bytes, so a caller who knows roughly
// how big a page will be can size the buffer once rather than let it double
// its way up from 256 bytes.
func (b *Builder) Grow(n int) {
	b.s.Grow(n)
}

// WriteTo writes the accumulated output to w, without the string copy that
// w.Write([]byte(b.String())) or io.WriteString(w, b.String()) would make;
// for an http.ResponseWriter this is the cheapest way out of the builder.
//
// Unlike bytes.Buffer.WriteTo it does not drain the builder: like String and
// Bytes, it leaves the output in place, so it can be read again (Len, String)
// until Reset or ReleaseBuilder. A short write with no error from w is
// reported as io.ErrShortWrite, as io.Writer's contract requires.
func (b *Builder) WriteTo(w io.Writer) (int64, error) {
	out := b.s.Bytes()
	n, err := w.Write(out)
	if err == nil && n < len(out) {
		err = io.ErrShortWrite
	}
	return int64(n), err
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
