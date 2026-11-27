package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

func TestNativeGroupBuyNativeBackURLFiltersBeforeDecode(t *testing.T) {
	f := legacy.NativeMemberInputFilter{Manager04: true, Manager01: true}
	for _, tc := range []struct {
		raw, want string
		bad       bool
	}{
		{"myfile.aspx?siteid=1000", "/myfile.html?siteid=1000", false},
		{"/myfile.html?siteid=1000&x=%27", "/myfile.html?siteid=1000&x='", false},
		{"/myfile.html?siteid=1000&x='", "/myfile.html?siteid=1000&x=\u2019", false},
		{"https://fixture.invalid/x", "", true}, {"//fixture.invalid/x", "", true},
		{"/bbs/togroupbuy.aspx?siteid=1000", "", true}, {"/myfile.html?x=%0d%0a", "", true},
	} {
		got, err := nativeGroupBuyBackURL(f, legacy.TextFromString(tc.raw))
		if (err != nil) != tc.bad || !tc.bad && got.String() != tc.want {
			t.Fatal(tc.raw, got.String(), err)
		}
	}
}

func TestNativeGroupBuyRejectsASPXAndMissingActualDependencies(t *testing.T) {
	service := NativeGroupBuyService{}
	for _, path := range []string{"/bbs/togroupbuy.aspx", NativeGroupBuyPath} {
		if _, err := service.ResolveGroupBuyPage(context.Background(), httptest.NewRequest(http.MethodGet, "http://localhost:8080"+path, nil)); err == nil {
			t.Fatal("missing dependency/fallback accepted", path)
		}
	}
	engine := gin.New()
	if err := (NativeGroupBuyRoutes{}).RegisterNativeRoutes(engine); err == nil || len(engine.Routes()) != 0 {
		t.Fatal("placeholder route was registered", err)
	}
}
