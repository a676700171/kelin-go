package frontend

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

const (
	LoginPath           = "/waplogin.html"
	GeneralLoginPath    = "/waplogi.html"
	LoginLogoPath       = "/Template/unified/kelin-login-logo.gif"
	LoginBackgroundPath = "/Template/unified/kelin-login-background.jpg"
)

type LoginPresentation string

const (
	LoginMainSite LoginPresentation = "MAIN"
	LoginGeneral  LoginPresentation = "GENERAL"
)

type LoginOutcome string

const (
	LoginForm          LoginOutcome = "FORM"
	LoginAuthenticated LoginOutcome = "OK"
	LoginEmptyUsername LoginOutcome = "IDNULL"
	LoginEmptyPassword LoginOutcome = "PASSNULL"
	LoginUnknownUser   LoginOutcome = "NOTEXIST"
	LoginWrongPassword LoginOutcome = "PASSERR"
	LoginLockedUser    LoginOutcome = "USERLOCK"
	LoginLimitReached  LoginOutcome = "MAXLOGIN"
	LoginDenied        LoginOutcome = "DENIED"
	LoginWeixin        LoginOutcome = "weixin"
)

// The service supplies business outcomes only. Passwords and account models
// must never enter a presentation model.
type LoginView struct {
	PageContext
	Outcome                                 LoginOutcome
	Username, SaveSID, LoginLimit           string
	BackURL, ContinueURL, Message           string
	ShowSiteRegistration                    bool
	Presentation                            LoginPresentation
	RegistrationURL                         string
	PublicAccountID, PublicAccountName      string
	ConfigWarning, ShowQQLogin, ShowWXLogin bool
	AuxiliaryLinks                          NativeLoginAuxiliaryLinks
	CustomLayout                            *NativePageLayout
}

// Only registered native routes supplied by the backend are enabled. Empty
// capabilities retain their labels as pending on confirmed native pages.
type NativeLoginAuxiliaryLinks struct {
	RecoveryURL, SiteCreationURL, QQAuthorizationURL string
}

type LoginResult struct {
	Status      int
	View        LoginView
	SetCookies  []string
	RedirectURL string
}

// Implemented by the backend's complete member login service. A credential
// decision alone is not completion of Session/SID/cookies/database work.
type LoginPageService interface {
	LoadLoginPage(context.Context, *http.Request) (LoginResult, error)
}

type LoginFrontend struct{ service LoginPageService }

func NewLoginFrontend(service LoginPageService) (*LoginFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native member login service is required")
	}
	return &LoginFrontend{service: service}, nil
}

func (f *LoginFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.service) || r == nil {
		return errors.New("native frontend and engine are required")
	}
	return registerNativeRoutes(r, f.nativeRoutes())
}

func (f *LoginFrontend) nativeRoutes() []nativeRoute {
	return []nativeRoute{
		{http.MethodGet, LoginPath, f.login}, {http.MethodPost, LoginPath, f.login},
		{http.MethodGet, GeneralLoginPath, f.login}, {http.MethodPost, GeneralLoginPath, f.login},
	}
}

