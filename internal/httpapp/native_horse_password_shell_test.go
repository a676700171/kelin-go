package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Synthetic steps exercise the actual complete ToWAPWML orchestration and
// production native projection/claim. They do not attest real SQL or ToWML
// source equivalence. Production never receives these fixture callbacks.
func nativeHorsePasswordFixture(version string) (*NativeHorseService, *http.Request, *nativeHorseConversionLease, NativeWaBaoRequest, frontend.HorseTerminalView, *auth.WAPWMLContext, *int) {
	x := legacy.TextFromString
	engine := gin.New()
	engine.POST(nativeHorsePath(frontend.HorseConfig), func(*gin.Context) {})
	engine.GET("/wapindex.html", func(*gin.Context) {})
	s := &NativeHorseService{Bindings: NativeWaBaoBindings{Engine: engine}}
	r := httptest.NewRequest(http.MethodGet, nativeHorsePath(frontend.HorseConfig)+"?siteid=1000&classid=2", nil)
	lease := &nativeHorseConversionLease{owner: s, request: r, method: r.Method, requestURL: r.URL.String(), active: true, resolved: true, kind: frontend.HorseConfig}
	lease.context = context.WithValue(r.Context(), nativeHorseLeaseKey{}, lease)
	*r = *r.WithContext(lease.context)
	page := frontend.PageContext{SiteID: "1000", ClassID: "2", SiteName: "Horse fixture", Lang: "0", Stylesheets: []string{}, InlineCSS: nil, Breadcrumbs: []frontend.NativeBreadcrumbItem{}}
	v := frontend.HorseTerminalView{PageContext: page, Page: frontend.HorseConfig, Kind: frontend.HorseTerminalPassword, SourceVersion: version, Content: &frontend.HomepageContent{Template: `{{.Values.tip}}`, Values: map[string]string{"tip": "UNCONVERTED-TIP-LEDGER"}}, Password: &frontend.HorsePasswordForm{ActionURL: nativeHorsePath(frontend.HorseConfig), ClientIP: "127.0.0.1", QueryFields: []frontend.NativeHiddenField{{Name: "siteid", Value: "1000"}, {Name: "classid", Value: "2"}, {Name: "action", Value: "gomod"}}}, TerminalConfirmed: true, OriginalPresentationConfirmed: true, Home: frontend.HorseLink{HorseBinding: frontend.HorseBinding{Bound: true}, URL: "/wapindex.html?siteid=1000"}}
	w := &auth.WAPWMLContext{Ver: x(version), Lang: x("0"), DefaultLang: x("0"), SiteID: x("1000"), ClassID: x("2"), SID: x(""), HTTPStart: x("/"), URL: x(r.URL.RequestURI()), Timer: x("")}
	p := NativeWaBaoRequest{Context: nativeHorseCloneContext(page), Actor: auth.NativeWaBaoActor{SiteID: 1000, UserID: 1001, Nickname: "fixture"}, Version: version, resolved: &nativeMemberResolvedPage{context: nativeHorseCloneContext(page)}}
	calls := new(int)
	return s, r, lease, p, v, w, calls
}

func nativeHorsePasswordFixtureSteps(calls *int) auth.WAPToWMLSteps {
	identity := func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		return append(legacy.Text{}, value...), nil
	}
	return auth.WAPToWMLSteps{
		StartIntercept: func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
			(*calls)++
			if !strings.Contains(value.String(), "<html>") || !strings.Contains(value.String(), "WHOLE-SHELL-RAW") {
				return nil, errors.New("fixture did not receive complete filled shell")
			}
			return value.Replace("WHOLE-SHELL-RAW", "ACTUALLY-CONVERTED-SHELL").Replace("RAW-TIP", "ACTUALLY-CONVERTED-TIP"), nil
		},
		GetCodeWEB: identity, GetAllMid: func(input auth.WAPMidInput) (legacy.Text, error) { return append(legacy.Text{}, input.Source...), nil }, Extend: identity, UBB: identity,
		Simplify: func(value legacy.Text) (legacy.Text, error) { return value, nil }, Traditional: func(value legacy.Text) (legacy.Text, error) { return value, nil },
		IndexOf: func(value, needle legacy.Text) (int, error) {
			return strings.Index(value.String(), needle.String()), nil
		},
	}
}

