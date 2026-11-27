package httpapp

import (
	"context"
	"errors"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// This supplies accounting callbacks only; it neither enables a route nor
// substitutes successful file/image/task dependencies for unfinished ones.
func (f LegacyFlow) bindAlbumUploadAccounting(ctx context.Context, s *auth.WAPAlbumUploadState, p auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	if p.UpdateSpace == nil {
		if f.ReferencePostTemplate {
			p.UpdateSpace = func(site legacy.Text, space int64) error {
				return f.WAPBLL.UpdateAlbumUploadSpace(ctx, site, space, func() (legacy.Text, error) {
					if f.WAPCache == nil {
						return nil, auth.ErrWAPAlbumUploadPending
					}
					return f.WAPCache.InstanceName()
				})
			}
		} else {
			p.UpdateSpace = func(site legacy.Text, space int64) error {
				if s == nil {
					return legacy.ErrCLRNullString
				}
				owner, ok := s.BLL.(*repository.WAPUserBLL)
				if !ok || owner == nil {
					return legacy.ErrCLRNullString
				}
				return owner.UpdateSQLAlbumUploadSpace(ctx, legacy.TextFromString("update [user] set myspace="+strconv.FormatInt(space, 10)+" where userid="+site.String()))
			}
		}
	}
	if p.Log == nil {
		p.Log = func(entry auth.WAPAlbumUploadLog) error {
			if f.WAPCache == nil {
				return auth.ErrWAPAlbumUploadPending
			}
			// A type initializer failure precedes the helper body and its catch.
			if err := f.WAPCache.Ensure(); err != nil {
				return err
			}
			return repository.SaveAlbumUploadLog(ctx, entry, func() (*repository.WAPBLLConnection, error) {
				handle, err := f.WAPCache.ConnectionHandle()
				if err != nil {
					return nil, err
				}
				owner, ok := handle.(*repository.WAPBLLConnection)
				if !ok || owner == nil {
					return nil, auth.ErrWAPAlbumUploadPending
				}
				return owner, nil
			})
		}
	}
	previous := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPAlbumUploadPending) || errors.Is(err, auth.ErrWAPReferenceUserInfoPending) ||
			errors.Is(err, auth.ErrWAPUserVisitDALPending) || errors.Is(err, repository.ErrWAPUserPersonalWritePending) || previous != nil && previous(err)
	}
	return p
}
