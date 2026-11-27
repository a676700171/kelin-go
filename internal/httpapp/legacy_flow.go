package httpapp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

const maxLegacyFormSize = 1 << 20

type LegacyFlow struct {
	WAPSettings                 *legacy.AppSettings
	WAPStatics                  *WAPPageStatics
	WAPBLL                      *repository.WAPBLLRuntime
	WAPLinkPaths                auth.WAPLinkPagePaths
	WAPReferenceNativePageURL   func(legacy.Text, legacy.Text) (legacy.Text, error)
	WAPLinkChromeOwner          *nativeWAPLinkChromeOwner
	WAPCache                    *auth.WAPCacheRuntime
	WAPAlbumUploadReference     *WAPAlbumUploadReferenceOwner
	WAPAlbumUploadPageReference *auth.WAPAlbumUploadReferencePageStatics
	WAPAlbumUploadImages        *WAPAlbumUploadImageRuntime
	WAPApplication              *auth.WAPApplicationState
	WAPLogout                   *wapLogoutStaticOwner
	WAPAdminClassList           *wapAdminClassListStaticOwner
	WAPReferenceChrome          *wapReferenceChromeStaticOwner
	WAPReferenceLayout          *wapReferenceLayoutRuntime
	WAPReferenceUserInfo        *wapReferenceUserInfoRuntime
	Culture                     *clrculture.Engine
	WAPInt64Format              auth.WAPAllCountInt64Formatter
	WAPMembershipFormat         WAPMembershipFormatting
	WAPFcountFlagFormat         WAPFcountFlagFormatting
	OfficialDomain              string
	AllowUnverifiedLocalBookAdd bool
	LatestLayoutOnly            bool
	LayoutVersion               string
	ReferencePostTemplate       bool
	UnifiedPageStyle            bool
	SelfLicenses                *licensing.Authority
	LicenseOperations           *sync.Mutex
	AdminCheckCode              string
	Users                       repository.Users
	MobileUAs                   repository.MobileUAs
	Sessions                    *ASPNETSessionStore
	Now                         func() time.Time
	TickCount                   func() (int32, error)
	LoginLimit                  int
	CheckIPTime                 int64
	DelOnlineTime               int64
	SendEmail                   func(toEmail, toEmailName, siteName, title, content string, isHTML bool) string
}

type wapPageContext struct {
	values              legacy.RequestValues
	site                *auth.SiteInfo
	session             *ASPNETSession
	emitSessionCookie   bool
	filter              legacy.InputFilter
	siteID, currentUser int64
	siteText            legacy.Text
	classID             string
	sid                 auth.SIDReadState
	httpStart, host, ip string
}

