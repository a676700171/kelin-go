package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// Ordinary fixtures only; these drafts have not been executed or installed.
func nativeGroupViewSource3Service(t *testing.T, version string, custom bool) (NativeGroupViewPermissionService, *nativePageFixture, *nativeGroupViewFixture, *ASPNETSession) {
	t.Helper()
	pages, fixture, sessions, session := nativePageTestSource(t)
	parts := strings.Split(fixture.envelope.site.Version, "|")
	parts[0] = version
	fixture.envelope.site.Version = strings.Join(parts, "|")
	fixture.envelope.site.MaxPerPageDefault = 10
	pages.Settings = nativePageTestSettings(t, map[string]string{
		"KL_DelOnlineTime": "0", "InstanceName": "saved", "KL_Open_Web": "1", "KL_ShowAllError": "0",
	})
	if custom {
		fixture.template = &auth.WAPWebTemplateModel{SiteID: 1000, ClassID: 0,
			HTML3View: legacy.TextFromString(`<div class="stored-group-shell">[view]</div>`), Config3View: legacy.Text{}}
	}
	store := &nativeGroupViewFixture{small: &auth.WAPSmallTypeList{Rows: []*auth.WAPSmallTypeModel{
		{ID: 102, SubclassName: legacy.TextFromString("tier/name")},
		{ID: 102, SubclassName: legacy.TextFromString("tier/name")},
	}}}
	service := NativeGroupViewPermissionService{Pages: pages, Sessions: sessions, Store: store,
		ClassName: NativeGroupViewClassNameDisplay, TextTail: NativeGroupViewLatestTextTail,
		ShowImg: func(value string) (*frontend.MyFileDisplayContent, error) {
			return &frontend.MyFileDisplayContent{Parts: []frontend.MyFileDisplayPart{{Text: value}}}, nil
		},
		Navigation: NativeIdentityDefinitionsNavigation{Installed: func(_ context.Context, path string) (bool, error) {
			return path == frontend.HomepagePath || path == NativeGroupInfoPath, nil
		}},
	}
	return service, fixture, store, session
}

func nativeGroupViewSource3GET(t *testing.T, session *ASPNETSession) *http.Request {
	t.Helper()
	r, _ := nativePageRequest(t, frontend.GroupViewPermissionPath, true, "&classid=0&toid=102&action=class&action=search")
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	return r
}

func nativeGroupViewSource3POST(t *testing.T, session *ASPNETSession, target, csrf string) *http.Request {
	t.Helper()
	body := url.Values{"siteid": {"1000"}, "classid": {"0"}, "toid": {"102"}, "action": {"search"}}
	if csrf != "" {
		body.Set("csrf", csrf)
	}
	r := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body.Encode()))
	r.RemoteAddr = "198.51.100.7:3210"
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: "sidexample", Value: nativeEnvelopeToken(t, "1000")})
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	return r
}

func TestNativeGroupViewSource3RootGETUsesOriginalHTMLAndCurrentURI(t *testing.T) {
	service, fixture, store, session := nativeGroupViewSource3Service(t, "3", false)
	r := nativeGroupViewSource3GET(t, session)
	out, err := service.LoadGroupViewPermissionPage(context.Background(), r)
	if err != nil || out.Status != http.StatusOK || out.View.SourceVersion != "3" || out.View.List == nil {
		t.Fatal("source3 root HTML remains unavailable", out.Status, err)
	}
	list := out.View.List
	if out.View.ClassID != "0" || fixture.classReads != 0 || fixture.profileReads != 1 || fixture.templateReads != 1 ||
		!reflect.DeepEqual(store.constructors, []string{"small", "class"}) || len(list.Definitions) != 2 || !list.RowsNull || list.Rows != nil {
		t.Fatal("source3 changed root admission, lifecycle, duplicate or null semantics")
	}
	if list.Search.Method != http.MethodPost || list.Search.ActionURL != r.URL.RequestURI() ||
		len(list.Search.HiddenFields) != 4 || list.Search.HiddenFields[0] != (frontend.NativeHiddenField{Name: "action", Value: "search"}) ||
		list.Search.HiddenFields[3].Name != "csrf" || list.Search.HiddenFields[3].Value == "" ||
		list.Subtitle == nil || list.CurrentToID != "102" || list.CurrentToIDNameRaw != "tier/name" || list.VersionSwitchConfirmed {
		t.Fatal("source3 lost original HTML/current URI/CSRF projection")
	}
	if list.UpURL != NativeGroupInfoPath+"?siteid=1000" || list.HomeURL != frontend.HomepagePath+"?classid=0&siteid=1000" {
		t.Fatal("source3 changed original up/home targets")
	}
	if _, err := r.Cookie(ASPNETSessionCookieName); err != nil {
		t.Fatal("source3 session fixture lost")
	}
}

