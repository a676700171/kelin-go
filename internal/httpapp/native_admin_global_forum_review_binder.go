package httpapp

import (
	"context"
	"reflect"
	"slices"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeAdminGlobalForumStore interface {
	List(context.Context, repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error)
}

type NativeAdminGlobalForumInputFactory func(context.Context, legacy.RequestValues) (repository.NativeAdminGlobalForumFilter, error)

func nativeAdminGlobalForumMissing(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Pointer, reflect.Func, reflect.Interface, reflect.Map, reflect.Slice, reflect.Chan:
		return v.IsNil()
	}
	return false
}

func cloneNativeAdminGlobalForumValues(values legacy.RequestValues) legacy.RequestValues {
	clone := func(values legacy.Values) legacy.Values {
		if values == nil {
			return nil
		}
		out := make(legacy.Values, len(values))
		for i, value := range values {
			out[i] = legacy.Parameter{Name: slices.Clone(value.Name), Value: slices.Clone(value.Value)}
		}
		return out
	}
	return legacy.RequestValues{Form: clone(values.Form), Query: clone(values.Query)}
}

type nativeAdminGlobalForumReviewBinder struct {
	store      NativeAdminGlobalForumStore
	input      NativeAdminGlobalForumInputFactory
	values     legacy.RequestValues
	intent     auth.NativeAdminForumReviewRequest
	authorizer auth.NativeAdminForumReviewAuthorizer
	filter     repository.NativeAdminGlobalForumFilter
	parsed     bool
	last       repository.NativeAdminGlobalForumPage
	hasLast    bool
}

func nativeAdminGlobalForumFilterEqual(a, b repository.NativeAdminGlobalForumFilter) bool {
	equal := func(a, b *int64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
	return equal(a.Check, b.Check) && equal(a.ClassID, b.ClassID) && equal(a.SiteID, b.SiteID) && a.Keyword == b.Keyword && a.SearchEvent == b.SearchEvent && a.OrderField == b.OrderField && a.OrderType == b.OrderType && a.PageSize == b.PageSize
}

// Factory only captures the request. Input/WHERE failures occur in Bind, after
// the original ordered mutation point, not prematurely before the first write.
func NewNativeAdminGlobalForumReviewBinderFactory(store NativeAdminGlobalForumStore, input NativeAdminGlobalForumInputFactory) (NativeAdminForumReviewBinderFactory, error) {
	if nativeAdminGlobalForumMissing(store) || input == nil {
		return nil, auth.ErrNativeAdminForumReviewPending
	}
	return func(_ context.Context, values legacy.RequestValues, intent auth.NativeAdminForumReviewRequest, authorizer auth.NativeAdminForumReviewAuthorizer) (auth.NativeAdminForumReviewBinder, error) {
		if nativeAdminGlobalForumMissing(authorizer) {
			return nil, auth.ErrNativeAdminForumReviewPending
		}
		return &nativeAdminGlobalForumReviewBinder{store: store, input: input, values: cloneNativeAdminGlobalForumValues(values), intent: intent, authorizer: authorizer}, nil
	}, nil
}

func (b *nativeAdminGlobalForumReviewBinder) BindNativeAdminForumReview(ctx context.Context) (auth.NativeAdminForumReviewBinding, error) {
	var empty auth.NativeAdminForumReviewBinding
	if b == nil || ctx == nil || nativeAdminGlobalForumMissing(b.store) || nativeAdminGlobalForumMissing(b.authorizer) || b.input == nil {
		return empty, auth.ErrNativeAdminForumReviewPending
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	desired := int64(0)
	switch strings.ToLower(b.intent.Command) {
	case "check":
	case "uncheck":
		desired = 1
	default:
		return empty, auth.ErrNativeAdminForumReviewInput
	}
	admission, err := b.authorizer.AuthorizeNativeAdminForumReviewBatch(ctx, b.intent, desired)
	if err != nil {
		return empty, err
	}
	if !admission.ScopeValid() || admission.Index != -1 || admission.PostID != 0 || admission.Desired != desired {
		return empty, auth.ErrNativeAdminForumReviewPending
	}
	if !b.parsed {
		filter, err := b.input(ctx, cloneNativeAdminGlobalForumValues(b.values))
		if err != nil {
			return empty, err
		}
		b.filter = repository.CloneNativeAdminGlobalForumPage(repository.NativeAdminGlobalForumPage{Filter: filter}).Filter
		b.parsed = true
	}
	filter := repository.CloneNativeAdminGlobalForumPage(repository.NativeAdminGlobalForumPage{Filter: b.filter}).Filter
	page, err := b.store.List(ctx, filter)
	if err != nil {
		return empty, err
	}
	result := auth.NativeAdminForumReviewBinding{Total: page.List.Total, Page: page.List.Page, PageSize: page.List.PageSize, Pages: page.List.Pages, ReturnedRows: len(page.List.Posts), OrderField: page.Filter.OrderField, OrderType: page.Filter.OrderType}
	if !result.Valid() || !nativeAdminGlobalForumFilterEqual(page.Filter, b.filter) || len(page.Rows) != len(page.List.Posts) || b.filter.Page < 1 {
		return empty, auth.ErrNativeAdminForumReviewPending
	}
	wantPages := int64(1)
	if result.Total > 0 {
		wantPages = (result.Total-1)/int64(result.PageSize) + 1
	}
	wantPage := b.filter.Page
	if int64(wantPage) > wantPages {
		wantPage = int(wantPages)
	}
	if int64(result.Pages) != wantPages || result.Page != wantPage {
		return empty, auth.ErrNativeAdminForumReviewPending
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if err := b.authorizer.RevalidateNativeAdminForumReview(ctx, admission); err != nil {
		return empty, err
	}
	b.last, b.hasLast = repository.CloneNativeAdminGlobalForumPage(page), true
	return result, nil
}

// This DTO is never stored in Session flash or used to confirm a target write.
func (b *nativeAdminGlobalForumReviewBinder) LatestPage() (repository.NativeAdminGlobalForumPage, bool) {
	if b == nil || !b.hasLast {
		return repository.NativeAdminGlobalForumPage{}, false
	}
	return repository.CloneNativeAdminGlobalForumPage(b.last), true
}
