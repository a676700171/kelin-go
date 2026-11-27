package httpapp

import (
	"context"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

const nativeWAPLinkImageEditorPath = "/link/admin_wapmodifyadd.html"

// The registrar must supply the complete management family before exposing this
// adapter. It never falls back to the old handler or an ASPX destination.
func (f WAPHomepageRuntime) ServeWAPLinkModifyNative(c *gin.Context) error {
	if c == nil || c.Request == nil || c.Request.URL == nil || c.Request.URL.Path != nativeWAPLinkModifyPath ||
		f.WAPSettings == nil || f.WAPBLL == nil || f.WAPLinkPaths.AdminModify != nativeWAPLinkModifyPath ||
		f.WAPLinkPaths.AdminList != nativeWAPLinkAdminListPath || f.WAPLinkPaths.AdminModifyImage != nativeWAPLinkImageEditorPath ||
		f.WAPLinkPaths.Return != NativeWAPLinkReturnPath {
		return errWAPLinkModifyNativeDenied
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{PageURLValues: nativeWAPLinkAdminPageURLValues})
	values, err := h.Values()
	if err != nil {
		return err
	}
	if _, err := nativeWAPLinkModifyRequest(c.Request.Method, values); err != nil {
		return err
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	s := auth.NewWAPLinkModifyState(instance)
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkAdminPageHTTP(h, s.WAPLoadBodyState, func(base auth.WAPHomepageSteps) error {
		return auth.LoadWAPLinkModifyLatest(s, base, f.bindLinkModifyNativePage(c.Request.Context(), s, h, base))
	}, func(base auth.WAPHomepageSteps) (bool, error) {
		id, err := legacy.ParseCLRInt64ZhCN(s.ID)
		if err != nil {
			return false, err
		}
		token, err := nativeWAPLinkModifyToken(h.referenceSession, s.WAPLoadBodyState, id, true)
		if err != nil {
			return false, err
		}
		message := f.homepageMessageSteps(base, s.WAPLoadBodyState, h)
		return render.RenderWAPLinkModify(s, render.WAPLinkModifyRenderSteps{
			Latest: &auth.WAPLinkModifyLatestDisplay{CSRF: legacy.TextFromString(token), ImageEditorPath: nativeWAPLinkImageEditorPath},
			Top:    message.Top, Down: message.Down, Response: message.Response, GetLang: message.GetLang,
			Host: func() (legacy.Text, error) { return h.ServerVariable(legacy.TextFromString("HTTP_HOST")) },
		})
	}))
}

func nativeWAPLinkModifyTargets(s *auth.WAPLinkModifyState) (*auth.WAPNativePasswordTargets, error) {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.LinkPaths.AdminModify != nativeWAPLinkModifyPath {
		return nil, errWAPLinkModifyNativeDenied
	}
	frame := *s.WAPLoadBodyState
	// Reuse the same real site/class admission proof without changing the
	// editor frame or inheriting the list's password/return targets.
	frame.LinkPaths.AdminList = nativeWAPLinkAdminListPath
	scope, err := nativeWAPLinkAdminModels(&auth.WAPLinkAdminListState{WAPLoadBodyState: &frame})
	if err != nil {
		return nil, err
	}
	id, e1 := legacy.ParseCLRInt64ZhCN(s.ID)
	page, e2 := legacy.ParseCLRInt64ZhCN(s.Page)
	if e1 != nil || e2 != nil {
		return nil, errWAPLinkModifyNativeDenied
	}
	return auth.NewWAPNativePasswordRecordTargets(nativeWAPLinkModifyPath, "/", scope.site, scope.column, id, page)
}

func checkNativeWAPLinkModifyManager(s *auth.WAPLinkModifyState, back legacy.Text, p auth.WAPInputManagerActionSteps) (nativeWAPLinkAdminScope, error) {
	if _, err := nativeWAPLinkModifyTargets(s); err != nil {
		return nativeWAPLinkAdminScope{}, err
	}
	frame := *s.WAPLoadBodyState
	frame.LinkPaths.AdminList = nativeWAPLinkAdminListPath
	return checkNativeWAPLinkAdminManager(&auth.WAPLinkAdminListState{WAPLoadBodyState: &frame}, back, p)
}

func (f LegacyFlow) bindLinkModifyNativePage(ctx context.Context, s *auth.WAPLinkModifyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPLinkModifyLatestSteps {
	p := f.bindLinkModifyPage(ctx, s, h, base)
	admitted := false
	var owner *repository.WAPLinkBLL
	var loaded *auth.WAPLinkModel
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		value, err := h.RequestValue(name)
		if err == nil && name.String() == "page" && len(value) == 0 {
			return legacy.TextFromString("1"), nil
		}
		return value, err
	}
	p.Query = func() (legacy.Text, error) {
		targets, err := nativeWAPLinkModifyTargets(s)
		if err != nil {
			return nil, err
		}
		return targets.SubmitURL(), nil
	}
	validateWrite := func() error {
		values, err := h.Values()
		if err != nil {
			return err
		}
		id, err := legacy.ParseCLRInt64ZhCN(s.ID)
		if err != nil {
			return err
		}
		token, err := nativeWAPLinkModifyToken(h.referenceSession, s.WAPLoadBodyState, id, false)
		if err != nil {
			return err
		}
		return checkNativeWAPLinkModifyForm(h.context.Request.Method, values, s.WAPLoadBodyState, id, token)
	}
	p.Manager = func(allow, admin, back legacy.Text) error {
		admitted = false
		if allow.String() != "03" || s.Class == nil || admin.String() != s.Class.Admin.String() {
			return errWAPLinkModifyNativeDenied
		}
		targets, err := nativeWAPLinkModifyTargets(s)
		if err != nil {
			return err
		}
		values, err := h.Values()
		if err != nil {
			return err
		}
		write, err := nativeWAPLinkModifyRequest(h.context.Request.Method, values)
		if err != nil {
			return err
		}
		if write {
			if err := validateWrite(); err != nil {
				return err
			}
		}
		culture := auth.NewWAPCultureSteps(f.Culture)
		_, err = checkNativeWAPLinkModifyManager(s, back, auth.WAPInputManagerActionSteps{
			WAPInputManagerSteps: auth.WAPInputManagerSteps{IndexOf: culture.IndexOf, Lower: legacy.CLRLowerZhCN, StartsWith: culture.StartsWith},
			IsLogin: func(user, _ legacy.Text) error {
				uid, parseErr := legacy.ParseCLRInt64ZhCN(user)
				if parseErr != nil || uid < 0 {
					return errWAPLinkModifyNativeDenied
				}
				if uid > 0 {
					return nil
				}
				target, err := frontend.NativePageURL(frontend.LoginPath + "?" + url.Values{
					"siteid": {s.SiteID.String()}, "classid": {s.ClassID.String()}, "backurl": {url.QueryEscape(targets.SubmitURL().String())},
				}.Encode())
				if err != nil {
					return err
				}
				return h.Redirect(legacy.TextFromString(target))
			},
			GetLang: func(value legacy.Text) (legacy.Text, error) { return auth.GetWAPLang(value, s.Lang) }, ShowTip: base.Body.ShowTip,
			NeedPasswordToAdmin: func() error {
				err := f.wapPageAdminPasswordWithTargets(ctx, s.WAPLoadBodyState, h, base, func(name legacy.Text) (legacy.Text, error) {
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
	p.NewLink = func(instance legacy.Text) (any, error) {
		if !admitted || f.WAPBLL == nil {
			return nil, errWAPLinkModifyNativeDenied
		}
		var err error
		owner, err = f.WAPBLL.NewLinkBLL(instance)
		return owner, err
	}
	p.GetModel = func(receiver any, id int64) (*auth.WAPLinkModel, error) {
		if !admitted || owner == nil || receiver != owner || strconv.FormatInt(id, 10) != s.ID.String() {
			return nil, errWAPLinkModifyNativeDenied
		}
		var err error
		loaded, err = owner.GetLatestModel(ctx, id)
		return loaded, err
	}
	p.Update = func(receiver any, model *auth.WAPLinkModel) (int64, error) {
		if !admitted || owner == nil || receiver != owner || loaded == nil || model == nil ||
			model.ID != loaded.ID || model.UserID != loaded.UserID || model.ClassID != loaded.ClassID ||
			strconv.FormatInt(model.UserID, 10) != s.SiteID.String() || strconv.FormatInt(model.ClassID, 10) != s.ClassID.String() ||
			model.Image.String() != loaded.Image.String() || model.File.String() != loaded.File.String() {
			return 0, errWAPLinkModifyNativeDenied
		}
		if err := validateWrite(); err != nil {
			return 0, err
		}
		return 0, owner.UpdateLatest(ctx, model)
	}
	return auth.WAPLinkModifyLatestSteps{WAPLinkModifySteps: p, URLtoWAP: auth.AdminLayoutURLtoWAP}
}
