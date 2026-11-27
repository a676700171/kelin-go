package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeWaBaoManagementProjection(ctx context.Context, r *http.Request, p NativeWaBaoRequest, page frontend.WaBaoPage, failure *NativeWaBaoManagerFailure) (*frontend.WaBaoManagementPasswordView, error) {
	if ctx == nil || r == nil || r.URL == nil || p.resolved == nil || p.session == nil || p.resolved.envelope.Site == nil || p.Version == "1" || failure == nil {
		return nil, auth.ErrNativeWaBaoDependency
	}
	if page != frontend.WaBaoRanking && page != frontend.WaBaoRebate {
		return nil, auth.ErrNativeWaBaoDependency
	}
	v := &frontend.WaBaoManagementPasswordView{PageContext: frontend.ClonePageContext(p.Context), Page: page, SourceVersion: "2", OriginalPromptConfirmed: true, TerminalConfirmed: true}
	site, class := p.Actor.SiteID, int64(0)
	var err error
	class, err = legacy.ParseInt64(p.Context.ClassID)
	if err != nil {
		return nil, err
	}
	open, err := p.members.setting("KL_Open_Web")
	if err != nil {
		return nil, err
	}
	layout := NativeMemberLayoutSource{OpenWeb: open.String(), Templates: p.members.Templates}
	switch failure.Outcome {
	case "ROLE_FORBIDDEN":
		v.Prompt = frontend.WaBaoManagementRoleForbidden
		title, message := "\u63d0\u793a\u4fe1\u606f", "\u60a8\u6ca1\u6709\u6743\u9650\uff01"
		if v.Lang == "1" {
			message = "\u60a8\u6c92\u6709\u6b0a\u9650\uff01"
		}
		if v.Lang == "2" {
			title, message = "show Tip", "You do not have permission!"
		}
		v.DenialTitle, v.Denial = title, nativeWaBaoText(message)
		v.DenialBackURL = nativeWaBaoPath(frontend.WaBaoIndex) + "?" + url.Values{"siteid": {v.SiteID}, "classid": {v.ClassID}}.Encode()
		v.DenialHomeURL = "/wapindex.html?" + url.Values{"siteid": {v.SiteID}}.Encode()
		v.DenialCustomLayout, err = layout.Read(ctx, site, class, p.Version, NativeMemberLayoutListTip)
	case auth.NativeMemberPasswordRequired, auth.NativeMemberPasswordRejected:
		v.Prompt = frontend.WaBaoManagementPasswordPrompt(failure.Outcome)
		v.FormActionURL = nativeWaBaoPath(page)
		v.HomeURL = "/wapindex.html?" + url.Values{"siteid": {v.SiteID}}.Encode()
		v.ClientIP = p.Actor.IP
		if p.PasswordIdentity == nil {
			return nil, auth.ErrNativeWaBaoDependency
		}
		// The hint uses the original distinct substring test, not the role gate.
		v.ShowDisableHint = strings.Index("|00|01|", p.PasswordIdentity.ManagerLevel.String()) > 0
		back, e := legacy.WAPPageURLWithCultureIndexOf(legacy.TextFromString(r.URL.Path), p.Values, legacy.TextFromString(v.SiteID), p.members.Matching.IndexOf)
		if e != nil {
			return nil, e
		}
		back, e = p.Filter.ToHtm(back.Replace("needpassword=", "n="))
		if e != nil {
			return nil, e
		}
		back, e = auth.AdminLayoutURLtoWAP(back)
		if e != nil {
			return nil, e
		}
		parts := strings.Split(back.Replace("&amp;", "&").String(), "?")
		if len(parts) != 2 || parts[0] != strings.TrimPrefix(strings.ToLower(nativeWaBaoPath(page)), "/") {
			return nil, auth.ErrNativeWaBaoDependency
		}
		// Original Split('=')[1] and first exact-name deduplication are retained.
		seen := map[string]bool{}
		for _, segment := range strings.Split(parts[1], "&") {
			if strings.Index(segment, "=") <= 0 {
				continue
			}
			field := strings.Split(segment, "=")
			if seen[field[0]] {
				continue
			}
			seen[field[0]] = true
			v.QueryFields = append(v.QueryFields, frontend.NativeHiddenField{Name: field[0], Value: field[1]})
		}
		v.CustomLayout, err = layout.Read(ctx, site, class, p.Version, NativeMemberLayoutView)
	default:
		return nil, auth.ErrNativeWaBaoDependency
	}
	if err != nil {
		return nil, err
	}
	if err = frontend.ValidateWaBaoManagementPasswordView(*v); err != nil {
		return nil, err
	}
	return v, nil
}
