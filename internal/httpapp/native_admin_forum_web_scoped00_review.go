package httpapp

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type nativeAdminForumWebScoped00ReviewAuthorizer struct {
	service            *NativeAdminForumWebContentService
	page               *adminPageContext
	base               nativeAdminForumWebContentAdmission
	command, selection string
}

func (a *nativeAdminForumWebScoped00ReviewAuthorizer) fresh(ctx context.Context) error {
	if a == nil || a.service == nil || a.page == nil || a.base.global || a.base.role != "00" || !a.service.scoped00ReviewInstalled || a.command != "check" && a.command != "uncheck" {
		return repository.ErrNativeAdminDirectForumReviewDenied
	}
	current, logged, allowed, err := a.service.admit(ctx, a.page, false)
	if err != nil || !logged || !allowed || current != a.base {
		return errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	return ctx.Err()
}

func (a *nativeAdminForumWebScoped00ReviewAuthorizer) AuthorizeNativeAdminForumReviewBatch(ctx context.Context, request auth.NativeAdminForumReviewRequest, desired int64) (auth.NativeAdminForumReviewAdmission, error) {
	if err := a.fresh(ctx); err != nil {
		return auth.NativeAdminForumReviewAdmission{}, err
	}
	want := int64(0)
	if a.command == "uncheck" {
		want = 1
	}
	if request.Command != a.command || request.Selection != a.selection || desired != want {
		return auth.NativeAdminForumReviewAdmission{}, repository.ErrNativeAdminDirectForumReviewDenied
	}
	return auth.NativeAdminForumReviewAdmission{ScopeSiteID: a.base.site, ActorID: a.base.actor, ActorSiteID: a.base.actorSite, OwnerID: a.base.owner, ActorRole: "00", Index: -1, Desired: desired}, nil
}

func (a *nativeAdminForumWebScoped00ReviewAuthorizer) AuthorizeNativeAdminForumReviewItem(ctx context.Context, index int, id, desired int64) (auth.NativeAdminForumReviewAdmission, error) {
	out, err := a.AuthorizeNativeAdminForumReviewBatch(ctx, auth.NativeAdminForumReviewRequest{Command: a.command, Selection: a.selection}, desired)
	if err != nil {
		return auth.NativeAdminForumReviewAdmission{}, err
	}
	parts := strings.Split(a.selection, ",")
	if index < 0 || index >= len(parts) || id <= 0 {
		return auth.NativeAdminForumReviewAdmission{}, repository.ErrNativeAdminDirectForumReviewDenied
	}
	want, err := legacy.ParseInt64(parts[index])
	if err != nil || want != id {
		return auth.NativeAdminForumReviewAdmission{}, errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	out.Index, out.PostID = index, id
	return out, nil
}

func (a *nativeAdminForumWebScoped00ReviewAuthorizer) RevalidateNativeAdminForumReview(ctx context.Context, admission auth.NativeAdminForumReviewAdmission) error {
	want, err := a.AuthorizeNativeAdminForumReviewItem(ctx, admission.Index, admission.PostID, admission.Desired)
	if err != nil || want != admission {
		return errors.Join(err, repository.ErrNativeAdminDirectForumReviewDenied)
	}
	return nil
}

func (s *NativeAdminForumWebContentService) InstallNativeScoped00Review() error {
	if s == nil || s.registered || !s.reviewInstalled || s.scoped00ReviewInstalled {
		return ErrNativeAdminForumWebContent
	}
	if _, err := repository.NewNativeAdminForumWebScoped00ReviewRepository(s.pool, s.schema, &nativeAdminForumWebScoped00ReviewAuthorizer{}); err != nil {
		return err
	}
	s.scoped00ReviewInstalled = true
	return nil
}

func (s *NativeAdminForumWebContentService) reviewScoped00(ctx context.Context, request *http.Request, page *adminPageContext, base nativeAdminForumWebContentAdmission, filter repository.NativeAdminForumWebContentFilter, command, selection string) (auth.NativeAdminForumReviewResult, error) {
	if request == nil || request.Method != http.MethodPost || request.URL.Path != NativeAdminScopedForumWebContentPath {
		return auth.NativeAdminForumReviewResult{}, repository.ErrNativeAdminDirectForumReviewDenied
	}
	a := &nativeAdminForumWebScoped00ReviewAuthorizer{service: s, page: page, base: base, command: command, selection: selection}
	writer, err := repository.NewNativeAdminForumWebScoped00ReviewRepository(s.pool, s.schema, a)
	if err != nil {
		return auth.NativeAdminForumReviewResult{}, err
	}
	// The existing ordered scoped engine has no role coercion; the new writer's
	// actual admission is00 and its own SQL is explicitly site-bound.
	engine, err := auth.NewNativeAdminScopedForumReview(writer)
	if err != nil {
		return auth.NativeAdminForumReviewResult{}, err
	}
	result, applyErr := engine.Apply(ctx, auth.NativeAdminForumReviewRequest{Command: command, Selection: selection})
	if selection != "" {
		filter.SearchEvent = false
		refreshed, err := s.list(ctx, request, page, base, filter)
		if err != nil {
			result.Complete = false
			if result.FailureStage == "" {
				result.FailureStage = "refresh"
			}
			applyErr = errors.Join(applyErr, err)
		} else {
			result.Refreshes = 1
			binding := auth.NativeAdminForumReviewBinding{Total: refreshed.List.Total, Page: refreshed.List.Page, PageSize: refreshed.List.PageSize, Pages: refreshed.List.Pages, ReturnedRows: len(refreshed.Rows), OrderField: filter.OrderField, OrderType: filter.OrderType}
			if binding.Valid() {
				result.LastBinding = &binding
			}
		}
	}
	return result, applyErr
}
