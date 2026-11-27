package httpapp

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
)

const (
	NativeWAPLinkIndexPath  = "/link/list.html"
	NativeWAPLinkSearchPath = "/link/book_search.html"
	NativeWAPLinkListPath   = "/link/book_list.html"
	NativeWAPLinkViewPath   = "/link/book_view.html"
	NativeWAPLinkAddPath    = "/link/add.html"
	NativeWAPLinkReturnPath = "/link/gourl.html"
	NativeWAPLinkGoPath     = "/link/go.html"
	NativeWAPLinkVotePath   = "/link/vote.html"
)

type NativeWAPLinkOptions struct {
	LatestLayoutOnly      bool
	LayoutVersion         string
	ReferencePostTemplate bool
	UnifiedPageStyle      bool
	CheckIPTime           int64
	AdminCheckCode        string
	OfficialDomain        string
	AddLatest             *WAPLinkAddLatestHTTPOptions
}

// NativeWAPLinkFrontend installs only the concrete public Go flows. The
// original rendering/state machine remains behind an explicit registrar; it
// does not install or proxy an ASPX route.
type NativeWAPLinkFrontend struct {
	runtime      WAPHomepageRuntime
	view         *WAPLinkViewLatestRuntime
	addLatest    *WAPLinkAddLatestRuntime
	returnLatest NativeWAPLinkReturnLatest
	engine       *gin.Engine
}

var _ NativeRouteRegistrar = (*NativeWAPLinkFrontend)(nil)

func NewNativeWAPLinkFrontend(flow LegacyFlow, options NativeWAPLinkOptions, count NativeLinkCountExecutor, binding NativeMemberVisitBinding, applicationRoot string) (*NativeWAPLinkFrontend, error) {
	if flow.WAPSettings == nil || flow.WAPStatics == nil || flow.WAPBLL == nil || flow.WAPCache == nil ||
		flow.Culture == nil || flow.Sessions == nil || flow.Now == nil || flow.Users.DB == nil || flow.Users.Timeout <= 0 {
		return nil, auth.ErrWAPLinkPending
	}
	flow.WAPLinkPaths = auth.WAPLinkPagePaths{
		List: NativeWAPLinkListPath, Search: NativeWAPLinkSearchPath,
		View: NativeWAPLinkViewPath, Add: NativeWAPLinkAddPath,
		Return: NativeWAPLinkReturnPath, Home: "/", Go: NativeWAPLinkGoPath,
		Vote: NativeWAPLinkVotePath,
	}
	flow.WAPReferenceNativePageURL = nativeWAPLinkHomepageURL
	flow.WAPLinkChromeOwner = &nativeWAPLinkChromeOwner{}
	flow.LatestLayoutOnly = options.LatestLayoutOnly
	flow.LayoutVersion = options.LayoutVersion
	flow.ReferencePostTemplate = options.ReferencePostTemplate
	flow.UnifiedPageStyle = options.UnifiedPageStyle
	flow.CheckIPTime = options.CheckIPTime
	flow.AdminCheckCode = options.AdminCheckCode
	flow.OfficialDomain = options.OfficialDomain
	if flow.WAPReferenceLayout == nil {
		flow.WAPReferenceLayout = &wapReferenceLayoutRuntime{}
	}
	if flow.WAPReferenceUserInfo == nil {
		flow.WAPReferenceUserInfo = &wapReferenceUserInfoRuntime{}
	}
	if flow.WAPReferenceChrome == nil {
		flow.WAPReferenceChrome = &wapReferenceChromeStaticOwner{}
	}
	if flow.WAPAdminClassList == nil {
		flow.WAPAdminClassList = &wapAdminClassListStaticOwner{}
	}
	runtime := WAPHomepageRuntime{LegacyFlow: flow}
	view, err := NewWAPLinkViewLatestRuntime(&LegacySiteRuntime{WAPHomepageRuntime: runtime})
	if err != nil {
		return nil, err
	}
	frontend := &NativeWAPLinkFrontend{runtime: runtime, view: view}
	if options.AddLatest != nil {
		add, err := NewWAPLinkAddLatestRuntime(&LegacySiteRuntime{WAPHomepageRuntime: runtime}, *options.AddLatest)
		if err != nil {
			return nil, err
		}
		frontend.addLatest = add
	}
	// Account mode can run without site storage. Only gourl stays unavailable.
	if applicationRoot != "" {
		linkReturn, err := NewNativeWAPLinkReturnLatest(flow, count, binding, applicationRoot)
		if err != nil {
			return nil, err
		}
		frontend.returnLatest = *linkReturn
	}
	return frontend, nil
}

