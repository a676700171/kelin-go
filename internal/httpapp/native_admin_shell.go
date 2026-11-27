package httpapp

import (
	"context"
	"net/http"
	"strconv"

	"kelin-go/internal/render"
)

const nativeAdminLoginSuccess = `<script>try{window.parent.location='/admin/index.html';}catch(e){window.location='/admin/index.html';}</script>`

func (f LegacyFlow) ServeNativeAdminLogin(ctx context.Context, r *http.Request) (Response, error) {
	base := render.NativeAdminLogin(f.OfficialDomain)
	return f.serveAdminLoginPage(ctx, r, adminLoginPresentation{
		charset: "utf-8", base: base,
		unknown:  `<script>alert("管理用户名不存在!");window.location='/admin/login.html';</script>`,
		password: `<script>alert("密码错误!");window.location='/admin/login.html';</script>`,
		captcha:  `<script>alert("验证码有误,请重新输入!");window.location='/admin/login.html';</script>` + base,
		userLock: `<script>alert("抱歉，此网站已被锁定了，请与超级管理员联系!");window.history.go(-1);</script>`,
		siteLock: `<script>alert("抱歉，此网站已被锁定了，请与超级管理员联系!");window.location='/admin/login.html';</script>`,
		success:  nativeAdminLoginSuccess,
	})
}

func (f LegacyFlow) ServeNativeAdminIndex(_ context.Context, r *http.Request) (Response, error) {
	page, err := f.openAdminPageCharset(r, "utf-8")
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	level, _ := page.session.GetString("Cache:ManagerLvl")
	if level == "" || level == "02" {
		return page.redirect("/admin/login.html"), nil
	}
	title, _ := page.session.GetString("Cache:strTitle")
	return page.htmlResponse(render.NativeAdminIndex(title, level)), nil
}

func (f LegacyFlow) ServeNativeAdminTop(ctx context.Context, r *http.Request) (Response, error) {
	page, err := f.openAdminPageCharset(r, "utf-8")
	if err != nil {
		return Response{}, err
	}
	unlock := page.session.LockRequest()
	level, _ := page.session.GetString("Cache:ManagerLvl")
	unlock()
	if level == "" || level == "02" {
		return page.redirect("/admin/login.html"), nil
	}
	return f.serveAdminTopPage(ctx, r, render.NativeAdminTop, "/admin/gochange.html")
}

func (f LegacyFlow) ServeNativeAdminLeft(_ context.Context, r *http.Request) (Response, error) {
	page, err := f.openAdminPageCharset(r, "utf-8")
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	get := func(key string) string { value, _ := page.session.GetString(key); return value }
	if level := get("Cache:ManagerLvl"); level == "" || level == "02" {
		return page.redirect("/admin/login.html"), nil
	}
	if get("Cache:UserID") != get("Cache:SiteId") {
		menu, ok := page.session.GetAdminMenu()
		if !ok {
			return Response{}, ErrAdminAuthenticationDependencies
		}
		if menu != nil {
			siteID, siteErr := strconv.ParseInt(get("Cache:SiteId"), 10, 64)
			userID, userErr := strconv.ParseInt(get("Cache:UserID"), 10, 64)
			if siteErr != nil || userErr != nil {
				return Response{}, ErrAdminAuthenticationDependencies
			}
			groups, menuErr := nativeAssignedAdminMenu(menu, siteID, userID, get("Cache:SID"))
			if menuErr != nil {
				return Response{}, menuErr
			}
			return page.htmlResponse(render.NativeAdminAssignedLeft(groups, f.OfficialDomain)), nil
		}
	}
	return page.htmlResponse(render.NativeAdminLeft(get("Cache:UserID"), get("Cache:SiteId"), get("Cache:SID"), f.OfficialDomain)), nil
}

func (f LegacyFlow) ServeNativeAdminMid(_ context.Context, _ *http.Request) (Response, error) {
	return Response{Status: http.StatusOK, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}, Body: []byte(render.NativeAdminMid())}, nil
}

func (f LegacyFlow) ServeNativeAdminCountTree(_ context.Context, r *http.Request) (Response, error) {
	page, err := f.openAdminPageCharset(r, "utf-8")
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	level, _ := page.session.GetString("Cache:ManagerLvl")
	if level != "00" && level != "01" {
		location := "/admin/sessiontimeout.html"
		if level != "" {
			location += "?type=01"
		}
		return page.redirect(location), nil
	}
	return page.htmlResponse(render.NativeAdminCountTree()), nil
}
