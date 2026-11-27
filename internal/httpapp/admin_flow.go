package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"io"
	"net/http"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/branding"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

const (
	adminUnknownScript  = `<script language="javascript" type="text/javascript">alert("管理用户名不存在!");window.location='login.aspx';</script>`
	adminPasswordScript = `<script language="javascript" type="text/javascript">alert("密码错误!");window.location='login.aspx';</script>`
	adminCaptchaScript  = `<script language="javascript" type="text/javascript">alert("验证码有误,请重新输入!");window.location='login.aspx';</script>`
	adminUserLockScript = `<script language="javascript" type="text/javascript">alert("抱歉，此网站已被锁定了，请与超级管理员联系!");window.history.go(-1);</script>`
	adminSiteLockScript = `<script language="javascript" type="text/javascript">alert("抱歉，此网站已被锁定了，请与超级管理员联系!");window.location='login.aspx';</script>`
	adminSuccessScript  = `<script language="javascript" type="text/javascript">try{window.parent.location='index.aspx';}catch(e){window.location='index.aspx';}</script>`
)

type adminPageContext struct {
	values            legacy.RequestValues
	session           *ASPNETSession
	emitSessionCookie bool
}

func (f LegacyFlow) serveAdminLogin(ctx context.Context, r *http.Request) (Response, error) {
	return f.serveAdminLoginPage(ctx, r, adminLoginPresentation{
		charset: "gb2312", base: render.AdminLoginBranded(f.OfficialDomain),
		unknown: adminUnknownScript, password: adminPasswordScript, captcha: adminCaptchaScript,
		userLock: adminUserLockScript, siteLock: adminSiteLockScript, success: adminSuccessScript,
	})
}

type adminLoginPresentation struct {
	charset, base, unknown, password, captcha, userLock, siteLock, success string
}

// The controller handles request parsing and presentation only.
func (f LegacyFlow) serveAdminLoginPage(ctx context.Context, r *http.Request, presentation adminLoginPresentation) (Response, error) {
	page, err := f.openAdminPageCharset(r, presentation.charset)
	if err != nil {
		return Response{}, err
	}
	base := presentation.base
	if r.Method == http.MethodGet {
		defer page.session.LockRequest()()
		return page.htmlResponse(base), nil
	}
	if f.Users.DB == nil {
		return Response{}, ErrCompatibilityPending
	}
	submission, err := auth.PrepareAdminLogin(page.values, legacy.InputFilter{})
	if err != nil {
		return Response{}, err
	}
	result, err := (AdminAuthenticationService{Accounts: f.Users, Settings: f.WAPSettings, Menus: f.Users}).Authenticate(ctx, submission, page.session, legacyIP(r))
	if err != nil {
		return Response{}, err
	}
	switch result.Outcome {
	case AdminLoginNotSubmitted:
		return page.htmlResponse(base), nil
	case AdminLoginUnknownAccount:
		return page.htmlResponse(presentation.unknown + base), nil
	case AdminLoginPasswordRejected:
		return page.htmlResponse(presentation.password + base), nil
	case AdminLoginAccountLocked:
		return page.htmlResponse(presentation.userLock + base), nil
	case AdminLoginCaptchaRejected:
		return page.htmlResponse(presentation.captcha), nil
	case AdminLoginSiteLocked:
		return page.htmlResponse(presentation.siteLock), nil
	case AdminLoginAuthenticated:
		return page.htmlResponse(presentation.success), nil
	default:
		return Response{}, errors.New("unrecognized admin authentication outcome")
	}
}