func TestNativeGroupViewSource3RetainsActualCustomLayout(t *testing.T) {
	service, fixture, _, session := nativeGroupViewSource3Service(t, "3", true)
	out, err := service.LoadGroupViewPermissionPage(context.Background(), nativeGroupViewSource3GET(t, session))
	if err != nil || out.View.CustomLayout == nil || out.View.List == nil || fixture.classReads != 0 || fixture.templateReads != 1 {
		t.Fatal("source3 failed its stored HTML3View or queried root class", err)
	}
	if !strings.Contains(out.View.CustomLayout.Template, "stored-group-shell") {
		t.Fatal("source3 replaced actual custom shell with a synthetic layout")
	}
}

func TestNativeGroupViewSource3POSTRequiresSameSessionCSRFBeforeStore(t *testing.T) {
	for _, tokenCase := range []string{"missing", "wrong", "valid"} {
		t.Run(tokenCase, func(t *testing.T) {
			service, fixture, store, session := nativeGroupViewSource3Service(t, "3", false)
			get := nativeGroupViewSource3GET(t, session)
			first, err := service.LoadGroupViewPermissionPage(context.Background(), get)
			if err != nil || first.View.List == nil || len(first.View.List.Search.HiddenFields) != 4 {
				t.Fatal("source3 cannot prepare real session token", err)
			}
			csrf := first.View.List.Search.HiddenFields[3].Value
			switch tokenCase {
			case "missing":
				csrf = ""
			case "wrong":
				csrf += "-wrong"
			}
			before := len(store.constructors)
			post := nativeGroupViewSource3POST(t, session, get.URL.RequestURI(), csrf)
			out, err := service.SubmitGroupViewPermissionPage(context.Background(), post)
			if tokenCase != "valid" {
				if err == nil || len(store.constructors) != before || out.View.List != nil {
					t.Fatal("source3 missing/wrong CSRF reached group store or published form")
				}
				return
			}
			if err != nil || out.Status != http.StatusOK || out.View.SourceVersion != "3" || out.View.List == nil ||
				len(store.constructors) != before+2 || fixture.classReads != 0 ||
				out.View.List.Search.ActionURL != post.URL.RequestURI() || out.View.List.CurrentToID != "102" ||
				out.View.List.Search.HiddenFields[3].Value != csrf {
				t.Fatal("source3 valid POST changed current URI, session token or root flow", err)
			}
		})
	}
}

func TestNativeGroupViewSource3RejectsPrivateRequestFieldsBeforeStore(t *testing.T) {
	for _, field := range []string{"sid", "userid", "managerlvl", "password", "sessionid"} {
		t.Run(field, func(t *testing.T) {
			service, _, store, session := nativeGroupViewSource3Service(t, "3", false)
			r := nativeGroupViewSource3GET(t, session)
			r.URL.RawQuery += "&" + field + "=fixture"
			if _, err := service.LoadGroupViewPermissionPage(context.Background(), r); err == nil || len(store.constructors) != 0 {
				t.Fatal("source3 expanded private request fields or reached storage")
			}
		})
	}
}

func TestNativeGroupViewUnqualifiedVersionDoesNotReachGroupStore(t *testing.T) {
	for _, version := range []string{"4", "5"} {
		t.Run(version, func(t *testing.T) {
			service, _, store, session := nativeGroupViewSource3Service(t, version, false)
			if _, err := service.LoadGroupViewPermissionPage(context.Background(), nativeGroupViewSource3GET(t, session)); err == nil || len(store.constructors) != 0 {
				t.Fatal("this source3 repair admitted an unqualified version")
			}
		})
	}
}
