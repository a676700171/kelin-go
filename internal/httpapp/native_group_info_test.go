package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeGroupInfoTestStore struct {
	source legacy.Text
	empty  bool
}

func (s *nativeGroupInfoTestStore) GroupInfoCards(context.Context, int64) (*auth.WAPSmallTypeList, error) {
	return &auth.WAPSmallTypeList{Rows: []*auth.WAPSmallTypeModel{}}, nil
}
func (s *nativeGroupInfoTestStore) GroupInfoContactDataset(_ context.Context, _ int64, source legacy.Text) (*auth.WAPCardIDDataset, error) {
	s.source = source
	rows := []*auth.WAPCardIDRow{}
	if !s.empty {
		rows = append(rows, &auth.WAPCardIDRow{Cells: map[string]any{"subclassName": &auth.WAPCountString{Value: legacy.TextFromString("stored group")}}})
	}
	return auth.NewWAPCardIDDataset(rows), nil
}

func TestNativeGroupInfoLatestContactUnderscoresOrdinaryAndEmptyFallback(t *testing.T) {
	for _, empty := range []bool{false, true} {
		store := &nativeGroupInfoTestStore{empty: empty}
		names, ordinary, space, err := nativeGroupInfoContactNames(context.Background(), store, 1000, legacy.TextFromString("0_102|bad|0"), legacy.TextFromString("0"))
		if err != nil || space != empty || !strings.Contains(store.source.String(), "id in (0,102,0,0)") {
			t.Fatal(names, ordinary, space, err, store.source.String())
		}
		if !empty && (ordinary != 2 || len(names) != 1 || names[0] != "stored group") || empty && (ordinary != 0 || len(names) != 0) {
			t.Fatal("latest ordinary/fallback behavior changed", names, ordinary, space)
		}
	}
}

func TestNativeGroupInfoOriginalRateFieldsAndVersionSIDLinks(t *testing.T) {
	context := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "synthetic-sid"}
	model := &auth.WAPSmallTypeModel{ID: 104, Rank: 8, SubclassName: legacy.TextFromString("stored_10_5")}
	for _, ver := range []string{"1", "2"} {
		row := nativeGroupInfoRow(model, context, ver)
		purchase, err := url.Parse(row.PurchaseURL)
		if err != nil {
			t.Fatal(err)
		}
		permission, err := url.Parse(row.PermissionURL)
		if err != nil {
			t.Fatal(err)
		}
		if row.Name != "stored_10_5" || row.MoneyRate != "10" || row.ExperienceRate != "5" || row.Price != 8 || purchase.Path != NativeGroupBuyPath || purchase.Query().Get("toid") != "104" || permission.Path != "/bbs/togroupview.html" || permission.Query().Get("sid") != "" {
			t.Fatal(row)
		}
		if (purchase.Query().Get("sid") == context.SID) != (ver == "1") {
			t.Fatal("original version-specific purchase SID changed", row)
		}
	}
}

func TestNativeGroupInfoRequiresRealNativeDependenciesAndRenderer(t *testing.T) {
	for _, path := range []string{NativeGroupInfoPath, "/bbs/togroupinfo.aspx"} {
		if _, err := (NativeGroupInfoService{}).ResolveGroupInfoPage(context.Background(), httptest.NewRequest(http.MethodGet, "http://localhost:8080"+path, nil)); err == nil {
			t.Fatal("missing read service/fallback accepted", path)
		}
	}
	engine := gin.New()
	if err := (NativeGroupInfoRoutes{}).RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 0 {
		t.Fatal("unbound group info placeholder registered", err)
	}
}
