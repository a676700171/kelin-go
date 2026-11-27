package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type globalForumBinderStore func(context.Context, repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error)

func (s globalForumBinderStore) List(ctx context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
	return s(ctx, f)
}

type globalForumBinderAuthority struct {
	role                string
	beforeErr, afterErr error
	events              *[]string
}

func (a *globalForumBinderAuthority) AuthorizeNativeAdminForumReviewBatch(_ context.Context, _ auth.NativeAdminForumReviewRequest, desired int64) (auth.NativeAdminForumReviewAdmission, error) {
	*a.events = append(*a.events, "authorize")
	return auth.NativeAdminForumReviewAdmission{ScopeSiteID: 1000, ActorID: 1000, ActorSiteID: 1000, OwnerID: 1000, ActorRole: a.role, Index: -1, Desired: desired}, a.beforeErr
}
func (a *globalForumBinderAuthority) AuthorizeNativeAdminForumReviewItem(context.Context, int, int64, int64) (auth.NativeAdminForumReviewAdmission, error) {
	return auth.NativeAdminForumReviewAdmission{}, errors.New("binder must not authorize a target mutation")
}
func (a *globalForumBinderAuthority) RevalidateNativeAdminForumReview(context.Context, auth.NativeAdminForumReviewAdmission) error {
	*a.events = append(*a.events, "revalidate")
	return a.afterErr
}

func globalForumBinderPage(f repository.NativeAdminGlobalForumFilter) repository.NativeAdminGlobalForumPage {
	return repository.NativeAdminGlobalForumPage{Filter: f, List: repository.AdminForumList{Posts: []repository.AdminForumPost{}, Page: 1, PageSize: f.PageSize, Pages: 1}}
}

func TestNativeAdminGlobalForumBinderDefersInputUntilAuthorizedBind(t *testing.T) {
	events := []string{}
	authority := &globalForumBinderAuthority{role: "00", events: &events}
	factory, err := NewNativeAdminGlobalForumReviewBinderFactory(globalForumBinderStore(func(context.Context, repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		t.Fatal("read after invalid input")
		return repository.NativeAdminGlobalForumPage{}, nil
	}), func(context.Context, legacy.RequestValues) (repository.NativeAdminGlobalForumFilter, error) {
		events = append(events, "input")
		return repository.NativeAdminGlobalForumFilter{}, ErrNativeAdminGlobalForumInput
	})
	if err != nil {
		t.Fatal(err)
	}
	binder, err := factory(context.Background(), legacy.RequestValues{}, auth.NativeAdminForumReviewRequest{Command: "check"}, authority)
	if err != nil || len(events) != 0 {
		t.Fatal("factory ran input before original write point")
	}
	_, err = binder.BindNativeAdminForumReview(context.Background())
	if !errors.Is(err, ErrNativeAdminGlobalForumInput) || len(events) != 2 || events[0] != "authorize" || events[1] != "input" {
		t.Fatalf("events: %v, %v", events, err)
	}
}

func TestNativeAdminGlobalForumBinderFreezesCapturedWhereAndRevalidatesEveryRead(t *testing.T) {
	events := []string{}
	authority := &globalForumBinderAuthority{role: "00", events: &events}
	values := legacy.RequestValues{Form: globalForumTestValues("TextBox2", "original")}
	inputCalls := 0
	factory, err := NewNativeAdminGlobalForumReviewBinderFactory(globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		events = append(events, "read")
		if f.Keyword != "original" {
			t.Fatal("captured WHERE changed")
		}
		return globalForumBinderPage(f), nil
	}), func(_ context.Context, values legacy.RequestValues) (repository.NativeAdminGlobalForumFilter, error) {
		inputCalls++
		return repository.NativeAdminGlobalForumFilter{Keyword: values.Form.Get("TextBox2").String(), Page: 1, PageSize: 15, OrderField: "id", OrderType: 1}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	binder, err := factory(context.Background(), values, auth.NativeAdminForumReviewRequest{Command: "uncheck"}, authority)
	if err != nil {
		t.Fatal(err)
	}
	values.Form[0].Value[0] = 'X'
	for range 2 {
		summary, err := binder.BindNativeAdminForumReview(context.Background())
		if err != nil || !summary.Valid() {
			t.Fatalf("bind: %+v %v", summary, err)
		}
	}
	if inputCalls != 1 || len(events) != 6 {
		t.Fatalf("WHERE was rebuilt or authority skipped: %d %v", inputCalls, events)
	}
}

