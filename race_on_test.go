//go:build race

package element

// raceEnabled reports whether the tests were built with -race. Allocation
// counts differ under the race detector: its instrumentation adds some, and
// sync.Pool drops a random quarter of Puts (so fmt's printer pool misses).
// Tests that pin a count skip under it; a plain go test still enforces them.
const raceEnabled = true
