package auth

import (
	"testing"

	"kelin-go/internal/legacy"
)

func TestAdminCaptchaBranches(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		name                         string
		submitted, configured, saved legacy.Text
		want                         bool
	}{
		{"configured exact", text("Ab 1"), text("Ab 1"), nil, true},
		{"configured case sensitive", text("ab 1"), text("Ab 1"), text("ab 1"), false},
		{"configured ignores session", text("0000"), text("1234"), text("0000"), false},
		{"missing session", text("1234"), text(""), nil, false},
		{"session lower and trim", text("ab12"), text(""), text("  AB12\t"), true},
		{"submitted already prepared", text(" ab12 "), text(""), text("AB12"), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := AdminCaptchaMatches(c.submitted, c.configured, c.saved)
			if err != nil || got != c.want {
				t.Fatalf("got %t, want %t: %v", got, c.want, err)
			}
		})
	}
}
