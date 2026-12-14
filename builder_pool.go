package element

import "sync"

// maxPooledBufferCap is the largest buffer ReleaseBuilder returns to the pool.
//
// A pooled builder keeps its buffer's capacity, which is the point: the next
// request writes into memory it does not have to grow. But a pool never
// shrinks what it holds, so one unusually large render (a big export, a huge
// table) would otherwise stay pinned for as long as the pool keeps it, and
// every later request would carry that much memory for a page a fraction of
// the size. Builders above the cap are left to the GC instead.
//
// 1 MiB rather than something tighter like 64 KiB: full HTML pages are often
// past 64 KiB, and a cap below a typical page would mean those builders are
// never pooled at all, so every request would regrow its buffer from 256
// bytes, which is the cost the pool exists to avoid.
const maxPooledBufferCap = 1 << 20

// builderPool is a pool of reusable Builder instances.
// Using a pool reduces allocation pressure in high-throughput scenarios
// by reusing Builder instances across requests.
var builderPool = sync.Pool{
	New: func() any {
		return NewBuilder()
	},
}

// AcquireBuilder gets a Builder from the pool, or creates a new one if the pool is empty.
// The returned Builder is reset and ready for use.
//
// Usage:
//
//	b := element.AcquireBuilder()
//	defer element.ReleaseBuilder(b)
//	// ... use builder ...
//	html := b.String()
//
// For high-throughput HTTP handlers, using AcquireBuilder/ReleaseBuilder
// reduces GC pressure compared to creating new builders with NewBuilder().
func AcquireBuilder() *Builder {
	b := builderPool.Get().(*Builder)
	// ReleaseBuilder already resets, so this is normally a no-op (Reset on an
	// empty buffer only zeroes two fields). It is here so a builder that
	// reached the pool by some other path still comes out empty, as
	// documented above.
	b.Reset()
	return b
}

// ReleaseBuilder returns a Builder to the pool for reuse.
// After calling ReleaseBuilder, the Builder must not be used again.
//
// The builder is automatically reset before being returned to the pool.
// In debug mode, builders are not pooled to prevent cross-request debug state confusion.
// Builders whose buffer grew past maxPooledBufferCap are not pooled either.
func ReleaseBuilder(b *Builder) {
	if b == nil {
		return
	}

	b.Reset()

	if !keepInPool(b) {
		return
	}
	builderPool.Put(b)
}

// keepInPool reports whether a released builder goes back to the pool.
//   - In debug mode, don't pool builders to avoid debug state leaking between requests.
//   - A silent builder (DebugShow's) is never pooled: it would hand a later
//     request a builder that ignores debug mode.
//   - A builder past maxPooledBufferCap is left to the GC. Reset keeps the
//     buffer's capacity, so its capacity is what it would hold on to in the pool.
func keepInPool(b *Builder) bool {
	return !IsDebugMode() && !b.noDebug && b.s.Cap() <= maxPooledBufferCap
}
