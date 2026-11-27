package httpapp

import (
	"context"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

func TestNativeHorseMissingWholeABIStopsBeforeMemberOrSQL(t *testing.T) {
	service := &NativeHorseService{}
	request := httptest.NewRequest("GET", "/games/horse/index.html?action=del", nil)
	got, err := service.ResolveHorsePage(context.Background(), request, frontend.HorseIndex)
	if err == nil || got.Status != 0 || got.View.Index != nil || got.Terminal != nil {
		t.Fatal(got, err)
	}
	if _, err := NewNativeHorseService(*service); err == nil {
		t.Fatal("partial provider admitted")
	}
}
func TestNativeHorsePageClampPreservesZeroDALBoundary(t *testing.T) {
	first, err := nativeHorseCheckPage(0, 10, 1)
	if err != nil || first != 0 {
		t.Fatal(first, err)
	}
	display, err := nativeHorseCheckPage(0, 10, first)
	if err != nil || display != 1 {
		t.Fatal(display, err)
	}
	if _, err := nativeHorseCheckPage(1, 0, 1); err == nil {
		t.Fatal("source divide by zero repaired")
	}
}
func TestNativeHorsePagerRetainsFiltersAndNativeGETControls(t *testing.T) {
	query := url.Values{"siteid": {"1000"}, "classid": {"2"}, "touserid": {"+001000"}, "toid": {"001001"}, "towin": {"0_raw"}, "getTotal": {"12"}}
	for _, version := range []string{"1", "2", "4"} {
		source, err := nativeHorsePaginationSource(version, auth.NativeWaBaoListWindow{Size: 10, Page: 1, Total: 12}, query)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(source, `method="get"`) || !strings.Contains(source, `action="/games/horse/book_list.html"`) || !strings.Contains(source, `name="towin" value="0_raw"`) || strings.Contains(source, ".aspx") || strings.Contains(source, "<postfield") {
			t.Fatalf("native pager %q: %s", version, source)
		}
	}
}
