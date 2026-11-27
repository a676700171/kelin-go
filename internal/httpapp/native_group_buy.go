package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

const NativeGroupBuyPath = "/bbs/togroupbuy.html"

// This backend ABI contains display data only, never a UserInfo/password,
// command, SID authorization certificate or reference configuration.
type NativeGroupBuyPageView struct {
	PageContext                                                frontend.PageContext
	Layout                                                     *frontend.NativePageLayout
	SourceVersion, Info, Error, Num, ToID, BackURL             string
	CurrentRMB, CurrentIdentityName, CurrentExpiry, TargetName string
	Price                                                      int64
	ActorUserID                                                string
	Receipts                                                   []auth.NativeGroupBuyReceipt
	VisitReached, RetryForbidden                               bool
	ExpiryDisplayConfirmed, ExpiryRetryForbidden               bool
	ExpiryReceipt                                              *auth.NativeGroupExpiryReceipt
}

type NativeGroupBuyPageResult struct {
	Status      int
	RedirectURL string
	SetCookies  []string
	View        NativeGroupBuyPageView
}

type NativeGroupBuyService struct {
	Pages    NativeMemberPages
	Sessions *ASPNETSessionStore
	Storage  auth.NativeGroupBuyStore
	Visits   *NativeMemberVisitExecutor
	Now      func() time.Time
	Expiry   *auth.NativeGroupExpiryDisplay
}

func nativeGroupBuyBackURL(filter legacy.NativeMemberInputFilter, raw legacy.Text) (legacy.Text, error) {
	value, err := filter.ToHtm(raw)
	if err != nil {
		return nil, err
	}
	decoded, err := url.QueryUnescape(value.String())
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(decoded, "myfile.aspx?") {
		decoded = "/myfile.html?" + strings.TrimPrefix(decoded, "myfile.aspx?")
	}
	if strings.HasPrefix(decoded, "/myfile.aspx?") {
		decoded = "/myfile.html?" + strings.TrimPrefix(decoded, "/myfile.aspx?")
	}
	u, err := url.Parse(decoded)
	if err != nil || u.IsAbs() || u.Host != "" || u.Opaque != "" || strings.ContainsAny(decoded, "\x00\r\n\\") || !strings.HasPrefix(u.Path, "/") || strings.Contains(strings.ToLower(u.Path), ".aspx") || strings.HasPrefix(u.Path, "//") {
		return nil, auth.ErrNativeGroupBuy
	}
	return legacy.TextFromString(decoded), nil
}

func (s NativeGroupBuyService) ResolveGroupBuyPage(ctx context.Context, r *http.Request) (out NativeGroupBuyPageResult, err error) {
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != NativeGroupBuyPath || r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") || r.Method != http.MethodGet && r.Method != http.MethodPost || s.Sessions == nil || s.Storage == nil || s.Now == nil || s.Visits == nil {
		return out, auth.ErrNativeGroupBuy
	}
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil {
			return out, err
		}
		if len(body) > maxLegacyFormSize {
			return out, auth.ErrNativeGroupBuy
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return out, err
	}
	var cookie *string
	if c, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookie = &c.Value
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return out, err
	}
	unlock := session.LockRequest()
	defer unlock()
	page, err := s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return out, err
	}
	out.SetCookies = slices.Clone(page.cookies)
	if emit {
		line, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return out, e
		}
		out.SetCookies = append(out.SetCookies, line)
	}
	if err = nativeMemberLoginCookies(out.SetCookies); err != nil {
		return out, err
	}
	view := NativeGroupBuyPageView{PageContext: page.context, Layout: page.layout, SourceVersion: page.display.Ver.String()}
	if page.access == NativeMemberLoginDenied {
		out.Status = http.StatusForbidden
		view.Info, view.Error = "DENIED", page.message
		out.View = view
		return out, nil
	}
	if page.envelope.Identity.Member == nil || page.user == nil || page.user.UserID == 0 {
		q := url.Values{"siteid": {view.PageContext.SiteID}, "classid": {view.PageContext.ClassID}, "backurl": {r.URL.RequestURI()}}
		out.Status, out.RedirectURL = http.StatusFound, "/waplogin.html?"+q.Encode()
		return out, nil
	}
	owner, err := auth.AdmitNativeMemberRelationOwner(page.envelope.Identity.Member, page.envelope.Site, page.user)
	if err != nil {
		return out, err
	}
	site, user, err := owner.IDs()
	if err != nil {
		return out, err
	}
	view.ActorUserID = strconv.FormatInt(user, 10)
	get := func(name string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(values, name, page.filter)
	}
	in := auth.NativeGroupBuyInput{QueryBackURL: values.Query.Get("backurl"), FormBackURL: values.Form.Get("backurl"), Nickname: page.nickname.String(), IP: page.ip}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"action", &in.Action}, {"changePW", &in.ChangePW}, {"toid", &in.ToID}, {"num", &in.Num}} {
		*field.out, err = get(field.name)
		if err != nil {
			return out, err
		}
	}
	in.CheckIPTime, err = s.Pages.setting("KL_CheckIPTime")
	if err != nil {
		return out, err
	}
	controller := auth.NativeGroupBuyController{Store: s.Storage, Now: s.Now, DecodeBackURL: func(raw legacy.Text) (legacy.Text, error) { return nativeGroupBuyBackURL(page.filter, raw) }}
	result, err := controller.Execute(ctx, owner, page.user, in, func() error {
		frame, e := s.Pages.VisitFrame(ctx, r, values, session, page, legacy.TextFromString("\u8d2d\u4e70\u4e86\u8eab\u4efd\u7ea7\u522b"), legacy.TextFromString("\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b"))
		if e != nil {
			return e
		}
		frame.SiteID, frame.UserID = site, user
		visit, e := s.Visits.ExecuteVisit(ctx, frame)
		if e != nil {
			return e
		}
		if !nativeMemberVisitReturned(visit, false) {
			return ErrNativeMemberVisitUnconfirmed
		}
		return nil
	})
	view.Info, view.Num, view.ToID, view.BackURL, view.Price = result.Info, result.Num, in.ToID.String(), result.BackURL, result.Price
	view.Receipts, view.VisitReached, view.RetryForbidden = result.Receipts, result.VisitReached, result.RetryForbidden
	// Source display reads the captured pre-purchase user, not a refreshed
	// balance. SaveRMBLog separately reads the actual post-purchase RMB.
	view.CurrentRMB, view.CurrentIdentityName = page.user.RMB.String(), page.user.IDName
	if result.Identity != nil {
		view.TargetName = result.Identity.SubclassName.String()
	}
	out.View = view
	if errors.Is(err, auth.ErrNativeGroupBuyMissing) {
		out.Status = http.StatusNotFound
		out.View.Info = "NOTUSER"
		out.View.Error = "\u4e0d\u5b58\u5728\u6b64\u8eab\u4efd\u7ea7\u522b\uff01"
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if auth.NativeGroupBuyShowsIdentity(view.Info) {
		if s.Expiry == nil {
			return out, auth.ErrNativeGroupExpiryDisplay
		}
		expiry, e := s.Expiry.Display(ctx, owner, page.user, page.display.Lang)
		out.View.CurrentExpiry = expiry.Text
		out.View.ExpiryDisplayConfirmed = expiry.Confirmed
		out.View.ExpiryReceipt = expiry.Receipt
		out.View.ExpiryRetryForbidden = expiry.RetryForbidden
		if e != nil {
			return out, e
		}
	}
	out.Status = http.StatusOK
	return out, nil
}
