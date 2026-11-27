package httpapp

import (
	"context"
	"errors"
	"fmt"
	"math"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type wapAlbumUploadHTTPHooks struct {
	Load     func(*auth.WAPAlbumUploadState, auth.WAPHomepageSteps, auth.WAPAlbumUploadPageSteps) error
	Render   func(*auth.WAPAlbumUploadState, render.WAPAlbumUploadRenderSteps) (bool, error)
	Transfer func(*WAPHomepageHTTP, error) error
}

// Page dependencies are supplied separately: this boundary does not invent
// storage, SaveAs, image helpers or a no-op Action_user_doit implementation.
func (f WAPHomepageRuntime) dispatchAlbumUploadHTTP(h *WAPHomepageHTTP, s *auth.WAPAlbumUploadState, page auth.WAPAlbumUploadPageSteps, hooks *wapAlbumUploadHTTPHooks) error {
	if h == nil {
		return legacy.ErrCLRNullString
	}
	// Keep cleanup outside End normalization and after the source releases its
	// Session lock; a transferred target still owns these same files and Form.
	return h.withAlbumUploadLifetime(func() error {
		selected, err := f.LegacyFlow.albumUploadReferenceFlow()
		if err != nil {
			return err
		}
		f.LegacyFlow = selected
		if err := selected.initializeAlbumUploadPageReference(s); err != nil {
			return err
		}
		dispatch := f.dispatchReferenceLayoutTransfer
		if hooks != nil && hooks.Transfer != nil {
			dispatch = hooks.Transfer
		}
		return dispatch(h, f.loadAlbumUploadHTTP(h, s, page, hooks))
	})
}

func (f LegacyFlow) loadAlbumUploadHTTP(h *WAPHomepageHTTP, s *auth.WAPAlbumUploadState, page auth.WAPAlbumUploadPageSteps, hooks *wapAlbumUploadHTTPHooks) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, err := h.incoming()
	if err != nil {
		return err
	}
	if !h.options.AlbumUploadMultipart || f.Sessions == nil {
		return fmt.Errorf("%w: upload transport/Session owner", auth.ErrWAPAlbumUploadPending)
	}
	selected, err := f.albumUploadReferenceFlow()
	if err != nil {
		return err
	}
	f = selected
	if err := f.initializeAlbumUploadPageReference(s); err != nil {
		return err
	}
	cookie, err := h.RequestCookie(legacy.TextFromString(ASPNETSessionCookieName))
	if err != nil {
		return err
	}
	var cookieValue *string
	if cookie != nil {
		if cookie.Value == nil {
			return wapHomepageHTTPPending("Session Cookie.Value")
		}
		value, err := cookie.Value()
		if err != nil {
			return err
		}
		text := value.String()
		cookieValue = &text
	}
	session, emitCookie, err := f.openReferenceLayoutSession(h, cookieValue, true)
	if err != nil {
		return err
	}
	defer session.LockRequest()()
	if emitCookie {
		value, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return err
		}
		h.context.Writer.Header().Add("Set-Cookie", value)
	}
	base := f.homepageSteps(r.Context(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	base, viewer := f.bindAlbumUploadViewer(r.Context(), s, base)
	base = f.bindHomepageRequest(base, s.WAPLoadBodyState, h, session)
	var layout *wapReferenceLayoutFrame
	if f.ReferencePostTemplate {
		base, layout = f.bindReferenceLayout(r.Context(), s.WAPLoadBodyState, h, base)
	}
	page = f.bindAlbumUploadTransport(s, h, base, page)
	page = f.bindAlbumUploadLock(r.Context(), page)
	page = f.bindAlbumUploadStorage(r.Context(), s, page)
	page = h.bindAlbumUploadSave(page)
	page = f.bindAlbumUploadClock(base, page)
	page = h.bindAlbumUploadPaths(page)
	page = h.bindAlbumUploadFilePaths(page)
	page = f.bindAlbumUploadImages(page)
	page = f.bindAlbumUploadAction(r.Context(), viewer, base, page)
	load := auth.LoadWAPAlbumUpload
	if hooks != nil && hooks.Load != nil {
		load = hooks.Load
	}
	if err := load(s, base, page); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	if f.ReferencePostTemplate {
		base = f.bindReferencePageChrome(r.Context(), s.WAPLoadBodyState, base, false, layout)
	}
	write := render.RenderWAPAlbumUpload
	if hooks != nil && hooks.Render != nil {
		write = hooks.Render
	}
	if _, err := write(s, f.bindAlbumUploadRender(r.Context(), s, h, base)); err != nil {
		return bookViewHTTPError(h, err)
	}
	if h.ended {
		return nil
	}
	return h.Complete()
}

func albumUploadHTTPFile(owner any) (*wapAlbumUploadHTTPFile, error) {
	file, ok := owner.(*wapAlbumUploadHTTPFile)
	if !ok {
		return nil, fmt.Errorf("%w: upload file owner", auth.ErrWAPAlbumUploadPending)
	}
	if file == nil {
		return nil, legacy.ErrCLRNullString
	}
	if file.closed || file.spool != nil && file.spool.closed {
		return nil, wapHomepageHTTPPending("expired upload file owner")
	}
	return file, nil
}

func (f LegacyFlow) bindAlbumUploadTransport(s *auth.WAPAlbumUploadState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	p.ReferenceTemplate = f.ReferencePostTemplate
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.Query == nil {
		p.Query = h.PageURL
	}
	if p.IsLogin == nil {
		p.IsLogin = personalLogin(s.WAPLoadBodyState, h)
		if f.ReferencePostTemplate {
			p.IsLogin = func(user, back legacy.Text) error {
				return auth.RequireWAPReferenceLogin(s.WAPLoadBodyState, user, back, auth.WAPReferenceRequireLoginSteps{
					WAPRequireLoginSteps: auth.WAPRequireLoginSteps{Response: h.Response, URLEncode: favoritesURLEncode},
					Normalize:            auth.WAPReferenceBackURLSteps{StartsWith: culture.StartsWith},
				})
			}
		}
	}
	if p.Files == nil {
		p.Files = func() (any, error) { return h.albumUploadFiles() }
	}
	if p.FileCount == nil {
		p.FileCount = func(owner any) (int32, error) {
			if h.uploadClosed {
				return 0, wapHomepageHTTPPending("expired upload collection owner")
			}
			files, ok := owner.([]*wapAlbumUploadHTTPFile)
			if !ok || len(files) > math.MaxInt32 {
				return 0, fmt.Errorf("%w: upload collection owner/count", auth.ErrWAPAlbumUploadPending)
			}
			return int32(len(files)), nil
		}
	}
	if p.FileAt == nil {
		p.FileAt = func(owner any, index int32) (any, error) {
			if h.uploadClosed {
				return nil, wapHomepageHTTPPending("expired upload collection owner")
			}
			files, ok := owner.([]*wapAlbumUploadHTTPFile)
			if !ok || index < 0 || int64(index) >= int64(len(files)) {
				return nil, fmt.Errorf("%w: uncaptured collection index", auth.ErrWAPAlbumUploadPending)
			}
			return files[index], nil
		}
	}
	if p.FileName == nil {
		p.FileName = func(owner any) (legacy.Text, error) {
			file, err := albumUploadHTTPFile(owner)
			if err != nil {
				return nil, err
			}
			return file.FileName, nil
		}
	}
	length := func(owner any) (int64, error) {
		file, err := albumUploadHTTPFile(owner)
		if err != nil {
			return 0, err
		}
		return file.length(), nil
	}
	if p.ContentLength == nil {
		p.ContentLength = length
	}
	if p.StreamLength == nil {
		p.StreamLength = length
	}
	if p.ModelText == nil {
		p.ModelText = base.Body.User.UserText
	}
	if p.ModelNumber == nil {
		p.ModelNumber = base.Body.User.UserNumber
	}
	if p.Lower == nil {
		p.Lower = legacy.CLRLowerZhCN
	}
	if p.IndexOf == nil {
		p.IndexOf = culture.IndexOf
	}
	if p.StartsWith == nil {
		p.StartsWith = culture.StartsWith
	}
	p = f.bindAlbumUploadNumeric(p)
	if p.IsPending == nil {
		p.IsPending = func(err error) bool {
			return errors.Is(err, auth.ErrWAPAlbumUploadPending) || errors.Is(err, legacy.ErrWAPGDIPending) || errors.Is(err, ErrWAPHomepageHTTPPending) || albumBookListPending(err)
		}
	}
	return f.bindAlbumUploadHelpers(h, p)
}

func (f LegacyFlow) bindAlbumUploadRender(ctx context.Context, s *auth.WAPAlbumUploadState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps) render.WAPAlbumUploadRenderSteps {
	culture := auth.NewWAPCultureSteps(f.Culture)
	return render.WAPAlbumUploadRenderSteps{
		ReferenceTemplate:      f.ReferencePostTemplate,
		WAPBookLockRenderSteps: f.bindBookLockRender(ctx, &auth.WAPBookLockState{WAPLoadBodyState: s.WAPLoadBodyState}, h, base, render.WAPBookLockRenderSteps{}),
		SiteText:               base.Body.User.UserText, SiteNumber: base.Body.User.UserNumber,
		GetVS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: culture.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
		},
	}
}
