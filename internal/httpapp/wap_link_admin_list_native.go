package httpapp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

const nativeWAPLinkAdminListPath = "/link/admin_userlistwap.html"

var errWAPLinkAdminListNativeDenied = fmt.Errorf("%w: ordinary native Link management access denied", auth.ErrWAPLinkPending)

type nativeWAPLinkAdminScope struct{ site, column int64 }

func nativeWAPLinkAdminModels(s *auth.WAPLinkAdminListState) (nativeWAPLinkAdminScope, error) {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.LinkPaths.AdminList != nativeWAPLinkAdminListPath {
		return nativeWAPLinkAdminScope{}, errWAPLinkAdminListNativeDenied
	}
	site, e1 := legacy.ParseCLRInt64ZhCN(s.SiteID)
	column, e2 := legacy.ParseCLRInt64ZhCN(s.ClassID)
	loaded, ok := s.Site.(*auth.WAPUserModel)
	if e1 != nil || e2 != nil || site <= 0 || column < 0 || !ok || loaded == nil || loaded.UserID != site || loaded.SiteID != site ||
		s.Class == nil || s.Class.ClassID != column || column != 0 && (s.Class.UserID != site || s.Class.TypeID <= 0 || s.Class.TypePath.String() != "link/index.aspx") {
		return nativeWAPLinkAdminScope{}, errWAPLinkAdminListNativeDenied
	}
	return nativeWAPLinkAdminScope{site, column}, nil
}

// The class-admin early return is intentionally preserved: it grants only the
// loaded column, not the site-wide capability requiring the password branch.
func checkNativeWAPLinkAdminManager(s *auth.WAPLinkAdminListState, back legacy.Text, p auth.WAPInputManagerActionSteps) (nativeWAPLinkAdminScope, error) {
	scope, err := nativeWAPLinkAdminModels(s)
	if err != nil {
		return nativeWAPLinkAdminScope{}, err
	}
	uid, err := legacy.ParseCLRInt64ZhCN(s.UserID)
	user, ok := s.User.(*auth.WAPUserModel)
	if err != nil || uid < 0 || uid > 0 && (!ok || user == nil || user.UserID != uid || user.SiteID != scope.site) {
		return nativeWAPLinkAdminScope{}, errWAPLinkAdminListNativeDenied
	}
	login := p.IsLogin
	p.IsLogin = func(user, back legacy.Text) error {
		if login == nil {
			return errWAPLinkAdminListNativeDenied
		}
		if err := login(user, back); err != nil {
			return err
		}
		if uid == 0 {
			return errWAPLinkAdminListNativeDenied
		}
		return nil
	}
	password := p.NeedPasswordToAdmin
	confirmed := false
	p.NeedPasswordToAdmin = func() error {
		if password == nil {
			return errWAPLinkAdminListNativeDenied
		}
		if err := password(); err != nil {
			return err
		}
		confirmed = true
		return nil
	}
	tip := p.ShowTip
	p.ShowTip = func(message, back legacy.Text) error {
		if tip != nil {
			if err := tip(message, back); err != nil {
				return err
			}
		}
		return errWAPLinkAdminListNativeDenied
	}
	p = auth.WAPInputManagerActionFromState(s.WAPLoadBodyState, p)
	if err := auth.CheckWAPInputManagerAction(legacy.TextFromString("03"), s.Class.Admin, back, p); err != nil {
		return nativeWAPLinkAdminScope{}, err
	}
	if confirmed {
		scope.column = 0
	} else if scope.column == 0 {
		return nativeWAPLinkAdminScope{}, errWAPLinkAdminListNativeDenied
	}
	return scope, nil
}

func nativeWAPLinkAdminRequest(method string, values legacy.RequestValues) (string, error) {
	if method != http.MethodGet && method != http.MethodPost {
		return "", errWAPLinkAdminListNativeDenied
	}
	for _, collection := range []legacy.Values{values.Query, values.Form} {
		seen := make(map[string]bool)
		for _, param := range collection {
			rawName := param.Name.String()
			name := strings.ToLower(rawName)
			if seen[name] || name == "" || rawName != name && rawName != "getTotal" {
				return "", errWAPLinkAdminListNativeDenied
			}
			seen[name] = true
			switch name {
			case "siteid", "classid", "tositeid", "page", "gettotal", "action", "id", "ishidden", "csrf", "sid", "key", "toishidden", "needpassword", "go":
			default:
				return "", errWAPLinkAdminListNativeDenied
			}
		}
	}
	action := values.RawValue("action").String()
	switch action {
	case "", "class":
		for _, name := range []string{"csrf", "id", "ishidden"} {
			if values.Form.Get(name) != nil || values.Query.Get(name) != nil {
				return "", errWAPLinkAdminListNativeDenied
			}
		}
		return "", nil
	case "gocheck", "gocheckall", "gotop", "gogood":
		if method != http.MethodPost || len(values.Query) != 0 {
			return "", errWAPLinkAdminListNativeDenied
		}
		return action, nil
	default:
		return "", errWAPLinkAdminListNativeDenied
	}
}

