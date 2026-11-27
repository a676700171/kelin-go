package httpapp

import (
	"context"
	"fmt"
	"sync"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

type wapAdminClassListStaticOwner struct {
	once   sync.Once
	values auth.WAPAdminWAPClassListStaticValues
	err    error
}

func (o *wapAdminClassListStaticOwner) get(f LegacyFlow) (*auth.WAPAdminWAPClassListStaticValues, error) {
	if o == nil {
		return nil, auth.ErrWAPAdminWAPClassListPending
	}
	o.once.Do(func() {
		if f.WAPSettings == nil {
			o.err = auth.ErrWAPAdminWAPClassListPending
			return
		}
		o.err = auth.InitWAPAdminWAPClassListStatics(&o.values, f.WAPSettings.GetAppString)
	})
	return &o.values, o.err
}

func (f WAPHomepageRuntime) ServeWAPLoginWap(c *gin.Context) error {
	s, err := auth.NewWAPLoginWapState()
	if err != nil {
		return err
	}
	return f.loadLoginWapHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPAdminWAPList(c *gin.Context) error {
	s, err := auth.NewWAPAdminWAPListState()
	if err != nil {
		return err
	}
	return f.loadAdminWAPListHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, nil)
}

func (f WAPHomepageRuntime) ServeWAPAdminWAPClassList(c *gin.Context) error {
	statics, err := f.WAPAdminClassList.get(f.LegacyFlow)
	if err != nil {
		return err
	}
	s, err := auth.NewWAPAdminWAPClassListState()
	if err != nil {
		return err
	}
	return f.loadAdminWAPClassListHTTPWithHooks(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), s, statics, nil)
}

type wapLoginWapHTTPHooks struct {
	Load   func(*auth.WAPLoginWapState, auth.WAPHomepageSteps, auth.WAPLoginWapPageSteps) error
	Render func(*auth.WAPLoginWapState, render.WAPLoginWapRenderSteps) (bool, error)
}

type wapAdminWAPListHTTPHooks struct {
	Load   func(*auth.WAPAdminWAPListState, auth.WAPHomepageSteps) error
	Render func(*auth.WAPAdminWAPListState, render.WAPAdminWAPListRenderSteps) (bool, error)
}

type wapAdminWAPClassListHTTPHooks struct {
	Load   func(*auth.WAPAdminWAPClassListState, auth.WAPHomepageSteps, auth.WAPAdminWAPClassListPageSteps) error
	Render func(*auth.WAPAdminWAPClassListState, render.WAPAdminWAPClassListRenderSteps) (bool, error)
}

func (f LegacyFlow) loadLoginWapHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPLoginWapState, hooks *wapLoginWapHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPLoginWap
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindLoginWapPage(h, auth.WAPLoginWapPageSteps{}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPLoginWap
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		_, err := write(s, f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}))
		return err
	})
}

func (f LegacyFlow) loadAdminWAPListHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPAdminWAPListState, hooks *wapAdminWAPListHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPAdminWAPList
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base)
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPAdminWAPList
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		p := render.WAPAdminWAPListRenderSteps{
			WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{}),
			UserText:                  base.Body.User.UserText, IsClassAdmin: f.personalClassAdmin(ctx),
			URLEncode: func(value legacy.Text) (legacy.Text, error) {
				return legacy.TextFromString(legacy.URLEncode(value)), nil
			},
		}
		_, err := write(s, p)
		return err
	})
}

func (f LegacyFlow) loadAdminWAPClassListHTTPWithHooks(h *WAPHomepageHTTP, s *auth.WAPAdminWAPClassListState, statics *auth.WAPAdminWAPClassListStaticValues, hooks *wapAdminWAPClassListHTTPHooks) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return f.loadBookEndDownHTTP(h, s.WAPLoadBodyState, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		load := auth.LoadWAPAdminWAPClassList
		if hooks != nil && hooks.Load != nil {
			load = hooks.Load
		}
		return load(s, base, f.bindAdminWAPClassListPage(ctx, h, auth.WAPAdminWAPClassListPageSteps{Static: statics}))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		write := render.RenderWAPAdminWAPClassList
		if hooks != nil && hooks.Render != nil {
			write = hooks.Render
		}
		p := render.WAPAdminWAPClassListRenderSteps{WAPMobileAdminRenderSteps: f.bindMobileAdminRender(ctx, s.WAPLoadBodyState, h, base, render.WAPMobileAdminRenderSteps{})}
		_, err := write(s, p)
		return err
	})
}

func (f LegacyFlow) bindLoginWapPage(h *WAPHomepageHTTP, p auth.WAPLoginWapPageSteps) auth.WAPLoginWapPageSteps {
	collection := func(query bool, name legacy.Text) (legacy.Text, error) {
		values, err := h.Values()
		if err != nil {
			return nil, err
		}
		if query {
			return values.Query.Get(name.String()), nil
		}
		return values.Form.Get(name.String()), nil
	}
	if p.QueryGet == nil {
		p.QueryGet = func(name legacy.Text) (legacy.Text, error) { return collection(true, name) }
	}
	if p.FormGet == nil {
		p.FormGet = func(name legacy.Text) (legacy.Text, error) { return collection(false, name) }
	}
	if p.URLDecode == nil {
		p.URLDecode = decodeWAPMobileBackURL
	}
	if p.URLtoWAP == nil {
		p.URLtoWAP = auth.AdminLayoutURLtoWAP
	}
	return p
}

func decodeWAPMobileBackURL(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, nil
	}
	// String-overload decoding must not silently replace isolated raw UTF-16
	// surrogates by routing them through Go's UTF-8 conversion.
	for i := 0; i < len(value); i++ {
		unit := value[i]
		if unit >= 0xd800 && unit <= 0xdbff && i+1 < len(value) && value[i+1] >= 0xdc00 && value[i+1] <= 0xdfff {
			i++
			continue
		}
		if unit >= 0xd800 && unit <= 0xdfff {
			return nil, fmt.Errorf("%w: raw string URLDecode surrogate domain", auth.ErrWAPLoginWapPending)
		}
	}
	return legacy.URLDecode([]byte(value.String()), "utf-8")
}

func (f LegacyFlow) bindAdminWAPClassListPage(ctx context.Context, h *WAPHomepageHTTP, p auth.WAPAdminWAPClassListPageSteps) auth.WAPAdminWAPClassListPageSteps {
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.NewClassBLL == nil {
		p.NewClassBLL = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewClassBLL(ctx, instance) }
	}
	if p.GetFromPathList == nil {
		p.GetFromPathList = func(owner any, site int64, path legacy.Text) (*auth.WAPClassList, error) {
			bll, ok := owner.(*repository.WAPClassBLL)
			if !ok {
				return nil, repository.ErrWAPClassPathPending
			}
			return bll.GetMobileFromPathList(site, path)
		}
	}
	return p
}

func (f LegacyFlow) bindMobileAdminRender(ctx context.Context, frame *auth.WAPLoadBodyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p render.WAPMobileAdminRenderSteps) render.WAPMobileAdminRenderSteps {
	p.WAPBookLockRenderSteps = f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: frame}, h, base, p.WAPBookLockRenderSteps)
	if p.VS == nil {
		p.VS = func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		}
	}
	return p
}