func nativeHorsePasswordFixtureSource(v frontend.HorseTerminalView, w *auth.WAPWMLContext) (string, error) {
	raw, _, e := nativeHorsePasswordFixtureSourceWithRefresh(v, w)
	return raw, e
}

func nativeHorsePasswordFixtureSourceWithRefresh(v frontend.HorseTerminalView, w *auth.WAPWMLContext) (string, string, error) {
	x := legacy.TextFromString
	model := &auth.WAPWebTemplateModel{SiteID: 1000, ClassID: 2, Config3View: x(`<html><head><title>original</title><meta name="description" content="WHOLE-SHELL-RAW"><script>window.horseHeadFixture=1;</script></head><body class="original-custom-body">`), HTML3View: x(`<div class="whole-shell">WHOLE-SHELL-RAW[view]<script>window.horseBodyFixture=1;</script></div></body></html>`), Config4View: x(`<html><head><title>original4</title><meta name="description" content="WHOLE-SHELL-RAW"><script>window.horseHeadFixture=1;</script></head><body class="original-custom-body4">`), HTML4View: x(`<section class="whole-shell4">WHOLE-SHELL-RAW[view]<script>window.horseBodyFixture=1;</script></section></body></html>`)}
	return nativeHorsePasswordRaw(model, x(`<style>.whole-shell{padding:1px}</style>`), w, v, "RAW-TIP", func(value, needle legacy.Text) (int, error) {
		return strings.Index(value.String(), needle.String()), nil
	}, func(value, prefix legacy.Text) (bool, error) {
		return strings.HasPrefix(value.String(), prefix.String()), nil
	})
}

func nativeHorsePasswordPrepared(t *testing.T, version string) (*NativeHorseService, *http.Request, *nativeHorseConversionLease, frontend.HorseTerminalView, *int) {
	t.Helper()
	s, r, lease, p, v, w, calls := nativeHorsePasswordFixture(version)
	raw, e := nativeHorsePasswordFixtureSource(v, w)
	if e != nil {
		t.Fatal(e)
	}
	v.CustomPasswordShell = &frontend.HorsePasswordShellSource{SourceConfirmed: true, RawInput: raw}
	prepared, e := s.prepareHorsePasswordDocument(r.Context(), r, p, v, w, nativeHorsePasswordFixtureSteps(calls), "")
	if e != nil {
		t.Fatal("capable original-lease positive baseline", e)
	}
	if *calls != 1 || lease.passwordDocument == nil || lease.passwordDocument.RefreshContent != "" || lease.converted != nil || lease.claimed {
		t.Fatal("complete preparation did not retain exactly one exclusive document")
	}
	return s, r, lease, prepared, calls
}

func TestNativeHorsePasswordWholePreparationAndActualRendererClaimOnce(t *testing.T) {
	for _, version := range []string{"3", "4"} {
		t.Run(version, func(t *testing.T) {
			s, r, lease, v, calls := nativeHorsePasswordPrepared(t, version)
			var out bytes.Buffer
			if e := frontend.RenderHorseTerminalWithShell(&out, r.Context(), v, s); e != nil {
				t.Fatal(e)
			}
			body := out.String()
			for _, want := range []string{"ACTUALLY-CONVERTED-SHELL", "ACTUALLY-CONVERTED-TIP", "original-custom-body", "whole-shell", "needpassword", "window.horseHeadFixture=1;", "window.horseBodyFixture=1;", "name=\"description\""} {
				if !strings.Contains(body, want) {
					t.Fatal("entire converted custom document missing", want)
				}
			}
			if strings.Contains(body, "WHOLE-SHELL-RAW") || strings.Contains(body, "RAW-TIP") || strings.Contains(body, "UNCONVERTED-TIP-LEDGER") || strings.Contains(body, ".aspx") || *calls != 1 || !lease.claimed || lease.passwordDocument != nil || lease.raw != "" {
				t.Fatal("fallback, replay or retained prepared source")
			}
			var repeated bytes.Buffer
			if e := frontend.RenderHorseTerminalWithShell(&repeated, r.Context(), v, s); e == nil || repeated.Len() != 0 || *calls != 1 {
				t.Fatal("second claim wrote or reconverted")
			}
		})
	}
}

