package httpapp

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

var ErrNativeAdminSiteDependencies = errors.New("native admin site dependencies are missing")

type NativeAdminDefaultsStore interface {
	Read(context.Context, int64) (repository.NativeAdminDefaults, error)
	Save(context.Context, int64, string, auth.NativeAdminDefaultsInput) (repository.NativeAdminDefaultsSaveResult, error)
}

type NativeAdminSiteDependencies struct {
	Sessions               *ASPNETSessionStore
	Accounts               AdminAuthenticationAccounts
	Menus                  AdminAuthenticationMenus
	IdentityDefinitions    *NativeIdentityDefinitionsModule
	Defaults               NativeAdminDefaultsStore
	SiteInfo               NativeAdminSiteInfoStore
	RegistrationPolicy     NativeAdminRegistrationPolicyStore
	Domain                 *repository.NativeAdminDirectDomainOwner
	DomainApplication      *auth.WAPApplicationState
	DomainLicenses         *licensing.Authority
	CharReplace            NativeAdminCharReplaceStore
	CharReplaceApplication *auth.WAPApplicationState
	CharReplaceNavigation  NativeCharReplaceNavigation
	Reads                  *NativeAdminReads
	Settings               *legacy.AppSettings
	Matching               auth.WAPCultureSteps
	Now                    func() time.Time
	NewRandom              func() (*legacy.FrameworkRandom, error)
	OfficialDomain         string
}

type NativeAdminSite struct {
	dependencies      NativeAdminSiteDependencies
	factory           nativeAdminOperationFactory
	registeredPaths   []string
	registeredEngine  *gin.Engine
	layoutClassRoutes *NativeAdminLayoutClassRegistrar
	classDeleteRoutes *NativeAdminClassDeleteRegistrar
}

func NewNativeAdminSite(d NativeAdminSiteDependencies) (*NativeAdminSite, error) {
	if d.Sessions == nil || nativeMemberLoginMissing(d.Accounts) || nativeMemberLoginMissing(d.Menus) ||
		nativeMemberLoginMissing(d.Defaults) || d.Settings == nil || d.Matching.IndexOf == nil || d.Now == nil {
		return nil, ErrNativeAdminSiteDependencies
	}
	if d.SiteInfo != nil && nativeMemberLoginMissing(d.SiteInfo) {
		return nil, ErrNativeAdminSiteDependencies
	}
	if d.RegistrationPolicy != nil && nativeMemberLoginMissing(d.RegistrationPolicy) {
		return nil, ErrNativeAdminSiteDependencies
	}
	if !nativeCharReplaceDependenciesValid(d) {
		return nil, ErrNativeAdminSiteDependencies
	}
	if !nativeDomainDependenciesValid(d) {
		return nil, ErrNativeAdminSiteDependencies
	}
	if d.Reads != nil {
		if d.Reads.dependencies.Sessions != d.Sessions {
			return nil, ErrNativeAdminSiteDependencies
		}
		if _, err := NewNativeAdminReads(d.Reads.dependencies); err != nil {
			return nil, errors.Join(ErrNativeAdminSiteDependencies, err)
		}
	}
	factory := newDirectNativeAdminOperationFactory(d.Accounts, d.Settings, d.Matching, d.Now)
	if d.NewRandom == nil {
		d.NewRandom = func() (*legacy.FrameworkRandom, error) {
			return legacy.NewDefaultFrameworkRandom(legacy.EnvironmentTickCount)
		}
	}
	return &NativeAdminSite{dependencies: d, factory: factory}, nil
}

