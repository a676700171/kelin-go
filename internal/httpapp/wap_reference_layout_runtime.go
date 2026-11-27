package httpapp

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type wapReferenceIncludeEntry struct {
	value   legacy.Text
	expires time.Time
}

// HttpRuntime's absolute-expiration include cache is separate from the old
// WapTool dictionaries and Application's shared PM list.
type wapReferenceLayoutRuntime struct {
	mu       sync.Mutex
	includes map[string]wapReferenceIncludeEntry
	rep      atomic.Int32
	cssOnce  sync.Once
	cssName  legacy.Text
	cssError error
}

func referenceLayoutKey(v legacy.Text) (string, error) {
	if v == nil {
		return "", legacy.ErrCLRNullString
	}
	b := make([]byte, len(v)*2)
	for i, u := range v {
		b[i*2], b[i*2+1] = byte(u), byte(u>>8)
	}
	return string(b), nil
}

func (r *wapReferenceLayoutRuntime) get(key legacy.Text, now time.Time) (any, error) {
	if r == nil {
		return nil, auth.ErrWAPReferencePageModePending
	}
	k, err := referenceLayoutKey(key)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	e, found := r.includes[k]
	if !found {
		return nil, nil
	}
	if !now.Before(e.expires) {
		delete(r.includes, k)
		return nil, nil
	}
	return slices.Clone(e.value), nil
}

func (r *wapReferenceLayoutRuntime) insert(key, value legacy.Text, expires time.Time) error {
	if r == nil {
		return auth.ErrWAPReferencePageModePending
	}
	k, err := referenceLayoutKey(key)
	if err != nil {
		return err
	}
	if value == nil {
		return legacy.ErrCLRNullString
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.includes == nil {
		r.includes = make(map[string]wapReferenceIncludeEntry)
	}
	r.includes[k] = wapReferenceIncludeEntry{slices.Clone(value), expires}
	return nil
}

func (f LegacyFlow) referenceLayoutNow() (time.Time, error) {
	if f.Now == nil {
		return time.Time{}, auth.ErrWAPReferencePageModePending
	}
	return f.Now().In(legacy.Shanghai()), nil
}

func (f LegacyFlow) referenceLayoutCSSName() (legacy.Text, error) {
	r := f.WAPReferenceLayout
	if r == nil {
		return nil, auth.ErrWAPReferencePageModePending
	}
	r.cssOnce.Do(func() {
		if f.WAPSettings == nil {
			r.cssError = auth.ErrWAPReferencePageModePending
			return
		}
		r.cssName, r.cssError = f.WAPSettings.GetAppString(legacy.TextFromString("KL_CSS_DIV_SYSAD_Name"))
		r.cssName = slices.Clone(r.cssName)
	})
	return slices.Clone(r.cssName), r.cssError
}

func (f LegacyFlow) referenceLayoutModels(ctx context.Context, site legacy.Text) ([]*auth.WAPReferencePageModel, error) {
	return auth.LoadWAPReferencePageModels(site, auth.WAPReferencePageModelCacheSteps{
		ApplicationGet: func(key legacy.Text) (any, error) { v, _, err := f.WAPApplication.Get(key); return v, err },
		ApplicationSet: f.WAPApplication.Set,
		Instance:       f.WAPCache.InstanceName,
		NewBLL:         func(instance legacy.Text) (any, error) { return f.WAPBLL.NewReferencePageModelBLL(instance) },
		GetList: func(owner any, where legacy.Text) ([]*auth.WAPReferencePageModel, error) {
			b, ok := owner.(*repository.WAPReferencePageModelBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPReferencePageModePending
			}
			return b.GetLayoutListFromSource(ctx, where)
		},
	})
}

func (f LegacyFlow) referenceLayoutInclude(ctx context.Context, source, ver, site legacy.Text, typ int64, w *auth.WAPWMLContext) (legacy.Text, error) {
	p := auth.WAPReferenceIncludeSteps{
		IndexOf:   auth.NewWAPCultureSteps(f.Culture).IndexOf,
		ClassText: referenceLayoutClassText,
		ClassNumber: func(v any, name string) (int64, error) {
			c, err := referenceLayoutClass(v)
			if err != nil {
				return 0, err
			}
			if name != "hits" {
				return 0, auth.ErrWAPReferenceIncludePending
			}
			return c.Hits, nil
		},
		ClassDate: func(v any, name string) (time.Time, error) {
			c, err := referenceLayoutClass(v)
			if err != nil {
				return time.Time{}, err
			}
			if name != "creatdate" {
				return time.Time{}, auth.ErrWAPReferenceIncludePending
			}
			return c.Created, nil
		},
		SiteText:  auth.WAPUserModelAccessors().UserText,
		IsPending: wapHomepageMessagePending,
		Lookup: func(file, ver, site legacy.Text, typ int64) (legacy.Text, error) {
			return auth.LookupWAPReferenceInclude(file, ver, site, typ, auth.WAPReferenceIncludeLookupSteps{
				CacheGet: func(key legacy.Text) (any, error) {
					now, err := f.referenceLayoutNow()
					if err != nil {
						return nil, err
					}
					return f.WAPReferenceLayout.get(key, now)
				},
				CacheInsert: f.WAPReferenceLayout.insert,
				Models: func(site legacy.Text) ([]*auth.WAPReferencePageModel, error) {
					return f.referenceLayoutModels(ctx, site)
				},
				Now: f.referenceLayoutNow,
			})
		},
		GenerateCode: func(count int) (legacy.Text, error) {
			if f.WAPReferenceLayout == nil || int64(count) != int64(int32(count)) {
				return nil, auth.ErrWAPReferenceIncludePending
			}
			return auth.GenerateWAPReferenceIncludeCode(int32(count), auth.WAPReferenceCodeSteps{
				Ticks: func() (int64, error) {
					now, err := f.referenceLayoutNow()
					if err != nil {
						return 0, err
					}
					v, err := legacy.CLRBusinessDateTime(now, 2)
					return v.Ticks, err
				},
				Rep:    func() (int32, error) { return f.WAPReferenceLayout.rep.Load(), nil },
				SetRep: func(v int32) error { f.WAPReferenceLayout.rep.Store(v); return nil },
			})
		},
	}
	return auth.GetWAPReferenceInclude(source, ver, site, typ, w, p)
}

func referenceLayoutClass(v any) (*auth.WAPClassModel, error) {
	c, ok := v.(*auth.WAPClassModel)
	if v == nil || ok && c == nil {
		return nil, legacy.ErrCLRNullString
	}
	if !ok {
		return nil, auth.ErrWAPReferenceIncludePending
	}
	return c, nil
}

func referenceLayoutClassText(v any, name string) (legacy.Text, error) {
	c, err := referenceLayoutClass(v)
	if err != nil {
		return nil, err
	}
	switch name {
	case "classname":
		return c.Name, nil
	case "introduce":
		return c.Introduce, nil
	case "sitedowntip":
		return c.DownTip, nil
	case "siterowremark":
		return c.RowRemark, nil
	case "siteimg":
		return c.SiteImg, nil
	case "adminusername":
		return c.Admin, nil
	}
	return nil, fmt.Errorf("%w: class.%s", auth.ErrWAPReferenceIncludePending, name)
}
