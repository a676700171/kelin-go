package httpapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var ErrNativeSelBankWAPSource = errors.New("native selbank WAP source dependencies unavailable")

// Mounted means the independently owned native child is on the same final
// engine. It never means that merchant configuration or settlement is enabled.
type NativeSelBankWAPChildSource interface {
	NativeSelBankWAPChildMounted(context.Context, string) (bool, error)
}

type NativeSelBankWAPService struct {
	Pages    NativeMemberPages
	Sessions *ASPNETSessionStore
	Children NativeSelBankWAPChildSource
}

var _ frontend.NativeSelBankWAPPageService = NativeSelBankWAPService{}

var nativeSelBankWAPChildPaths = [4]string{
	"/chinabank_wap/alipay_wap_web.html",
	"/chinabank_wap/alipay_wap.html",
	"/chinabank_wap/myinfo.html",
	"/chinabank_wap/selfpay_wap.html",
}
var nativeSelBankWAPChildKeys = [4]string{"alipay-web", "alipay-wap", "yeepay", "selfpay"}

func (s NativeSelBankWAPService) ResolveNativeSelBankWAP(ctx context.Context, r *http.Request) (frontend.NativeSelBankWAPResult, error) {
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != frontend.NativeSelBankWAPPath ||
		r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n\x00") ||
		r.Method != http.MethodGet && r.Method != http.MethodPost || s.Sessions == nil {
		return frontend.NativeSelBankWAPResult{}, ErrNativeSelBankWAPSource
	}
	if err := ctx.Err(); err != nil {
		return frontend.NativeSelBankWAPResult{}, err
	}
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil {
			return frontend.NativeSelBankWAPResult{}, err
		}
		if len(body) > maxLegacyFormSize {
			return frontend.NativeSelBankWAPResult{}, ErrNativeSelBankWAPSource
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return frontend.NativeSelBankWAPResult{}, err
	}
	var cookie *string
	if c, cookieErr := r.Cookie(ASPNETSessionCookieName); cookieErr == nil {
		cookie = &c.Value
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return frontend.NativeSelBankWAPResult{}, err
	}
	unlock := session.LockRequest()
	defer unlock()
	page, err := s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return frontend.NativeSelBankWAPResult{}, err
	}
	cookies := slices.Clone(page.cookies)
	if emit {
		line, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return frontend.NativeSelBankWAPResult{}, err
		}
		cookies = append(cookies, line)
	}
	if err := nativeMemberLoginCookies(cookies); err != nil {
		return frontend.NativeSelBankWAPResult{}, err
	}
	if page.access == NativeMemberLoginDenied {
		return frontend.NativeSelBankWAPResult{Status: http.StatusForbidden, SetCookies: cookies}, nil
	}
	if page.access != NativeMemberLoginAllowed {
		return frontend.NativeSelBankWAPResult{}, ErrNativeSelBankWAPSource
	}
	// Page_Load still reads action with common query/form precedence. Exact
	// godel assigned only unrendered INFO=OK: no delete, order or balance write.
	if _, err := legacy.NativeMemberRequestValue(values, "action", page.filter); err != nil {
		return frontend.NativeSelBankWAPResult{}, err
	}
	view, err := nativeSelBankWAPSourceView(ctx, page, s.Children)
	if err != nil {
		return frontend.NativeSelBankWAPResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return frontend.NativeSelBankWAPResult{}, err
	}
	return frontend.NativeSelBankWAPResult{Status: http.StatusOK, SetCookies: cookies, View: view}, nil
}

func nativeSelBankWAPSourceView(ctx context.Context, page nativeMemberResolvedPage, children NativeSelBankWAPChildSource) (frontend.NativeSelBankWAPView, error) {
	if ctx == nil || page.access != NativeMemberLoginAllowed || page.envelope.Site == nil ||
		page.context.SiteID != page.envelope.SiteSelection.SiteText.String() ||
		page.context.Lang != page.display.Lang.String() {
		return frontend.NativeSelBankWAPView{}, ErrNativeSelBankWAPSource
	}
	if err := ctx.Err(); err != nil {
		return frontend.NativeSelBankWAPView{}, err
	}
	var balance legacy.Decimal
	switch page.envelope.Identity.Outcome {
	case auth.NativeMemberIdentityAnonymous:
		if page.user != nil || page.envelope.Identity.Member != nil {
			return frontend.NativeSelBankWAPView{}, ErrNativeSelBankWAPSource
		}
		// Latest PageWap's actual anonymous else branch sets userVo.RMB=0m.
	case auth.NativeMemberIdentityConfirmed:
		if page.user == nil || page.envelope.Identity.Member == nil {
			return frontend.NativeSelBankWAPView{}, ErrNativeSelBankWAPSource
		}
		if _, err := auth.AdmitNativeMemberRelationOwner(page.envelope.Identity.Member, page.envelope.Site, page.user); err != nil {
			return frontend.NativeSelBankWAPView{}, err
		}
		balance = page.user.RMB
	default:
		return frontend.NativeSelBankWAPView{}, ErrNativeSelBankWAPSource
	}
	rmb, err := legacy.FormatCLRDecimalFixed2ZhCN(balance)
	if err != nil {
		return frontend.NativeSelBankWAPView{}, err
	}
	moneyName, err := auth.WAPSiteMoneyName(legacy.TextFromString(page.envelope.Site.SiteMoneyName), page.display.Lang)
	if err != nil {
		return frontend.NativeSelBankWAPView{}, err
	}
	view := frontend.NativeSelBankWAPView{
		PageContext: frontend.ClonePageContext(page.context), Ver: page.display.Ver.String(),
		OriginalDisplayConfirmed: true, RMB: rmb.String(), MoneyName: moneyName.String(),
		ReturnURL: frontend.MyFilePath + "?" + url.Values{"siteid": {page.context.SiteID}}.Encode(),
	}
	if view.Ver == "1" {
		// The source GetVS extension currently returns the actual empty string.
		view.VersionSwitchConfirmed = true
	} else if page.layout != nil {
		copy := *page.layout
		view.CustomLayout = &copy
	}
	// ERROR is initialized empty; godel's only assignment cannot raise the
	// original catch. No new error/INFO message is inserted into the source body.
	for i, path := range nativeSelBankWAPChildPaths {
		target := frontend.NativeSelBankWAPTarget{Key: nativeSelBankWAPChildKeys[i], PendingReason: frontend.NativeSelBankWAPChildNotRegistered}
		if children != nil {
			mounted, err := children.NativeSelBankWAPChildMounted(ctx, path)
			if err != nil {
				return frontend.NativeSelBankWAPView{}, err
			}
			if mounted {
				query := url.Values{"siteid": {view.SiteID}}
				if i == 2 {
					query["sid"] = []string{view.SID}
				}
				target.Available, target.URL, target.PendingReason = true, path+"?"+query.Encode(), ""
			}
		}
		view.Targets[i] = target
	}
	if err := frontend.ValidateNativeSelBankWAPView(view); err != nil {
		return frontend.NativeSelBankWAPView{}, err
	}
	return view, nil
}
