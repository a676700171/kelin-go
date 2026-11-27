package httpapp

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) bindAlbumUploadLock(ctx context.Context, p auth.WAPAlbumUploadPageSteps) auth.WAPAlbumUploadPageSteps {
	if p.IsLockUser == nil {
		numeric := p.IsNumeric
		p.IsLockUser = func(site, user, class legacy.Text) (int64, error) {
			if f.WAPCache == nil {
				return 0, fmt.Errorf("%w: upload lock WapTool owner", auth.ErrWAPReplyGuardPending)
			}
			if err := f.WAPCache.Ensure(); err != nil {
				return 0, err
			}
			if f.ReferencePostTemplate {
				steps := f.WAPCache.ReferenceLockUserSteps(ctx)
				steps.Guard.IsNumeric = numeric
				return auth.IsWAPReferenceLockUser(site, user, class, steps)
			}
			return auth.IsWAPLockUser(site, user, class, f.WAPCache.ReplyGuardSteps(ctx))
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPReplyGuardPending) || prior != nil && prior(err)
	}
	return p
}
