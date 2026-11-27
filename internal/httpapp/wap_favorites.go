package httpapp

import (
	"context"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f LegacyFlow) favoritesInstance() (legacy.Text, error) {
	if f.WAPSettings == nil {
		return nil, auth.ErrWAPFavoritesPending
	}
	return f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
}

func (f WAPHomepageRuntime) ServeWAPMyFavorites(c *gin.Context) error {
	instance, err := f.favoritesInstance()
	if err != nil {
		return err
	}
	return f.loadMyFavoritesHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPMyFavoritesState(instance), nil)
}

func (f WAPHomepageRuntime) ServeWAPFavoritesList(c *gin.Context) error {
	instance, err := f.favoritesInstance()
	if err != nil {
		return err
	}
	return f.loadFavoritesListHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPFavoritesListState(instance), nil)
}

func (f WAPHomepageRuntime) ServeWAPFavoritesAdd(c *gin.Context) error {
	instance, err := f.favoritesInstance()
	if err != nil {
		return err
	}
	return f.loadFavoritesAddHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPFavoritesAddState(instance), nil)
}

func (f WAPHomepageRuntime) ServeWAPFavoritesChange(c *gin.Context) error {
	instance, err := f.favoritesInstance()
	if err != nil {
		return err
	}
	return f.loadFavoritesChangeHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPFavoritesChangeState(instance), nil)
}

func (f WAPHomepageRuntime) ServeWAPFavoritesDelete(c *gin.Context) error {
	instance, err := f.favoritesInstance()
	if err != nil {
		return err
	}
	return f.loadFavoritesDeleteHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPFavoritesDeleteState(instance), false, nil)
}

func (f WAPHomepageRuntime) ServeWAPFavoritesAdmin(c *gin.Context) error {
	instance, err := f.favoritesInstance()
	if err != nil {
		return err
	}
	return f.loadFavoritesAdminHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPFavoritesAdminState(instance), nil)
}

func (f WAPHomepageRuntime) ServeWAPFavoritesAdminMod(c *gin.Context) error {
	instance, err := f.favoritesInstance()
	if err != nil {
		return err
	}
	return f.loadFavoritesAdminModHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPFavoritesAdminModState(instance), nil)
}

func (f WAPHomepageRuntime) ServeWAPFavoritesSubjectDelete(c *gin.Context) error {
	instance, err := f.favoritesInstance()
	if err != nil {
		return err
	}
	return f.loadFavoritesDeleteHTTP(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPFavoritesDeleteState(instance), true, nil)
}

type wapFavoritesHTTPHooks[S, P, R any] struct {
	Load   func(S, auth.WAPHomepageSteps, P) error
	Render func(S, R) (bool, error)
}

// Share only transport ownership. The selected original loader owns its one
// lifecycle, and the selected renderer owns every Write/Clear/End decision.
func loadFavoritesHTTP[S, P, R any](f LegacyFlow, h *WAPHomepageHTTP, s S, frame *auth.WAPLoadBodyState,
	load func(S, auth.WAPHomepageSteps, P) error, bindPage func(context.Context, S, *WAPHomepageHTTP, auth.WAPHomepageSteps, P) P,
	write func(S, R) (bool, error), bindRender func(context.Context, auth.WAPHomepageSteps) R, hooks *wapFavoritesHTTPHooks[S, P, R]) error {
	if hooks != nil {
		if hooks.Load != nil {
			load = hooks.Load
		}
		if hooks.Render != nil {
			write = hooks.Render
		}
	}
	return f.loadBookEndDownHTTP(h, frame, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		var page P
		return load(s, base, bindPage(ctx, s, h, base, page))
	}, func(ctx context.Context, base auth.WAPHomepageSteps) error {
		_, err := write(s, bindRender(ctx, base))
		return err
	})
}

func (f LegacyFlow) favoritesChrome(ctx context.Context, frame *auth.WAPLoadBodyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPBookLockRenderSteps {
	return f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: frame}, h, base, render.WAPBookLockRenderSteps{})
}

func (f LegacyFlow) favoritesGetVS(w *auth.WAPWMLContext) (legacy.Text, error) {
	return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
}

func (f LegacyFlow) loadMyFavoritesHTTP(h *WAPHomepageHTTP, s *auth.WAPMyFavoritesState, hooks *wapFavoritesHTTPHooks[*auth.WAPMyFavoritesState, auth.WAPMyFavoritesPageSteps, render.WAPMyFavoritesRenderSteps]) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	return loadFavoritesHTTP(f, h, s, s.WAPLoadBodyState, auth.LoadWAPMyFavorites, f.bindMyFavoritesPage, render.RenderWAPMyFavorites,
		func(ctx context.Context, base auth.WAPHomepageSteps) render.WAPMyFavoritesRenderSteps {
			return render.WAPMyFavoritesRenderSteps{WAPBookLockRenderSteps: f.favoritesChrome(ctx, s.WAPLoadBodyState, h, base), URLEncode: favoritesURLEncode, GetVS: f.favoritesGetVS}
		}, hooks)
}

func (f LegacyFlow) loadFavoritesListHTTP(h *WAPHomepageHTTP, s *auth.WAPFavoritesListState, hooks *wapFavoritesHTTPHooks[*auth.WAPFavoritesListState, auth.WAPFavoritesListPageSteps, render.WAPFavoritesListRenderSteps]) error {
	if s == nil || s.WAPMyFavoritesState == nil {
		return legacy.ErrCLRNullString
	}
	return loadFavoritesHTTP(f, h, s, s.WAPLoadBodyState, auth.LoadWAPFavoritesList, f.bindFavoritesListPage, render.RenderWAPFavoritesList,
		func(ctx context.Context, base auth.WAPHomepageSteps) render.WAPFavoritesListRenderSteps {
			return render.WAPFavoritesListRenderSteps{WAPBookLockRenderSteps: f.favoritesChrome(ctx, s.WAPLoadBodyState, h, base), URLEncode: favoritesURLEncode, GetVS: f.favoritesGetVS,
				IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf, DateTimeText: legacy.FormatCLRVisitGeneralDateZhCN}
		}, hooks)
}

