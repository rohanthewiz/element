// Renders every component in the components package with its options
// switched on, so the interpreted output can be compared byte for byte with
// the compiled output. A component that yaegi mis-evaluates (the switch bug
// in N-028 is the kind of thing this catches) shows up as a diff.
package main

import (
	"fmt"

	"github.com/rohanthewiz/element"
	"github.com/rohanthewiz/element/components"
)

func main() {
	b := element.NewBuilder()
	opts := []components.SelectOption{
		{Value: "go", Label: "Go"},
		{Value: "rs", Label: "Rust"},
		{Value: "c", Disabled: true},
	}
	b.Div().R(
		components.Accordion{Exclusive: true, Name: "faq", Items: []components.AccordionItem{
			{Title: "One", Content: "First", Open: true},
			{Title: "Two", Content: "Second"},
		}}.Render(b),
		components.Alert{Type: components.AlertWarning, Title: "Careful", Message: "Low disk", Dismissible: true}.Render(b),
		components.Alert{Type: components.AlertError, Message: "Failed"}.Render(b),
		components.Badge{Text: "new", Type: components.AlertSuccess, Pill: true}.Render(b),
		components.Breadcrumb{Separator: "›", Items: []components.BreadcrumbItem{
			{Label: "Home", Href: "/"}, {Label: "Docs", Href: "/docs"}, {Label: "Here"},
		}}.Render(b),
		components.Button{Text: "Go", Variant: "primary", Size: "lg", Disabled: true, Attrs: []string{"data-x", "1"}}.Render(b),
		components.Button{Text: "Link", Href: "/a?b=1&c=2"}.Render(b),
		components.Card{Title: "Card", Body: "Body text", Footer: "Foot"}.Render(b),
		components.CheckboxField{Label: "Agree", Name: "agree", Checked: true, Required: true, HelpText: "Please", Error: "Must agree"}.Render(b),
		components.DefinitionList{Items: []components.Definition{{Term: "Go", Definition: "A language"}}}.Render(b),
		components.Dropdown{Label: "Menu", Items: []components.DropdownItem{
			{Label: "A", Href: "/a"}, {Divider: true}, {Label: "B", Href: "/b"},
		}}.Render(b),
		components.FormField{Label: "Email", Name: "email", Type: "email", Placeholder: "you@example.com", Value: `a"b`, Required: true, Error: "Bad"}.Render(b),
		components.Modal{ID: "m1", Title: "Hello", Content: "Modal body", TriggerText: "Open"}.Render(b),
		components.Modal{ID: "m2", Content: "No title", AriaLabel: "Untitled"}.Render(b),
		components.MultiCheckbox{ID: "langs", Name: "langs", Label: "Languages", Columns: 2, MaxCount: 2,
			Options: []components.CheckOption{
				{Value: "go", Label: "Go", Count: 3, Checked: true},
				{Value: "rs", Label: "Rust", Title: "Rust lang"},
				{Value: "c", Label: "C", Disabled: true},
			}, Selected: []string{"rs"}, HelpText: "Pick two"}.Render(b),
		components.Nav{Brand: "Site", BrandHref: "/", Items: []components.NavItem{
			{Label: "Home", Href: "/", Active: true}, {Label: "About", Href: "/about"},
		}}.Render(b),
		components.Pagination{CurrentPage: 4, TotalPages: 9, BaseURL: "/list?page=", ShowFirst: true, ShowLast: true}.Render(b),
		components.Pagination{CurrentPage: 99, TotalPages: 3, BaseURL: "/p/"}.Render(b),
		components.ProgressBar{Value: 33, Max: 120, Label: "Upload", ShowValue: true}.Render(b),
		components.ProgressBar{Value: 500, Max: 100}.Render(b),
		components.RadioGroup{Legend: "Lang", Name: "lang", Options: opts, Selected: "rs", Inline: true, Required: true}.Render(b),
		components.SelectField{Label: "Lang", Name: "lang", Options: opts, Selected: "go", Prompt: "Choose"}.Render(b),
		components.Table{
			Columns:    []components.Column{{Header: "Name"}, {Header: "Score", Align: "right"}},
			Rows:       [][]any{{"Ann", 3}, {"Bo", 4.5}, {"Cy", nil}},
			FooterRows: [][]any{{"Total", 7.5}},
			Caption:    "Scores", Striped: true, Bordered: true, Hover: true, Responsive: true,
			RowClass: func(i int, row []any) string {
				if i%2 == 0 {
					return "even"
				}
				return ""
			},
		}.Render(b),
		components.Table{Headers: []string{"Empty"}, EmptyMessage: "Nothing here"}.Render(b),
		components.Tabs{ID: "t", Active: 1, Items: []components.Tab{{Label: "A", Content: "a"}, {Label: "B", Content: "b"}}}.Render(b),
		components.TextAreaField{Label: "Bio", Name: "bio", Rows: 4, Value: "<hi>"}.Render(b),
	)
	fmt.Println(b.String())
}
