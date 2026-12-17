package element

import (
	"bytes"
	"sync"
	"testing"
)

func TestAcquireBuilder(t *testing.T) {
	b := AcquireBuilder()
	if b == nil {
		t.Fatal("AcquireBuilder returned nil")
	}
	defer ReleaseBuilder(b)

	// Verify the builder works correctly
	b.Div("class", "test").R(
		b.P().T("Hello"),
	)

	result := b.String()
	expected := `<div class="test"><p>Hello</p></div>`
	if result != expected {
		t.Errorf("unexpected output: got %q, want %q", result, expected)
	}
}

func TestReleaseBuilderNil(t *testing.T) {
	// Should not panic on nil
	ReleaseBuilder(nil)
}

func TestPooledBuilderIsReset(t *testing.T) {
	// Get a builder and use it
	b1 := AcquireBuilder()
	b1.Div().T("first content")
	content1 := b1.String()
	if content1 != "<div>first content</div>" {
		t.Errorf("first builder output wrong: %q", content1)
	}
	ReleaseBuilder(b1)

	// Get another builder (likely the same one from pool)
	b2 := AcquireBuilder()
	b2.Span().T("second")
	result := b2.String()
	defer ReleaseBuilder(b2)

	// Should NOT contain content from previous use
	expected := "<span>second</span>"
	if result != expected {
		t.Errorf("builder not properly reset, got %q, want %q", result, expected)
	}
}

func TestPoolConcurrentAccess(t *testing.T) {
	var wg sync.WaitGroup
	iterations := 1000

	for i := 0; i < iterations; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			b := AcquireBuilder()
			b.Div().F("Item %d", n)
			result := b.String()
			if result == "" {
				t.Error("empty result from concurrent builder")
			}
			ReleaseBuilder(b)
		}(i)
	}

	wg.Wait()
}

func TestPoolMultipleAcquireRelease(t *testing.T) {
	// Acquire and release multiple times to exercise the pool
	for i := 0; i < 100; i++ {
		b := AcquireBuilder()
		b.P().F("iteration %d", i)
		_ = b.String()
		ReleaseBuilder(b)
	}
}

func TestPooledBuilderFunctionality(t *testing.T) {
	b := AcquireBuilder()
	defer ReleaseBuilder(b)

	// Test various builder methods work correctly
	b.Html().R(
		b.Head().R(
			b.Title().T("Test Page"),
		),
		b.Body().R(
			b.Div("id", "main").R(
				b.H1().T("Hello"),
				b.P("class", "intro").T("Welcome"),
				b.Ul().R(
					b.Li().T("Item 1"),
					b.Li().T("Item 2"),
				),
			),
		),
	)

	result := b.String()

	// Verify key elements are present
	checks := []string{
		"<html>",
		"<head>",
		"<title>Test Page</title>",
		"<body>",
		`<div id="main">`,
		"<h1>Hello</h1>",
		`<p class="intro">Welcome</p>`,
		"<ul>",
		"<li>Item 1</li>",
		"<li>Item 2</li>",
		"</ul>",
		"</div>",
		"</body>",
		"</html>",
	}

	for _, check := range checks {
		if !contains(result, check) {
			t.Errorf("result missing %q\nfull result: %s", check, result)
		}
	}
}

// acquireMany takes n builders from the pool and puts them back, reporting
// whether target was among them. A builder that was never pooled can never
// come back, so a true result is always a failure. A false one does not prove
// the pool dropped it on purpose (sync.Pool may drop anything), which is why
// TestReleaseBuilderPoolable checks the rule itself.
func acquireMany(n int, target *Builder) (found bool) {
	got := make([]*Builder, 0, n)
	for i := 0; i < n; i++ {
		b := AcquireBuilder()
		found = found || b == target
		got = append(got, b)
	}
	for _, b := range got {
		if b != target {
			ReleaseBuilder(b)
		}
	}
	return found
}

// A builder whose buffer grew past maxPooledBufferCap is left to the GC, so
// one huge render does not stay pinned in the pool.
func TestReleaseBuilderDropsOversized(t *testing.T) {
	if IsDebugMode() {
		t.Skip("nothing is pooled in debug mode")
	}
	big := AcquireBuilder()
	big.Grow(maxPooledBufferCap + 1)
	big.T("x")
	ReleaseBuilder(big)

	if big.Len() != 0 {
		t.Error("a dropped builder is still reset, as documented")
	}
	if acquireMany(8, big) {
		t.Error("oversized builder came back from the pool")
	}
}

// DebugShow's silent builder must never reach the pool: a request given it
// would ignore debug mode.
func TestReleaseBuilderDropsSilent(t *testing.T) {
	if IsDebugMode() {
		t.Skip("nothing is pooled in debug mode")
	}
	silent := newSilentBuilder()
	ReleaseBuilder(silent)
	if acquireMany(8, silent) {
		t.Error("silent builder came back from the pool")
	}
}

// The deterministic half of the two tests above: the rule ReleaseBuilder
// applies. sync.Pool may drop or reorder anything, so whether a given builder
// comes back from it cannot be asserted directly.
func TestReleaseBuilderPoolable(t *testing.T) {
	if IsDebugMode() {
		t.Skip("nothing is pooled in debug mode")
	}
	withCap := func(c int) *Builder {
		b := NewBuilder()
		b.buf = *bytes.NewBuffer(make([]byte, 0, c)) // make gives exactly this cap
		return b
	}

	for _, tc := range []struct {
		name string
		b    *Builder
		want bool
	}{
		{"new", NewBuilder(), true},
		{"at the cap", withCap(maxPooledBufferCap), true},
		{"one byte past the cap", withCap(maxPooledBufferCap + 1), false},
		{"silent", newSilentBuilder(), false},
	} {
		if got := keepInPool(tc.b); got != tc.want {
			t.Errorf("%s (cap %d): keepInPool = %v, want %v", tc.name, tc.b.s.Cap(), got, tc.want)
		}
	}

	DebugSet()
	defer DebugClear()
	if keepInPool(NewBuilder()) {
		t.Error("a builder was kept in the pool in debug mode")
	}
}

