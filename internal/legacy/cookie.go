package legacy

import (
	"errors"
	"strings"
	"time"
)

var ErrLegacyDateRange = errors.New("legacy DateTime.AddYears bounds failure")

// SIDCookie models only the response cookies written by WapLogin.checkUser
// with the observed System.Web defaults. It is not a general cookie parser.
// Path=/, Domain unset, HttpOnly=false, Secure=false, SameSite omitted.
type SIDCookie struct {
	Name, Value string
	Expires     *time.Time
}

// Header preserves the reference's spelling, date syntax and raw value. Go's
// http.Cookie.String rejects ':' in a name and quotes/sanitizes some values.
// This must not be treated as validation of untrusted HTTP input; the restored
// PageWap and HTTP transport boundaries must be verified before enabling login.
func (c SIDCookie) Header() string {
	var b strings.Builder
	b.WriteString(c.Name)
	b.WriteByte('=')
	b.WriteString(c.Value)
	if c.Expires != nil {
		b.WriteString("; expires=")
		b.WriteString(c.Expires.UTC().Format("Mon, 02-Jan-2006 15:04:05 GMT"))
	}
	b.WriteString("; path=/")
	return b.String()
}

// AddLegacyYear clamps February 29 to February 28 rather than Go AddDate's
// normalization to March 1. Business calendar arithmetic always uses Shanghai.
func AddLegacyYear(t time.Time) (time.Time, error) {
	t = t.In(Shanghai())
	if t.Year() < 1 || t.Year() >= 9999 {
		return time.Time{}, ErrLegacyDateRange
	}
	year, month, day := t.Year()+1, t.Month(), t.Day()
	if month == time.February && day == 29 {
		day = 28
	}
	return time.Date(year, month, day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location()), nil
}
