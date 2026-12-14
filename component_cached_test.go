package element

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// countingComp tracks how many times Render is actually invoked
type countingComp struct {
	renders atomic.Int32
}

func (c *countingComp) Render(b *Builder) (x any) {
	c.renders.Add(1)
	b.DivClass("cached-widget").R(
		b.Span().T("static content"),
	)
	return
}

func TestCachedRendersOnce(t *testing.T) {
	comp := &countingComp{}
	cached := Cached(comp)

	want := `<div class="cached-widget"><span>static content</span></div>`

	for i := 0; i < 5; i++ {
		b := NewBuilder()
		cached.Render(b)
		if got := b.String(); got != want {
			t.Fatalf("render %d: got %q, want %q", i, got, want)
		}
	}

	if n := comp.renders.Load(); n != 1 {
		t.Errorf("expected underlying component to render once, rendered %d times", n)
	}
}

func TestCachedInRenderTree(t *testing.T) {
	cached := Cached(&countingComp{})

	b := NewBuilder()
	b.Body().R(
		b.H1().T("Title"),
		cached.Render(b),
	)

	want := `<body><h1>Title</h1><div class="cached-widget"><span>static content</span></div></body>`
	if got := b.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCachedConcurrent(t *testing.T) {
	comp := &countingComp{}
	cached := Cached(comp)

	want := `<div class="cached-widget"><span>static content</span></div>`

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				b := AcquireBuilder()
				cached.Render(b)
				if got := b.String(); got != want {
					t.Errorf("got %q, want %q", got, want)
				}
				ReleaseBuilder(b)
			}
		}()
	}
	wg.Wait()

	if n := comp.renders.Load(); n != 1 {
		t.Errorf("expected underlying component to render once, rendered %d times", n)
	}
}

// In debug mode the cache is bypassed so concern tracking still works
func TestCachedBypassesCacheInDebugMode(t *testing.T) {
	DebugSet()
	defer DebugClear()

	comp := &countingComp{}
	cached := Cached(comp)

	for i := 0; i < 3; i++ {
		b := NewBuilder()
		cached.Render(b)
		if got := b.String(); !strings.Contains(got, "static content") {
			t.Fatalf("render %d: unexpected output %q", i, got)
		}
	}

	if n := comp.renders.Load(); n != 3 {
		t.Errorf("expected 3 renders in debug mode, got %d", n)
	}
}

func TestCachedNil(t *testing.T) {
	b := NewBuilder()
	Cached(nil).Render(b)
	if b.Len() != 0 {
		t.Errorf("Cached(nil) wrote %q", b.String())
	}
}

// panicOnceComp panics on its first render and renders normally after.
type panicOnceComp struct {
	renders atomic.Int32
}

func (c *panicOnceComp) Render(b *Builder) (x any) {
	if c.renders.Add(1) == 1 {
		b.Div().T("partial") // written to the fill builder, which is discarded
		panic("first render fails")
	}
	b.P().T("ok")
	return
}

// A first render that panics must not be cached as empty output (sync.Once
// would have counted it as done): the panic reaches the caller, and the next
// Render tries again and caches that result.
func TestCachedRetriesAfterPanic(t *testing.T) {
	comp := &panicOnceComp{}
	cached := Cached(comp)

	func() {
		defer func() {
			if recover() == nil {
				t.Error("first Render did not panic")
			}
		}()
		cached.Render(NewBuilder())
	}()

	for i := 0; i < 3; i++ {
		b := NewBuilder()
		cached.Render(b)
		if got := b.String(); got != "<p>ok</p>" {
			t.Fatalf("render %d after the panic: got %q, want <p>ok</p>", i, got)
		}
	}
	if n := comp.renders.Load(); n != 2 {
		t.Errorf("component rendered %d times, want 2 (the panic, then once into the cache)", n)
	}
}

// The cache keeps production output whatever the debug mode. A builder
// exempt from debug mode (DebugShow's) uses the cache while debug mode is on,
// and what it fills the cache with must not carry data-ele-id attributes,
// since those would then be served after debug mode is switched off.
func TestCachedNeverCachesDebugOutput(t *testing.T) {
	DebugSet()
	cached := Cached(&countingComp{})

	silent := newSilentBuilder()
	cached.Render(silent)

	DebugClear()
	b := NewBuilder()
	cached.Render(b)

	want := `<div class="cached-widget"><span>static content</span></div>`
	if silent.String() != want || b.String() != want {
		t.Errorf("got %q (debug on, silent builder) and %q (debug off), want %q both", silent.String(), b.String(), want)
	}
}
