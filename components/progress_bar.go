package components

import (
	"strconv"

	"github.com/rohanthewiz/element"
)

// -----------------------------------------------------------------------------
// Progress Bar Component
// -----------------------------------------------------------------------------

// ProgressBar renders a horizontal progress indicator with proper ARIA
// attributes. It is div-based (rather than <progress>) so it can be fully
// styled with the .progress and .progress-fill classes.
type ProgressBar struct {
	Value     int    // Current value
	Max       int    // Maximum value (default 100)
	Label     string // Accessible label describing what is progressing
	ShowValue bool   // Show the percentage as text inside the bar
	Class     string // Additional CSS classes
}

// Render implements the element.Component interface.
func (p ProgressBar) Render(b *element.Builder) (x any) {
	maxVal := p.Max
	if maxVal <= 0 {
		maxVal = 100
	}
	val := min(max(p.Value, 0), maxVal)
	pct := percentOf(val, maxVal)

	barClass := "progress"
	if p.Class != "" {
		barClass += " " + p.Class
	}

	attrs := []string{
		"class", barClass,
		"role", "progressbar",
		"aria-valuenow", strconv.Itoa(val),
		"aria-valuemin", "0",
		"aria-valuemax", strconv.Itoa(maxVal),
	}
	if p.Label != "" {
		attrs = append(attrs, "aria-label", p.Label)
	}

	b.Div(attrs...).R(
		b.DivClass("progress-fill", "style", "width:"+strconv.Itoa(pct)+"%").R(
			b.Wrap(func() {
				if p.ShowValue {
					b.T(strconv.Itoa(pct) + "%")
				}
			}),
		),
	)
	return
}

// percentOf returns val*100/maxVal, truncated, for 0 <= val <= maxVal and
// maxVal > 0, without overflowing.
//
// val*100 overflows int for val > MaxInt/100: about 21 million where int is
// 32 bits (386, 32-bit ARM), and about 9.2e16 where it is 64. On overflow
// the product wraps, so a full bar at math.MaxInt came out as "width:0%".
//
// The product is done in int64, which covers every 32-bit int. Past
// MaxInt64/100 (only reachable with a 64-bit int) maxVal is divided by 100
// first instead. maxVal >= val > MaxInt64/100 there, so maxVal/100 is not 0,
// and dropping maxVal's last two digits moves the quotient by under 1e-13 of
// a percentage point: the truncated result can be off by one at most, and
// stays <= 100 (maxVal = 100q + r with r < 100 < q, so maxVal/q < 101).
func percentOf(val, maxVal int) int {
	const maxSafe = (1<<63 - 1) / 100 // largest int64 that can be multiplied by 100
	if v := int64(val); v <= maxSafe {
		return int(v * 100 / int64(maxVal))
	}
	return int(int64(val) / (int64(maxVal) / 100))
}
