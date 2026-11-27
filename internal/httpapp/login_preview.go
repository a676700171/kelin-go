package httpapp

import (
	"context"
	"net/http"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// LoginPreviewFlow is a read-only, blank-site rendering profile. It deliberately
// has no repository, credential checker, session store or identity dependency.
// Unsupported PageWap context stays pending instead of fabricating site data.
type LoginPreviewFlow struct{}

func readOnlyWAPQuery(r *http.Request) (legacy.RequestValues, error) {
	if r.Method != http.MethodGet || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		return legacy.RequestValues{}, ErrCompatibilityPending
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil || len(values.RawValue("action")) != 0 {
		return legacy.RequestValues{}, ErrCompatibilityPending
	}
	return values, nil
}

func (LoginPreviewFlow) ServeLogin(_ context.Context, r *http.Request, kind LoginKind) (Response, error) {
	if kind == AdminLogin {
		if r.Method != http.MethodGet || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
			return Response{}, ErrCompatibilityPending
		}
		return Response{Status: http.StatusOK, Header: http.Header{
			"Content-Type":  {"text/html; charset=utf-8"},
			"Cache-Control": {"no-cache"},
		}, Body: []byte(render.AdminLoginBranded(""))}, nil
	}
	if kind != WAPLogin {
		return Response{}, ErrCompatibilityPending
	}
	values, err := readOnlyWAPQuery(r)
	if err != nil {
		return Response{}, err
	}
	// Until site/default-UA selection is restored, callers must explicitly supply
	// a numeric site and a guest SID for the blank CSS/UA profile.
	filter := legacy.InputFilter{}
	site, err := values.GetRequestValue("siteid", filter, false)
	if err != nil || !previewSiteID(site.String()) {
		return Response{}, ErrCompatibilityPending
	}
	classID := values.RawValue("classid").String()
	if classID != "" && classID != "0" {
		return Response{}, ErrCompatibilityPending
	}
	sid := values.RawValue("sid")
	parts := strings.Split(sid.String(), "-")
	if len(parts) != 6 || parts[0] != "" || parts[2] != "0" || parts[4] != "0" || parts[5] != "240" {
		return Response{}, ErrCompatibilityPending
	}
	if !strings.Contains("1234", parts[1]) || len(parts[1]) != 1 || !strings.Contains("012", parts[3]) || len(parts[3]) != 1 {
		return Response{}, ErrCompatibilityPending
	}
	state := auth.SIDReadState{SIDTemp: sid, SID1: legacy.Text{}, SiteID: site, TJ: legacy.Text{}}
	auth.ReadSIDFields(&state, nil)
	input, err := auth.PrepareWAPLogin(values, filter)
	if err != nil || input.Action.String() != "" {
		return Response{}, ErrCompatibilityPending
	}
	backURL, err := auth.PrepareWAPBackURL(values, site)
	if err != nil {
		return Response{}, ErrCompatibilityPending
	}
	// Match the original explicit HTTP_HOST profile, not proxy scheme headers.
	if r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") {
		return Response{}, ErrCompatibilityPending
	}
	// PD remains false in this blank preview; it is not a license/site lookup.
	p := render.LoginPage{
		Ver: state.Ver.String(), Lang: state.Lang.String(), SiteID: site.String(), ClassID: "0",
		SID: sid.String(), HTTPStart: "http://" + r.Host + "/", BackURL: backURL.String(),
		LoginName: input.LoginName.String(), Password: input.Password.String(),
	}
	contentType := "text/html; charset=utf-8"
	if p.Ver == "1" {
		contentType = "text/vnd.wap.wml; charset=utf-8"
	}
	return Response{Status: http.StatusOK, Header: http.Header{"Content-Type": {contentType}, "Cache-Control": {"no-store"}},
		Body: []byte(render.BlankSiteLogin(p))}, nil
}

func previewSiteID(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	_, err := legacy.ParseInt64(s)
	return err == nil
}