func (f *LoginFrontend) login(c *gin.Context) {
	result, err := f.service.LoadLoginPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if result.View.Outcome != "" {
			unavailable(c, errors.New("native login redirect must not carry a rendered outcome"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Outcome == LoginAuthenticated && result.Status != http.StatusOK {
		unavailable(c, errors.New("inconsistent native login success status"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		return RenderLogin(w, result.View)
	})
}

func unavailable(c *gin.Context, err error) {
	_ = c.Error(err)
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("FUNCTION_UNAVAILABLE\n"))
	c.Abort()
}

type loginTemplateData struct {
	LoginView
	Labels                                                                     loginLabels
	Layout                                                                     pageLayout
	HomeURL, LoginURL, RegisterURL, RecoverURL, SiteRegistrationURL, SearchURL string
	ErrorMessage                                                               string
	RegistrationPendingReason                                                  string
	AuxiliaryPendingReason                                                     string
	Success                                                                    bool
	MainSite                                                                   bool
	LogoURL, QQLoginURL, WXLoginURL, InfoMessage                               string
}

func RenderLogin(w io.Writer, view LoginView) error {
	view.PageContext = ClonePageContext(view.PageContext)
	if view.Outcome == LoginDenied {
		page, err := nativeDeniedPageContext(view.PageContext)
		if err != nil {
			return err
		}
		view.PageContext = page
	}
	if view.Outcome == LoginAuthenticated && view.Navigation != nil && view.Navigation.State != NativeAccountMember {
		return errors.New("authenticated login navigation requires confirmed member state")
	}
	labels, _ := labelsFor(view.Lang)
	// WapLogin has distinct recovery wording; WapLogi keeps its original return row.
	switch view.Lang {
	case "0":
		labels.Home, labels.RegisterSite = "\u8fd4\u56de\u4e0a\u7ea7\u9875\u9762", "\u7533\u8bf7\u7ad9\u957f\u5efa\u7ad9"
		if view.Presentation == LoginMainSite {
			labels.Recover = "\u627e\u56de\u5bc6\u7801/ID"
		}
	case "1":
		labels.Home, labels.RegisterSite = "\u8fd4\u56de\u4e0a\u7d1a\u9801\u9762", "\u7533\u8acb\u7ad9\u9577\u5efa\u7ad9"
		if view.Presentation == LoginMainSite {
			labels.Recover = "\u627e\u56de\u5bc6\u78bc/ID"
		}
	default:
		labels.Home = "Return to the previous page"
		if view.Presentation == LoginMainSite {
			labels.Recover = "Recover password / ID"
		}
	}
	layout, err := newPageLayout(view.PageContext, labels.Title)
	if err != nil {
		return err
	}
	if view.Presentation != LoginMainSite && view.Presentation != LoginGeneral {
		return errors.New("native login presentation policy is missing or unknown")
	}
	registrationURL, err := NativePageURL(view.RegistrationURL)
	if err != nil {
		return errors.New("native login registration target is missing or invalid")
	}
	if layout.HasAccountNavigation {
		registrationURL = layout.RegisterURL
	} else {
		layout.RegisterURL = registrationURL
	}
	loginPath := GeneralLoginPath
	if view.Presentation == LoginMainSite {
		loginPath = LoginPath
	}
	data := loginTemplateData{
		LoginView: view, Labels: labels, Layout: layout,
		HomeURL:                   layout.HomeURL,
		LoginURL:                  pageURL(loginPath, view.PageContext, false),
		RegisterURL:               registrationURL,
		RegistrationPendingReason: layout.RegistrationPendingReason,
		AuxiliaryPendingReason:    labels.PendingFeature,
		RecoverURL:                pageURL("/wapgetpw.html", view.PageContext, false),
		SiteRegistrationURL:       pageURL("/wapregsite.html", view.PageContext, false),
		SearchURL:                 layout.SearchURL,
		MainSite:                  view.Presentation == LoginMainSite,
		LogoURL:                   LoginLogoPath,
		QQLoginURL:                pageURL("/oauth/qq/qqlogin.html", view.PageContext, true),
		WXLoginURL:                pageURL(GeneralLoginPath, view.PageContext, true) + "&action=weixin",
	}
	if layout.HasAccountNavigation || view.AuxiliaryLinks != (NativeLoginAuxiliaryLinks{}) {
		for _, target := range []struct {
			value  string
			output *string
		}{
			{view.AuxiliaryLinks.RecoveryURL, &data.RecoverURL},
			{view.AuxiliaryLinks.SiteCreationURL, &data.SiteRegistrationURL},
			{view.AuxiliaryLinks.QQAuthorizationURL, &data.QQLoginURL},
		} {
			value, err := nativeLoginAuxiliaryURL(target.value, view.PageContext)
			if err != nil {
				return err
			}
			*target.output = value
		}
	}
	if view.BackURL == "" {
		data.BackURL = data.HomeURL
	} else {
		value, err := NativePageURL(view.BackURL)
		if err != nil {
			return err
		}
		data.BackURL = value
	}
	switch view.Outcome {
	case LoginAuthenticated:
		value, err := NativePageURL(view.ContinueURL)
		if err != nil {
			return err
		}
		data.ContinueURL, data.Success = value, true
	case LoginForm:
	case LoginEmptyUsername:
		data.ErrorMessage = labels.EmptyUsername
	case LoginEmptyPassword:
		data.ErrorMessage = labels.EmptyPassword
	case LoginUnknownUser:
		data.ErrorMessage = labels.UnknownUser
	case LoginWrongPassword:
		data.ErrorMessage = labels.WrongPassword
	case LoginLockedUser:
		data.ErrorMessage = labels.LockedUser + " " + labels.EmailActivation
	case LoginLimitReached:
		data.ErrorMessage = fmt.Sprintf(labels.LimitReached, view.LoginLimit)
	case LoginDenied:
		if view.Message == "" {
			return errors.New("native login denial message is missing")
		}
		data.ErrorMessage = view.Message
	case LoginWeixin:
		if view.PublicAccountID == "" {
			data.InfoMessage = labels.WeixinUnconfigured
		} else {
			data.InfoMessage = fmt.Sprintf(labels.WeixinInstructions, view.PublicAccountName, view.PublicAccountID)
		}
	default:
		return errors.New("unknown native login outcome")
	}
	data.CustomLayout = nil
	custom := view.CustomLayout
	// The latest main-site success page deliberately uses the default shell.
	if data.MainSite && data.Success {
		custom = nil
	}
	refresh := ""
	if data.Success {
		refresh = data.ContinueURL
	}
	return renderNativeLayout(w, loginTemplate, "login.html", custom, nativeLayoutData{
		Layout: layout, Page: data, RefreshURL: refresh,
	})
}

func nativeLoginAuxiliaryURL(value string, page PageContext) (string, error) {
	if value == "" {
		return "", nil
	}
	parsed, err := accountNavigationURL(value)
	if err != nil || accountNavigationHasSID(parsed) {
		return "", errors.New("native login auxiliary capability has a nonnative or private target")
	}
	var ids []string
	for name, values := range parsed.Query() {
		if strings.EqualFold(name, "siteid") {
			ids = append(ids, values...)
		}
	}
	if len(ids) != 1 || page.SiteID == "" || ids[0] != page.SiteID {
		return "", errors.New("native login auxiliary capability does not match the selected site")
	}
	if back := parsed.Query().Get("backurl"); back != "" {
		returnURL, err := accountNavigationURL(back)
		if err != nil || accountNavigationHasSID(returnURL) {
			return "", errors.New("native login auxiliary return target is nonnative or private")
		}
	}
	return parsed.String(), nil
}