func (f LegacyFlow) ServeAdminCaptcha(_ context.Context, r *http.Request) (Response, error) {
	if r.Method != http.MethodGet || f.Sessions == nil {
		return Response{}, ErrCompatibilityPending
	}
	page, err := f.openAdminPage(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	random, err := f.newDefaultRandom()
	if err != nil {
		return Response{}, err
	}
	code, err := legacy.NumericCaptchaCode(random, 4)
	if err != nil || !page.session.SetString("CheckCode", code) {
		if err != nil {
			return Response{}, err
		}
		return Response{}, errors.New("ASP.NET captcha session write failed")
	}
	data, err := renderAdminCaptchaWithFactory(code, f.newDefaultRandom)
	if err != nil {
		return Response{}, err
	}
	header := http.Header{"Content-Type": {"image/Gif"}, "Cache-Control": {"no-cache"}}
	page.addSessionCookie(header)
	return Response{Status: http.StatusOK, Header: header, Body: data}, nil
}

func (f LegacyFlow) ServeAdminIndex(_ context.Context, r *http.Request) (Response, error) {
	if r.Method != http.MethodGet {
		return Response{}, ErrCompatibilityPending
	}
	page, err := f.openAdminPage(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	managerLevel, _ := page.session.GetString("Cache:ManagerLvl")
	if managerLevel == "" || managerLevel == "02" {
		header := http.Header{"Location": {"/Admin/login.aspx"}, "Cache-Control": {"no-cache"}}
		page.addSessionCookie(header)
		return Response{Status: http.StatusFound, Header: header}, nil
	}
	title, _ := page.session.GetString("Cache:strTitle")
	return page.htmlResponse(render.AdminIndex(title, managerLevel)), nil
}

func (f LegacyFlow) ServeAdminTop(ctx context.Context, r *http.Request) (Response, error) {
	return f.serveAdminTopPage(ctx, r, render.AdminTopEnhanced, "gochange.aspx")
}

func (f LegacyFlow) serveAdminTopPage(ctx context.Context, r *http.Request, renderer func(render.AdminTopPage) string, switchSitePath string) (Response, error) {
	if r.Method != http.MethodGet || f.Users.DB == nil {
		return Response{}, ErrCompatibilityPending
	}
	page, err := f.openAdminPage(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	titles, err := f.Users.ActiveSystemMessageTitles(ctx)
	if err != nil {
		return Response{}, err
	}
	get := func(key string) string {
		value, _ := page.session.GetString(key)
		return value
	}
	siteID, userID := get("Cache:SiteId"), get("Cache:UserID")
	managerLevel := get("Cache:ManagerLvl")
	idName := adminIDName(siteID, userID, managerLevel)
	siteVIP := ""
	if get("Cache:siteVIP") == "1" {
		siteVIP = `<img src="/NetImages/vip.gif" alt="VIP"/>`
	}
	isCheck := "内容不需要审核"
	if get("Cache:IsCheck") == "1" {
		isCheck = "内容需要审核"
	}
	licenseStatus := "自有授权未配置"
	if f.SelfLicenses != nil {
		licenseSiteID, _ := legacy.ParseInt64(siteID)
		claims, activeErr := f.SelfLicenses.Active(licenseHost(r), licenseSiteID, f.clock())
		if activeErr != nil {
			licenseStatus = selfLicenseError(activeErr)
		} else {
			licenseStatus = "自有授权有效 · " + claims.Version + "版 · 永久"
			if claims.ExpiresAt != 0 {
				licenseStatus = "自有授权有效 · " + claims.Version + "版 · 至" + time.Unix(claims.ExpiresAt-1, 0).In(legacy.Shanghai()).Format("2006-01-02")
			}
		}
	}
	isCheck += " · " + licenseStatus
	linkURL := ""
	if changedSiteID := get("Cache:ChangedSiteID"); changedSiteID != "" {
		linkURL = `<a href="` + switchSitePath + `?siteid=` + changedSiteID + `">切换网站</a>`
	}
	messageTitle := ""
	for _, title := range titles {
		messageTitle += title + "  "
	}
	logo := "http://" + r.Host + "/" + get("Cache:SiteImage")
	if get("Cache:SiteImage") == "" {
		logo = ""
	}
	body := renderer(render.AdminTopPage{Logo: logo, LoginUserName: get("Cache:NickName"), SiteVIP: siteVIP,
		IDName: idName, IsCheck: isCheck, LoginUserID: userID, LinkURL: linkURL, MessageTitle: messageTitle,
		SiteID: siteID, SID: get("Cache:SID"), OfficialDomain: branding.Domain(f.OfficialDomain)})
	return page.htmlResponse(body), nil
}

func (f LegacyFlow) ServeAdminLeft(_ context.Context, r *http.Request) (Response, error) {
	if r.Method != http.MethodGet {
		return Response{}, ErrCompatibilityPending
	}
	page, err := f.openAdminPage(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	get := func(key string) string {
		value, _ := page.session.GetString(key)
		return value
	}
	return page.htmlResponse(render.AdminLeftEnhanced(get("Cache:UserID"), get("Cache:SiteId"), get("Cache:SID"), f.OfficialDomain)), nil
}

func (f LegacyFlow) ServeAdminMid(_ context.Context, r *http.Request) (Response, error) {
	if r.Method != http.MethodGet {
		return Response{}, ErrCompatibilityPending
	}
	return Response{Status: http.StatusOK, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}, Body: []byte(render.AdminMid())}, nil
}

func (f LegacyFlow) ServeAdminCountTree(_ context.Context, r *http.Request) (Response, error) {
	if r.Method != http.MethodGet {
		return Response{}, ErrCompatibilityPending
	}
	page, err := f.openAdminPage(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	managerLevel, _ := page.session.GetString("Cache:ManagerLvl")
	if managerLevel != "00" && managerLevel != "01" {
		location := "http://" + r.Host + "/admin/sessiontimeout.aspx"
		if managerLevel != "" {
			location += "?type=01"
		}
		header := http.Header{"Location": {location}}
		page.addSessionCookie(header)
		return Response{Status: http.StatusFound, Header: header}, nil
	}
	header := http.Header{"Content-Type": {"text/html; charset=utf-8"}}
	page.addSessionCookie(header)
	return Response{Status: http.StatusOK, Header: header, Body: []byte(render.AdminCountTreeEnhanced())}, nil
}

func adminIDName(siteID, userID, managerLevel string) string {
	switch managerLevel {
	case "00":
		if siteID == userID {
			return "超级管理员"
		}
		return "副超级管理员"
	case "01":
		if siteID == userID {
			return "站长"
		}
		return "副站长"
	case "03":
		return "总编辑"
	case "04":
		return "总版主"
	case "02":
		return "普通"
	default:
		return ""
	}
}

func (f LegacyFlow) openAdminPage(r *http.Request) (*adminPageContext, error) {
	return f.openAdminPageCharset(r, "gb2312")
}

func (f LegacyFlow) openAdminPageCharset(r *http.Request, charset string) (*adminPageContext, error) {
	if f.Sessions == nil || (r.Method != http.MethodGet && r.Method != http.MethodPost) {
		return nil, ErrCompatibilityPending
	}
	body := []byte(nil)
	if r.Method == http.MethodPost {
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil || len(body) > maxLegacyFormSize {
			return nil, ErrCompatibilityPending
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, charset)
	if err != nil {
		return nil, err
	}
	var cookieValue *string
	if cookie, cookieErr := r.Cookie(ASPNETSessionCookieName); cookieErr == nil {
		cookieValue = &cookie.Value
	}
	session, emit, err := f.Sessions.Open(cookieValue)
	if err != nil {
		return nil, err
	}
	return &adminPageContext{values: values, session: session, emitSessionCookie: emit}, nil
}

func (p *adminPageContext) addSessionCookie(header http.Header) {
	if !p.emitSessionCookie {
		return
	}
	if cookie, err := ASPNETSessionCookieHeader(p.session.ID()); err == nil {
		header.Add("Set-Cookie", cookie)
	}
}

func (p *adminPageContext) htmlResponse(body string) Response {
	header := http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Cache-Control": {"no-cache"}}
	p.addSessionCookie(header)
	return Response{Status: http.StatusOK, Header: header, Body: []byte(body)}
}

func renderAdminCaptcha(code string, random *legacy.FrameworkRandom) ([]byte, error) {
	return renderAdminCaptchaWithFactory(code, func() (*legacy.FrameworkRandom, error) { return random, nil })
}

func renderAdminCaptchaWithFactory(code string, newRandom func() (*legacy.FrameworkRandom, error)) ([]byte, error) {
	palette := color.Palette{
		color.RGBA{250, 226, 100, 255}, color.RGBA{211, 211, 211, 255}, color.White, color.RGBA{192, 192, 192, 255},
		color.RGBA{0, 0, 255, 255}, color.RGBA{42, 42, 213, 255}, color.RGBA{85, 85, 170, 255}, color.RGBA{128, 128, 128, 255},
	}
	img := image.NewPaletted(image.Rect(0, 0, 70, 20), palette)
	for i := range img.Pix {
		img.Pix[i] = 0
	}
	if newRandom == nil {
		return nil, legacy.ErrLegacyTickCountPending
	}
	random, err := newRandom()
	if err != nil {
		return nil, err
	}
	if random == nil {
		return nil, legacy.ErrCLRNullString
	}
	for range 12 {
		x1, _ := random.NextRange(0, 70)
		x2, _ := random.NextRange(0, 70)
		y1, _ := random.NextRange(0, 20)
		y2, _ := random.NextRange(0, 20)
		drawCaptchaLine(img, x1, y1, x2, y2, 1)
	}
	for i, digit := range code {
		drawCaptchaDigit(img, int(digit-'0'), 2+i*11, 3)
	}
	for range 10 {
		x, _ := random.NextRange(0, 70)
		y, _ := random.NextRange(0, 20)
		img.SetColorIndex(x, y, 2)
	}
	drawCaptchaLine(img, 0, 0, 69, 0, 3)
	drawCaptchaLine(img, 0, 19, 69, 19, 3)
	drawCaptchaLine(img, 0, 0, 0, 19, 3)
	drawCaptchaLine(img, 69, 0, 69, 19, 3)
	var out bytes.Buffer
	if err := gif.Encode(&out, img, nil); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

var captchaDigits = [10][7]byte{
	{0x0e, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0e}, {0x04, 0x0c, 0x04, 0x04, 0x04, 0x04, 0x0e},
	{0x0e, 0x11, 0x01, 0x02, 0x04, 0x08, 0x1f}, {0x1e, 0x01, 0x01, 0x0e, 0x01, 0x01, 0x1e},
	{0x02, 0x06, 0x0a, 0x12, 0x1f, 0x02, 0x02}, {0x1f, 0x10, 0x10, 0x1e, 0x01, 0x01, 0x1e},
	{0x0e, 0x10, 0x10, 0x1e, 0x11, 0x11, 0x0e}, {0x1f, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	{0x0e, 0x11, 0x11, 0x0e, 0x11, 0x11, 0x0e}, {0x0e, 0x11, 0x11, 0x0f, 0x01, 0x01, 0x0e},
}

func drawCaptchaDigit(img *image.Paletted, digit, x, y int) {
	if digit < 0 || digit > 9 {
		return
	}
	for row, bits := range captchaDigits[digit] {
		index := uint8(4 + min(row/2, 3))
		for col := range 5 {
			if bits&(1<<(4-col)) == 0 {
				continue
			}
			for dy := range 2 {
				for dx := range 2 {
					img.SetColorIndex(x+col*2+dx, y+row*2+dy, index)
				}
			}
		}
	}
}

func drawCaptchaLine(img *image.Paletted, x0, y0, x1, y1 int, index uint8) {
	dx, sx := absInt(x1-x0), 1
	if x0 > x1 {
		sx = -1
	}
	dy, sy := -absInt(y1-y0), 1
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	for {
		if image.Pt(x0, y0).In(img.Rect) {
			img.SetColorIndex(x0, y0, index)
		}
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