func TestNativeAdminGlobalForumBinderKeepsLastCompletePageAfterGuardFailure(t *testing.T) {
	events := []string{}
	authority := &globalForumBinderAuthority{role: "00", events: &events}
	filter := repository.NativeAdminGlobalForumFilter{Page: 1, PageSize: 15, OrderField: "id", OrderType: 1}
	factory, err := NewNativeAdminGlobalForumReviewBinderFactory(globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		return globalForumBinderPage(f), nil
	}), func(context.Context, legacy.RequestValues) (repository.NativeAdminGlobalForumFilter, error) {
		return filter, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	value, err := factory(context.Background(), legacy.RequestValues{}, auth.NativeAdminForumReviewRequest{Command: "check"}, authority)
	if err != nil {
		t.Fatal(err)
	}
	binder := value.(*nativeAdminGlobalForumReviewBinder)
	if _, err := binder.BindNativeAdminForumReview(context.Background()); err != nil {
		t.Fatal(err)
	}
	authority.afterErr = errors.New("changed login proof")
	if _, err := binder.BindNativeAdminForumReview(context.Background()); err == nil {
		t.Fatal("guard failure upgraded")
	}
	page, ok := binder.LatestPage()
	if !ok || page.List.Page != 1 || page.Filter.OrderField != "id" {
		t.Fatal("last complete page lost")
	}
}

func TestNativeAdminGlobalForumBinderRejectsNonGlobalAuthorityBeforeInput(t *testing.T) {
	events := []string{}
	authority := &globalForumBinderAuthority{role: "01", events: &events}
	factory, err := NewNativeAdminGlobalForumReviewBinderFactory(globalForumBinderStore(func(context.Context, repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
		t.Fatal("unauthorized read")
		return repository.NativeAdminGlobalForumPage{}, nil
	}), func(context.Context, legacy.RequestValues) (repository.NativeAdminGlobalForumFilter, error) {
		t.Fatal("unauthorized parse")
		return repository.NativeAdminGlobalForumFilter{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	binder, err := factory(context.Background(), legacy.RequestValues{}, auth.NativeAdminForumReviewRequest{Command: "check"}, authority)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := binder.BindNativeAdminForumReview(context.Background()); err == nil {
		t.Fatal("role01 admitted")
	}
}

func TestNativeAdminGlobalForumBinderRejectsEmptySummaryAndWrongFilter(t *testing.T) {
	for _, bad := range []string{"empty", "filter"} {
		events := []string{}
		authority := &globalForumBinderAuthority{role: "00", events: &events}
		factory, err := NewNativeAdminGlobalForumReviewBinderFactory(globalForumBinderStore(func(_ context.Context, f repository.NativeAdminGlobalForumFilter) (repository.NativeAdminGlobalForumPage, error) {
			if bad == "empty" {
				return repository.NativeAdminGlobalForumPage{}, nil
			}
			page := globalForumBinderPage(f)
			page.Filter.Keyword = "wrong"
			return page, nil
		}), func(context.Context, legacy.RequestValues) (repository.NativeAdminGlobalForumFilter, error) {
			return repository.NativeAdminGlobalForumFilter{Page: 1, PageSize: 15, OrderField: "id", OrderType: 1}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		binder, err := factory(context.Background(), legacy.RequestValues{}, auth.NativeAdminForumReviewRequest{Command: "check"}, authority)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := binder.BindNativeAdminForumReview(context.Background()); err == nil {
			t.Fatal("bad page accepted")
		}
	}
}