func nativeWAPLinkAdminCommand(values legacy.RequestValues, site int64) string {
	action, state := values.Form.Get("action").String(), values.Form.Get("ishidden").String()
	column := "ishidden"
	if action == "gotop" {
		column = "book_top"
	} else if action == "gogood" {
		column = "book_good"
	}
	source := "update wap_link set " + column + "=" + state + " where userid=" + strconv.FormatInt(site, 10)
	if action == "gocheckall" {
		return source + " and ishidden <>" + state
	}
	return source + " and id=" + values.Form.Get("id").String()
}

func (f WAPHomepageRuntime) ServeWAPLinkAdminListNative(c *gin.Context) error {
	if c == nil || c.Request == nil || c.Request.URL == nil || c.Request.URL.Path != nativeWAPLinkAdminListPath ||
		f.WAPSettings == nil || f.WAPBLL == nil || f.WAPLinkPaths.AdminList != nativeWAPLinkAdminListPath {
		return errWAPLinkAdminListNativeDenied
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{PageURLValues: nativeWAPLinkAdminPageURLValues})
	values, err := h.Values()
	if err != nil {
		return err
	}
	if _, err := nativeWAPLinkAdminRequest(c.Request.Method, values); err != nil {
		return err
	}
	if err := nativeLinkReviewRequestShape(c.Request.Method, values, false); err != nil {
		return err
	}
	s := auth.NewWAPLinkAdminListState(instance)
	s.LinkPaths = f.WAPLinkPaths
	return f.loadLinkAdminPageHTTP(h, s.WAPLoadBodyState, func(base auth.WAPHomepageSteps) error {
		return auth.LoadWAPLinkAdminList(s, base, f.bindLinkAdminListNativePage(c.Request.Context(), s, h, base))
	}, func(base auth.WAPHomepageSteps) (bool, error) {
		message := f.homepageMessageSteps(base, s.WAPLoadBodyState, h)
		chrome := f.bindMobileAdminRender(c.Request.Context(), s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{})
		return render.RenderWAPLinkAdminList(s, render.WAPLinkAdminListRenderSteps{
			ReviewCSRF: func() (legacy.Text, error) {
				token, err := nativeLinkReviewToken(h.referenceSession, s.WAPLoadBodyState, nativeWAPLinkAdminListPath, true)
				return legacy.TextFromString(token), err
			},
			Top: message.Top, Down: message.Down, Response: message.Response, GetLang: message.GetLang,
			GetVS: chrome.VS, Convert: chrome.Convert, URLEncode: personalURLEncode, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		})
	})
}