func TestNativeHorsePasswordRejectedClaimsDoNotConsumeCapableBaseline(t *testing.T) {
	for _, name := range []string{"raw", "kind", "context", "null-shape", "foreign-context", "method", "url", "owner"} {
		t.Run(name, func(t *testing.T) {
			s, r, lease, v, calls := nativeHorsePasswordPrepared(t, "3")
			ctx, kind, page, raw := r.Context(), v.Page, nativeHorseCloneContext(v.PageContext), v.CustomPasswordShell.RawInput
			oldMethod, oldURL := r.Method, r.URL.RawQuery
			caller := s
			switch name {
			case "raw":
				raw += " "
			case "kind":
				kind = frontend.HorseIndex
			case "context":
				page.SiteName += "different"
			case "null-shape":
				page.Breadcrumbs = nil
			case "foreign-context":
				ctx = context.WithValue(context.Background(), nativeHorseLeaseKey{}, lease)
			case "method":
				r.Method = http.MethodPost
			case "url":
				r.URL.RawQuery += "&different=1"
			case "owner":
				caller = &NativeHorseService{}
			}
			if _, e := caller.ConvertHorseCustomPasswordShell(ctx, kind, page, raw); e == nil || lease.claimed || *calls != 1 {
				t.Fatal("single-variable mismatch consumed or reconverted")
			}
			r.Method, r.URL.RawQuery = oldMethod, oldURL
			if _, e := s.ConvertHorseCustomPasswordShell(r.Context(), v.Page, nativeHorseCloneContext(v.PageContext), v.CustomPasswordShell.RawInput); e != nil || *calls != 1 {
				t.Fatal("legal claim after mismatch", e)
			}
		})
	}
}

func TestNativeHorsePasswordClaimDeepOwnershipAndEmptyShapes(t *testing.T) {
	s, r, lease, v, _ := nativeHorsePasswordPrepared(t, "3")
	lease.passwordDocument.Lists = map[string][]frontend.HomepageItem{"nil": nil, "empty": {}}
	original := lease.passwordDocument
	claimed, e := s.ConvertHorseCustomPasswordShell(r.Context(), v.Page, nativeHorseCloneContext(v.PageContext), v.CustomPasswordShell.RawInput)
	if e != nil {
		t.Fatal(e)
	}
	if claimed.Lists["nil"] != nil || claimed.Lists["empty"] == nil {
		t.Fatal("claim changed nil/empty list shape")
	}
	for key := range claimed.Values {
		claimed.Values[key] = "mutated"
		if original.Values[key] == "mutated" {
			t.Fatal("prepared values aliased")
		}
		break
	}
	claimed.Lists["empty"] = append(claimed.Lists["empty"], frontend.HomepageItem{Key: "new", Label: "new"})
	if len(original.Lists["empty"]) != 0 {
		t.Fatal("prepared list aliased")
	}
}

