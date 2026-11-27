package httpapp

import (
	"context"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

// Latest view is a separately selected request surface. This adapter does not
// register or replace any router path; deployment must opt into it explicitly.
type WAPLinkViewLatestRuntime struct {
	*LegacySiteRuntime
	configured bool
}

func wapLinkViewLatestNativePath(value string) bool {
	parsed, err := url.ParseRequestURI(value)
	return err == nil && parsed.Scheme == "" && parsed.Host == "" && parsed.RawQuery == "" && parsed.Fragment == "" &&
		parsed.Path == value && strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") &&
		path.Clean(value) == value && !strings.Contains(strings.ToLower(value), ".aspx") &&
		!strings.ContainsAny(value, "\\\r\n\t ") && (value == "/" || strings.HasSuffix(value, ".html"))
}

func NewWAPLinkViewLatestRuntime(site *LegacySiteRuntime) (*WAPLinkViewLatestRuntime, error) {
	if site == nil || site.WAPSettings == nil || site.WAPBLL == nil || site.WAPBLL.Resolve == nil ||
		site.WAPCache == nil || site.WAPApplication == nil || site.Culture == nil || site.Sessions == nil || site.WAPStatics == nil || site.Now == nil {
		return nil, auth.ErrWAPLinkPending
	}
	paths := site.WAPLinkPaths
	if !wapLinkViewLatestNativePath(paths.View) || !wapLinkViewLatestNativePath(paths.Go) ||
		!wapLinkViewLatestNativePath(paths.List) || !wapLinkViewLatestNativePath(paths.Home) || !wapLinkViewLatestNativePath(paths.Vote) {
		return nil, auth.ErrWAPLinkPending
	}
	snapshot := *site
	return &WAPLinkViewLatestRuntime{LegacySiteRuntime: &snapshot, configured: true}, nil
}

func (f *WAPLinkViewLatestRuntime) ServeWAPLinkViewLatest(c *gin.Context) error {
	if f == nil || !f.configured || f.LegacySiteRuntime == nil || f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	s := auth.NewWAPLinkViewState(instance)
	s.LinkPaths = f.WAPLinkPaths
	return f.dispatchReferenceLayoutTransfer(h, f.loadLinkViewLatestHTTP(h, s))
}

func (f *WAPLinkViewLatestRuntime) ServeWAPLinkVoteLatest(c *gin.Context) error {
	if f == nil || !f.configured || f.LegacySiteRuntime == nil || f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	return f.WAPHomepageRuntime.serveWAPLinkVote(c, f.loadLinkViewLatestHTTP)
}

// This preserves the original Session lock, charge/permission lifecycle,
// transfer handling and F chrome, selecting only the latest auth/model/render
// path. The legacy endpoint remains independent and untouched.
func (f LegacyFlow) loadLinkViewLatestHTTP(h *WAPHomepageHTTP, s *auth.WAPLinkViewState) error {
	if s == nil || h == nil {
		return legacy.ErrCLRNullString
	}
	r, err := h.incoming()
	if err != nil {
		return err
	}
	cookie, err := h.RequestCookie(legacy.TextFromString(ASPNETSessionCookieName))
	if err != nil {
		return err
	}
	var cookieValue *string
	if cookie != nil {
		if cookie.Value == nil {
			return auth.ErrWAPLinkPending
		}
		value, err := cookie.Value()
		if err != nil {
			return err
		}
		text := value.String()
		cookieValue = &text
	}
	session, emit, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	if !h.linkReturnSessionLocked || h.referenceSession != session {
		defer session.LockRequest()()
	}
	if emit {
		header, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		h.context.Writer.Header().Add("Set-Cookie", header)
	}
	base := f.homepageSteps(r.Context(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	if f.ReferencePostTemplate {
		base = f.bindReferenceUserInfoViewer(r.Context(), &wapReferenceUserInfoFrame{}, base)
	}
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	var layout *wapReferenceLayoutFrame
	if f.ReferencePostTemplate {
		base, layout = f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	}
	p := f.bindLinkViewLatestPage(r.Context(), s, h, base)
	if err := auth.LoadWAPLinkViewLatest(s, base, p); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		top, down := base.Page.Top, base.Page.Down
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
		base.Page.Top, base.Page.Down = top, down
	}
	base = f.bindNativeWAPLinkChrome(base)
	renderSteps := f.bindLinkViewLatestRender(r.Context(), s, h, base)
	ended, err := render.RenderWAPLinkView(s, renderSteps)
	if err != nil {
		return bookViewHTTPError(h, err)
	}
	if ended || h.ended {
		return nil
	}
	return h.Complete()
}

func (f LegacyFlow) bindLinkViewLatestPage(ctx context.Context, s *auth.WAPLinkViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) auth.WAPLinkViewSteps {
	p := f.bindLinkViewPage(ctx, s, h, base)
	p.CharReplace = func(site, content legacy.Text) (legacy.Text, error) {
		if f.WAPCache == nil || f.WAPApplication == nil || f.WAPBLL == nil {
			return nil, auth.ErrWAPLinkPending
		}
		return f.referenceBookListTitle(ctx, site, content)
	}
	p.GetLatestModel = func(owner any, id int64) (*auth.WAPLinkModel, error) {
		b, ok := owner.(*repository.WAPLinkBLL)
		if !ok || b == nil {
			return nil, legacy.ErrCLRNullString
		}
		return b.GetLatestModel(ctx, id)
	}
	return p
}

func (f LegacyFlow) bindLinkViewLatestRender(ctx context.Context, s *auth.WAPLinkViewState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPLinkViewRenderSteps {
	p := f.bindLinkViewRender(ctx, s, h, base)
	p.LatestHTML = true
	p.LatestConfig = func(classID legacy.Text) (render.WAPLinkViewLatestConfig, error) {
		if s == nil || s.Class == nil || classID == nil || !slices.Equal(classID, s.ClassID) {
			return render.WAPLinkViewLatestConfig{}, auth.ErrWAPLinkPending
		}
		// Page_Load captured slot 11 and normalized only an empty string to 0.
		// Neither query/form input nor a renderer default supplies this value.
		return render.WAPLinkViewLatestConfig{Buju2: slices.Clone(s.LatestBuju2)}, nil
	}
	return p
}
