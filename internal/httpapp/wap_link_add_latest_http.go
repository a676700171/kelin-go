package httpapp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// All paths and budgets are deployment configuration, never request values.
// FilePaths is the original Windows process CWD used to qualify FileInfo names;
// LinkRoot is the native physical link directory, including on portable hosts.
type WAPLinkAddLatestHTTPOptions struct {
	LinkRoot, BackupRoot string
	Spool                WAPAlbumUploadSpoolOptions
	FilePaths            WAPAlbumUploadFilePathOptions
}

type WAPLinkAddLatestRuntime struct {
	*LegacySiteRuntime
	options    WAPLinkAddLatestHTTPOptions
	configured bool
}

func ValidateWAPLinkAddLatestHTTPOptions(o WAPLinkAddLatestHTTPOptions) error {
	if _, err := newWAPAlbumUploadSpool(o.Spool); err != nil {
		return err
	}
	if err := linkLatestWorkingDirectory(o.FilePaths.WorkingDirectory); err != nil {
		return err
	}
	var physical []string
	for _, name := range []string{o.LinkRoot, o.BackupRoot, o.Spool.Directory} {
		if !filepath.IsAbs(name) || filepath.Clean(name) != name {
			return auth.ErrWAPLinkPending
		}
		info, err := os.Stat(name)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return auth.ErrWAPLinkPending
		}
		resolved, err := filepath.EvalSymlinks(name)
		if err != nil {
			return err
		}
		physical = append(physical, resolved)
	}
	for i := range physical {
		for j := range physical {
			if i == j {
				continue
			}
			relative, err := filepath.Rel(physical[i], physical[j])
			if err == nil && !filepath.IsAbs(relative) && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				return auth.ErrWAPLinkPending
			}
		}
	}
	return nil
}

func NewWAPLinkAddLatestRuntime(site *LegacySiteRuntime, o WAPLinkAddLatestHTTPOptions) (*WAPLinkAddLatestRuntime, error) {
	if site == nil || site.WAPSettings == nil || site.WAPBLL == nil || site.WAPCache == nil || site.Culture == nil || site.Sessions == nil {
		return nil, auth.ErrWAPLinkPending
	}
	if site.WAPBLL.Resolve == nil || site.WAPStatics == nil || site.WAPApplication == nil || site.Now == nil {
		return nil, auth.ErrWAPLinkPending
	}
	if site.WAPLinkPaths.Add == "" || site.WAPLinkPaths.List == "" || site.WAPLinkPaths.Home == "" || site.WAPLinkPaths.Return == "" {
		return nil, auth.ErrWAPLinkPending
	}
	for _, p := range []string{site.WAPLinkPaths.Add, site.WAPLinkPaths.List, site.WAPLinkPaths.Home, site.WAPLinkPaths.Return} {
		if strings.Contains(strings.ToLower(p), ".aspx") {
			return nil, auth.ErrWAPLinkPending
		}
	}
	if err := ValidateWAPLinkAddLatestHTTPOptions(o); err != nil {
		return nil, err
	}
	return &WAPLinkAddLatestRuntime{LegacySiteRuntime: site, options: o, configured: true}, nil
}

// This is an independently selected entry point. No router is registered here.
func (f *WAPLinkAddLatestRuntime) ServeWAPLinkAddLatest(c *gin.Context) error {
	if f == nil || !f.configured || f.LegacySiteRuntime == nil || f.WAPSettings == nil {
		return auth.ErrWAPLinkPending
	}
	x := legacy.TextFromString
	instance, err := f.WAPSettings.GetAppString(x("InstanceName"))
	if err != nil {
		return err
	}
	delay, err := f.WAPSettings.GetAppString(x("KL_CheckIPTime"))
	if err != nil {
		return err
	}
	spool := f.options.Spool
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{AlbumUploadMultipart: true, AlbumUploadSpool: &spool})
	s := auth.NewWAPLinkAddLatestState(instance, delay)
	s.LinkPaths = f.WAPLinkPaths
	return h.withAlbumUploadLifetime(func() error {
		return f.dispatchReferenceLayoutTransfer(h, f.LegacyFlow.loadLinkAddLatestHTTP(h, s, f.options))
	})
}

// Keep the genuine Session request lock, lifecycle, layout transfers and chrome
// from loadLinkAddHTTP. Only derived Page_Load and template selection change.
func (f LegacyFlow) loadLinkAddLatestHTTP(h *WAPHomepageHTTP, s *auth.WAPLinkAddLatestState, o WAPLinkAddLatestHTTPOptions) error {
	if s == nil || s.WAPLinkAddState == nil {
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
	defer session.LockRequest()()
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
	steps := f.linkAddLatestPageSteps(r.Context(), h, s, base, session, o)
	if err := auth.LoadWAPLinkAddLatest(s, base, steps); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	}
	chrome := f.bindBookAdminRender(r.Context(), &auth.WAPBookAdminState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookAdminRenderSteps{})
	err = render.RenderWAPLinkAddLatest(s, render.WAPLinkAddLatestRenderSteps{WAPLinkAddShellSteps: render.WAPLinkAddShellSteps{
		Response: chrome.Response, Lang: chrome.GetLang, Top: chrome.Top, Down: chrome.Down,
		WML: func() (*auth.WAPWMLContext, error) { return s.WML, nil }, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		ClassNumber: func(m *auth.WAPClassModel, key string) (int64, error) {
			if m == nil {
				return 0, legacy.ErrCLRNullString
			}
			if key != "classid" {
				return 0, auth.ErrWAPLinkPending
			}
			return m.ClassID, nil
		},
		ClassText: func(m *auth.WAPClassModel, key string) (legacy.Text, error) {
			if m == nil {
				return nil, legacy.ErrCLRNullString
			}
			if key != "classname" {
				return nil, auth.ErrWAPLinkPending
			}
			return m.Name, nil
		},
	}})
	if err != nil {
		if !h.ended && len(h.buffer) > 0 {
			return errors.Join(err, h.Complete())
		}
		return err
	}
	return h.Complete()
}