func TestNativeHorsePasswordExpiredCanceledAndMixedLeaseClaims(t *testing.T) {
	for _, name := range []string{"expired", "canceled", "ordinary-whole-mixed"} {
		t.Run(name, func(t *testing.T) {
			s, r, lease, v, calls := nativeHorsePasswordPrepared(t, "3")
			ctx := r.Context()
			switch name {
			case "expired":
				lease.active = false
			case "canceled":
				next, cancel := context.WithCancel(ctx)
				cancel()
				ctx = next
			case "ordinary-whole-mixed":
				lease.converted = &frontend.HomepageContent{Template: "mixed"}
			}
			if _, e := s.ConvertHorseCustomPasswordShell(ctx, v.Page, v.PageContext, v.CustomPasswordShell.RawInput); e == nil || lease.claimed || *calls != 1 {
				t.Fatal("invalid terminal lease claimed")
			}
		})
	}
}

func TestNativeHorsePasswordPreparationRejectsConvertedControlChange(t *testing.T) {
	for _, name := range []string{"form-action", "password-value", "password-readonly", "hidden-order", "missing-shell-section", "extra-form"} {
		t.Run(name, func(t *testing.T) {
			// Prove this same case's capable positive path first, before one mutation.
			_, _, _, _, _ = nativeHorsePasswordPrepared(t, "3")
			s, r, lease, p, v, w, calls := nativeHorsePasswordFixture("3")
			raw, e := nativeHorsePasswordFixtureSource(v, w)
			if e != nil {
				t.Fatal(e)
			}
			v.CustomPasswordShell = &frontend.HorsePasswordShellSource{SourceConfirmed: true, RawInput: raw}
			steps := nativeHorsePasswordFixtureSteps(calls)
			base := steps.StartIntercept
			steps.StartIntercept = func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
				value, e := base(value, w)
				if e != nil {
					return nil, e
				}
				switch name {
				case "form-action":
					value = value.Replace(`/games/horse/classconfigall.aspx`, `/games/horse/index.aspx`)
				case "password-value":
					value = value.Replace(`name="needpassword" class="txt" value=""`, `name="needpassword" class="txt" value="changed"`)
				case "password-readonly":
					value = value.Replace(`name="needpassword" class="txt"`, `name="needpassword" readonly class="txt"`)
				case "hidden-order":
					value = value.Replace(`name="siteid" value="1000"`, `name="siteid" value="2"`)
				case "missing-shell-section":
					value = value.Replace(`class="ipline"`, `class="changed-ipline"`)
				case "extra-form":
					value = value.Replace(`</body>`, `<form name="extra"></form></body>`)
				}
				return value, nil
			}
			if _, e = s.prepareHorsePasswordDocument(r.Context(), r, p, v, w, steps, ""); e == nil || lease.passwordDocument != nil || lease.claimed || *calls != 1 {
				t.Fatal("changed actual converted form published")
			}
		})
	}
}

func TestNativeHorsePasswordOriginalRawReplacesAllSlotsAndLatestTimerURL(t *testing.T) {
	_, _, _, _, v, w, _ := nativeHorsePasswordFixture("3")
	x := legacy.TextFromString
	model := &auth.WAPWebTemplateModel{Config3View: x(`<html><head></head><body>`), HTML3View: x(`[view][view]</body></html>`)}
	w.Timer = x("7")
	w.URL = x("relative.html?siteid=1000")
	raw, expected, e := nativeHorsePasswordRaw(model, x(`<style>.x{color:red}</style>`), w, v, "RAW-TIP", func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }, func(a, b legacy.Text) (bool, error) { return strings.HasPrefix(a.String(), b.String()), nil })
	if e != nil {
		t.Fatal(e)
	}
	if expected != "7;url=/relative.html?siteid=1000" || strings.Count(raw, `name="needpassword"`) != 2 || strings.Contains(raw, "[view]") || !strings.Contains(raw, `content="7;url=/relative.html?siteid=1000"`) || strings.Contains(raw, "amp;sid=") || strings.Contains(raw, `\u786e`) {
		t.Fatal("not complete original replacement/latest timer spelling")
	}
	if !strings.Contains(raw, "\u786e\u5b9a") || !strings.Contains(raw, "\u5f53\u524dIP:") {
		t.Fatal("raw source displayed literal Go escapes")
	}
}