func nativeWAPLinkRoutes(engine *gin.Engine) (err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = errors.New("native WAP link route tree is invalid")
		}
	}()
	scratch := gin.New()
	for _, route := range engine.Routes() {
		scratch.Handle(route.Method, route.Path, route.HandlerFunc)
	}
	noop := func(*gin.Context) {}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, NativeWAPLinkIndexPath},
		{http.MethodGet, NativeWAPLinkColumnPath},
		{http.MethodGet, NativeWAPLinkSearchPath},
		{http.MethodGet, NativeWAPLinkListPath},
		{http.MethodPost, NativeWAPLinkListPath},
		{http.MethodGet, NativeWAPLinkViewPath},
		{http.MethodPost, NativeWAPLinkViewPath},
		{http.MethodGet, NativeWAPLinkAddPath},
		{http.MethodPost, NativeWAPLinkAddPath},
		{http.MethodGet, NativeWAPLinkReturnPath},
		{http.MethodGet, NativeWAPLinkGoPath},
		{http.MethodGet, NativeWAPLinkVotePath},
		{http.MethodGet, NativeArticleGoodActionPath},
		{http.MethodPost, NativeArticleGoodActionPath},
	} {
		scratch.Handle(route.method, route.path, noop)
	}
	return nil
}

func (r *NativeWAPLinkFrontend) RegisterNativeRoutes(engine *gin.Engine) error {
	if r == nil || engine == nil || r.engine != nil {
		return errors.New("native WAP link frontend is invalid or already registered")
	}
	if err := nativeWAPLinkRoutes(engine); err != nil {
		return err
	}
	serve := func(path string, handler func(*gin.Context) error) gin.HandlerFunc {
		return func(c *gin.Context) {
			if err := handler(c); err != nil {
				recordLegacyRequestError(c, path, "serve", err)
				if !c.Writer.Written() {
					c.AbortWithStatus(http.StatusServiceUnavailable)
				}
			}
		}
	}
	flow := r.runtime
	layoutPaths := RegisterNativeArticleGood(engine, flow)
	listLatest := func(c *gin.Context) error {
		return flow.ServeWAPLinkListLatest(c, WAPLinkListLatestHTTPOptions{LayoutPaths: layoutPaths})
	}
	engine.GET(NativeWAPLinkIndexPath, serve(NativeWAPLinkIndexPath, flow.ServeWAPLinkIndex))
	engine.GET(NativeWAPLinkColumnPath, serve(NativeWAPLinkColumnPath, func(c *gin.Context) error {
		return flow.ServeWAPLinkColumnEntry(c, WAPLinkListLatestHTTPOptions{LayoutPaths: layoutPaths})
	}))
	engine.GET(NativeWAPLinkSearchPath, serve(NativeWAPLinkSearchPath, flow.ServeWAPLinkSearch))
	engine.GET(NativeWAPLinkListPath, serve(NativeWAPLinkListPath, listLatest))
	engine.POST(NativeWAPLinkListPath, serve(NativeWAPLinkListPath, listLatest))
	engine.GET(NativeWAPLinkViewPath, serve(NativeWAPLinkViewPath, r.view.ServeWAPLinkViewLatest))
	engine.POST(NativeWAPLinkViewPath, serve(NativeWAPLinkViewPath, r.view.ServeWAPLinkViewLatest))
	engine.GET(NativeWAPLinkAddPath, serve(NativeWAPLinkAddPath, r.addLatest.ServeWAPLinkAddLatest))
	engine.POST(NativeWAPLinkAddPath, serve(NativeWAPLinkAddPath, r.addLatest.ServeWAPLinkAddLatest))
	engine.GET(NativeWAPLinkReturnPath, serve(NativeWAPLinkReturnPath, r.returnLatest.Serve))
	engine.GET(NativeWAPLinkGoPath, serve(NativeWAPLinkGoPath, flow.ServeWAPLinkG))
	engine.GET(NativeWAPLinkVotePath, serve(NativeWAPLinkVotePath, r.view.ServeWAPLinkVoteLatest))
	if r.runtime.WAPLinkChromeOwner != nil {
		r.runtime.WAPLinkChromeOwner.engine = engine
	}
	r.engine = engine
	return nil
}
