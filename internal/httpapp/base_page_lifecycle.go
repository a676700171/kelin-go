package httpapp

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

// BasePage endpoints opt in independently of PageWap. They share only the
// deployment/configuration, provider, System.Web transport and session store.
type LegacySiteRuntime struct {
	WAPHomepageRuntime
	statics            *auth.BasePageStaticValues
	styleBLL           *repository.SitePreviewStyleBLLRuntime
	linkDesktopAddUser *auth.LinkDesktopAddUserStatics
}

func NewLegacySiteRuntime(flow LegacyFlow) (*LegacySiteRuntime, error) {
	if flow.WAPSettings == nil {
		return nil, auth.ErrBasePagePending
	}
	if flow.WAPApplication == nil {
		flow.WAPApplication = &auth.WAPApplicationState{}
	}
	if flow.WAPLogout == nil {
		flow.WAPLogout = &wapLogoutStaticOwner{}
	}
	if flow.WAPAdminClassList == nil {
		flow.WAPAdminClassList = &wapAdminClassListStaticOwner{}
	}
	if flow.WAPReferenceChrome == nil {
		flow.WAPReferenceChrome = &wapReferenceChromeStaticOwner{}
	}
	if flow.WAPReferenceLayout == nil {
		flow.WAPReferenceLayout = &wapReferenceLayoutRuntime{}
	}
	if flow.WAPReferenceUserInfo == nil {
		flow.WAPReferenceUserInfo = &wapReferenceUserInfoRuntime{}
	}
	runtime := &LegacySiteRuntime{WAPHomepageRuntime: WAPHomepageRuntime{LegacyFlow: flow}, statics: &auth.BasePageStaticValues{}}
	runtime.linkDesktopAddUser = auth.NewLinkDesktopAddUserStatics()
	runtime.styleBLL = repository.NewSitePreviewStyleBLLRuntime(func(instance legacy.Text) (*repository.SitePreviewStyleConnection, error) {
		if flow.WAPBLL == nil || flow.WAPBLL.Resolve == nil {
			return nil, auth.ErrSitePreviewPending
		}
		owner, err := flow.WAPBLL.Resolve(instance)
		if err != nil {
			return nil, err
		}
		if owner == nil {
			return nil, auth.ErrSitePreviewPending
		}
		return &repository.SitePreviewStyleConnection{DB: owner.CommandDB, Identity: owner.Identity}, nil
	})
	if err := auth.InitBasePageStatics(runtime.statics, flow.WAPSettings.GetAppString); err != nil {
		return nil, err
	}
	return runtime, nil
}

type basePageHTTP struct {
	state       auth.BasePageState
	owner       *repository.WAPBLLConnection
	http        *WAPHomepageHTTP
	session     *ASPNETSession
	loadHandler bool
}

func (f *LegacySiteRuntime) newBasePageHTTP(c *gin.Context) (*basePageHTTP, func(), error) {
	page := &basePageHTTP{}
	err := auth.InitBasePage(&page.state, f.basePageHTTPInitSteps(c, page))
	if err != nil {
		return nil, nil, err
	}
	unlock, err := f.acquireBasePageHTTPSession(c, page)
	if err != nil {
		return nil, nil, err
	}
	return page, unlock, nil
}

// Derived constructors own their one BasePage initialization. The returned
// state is passed directly to Load rather than copied into a second BasePage.
func (f *LegacySiteRuntime) newDerivedBasePageHTTP(c *gin.Context, construct func(auth.BasePageInitSteps) (*auth.BasePageState, error)) (*basePageHTTP, *auth.BasePageState, func(), error) {
	if construct == nil {
		return nil, nil, nil, auth.ErrBasePagePending
	}
	page := &basePageHTTP{}
	state, err := construct(f.basePageHTTPInitSteps(c, page))
	if err != nil {
		return nil, nil, nil, err
	}
	if state == nil {
		return nil, nil, nil, auth.ErrBasePagePending
	}
	unlock, err := f.acquireBasePageHTTPSession(c, page)
	if err != nil {
		return nil, nil, nil, err
	}
	return page, state, unlock, nil
}

func (f *LegacySiteRuntime) basePageHTTPInitSteps(c *gin.Context, page *basePageHTTP) auth.BasePageInitSteps {
	return auth.BasePageInitSteps{
		Config: f.WAPSettings.GetAppString,
		Connection: func(instance legacy.Text) (legacy.Text, error) {
			if f.WAPBLL == nil || f.WAPBLL.Resolve == nil {
				return nil, auth.ErrBasePagePending
			}
			owner, err := f.WAPBLL.Resolve(instance)
			if err != nil {
				return nil, err
			}
			if owner == nil {
				return nil, auth.ErrBasePagePending
			}
			page.owner = owner
			return owner.Identity, nil
		},
		NewWML: func() (*auth.WAPWMLContext, error) { return &auth.WAPWMLContext{}, nil },
		PageConstructor: func() error {
			page.http = NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{UnifiedPageStyle: f.UnifiedPageStyleEnabled()})
			_, err := page.http.incoming()
			return err
		},
		SubscribeLoad: func() error { page.loadHandler = true; return nil },
	}
}

