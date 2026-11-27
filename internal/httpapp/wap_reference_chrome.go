package httpapp

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Only the reference template owns these added WapTool fields. Retained
// account pages never initialize or mutate them.
type wapReferenceChromeStaticOwner struct {
	albumUpload    *auth.WAPAlbumUploadReferenceCache
	once           sync.Once
	err            error
	admin, rewrite atomic.Pointer[legacy.Text]
}

func (o *wapReferenceChromeStaticOwner) ensure(f LegacyFlow) error {
	if o == nil {
		return auth.ErrWAPReferenceChromePending
	}
	if o.albumUpload != nil {
		return o.albumUpload.Common().Ensure()
	}
	o.once.Do(func() {
		if o.err = f.WAPCache.Ensure(); o.err != nil {
			return
		}
		if f.WAPSettings == nil {
			o.err = auth.ErrWAPReferenceChromePending
			return
		}
		for _, field := range []struct {
			name string
			slot *atomic.Pointer[legacy.Text]
		}{
			{"ISAPI_Rewrite3_Open", &o.rewrite}, {"KL_Admin_Path", &o.admin},
		} {
			value, err := f.WAPSettings.GetAppString(legacy.TextFromString(field.name))
			if err != nil {
				o.err = err
				return
			}
			value = slices.Clone(value)
			field.slot.Store(&value)
		}
	})
	return o.err
}

func (o *wapReferenceChromeStaticOwner) adminText() (legacy.Text, error) {
	if o.albumUpload != nil {
		return o.albumUpload.Text("KL_Admin_Path")
	}
	return slices.Clone(*o.admin.Load()), nil
}

func (o *wapReferenceChromeStaticOwner) setAdminText(value legacy.Text) error {
	if o.albumUpload != nil {
		return o.albumUpload.SetText("KL_Admin_Path", value)
	}
	value = slices.Clone(value)
	o.admin.Store(&value)
	return nil
}

func (o *wapReferenceChromeStaticOwner) rewriteText() (legacy.Text, error) {
	if o.albumUpload != nil {
		return o.albumUpload.Text("ISAPI_Rewrite3_Open")
	}
	return slices.Clone(*o.rewrite.Load()), nil
}

func (f LegacyFlow) referenceNavigation(ctx context.Context, w *auth.WAPWMLContext) (legacy.Text, error) {
	o := f.WAPReferenceChrome
	if err := o.ensure(f); err != nil {
		return nil, err
	}
	p := auth.WAPReferenceNavigationSteps{
		WAPNavigationSteps: f.WAPBLL.BindNavigation(ctx, f.WAPCache.InstanceName, auth.WAPNavigationSteps{}),
		AdminPath:          o.adminText,
		SetAdminPath:       o.setAdminText,
		Rewrite:            o.rewriteText,
		GetLang:            auth.GetWAPLang,
		NativePageURL:      f.WAPReferenceNativePageURL,
	}
	v, err := auth.GetWAPReferenceNavigation(w, p)
	if err != nil {
		return nil, fmt.Errorf("reference GetNavigation: %w", err)
	}
	return v, nil
}

// A default template is valid only after consulting the real shared PM cache.
// Nonempty custom layouts need GetTopDownCenter/include/transfer support; never
// silently represent them as an empty pageMode or use the user's sex/age.
func (f LegacyFlow) referenceDefaultPageMode(ctx context.Context, site legacy.Text) error {
	key := append(legacy.TextFromString("PM"), site...)
	value, _, err := f.WAPApplication.Get(key)
	if err != nil {
		return err
	}
	var models []*auth.WAPReferencePageModel
	if value == nil {
		instance, err := f.WAPCache.InstanceName()
		if err != nil {
			return err
		}
		owner, err := f.WAPBLL.NewReferencePageModelBLL(instance)
		if err != nil {
			return err
		}
		number, err := legacy.ParseCLRInt64ZhCN(site)
		if err != nil {
			return err
		}
		models, err = owner.GetLayoutListVo(ctx, number)
		if err != nil {
			return err
		}
		var saved any
		if models != nil {
			saved = models
		}
		if err := f.WAPApplication.Set(key, saved); err != nil {
			return err
		}
	} else {
		value, _, err = f.WAPApplication.Get(key)
		if err != nil {
			return err
		}
		if value == nil {
			return nil
		}
		var ok bool
		models, ok = value.([]*auth.WAPReferencePageModel)
		if !ok {
			return fmt.Errorf("%w: PM list cast", auth.ErrWAPReferenceChromePending)
		}
	}
	if len(models) != 0 {
		return fmt.Errorf("%w: nonempty PageModel GetTopDownCenter", auth.ErrWAPReferenceChromePending)
	}
	return nil
}

