package httpapp

import (
	"context"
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

const NativeAlipayWAPReturnResultPath = "/chinabank_wap/alipay_wap_web_return_url.html"
const NativeAlipayWAPNotifyPath = "/chinabank_wap/alipay_wap_web_notify_url.html"

type NativeAlipayWAPProcessingResult struct {
	Status      int
	SetCookies  []string
	RedirectURL string
	Submission  *auth.NativeAlipayWAPSubmission
}

type NativeAlipayWAPReturnResult struct {
	Status int
	// The original page layout is retained. A displayed success requires the
	// real verified and idempotent settlement, never an arbitrary nonempty query.
	INFO         string
	PaymentState string
}

type NativeAlipayWAPService struct {
	Pages         NativeMemberPages
	Sessions      *ASPNETSessionStore
	Store         auth.NativeAlipayWAPStore
	Provider      auth.NativeAlipayWAPProvider
	PublicBaseURL string
	Now           func() time.Time
	Content       func(context.Context, NativeMemberAlbumContent) (string, error)
	// Default off. The parent must explicitly admit the verified transaction
	// path after current schema/provider/business acceptance; page text cannot.
	VerifiedSettlementEnabled bool
}

var _ frontend.NativeAlipayWAPEntryService = NativeAlipayWAPService{}

type nativeAlipayWAPFrame struct {
	page     nativeMemberResolvedPage
	values   legacy.RequestValues
	owner    *auth.NativeMemberRelationOwner
	config   auth.NativeAlipayWAPConfig
	cookies  []string
	redirect string
}

func (s NativeAlipayWAPService) open(ctx context.Context, r *http.Request, path string) (f nativeAlipayWAPFrame, unlock func(), err error) {
	unlock = func() {}
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != path || r.Method != http.MethodGet || s.Sessions == nil || s.Store == nil || r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") {
		return f, unlock, auth.ErrNativeAlipayWAP
	}
	f.values, err = legacy.ParseRequestValues(r.URL.RawQuery, nil, "utf-8")
	if err != nil {
		return f, unlock, err
	}
	var cookie *string
	if c, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookie = &c.Value
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return f, unlock, err
	}
	unlock = session.LockRequest()
	f.page, err = s.Pages.resolve(ctx, r, f.values, session, NativeMemberLayoutView)
	if err != nil {
		return f, unlock, err
	}
	f.cookies = slices.Clone(f.page.cookies)
	if emit {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return f, unlock, e
		}
		f.cookies = append(f.cookies, header)
	}
	if err = nativeMemberLoginCookies(f.cookies); err != nil {
		return f, unlock, err
	}
	if f.page.access == NativeMemberLoginDenied {
		return f, unlock, auth.ErrNativeAlipayWAP
	}
	if f.page.envelope.Identity.Member == nil {
		back := frontend.NativeAlipayWAPParentPath + "?" + url.Values{"siteid": {f.page.context.SiteID}}.Encode()
		f.redirect = frontend.LoginPath + "?" + url.Values{"siteid": {f.page.context.SiteID}, "backurl": {back}}.Encode()
		return f, unlock, nil
	}
	f.owner, err = auth.AdmitNativeMemberRelationOwner(f.page.envelope.Identity.Member, f.page.envelope.Site, f.page.user)
	if err != nil {
		return f, unlock, err
	}
	site, _, err := f.owner.IDs()
	if err != nil {
		return f, unlock, err
	}
	config, err := s.Store.AlipayWAPConfig(ctx, site)
	if err != nil {
		return f, unlock, err
	}
	f.config = auth.NativeAlipayWAPConfig{SiteID: site, IsClose: "0"}
	if config != nil {
		if config.SiteID != site {
			return f, unlock, auth.ErrNativeAlipayWAP
		}
		f.config = *config
	}
	return f, unlock, nil
}