func (f *LegacySiteRuntime) acquireBasePageHTTPSession(c *gin.Context, page *basePageHTTP) (func(), error) {
	if page == nil || page.http == nil || !page.loadHandler {
		return nil, auth.ErrBasePagePending
	}
	// ASP.NET session state is acquired after handler construction and before
	// Load. Do not parse the form, run the page or emit bytes during binding.
	cookie, err := page.http.RequestCookie(legacy.TextFromString(ASPNETSessionCookieName))
	if err != nil {
		return nil, err
	}
	var cookieValue *string
	if cookie != nil {
		value, err := cookie.Value()
		if err != nil {
			return nil, err
		}
		text := value.String()
		cookieValue = &text
	}
	session, emit, err := f.Sessions.Open(cookieValue)
	if err != nil {
		return nil, err
	}
	page.session = session
	unlock := session.LockRequest()
	if emit {
		header, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			unlock()
			return nil, err
		}
		c.Writer.Header().Add("Set-Cookie", header)
	}
	return unlock, nil
}

func (p *basePageHTTP) readSiteID() (legacy.Text, error) {
	first, exists := p.session.GetText("Cache:SiteId")
	if !exists || first == nil {
		return legacy.Text{}, nil
	}
	value, exists := p.session.GetText("Cache:SiteId")
	if !exists || value == nil {
		return nil, legacy.ErrCLRNullString
	}
	return value, nil
}

// Use only the already-open, signed self-owned deployment authority. The
// retired vendor registration/decryption/network helpers are not reintroduced.
func (f *LegacySiteRuntime) basePageDeployment(p *basePageHTTP) (licensing.SelfClaims, bool, error) {
	if f.SelfLicenses == nil || f.Now == nil {
		return licensing.SelfClaims{}, false, auth.ErrBasePagePending
	}
	host, err := p.http.ServerVariable(legacy.TextFromString("HTTP_HOST"))
	if err != nil {
		return licensing.SelfClaims{}, false, err
	}
	claims, err := f.SelfLicenses.ActiveDeployment(licensing.HostDomain(host.String()), f.Now().In(legacy.Shanghai()))
	if err == nil {
		return claims, true, nil
	}
	for _, inactive := range []error{licensing.ErrSelfUnknown, licensing.ErrSelfSignature, licensing.ErrSelfBinding, licensing.ErrSelfExpired, licensing.ErrSelfRevoked} {
		if errors.Is(err, inactive) {
			return licensing.SelfClaims{}, false, nil
		}
	}
	return licensing.SelfClaims{}, false, err
}

func (f *LegacySiteRuntime) loadBasePageHTTP(p *basePageHTTP) error {
	if p == nil {
		return auth.ErrBasePagePending
	}
	return f.loadBasePageHTTPState(p, &p.state)
}

func (f *LegacySiteRuntime) loadBasePageHTTPState(p *basePageHTTP, state *auth.BasePageState) error {
	if p == nil || !p.loadHandler || state == nil {
		return auth.ErrBasePagePending
	}
	steps := auth.BasePageLoadSteps{
		Statics: f.statics,
		RegistrationInfo: func() (legacy.Text, error) {
			_, active, err := f.basePageDeployment(p)
			if err != nil {
				return nil, err
			}
			if active {
				return legacy.TextFromString("1"), nil
			}
			return legacy.TextFromString("0"), nil
		},
		FunctionInfo: func() (legacy.Text, error) {
			claims, active, err := f.basePageDeployment(p)
			if err != nil {
				return nil, err
			}
			if !active {
				return legacy.TextFromString("|0|0"), nil
			}
			return legacy.TextFromString("|" + claims.Version + "|" + strconv.FormatInt(claims.SiteID, 10)), nil
		},
		Response: func() (*auth.BasePageResponse, error) {
			r, err := p.http.Response()
			if err != nil {
				return nil, err
			}
			return &auth.BasePageResponse{
				ContentType: func(value legacy.Text) error {
					return r.Set(auth.WAPResponseProperty{Name: "ContentType", Text: value})
				},
				Write: r.Write, End: r.End,
			}, nil
		},
		HTTPHost: func() (legacy.Text, error) { return p.http.ServerVariable(legacy.TextFromString("HTTP_HOST")) },
		SetSiteID: func(value legacy.Text) error {
			if !p.session.SetText("Cache:SiteId", value) {
				return auth.ErrBasePagePending
			}
			return nil
		},
		ReadSiteID: p.readSiteID,
		CheckSQL:   func() error { return auth.ErrBasePagePending },
		SetWML:     setBasePageWML,
		// Diagnostic exception serialization and registered startup scripts
		// require their original lifecycle adapter; a Go error is not CLR text.
		ExceptionText: func(error) (legacy.Text, error) { return nil, auth.ErrBasePagePending },
		ErrorToString: func(value legacy.Text) (legacy.Text, error) {
			return auth.BasePageErrorToString(value, f.WAPSettings.GetAppString)
		},
		ShowMessage: func(legacy.Text) error { return auth.ErrBasePagePending },
	}
	return auth.LoadBasePage(state, steps)
}

