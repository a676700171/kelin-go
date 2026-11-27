package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeGroupReturnIntegrationStore struct {
	t     *testing.T
	reads []string
}

func (f *nativeGroupReturnIntegrationStore) GroupInfoCards(ctx context.Context, site int64) (*auth.WAPSmallTypeList, error) {
	if ctx == nil || site != 1000 {
		f.t.Fatal("return cards lost actual site scope")
	}
	f.reads = append(f.reads, "cards")
	rows := []*auth.WAPSmallTypeModel{}
	for index, id := range []int64{102, 104, 105, 106} {
		rows = append(rows, &auth.WAPSmallTypeModel{ID: id, SiteID: site, Rank: []int64{5, 8, 12, 15}[index], SubclassName: legacy.TextFromString("stored_20_30")})
	}
	return &auth.WAPSmallTypeList{Rows: rows}, nil
}

func (f *nativeGroupReturnIntegrationStore) GroupInfoContactDataset(ctx context.Context, site int64, command legacy.Text) (*auth.WAPCardIDDataset, error) {
	if ctx == nil || site != 1000 || !strings.Contains(command.String(), "id in (0,102,0)") {
		f.t.Fatal("actual version35 contacts query changed", command.String())
	}
	f.reads = append(f.reads, "contacts")
	return auth.NewWAPCardIDDataset([]*auth.WAPCardIDRow{{Cells: map[string]any{"subclassName": &auth.WAPCountString{Value: legacy.TextFromString("stored contact")}}}}), nil
}

func nativeGroupReturnIntegrationRequest(t *testing.T, method string, member bool) *http.Request {
	t.Helper()
	r := nativeGroupBuyIntegrationRequest(t, method, member, "102", "synthetic-password")
	r.URL.Path = NativeGroupInfoPath
	return r
}

func TestNativeGroupReturnServiceRealPagesAnonymousReadAddsNoVisit(t *testing.T) {
	for _, member := range []bool{false, true} {
		service, profile, payment := nativeGroupBuyIntegrationFixture(t)
		parts := strings.Split(profile.envelope.site.Version, "|")
		parts[35] = "0_102"
		profile.envelope.site.Version = strings.Join(parts, "|")
		storage := &nativeGroupReturnIntegrationStore{t: t}
		info := NativeGroupInfoService{Pages: service.Pages, Sessions: service.Sessions, Storage: storage, Expiry: service.Expiry}
		result, err := info.ResolveGroupInfoPage(context.Background(), nativeGroupReturnIntegrationRequest(t, http.MethodGet, member))
		if err != nil || result.Status != http.StatusOK || len(result.View.Rows) != 4 || result.View.DefaultContactCount != 1 || !reflect.DeepEqual(result.View.ContactNames, []string{"stored contact"}) || !reflect.DeepEqual(storage.reads, []string{"cards", "contacts"}) || len(payment.trace) != 0 {
			t.Fatal("return leaf read or original anonymous/no-Visit behavior changed", result, err, storage.reads, payment.trace)
		}
		for _, row := range result.View.Rows {
			u, err := url.Parse(row.PurchaseURL)
			if err != nil || u.Path != NativeGroupBuyPath || u.Query().Get("siteid") != "1000" || row.MoneyRate != "20" || row.ExperienceRate != "30" {
				t.Fatal("return original rate/purchase link changed", row)
			}
		}
		if !member && profile.profileReads != 0 || member && profile.profileReads != 1 {
			t.Fatal("return bypassed anonymous/member page admission", profile.profileReads)
		}
	}
}

func TestNativeGroupReturnRegistrarRealGETPOSTWithoutLoginRedirectOrVisit(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		service, _, payment := nativeGroupBuyIntegrationFixture(t)
		storage := &nativeGroupReturnIntegrationStore{t: t}
		info := NativeGroupInfoService{Pages: service.Pages, Sessions: service.Sessions, Storage: storage, Expiry: service.Expiry}
		rendered := 0
		routes := NativeGroupInfoRoutes{Service: info, Render: func(_ context.Context, view NativeGroupInfoPageView) ([]byte, error) {
			rendered++
			if len(view.Rows) != 4 {
				t.Fatal("renderer did not receive actual return cards")
			}
			return []byte("<p>ordinary-test-return-render-witness</p>"), nil
		}}
		engine := gin.New()
		if err := routes.RegisterNativeRoutes(engine); err != nil {
			t.Fatal(err)
		}
		if len(engine.Routes()) != 2 {
			t.Fatal("real return GET/POST pair missing")
		}
		out := httptest.NewRecorder()
		engine.ServeHTTP(out, nativeGroupReturnIntegrationRequest(t, method, false))
		if out.Code != http.StatusOK || out.Header().Get("Location") != "" || out.Header().Get("Cache-Control") != "no-store" || rendered != 1 || len(payment.trace) != 0 || !reflect.DeepEqual(storage.reads, []string{"cards"}) {
			t.Fatal("anonymous return registrar changed status or added Visit/payment", out.Code, rendered, storage.reads, payment.trace)
		}
	}
}

func TestNativeGroupPurchaseSuccessThenReturnReadDoesNotRepeatPayment(t *testing.T) {
	service, _, payment := nativeGroupBuyIntegrationFixture(t)
	purchase, err := service.ResolveGroupBuyPage(context.Background(), nativeGroupBuyIntegrationRequest(t, http.MethodPost, true, "104", "synthetic-password"))
	if err != nil || purchase.View.Info != "OK" || len(purchase.View.Receipts) != 2 {
		t.Fatal("prerequisite real purchase service failed", purchase, err)
	}
	before := append([]string(nil), payment.trace...)
	storage := &nativeGroupReturnIntegrationStore{t: t}
	info := NativeGroupInfoService{Pages: service.Pages, Sessions: service.Sessions, Storage: storage, Expiry: service.Expiry}
	returned, err := info.ResolveGroupInfoPage(context.Background(), nativeGroupReturnIntegrationRequest(t, http.MethodGet, true))
	if err != nil || returned.Status != http.StatusOK || len(returned.View.Rows) != 4 || !reflect.DeepEqual(payment.trace, before) || !reflect.DeepEqual(storage.reads, []string{"cards"}) {
		t.Fatal("return read retried purchase or added Visit", returned, err, payment.trace, before)
	}
}

func TestNativeGroupPurchaseModuleDescriptorDispatchIsNarrow(t *testing.T) {
	for _, raw := range []string{"/bbs/togroupbuy.aspx?siteid=1000&classid=0&toid=102", "bbs/toGroupBuy.aspx", "/bbs/togroupbuy.html"} {
		if path, owned := nativeHomepageModulePath(raw); !owned || path != NativeGroupBuyPath {
			t.Fatal("stored purchase never reaches actual main module owner", raw, path, owned)
		}
	}
	for _, raw := range []string{"/bbs/togroupinfo.aspx", "/bbs/togroupbuy.aspx#fragment", "/bbs/%74ogroupbuy.aspx", "https://foreign.invalid/bbs/togroupbuy.aspx"} {
		if _, owned := nativeHomepageModulePath(raw); owned {
			t.Fatal("unrelated or invalid descriptor admitted", raw)
		}
	}
}
