package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/branding"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f LegacyFlow) ServeLicenseManagement(ctx context.Context, r *http.Request) (Response, error) {
	if f.Users.DB == nil || f.SelfLicenses == nil || f.LicenseOperations == nil {
		return Response{}, ErrCompatibilityPending
	}
	if strings.EqualFold(r.URL.Path, "/Admin/ModifyDomainREG.aspx") {
		return f.serveMobileLicense(ctx, r)
	}
	page, err := f.openAdminPageCharset(r, "utf-8")
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	level, _ := page.session.GetString("Cache:ManagerLvl")
	userID, _ := page.session.GetString("Cache:UserID")
	if level == "" || userID == "" {
		header := http.Header{"Location": {"/Admin/login.aspx"}, "Cache-Control": {"no-store"}}
		page.addSessionCookie(header)
		return Response{Status: http.StatusFound, Header: header}, nil
	}
	if level != "00" {
		return licenseDenied(), nil
	}
	siteID, _ := page.session.GetString("Cache:SiteId")
	sid, _ := page.session.GetString("Cache:SID")
	return f.licenseManagement(ctx, r, page.values, legacy.InputFilter{}, page.session, render.LicensePage{SiteID: siteID, SID: sid, ActionURL: "/Admin/LicenseManage.aspx"}, page.htmlResponse)
}

