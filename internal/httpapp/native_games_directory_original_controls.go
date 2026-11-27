package httpapp

import (
	"net/http"
	"net/url"

	"kelin-go/internal/frontend"
)

// The directory's installed GET owner remains authoritative during DOM projection.
type nativeGamesDirectoryOriginalControls struct {
	Controls NativeGamesDirectoryControls
}

var _ NativeGamesOriginalControlSource = nativeGamesDirectoryOriginalControls{}

func (c nativeGamesDirectoryOriginalControls) OriginalGamesControlInstalled(method, path string) bool {
	if method != http.MethodGet || nativeMemberLoginMissing(c.Controls) {
		return false
	}
	target, err := frontend.NativePageURL(path)
	if err != nil {
		return false
	}
	u, err := url.Parse(target)
	if err != nil || target != path || u.Path != path || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return c.Controls.InstalledGamesControl(path)
}