func (s NativeAlipayWAPService) ResolveNativeAlipayWAPEntry(ctx context.Context, r *http.Request) (out frontend.NativeAlipayWAPEntryResult, err error) {
	f, unlock, err := s.open(ctx, r, frontend.NativeAlipayWAPEntryPath)
	defer unlock()
	if err != nil {
		return out, err
	}
	out.SetCookies = slices.Clone(f.cookies)
	if f.redirect != "" {
		out.Status = http.StatusFound
		out.RedirectURL = f.redirect
		return out, nil
	}
	get := func(name string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(f.values, name, f.page.filter)
	}
	action, err := get("action")
	if err != nil {
		return out, err
	}
	// This separate old WAP protocol is not the displayed WEB processing flow.
	if action.String() == "gogogogoggo" {
		return out, auth.ErrNativeAlipayWAP
	}
	rvalue, err := get("r")
	if err != nil {
		return out, err
	}
	_, user, err := f.owner.IDs()
	if err != nil {
		return out, err
	}
	rmb, err := legacy.FormatCLRDecimalFixed2ZhCN(f.page.user.RMB)
	if err != nil {
		return out, err
	}
	view := frontend.NativeAlipayWAPEntry{PageContext: f.page.context, IsClose: f.config.IsClose, Action: action.String(), UserID: strconv.FormatInt(user, 10), RMB: rmb.String(), R: rvalue.String(), CustomLayout: f.page.layout}
	if f.config.Remark != "" {
		if s.Content == nil {
			return out, auth.ErrNativeAlipayWAP
		}
		content, e := s.Content(ctx, NativeMemberAlbumContent{Content: legacy.TextFromString(f.config.Remark), Context: f.page.context, Site: f.page.envelope.Site, Class: f.page.class, Ver: f.page.display.Ver.String(), Path: frontend.NativeAlipayWAPEntryPath, UserID: view.UserID})
		if e != nil {
			return out, e
		}
		view.Remark = &frontend.HomepageContent{Template: strings.ReplaceAll(content, "{{", "{{\"{{\"}}"), Values: map[string]string{}}
	}
	out.Status = http.StatusOK
	out.View = view
	return out, nil
}

func (s NativeAlipayWAPService) ResolveNativeAlipayWAPProcessing(ctx context.Context, r *http.Request) (out NativeAlipayWAPProcessingResult, err error) {
	f, unlock, err := s.open(ctx, r, frontend.NativeAlipayWAPProcessingPath)
	defer unlock()
	if err != nil {
		return out, err
	}
	out.SetCookies = slices.Clone(f.cookies)
	if f.redirect != "" {
		out.Status = http.StatusFound
		out.RedirectURL = f.redirect
		return out, nil
	}
	if f.config.IsClose == "0" {
		out.Status = http.StatusFound
		out.RedirectURL = frontend.NativeAlipayWAPEntryPath + "?" + url.Values{"siteid": {f.page.context.SiteID}}.Encode()
		return out, nil
	}
	if s.Now == nil || !s.VerifiedSettlementEnabled {
		return out, auth.ErrNativeAlipayWAP
	}
	amount, err := legacy.NativeMemberRequestValue(f.values, "total_fee", f.page.filter)
	if err != nil {
		return out, err
	}
	// Request userid/siteid/r/g/action never replace the selected owner. Preserve
	// the original GET form flow; no payment request is triggered by entry alone.
	out.Submission, err = auth.CreateNativeAlipayWAPSubmission(ctx, auth.NativeAlipayWAPCreateInput{Owner: f.owner, Config: f.config, Amount: amount, RMB: f.page.user.RMB, Nickname: f.page.nickname.String(), IP: f.page.ip, PublicBaseURL: s.PublicBaseURL, Now: s.Now()}, s.Store, s.Provider)
	if err != nil {
		return out, err
	}
	out.Status = http.StatusOK
	return out, nil
}

func (s NativeAlipayWAPService) ResolveNativeAlipayWAPReturn(ctx context.Context, r *http.Request) (out NativeAlipayWAPReturnResult, err error) {
	out.Status, out.INFO, out.PaymentState = http.StatusOK, "ERR", "NOT_ATTEMPTED"
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != NativeAlipayWAPReturnResultPath || r.Method != http.MethodGet {
		return out, auth.ErrNativeAlipayWAP
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return out, err
	}
	if len(query) == 0 {
		return out, nil
	}
	if !s.VerifiedSettlementEnabled {
		return out, nil
	}
	if query.Get("trade_status") != "TRADE_SUCCESS" && query.Get("trade_status") != "TRADE_FINISHED" {
		out.PaymentState = "PENDING_OR_UNRECOGNIZED"
		return out, nil
	}
	if s.Store == nil {
		out.PaymentState = "UNAVAILABLE"
		return out, auth.ErrNativeAlipayWAP
	}
	if len(query["out_trade_no"]) != 1 || query.Get("out_trade_no") == "" {
		out.PaymentState = "UNVERIFIED"
		return out, nil
	}
	order, err := s.Store.AlipayWAPOrder(ctx, query.Get("out_trade_no"))
	if err != nil {
		out.PaymentState = "UNAVAILABLE"
		return out, err
	}
	if order == nil {
		out.PaymentState = "ORDER_NOT_FOUND"
		return out, nil
	}
	verified, err := s.Provider.VerifyTrade(ctx, *order, query)
	if err != nil {
		out.PaymentState = "UNVERIFIED"
		return out, err
	}
	credited, err := s.Store.SettleAlipayWAPTrade(ctx, verified)
	if err != nil {
		out.PaymentState = "SETTLEMENT_FAILED"
		return out, err
	}
	out.PaymentState = "ALREADY_CREDITED"
	if credited {
		out.PaymentState = "CREDITED"
	}
	out.INFO = "OK"
	return out, nil
}