// A by-value page-step override is used only at the two reference render
// boundaries. Session, Page_Load, business preparation and old chrome are not
// replayed or replaced. All converters retain the live WML/model references.
func (f LegacyFlow) bindReferenceBookChrome(ctx context.Context, s *auth.WAPLoadBodyState, base auth.WAPHomepageSteps, frames ...*wapReferenceLayoutFrame) auth.WAPHomepageSteps {
	return f.bindReferencePageChrome(ctx, s, base, false, frames...)
}

// Index bodies are database layouts, whereas forum bodies remain post text.
// Both profiles keep the same lazy page-mode checks and original model pointers.
func (f LegacyFlow) bindReferencePageChrome(ctx context.Context, s *auth.WAPLoadBodyState, base auth.WAPHomepageSteps, layoutBody bool, frames ...*wapReferenceLayoutFrame) auth.WAPHomepageSteps {
	var frame *wapReferenceLayoutFrame
	if len(frames) != 0 {
		frame = frames[0]
	}
	r := f.wapRendering(ctx).WithReferenceLoginHint()
	r.Extend.Nav = func(w *auth.WAPWMLContext) (legacy.Text, error) { return f.referenceNavigation(ctx, w) }
	layout := r.ForReferenceBBSTitles(f.referenceBookRewrite)
	convert := r.Convert
	if layoutBody {
		convert = layout.Convert
	}
	var checked bool
	prepare := func(w *auth.WAPWMLContext) error {
		if s == nil || s.SIDReadState == nil || w == nil || s.WML != w {
			return auth.ErrWAPReferenceChromePending
		}
		if err := f.WAPReferenceChrome.ensure(f); err != nil {
			return err
		}
		if frame != nil {
			if !frame.prepared || !frame.completed || frame.Mode == nil || frame.Mode.WML != w {
				return auth.ErrWAPReferencePageModePending
			}
		} else if !checked {
			if err := f.referenceDefaultPageMode(ctx, s.SiteID); err != nil {
				return err
			}
			checked = true
		}
		return nil
	}
	u := auth.WAPUserModelAccessors()
	c := auth.WAPReferenceChromeSteps{
		ToWML: layout.Convert, IndexOf: r.Culture.IndexOf, StartsWith: r.Culture.StartsWith,
		ClassName: r.Chrome.ClassName, NewRandom: r.Chrome.NewRandom,
		KillNone:    func() (legacy.Text, error) { return f.WAPCache.Text("killNone") },
		SiteDefault: func(v legacy.Text, n int32) (legacy.Text, error) { return legacy.WAPSiteDefault(v, n), nil },
		SiteText: func(v any, name string) (legacy.Text, error) {
			// getSiteInfo never assigns these two reference-model properties.
			if name == "keywords" || name == "descriptions" {
				return nil, nil
			}
			return u.UserText(v, name)
		},
		SiteNumber: func(v any, name string) (int64, error) {
			if frame != nil {
				return frame.flag(v, name)
			}
			if name == "sex" || name == "age" {
				return 0, nil
			}
			return 0, auth.ErrWAPReferenceChromePending
		},
		Day: func() (legacy.Text, error) {
			if f.Now == nil {
				return nil, auth.ErrWAPReferenceChromePending
			}
			return legacy.TextFromString(f.Now().In(legacy.Shanghai()).Format("20060102")), nil
		},
		IsPending: wapHomepageMessagePending,
	}
	base.Page.Top = func(title legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		if err := prepare(w); err != nil {
			return nil, err
		}
		b, err := auth.ShowWAPReferenceTop(title, w, c)
		if err != nil {
			return nil, err
		}
		return b.Text, nil
	}
	base.Page.Down = func(w *auth.WAPWMLContext) (legacy.Text, error) {
		if err := prepare(w); err != nil {
			return nil, err
		}
		b, err := auth.ShowWAPReferenceDown(w, c)
		if err != nil {
			return nil, err
		}
		return b.Text, nil
	}
	base.Page.Convert = func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		if err := prepare(w); err != nil {
			return nil, err
		}
		return convert(v, w)
	}
	base.Page.Top = wrapRestoredDefaultShellTop(f.UnifiedPageStyleEnabled(), base.Page.Top)
	return base
}
