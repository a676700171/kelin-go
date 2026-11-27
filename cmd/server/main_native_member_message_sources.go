package main

import (
	"context"

	"kelin-go/internal/httpapp"
	"kelin-go/internal/repository"
)

// The parent calls this once on its real selected Pool before native route
// installation. Optional causes must be logged; optional absence never disables
// the core four-page service or fabricates code/UA content.
func bindNativeMemberMessageSources(ctx context.Context, service httpapp.NativeMemberMessageService, pool repository.NativeAdminDirectPool) (httpapp.NativeMemberMessageService, repository.NativeMemberMessageOptionalSchema, error) {
	store, optional, e := repository.CaptureNativeMemberMessageRepository(ctx, pool)
	if e != nil {
		return service, optional, e
	}
	service.Store = store
	service.Codes = nil
	service.UAs = nil
	if optional.CodeReady {
		service.Codes = store
	}
	if optional.UAReady {
		service.UAs = store
	}
	return service, optional, nil
}