func (s *NativeAdminSite) RegisterNativeRoutes(router *gin.Engine) error {
	if s == nil || router == nil || s.factory == nil {
		return ErrNativeAdminSiteDependencies
	}
	if s.dependencies.SiteInfo != nil && nativeMemberLoginMissing(s.dependencies.SiteInfo) {
		return ErrNativeAdminSiteDependencies
	}
	if s.dependencies.RegistrationPolicy != nil && nativeMemberLoginMissing(s.dependencies.RegistrationPolicy) {
		return ErrNativeAdminSiteDependencies
	}
	if !nativeCharReplaceDependenciesValid(s.dependencies) {
		return ErrNativeAdminSiteDependencies
	}
	if !nativeDomainDependenciesValid(s.dependencies) {
		return ErrNativeAdminSiteDependencies
	}
	if s.dependencies.Reads != nil {
		if s.dependencies.Reads.dependencies.Sessions != s.dependencies.Sessions {
			return ErrNativeAdminSiteDependencies
		}
		if _, err := NewNativeAdminReads(s.dependencies.Reads.dependencies); err != nil {
			return errors.Join(ErrNativeAdminSiteDependencies, err)
		}
	}
	handlers := map[string]func(context.Context, *http.Request) (Response, error){
		"/admin/login.html": s.login, "/admin/captcha.gif": s.captcha,
		"/admin/index.html": s.index, "/admin/top.html": s.top,
		"/admin/left.html": s.left, "/admin/mid.html": s.mid,
		"/admin/welcome.html": s.welcome, "/admin/logout.html": s.logout,
		"/admin/sitedefaults.html":      s.defaults,
		"/admin/sitebasetree.html":      s.settingsTree,
		"/admin/settingstip.html":       s.settingsTip,
		nativeAdminOriginalShellCSSPath: serveNativeAdminOriginalShellCSS,
	}
	if s.dependencies.SiteInfo != nil {
		handlers["/admin/siteinfo.html"] = s.siteInfo
	}
	if s.dependencies.RegistrationPolicy != nil {
		handlers["/admin/sms_close.html"] = s.registrationPolicy
	}
	if s.nativeDomainBound() {
		handlers["/admin/domain.html"] = s.domain
	}
	if !nativeMemberLoginMissing(s.dependencies.CharReplace) {
		for _, path := range []string{"/admin/charreplace/list.html", "/admin/charreplace/add.html", "/admin/charreplace/mod.html", "/admin/charreplace/del.html"} {
			handlers[path] = s.charReplace
		}
	}
	if s.dependencies.Reads != nil {
		handlers["/admin/usermanage.html"] = s.dependencies.Reads.users
		handlers["/admin/forum.html"] = s.dependencies.Reads.forum
		if global := s.dependencies.Reads.globalForum; global != nil {
			if global.reads != s.dependencies.Reads || nativeAdminGlobalForumMissing(global.store) || global.present == nil {
				return errNativeAdminReads
			}
			handlers["/admin/forum.html"] = global.Handle
		}
	}
	// Preflight all paths so a duplicate does not leave a partial registrar.
	for _, route := range router.Routes() {
		if _, exists := handlers[route.Path]; exists {
			return errors.New("native admin route is already registered")
		}
	}
	paths := make([]string, 0, len(handlers))
	for path := range handlers {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		router.Any(path, nativeAdminResponseHandler(handlers[path]))
	}
	s.registeredPaths = paths
	s.registeredEngine = router
	return nil
}

func nativeAdminResponseHandler(handler func(context.Context, *http.Request) (Response, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		response, err := handler(c.Request.Context(), c.Request)
		if err != nil {
			_ = c.Error(err)
			response = Response{Status: http.StatusServiceUnavailable, Header: http.Header{"Content-Type": {"text/plain; charset=utf-8"}}, Body: []byte("\u540e\u53f0\u539f\u751f\u670d\u52a1\u6682\u4e0d\u53ef\u7528\uff1b\u672a\u786e\u8ba4\u64cd\u4f5c\uff0c\u8bf7\u52ff\u81ea\u52a8\u91cd\u8bd5\u3002")}
		}
		for name, values := range response.Header {
			for _, value := range values {
				c.Writer.Header().Add(name, value)
			}
		}
		c.Header("Cache-Control", "no-store")
		status := response.Status
		if status == 0 {
			status = http.StatusOK
		}
		c.Status(status)
		_, _ = c.Writer.Write(response.Body)
	}
}

func (s *NativeAdminSite) open(r *http.Request) (*adminPageContext, error) {
	return openNativeAdminPage(s.dependencies.Sessions, r)
}

