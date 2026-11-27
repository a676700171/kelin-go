package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkClassTotalNativeCountIgnoresRequestTotal(t *testing.T) {
	x := legacy.TextFromString
	var names []string
	request := nativeWAPLinkCountRequestValue(func(name legacy.Text) (legacy.Text, error) {
		names = append(names, name.String())
		return x("retained"), nil
	})
	for _, name := range []string{"getTotal", "gettotal", "GETTOTAL"} {
		if value, err := request(x(name)); len(value) != 0 || err != nil {
			t.Fatalf("%s: %v, %v", name, value, err)
		}
	}
	if value, err := request(x("page")); value.String() != "retained" || err != nil {
		t.Fatalf("another parameter changed: %v, %v", value, err)
	}
	if len(names) != 1 || names[0] != "page" {
		t.Fatalf("request totals reached the input provider: %v", names)
	}
}

func TestWAPLinkClassTotalNativeFilteredAndSyntheticAreReadOnly(t *testing.T) {
	x := legacy.TextFromString
	ctx := context.Background()
	var f LegacyFlow
	for _, tc := range []struct {
		name, column, key, hidden, destination string
		superAdmin                             bool
	}{
		{name: "ordinary root is synthetic", column: "0"},
		{name: "super admin root is synthetic", column: "0", destination: "1000", superAdmin: true},
		{name: "keyword result", column: "27", key: "needle"},
		{name: "visibility filter", column: "27", hidden: "0"},
		{name: "super admin all sites", column: "27", destination: "0", superAdmin: true},
		{name: "super admin other site", column: "27", destination: "2000", superAdmin: true},
		{name: "super admin unspecified destination", column: "27", superAdmin: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := f.refreshNativeWAPLinkClassTotal(ctx, nil, x("1000"), x(tc.column), x(tc.key), x(tc.hidden), x(tc.destination), tc.superAdmin); err != nil {
				t.Fatalf("must not consult the unavailable write owner: %v", err)
			}
		})
	}
	if err := f.refreshNativeWAPLinkClassTotal(ctx, nil, x("1000"), x("27"), x(""), x(""), x("1000"), true); !errors.Is(err, auth.ErrWAPClassTotalPending) {
		t.Fatalf("same-site refresh still requires the resolved frame: %v", err)
	}
	frame := auth.NewWAPLinkAdminListState(x("fixture")).WAPLoadBodyState
	frame.SiteID, frame.ClassID = x("1000"), x("27")
	frame.Class = &auth.WAPClassModel{UserID: 2000, ClassID: 27, TypeID: 6, TypePath: x("link/index.aspx")}
	if err := f.refreshNativeWAPLinkClassTotal(ctx, frame, frame.SiteID, frame.ClassID, x(""), x(""), nil, false); !errors.Is(err, auth.ErrWAPClassTotalPending) {
		t.Fatalf("class from a different site reached the write owner: %v", err)
	}
}

func TestWAPLinkClassTotalNativeUsesPageTrimSemantics(t *testing.T) {
	x := legacy.TextFromString
	f := LegacyFlow{}
	ctx := context.Background()
	for _, tc := range []struct {
		name, key, hidden string
		superAdmin        bool
		want              error
	}{
		{name: "ordinary key spaces are no search", key: " \t ", want: auth.ErrWAPClassTotalPending},
		{name: "ordinary state spaces are no filter", hidden: "\r\n", want: auth.ErrWAPClassTotalPending},
		{name: "super key spaces are no search", key: " \t ", superAdmin: true, want: auth.ErrWAPClassTotalPending},
		{name: "super state spaces are no filter", hidden: "\r\n", superAdmin: true, want: auth.ErrWAPClassTotalPending},
		{name: "uncaptured Unicode trim fails closed", key: "\u200b", want: auth.ErrWAPLinkPending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := f.refreshNativeWAPLinkClassTotal(ctx, nil, x("1000"), x("27"), x(tc.key), x(tc.hidden), x("1000"), tc.superAdmin)
			if !errors.Is(got, tc.want) {
				t.Fatalf("unexpected trim/qualification result: %v", got)
			}
		})
	}
}

func TestWAPLinkClassTotalNativeEmptyFirstPageUsesDatabaseCount(t *testing.T) {
	x := legacy.TextFromString
	for _, superAdmin := range []bool{false, true} {
		name := "ordinary"
		if superAdmin {
			name = "super-admin"
		}
		t.Run(name, func(t *testing.T) {
			owner := new(int)
			resolve := func(legacy.Text) (any, error) { return owner, nil }
			request := nativeWAPLinkCountRequestValue(func(key legacy.Text) (legacy.Text, error) {
				switch key.String() {
				case "getTotal":
					t.Fatal("request count not suppressed")
				case "page":
					return x("1"), nil
				case "tositeid":
					return x("1000"), nil
				}
				return x(""), nil
			})
			counts, lists := 0, 0
			count := func(bll any, _ legacy.Text) (int32, error) {
				if bll != owner {
					t.Fatal("count did not use saved owner")
				}
				counts++
				return 0, nil
			}
			list := func(bll any, _, page int64, _, _, _ legacy.Text, total int64, _ int32) ([]*auth.WAPLinkModel, error) {
				if bll != owner || page != 0 || total != 0 {
					t.Fatalf("empty first page = %d, total = %d", page, total)
				}
				lists++
				return nil, nil
			}
			setTotal := func(_, _ legacy.Text, _ int64) error {
				t.Fatal("empty first page must not invoke class-total write")
				return nil
			}
			siteSize := func(any, string) (int64, error) { return 10, nil }
			check := func(legacy.Text, int64) error { return nil }
			class := &auth.WAPClassModel{ClassID: 27, Name: x("fixture"), Total: 42}
			s := auth.NewWAPLinkAdminListState(x("fixture"))
			s.SiteID, s.ClassID, s.Class, s.Site = x("1000"), x("27"), class, &auth.WAPUserModel{}
			var err error
			if superAdmin {
				s00 := auth.NewWAPLinkAdminList00State(x("fixture"))
				s00.WAPLoadBodyState = s.WAPLoadBodyState
				err = auth.ShowWAPLinkAdminList00(s00, auth.WAPLinkAdminList00PageSteps{
					RequestValue: request, NewLink: resolve, GetListCount: count, ListVo: list, SetTotal: setTotal,
					SiteNumber: siteSize, CheckFunction: check,
				})
			} else {
				err = auth.ShowWAPLinkAdminList(s, auth.WAPLinkAdminListPageSteps{
					RequestValue: request, NewLink: resolve, GetListCount: count, ListVo: list, SetTotal: setTotal,
					SiteNumber: siteSize, CheckFunction: check,
				})
			}
			if err != nil || counts != 1 || lists != 1 || class.Total != 42 {
				t.Fatalf("empty page execution: count=%d list=%d class total=%d err=%v", counts, lists, class.Total, err)
			}
		})
	}
}