// AcquireBuilder resets whatever the pool hands it, even a builder that got
// there without going through ReleaseBuilder.
func TestAcquireBuilderResets(t *testing.T) {
	dirty := NewBuilder()
	dirty.T("left over")
	builderPool.Put(dirty)

	for i := 0; i < 4; i++ {
		b := AcquireBuilder()
		if b.Len() != 0 {
			t.Errorf("acquired a builder holding %q", b.String())
		}
		defer ReleaseBuilder(b)
	}
}

// Helper function to check if a string contains a substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// Benchmarks

// BenchmarkBuilderAllocation benchmarks creating new builders each time
func BenchmarkBuilderAllocation(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		builder := NewBuilder()
		builder.Div("class", "container").R(
			builder.P().T("Hello, World!"),
			builder.Ul().R(
				builder.Li().T("Item 1"),
				builder.Li().T("Item 2"),
				builder.Li().T("Item 3"),
			),
		)
		_ = builder.String()
	}
}

// BenchmarkBuilderPooled benchmarks using pooled builders
func BenchmarkBuilderPooled(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		builder := AcquireBuilder()
		builder.Div("class", "container").R(
			builder.P().T("Hello, World!"),
			builder.Ul().R(
				builder.Li().T("Item 1"),
				builder.Li().T("Item 2"),
				builder.Li().T("Item 3"),
			),
		)
		_ = builder.String()
		ReleaseBuilder(builder)
	}
}

// BenchmarkBuilderPooledParallel benchmarks pooled builders under concurrent load
func BenchmarkBuilderPooledParallel(b *testing.B) {
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			builder := AcquireBuilder()
			builder.Div("class", "container").R(
				builder.P().T("Hello, World!"),
			)
			_ = builder.String()
			ReleaseBuilder(builder)
		}
	})
}

// BenchmarkBuilderAllocationParallel benchmarks new builders under concurrent load
func BenchmarkBuilderAllocationParallel(b *testing.B) {
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			builder := NewBuilder()
			builder.Div("class", "container").R(
				builder.P().T("Hello, World!"),
			)
			_ = builder.String()
		}
	})
}

// BenchmarkBuilderLargePage benchmarks building a larger page
func BenchmarkBuilderLargePage(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		builder := NewBuilder()
		buildLargePage(builder)
		_ = builder.String()
	}
}

// BenchmarkBuilderLargePagePooled benchmarks building a larger page with pooling
func BenchmarkBuilderLargePagePooled(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		builder := AcquireBuilder()
		buildLargePage(builder)
		_ = builder.String()
		ReleaseBuilder(builder)
	}
}

// buildLargePage generates a more realistic page structure for benchmarking
func buildLargePage(b *Builder) {
	b.Html().R(
		b.Head().R(
			b.Title().T("Benchmark Page"),
			// Void tags are terminated with .R(), the recommended usage
			// (CLAUDE.md), so the benchmark measures that path. Passing an
			// unterminated Element to R boxes the 80-byte value into an `any`,
			// and its attribute slice escapes with it: 2 heap allocs per <meta>
			// here (5 allocs/op instead of 1). That cost is a documented
			// property of the API, not a rendering cost, so it is kept out of
			// the page benchmark.
			b.Meta("charset", "utf-8").R(),
			b.Meta("name", "viewport", "content", "width=device-width").R(),
		),
		b.Body().R(
			b.Header().R(
				b.Nav().R(
					b.A("href", "/").T("Home"),
					b.A("href", "/about").T("About"),
					b.A("href", "/contact").T("Contact"),
				),
			),
			b.Main().R(
				b.H1().T("Welcome"),
				b.P().T("This is a benchmark page with various elements."),
				b.Div("class", "content").R(
					buildTable(b),
					buildList(b),
				),
			),
			b.Footer().R(
				b.P().T("Copyright 2024"),
			),
		),
	)
}

func buildTable(b *Builder) any {
	return b.Table("class", "data-table").R(
		b.THead().R(
			b.Tr().R(
				b.Th().T("Name"),
				b.Th().T("Value"),
				b.Th().T("Status"),
			),
		),
		b.TBody().R(
			b.Tr().R(b.Td().T("Row 1"), b.Td().T("100"), b.Td().T("Active")),
			b.Tr().R(b.Td().T("Row 2"), b.Td().T("200"), b.Td().T("Pending")),
			b.Tr().R(b.Td().T("Row 3"), b.Td().T("300"), b.Td().T("Active")),
			b.Tr().R(b.Td().T("Row 4"), b.Td().T("400"), b.Td().T("Inactive")),
			b.Tr().R(b.Td().T("Row 5"), b.Td().T("500"), b.Td().T("Active")),
		),
	)
}

func buildList(b *Builder) any {
	return b.Ul("class", "feature-list").R(
		b.Li().T("Feature One"),
		b.Li().T("Feature Two"),
		b.Li().T("Feature Three"),
		b.Li().T("Feature Four"),
		b.Li().T("Feature Five"),
	)
}
