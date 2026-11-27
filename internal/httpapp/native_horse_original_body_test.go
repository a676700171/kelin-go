package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
)

// Synthetic converted content exercises private lease ownership only. It does
// not execute or attest original ToWML, SQL, admission or installed resources.
func nativeHorseLeaseFixture(s *NativeHorseService, kind frontend.HorsePageKind) (*http.Request, *nativeHorseConversionLease) {
	r := httptest.NewRequest(http.MethodGet, nativeHorsePath(kind)+"?siteid=1000&classid=2", nil)
	lease := &nativeHorseConversionLease{owner: s, request: r, method: r.Method, requestURL: r.URL.String(), active: true, resolved: true, conversionAttempted: true, kind: kind, raw: "original whole raw", page: frontend.PageContext{SiteID: "1000", ClassID: "2", SiteName: "Horse", Lang: "0", Stylesheets: []string{}, InlineCSS: nil}, converted: &frontend.HomepageContent{Template: "synthetic converted", Values: map[string]string{"value": "owned"}, Lists: map[string][]frontend.HomepageItem{"nil": nil, "empty": {}}}}
	lease.context = context.WithValue(r.Context(), nativeHorseLeaseKey{}, lease)
	*r = *r.WithContext(lease.context)
	return r, lease
}
func TestNativeHorseWholeClaimExactlyOnceAndOwnedResult(t *testing.T) {
	service := &NativeHorseService{}
	r, lease := nativeHorseLeaseFixture(service, frontend.HorseIndex)
	original := lease.converted
	content, err := service.ConvertHorseWholeBody(r.Context(), frontend.HorseIndex, nativeHorseCloneContext(lease.page), lease.raw)
	if err != nil || content == nil {
		t.Fatal(err)
	}
	content.Values["value"] = "changed"
	if original.Values["value"] != "owned" || content.Lists["nil"] != nil || content.Lists["empty"] == nil {
		t.Fatal("lease content aliases or loses null shape")
	}
	if _, err = service.ConvertHorseWholeBody(r.Context(), frontend.HorseIndex, frontend.PageContext{}, "original whole raw"); err == nil {
		t.Fatal("second claim accepted")
	}
}
func TestNativeHorseWholeRejectsAllContextKindRawAndLeaseMismatches(t *testing.T) {
	service := &NativeHorseService{}
	r, lease := nativeHorseLeaseFixture(service, frontend.HorseBets)
	page := nativeHorseCloneContext(lease.page)
	page.InlineCSS = []string{}
	for _, input := range []struct {
		ctx  context.Context
		kind frontend.HorsePageKind
		page frontend.PageContext
		raw  string
	}{{r.Context(), frontend.HorseHistory, lease.page, lease.raw}, {r.Context(), lease.kind, lease.page, "other raw"}, {r.Context(), lease.kind, page, lease.raw}, {context.Background(), lease.kind, lease.page, lease.raw}} {
		if _, err := service.ConvertHorseWholeBody(input.ctx, input.kind, input.page, input.raw); err == nil {
			t.Fatal("mismatch accepted", input.kind)
		}
	}
	if lease.claimed {
		t.Fatal("rejected request consumed legitimate claim")
	}
	if _, err := service.ConvertHorseWholeBody(r.Context(), lease.kind, nativeHorseCloneContext(lease.page), lease.raw); err != nil {
		t.Fatal(err)
	}
}
func TestNativeHorseWholeRejectsRequestMutationAndExpiredLease(t *testing.T) {
	service := &NativeHorseService{}
	r, lease := nativeHorseLeaseFixture(service, frontend.HorseInfo)
	r.Method = http.MethodPost
	if _, err := service.ConvertHorseWholeBody(r.Context(), lease.kind, lease.page, lease.raw); err == nil {
		t.Fatal("mutated request accepted")
	}
	r.Method = http.MethodGet
	lease.active = false
	if _, err := service.ConvertHorseWholeBody(r.Context(), lease.kind, lease.page, lease.raw); err == nil {
		t.Fatal("expired request accepted")
	}
}
func TestNativeHorseLeaseMiddlewarePreservesPointerContextAndCloses(t *testing.T) {
	service := &NativeHorseService{}
	engine := gin.New()
	request := httptest.NewRequest(http.MethodGet, nativeHorsePath(frontend.HorseIndex), nil)
	var seen context.Context
	engine.GET(nativeHorsePath(frontend.HorseIndex), service.HorseRequestLeaseMiddleware(), func(c *gin.Context) {
		if c.Request != request {
			t.Fatal("request pointer changed")
		}
		seen = c.Request.Context()
		if err := service.beginHorseResolve(seen, c.Request, frontend.HorseIndex); err != nil {
			t.Fatal(err)
		}
		if err := service.beginHorseResolve(seen, c.Request, frontend.HorseIndex); err == nil {
			t.Fatal("repeated Resolve accepted")
		}
		c.Status(http.StatusNoContent)
	})
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	if seen == nil || recorder.Code != http.StatusNoContent {
		t.Fatal(recorder.Code)
	}
	lease := seen.Value(nativeHorseLeaseKey{}).(*nativeHorseConversionLease)
	if lease.active || lease.converted != nil {
		t.Fatal("lease retained after original response")
	}
}
func TestNativeHorseMissingLeaseRejectsBeforeMemberAndSQL(t *testing.T) {
	service := &NativeHorseService{WholeBody: &NativeGamesPagePresentation{}}
	request := httptest.NewRequest(http.MethodGet, nativeHorsePath(frontend.HorseHistory), nil)
	if _, err := service.ResolveHorsePage(request.Context(), request, frontend.HorseHistory); err == nil {
		t.Fatal("unleased destructive source accepted")
	}
}
func TestNativeHorseWholeRawCapturesPreserveNullAndSelfExclusion(t *testing.T) {
	for _, rows := range [][]frontend.HorseBetRow{nil, {}, {{UserID: "1000"}, {UserID: "1001"}}} {
		v := frontend.HorsePageView{Kind: frontend.HorseBets, UserID: "1000", Bets: &frontend.HorseBetsPage{Rows: rows}}
		raw := map[string]string{}
		if len(rows) > 1 {
			raw["bet-name-1"] = "original nickname"
		}
		capture, err := nativeHorseCaptureWhole(v, raw)
		if err != nil {
			t.Fatal(err)
		}
		if (capture.Bets.Nicknames == nil) != (rows == nil) || len(capture.Bets.Nicknames) != len(rows) {
			t.Fatal("null/count shape changed")
		}
		if len(rows) > 1 {
			if capture.Bets.Nicknames[0] != nil || capture.Bets.Nicknames[1] == nil || *capture.Bets.Nicknames[1] != "original nickname" {
				t.Fatal(capture)
			}
			raw["bet-name-0"] = "not emitted"
			if _, err = nativeHorseCaptureWhole(v, raw); err == nil {
				t.Fatal("self nickname fabricated")
			}
		}
	}
}
func TestNativeHorseWholeContextCloneRetainsAllEmptyAndNilShapes(t *testing.T) {
	source := frontend.PageContext{Stylesheets: []string{}, InlineCSS: nil, Breadcrumbs: []frontend.NativeBreadcrumbItem{}, Header: &frontend.NativeHeaderPresentation{}, Footer: &frontend.NativeFooterPresentation{}}
	owned := nativeHorseCloneContext(source)
	if !reflect.DeepEqual(source, owned) || owned.Header == source.Header || owned.Footer == source.Footer {
		t.Fatal("context not complete owned clone")
	}
	owned.Stylesheets = append(owned.Stylesheets, "new.css")
	if len(source.Stylesheets) != 0 {
		t.Fatal("source slice aliased")
	}
}
func TestNativeHorseDirectAndTerminalCannotClaimWhole(t *testing.T) {
	service := &NativeHorseService{}
	for _, kind := range []frontend.HorsePageKind{frontend.HorseDoit, frontend.HorseConfig} {
		r, lease := nativeHorseLeaseFixture(service, kind)
		lease.conversionAttempted = false
		lease.converted = nil
		if _, err := service.ConvertHorseWholeBody(r.Context(), kind, lease.page, lease.raw); err == nil {
			t.Fatal("direct page called whole")
		}
	}
}