func TestNativeHorsePasswordLeaseMiddlewareClearsWholeDocument(t *testing.T) {
	s := &NativeHorseService{}
	engine := gin.New()
	var saved *nativeHorseConversionLease
	engine.GET(nativeHorsePath(frontend.HorseConfig), s.HorseRequestLeaseMiddleware(), func(c *gin.Context) {
		saved = c.Request.Context().Value(nativeHorseLeaseKey{}).(*nativeHorseConversionLease)
		saved.raw = "private raw"
		saved.page = frontend.PageContext{SiteID: "1000"}
		saved.passwordDocument = &frontend.HorsePasswordShellDocument{Template: "private document", Values: map[string]string{"private": "value"}}
		c.Status(http.StatusNoContent)
	})
	r := httptest.NewRequest(http.MethodGet, nativeHorsePath(frontend.HorseConfig), nil)
	out := httptest.NewRecorder()
	engine.ServeHTTP(out, r)
	if saved == nil || saved.active || saved.raw != "" || saved.passwordDocument != nil || !reflect.DeepEqual(saved.page, frontend.PageContext{}) {
		t.Fatal("response retained original whole document/source")
	}
}

func TestNativeHorsePasswordRefreshABIIsExplicitlyClosedWithoutFallback(t *testing.T) {
	// A legal complete non-refresh baseline must reach actual preparation first.
	_, _, _, _, _ = nativeHorsePasswordPrepared(t, "3")
	s, r, lease, p, v, w, calls := nativeHorsePasswordFixture("3")
	raw, e := nativeHorsePasswordFixtureSource(v, w)
	if e != nil {
		t.Fatal(e)
	}
	raw = strings.Replace(raw, "</head>", `<meta http-equiv="refresh" content="7;url=/wapindex.html?siteid=1000"></head>`, 1)
	v.CustomPasswordShell = &frontend.HorsePasswordShellSource{SourceConfirmed: true, RawInput: raw}
	_, e = s.prepareHorsePasswordDocument(r.Context(), r, p, v, w, nativeHorsePasswordFixtureSteps(calls), "")
	if !errors.Is(e, errNativeHorsePasswordRefresh) || lease.passwordDocument != nil || lease.claimed || *calls != 0 {
		t.Fatal("unbound source refresh hidden, converted or fallback published", e)
	}
}

func nativeHorsePasswordRefreshPrepared(t *testing.T, version, target string, reorder bool) (*NativeHorseService, *http.Request, *nativeHorseConversionLease, frontend.HorseTerminalView, *int, string) {
	t.Helper()
	s, r, lease, p, v, w, calls := nativeHorsePasswordFixture(version)
	w.Timer = legacy.TextFromString("7")
	w.URL = legacy.TextFromString(target)
	raw, expected, e := nativeHorsePasswordFixtureSourceWithRefresh(v, w)
	if e != nil {
		t.Fatal(e)
	}
	v.CustomPasswordShell = &frontend.HorsePasswordShellSource{SourceConfirmed: true, RawInput: raw}
	steps := nativeHorsePasswordFixtureSteps(calls)
	if reorder {
		base := steps.StartIntercept
		steps.StartIntercept = func(value legacy.Text, context *auth.WAPWMLContext) (legacy.Text, error) {
			value, e := base(value, context)
			if e != nil {
				return nil, e
			}
			// Same authority, distinctive ACTUAL conversion attribute order.
			return value.Replace(`<meta http-equiv="refresh" content="`+expected+`" />`, `<meta content="`+expected+`" http-equiv="refresh" />`), nil
		}
	}
	prepared, e := s.prepareHorsePasswordDocument(r.Context(), r, p, v, w, steps, expected)
	if e != nil {
		t.Fatal("capable original Timer preparation", e)
	}
	if *calls != 1 || lease.passwordDocument == nil || lease.passwordDocument.RefreshContent != expected || lease.converted != nil || lease.claimed {
		t.Fatal("source-bound Timer document was not prepared exclusively once")
	}
	return s, r, lease, prepared, calls, expected
}

