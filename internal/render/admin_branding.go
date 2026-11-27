package render

import (
	"html"
	"strings"

	"kelin-go/internal/branding"
)

// Keep the original renderer for replay; the running site uses our official link.
func AdminLoginBranded(domain string) string {
	return strings.Replace(AdminLogin(false), `<a href="http://kelink.com">kelink.com</a>`,
		`<a href="`+html.EscapeString(branding.URL(domain))+`">`+html.EscapeString(branding.Domain(domain))+`</a>`, 1)
}
