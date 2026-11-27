package httpapp

import (
	"crypto/subtle"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeIdentityDefinitionsDesktopRead struct {
	siteID, sid    string
	resolverValues legacy.RequestValues
}

// Only the original desktop list GET may supply a SID to the existing verifier.
// Keep its input separate from the unchanged cookie-only business/CRUD scalar.
func nativeIdentityDefinitionsDesktopReadInput(r *http.Request, f *nativeIdentityDefinitionsFrame) error {
	if r == nil || r.URL == nil || f == nil {
		return ErrNativeAdminUserEditorRoutesDenied
	}
	hasSID := false
	for _, group := range []legacy.Values{f.values.Query, f.values.Form} {
		for _, field := range group {
			hasSID = hasSID || strings.EqualFold(field.Name.String(), "sid")
		}
	}
	if !hasSID {
		return nil
	}
	if r.Method != http.MethodGet || r.URL.Path != frontend.IdentityDefinitionsPath || len(f.values.Form) != 0 || len(f.values.Query) != 4 {
		return ErrNativeAdminUserEditorRoutesDenied
	}
	seen := map[string]bool{}
	for _, field := range f.values.Query {
		name := field.Name.String()
		if name != "siteid" && name != "classid" && name != "systype" && name != "sid" || seen[name] {
			return ErrNativeAdminUserEditorRoutesDenied
		}
		seen[name] = true
	}
	site := f.values.Query.Get("siteid").String()
	numeric, err := strconv.ParseInt(site, 10, 64)
	sid := f.values.Query.Get("sid").String()
	if err != nil || numeric <= 0 || strconv.FormatInt(numeric, 10) != site || f.values.Query.Get("classid").String() != "0" ||
		f.values.Query.Get("systype").String() != "card" || sid == "" || strings.ContainsAny(sid, "\x00\r\n\t\\") {
		return ErrNativeAdminUserEditorRoutesDenied
	}
	query := make(legacy.Values, 0, 3)
	for _, field := range f.values.Query {
		if field.Name.String() != "sid" {
			query = append(query, legacy.Parameter{Name: slices.Clone(field.Name), Value: slices.Clone(field.Value)})
		}
	}
	original := legacy.RequestValues{Query: make(legacy.Values, len(f.values.Query)), Form: make(legacy.Values, len(f.values.Form))}
	for i, field := range f.values.Query {
		original.Query[i] = legacy.Parameter{Name: slices.Clone(field.Name), Value: slices.Clone(field.Value)}
	}
	for i, field := range f.values.Form {
		original.Form[i] = legacy.Parameter{Name: slices.Clone(field.Name), Value: slices.Clone(field.Value)}
	}
	f.desktopRead = &nativeIdentityDefinitionsDesktopRead{siteID: site, sid: sid, resolverValues: original}
	f.values.Query = query
	return nil
}

func nativeIdentityDefinitionsDesktopReadMatches(expected *nativeIdentityDefinitionsDesktopRead, page nativeMemberResolvedPage) error {
	if expected == nil {
		return nil
	}
	member := page.envelope.Identity.Member
	if page.access != NativeMemberLoginAllowed || page.envelope.Identity.Outcome != auth.NativeMemberIdentityConfirmed || member == nil || page.user == nil || page.envelope.Site == nil {
		return ErrNativeAdminUserEditorRoutesDenied
	}
	identity := member.Record()
	site := strconv.FormatInt(identity.SiteID, 10)
	if site != expected.siteID || page.context.SiteID != site || page.context.ClassID != "0" || page.envelope.Site.UserID != identity.SiteID ||
		page.user.SiteID != identity.SiteID || page.user.UserID != identity.UserID {
		return ErrNativeAdminUserEditorRoutesDenied
	}
	token := member.SID1().String()
	if token == "" {
		return ErrNativeAdminUserEditorRoutesDenied
	}
	// A query-derived display SID cannot independently approve its own suffix.
	// The desktop login supplies this exact suffix, fixed by authentication.
	for _, admitted := range []string{token, token + "-2-0-0-0-320"} {
		if admitted != "" && subtle.ConstantTimeCompare([]byte(expected.sid), []byte(admitted)) == 1 {
			return nil
		}
	}
	return ErrNativeAdminUserEditorRoutesDenied
}
