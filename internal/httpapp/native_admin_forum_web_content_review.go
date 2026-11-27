package httpapp

import (
	"context"
	"errors"
	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
	"net/http"
)

type nativeAdminForumWebContentReviewAdapter struct {
	service            *NativeAdminForumWebContentService
	request            *http.Request
	page               *adminPageContext
	base               nativeAdminForumWebContentAdmission
	filter             repository.NativeAdminForumWebContentFilter
	command, selection string
	latest             *repository.NativeAdminForumWebContentPage
}

func (a *nativeAdminForumWebContentReviewAdapter) fresh(ctx context.Context) error {
	if a == nil || a.service == nil || a.request == nil || a.page == nil || a.page.session == nil || a.request.Method != http.MethodPost || a.command != "check" && a.command != "uncheck" {
		return repository.ErrNativeAdminDirectForumReviewDenied
	}
	current, logged, allowed, err := a.service.admit(ctx, a.page, a.base.global)
	if err != nil || !logged || !allowed || current != a.base || !current.reviewAllowed() {
		return errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	return ctx.Err()
}

func (a *nativeAdminForumWebContentReviewAdapter) desired() int64 {
	if a.command == "uncheck" {
		return 1
	}
	return 0
}

func (a *nativeAdminForumWebContentReviewAdapter) AuthorizeNativeAdminForumReviewBatch(ctx context.Context, request auth.NativeAdminForumReviewRequest, desired int64) (auth.NativeAdminForumReviewAdmission, error) {
	if err := a.fresh(ctx); err != nil {
		return auth.NativeAdminForumReviewAdmission{}, err
	}
	if !a.base.global || request.Command != a.command || request.Selection != a.selection || desired != a.desired() {
		return auth.NativeAdminForumReviewAdmission{}, repository.ErrNativeAdminDirectForumReviewDenied
	}
	return auth.NativeAdminForumReviewAdmission{ScopeSiteID: a.base.site, ActorID: a.base.actor, ActorSiteID: a.base.actorSite, OwnerID: a.base.owner, ActorRole: a.base.role, Index: -1, Desired: desired}, nil
}

func (a *nativeAdminForumWebContentReviewAdapter) AuthorizeNativeAdminForumReviewItem(ctx context.Context, index int, id, desired int64) (auth.NativeAdminForumReviewAdmission, error) {
	out, err := a.AuthorizeNativeAdminForumReviewBatch(ctx, auth.NativeAdminForumReviewRequest{Command: a.command, Selection: a.selection}, desired)
	if err != nil || index < 0 || id <= 0 {
		return auth.NativeAdminForumReviewAdmission{}, errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	out.Index, out.PostID = index, id
	return out, nil
}

func (a *nativeAdminForumWebContentReviewAdapter) RevalidateNativeAdminForumReview(ctx context.Context, admission auth.NativeAdminForumReviewAdmission) error {
	want, err := a.AuthorizeNativeAdminForumReviewItem(ctx, admission.Index, admission.PostID, admission.Desired)
	if err != nil || admission != want {
		return errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	return nil
}

func (a *nativeAdminForumWebContentReviewAdapter) AuthorizeNativeAdminScopedForumReviewBatch(ctx context.Context, request auth.NativeAdminForumReviewRequest, desired int64) (auth.NativeAdminScopedForumReviewAdmission, error) {
	if err := a.fresh(ctx); err != nil {
		return auth.NativeAdminScopedForumReviewAdmission{}, err
	}
	if a.base.global || a.base.role != "01" || request.Command != a.command || request.Selection != a.selection || desired != a.desired() {
		return auth.NativeAdminScopedForumReviewAdmission{}, repository.ErrNativeAdminDirectForumReviewDenied
	}
	return auth.NativeAdminScopedForumReviewAdmission{SiteID: a.base.site, ActorID: a.base.actor, OwnerID: a.base.owner, Role: a.base.role, Index: -1, Desired: desired}, nil
}

func (a *nativeAdminForumWebContentReviewAdapter) AuthorizeNativeAdminScopedForumReviewItem(ctx context.Context, index int, id, desired int64) (auth.NativeAdminScopedForumReviewAdmission, error) {
	out, err := a.AuthorizeNativeAdminScopedForumReviewBatch(ctx, auth.NativeAdminForumReviewRequest{Command: a.command, Selection: a.selection}, desired)
	if err != nil || index < 0 || id <= 0 {
		return auth.NativeAdminScopedForumReviewAdmission{}, errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	out.Index, out.PostID = index, id
	return out, nil
}

func (a *nativeAdminForumWebContentReviewAdapter) RevalidateNativeAdminScopedForumReview(ctx context.Context, admission auth.NativeAdminScopedForumReviewAdmission) error {
	want, err := a.AuthorizeNativeAdminScopedForumReviewItem(ctx, admission.Index, admission.PostID, admission.Desired)
	if err != nil || admission != want {
		return errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	return nil
}

func (a *nativeAdminForumWebContentReviewAdapter) BindNativeAdminForumReview(ctx context.Context) (auth.NativeAdminForumReviewBinding, error) {
	if err := a.fresh(ctx); err != nil {
		return auth.NativeAdminForumReviewBinding{}, err
	}
	filter := repository.CloneNativeAdminForumWebContentFilter(a.filter)
	filter.SearchEvent = false
	result, err := a.service.list(ctx, a.request, a.page, a.base, filter)
	if err != nil {
		return auth.NativeAdminForumReviewBinding{}, err
	}
	copy := repository.CloneNativeAdminForumWebContentPage(result)
	a.latest = &copy
	return auth.NativeAdminForumReviewBinding{Total: result.List.Total, Page: result.List.Page, PageSize: result.List.PageSize, Pages: result.List.Pages, ReturnedRows: len(result.Rows), OrderField: filter.OrderField, OrderType: filter.OrderType}, nil
}

func (s *NativeAdminForumWebContentService) review(ctx context.Context, request *http.Request, page *adminPageContext, base nativeAdminForumWebContentAdmission, filter repository.NativeAdminForumWebContentFilter, command, selection string) (auth.NativeAdminForumReviewResult, error) {
	if !base.global && base.role == "00" {
		return s.reviewScoped00(ctx, request, page, base, filter, command, selection)
	}
	adapter := &nativeAdminForumWebContentReviewAdapter{service: s, request: request, page: page, base: base, filter: repository.CloneNativeAdminForumWebContentFilter(filter), command: command, selection: selection}
	r := auth.NativeAdminForumReviewRequest{Command: command, Selection: selection}
	if base.global {
		writer, err := repository.NewNativeAdminDirectForumReviewRepository(s.pool, s.schema, adapter)
		if err != nil {
			return auth.NativeAdminForumReviewResult{}, err
		}
		service, err := auth.NewNativeAdminForumReview(writer, adapter)
		if err != nil {
			return auth.NativeAdminForumReviewResult{}, err
		}
		return service.Apply(ctx, r)
	}
	writer, err := repository.NewNativeAdminScopedForumReviewRepository(s.pool, s.schema, adapter)
	if err != nil {
		return auth.NativeAdminForumReviewResult{}, err
	}
	service, err := auth.NewNativeAdminScopedForumReview(writer)
	if err != nil {
		return auth.NativeAdminForumReviewResult{}, err
	}
	result, applyErr := service.Apply(ctx, r)
	// Both original scoped commands bind once after the ordered loop. Preserve
	// partial receipts when that separate refresh fails, never replay the batch.
	if selection != "" {
		if binding, err := adapter.BindNativeAdminForumReview(ctx); err != nil {
			result.Complete = false
			if result.FailureStage == "" {
				result.FailureStage = "refresh"
			}
			applyErr = errors.Join(applyErr, err)
		} else {
			result.Refreshes = 1
			// The existing global receipt has only its original eight sort keys.
			// Keep the real scoped refresh count without forging that ABI domain.
			if binding.Valid() {
				result.LastBinding = &binding
			}
		}
	}
	return result, applyErr
}
