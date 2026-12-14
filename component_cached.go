package element

import (
	"bytes"
	"sync"
	"sync/atomic"
)

// cachedComponent wraps a Component, rendering it once
// and replaying the cached bytes on subsequent renders
//
// It does not use sync.Once. If the component panicked during its first
// render, Once would still count that render as done, and every later Render
// would replay an empty cache for the life of the process. Here done is set
// only after the render returns, so a panic leaves the cache unfilled and the
// next Render tries again. The panic itself still reaches the caller.
//
//	Render ── done? ──yes──▶ write out                 (lock-free fast path)
//	            │no
//	            ▼
//	          fill(): lock ─▶ done? ─yes─▶ unlock       (another goroutine won)
//	                            │no
//	                            ▼
//	                          render into a silent builder, copy to out,
//	                          done = true, unlock
//
// out is written before done is stored and read only after done is loaded as
// true, so the atomic orders the two and the fast path needs no lock.
type cachedComponent struct {
	comp Component
	done atomic.Bool
	mu   sync.Mutex // serializes fill so the component renders once
	out  []byte
}

// Cached wraps a component so it is rendered once, with the output bytes
// reused on every subsequent Render. Use it for static components
// (nav bars, footers, icon sets) that are expensive to build but don't change.
//
// The wrapper is safe for concurrent use.
// In debug mode the underlying component is rendered fresh each time
// so element concerns are still tracked.
// If the first render panics, nothing is cached and the next Render retries.
// Cached(nil) renders nothing.
//
// Example:
//
//	var footer = element.Cached(Footer{})
//	// in a handler
//	b.Body().R(
//		content.Render(b),
//		footer.Render(b),
//	)
func Cached(comp Component) Component {
	return &cachedComponent{comp: comp}
}

func (c *cachedComponent) Render(b *Builder) (x any) {
	if c.comp == nil {
		return
	}
	// The builder's own switch, so a builder exempt from debug mode (the
	// report's own, see Builder.noDebug) still gets the cached bytes.
	if b.debugOn() {
		return c.comp.Render(b)
	}

	if !c.done.Load() {
		c.fill()
	}

	_ = b.WriteBytes(c.out)
	return
}

// fill renders the component once and caches its output.
//
// It renders into a silent builder, not a pooled one: the cache is kept for
// the life of the process, so it must hold production output whatever the
// debug mode. A pooled builder would follow the global flag, and debug mode
// switched on during this one render would cache data-ele-id attributes for
// good. A fresh builder costs a few allocations, once.
func (c *cachedComponent) fill() {
	c.mu.Lock()
	defer c.mu.Unlock() // deferred, so a panicking Render does not leave it locked

	if c.done.Load() {
		return // filled while we waited for the lock
	}

	cb := newSilentBuilder()
	c.comp.Render(cb)
	c.out = bytes.Clone(cb.Bytes())
	c.done.Store(true)
}
