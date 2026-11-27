package httpapp

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Constructors run at the controller's original call sites. Each read/Add uses
// the returned saved owner, not a newly resolved dynamic/static connection.
func (f LegacyFlow) bindAlbumUploadStorage(ctx context.Context, s *auth.WAPAlbumUploadState, p auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	if p.NewClasses == nil {
		p.NewClasses = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewClassBLL(ctx, instance) }
	}
	if p.Classes == nil {
		p.Classes = func(owner any, site int64, path legacy.Text) ([]*auth.WAPClassModel, error) {
			b, ok := owner.(*repository.WAPClassBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPAlbumUploadPending
			}
			list, err := b.GetFromPathList(site, path)
			if err != nil || list == nil {
				return nil, err
			}
			return list.Rows, nil
		}
	}
	if p.NewSubjects == nil {
		p.NewSubjects = func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewMyAlbumBLL(instance, true, f.ReferencePostTemplate)
		}
	}
	if p.Subjects == nil {
		p.Subjects = func(owner any, q auth.WAPMyAlbumQuery) ([]*auth.WAPMyAlbumSubject, error) {
			b, ok := owner.(*repository.WAPMyAlbumBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPAlbumUploadPending
			}
			return b.UploadSubjects(ctx, q)
		}
	}
	if p.NewAlbum == nil {
		p.NewAlbum = func(instance legacy.Text) (any, error) {
			return f.WAPBLL.NewAlbumBookViewBLL(instance, false, f.ReferencePostTemplate)
		}
	}
	if p.Insert == nil {
		p.Insert = func(owner any, item *auth.WAPAlbumBook) (int32, error) {
			b, ok := owner.(*repository.WAPAlbumBookViewBLL)
			if !ok || b == nil {
				return 0, auth.ErrWAPAlbumUploadPending
			}
			return b.AddUpload(ctx, item)
		}
	}
	p = f.bindAlbumUploadAccounting(ctx, s, p)
	previous := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, repository.ErrWAPClassPathPending) || errors.Is(err, auth.ErrWAPMyAlbumPending) ||
			errors.Is(err, auth.ErrWAPAlbumBookViewPending) || previous != nil && previous(err)
	}
	return p
}
