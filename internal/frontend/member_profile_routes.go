package frontend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"

	"github.com/gin-gonic/gin"
)

type MemberProfileFrontend struct{ service MemberProfilePageService }

func NewMemberProfileFrontend(service MemberProfilePageService) (*MemberProfileFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native member profile service is required")
	}
	return &MemberProfileFrontend{service: service}, nil
}

func (f *MemberProfileFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{
		{http.MethodGet, MemberProfileDirectoryPath, f.directory},
		{http.MethodPost, MemberProfileDirectoryPath, f.directory},
		{http.MethodGet, MemberProfileDetailsPath, f.details},
		{http.MethodPost, MemberProfileDetailsPath, f.details},
		{http.MethodGet, MemberProfileStylesheetPath, memberProfileStylesheet},
	}
}

// The complete Site owns common assets. Preflight before mutating its engine.
func (f *MemberProfileFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native member profile service and engine are required")
	}
	routes := f.nativeRoutes()
	existing := map[string]bool{}
	for _, route := range r.Routes() {
		existing[route.Method+" "+route.Path] = true
	}
	for _, route := range routes {
		key := route.method + " " + route.path
		if existing[key] {
			return fmt.Errorf("native member profile route already registered: %s", key)
		}
		existing[key] = true
	}
	for _, route := range routes {
		r.Handle(route.method, route.path, route.handler)
	}
	return nil
}

func memberProfileStylesheet(c *gin.Context) {
	data, err := memberProfileAssets.ReadFile("assets/member-profile.css")
	if err != nil {
		memberProfileUnavailable(c)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func memberProfileUnavailable(c *gin.Context) {
	// Do not attach an untrusted service error containing account inputs,
	// passwords, cookies or SQL text to Gin's error/logging middleware.
	unavailable(c, errors.New("native member profile service unavailable"))
}

func memberProfileCookiesValid(cookies []string) bool {
	for _, cookie := range cookies {
		if strings.ContainsAny(cookie, "\r\n") {
			return false
		}
		if _, err := http.ParseSetCookie(cookie); err != nil {
			return false
		}
	}
	return true
}

func memberProfileRedirectValid(target string, depth int) bool {
	if depth > 1 {
		return false
	}
	native, err := NativePageURL(target)
	if err != nil {
		return false
	}
	u, err := url.Parse(native)
	if err != nil || u.Fragment != "" || u.ForceQuery {
		return false
	}
	if u.Path != LoginPath && u.Path != GeneralLoginPath && u.Path != MyFilePath && u.Path != MemberProfileDirectoryPath && u.Path != MemberProfileDetailsPath {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for key, values := range query {
		if len(values) != 1 {
			return false
		}
		switch key {
		case "siteid", "classid":
		case "backurl":
			if !memberProfileRedirectValid(values[0], depth+1) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func memberProfileStatusMatches(outcome MemberProfileOutcome, status int, directory bool) bool {
	switch outcome {
	case MemberProfileForm:
		return status == http.StatusOK
	case MemberProfileUpdated:
		return !directory && status == http.StatusOK
	case MemberProfileInvalid:
		return !directory && (status == http.StatusOK || status == http.StatusBadRequest || status == http.StatusUnprocessableEntity)
	case MemberProfilePasswordRequired, MemberProfilePasswordRejected:
		return !directory && status == http.StatusOK
	case MemberProfileDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case MemberProfilePending:
		return status == http.StatusServiceUnavailable
	default:
		return false
	}
}

func (f *MemberProfileFrontend) directory(c *gin.Context) {
	// Pass the request once. The adapter does not consume its body, choose
	// identity, resolve SID/cookies, alter admission or execute profile writes.
	result, err := f.service.LoadMemberProfileDirectory(c.Request.Context(), c.Request)
	if err != nil || !memberProfileCookiesValid(result.SetCookies) {
		memberProfileUnavailable(c)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, MemberProfileDirectoryView{}) || !memberProfileRedirectValid(result.RedirectURL, 0) {
			memberProfileUnavailable(c)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !memberProfileStatusMatches(result.View.Outcome, result.Status, true) {
		memberProfileUnavailable(c)
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		if err := RenderMemberProfileDirectory(w, result.View); err != nil {
			return errors.New("native profile directory view unavailable")
		}
		return nil
	})
}

func (f *MemberProfileFrontend) details(c *gin.Context) {
	result, err := f.service.LoadMemberProfileDetails(c.Request.Context(), c.Request)
	if err != nil || !memberProfileCookiesValid(result.SetCookies) {
		memberProfileUnavailable(c)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, MemberProfileDetailsView{}) || !memberProfileRedirectValid(result.RedirectURL, 0) {
			memberProfileUnavailable(c)
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if !memberProfileStatusMatches(result.View.Outcome, result.Status, false) {
		memberProfileUnavailable(c)
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		if err := RenderMemberProfileDetails(w, result.View); err != nil {
			return errors.New("native profile details view unavailable")
		}
		return nil
	})
}