func setBasePageWML(w *auth.WAPWMLContext, name string, value legacy.Text) error {
	if w == nil {
		return legacy.ErrCLRNullString
	}
	var field *legacy.Text
	switch name {
	case "ver":
		field = &w.Ver
	case "siteid":
		field = &w.SiteID
	case "siteUserName":
		field = &w.SiteUsername
	case "nickname":
		field = &w.Nickname
	case "userid":
		field = &w.UserID
	case "classid":
		field = &w.ClassID
	case "parentid":
		field = &w.ParentID
	case "sid":
		field = &w.SID
	case "http_start":
		field = &w.HTTPStart
	case "mycss":
		field = &w.CSS
	case "strUrl":
		field = &w.URL
	default:
		return auth.ErrBasePagePending
	}
	*field = value
	return nil
}

func completeBasePageHTTP(p *basePageHTTP, err error) error {
	if err != nil {
		if p.http.ended && errors.Is(err, ErrWAPHomepageResponseEnded) {
			return nil
		}
		return err
	}
	if p.http.ended {
		return nil
	}
	return p.http.Complete()
}

func (f *LegacySiteRuntime) ServeSiteIndex(c *gin.Context) error {
	p, unlock, err := f.newBasePageHTTP(c)
	if err != nil {
		return err
	}
	defer unlock()
	if err := f.loadBasePageHTTP(p); err != nil {
		return completeBasePageHTTP(p, err)
	}
	// Index uses KL_SITEID, not the Session-backed BasePage.SiteId property.
	state := &auth.SiteIndexState[any]{Version: p.state.Version, HTTPStart: p.state.HTTPStart, SiteID: p.state.SiteID}
	err = auth.LoadSiteIndex(state, auth.SiteIndexSteps[any]{Response: func() (*auth.SiteIndexResponse, error) {
		r, err := p.http.Response()
		if err != nil {
			return nil, err
		}
		return &auth.SiteIndexResponse{Write: r.Write, End: r.End, Redirect: r.Redirect}, nil
	}})
	return completeBasePageHTTP(p, err)
}

func (f *LegacySiteRuntime) ServeAdminLayoutTip(c *gin.Context, down bool) error {
	p, unlock, err := f.newBasePageHTTP(c)
	if err != nil {
		return err
	}
	defer unlock()
	if err := f.loadBasePageHTTP(p); err != nil {
		return completeBasePageHTTP(p, err)
	}
	state := &auth.AdminLayoutTipState{ClassID: legacy.Text{}, Top: legacy.Text{}}
	steps := adminLayoutTipStorageSteps(c.Request.Context(), p.owner)
	steps.GetRequestValue = f.basePageRequestValue(p.http)
	steps.URLtoWAP = auth.AdminLayoutURLtoWAP
	steps.CheckManager = func(level legacy.Text) error {
		return auth.CheckBasePageManagerLvl(level, basePageManagerSteps(p.http, p.session, func() (legacy.Text, error) { return p.state.HTTPStart, nil }))
	}
	steps.SiteID = p.readSiteID
	steps.Write = p.http.Write
	steps.Response = func() error { _, err := p.http.Response(); return err }
	if err := auth.LoadAdminLayoutTip(state, steps, down); err != nil {
		return completeBasePageHTTP(p, err)
	}
	template, err := originalAdminLayoutTipTemplate(down)
	if err != nil {
		return err
	}
	siteID, err := p.readSiteID()
	if err != nil {
		return err
	}
	form, err := template.Render(state, siteID)
	if err != nil {
		return err
	}
	if err := p.http.Write(form); err != nil {
		return err
	}
	return completeBasePageHTTP(p, nil)
}
