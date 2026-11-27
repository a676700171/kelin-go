package httpapp

import (
	"context"

	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

// Additive adapter only: the original content service owns admission, actual
// dropdown values, the single bindData, flash, CSRF and redirect.
type NativeAdminForumWebScopedCommandAdapter struct {
	repository *repository.NativeAdminForumWebScopedCommandRepository
	pool       repository.NativeAdminDirectPool
}

func NewNativeAdminForumWebScopedCommandAdapter(store *repository.NativeAdminForumWebScopedCommandRepository, pool repository.NativeAdminDirectPool) (*NativeAdminForumWebScopedCommandAdapter, error) {
	if store == nil || pool.ReadDB == nil || pool.CommandDB == nil || pool.ReadDB == pool.CommandDB || store.NativeAdminForumWebScopedCommandPool() != pool {
		return nil, repository.ErrNativeAdminForumWebScopedCommand
	}
	return &NativeAdminForumWebScopedCommandAdapter{repository: store, pool: pool}, nil
}

func (a *NativeAdminForumWebScopedCommandAdapter) NativeAdminForumWebContentCommandPool() repository.NativeAdminDirectPool {
	if a == nil {
		return repository.NativeAdminDirectPool{}
	}
	return a.pool
}

type nativeAdminForumWebScopedAuthorizerAdapter struct {
	source  NativeAdminForumWebContentScopedCommandAuthorizer
	request NativeAdminForumWebContentScopedCommandRequest
}

func nativeAdminForumWebScopedAdmission(a NativeAdminForumWebContentScopedCommandAdmission) auth.NativeAdminForumWebScopedCommandAdmission {
	return auth.NativeAdminForumWebScopedCommandAdmission{SiteID: a.SiteID, ActorID: a.ActorID, ActorSiteID: a.ActorSiteID, OwnerID: a.OwnerID, Role: a.Role, Command: a.Command, Value: a.Value, Index: a.Index, PostID: a.PostID}
}

func (a *nativeAdminForumWebScopedAuthorizerAdapter) AuthorizeNativeAdminForumWebScopedCommandBatch(ctx context.Context, r auth.NativeAdminForumWebScopedCommandRequest) (auth.NativeAdminForumWebScopedCommandAdmission, error) {
	if a == nil || auth.NativeAdminForumWebScopedCommandMissing(a.source) || r != (auth.NativeAdminForumWebScopedCommandRequest{Command: a.request.Command, Selection: a.request.Selection, Value: a.request.Value}) {
		return auth.NativeAdminForumWebScopedCommandAdmission{}, repository.ErrNativeAdminDirectForumReviewDenied
	}
	out, err := a.source.AuthorizeNativeAdminForumWebContentCommandBatch(ctx, a.request)
	return nativeAdminForumWebScopedAdmission(out), err
}

func (a *nativeAdminForumWebScopedAuthorizerAdapter) AuthorizeNativeAdminForumWebScopedCommandItem(ctx context.Context, index int, id, value int64) (auth.NativeAdminForumWebScopedCommandAdmission, error) {
	if a == nil || auth.NativeAdminForumWebScopedCommandMissing(a.source) {
		return auth.NativeAdminForumWebScopedCommandAdmission{}, repository.ErrNativeAdminDirectForumReviewDenied
	}
	out, err := a.source.AuthorizeNativeAdminForumWebContentCommandItem(ctx, index, id, value)
	return nativeAdminForumWebScopedAdmission(out), err
}

func (a *nativeAdminForumWebScopedAuthorizerAdapter) RevalidateNativeAdminForumWebScopedCommand(ctx context.Context, r auth.NativeAdminForumWebScopedCommandAdmission) error {
	if a == nil || auth.NativeAdminForumWebScopedCommandMissing(a.source) {
		return repository.ErrNativeAdminDirectForumReviewDenied
	}
	return a.source.RevalidateNativeAdminForumWebContentCommand(ctx, NativeAdminForumWebContentScopedCommandAdmission{SiteID: r.SiteID, ActorID: r.ActorID, ActorSiteID: r.ActorSiteID, OwnerID: r.OwnerID, Role: r.Role, Command: r.Command, Value: r.Value, Index: r.Index, PostID: r.PostID})
}

func (a *NativeAdminForumWebScopedCommandAdapter) ApplyNativeAdminForumWebContentCommand(ctx context.Context, r NativeAdminForumWebContentScopedCommandRequest, source NativeAdminForumWebContentScopedCommandAuthorizer) (NativeAdminForumWebContentScopedCommandResult, error) {
	if a == nil || a.repository == nil || a.repository.NativeAdminForumWebScopedCommandPool() != a.pool || auth.NativeAdminForumWebScopedCommandMissing(source) {
		return NativeAdminForumWebContentScopedCommandResult{FailureStage: "dependency"}, repository.ErrNativeAdminForumWebScopedCommand
	}
	request := auth.NativeAdminForumWebScopedCommandRequest{Command: r.Command, Selection: r.Selection, Value: r.Value}
	bound := &nativeAdminForumWebScopedAuthorizerAdapter{source: source, request: r}
	result, err := auth.ApplyNativeAdminForumWebScopedCommand(ctx, request, a.repository, bound)
	out := NativeAdminForumWebContentScopedCommandResult{Complete: result.Complete, FailureStage: result.FailureStage, Refreshes: result.Refreshes, Entries: make([]NativeAdminForumWebContentScopedCommandEntry, len(result.Entries))}
	for i, e := range result.Entries {
		out.Entries[i] = NativeAdminForumWebContentScopedCommandEntry{Index: e.Index, PostID: e.PostID, Value: e.Value, Matched: e.Matched, Attempted: e.Attempted, Confirmed: e.Confirmed}
	}
	return out, err
}

var _ NativeAdminForumWebContentScopedCommandWriter = (*NativeAdminForumWebScopedCommandAdapter)(nil)