func TestNativeHorsePasswordSourceBoundRefreshActualRendererAndClaimOnce(t *testing.T) {
	for _, version := range []string{"3", "4"} {
		for _, target := range []string{"next.html?siteid=1000", "https://reference.example/next.html?siteid=1000"} {
			t.Run(version+"/"+target, func(t *testing.T) {
				s, r, lease, v, calls, expected := nativeHorsePasswordRefreshPrepared(t, version, target, true)
				original := lease.passwordDocument
				var out bytes.Buffer
				if e := frontend.RenderHorseTerminalWithShell(&out, r.Context(), v, s); e != nil {
					t.Fatal("actual frontend complete-document renderer", e)
				}
				body := out.String()
				actual := `<meta content="` + expected + `" http-equiv="refresh"/>`
				refreshAt := strings.Index(body, actual)
				scriptAt := strings.Index(body, "window.horseHeadFixture=1;")
				headEnd := strings.Index(body, "</head>")
				if refreshAt < 0 || scriptAt < 0 || scriptAt >= refreshAt || refreshAt >= headEnd || strings.Count(body, `http-equiv="refresh"`) != 1 {
					t.Fatal("actual Timer meta lost, regenerated, duplicated or moved")
				}
				for _, want := range []string{"ACTUALLY-CONVERTED-SHELL", "ACTUALLY-CONVERTED-TIP", "original-custom-body", "window.horseBodyFixture=1;", "needpassword"} {
					if !strings.Contains(body, want) {
						t.Fatal("complete converted terminal missing", want)
					}
				}
				if strings.Contains(actual, "sid=") || strings.Contains(body, "WHOLE-SHELL-RAW") || strings.Contains(body, "UNCONVERTED-TIP-LEDGER") || *calls != 1 || !lease.claimed || lease.passwordDocument != nil || original.RefreshContent != expected {
					t.Fatal("Timer rewrite, fallback, repeated conversion or clone loss")
				}
				var repeated bytes.Buffer
				if e := frontend.RenderHorseTerminalWithShell(&repeated, r.Context(), v, s); e == nil || repeated.Len() != 0 || *calls != 1 {
					t.Fatal("Timer document second claim wrote or reconverted")
				}
			})
		}
	}
}

func TestNativeHorsePasswordRefreshCloneRetainsIndependentTypedAuthority(t *testing.T) {
	s, r, lease, v, calls, expected := nativeHorsePasswordRefreshPrepared(t, "4", "next.html?siteid=1000", false)
	lease.passwordDocument.Lists = map[string][]frontend.HomepageItem{"nil": nil, "empty": {}}
	original := lease.passwordDocument
	claimed, e := s.ConvertHorseCustomPasswordShell(r.Context(), v.Page, v.PageContext, v.CustomPasswordShell.RawInput)
	if e != nil || claimed == nil || claimed.RefreshContent != expected || claimed.Lists["nil"] != nil || claimed.Lists["empty"] == nil {
		t.Fatal("typed Timer claim or nil/empty clone shape changed", e)
	}
	claimed.RefreshContent = "changed"
	claimed.Lists["empty"] = append(claimed.Lists["empty"], frontend.HomepageItem{Key: "new", Label: "new"})
	if original.RefreshContent != expected || len(original.Lists["empty"]) != 0 || *calls != 1 || lease.passwordDocument != nil {
		t.Fatal("claimed Timer authority aliased or private document retained")
	}
}