func (f LegacyFlow) serveMobileLicense(ctx context.Context, r *http.Request) (Response, error) {
	page, err := f.openWAPPage(ctx, r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	if page.currentUser == 0 || page.sid.SessionID.String() == "" {
		header := page.baseHeader(nil)
		header.Set("Location", "/waplogin.aspx?siteid="+url.QueryEscape(page.siteText.String()))
		return Response{Status: http.StatusFound, Header: header}, nil
	}
	user, err := f.Users.GetUserInfo(ctx, page.currentUser, page.siteID, f.clock())
	if err != nil {
		return Response{}, err
	}
	if user == nil || user.LockUser == 1 {
		return licenseDenied(), nil
	}
	actual, err := legacy.CLRLowerZhCN(page.sid.SessionID)
	if err != nil {
		return licenseDenied(), nil
	}
	expected, err := legacy.CLRLowerZhCN(legacy.TextFromString(user.SIDTimeOut))
	if err != nil || !slices.Equal(actual, expected) {
		return licenseDenied(), nil
	}
	if user.ManagerLevel != "00" || page.site.ManagerLevel == "02" || page.site.LockUser == 1 || page.site.IsValid < 0 {
		return licenseDenied(), nil
	}
	// The original owner exemption skips IP/UA filtering. Non-owner filtering
	// remains fail-closed until its culture-search dependencies are wired.
	if page.currentUser != page.siteID {
		parts := strings.Split(page.site.Version, "|")
		if (len(parts) > 7 && parts[7] != "" && parts[7] != "0") || strings.TrimSpace(strings.NewReplacer("_", "", "-", "", "|", "").Replace(page.site.UAFilter)) != "" {
			return Response{}, ErrCompatibilityPending
		}
	}
	_ = f.Users.RecordMobileAdminVisit(ctx, page.site, page.siteID, page.currentUser, user.Nickname, page.ip, r.Referer(), r.UserAgent(), f.clock())
	flag, err := f.Users.ReadFlag(ctx, page.siteID, page.currentUser, page.ip)
	if err != nil {
		return Response{}, err
	}
	password, err := page.values.GetRequestValue("needpassword", page.filter, false)
	if err != nil {
		return Response{}, err
	}
	if password.String() != "" {
		matches := mobileAdminPasswordMatches(user.Password, password.String(), f.AdminCheckCode)
		if matches {
			flag += "ADMPASS,"
			if err := f.Users.WriteFlag(ctx, page.siteID, page.currentUser, page.ip, flag); err != nil {
				return Response{}, err
			}
		}
	}
	respond := func(body string) Response {
		return Response{Status: http.StatusOK, Header: page.baseHeader(nil), Body: []byte(body)}
	}
	if !strings.Contains(flag, "ADMPASS,") {
		message := "请输入管理员密码，以核对后台管理权限。"
		if password.String() != "" {
			message = "密码错误，请重新输入。"
		}
		body := render.LicensePassword("/Admin/ModifyDomainREG.aspx", page.siteText.String(), page.renderSID(), message)
		if page.sid.Ver.String() == "1" {
			body = render.LicensePasswordWML(page.siteText.String(), page.renderSID(), message)
		}
		return respond(body), nil
	}
	p := render.LicensePage{Mobile: true, SiteID: page.siteText.String(), SID: page.renderSID(), ActionURL: "/Admin/ModifyDomainREG.aspx"}
	return f.licenseManagement(ctx, r, page.values, page.filter, page.session, p, func(body string) Response {
		result := respond(body)
		if page.sid.Ver.String() == "1" {
			result.Header.Set("Content-Type", "text/vnd.wap.wml; charset=utf-8")
		}
		return result
	})
}

func mobileAdminPasswordMatches(stored, input, checkCode string) bool {
	if checkCode != "" {
		return input == checkCode
	}
	if strings.EqualFold(legacy.MD5(input), stored) {
		return true
	}
	return len(legacy.TextFromString(stored)) != 16 && strings.EqualFold(input, stored)
}

func licenseDenied() Response {
	return Response{Status: http.StatusForbidden, Header: http.Header{"Content-Type": {"text/plain; charset=utf-8"}, "Cache-Control": {"no-store"}}, Body: []byte("无权管理网站授权，请使用有效的超级管理员登录。")}
}

func (f LegacyFlow) licenseManagement(ctx context.Context, r *http.Request, values legacy.RequestValues, filter legacy.InputFilter, session *ASPNETSession, p render.LicensePage, respond func(string) Response) (Response, error) {
	f.LicenseOperations.Lock()
	defer f.LicenseOperations.Unlock()
	csrf, ok := session.GetString("License:CSRF")
	if !ok || csrf == "" {
		var bytes [32]byte
		if _, err := rand.Read(bytes[:]); err != nil {
			return Response{}, err
		}
		csrf = hex.EncodeToString(bytes[:])
		if !session.SetString("License:CSRF", csrf) {
			return Response{}, errors.New("license form session write failed")
		}
	}
	p.Token = csrf
	p.OfficialDomain, p.OfficialURL = branding.Domain(f.OfficialDomain), branding.URL(f.OfficialDomain)
	action := values.RawValue("action").String()
	if r.Method == http.MethodPost && action != "" {
		if subtle.ConstantTimeCompare([]byte(values.RawValue("csrf").String()), []byte(csrf)) != 1 {
			return licenseDenied(), nil
		}
		var err error
		switch action {
		case "issue-self", "activate-self", "deactivate-self", "revoke-self":
			err = f.selfLicenseAction(r, values, &p)
		case "gomod", "save", "disable", "restore":
			p.Error = "此操作已停用，请使用自有授权码管理。"
		default:
			p.Error = "无法识别的管理操作。"
		}
		if err != nil {
			p.Error = selfLicenseError(err)
		}
	}
	p.MobileURL = "/Admin/ModifyDomainREG.aspx?siteid=" + url.QueryEscape(p.SiteID) + "&sid=" + url.QueryEscape(p.SID)
	if err := f.populateSelfLicense(r, values, &p); err != nil {
		return Response{}, err
	}
	body := render.License(p)
	if p.Mobile {
		var sid auth.SIDReadState
		sid.SIDTemp = legacy.TextFromString(p.SID)
		auth.ReadSIDFields(&sid, nil)
		if sid.Ver.String() == "1" {
			body = render.LicenseWML(p)
		}
	}
	return respond(body), nil
}
