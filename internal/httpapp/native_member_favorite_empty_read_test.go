package httpapp

import (
	"context"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeFavoriteEmptyReadStore struct {
	*nativeRelationsServiceTestStore
	rows  []*auth.WAPFavoriteDetail
	query auth.WAPFavoritesListQuery
	trace []string
}

func (s *nativeFavoriteEmptyReadStore) FavoriteCount(_ context.Context, owner *auth.NativeMemberRelationOwner, where legacy.Text) (int32, error) {
	site, user, err := owner.IDs()
	if err != nil || site != 1000 || user != 1001 || where.String() != " siteid = 1000 and userid=1001" {
		return 0, auth.ErrNativeMemberRelations
	}
	s.trace = append(s.trace, "count")
	return 0, nil
}

func (s *nativeFavoriteEmptyReadStore) Favorites(_ context.Context, owner *auth.NativeMemberRelationOwner, q auth.WAPFavoritesListQuery) ([]*auth.WAPFavoriteDetail, error) {
	site, user, err := owner.IDs()
	if err != nil || site != 1000 || user != 1001 {
		return nil, auth.ErrNativeMemberRelations
	}
	s.trace = append(s.trace, "list")
	s.query = q
	return s.rows, nil
}

// This is the desired real-service behavior, not an assertion that the current
// presentation error is acceptable. The baseline failure must remain visible.
func TestNativeFavoriteConfirmedEmptyListPreservesOriginalZeroPage(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []*auth.WAPFavoriteDetail
	}{{"null", nil}, {"empty", []*auth.WAPFavoriteDetail{}}} {
		t.Run(tc.name, func(t *testing.T) {
			service, base, _ := nativeRelationsServiceFixture(t)
			store := &nativeFavoriteEmptyReadStore{nativeRelationsServiceTestStore: base, rows: tc.rows}
			service.Storage = store
			request, _ := nativePageRequest(t, "/bbs/favlist.html", true, "&action=class&favtypeid=0")
			result, err := service.LoadMemberFavoritePage(context.Background(), request, frontend.MemberFavoriteList)
			if !reflect.DeepEqual(store.trace, []string{"count", "list"}) || store.query.TotalCount != 0 ||
				store.query.PageIndex != 0 || store.query.PageSize != 20 {
				t.Fatalf("original Count/CheckCurrpage/List sequence changed: trace=%v query=%+v err=%v", store.trace, store.query, err)
			}
			if err != nil {
				t.Fatalf("confirmed empty original favorite LIST must render, not become unavailable: %v; cause=%v", err, unwrapNativeFavoriteReadError(err))
			}
			if result.Status != 200 || result.View.OriginalPage != "0" || result.View.RowsNull != (tc.rows == nil) ||
				len(result.View.Items) != 0 || result.View.TopPager != nil || result.View.BottomPager != nil || result.View.Receipt != nil {
				t.Fatalf("empty source page/null distinction or read-only result was rewritten: %+v", result)
			}
			if err := frontend.ValidateMemberFavoriteView(result.View); err != nil {
				t.Fatalf("actual produced empty favorite view cannot render: %v", err)
			}
		})
	}
}

func unwrapNativeFavoriteReadError(err error) error {
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return wrapped.Unwrap()
	}
	return err
}