func (f LegacyFlow) bindLinkAdminListNativePage(ctx context.Context, s *auth.WAPLinkAdminListState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPLinkAdminListPageSteps {
	p := f.bindLinkAdminListPage(ctx, s, h, base)
	var scope nativeWAPLinkAdminScope
	admitted := false
	p.RequestValue = nativeWAPLinkCountRequestValue(func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "state" {
			values, err := h.Values()
			return values.Form.Get("ishidden"), err
		}
		return h.RequestValue(name)
	})
	p.LinkTOP = nativeLinkAdminPagination(nativeWAPLinkAdminListPath, p.LinkTOP)
	p.Link = nativeLinkAdminPagination(nativeWAPLinkAdminListPath, p.Link)
	p.Query = func() (legacy.Text, error) {
		ids, err := nativeWAPLinkAdminModels(s)
		if err != nil {
			return nil, err
		}
		targets, err := auth.NewWAPNativePasswordTargets(nativeWAPLinkAdminListPath, "/", ids.site, ids.column)
		if err != nil {
			return nil, err
		}
		return targets.SubmitURL(), nil
	}
	validateWrite := func(source string) error {
		values, err := h.Values()
		if err != nil {
			return err
		}
		token, err := nativeLinkReviewToken(h.referenceSession, s.WAPLoadBodyState, nativeWAPLinkAdminListPath, false)
		if err != nil {
			return err
		}
		return checkNativeLinkReviewForm(h.context.Request.Method, values, s.SiteID.String(), s.ClassID.String(), token, source, false)
	}
	p.Manager = func(allow, admin, back legacy.Text) error {
		admitted = false
		if allow.String() != "03" || s.Class == nil || admin.String() != s.Class.Admin.String() {
			return errWAPLinkAdminListNativeDenied
		}
		values, err := h.Values()
		if err != nil {
			return err
		}
		action, err := nativeWAPLinkAdminRequest(h.context.Request.Method, values)
		if err != nil {
			return err
		}
		ids, err := nativeWAPLinkAdminModels(s)
		if err != nil {
			return err
		}
		if action != "" {
			if err := validateWrite(nativeWAPLinkAdminCommand(values, ids.site)); err != nil {
				return err
			}
		}
		culture := auth.NewWAPCultureSteps(f.Culture)
		scope, err = checkNativeWAPLinkAdminManager(s, back, auth.WAPInputManagerActionSteps{
			WAPInputManagerSteps: auth.WAPInputManagerSteps{IndexOf: culture.IndexOf, Lower: legacy.CLRLowerZhCN, StartsWith: culture.StartsWith},
			IsLogin: func(user, _ legacy.Text) error {
				uid, err := legacy.ParseCLRInt64ZhCN(user)
				if err != nil || uid <= 0 {
					target, err := frontend.NativePageURL(frontend.LoginPath + "?" + url.Values{"siteid": {strconv.FormatInt(ids.site, 10)}, "classid": {strconv.FormatInt(ids.column, 10)}, "backurl": {url.QueryEscape(back.String())}}.Encode())
					if err != nil {
						return err
					}
					return h.Redirect(legacy.TextFromString(target))
				}
				return nil
			},
			GetLang: func(v legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(v, s.Lang) }, ShowTip: base.Body.ShowTip,
			NeedPasswordToAdmin: func() error {
				targets, err := auth.NewWAPNativePasswordTargets(nativeWAPLinkAdminListPath, "/", ids.site, ids.column)
				if err != nil {
					return err
				}
				err = f.wapPageAdminPasswordWithTargets(ctx, s.WAPLoadBodyState, h, base, func(name legacy.Text) (legacy.Text, error) {
					return nativeWAPLinkAdminList00PasswordValue(h, name)
				}, func(site, user, ip legacy.Text) (legacy.Text, error) {
					return f.homepageFcountFlag(ctx, site, user, ip)
				}, culture.IndexOf, targets)()
				if err == nil && h.ended {
					return ErrWAPHomepageResponseEnded
				}
				return err
			},
		})
		if err != nil || h.ended {
			if err == nil {
				return ErrWAPHomepageResponseEnded
			}
			return err
		}
		admitted = true
		return nil
	}
	newLink, count, list := p.NewLink, p.GetListCount, p.ListVo
	p.NewLink = func(instance legacy.Text) (any, error) {
		if !admitted {
			return nil, errWAPLinkAdminListNativeDenied
		}
		return newLink(instance)
	}
	p.GetListCount = func(owner any, where legacy.Text) (int32, error) {
		if !admitted {
			return 0, errWAPLinkAdminListNativeDenied
		}
		return count(owner, where)
	}
	p.ListVo = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPLinkModel, error) {
		if !admitted {
			return nil, errWAPLinkAdminListNativeDenied
		}
		return list(owner, size, page, where, fields, order, total, direction)
	}
	p.UpdateSQL = func(owner any, source legacy.Text) error {
		if !admitted || owner != s.BLL {
			return errWAPLinkAdminListNativeDenied
		}
		if err := validateWrite(source.String()); err != nil {
			return err
		}
		b, ok := owner.(*repository.WAPUserBLL)
		if !ok || b == nil {
			return errWAPLinkAdminListNativeDenied
		}
		_, err := b.UpdateWAPLinkAdminListSQLForScopeCandidate(ctx, source, scope.site, scope.column)
		return err
	}
	p.SetTotal = func(site, class legacy.Text, _ int64) error {
		if !admitted || site.String() != s.SiteID.String() || class.String() != s.ClassID.String() {
			return errWAPLinkAdminListNativeDenied
		}
		return f.refreshNativeWAPLinkClassTotal(ctx, s.WAPLoadBodyState, site, class, s.Key, s.ToIsHidden, nil, false)
	}
	return p
}
