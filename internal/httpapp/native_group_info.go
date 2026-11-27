package httpapp

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const NativeGroupInfoPath = "/bbs/togroupinfo.html"

type NativeGroupInfoStore interface {
	GroupInfoCards(context.Context, int64) (*auth.WAPSmallTypeList, error)
	GroupInfoContactDataset(context.Context, int64, legacy.Text) (*auth.WAPCardIDDataset, error)
}

var _ NativeGroupInfoStore = repository.NativeGroupInfoRepository{}

type NativeGroupInfoLink struct{ Label, URL string }
type NativeGroupInfoRow struct {
	ID, Price                                                   int64
	Name, MoneyRate, ExperienceRate, PurchaseURL, PermissionURL string
}
type NativeGroupInfoPageView struct {
	PageContext                                                       frontend.PageContext
	Layout                                                            *frontend.NativePageLayout
	SourceVersion, Error, BackURL, CurrentIdentityName, CurrentExpiry string
	Manager, NullList                                                 bool
	Rows                                                              []NativeGroupInfoRow
	ManageURL                                                         string
	ContactNames                                                      []string
	DefaultContactCount                                               int
	ContactSpaceFallback                                              bool
	RuleLinks                                                         []NativeGroupInfoLink
	ExpiryDisplayConfirmed, ExpiryRetryForbidden                      bool
	ExpiryReceipt                                                     *auth.NativeGroupExpiryReceipt
}
type NativeGroupInfoPageResult struct {
	Status     int
	SetCookies []string
	View       NativeGroupInfoPageView
}
type NativeGroupInfoService struct {
	Pages    NativeMemberPages
	Sessions *ASPNETSessionStore
	Storage  NativeGroupInfoStore
	Expiry   *auth.NativeGroupExpiryDisplay
}

// Reuse the pure-Go CardID names/query algorithm and dataset adapter. Latest
// WapTool adds underscore separators and exact-token ordinary-member prefixes.
// Names remain data for frontend's existing GetMyID/image formatter.
func nativeGroupInfoContactNames(ctx context.Context, storage NativeGroupInfoStore, site int64, ids, lang legacy.Text) (names []string, ordinary int, space bool, err error) {
	ids = ids.Replace("_", "|")
	for _, part := range strings.Split(ids.String(), "|") {
		if legacy.TextFromString(part).Trim().String() == "0" {
			ordinary++
		}
	}
	marker := &struct{}{}
	p := auth.WAPCardIDDatasetSteps()
	p.Trim = func(v legacy.Text) (legacy.Text, error) { return v.Trim(), nil }
	p.Numeric = legacy.CLRIsNumericZhCN
	p.Connection = func() (any, error) { return marker, nil }
	p.ExecuteDataset = func(_ any, command int32, source legacy.Text) (any, error) {
		if command != 1 {
			return nil, auth.ErrWAPCardIDNamesPending
		}
		return storage.GroupInfoContactDataset(ctx, site, source)
	}
	p.MyID = func(name, _ legacy.Text) (legacy.Text, error) { names = append(names, name.String()); return name, nil }
	text, err := auth.GetWAPCardIDNames(legacy.TextFromString(strconv.FormatInt(site, 10)), ids, lang, p)
	if err != nil {
		return nil, 0, false, err
	}
	space = text.String() == " "
	if space {
		ordinary = 0
	}
	return names, ordinary, space, nil
}

func nativeGroupInfoRow(v *auth.WAPSmallTypeModel, context frontend.PageContext, ver string) NativeGroupInfoRow {
	q := url.Values{"siteid": {context.SiteID}, "classid": {context.ClassID}, "toid": {strconv.FormatInt(v.ID, 10)}}
	permission := "/bbs/togroupview.html?" + q.Encode()
	if ver == "1" && context.SID != "" {
		q.Set("sid", context.SID)
	}
	parts := strings.Split(v.SubclassName.String()+"__", "_")
	return NativeGroupInfoRow{ID: v.ID, Price: v.Rank, Name: v.SubclassName.String(), MoneyRate: parts[1], ExperienceRate: parts[2], PurchaseURL: NativeGroupBuyPath + "?" + q.Encode(), PermissionURL: permission}
}

