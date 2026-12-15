package components

import (
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/rohanthewiz/element"
)

func TestButton_Render(t *testing.T) {
	tests := []struct {
		name     string
		button   Button
		contains []string
	}{
		{
			name:   "default button",
			button: Button{Text: "Save"},
			contains: []string{
				`<button class="btn btn-primary" type="button">Save</button>`,
			},
		},
		{
			name:   "submit with variant and size",
			button: Button{Text: "Delete", Type: "submit", Variant: "danger", Size: "sm"},
			contains: []string{
				`class="btn btn-danger btn-sm"`, `type="submit"`,
			},
		},
		{
			name:   "disabled button",
			button: Button{Text: "Wait", Disabled: true},
			contains: []string{
				`disabled="disabled"`,
			},
		},
		{
			name:   "link styled as button",
			button: Button{Text: "Docs", Href: "/docs", Variant: "secondary"},
			contains: []string{
				`<a class="btn btn-secondary" href="/docs" role="button">Docs</a>`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := element.NewBuilder()
			tt.button.Render(b)
			got := b.String()
			for _, want := range tt.contains {
				if !strings.Contains(got, want) {
					t.Errorf("Button.Render() missing %q\ngot: %s", want, got)
				}
			}
		})
	}
}

func TestBadge_Render(t *testing.T) {
	b := element.NewBuilder()
	Badge{Text: "3 new", Type: AlertSuccess, Pill: true}.Render(b)
	got := b.String()

	if !strings.Contains(got, `<span class="badge badge-success badge-pill">3 new</span>`) {
		t.Errorf("Badge.Render() unexpected output: %s", got)
	}
}

func TestProgressBar_Render(t *testing.T) {
	b := element.NewBuilder()
	ProgressBar{Value: 30, Max: 60, Label: "Upload", ShowValue: true}.Render(b)
	got := b.String()

	for _, want := range []string{
		`role="progressbar"`,
		`aria-valuenow="30"`, `aria-valuemax="60"`,
		`aria-label="Upload"`,
		`style="width:50%"`,
		">50%</div>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ProgressBar.Render() missing %q\ngot: %s", want, got)
		}
	}
}

func TestProgressBar_ClampsValue(t *testing.T) {
	b := element.NewBuilder()
	ProgressBar{Value: 150}.Render(b)
	got := b.String()

	if !strings.Contains(got, `aria-valuenow="100"`) || !strings.Contains(got, "width:100%") {
		t.Errorf("ProgressBar should clamp value to max, got: %s", got)
	}
}

// A full bar at the largest int used to wrap val*100 and render as 0%.
func TestProgressBar_HugeValues(t *testing.T) {
	b := element.NewBuilder()
	ProgressBar{Value: math.MaxInt, Max: math.MaxInt, ShowValue: true}.Render(b)
	got := b.String()

	if !strings.Contains(got, "width:100%") || !strings.Contains(got, ">100%</div>") {
		t.Errorf("ProgressBar at MaxInt/MaxInt should be 100%%, got: %s", got)
	}
}

func TestPercentOf(t *testing.T) {
	tests := []struct{ val, max, want int }{
		{0, 1, 0}, {1, 3, 33}, {2, 3, 66}, {99, 100, 99}, {1, 1, 100},
		// val*100 past MaxInt32: wrapped where int is 32 bits
		{30_000_000, 60_000_000, 50},
		{math.MaxInt32, math.MaxInt32, 100},
		{math.MaxInt32 - 1, math.MaxInt32, 99},
		// val*100 past MaxInt64: wrapped on 64-bit too
		{math.MaxInt, math.MaxInt, 100},
		{0, math.MaxInt, 0},
	}
	for _, tt := range tests {
		if got := percentOf(tt.val, tt.max); got != tt.want {
			t.Errorf("percentOf(%d, %d) = %d, want %d", tt.val, tt.max, got, tt.want)
		}
	}

	// Random values across the whole range, the large ones included: always
	// within [0, 100], and at most 1 from the exact percentage (the
	// documented error past MaxInt64/100; below it the result is exact).
	// int64(math.MaxInt) keeps every value an int on a 32-bit build too.
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 100_000; i++ {
		// The shift spreads maxVal over every magnitude, not just the top
		maxVal := 1 + rng.Int63n(int64(math.MaxInt)>>uint(rng.Intn(63))) // [1, MaxInt>>shift]
		var val int64                                                    // [0, maxVal]
		if maxVal == math.MaxInt64 {
			val = rng.Int63() // maxVal+1 would overflow Int63n's bound
		} else {
			val = rng.Int63n(maxVal + 1)
		}
		got := percentOf(int(val), int(maxVal))
		exact := math.Floor(float64(val) / float64(maxVal) * 100)
		if got < 0 || got > 100 || math.Abs(float64(got)-exact) > 1 {
			t.Fatalf("percentOf(%d, %d) = %d, exact about %v", val, maxVal, got, exact)
		}
		if val <= math.MaxInt64/100 && int64(got) != val*100/maxVal {
			t.Fatalf("percentOf(%d, %d) = %d, want exactly %d", val, maxVal, got, val*100/maxVal)
		}
	}
}