func (s *NativeAdminSite) login(ctx context.Context, r *http.Request) (Response, error) {
	if response, ok := nativeAdminMethod(r, http.MethodGet, http.MethodPost); !ok {
		return response, nil
	}
	if r.Method == http.MethodPost {
		kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || kind != "application/x-www-form-urlencoded" {
			return Response{Status: http.StatusUnsupportedMediaType}, nil
		}
	}
	page, err := s.open(r)
	if err != nil {
		return Response{Status: http.StatusBadRequest}, nil
	}
	base := render.NativeAdminOriginalLogin(render.NativeAdminOriginalLoginPage{AvailablePaths: s.registeredPaths})
	if r.Method == http.MethodGet {
		return page.htmlResponse(base), nil
	}
	submission, err := auth.PrepareAdminLogin(page.values, legacy.InputFilter{})
	if err != nil {
		return Response{Status: http.StatusBadRequest}, nil
	}
	result, err := (AdminAuthenticationService{Accounts: s.dependencies.Accounts, Menus: s.dependencies.Menus, Settings: s.dependencies.Settings}).AuthenticateNative(ctx, submission, page.session, legacyIP(r))
	if err != nil {
		return Response{}, err
	}
	if result.Outcome == AdminLoginAuthenticated {
		return page.redirect("/admin/index.html"), nil
	}
	if result.Outcome == AdminLoginNotSubmitted {
		return page.htmlResponse(base), nil
	}
	message := "\u767b\u5f55\u672a\u6210\u529f\uff1b\u8bf7\u6838\u5bf9\u8d26\u53f7\u3001\u5bc6\u7801\u548c\u9a8c\u8bc1\u7801\u3002"
	if result.Outcome == AdminLoginAccountLocked || result.Outcome == AdminLoginSiteLocked {
		message = "\u8d26\u53f7\u6216\u7f51\u7ad9\u5f53\u524d\u4e0d\u5141\u8bb8\u540e\u53f0\u767b\u5f55\u3002"
	}
	response := page.htmlResponse(render.NativeAdminOriginalLogin(render.NativeAdminOriginalLoginPage{Message: message, AvailablePaths: s.registeredPaths}))
	response.Status = http.StatusForbidden
	return response, nil
}

