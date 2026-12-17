package components

import (
	"strings"
	"testing"

	"github.com/rohanthewiz/element"
)

func TestModal_Render(t *testing.T) {
	b := element.NewBuilder()
	Modal{
		ID:          "confirm",
		Title:       "Confirm Delete",
		Content:     "Are you sure?",
		TriggerText: "Delete",
	}.Render(b)
	got := b.String()

	for _, want := range []string{
		// Trigger
		`popovertarget="confirm"`,
		">Delete</button>",
		// Popover
		`id="confirm"`, `popover="auto"`, `role="dialog"`,
		`aria-labelledby="confirm-title"`,
		`<h3 class="modal-title" id="confirm-title">Confirm Delete</h3>`,
		`popovertargetaction="hide"`,
		`aria-label="Close"`,
		"Are you sure?",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Modal.Render() missing %q\ngot: %s", want, got)
		}
	}
}

func TestModal_NoTrigger(t *testing.T) {
	b := element.NewBuilder()
	Modal{ID: "m1", Content: "body"}.Render(b)
	got := b.String()

	if strings.Contains(got, "modal-trigger") {
		t.Errorf("Modal without TriggerText should not render a trigger, got: %s", got)
	}
	// The close button still targets the popover
	if !strings.Contains(got, `popovertarget="m1"`) {
		t.Errorf("Modal close button should target the popover, got: %s", got)
	}
}

// Without a title there is no element with id "<id>-title", so the dialog
// must not point aria-labelledby at it.
func TestModal_NoTitleOmitsLabelledBy(t *testing.T) {
	b := element.NewBuilder()
	Modal{ID: "m1", Content: "body"}.Render(b)
	got := b.String()

	if strings.Contains(got, "aria-labelledby") || strings.Contains(got, "m1-title") {
		t.Errorf("Modal without Title should not reference a title, got: %s", got)
	}
	if want := `<div class="modal" id="m1" popover="auto" role="dialog">`; !strings.Contains(got, want) {
		t.Errorf("Modal.Render() missing %q\ngot: %s", want, got)
	}
}

// AriaLabel names a dialog that has no title; with a title, the title names
// it (aria-labelledby) and AriaLabel is not written.
func TestModal_AriaLabel(t *testing.T) {
	b := element.NewBuilder()
	Modal{ID: "m2", Content: "body", AriaLabel: `Say "hi"`}.Render(b)
	got := b.String()
	if want := `<div class="modal" id="m2" popover="auto" role="dialog" aria-label="Say &#34;hi&#34;">`; !strings.Contains(got, want) {
		t.Errorf("Modal with AriaLabel missing %q\ngot: %s", want, got)
	}

	b = element.NewBuilder()
	Modal{ID: "m3", Title: "Shown", AriaLabel: "Hidden"}.Render(b)
	got = b.String()
	if !strings.Contains(got, `aria-labelledby="m3-title"`) {
		t.Errorf("Modal with Title should use aria-labelledby, got: %s", got)
	}
	// The close button's aria-label="Close" is expected; the dialog's is not.
	if strings.Contains(got, `aria-label="Hidden"`) {
		t.Errorf("AriaLabel should be ignored when Title is set, got: %s", got)
	}
}