func nativeHorsePasswordRefreshMutation(source, meta, expected, name string) string {
	switch name {
	case "missing":
		return strings.Replace(source, meta, "", 1)
	case "duplicate":
		return strings.Replace(source, meta, meta+meta, 1)
	case "timer":
		return strings.Replace(source, expected, strings.Replace(expected, "7;url=", "2;url=", 1), 1)
	case "target":
		return strings.Replace(source, expected, "7;url=/different.html?siteid=1000", 1)
	case "sid-append":
		return strings.Replace(source, expected, expected+"&sid=forged", 1)
	case "extra-attribute":
		return strings.Replace(source, meta, strings.Replace(meta, "<meta ", `<meta onclick="changed" `, 1), 1)
	case "duplicate-attribute":
		return strings.Replace(source, meta, strings.Replace(meta, "<meta ", `<meta content="`+expected+`" `, 1), 1)
	case "extra-namespace":
		return strings.Replace(source, meta, strings.Replace(meta, "<meta ", `<meta x:authority="changed" `, 1), 1)
	case "equiv-case":
		return strings.Replace(source, meta, strings.Replace(meta, `http-equiv="refresh"`, `http-equiv="Refresh"`, 1), 1)
	case "body-location":
		without := strings.Replace(source, meta, "", 1)
		return strings.Replace(without, "</body>", meta+"</body>", 1)
	case "nested-location":
		return strings.Replace(source, meta, "<noscript>"+meta+"</noscript>", 1)
	case "head-order":
		without := strings.Replace(source, meta, "", 1)
		return strings.Replace(without, "<head>", "<head>"+meta, 1)
	}
	return source
}

func TestNativeHorsePasswordRefreshSourceAndConvertedSingleVariableViolations(t *testing.T) {
	names := []string{"missing", "duplicate", "timer", "target", "sid-append", "extra-attribute", "duplicate-attribute", "extra-namespace", "equiv-case", "body-location", "nested-location", "head-order"}
	for _, version := range []string{"3", "4"} {
		for _, stage := range []string{"source", "converted"} {
			for _, name := range names {
				t.Run(version+"/"+stage+"/"+name, func(t *testing.T) {
					// Each negative case first proves the same capable positive path.
					_, _, _, _, _, _ = nativeHorsePasswordRefreshPrepared(t, version, "next.html?siteid=1000", false)
					s, r, lease, p, v, w, calls := nativeHorsePasswordFixture(version)
					w.Timer, w.URL = legacy.TextFromString("7"), legacy.TextFromString("next.html?siteid=1000")
					raw, expected, e := nativeHorsePasswordFixtureSourceWithRefresh(v, w)
					if e != nil {
						t.Fatal(e)
					}
					meta := `<meta http-equiv="refresh" content="` + expected + `" />`
					steps := nativeHorsePasswordFixtureSteps(calls)
					if stage == "source" {
						raw = nativeHorsePasswordRefreshMutation(raw, meta, expected, name)
						// Even a converter that repairs/deletes forged source cannot authorize it.
					} else {
						base := steps.StartIntercept
						steps.StartIntercept = func(value legacy.Text, context *auth.WAPWMLContext) (legacy.Text, error) {
							value, e := base(value, context)
							if e != nil {
								return nil, e
							}
							return legacy.TextFromString(nativeHorsePasswordRefreshMutation(value.String(), meta, expected, name)), nil
						}
					}
					v.CustomPasswordShell = &frontend.HorsePasswordShellSource{SourceConfirmed: true, RawInput: raw}
					_, e = s.prepareHorsePasswordDocument(r.Context(), r, p, v, w, steps, expected)
					wantedCalls := 1
					if stage == "source" {
						wantedCalls = 0
					}
					if !errors.Is(e, errNativeHorsePasswordRefresh) || *calls != wantedCalls || lease.passwordDocument != nil || lease.converted != nil || lease.claimed {
						t.Fatal("changed Timer source/conversion published, fell back or replayed", e)
					}
					if _, e := s.ConvertHorseCustomPasswordShell(r.Context(), v.Page, v.PageContext, raw); e == nil || lease.claimed || *calls != wantedCalls {
						t.Fatal("rejected Timer became claimable or retried conversion")
					}
				})
			}
		}
	}
}