func (f LegacyFlow) loadFavoritesAddHTTP(h *WAPHomepageHTTP, s *auth.WAPFavoritesAddState, hooks *wapFavoritesHTTPHooks[*auth.WAPFavoritesAddState, auth.WAPFavoritesAddPageSteps, render.WAPFavoritesAddRenderSteps]) error {
	if s == nil || s.WAPMyFavoritesState == nil {
		return legacy.ErrCLRNullString
	}
	return loadFavoritesHTTP(f, h, s, s.WAPLoadBodyState, auth.LoadWAPFavoritesAdd, f.bindFavoritesAddPage, render.RenderWAPFavoritesAdd,
		func(ctx context.Context, base auth.WAPHomepageSteps) render.WAPFavoritesAddRenderSteps {
			return render.WAPFavoritesAddRenderSteps{WAPBookLockRenderSteps: f.favoritesChrome(ctx, s.WAPLoadBodyState, h, base), GetVS: f.favoritesGetVS}
		}, hooks)
}

func (f LegacyFlow) loadFavoritesChangeHTTP(h *WAPHomepageHTTP, s *auth.WAPFavoritesChangeState, hooks *wapFavoritesHTTPHooks[*auth.WAPFavoritesChangeState, auth.WAPFavoritesChangePageSteps, render.WAPFavoritesChangeRenderSteps]) error {
	if s == nil || s.WAPMyFavoritesState == nil {
		return legacy.ErrCLRNullString
	}
	return loadFavoritesHTTP(f, h, s, s.WAPLoadBodyState, auth.LoadWAPFavoritesChange, f.bindFavoritesChangePage, render.RenderWAPFavoritesChange,
		func(ctx context.Context, base auth.WAPHomepageSteps) render.WAPFavoritesChangeRenderSteps {
			return render.WAPFavoritesChangeRenderSteps{WAPBookLockRenderSteps: f.favoritesChrome(ctx, s.WAPLoadBodyState, h, base), GetVS: f.favoritesGetVS}
		}, hooks)
}

func (f LegacyFlow) loadFavoritesDeleteHTTP(h *WAPHomepageHTTP, s *auth.WAPFavoritesDeleteState, subject bool, hooks *wapFavoritesHTTPHooks[*auth.WAPFavoritesDeleteState, auth.WAPFavoritesDeletePageSteps, render.WAPFavoritesDeleteRenderSteps]) error {
	if s == nil || s.WAPMyFavoritesState == nil {
		return legacy.ErrCLRNullString
	}
	load, write := auth.LoadWAPFavoritesDelete, render.RenderWAPFavoritesDelete
	if subject {
		load, write = auth.LoadWAPFavoritesSubjectDelete, render.RenderWAPFavoritesSubjectDelete
	}
	return loadFavoritesHTTP(f, h, s, s.WAPLoadBodyState, load, f.bindFavoritesDeletePage, write,
		func(ctx context.Context, base auth.WAPHomepageSteps) render.WAPFavoritesDeleteRenderSteps {
			return render.WAPFavoritesDeleteRenderSteps{WAPBookLockRenderSteps: f.favoritesChrome(ctx, s.WAPLoadBodyState, h, base), URLEncode: favoritesURLEncode}
		}, hooks)
}

func (f LegacyFlow) loadFavoritesAdminHTTP(h *WAPHomepageHTTP, s *auth.WAPFavoritesAdminState, hooks *wapFavoritesHTTPHooks[*auth.WAPFavoritesAdminState, auth.WAPFavoritesAdminPageSteps, render.WAPFavoritesAdminRenderSteps]) error {
	if s == nil || s.WAPMyFavoritesState == nil {
		return legacy.ErrCLRNullString
	}
	return loadFavoritesHTTP(f, h, s, s.WAPLoadBodyState, auth.LoadWAPFavoritesAdmin, f.bindFavoritesAdminPage, render.RenderWAPFavoritesAdmin,
		func(ctx context.Context, base auth.WAPHomepageSteps) render.WAPFavoritesAdminRenderSteps {
			return render.WAPFavoritesAdminRenderSteps{WAPBookLockRenderSteps: f.favoritesChrome(ctx, s.WAPLoadBodyState, h, base), URLEncode: favoritesURLEncode, GetVS: f.favoritesGetVS}
		}, hooks)
}

func (f LegacyFlow) loadFavoritesAdminModHTTP(h *WAPHomepageHTTP, s *auth.WAPFavoritesAdminModState, hooks *wapFavoritesHTTPHooks[*auth.WAPFavoritesAdminModState, auth.WAPFavoritesAdminModPageSteps, render.WAPFavoritesAdminModRenderSteps]) error {
	if s == nil || s.WAPMyFavoritesState == nil {
		return legacy.ErrCLRNullString
	}
	return loadFavoritesHTTP(f, h, s, s.WAPLoadBodyState, auth.LoadWAPFavoritesAdminMod, f.bindFavoritesAdminModPage, render.RenderWAPFavoritesAdminMod,
		func(ctx context.Context, base auth.WAPHomepageSteps) render.WAPFavoritesAdminModRenderSteps {
			return render.WAPFavoritesAdminModRenderSteps{WAPBookLockRenderSteps: f.favoritesChrome(ctx, s.WAPLoadBodyState, h, base), GetVS: f.favoritesGetVS}
		}, hooks)
}
