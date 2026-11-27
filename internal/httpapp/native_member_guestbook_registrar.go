package httpapp

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativeMemberGuestbookRendered struct {
	Status      int
	ContentType string
	Body        []byte
}

// Main supplies a narrow adapter to the real separately reviewed frontend.
// Neither an old hardened guestbook nor a ready DTO is an implementation.
type NativeMemberGuestbookRenderer interface {
	RenderNativeMemberGuestbook(context.Context, NativeMemberGuestbookView) (NativeMemberGuestbookRendered, error)
}
type NativeMemberGuestbookRegistrar struct {
	Service  NativeMemberGuestbookService
	Renderer NativeMemberGuestbookRenderer
	Report   func(error)
	bound    bool
}

var _ NativeRouteRegistrar = (*NativeMemberGuestbookRegistrar)(nil)
var _ NativeMemberUserInfoGuestbookProvider = (*NativeMemberGuestbookRegistrar)(nil)

func NewNativeMemberGuestbookRegistrar(service NativeMemberGuestbookService, renderer NativeMemberGuestbookRenderer) (*NativeMemberGuestbookRegistrar, error) {
	if nativeMemberLoginMissing(renderer) || nativeMemberLoginMissing(service.Store) || service.Visits == nil || service.Base.Sessions == nil || service.Base.Now == nil || service.ZoneLimit == nil || service.IPTime == nil {
		return nil, errors.New("actual native guestbook service and frontend adapter are required")
	}
	return &NativeMemberGuestbookRegistrar{Service: service, Renderer: renderer}, nil
}
func (g *NativeMemberGuestbookRegistrar) RegisterNativeRoutes(engine *gin.Engine) error {
	if g == nil || engine == nil || nativeMemberLoginMissing(g.Renderer) || g.bound {
		return errors.New("native guestbook registrar is unavailable or already bound")
	}
	for _, route := range engine.Routes() {
		if route.Path == NativeMemberGuestbookPath && (route.Method == http.MethodGet || route.Method == http.MethodPost) {
			return errors.New("native guestbook route is already registered")
		}
	}
	engine.GET(NativeMemberGuestbookPath, g.serve)
	engine.POST(NativeMemberGuestbookPath, g.serve)
	g.bound = true
	return nil
}
func (g *NativeMemberGuestbookRegistrar) NativeMemberUserInfoGuestbookForm(ctx context.Context, in NativeMemberUserInfoPresentationInput) (*frontend.MemberUserInfoGuestbookForm, error) {
	if g == nil || !g.bound {
		return nil, nil
	}
	if ctx == nil || in.Site == nil || in.Target == nil || in.Session == nil {
		return nil, errors.New("native guestbook form requires the reached UserInfo frame")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	target := strconv.FormatInt(in.Target.UserID, 10)
	if in.TargetText != nil {
		target = in.TargetText.String()
	}
	site, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(in.Page.SiteID))
	if err != nil || site != in.Site.SiteID || in.Target.SiteID != site {
		return nil, errors.New("native guestbook form site does not match its frame")
	}
	return nativeMemberGuestbookForm(in.Page, target), nil
}
func (g *NativeMemberGuestbookRegistrar) serve(c *gin.Context) {
	unavailable := func(err error) {
		if g.Report != nil {
			g.Report(err)
		}
		c.Header("Cache-Control", "no-store")
		c.Data(http.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("native guestbook unavailable"))
	}
	result, err := g.Service.LoadNativeMemberGuestbook(c.Request.Context(), c.Request)
	if err != nil {
		var progress *NativeMemberGuestbookOperationError
		if errors.As(err, &progress) {
			for _, cookie := range progress.Progress.SetCookies {
				c.Writer.Header().Add("Set-Cookie", cookie)
			}
		}
		unavailable(err)
		return
	}
	for _, cookie := range result.SetCookies {
		c.Writer.Header().Add("Set-Cookie", cookie)
	}
	c.Header("Cache-Control", "no-store")
	// Keep late caught exceptions private while retaining every completed
	// prefix. Rendering is one attempt, never replay of a failed mutation.
	if g.Report != nil {
		for _, diagnostic := range result.Diagnostics {
			g.Report(&NativeMemberGuestbookOperationError{Stage: diagnostic.Stage, Progress: result, Cause: diagnostic.Cause})
		}
	}
	if result.RedirectURL != "" {
		c.Redirect(result.Status, result.RedirectURL)
		return
	}
	rendered, err := g.Renderer.RenderNativeMemberGuestbook(c.Request.Context(), result.View)
	if err != nil {
		unavailable(&NativeMemberGuestbookOperationError{Stage: "native guestbook presentation", Progress: result, Cause: err})
		return
	}
	if rendered.Status != result.Status && rendered.Status != http.StatusServiceUnavailable || rendered.ContentType != "text/html; charset=utf-8" && rendered.ContentType != "application/vnd.wap.wml; charset=utf-8" || len(rendered.Body) == 0 || strings.ContainsAny(rendered.ContentType, "\r\n") {
		unavailable(&NativeMemberGuestbookOperationError{Stage: "native guestbook presentation admission", Progress: result, Cause: errors.New("native guestbook frontend response is not admitted")})
		return
	}
	c.Data(rendered.Status, rendered.ContentType, rendered.Body)
}