func (f LegacyFlow) ServeLogin(ctx context.Context, r *http.Request, kind LoginKind) (Response, error) {
	if kind == AdminLogin {
		return f.serveAdminLogin(ctx, r)
	}
	page, err := f.openWAPPage(ctx, r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	backURL, err := auth.PrepareWAPBackURL(page.values, page.siteText)
	if err != nil {
		return Response{}, err
	}
	submission, decision, err := (auth.Credentials{Accounts: f.Users, Attempts: f.Users}).CheckWAPRequest(ctx, page.values, auth.RequestState{
		SiteID: page.siteID, CurrentUserID: page.currentUser, IP: page.ip, LoginLimit: f.LoginLimit, Filter: page.filter,
	})
	if err != nil {
		return Response{}, err
	}
	info, sid := auth.Info(""), page.renderSID()
	if decision != nil {
		info = decision.Info
		if info == auth.OK {
			state := &auth.WAPUserState{MyUA: page.sid.MyUA.String(), Width: page.sid.Width.String()}
			if existing, ok := page.session.GetString("sid1"); ok {
				state.SID1 = &existing
			}
			now := f.clock()
			random, err := f.newDefaultRandom()
			if err != nil {
				return Response{}, err
			}
			step := auth.WAPSessionStep{Writer: f.Users, UA: f.MobileUAs, Nonce: random.LoginNonce, Now: func() time.Time { return now }}
			err = step.CheckUser(ctx, auth.WAPUserInput{Account: decision.Account, Password: submission.Password.String(), SiteID: page.siteText.String(),
				Host: page.host, SaveSID: submission.SaveSID.String(), Ver: page.sid.Ver.String(), CS: page.sid.CS.String(), Lang: page.sid.Lang.String()}, state)
			if err != nil {
				return Response{}, err
			}
			info, sid = state.Info, state.SID
			if state.SID1 != nil && submission.SaveSID.String() == "1" && !page.session.SetString("sid1", *state.SID1) {
				return Response{}, errors.New("ASP.NET session sid1 write failed")
			}
			pageCookies := make([]string, 0, len(state.Cookies))
			for _, cookie := range state.Cookies {
				pageCookies = append(pageCookies, cookie.Header())
			}
			response := page.loginResponse(render.LoginPage{Ver: page.sid.Ver.String(), Lang: page.sid.Lang.String(), Info: string(info),
				HTTPStart: page.httpStart, SiteID: page.siteText.String(), ClassID: page.classID, SID: sid, BackURL: backURL.String(),
				LoginName: submission.LoginName.String(), Password: submission.Password.String(), LoginLimit: strconv.Itoa(f.LoginLimit)}, pageCookies)
			f.recordVisit(ctx, r, page)
			return response, nil
		}
		f.recordVisit(ctx, r, page)
	}
	return page.loginResponse(render.LoginPage{Ver: page.sid.Ver.String(), Lang: page.sid.Lang.String(), Info: string(info),
		HTTPStart: page.httpStart, SiteID: page.siteText.String(), ClassID: page.classID, SID: sid, BackURL: backURL.String(),
		LoginName: submission.LoginName.String(), Password: submission.Password.String(), LoginLimit: strconv.Itoa(f.LoginLimit)}, nil), nil
}

func (f LegacyFlow) ServeRegistration(ctx context.Context, r *http.Request) (Response, error) {
	page, err := f.openWAPPage(ctx, r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	if f.LatestLayoutOnly {
		page.sid.Ver = f.fixedLayoutVersion()
	}
	config, err := f.Users.GetRegistrationConfig(ctx, page.siteID)
	if err != nil {
		return Response{}, err
	}
	recent, err := f.Users.RecentRegistrationNames(ctx, page.siteID)
	if err != nil {
		return Response{}, err
	}
	random, err := f.newDefaultRandom()
	if err != nil {
		return Response{}, err
	}
	rand, _ := random.NextRange(5000, 99999)
	p := render.RegistrationPage{Touch: f.LatestLayoutOnly && page.sid.Ver.String() == "5", Ver: page.sid.Ver.String(), Lang: page.sid.Lang.String(), HTTPStart: page.httpStart,
		SiteID: page.siteText.String(), ClassID: page.classID, SID: page.renderSID(), R: strconv.Itoa(rand), IsClose: strconv.FormatInt(config.IsClose, 10),
		Remark: config.Remark, MinimumLength: strconv.FormatInt(config.MinimumUsernameSize, 10), SMSOrder: config.MyOrder, SMSOrderID: config.MyOrderID,
		RecentNames: recent, LicenseVisible: page.values.RawValue("lice").String() == "view", TJ: page.values.RawValue("TJ").String(),
		CheckIPTime: strconv.FormatInt(f.CheckIPTime, 10), SiteName: page.site.SiteName, Sex: "0"}
	action, err := page.values.GetRequestValue("action", page.filter, false)
	if err != nil || action.String() != "goadd" {
		return page.registrationResponse(p), err
	}
	codeSource := ""
	fields := []struct {
		name   string
		target *string
	}{{"tousername", &p.Username}, {"tonickname", &p.Nickname}, {"topassword", &p.Password}, {"tomobile", &p.Mobile},
		{"tosex", &p.Sex}, {"toemail", &p.Email}, {"codecheck", &p.Code}, {"codechecks", &codeSource}, {"regcode", &p.RegCode}}
	for _, field := range fields {
		value, fieldErr := page.values.GetRequestValue(field.name, page.filter, false)
		if fieldErr != nil {
			return Response{}, fieldErr
		}
		*field.target = value.String()
	}
	if config.IsClose == 4 {
		p.RegCodeUserID, err = f.Users.RegistrationCodeUserID(ctx, p.RegCode)
		if err != nil {
			return Response{}, err
		}
		if p.RegCodeUserID != 0 {
			p.Info = "REGCODEERR"
			return page.registrationResponse(p), nil
		}
	}
	if config.IsClose == 1 || config.IsClose == 2 {
		p.Info = "CLOSE"
		return page.registrationResponse(p), nil
	}
	if f.CheckIPTime != 0 {
		seconds, err := f.Users.UserActionSeconds(ctx, page.siteID, page.currentUser, page.ip)
		if err != nil {
			return Response{}, err
		}
		if registrationWaiting(f.CheckIPTime, seconds) {
			p.Info = "WAITING"
			return page.registrationResponse(p), nil
		}
	}
	if strings.TrimSpace(p.Username) == "" || strings.TrimSpace(p.Nickname) == "" || strings.TrimSpace(p.Password) == "" || strings.TrimSpace(p.Email) == "" || strings.TrimSpace(p.Code) == "" {
		p.Info = "NULL"
		return page.registrationResponse(p), nil
	}
	if len(codeSource) < 4 || p.Code != codeSource[:4] {
		p.Info = "CHECKERR"
		return page.registrationResponse(p), nil
	}
	if int64(len(legacy.TextFromString(p.Username))) < config.MinimumUsernameSize {
		p.Info = "MAXLEN"
		return page.registrationResponse(p), nil
	}
	if !legacyUsername(p.Username) {
		p.Info = "NOTENORNUM"
		return page.registrationResponse(p), nil
	}
	if strings.Contains("|"+config.UsernameFilter+"|", "|"+p.Username+"|") {
		p.Info = "HASEXISTUSERNAME"
		return page.registrationResponse(p), nil
	}
	exists, err := f.Users.RegistrationNameExists(ctx, p.Username)
	if err != nil {
		return Response{}, err
	}
	if exists {
		p.Info = "HASEXISTUSERNAME"
		return page.registrationResponse(p), nil
	}
	exists, err = f.Users.RegistrationNicknameExists(ctx, page.siteID, p.Nickname)
	if err != nil {
		return Response{}, err
	}
	if exists {
		p.Info = "HASEXISTNICKNAME"
		return page.registrationResponse(p), nil
	}
	if _, err := legacy.ParseInt64(p.Sex); err != nil {
		p.Error = "注册资料格式错误。"
		return page.registrationResponse(p), nil
	}
	initialMoney, err := legacy.ParseInt64(page.site.MailServerPassWord)
	if err != nil {
		return Response{}, err
	}
	remark := "这家伙很懒，什么都没留下！"
	version := strings.Split(page.site.Version, "|")
	if len(version) > 29 && version[29] != "" {
		remark = version[29]
	}
	var referrerID *int64
	if value, numeric := legacy.ParseNumeric(p.TJ); numeric {
		referrerID = &value
	}
	userID, err := f.Users.RegisterManual(ctx, repository.RegistrationInput{SiteID: page.siteID, Username: p.Username, Nickname: p.Nickname,
		Password: p.Password, Mobile: p.Mobile, Sex: p.Sex, Email: p.Email, IP: page.ip, Remark: remark, InitialMoney: initialMoney,
		MaxPerPage: page.site.MaxPerPageContent, ReferrerID: referrerID, InviteMode: config.IsClose == 4, RegCode: p.RegCode}, page.site)
	p.UserID = userID
	if err != nil {
		p.Error = "注册写入失败，请更换用户名后重试。<br/>"
		return page.registrationResponse(p), nil
	}
	p.Info = "OK"
	title, content := registrationEmail(p.Username, userID, p.Password, page.site.SiteName, page.httpStart)
	p.EmailAttempted = true
	if f.SendEmail == nil {
		p.EmailInfo = legacy.EmailClosed
	} else {
		p.EmailInfo = f.SendEmail(p.Email, p.Nickname, page.site.SiteName, title, content, false)
	}
	return page.registrationResponse(p), nil
}

func registrationWaiting(checkIPTime, actionSeconds int64) bool {
	return checkIPTime != 0 && checkIPTime > actionSeconds
}

func registrationEmail(username string, userID int64, password, siteName, httpStart string) (string, string) {
	title := "恭喜您注册会员成功！"
	content := "我的用户名：" + username + "\n我的会员ID：" + strconv.FormatInt(userID, 10) + "\n我的密码：" + password +
		"\n请保管好以上帐号信息！\n" + siteName + "欢迎您 " + httpStart + "\n"
	return title, content
}

func (f LegacyFlow) openWAPPage(ctx context.Context, r *http.Request) (*wapPageContext, error) {
	if f.Users.DB == nil || f.MobileUAs.DB == nil || f.Sessions == nil || f.Now == nil || (r.Method != http.MethodGet && r.Method != http.MethodPost) {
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
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return nil, err
	}
	siteText, err := values.GetRequestValue("siteid", legacy.InputFilter{}, false)
	if err != nil {
		return nil, err
	}
	siteID, numeric := legacy.ParseNumeric(siteText.String())
	if !numeric || siteID <= 0 {
		return nil, ErrCompatibilityPending
	}
	site, err := f.Users.GetSiteInfo(ctx, siteID, f.clock())
	if err != nil || site == nil {
		return nil, ErrCompatibilityPending
	}
	if r.Host == "" || strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") {
		return nil, ErrCompatibilityPending
	}
	cookieValue := (*string)(nil)
	if cookie, cookieErr := r.Cookie(ASPNETSessionCookieName); cookieErr == nil {
		cookieValue = &cookie.Value
	}
	session, emit, err := f.Sessions.Open(cookieValue)
	if err != nil {
		return nil, err
	}
	filter := legacy.InputFilter{HasSite: true, SiteList: site.SiteList, SiteFilter: site.CharFilter}
	classText, err := values.GetRequestValue("classid", filter, false)
	if err != nil {
		return nil, err
	}
	classID := classText.String()
	if classID == "" {
		classID = "0"
	}
	rawSID := values.RawValue("sid")
	if len(rawSID) == 0 {
		prefix := strings.SplitN(r.Host, ".", 2)[0]
		if cookie, cookieErr := r.Cookie("sid" + prefix); cookieErr == nil {
			rawSID = legacy.TextFromString(cookie.Value)
		}
	}
	if len(rawSID) == 0 {
		parts := strings.Split(site.Version, "|")
		ver, lang, width := "5", "0", "320"
		if len(parts) > 0 && parts[0] != "" {
			ver = parts[0]
		}
		if len(parts) > 1 && parts[1] != "" {
			lang = parts[1]
		}
		if len(parts) > 2 && parts[2] != "" {
			width = parts[2]
		}
		rawSID = legacy.TextFromString("-" + ver + "-0-" + lang + "-0-" + width)
	}
	sid := auth.SIDReadState{SIDTemp: rawSID, SiteID: siteText, TJ: values.RawValue("TJ")}
	var sessionSID legacy.Text
	if value, ok := session.GetString("sid1"); ok {
		sessionSID = legacy.TextFromString(value)
	}
	auth.ReadSIDFields(&sid, sessionSID)
	if sid.Ver.String() == "" || sid.CS.String() == "" || sid.Lang.String() == "" || sid.MyUA.String() == "" || sid.Width.String() == "" {
		return nil, ErrCompatibilityPending
	}
	currentUser := int64(0)
	if sid.UserID.String() != "" {
		if parsed, ok := legacy.ParseNumeric(sid.UserID.String()); ok {
			currentUser = parsed
		}
	}
	ip := legacyIP(r)
	return &wapPageContext{values: values, site: site, session: session, emitSessionCookie: emit, filter: filter, siteID: siteID,
		currentUser: currentUser, siteText: siteText, classID: classID, sid: sid, httpStart: "http://" + r.Host + "/", host: r.Host, ip: ip}, nil
}

func (p *wapPageContext) renderSID() string {
	return p.sid.SIDTemp.String()
}

func (p *wapPageContext) baseHeader(extraCookies []string) http.Header {
	header := http.Header{"Cache-Control": {"no-cache"}}
	contentType := "text/html; charset=utf-8"
	if p.sid.Ver.String() == "1" {
		contentType = "text/vnd.wap.wml; charset=utf-8"
	}
	header.Set("Content-Type", contentType)
	if p.emitSessionCookie {
		if cookie, err := ASPNETSessionCookieHeader(p.session.ID()); err == nil {
			header.Add("Set-Cookie", cookie)
		}
	}
	for _, cookie := range extraCookies {
		header.Add("Set-Cookie", cookie)
	}
	return header
}

func (p *wapPageContext) loginResponse(page render.LoginPage, cookies []string) Response {
	return Response{Status: http.StatusOK, Header: p.baseHeader(cookies), Body: []byte(render.BlankSiteLogin(page))}
}

func (p *wapPageContext) registrationResponse(page render.RegistrationPage) Response {
	return Response{Status: http.StatusOK, Header: p.baseHeader(nil), Body: []byte(render.Registration(page))}
}

func (f LegacyFlow) recordVisit(ctx context.Context, r *http.Request, page *wapPageContext) {
	nickname := "游客"
	_ = f.Users.RecordLoginVisit(ctx, page.site, page.siteID, page.currentUser, nickname, page.ip, r.Referer(), r.UserAgent(), f.clock())
}

func (f LegacyFlow) clock() time.Time {
	return f.Now().In(legacy.Shanghai())
}

func legacyUsername(value string) bool {
	if value == "" {
		return false
	}
	for _, c := range strings.ToLower(value) {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func legacyIP(r *http.Request) string {
	if address, ok := originalIISClientIP(r); ok {
		return address
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && host != "" {
		return host
	}
	if r.RemoteAddr != "" {
		return r.RemoteAddr
	}
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		return forwarded
	}
	return "0.0.0.0"
}