func (s NativeGroupInfoService) ResolveGroupInfoPage(ctx context.Context, r *http.Request) (out NativeGroupInfoPageResult, err error) {
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != NativeGroupInfoPath || r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") || r.Method != http.MethodGet && r.Method != http.MethodPost || s.Sessions == nil || s.Storage == nil {
		return out, auth.ErrWAPToGroupInfoPending
	}
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil {
			return out, err
		}
		if len(body) > maxLegacyFormSize {
			return out, auth.ErrWAPToGroupInfoPending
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
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return out, e
		}
		out.SetCookies = append(out.SetCookies, header)
	}
	if err = nativeMemberLoginCookies(out.SetCookies); err != nil {
		return out, err
	}
	view := NativeGroupInfoPageView{PageContext: page.context, Layout: page.layout, SourceVersion: page.display.Ver.String(), Manager: page.filter.Manager01}
	out.View = view
	if page.access == NativeMemberLoginDenied {
		out.Status = http.StatusForbidden
		out.View.Error = page.message
		return out, nil
	}
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(view.PageContext.SiteID))
	if err != nil || site <= 0 {
		return out, auth.ErrWAPToGroupInfoPending
	}
	state := &auth.WAPToGroupInfoState{WAPLoadBodyState: &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{SiteID: legacy.TextFromString(view.PageContext.SiteID)}}, ERROR: legacy.Text{}}
	marker := &struct{}{}
	err = auth.LoadWAPToGroupInfoPage(state, auth.WAPToGroupInfoPageSteps{
		Query: func(legacy.Text) (legacy.Text, error) { return values.Query.Get("backurl"), nil }, Form: func(legacy.Text) (legacy.Text, error) { return values.Form.Get("backurl"), nil },
		URLDecode: func(v legacy.Text) (legacy.Text, error) { return nativeGroupBuyBackURL(page.filter, v) }, URLToWAP: func(v legacy.Text) (legacy.Text, error) { return v, nil },
		NewSmallTypeBLL: func(legacy.Text) (any, error) { return marker, nil },
		GetSmallTypes: func(_ any, size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPSmallTypeList, error) {
			if size != 100 || index != 1 || total != 100 || direction != 0 || fields.String() != "*" || order.String() != "id" || where.String() != " siteid = "+view.PageContext.SiteID+" and systype='card'" {
				return nil, auth.ErrWAPToGroupInfoPending
			}
			return s.Storage.GroupInfoCards(ctx, site)
		}, IsPending: func(error) bool { return true },
	})
	if err != nil {
		return out, err
	}
	view.BackURL, view.NullList = state.BackURL.String(), state.SmallTypes == nil
	if page.user != nil {
		view.CurrentIdentityName = page.user.IDName
	}
	// The original Page_Load card dataset is already complete. Rendering then
	// calls the text helper before listing cards/contact names, even on GET.
	var expiry auth.NativeGroupExpiryResult
	if page.envelope.Identity.Member != nil && page.user != nil && page.user.UserID > 0 {
		owner, e := auth.AdmitNativeMemberRelationOwner(page.envelope.Identity.Member, page.envelope.Site, page.user)
		if e != nil {
			return out, e
		}
		if s.Expiry == nil {
			return out, auth.ErrNativeGroupExpiryDisplay
		}
		expiry, err = s.Expiry.Display(ctx, owner, page.user, page.display.Lang)
	} else {
		expiry, err = auth.NativeGroupGuestExpiryDisplay(page.user)
	}
	view.CurrentExpiry, view.ExpiryDisplayConfirmed = expiry.Text, expiry.Confirmed
	view.ExpiryReceipt, view.ExpiryRetryForbidden = expiry.Receipt, expiry.RetryForbidden
	out.View = view
	if err != nil {
		return out, err
	}
	if state.SmallTypes != nil {
		for _, row := range state.SmallTypes.Rows {
			if row == nil {
				return out, auth.ErrWAPToGroupInfoPending
			}
			view.Rows = append(view.Rows, nativeGroupInfoRow(row, view.PageContext, view.SourceVersion))
		}
	}
	version := strings.Split(page.envelope.Site.Version+strings.Repeat("|", 38), "|")
	contactIDs := legacy.TextFromString(strings.ReplaceAll(version[35], ",", "|"))
	view.ContactNames, view.DefaultContactCount, view.ContactSpaceFallback, err = nativeGroupInfoContactNames(ctx, s.Storage, site, contactIDs, page.display.Lang)
	if err != nil {
		return out, err
	}
	q := url.Values{"siteid": {view.PageContext.SiteID}, "systype": {"card"}}
	view.ManageURL = "/bbs/smalltypelist.html?" + q.Encode()
	for _, link := range []struct{ path, label string }{{"/bbs/tomoneyinfo.html", "\u5145\u503c\u91d1\u5e01\u89c4\u5219"}, {"/bbs/totimeinfo.html", "\u5728\u7ebf\u65f6\u95f4\u89c4\u5219"}, {"/bbs/tolvlinfo.html", "\u7ecf\u9a8c\u5934\u8854\u7b49\u7ea7\u89c4\u5219"}, {"/bbs/toxunzhanginfo.html", "\u81ea\u52a8\u5956\u52b1\u52cb\u7ae0\u89c4\u5219"}} {
		q := url.Values{"siteid": {view.PageContext.SiteID}, "backurl": {view.BackURL}}
		view.RuleLinks = append(view.RuleLinks, NativeGroupInfoLink{Label: link.label, URL: link.path + "?" + q.Encode()})
	}
	// Latest toGroupInfo has no IsLogin and no explicit addMoney Visit. Preserve
	// anonymous reads and the existing common page lifecycle. The template's
	// expired-identity display effect above is separate, not a new Visit.
	out.Status, out.View = http.StatusOK, view
	return out, nil
}