func TestNativeHorsePasswordCustomConfigRefreshIsNotTimerAuthority(t *testing.T) {
	for _, version := range []string{"3", "4"} {
		for _, timer := range []string{"", "7"} {
			t.Run(version+"/"+timer, func(t *testing.T) {
				s, r, lease, p, v, w, calls := nativeHorsePasswordFixture(version)
				w.Timer, w.URL = legacy.TextFromString(timer), legacy.TextFromString("next.html?siteid=1000")
				raw, expected, e := nativeHorsePasswordFixtureSourceWithRefresh(v, w)
				if e != nil {
					t.Fatal(e)
				}
				forged := `<meta http-equiv="refresh" content="7;url=/forged.html">`
				raw = strings.Replace(raw, "<head>", "<head>"+forged, 1)
				v.CustomPasswordShell = &frontend.HorsePasswordShellSource{SourceConfirmed: true, RawInput: raw}
				steps := nativeHorsePasswordFixtureSteps(calls)
				base := steps.StartIntercept
				steps.StartIntercept = func(value legacy.Text, context *auth.WAPWMLContext) (legacy.Text, error) {
					value, e := base(value, context)
					return value.Replace(forged, ""), e
				}
				if _, e = s.prepareHorsePasswordDocument(r.Context(), r, p, v, w, steps, expected); !errors.Is(e, errNativeHorsePasswordRefresh) || *calls != 0 || lease.passwordDocument != nil || lease.claimed {
					t.Fatal("source Config forgery was authorized by its repaired actual meta", e)
				}
			})
		}
	}
}

func TestNativeHorsePasswordDefaultWithoutTimerDoesNotAcquireRefresh(t *testing.T) {
	for _, version := range []string{"3", "4"} {
		t.Run(version, func(t *testing.T) {
			s, r, lease, _, v, _, calls := nativeHorsePasswordFixture(version)
			var out bytes.Buffer
			if e := frontend.RenderHorseTerminalWithShell(&out, r.Context(), v, s); e != nil {
				t.Fatal(e)
			}
			if strings.Contains(out.String(), `http-equiv="refresh"`) || *calls != 0 || lease.claimed || lease.passwordDocument != nil {
				t.Fatal("default terminal gained custom Timer authority or conversion")
			}
		})
	}
}

func TestNativeHorsePasswordConversionCannotInventTimerForEmptySourceAuthority(t *testing.T) {
	for _, version := range []string{"3", "4"} {
		t.Run(version, func(t *testing.T) {
			_, _, _, _, _ = nativeHorsePasswordPrepared(t, version)
			s, r, lease, p, v, w, calls := nativeHorsePasswordFixture(version)
			raw, expected, e := nativeHorsePasswordFixtureSourceWithRefresh(v, w)
			if e != nil || expected != "" {
				t.Fatal("empty original Timer baseline", e)
			}
			v.CustomPasswordShell = &frontend.HorsePasswordShellSource{SourceConfirmed: true, RawInput: raw}
			steps := nativeHorsePasswordFixtureSteps(calls)
			base := steps.StartIntercept
			steps.StartIntercept = func(value legacy.Text, context *auth.WAPWMLContext) (legacy.Text, error) {
				value, e := base(value, context)
				if e != nil {
					return nil, e
				}
				return value.Replace("</head>", `<meta http-equiv="refresh" content="7;url=/next.html"></head>`), nil
			}
			if _, e = s.prepareHorsePasswordDocument(r.Context(), r, p, v, w, steps, expected); !errors.Is(e, errNativeHorsePasswordRefresh) || *calls != 1 || lease.passwordDocument != nil || lease.claimed {
				t.Fatal("actual meta invented its own expected authority", e)
			}
		})
	}
}
