package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

// One request's stages share a WML reference and the process-wide WapTool
// cache. Missing dynamic content remains an error at its reached boundary.
type WAPRenderSteps struct {
	Cache               *WAPCacheRuntime
	Chrome              WAPChromeSteps
	Intercept           WAPStartInterceptSteps
	CodeWEB             func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	Mid                 WAPMidSteps
	Title               WAPTitleSteps
	Extend              WAPExtendSteps
	UBB                 WAPUBBSteps
	LayoutRe            func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	Culture             WAPCultureSteps
	Observe             func(string)
	IncludeBBSReplies   bool
	LayoutChrome        bool
	LatestLayoutOnly    bool
	AllHTMLLayoutChrome bool
}

// Database layouts contain HTML/CSS/JS source, not plain post text. Keep the
// original converter as the default for body, login and permission operations.
func (p WAPRenderSteps) ForLayout() WAPRenderSteps {
	p.Extend.PreserveLayoutNewlines = true
	p.LayoutChrome = true
	p.Title.LayoutDate = true
	if p.LayoutRe != nil {
		// The database layout extension is not part of the original post UBB.
		p.UBB.LayoutRe = p.LayoutRe
	}
	// Layout title HTML must not populate the original post-rendering cache.
	// Keep the exact site/tag suffix so original cache invalidation still matches.
	p.Mid.CacheKeyPrefix = legacy.TextFromString("layout:")
	return p
}

func (p WAPRenderSteps) ForUnifiedPageLayout() WAPRenderSteps {
	p = p.ForLayout()
	p.AllHTMLLayoutChrome = true
	return p
}

func (p WAPRenderSteps) observe(name string) {
	if p.Observe != nil {
		p.Observe(name)
	}
}

func (p WAPRenderSteps) Convert(source legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
	if err := p.Cache.Ensure(); err != nil {
		return nil, err
	}
	p.observe("ToWML")
	result, err := ToWAPWML(source, w, WAPToWMLSteps{
		StartIntercept: func(v legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
			return StartWAPIntercept(v, w, p.Intercept)
		},
		GetCodeWEB: func(v legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
			if p.CodeWEB == nil {
				return nil, fmt.Errorf("%w: GetCode_WEB storage", ErrWAPToWMLPending)
			}
			return p.CodeWEB(v, w)
		},
		GetAllMid: func(in WAPMidInput) (legacy.Text, error) {
			mid := p.Mid
			mid.Observe = func() { p.observe("GetAllMid") }
			mid.GetTitle = func(in WAPTitleInput) (legacy.Text, error) {
				p.observe("GetTitle")
				out, err := GetWAPTitle(in, p.Title)
				if errors.Is(err, ErrWAPTitlePending) {
					return nil, fmt.Errorf("%w: GetTitle: %w", ErrWAPMidPending, err)
				}
				return out, err
			}
			return p.Cache.GetAllMid(in, mid)
		},
		Extend: func(v legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
			p.observe("getExtendFun")
			extend := p.Extend
			if nav := extend.Nav; nav != nil {
				extend.Nav = func(w *WAPWMLContext) (legacy.Text, error) {
					p.observe("GetNavigation")
					return nav(w)
				}
			}
			if vs := extend.VS; vs != nil {
				extend.VS = func(w *WAPWMLContext) (legacy.Text, error) {
					p.observe("GetVS")
					return vs(w)
				}
			}
			if hello := extend.Hello; hello != nil {
				extend.Hello = func() (legacy.Text, error) {
					p.observe("GetHello")
					return hello()
				}
			}
			if allCount := extend.AllCount; allCount != nil {
				extend.AllCount = func() (legacy.Text, error) {
					p.observe("GetAllCount")
					return allCount()
				}
			}
			if online := extend.Online; online != nil {
				extend.Online = func(kind, site legacy.Text) (legacy.Text, error) {
					p.observe("GetOnlineCount")
					return online(kind, site)
				}
			}
			if count := extend.Count; count != nil {
				extend.Count = func(kind string, site legacy.Text) (legacy.Text, error) {
					p.observe("GetCount")
					return count(kind, site)
				}
			}
			return ExtendWAP(v, w, extend)
		},
		UBB: func(v legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
			p.observe("UBBCode")
			return UBBWAP(v, w, p.UBB)
		},
		Simplify:          legacy.CLRChineseSimplifyZhCN,
		Traditional:       legacy.CLRChineseTraditionalZhCN,
		IndexOf:           p.Culture.IndexOf,
		IncludeBBSReplies: p.IncludeBBSReplies,
	})
	if err == nil && p.LatestLayoutOnly && p.LayoutChrome {
		result = KeepLatestWAPLayoutLinks(result)
	}
	return result, err
}

func (p WAPRenderSteps) chrome() (WAPChromeSteps, error) {
	if err := p.Cache.Ensure(); err != nil {
		return WAPChromeSteps{}, err
	}
	kill, err := p.Cache.Text("killNone")
	if err != nil {
		return WAPChromeSteps{}, err
	}
	c := p.Chrome
	c.KillNone, c.ToWML = kill, p.Convert
	c.UnwrapLayoutChrome = p.LayoutChrome
	c.UnwrapAllHTMLLayout = p.AllHTMLLayoutChrome
	return c, nil
}

func (p WAPRenderSteps) Top(title legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
	c, err := p.chrome()
	if err != nil {
		return nil, err
	}
	p.observe("showTop")
	b, err := ShowWAPTop(title, w, c)
	if err != nil {
		return nil, err
	}
	return b.Text, nil
}

func (p WAPRenderSteps) Down(w *WAPWMLContext) (legacy.Text, error) {
	if err := p.Cache.Ensure(); err != nil {
		return nil, err
	}
	p.observe("showDown")
	b, err := ShowWAPDown(w, WAPChromeSteps{ToWML: p.Convert, UnwrapLayoutChrome: p.LayoutChrome, UnwrapAllHTMLLayout: p.AllHTMLLayoutChrome})
	if err != nil {
		return nil, err
	}
	return b.Text, nil
}
