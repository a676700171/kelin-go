package httpapp

import (
	"context"
	"reflect"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (s *NativeAdminGlobalForumPageService) DeleteBinderFactory() (NativeAdminForumDeleteBinderFactory, error) {
	if s == nil || s.reads == nil || nativeAdminGlobalForumMissing(s.store) {
		return nil, auth.ErrNativeAdminForumDelete
	}
	return NewNativeAdminGlobalForumDeleteBinderFactory(s.store, func(ctx context.Context, values legacy.RequestValues) (repository.NativeAdminGlobalForumFilter, error) {
		if ctx == nil {
			return repository.NativeAdminGlobalForumFilter{}, auth.ErrNativeAdminForumDelete
		}
		bound, ok := ctx.Value(nativeAdminGlobalForumRequestKey{}).(*nativeAdminGlobalForumRequest)
		if !ok || bound == nil || bound.service != s || bound.page == nil || bound.page.session == nil || bound.request == nil || bound.request.Method != "POST" || !reflect.DeepEqual(values, bound.page.values) {
			return repository.NativeAdminGlobalForumFilter{}, auth.ErrNativeAdminForumDelete
		}
		filter, _, err := s.inputs(bound.page, bound.request, values)
		return filter, err
	})
}

type nativeAdminGlobalForumDeleteBinder struct {
	store      NativeAdminGlobalForumStore
	input      NativeAdminGlobalForumInputFactory
	values     legacy.RequestValues
	intent     auth.NativeAdminForumDeleteRequest
	authorizer auth.NativeAdminForumDeleteAuthorizer
}

func NewNativeAdminGlobalForumDeleteBinderFactory(store NativeAdminGlobalForumStore, input NativeAdminGlobalForumInputFactory) (NativeAdminForumDeleteBinderFactory, error) {
	if nativeAdminGlobalForumMissing(store) || input == nil {
		return nil, auth.ErrNativeAdminForumDelete
	}
	return func(_ context.Context, values legacy.RequestValues, intent auth.NativeAdminForumDeleteRequest, authorizer auth.NativeAdminForumDeleteAuthorizer) (auth.NativeAdminForumDeleteBinder, error) {
		if nativeAdminGlobalForumMissing(authorizer) || intent.Command != "del" {
			return nil, auth.ErrNativeAdminForumDelete
		}
		return &nativeAdminGlobalForumDeleteBinder{store: store, input: input, values: cloneNativeAdminGlobalForumValues(values), intent: intent, authorizer: authorizer}, nil
	}, nil
}
func (b *nativeAdminGlobalForumDeleteBinder) BindNativeAdminForumDelete(ctx context.Context) (auth.NativeAdminForumDeleteBinding, error) {
	var empty auth.NativeAdminForumDeleteBinding
	if b == nil || ctx == nil || nativeAdminGlobalForumMissing(b.store) || nativeAdminGlobalForumMissing(b.authorizer) || b.input == nil || b.intent.Command != "del" {
		return empty, auth.ErrNativeAdminForumDelete
	}
	a, err := b.authorizer.AuthorizeNativeAdminForumDeleteBatch(ctx, b.intent)
	if err != nil {
		return empty, err
	}
	if !a.ScopeValid() || a.Index != -1 || a.PostID != 0 {
		return empty, auth.ErrNativeAdminForumDelete
	}
	// Original DelRecords parses/binds its retained controls only after the
	// deletion loop/caught failure. No read-only list substitutes for this call.
	filter, err := b.input(ctx, cloneNativeAdminGlobalForumValues(b.values))
	if err != nil {
		return empty, err
	}
	page, err := b.store.List(ctx, filter)
	if err != nil {
		return empty, err
	}
	if !nativeAdminGlobalForumPageValid(page, filter) {
		return empty, auth.ErrNativeAdminForumDelete
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if err := b.authorizer.RevalidateNativeAdminForumDelete(ctx, a); err != nil {
		return empty, err
	}
	return auth.NativeAdminForumDeleteBinding{Total: page.List.Total, Page: page.List.Page, PageSize: page.List.PageSize, Pages: page.List.Pages, ReturnedRows: len(page.List.Posts), OrderField: page.Filter.OrderField, OrderType: page.Filter.OrderType}, nil
}

func nativeAdminGlobalForumPeekDeleteFlash(page *adminPageContext) (string, int, string, error) {
	raw, _ := page.session.GetString(nativeAdminForumDeleteFlashKey)
	if raw == "" {
		return "", 0, "", nil
	}
	message, status, err := nativeAdminForumDeleteDecodeFlash(raw)
	return message, status, raw, err
}
