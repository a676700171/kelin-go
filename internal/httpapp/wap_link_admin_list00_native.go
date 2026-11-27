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

func (f WAPHomepageRuntime) ServeWAPLinkAdminList00(c *gin.Context) error {
	if c == nil || c.Request == nil || f.WAPSettings == nil || f.WAPBLL == nil {
		return auth.ErrWAPLinkPending
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodPost {
		c.AbortWithStatus(http.StatusMethodNotAllowed)
		return nil
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPLinkAdminList00State(instance)
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkAdminList00HTTP(h, s))
}

func (f LegacyFlow) loadLinkAdminList00HTTP(h *WAPHomepageHTTP, s *auth.WAPLinkAdminList00State) error {
	if h == nil || s == nil {
		return legacy.ErrCLRNullString
	}
	request, err := h.incoming()
	if err != nil {
		return err
	}
	values, err := h.Values()
	if err != nil {
		return err
	}
	if err := nativeLinkReviewRequestShape(request.Method, values, true); err != nil {
		return err
	}
	h.options.PageURLValues = nativeWAPLinkAdminPageURLValues
	return f.loadLinkAdminPageHTTP(h, s.WAPLoadBodyState, func(base auth.WAPHomepageSteps) error {
		ctx := h.context.Request.Context()
		return auth.LoadWAPLinkAdminList00(s, base, f.bindLinkAdminList00Page(ctx, s, h, base))
	}, func(base auth.WAPHomepageSteps) (bool, error) {
		message := f.homepageMessageSteps(base, s.WAPLoadBodyState, h)
		chrome := f.bindMobileAdminRender(h.context.Request.Context(), s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{})
		return render.RenderWAPLinkAdminList00(s, render.WAPLinkAdminList00RenderSteps{
			ReviewCSRF: func() (legacy.Text, error) {
				token, err := linkReviewToken(h.referenceSession, s, true)
				return legacy.TextFromString(token), err
			},
			Top: message.Top, Down: message.Down, Response: message.Response, GetLang: message.GetLang,
			GetVS: chrome.VS, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		})
	})
}

var errWAPLinkAdminList00Denied = fmt.Errorf("%w: super-admin list access denied", auth.ErrWAPLinkPending)

const nativeWAPLinkAdminList00Path = "/link/admin_userlistwap00.html"

func nativeWAPLinkAdminPageURLValues(values legacy.RequestValues) legacy.RequestValues {
	project := func(entries legacy.Values) legacy.Values {
		var visible legacy.Values
		for _, entry := range entries {
			name := entry.Name.String()
			if strings.EqualFold(name, "needpassword") || strings.EqualFold(name, "csrf") {
				continue
			}
			visible = append(visible, entry)
		}
		return visible
	}
	return legacy.RequestValues{Query: project(values.Query), Form: project(values.Form)}
}

func checkWAPLinkAdminList00Access(user, level, back legacy.Text, p auth.WAPLinkSuperAdminSteps) error {
	id, err := legacy.ParseCLRInt64ZhCN(user)
	if err != nil || id < 0 {
		return errWAPLinkAdminList00Denied
	}
	return auth.CheckWAPLinkSuperAdmin(user, level, back, auth.WAPLinkSuperAdminSteps{
		IsLogin: func(user, back legacy.Text) error {
			if p.IsLogin == nil {
				return errWAPLinkAdminList00Denied
			}
			if err := p.IsLogin(user, back); err != nil {
				return err
			}
			if id == 0 {
				return errWAPLinkAdminList00Denied
			}
			return nil
		},
		URLtoWAP: p.URLtoWAP, GetLang: p.GetLang,
		ShowTip: func(message, back legacy.Text) error {
			if p.ShowTip != nil {
				if err := p.ShowTip(message, back); err != nil {
					return err
				}
			}
			// A non-terminal tip must not fall through to password or storage.
			return errWAPLinkAdminList00Denied
		},
		NeedPassword: func() error {
			if id <= 0 || level.String() != "00" || p.NeedPassword == nil {
				return errWAPLinkAdminList00Denied
			}
			return p.NeedPassword()
		},
	})
}

func nativeWAPLinkAdminList00Target(path string, site, class legacy.Text) (string, url.Values, error) {
	siteID, siteErr := legacy.ParseCLRInt64ZhCN(site)
	classID, classErr := legacy.ParseCLRInt64ZhCN(class)
	if siteErr != nil || siteID <= 0 || classErr != nil || classID < 0 || path != nativeWAPLinkAdminList00Path {
		return "", nil, errWAPLinkAdminList00Denied
	}
	ids := url.Values{
		"siteid": {strconv.FormatInt(siteID, 10)}, "classid": {strconv.FormatInt(classID, 10)},
	}
	target, err := frontend.NativePageURL(path + "?" + ids.Encode())
	return target, ids, err
}

func nativeWAPLinkAdminList00PasswordTargets(s *auth.WAPLinkAdminList00State) (*auth.WAPNativePasswordTargets, error) {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.LinkPaths.AdminList00 != nativeWAPLinkAdminList00Path {
		return nil, errWAPLinkAdminList00Denied
	}
	siteID, siteErr := legacy.ParseCLRInt64ZhCN(s.SiteID)
	classID, classErr := legacy.ParseCLRInt64ZhCN(s.ClassID)
	site, ok := s.Site.(*auth.WAPUserModel)
	if siteErr != nil || classErr != nil || !ok || site == nil || site.UserID != siteID || s.Class == nil || s.Class.ClassID != classID ||
		(classID != 0 && s.Class.UserID != site.UserID) {
		return nil, errWAPLinkAdminList00Denied
	}
	return auth.NewWAPNativePasswordTargets(nativeWAPLinkAdminList00Path, "/", site.UserID, s.Class.ClassID)
}

func nativeWAPLinkAdminList00PasswordValue(h *WAPHomepageHTTP, name legacy.Text) (legacy.Text, error) {
	if name.String() != "needpassword" {
		return nil, errWAPLinkAdminList00Denied
	}
	r, err := h.incoming()
	if err != nil {
		return nil, err
	}
	if r.Method != http.MethodPost {
		return legacy.TextFromString(""), nil
	}
	values, err := h.Values()
	if err != nil {
		return nil, err
	}
	var form legacy.Values
	for _, entry := range values.Form {
		if strings.EqualFold(entry.Name.String(), "needpassword") {
			if len(form) != 0 {
				return nil, errWAPLinkAdminList00Denied
			}
			form = append(form, entry)
		}
	}
	if len(form) == 0 {
		return legacy.TextFromString(""), nil
	}
	if h.options.RequestValue == nil {
		return nil, wapHomepageHTTPPending("admin password Form filter")
	}
	return h.options.RequestValue(legacy.RequestValues{Form: form}, name)
}

func nativeWAPLinkAdminList00Login(path string, site, class legacy.Text) (legacy.Text, error) {
	target, ids, err := nativeWAPLinkAdminList00Target(path, site, class)
	if err != nil {
		return nil, err
	}
	// Continue to a read, not a caller-supplied review action or credential.
	ids.Set("backurl", url.QueryEscape(target))
	redirect, err := frontend.NativePageURL(frontend.LoginPath + "?" + ids.Encode())
	if err != nil {
		return nil, err
	}
	return legacy.TextFromString(redirect), nil
}

func (f LegacyFlow) bindLinkAdminList00Page(ctx context.Context, s *auth.WAPLinkAdminList00State, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPLinkAdminList00PageSteps {
	shared := f.bindLinkAdminListPage(ctx, &auth.WAPLinkAdminListState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base)
	admitted := false
	return auth.WAPLinkAdminList00PageSteps{
		RequestValue: nativeWAPLinkCountRequestValue(func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "state" {
				v, err := h.Values()
				return v.Form.Get("ishidden"), err
			}
			return h.RequestValue(name)
		}), UserText: base.Body.User.UserText,
		Query: func() (legacy.Text, error) {
			target, _, err := nativeWAPLinkAdminList00Target(s.LinkPaths.AdminList00, s.SiteID, s.ClassID)
			return legacy.TextFromString(target), err
		},
		SuperAdmin: func(userid, level, back legacy.Text) error {
			admitted = false
			id, parseErr := legacy.ParseCLRInt64ZhCN(userid)
			member, ok := s.User.(*auth.WAPUserModel)
			if parseErr != nil || id < 0 || s.UserID.String() != userid.String() ||
				(id > 0 && (!ok || member == nil || member.UserID != id || member.ManagerLevel.String() != level.String())) {
				return errWAPLinkAdminList00Denied
			}
			values, err := h.Values()
			if err != nil {
				return err
			}
			if action := values.RawValue("action").String(); action == "gocheck" || action == "gocheckall" {
				token, err := linkReviewToken(h.referenceSession, s, false)
				if err != nil {
					return err
				}
				command := "update wap_link set ishidden=" + values.Form.Get("ishidden").String() + " where"
				if action == "gocheckall" {
					command += " ishidden <>" + values.Form.Get("ishidden").String()
				} else {
					command += " id=" + values.Form.Get("id").String()
				}
				if err := checkLinkReviewForm(h.context.Request.Method, values, s.SiteID.String(), s.ClassID.String(), token, command); err != nil {
					return err
				}
			}
			err = checkWAPLinkAdminList00Access(userid, level, back, auth.WAPLinkSuperAdminSteps{
				IsLogin: func(user, _ legacy.Text) error {
					id, _ := legacy.ParseCLRInt64ZhCN(user)
					if id != 0 {
						return nil
					}
					target, err := nativeWAPLinkAdminList00Login(s.LinkPaths.AdminList00, s.SiteID, s.ClassID)
					if err != nil {
						return err
					}
					return h.Redirect(target)
				},
				URLtoWAP: auth.AdminLayoutURLtoWAP,
				GetLang:  func(v legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(v, s.Lang) },
				ShowTip:  base.Body.ShowTip,
				NeedPassword: func() error {
					if f.WAPBLL == nil {
						return auth.ErrWAPLinkPending
					}
					targets, err := nativeWAPLinkAdminList00PasswordTargets(s)
					if err != nil {
						return err
					}
					return f.wapPageAdminPasswordWithTargets(ctx, s.WAPLoadBodyState, h, base, func(name legacy.Text) (legacy.Text, error) {
						return nativeWAPLinkAdminList00PasswordValue(h, name)
					}, func(site, user, ip legacy.Text) (legacy.Text, error) {
						return f.homepageFcountFlag(ctx, site, user, ip)
					}, auth.NewWAPCultureSteps(f.Culture).IndexOf, targets)()
				},
			})
			if err != nil {
				return err
			}
			if h.ended {
				return ErrWAPHomepageResponseEnded
			}
			admitted = true
			return nil
		},
		SetClassText: shared.SetClassText, SetClassNumber: shared.SetClassNumber,
		SiteNumber: shared.SiteNumber, Trim: shared.Trim,
		ParseInt64: shared.ParseInt64, Int64Text: shared.Int64Text,
		ConvertInt32: shared.ConvertInt32, CheckCurrentPage: shared.CheckCurrentPage,
		LinkTOP: nativeLinkAdminPagination(nativeWAPLinkAdminList00Path, shared.LinkTOP),
		Link:    nativeLinkAdminPagination(nativeWAPLinkAdminList00Path, shared.Link), URLEncode: shared.URLEncode,
		CheckFunction: shared.CheckFunction, ErrorToString: shared.ErrorToString,
		IsPending: shared.IsPending, IsTerminal: shared.IsTerminal,
		NewLink: func(instance legacy.Text) (any, error) {
			if !admitted {
				return nil, errWAPLinkAdminList00Denied
			}
			return shared.NewLink(instance)
		},
		GetListCount: func(owner any, where legacy.Text) (int32, error) {
			if !admitted {
				return 0, errWAPLinkAdminList00Denied
			}
			b, ok := owner.(*repository.WAPLinkBLL)
			if !ok || b == nil {
				return 0, legacy.ErrCLRNullString
			}
			return b.GetAdminList00Count(ctx, where)
		},
		ListVo: func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*auth.WAPLinkModel, error) {
			if !admitted {
				return nil, errWAPLinkAdminList00Denied
			}
			b, ok := owner.(*repository.WAPLinkBLL)
			if !ok || b == nil {
				return nil, legacy.ErrCLRNullString
			}
			return b.GetAdminList00Vo(ctx, size, page, where, fields, order, total, direction)
		},
		UpdateSQL: func(owner any, source legacy.Text) (int64, error) {
			if !admitted {
				return 0, errWAPLinkAdminList00Denied
			}
			token, err := linkReviewToken(h.referenceSession, s, false)
			if err != nil {
				return 0, err
			}
			values, err := h.Values()
			if err != nil {
				return 0, err
			}
			if err := checkLinkReviewForm(h.context.Request.Method, values, s.SiteID.String(), s.ClassID.String(), token, source.String()); err != nil {
				return 0, err
			}
			b, ok := owner.(*repository.WAPUserBLL)
			if !ok || b == nil {
				return 0, legacy.ErrCLRNullString
			}
			return b.UpdateWAPLinkAdminList00SQL(ctx, source)
		},
		SetTotal: func(site, class legacy.Text, _ int64) error {
			if !admitted {
				return errWAPLinkAdminList00Denied
			}
			return f.refreshNativeWAPLinkClassTotal(ctx, s.WAPLoadBodyState, site, class, s.Key, s.IsCheck, s.ToSiteID, true)
		},
		ExceptionString: func(err error) (legacy.Text, error) {
			return nil, fmt.Errorf("%w: uncaptured admin_userlistWAP00 Exception.ToString: %w", auth.ErrWAPLinkPending, err)
		},
	}
}