func (s *NativeAdminSite) captcha(_ context.Context, r *http.Request) (Response, error) {
	if response, ok := nativeAdminMethod(r, http.MethodGet); !ok {
		return response, nil
	}
	page, err := s.open(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	random, err := s.dependencies.NewRandom()
	if err != nil {
		return Response{}, err
	}
	if random == nil {
		return Response{}, ErrNativeAdminSiteDependencies
	}
	code, err := legacy.NumericCaptchaCode(random, 4)
	if err != nil || !page.session.SetString("CheckCode", code) {
		return Response{}, errors.Join(err, ErrNativeAdminSiteDependencies)
	}
	data, err := renderAdminCaptchaWithFactory(code, s.dependencies.NewRandom)
	if err != nil {
		return Response{}, err
	}
	header := http.Header{"Content-Type": {"image/gif"}}
	page.addSessionCookie(header)
	return Response{Status: http.StatusOK, Header: header, Body: data}, nil
}

// Shell pages also re-read identity: a complete old login cannot override a
// later lock, role change or owner mismatch. Call only under the Session lock.
func (s *NativeAdminSite) identity(ctx context.Context, page *adminPageContext, ownerSink ...**auth.UserModel) (*auth.UserModel, bool, error) {
	siteID, userID, ok := nativeAdminLoginIdentity(page.session)
	if !ok {
		return nil, false, nil
	}
	account, err := s.dependencies.Accounts.FindAdminByID(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	level, _ := page.session.GetString("Cache:ManagerLvl")
	if account == nil || account.Profile == nil || account.UserID != userID || account.Profile.UserID != userID ||
		account.Profile.ManagerLevel != level || account.LockUser == 1 || account.Profile.LockUser == 1 ||
		(level != "00" && level != "01" && level != "03" && level != "04") || (account.Profile.SiteID != siteID && level != "00") {
		nativeAdminClearLoginProof(page.session)
		return nil, false, nil
	}
	owner := account.Profile
	if userID != siteID {
		ownerAccount, err := s.dependencies.Accounts.FindAdminByID(ctx, siteID)
		if err != nil {
			return nil, false, err
		}
		if ownerAccount == nil || ownerAccount.Profile == nil {
			return nil, false, nil
		}
		owner = ownerAccount.Profile
	}
	if owner.UserID != siteID || owner.SiteID != siteID || owner.LockUser == 1 {
		nativeAdminClearLoginProof(page.session)
		return nil, false, nil
	}
	for _, sink := range ownerSink {
		if sink != nil {
			*sink = owner
		}
	}
	return account.Profile, true, nil
}

func (s *NativeAdminSite) shell(ctx context.Context, r *http.Request, body func(*adminPageContext, *auth.UserModel) string) (Response, error) {
	return s.shellWithOwner(ctx, r, func(page *adminPageContext, actor, _ *auth.UserModel) (string, error) {
		return body(page, actor), nil
	})
}

// Reuse the owner already admitted by identity without adding a database read.
func (s *NativeAdminSite) shellWithOwner(ctx context.Context, r *http.Request, body func(*adminPageContext, *auth.UserModel, *auth.UserModel) (string, error)) (Response, error) {
	if response, ok := nativeAdminMethod(r, http.MethodGet); !ok {
		return response, nil
	}
	page, err := s.open(r)
	if err != nil {
		return Response{}, err
	}
	defer page.session.LockRequest()()
	var owner *auth.UserModel
	actor, ok, err := s.identity(ctx, page, &owner)
	if err != nil {
		return Response{}, err
	}
	if !ok {
		return page.redirect("/admin/login.html"), nil
	}
	content, err := body(page, actor, owner)
	if err != nil {
		return Response{}, err
	}
	return page.htmlResponse(content), nil
}

func (s *NativeAdminSite) index(ctx context.Context, r *http.Request) (Response, error) {
	return s.shellWithOwner(ctx, r, func(page *adminPageContext, actor, owner *auth.UserModel) (string, error) {
		title, _ := page.session.GetString("Cache:strTitle")
		if title == "" {
			title = owner.SiteName
		}
		_, assigned, err := s.nativeAdminShellMenu(page, actor)
		if err != nil {
			return "", err
		}
		destination := "/admin/welcome.html"
		if !assigned && actor.ManagerLevel == "04" {
			destination = "/admin/forum.html"
		}
		return render.NativeAdminIndexForDestination(title, destination, s.nativeAdminShellAvailablePaths(actor.ManagerLevel)...), nil
	})
}

func (s *NativeAdminSite) left(ctx context.Context, r *http.Request) (Response, error) {
	return s.shellWithOwner(ctx, r, func(page *adminPageContext, actor, _ *auth.UserModel) (string, error) {
		groups, assigned, err := s.nativeAdminShellMenu(page, actor)
		if err != nil {
			return "", err
		}
		if assigned {
			return render.NativeAdminAssignedLeft(groups, s.dependencies.OfficialDomain), nil
		}
		siteID, userID, _ := nativeAdminLoginIdentity(page.session)
		sid, _ := page.session.GetString("Cache:SID")
		return render.NativeAdminLeftAvailableForRole(strconv.FormatInt(userID, 10), strconv.FormatInt(siteID, 10), sid, s.dependencies.OfficialDomain, actor.ManagerLevel, s.nativeAdminShellAvailablePaths(actor.ManagerLevel)), nil
	})
}

func (s *NativeAdminSite) top(ctx context.Context, r *http.Request) (Response, error) {
	return s.shellWithOwner(ctx, r, func(page *adminPageContext, actor, owner *auth.UserModel) (string, error) {
		_, assigned, err := s.nativeAdminShellMenu(page, actor)
		if err != nil {
			return "", err
		}
		siteID, userID, _ := nativeAdminLoginIdentity(page.session)
		isCheck := "\u5185\u5bb9\u4e0d\u9700\u8981\u5ba1\u6838"
		if owner.IsCheck == 1 {
			isCheck = "\u5185\u5bb9\u9700\u8981\u5ba1\u6838"
		}
		vip := ""
		if owner.SiteVIP == "1" {
			vip = "VIP"
		}
		return render.NativeAdminTopWithNavigation(render.AdminTopPage{
			Logo: nativeAdminShellLocalImage(owner.SiteImg), LoginUserName: actor.Nickname,
			LoginUserID: strconv.FormatInt(userID, 10), SiteID: strconv.FormatInt(siteID, 10),
			IDName:  adminIDName(strconv.FormatInt(siteID, 10), strconv.FormatInt(userID, 10), actor.ManagerLevel),
			SiteVIP: vip, IsCheck: isCheck, OfficialDomain: s.dependencies.OfficialDomain,
		}, render.NativeAdminTopNavigation{Assigned: assigned, AvailablePaths: s.nativeAdminShellAvailablePaths(actor.ManagerLevel)}), nil
	})
}

func (s *NativeAdminSite) mid(ctx context.Context, r *http.Request) (Response, error) {
	return s.shell(ctx, r, func(*adminPageContext, *auth.UserModel) string { return render.NativeAdminMid() })
}

func (s *NativeAdminSite) welcome(ctx context.Context, r *http.Request) (Response, error) {
	return s.shellWithOwner(ctx, r, func(_ *adminPageContext, _, owner *auth.UserModel) (string, error) {
		return render.NativeAdminWelcome(owner.SiteName, ""), nil
	})
}

func (s *NativeAdminSite) logout(_ context.Context, r *http.Request) (Response, error) {
	return s.logoutLatest(r.Context(), r)
}

func (s *NativeAdminSite) defaults(ctx context.Context, r *http.Request) (Response, error) {
	return serveNativeAdminDefaultsPage(ctx, r, s.dependencies.Defaults, s.factory, s.open, true)
}
