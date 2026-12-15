package components

import "github.com/rohanthewiz/element"

// -----------------------------------------------------------------------------
// Alert Component
// -----------------------------------------------------------------------------

// AlertType defines the style/severity of an alert.
type AlertType string

const (
	AlertInfo    AlertType = "info"
	AlertSuccess AlertType = "success"
	AlertWarning AlertType = "warning"
	AlertError   AlertType = "error"
)

// Alert renders a styled notification message.
type Alert struct {
	Type        AlertType         // Alert style (info, success, warning, error)
	Title       string            // Optional title
	Message     string            // Alert message
	Body        element.Component // Alternative: render a component as the alert body
	Dismissible bool              // Whether to show a close button
	Class       string            // Additional CSS classes
}

// Render implements the element.Component interface.
func (a Alert) Render(b *element.Builder) (x any) {
	alertType := a.Type
	if alertType == "" {
		alertType = AlertInfo
	}
	alertClass := "alert alert-" + string(alertType) // concatenation: same output as fmt's %s, no fmt
	if a.Dismissible {
		alertClass += " alert-dismissible"
	}
	if a.Class != "" {
		alertClass += " " + a.Class
	}

	b.DivClass(alertClass, "role", "alert").R(
		// Optional title
		func() (x any) {
			if a.Title != "" {
				b.Strong().T(a.Title)
				b.T(" ")
			}
			return
		}(),
		// Message / body component
		func() (x any) {
			if a.Body != nil {
				a.Body.Render(b)
			} else {
				b.T(a.Message)
			}
			return
		}(),
		// Dismiss button
		func() (x any) {
			if a.Dismissible {
				b.ButtonClass("alert-close", "type", "button", "aria-label", "Close").T("×")
			}
			return
		}(),
	)
	return
}
