package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestNativeAdminClassDeleteUsesSelectedModelNotIDOrLPage(t *testing.T) {
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "71", SID: "actual-sid", Lang: "0"},
		envelope: NativeMemberRequestEnvelope{Site: &auth.SiteInfo{SiteID: 1000}}, display: auth.NativeMemberDisplay{Ver: legacy.TextFromString("3")}, user: &auth.UserInfo{UserID: 1000}}
	model := auth.ClassInfo{ClassID: 71, ParentID: 7, Name: "raw <class>"}
	in, err := nativeAdminClassDeleteInput(page, model)
	if err != nil || in.SiteID != 1000 || in.ClassID != 71 {
		t.Fatal("DELETE did not use actual selected SiteInfo/ClassInfo", in, err)
	}
	view := nativeAdminClassDeleteView(page, model, "999")
	confirm, _ := url.Parse(view.Confirm.URL)
	back, _ := url.Parse(view.Return.URL)
	if view.ID != "999" || view.LPage != "" || view.ClassName != model.Name || view.ParentClassID != "7" || confirm.Query().Get("classid") != "71" || confirm.Query().Get("id") != "999" || confirm.Query().Get("action") != "godel" || confirm.Query().Get("lpage") != "" || back.Query().Get("classid") != "7" || back.Query().Get("id") != "999" || back.Query().Get("lpage") != "" || confirm.Query().Has("sid") {
		t.Fatal("source-unused id/lpage became DML target or link context changed", view)
	}
	root, err := nativeAdminClassDeleteInput(page, auth.ClassInfo{})
	if err != nil || root.ClassID != 0 {
		t.Fatal("original class-zero DELETE acquired a positive-row restriction", root, err)
	}
}

type nativeAdminClassDeleteUnreadBody struct{ reads int }

func (b *nativeAdminClassDeleteUnreadBody) Read([]byte) (int, error) {
	b.reads++
	return 0, errors.New("unexpected MIME terminal body read")
}
func (*nativeAdminClassDeleteUnreadBody) Close() error { return nil }

func TestNativeAdminClassDeletePOSTMIMETerminalNeverReadsBodyOrSQL(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := repository.Users{DB: db, Timeout: time.Second}
	pool := repository.NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second}
	pages := NativeMemberPages{Profiles: users, Classes: users, Templates: users, Requests: NativeMemberRequestResolver{Sites: users}, Settings: &legacy.AppSettings{},
		Matching:    auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }},
		Application: &auth.WAPApplicationState{}, Prelude: &NativeMemberPreludeExecutor{Store: NativeMemberCommonEffectsAdapter{Repository: repository.NativeMemberCommonEffectsRepository{DB: db}}}}
	common, err := NewNativeAdminWAPClassService(pages, &ASPNETSessionStore{}, repository.NativeAdminClassRepository{Pool: pool}, auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { t.Fatal("MIME denial evaluated gate"); return time.Time{}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	service, err := NewNativeAdminClassDeleteService(common)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(NativeAdminClassDeletePath)
	body := &nativeAdminClassDeleteUnreadBody{}
	result, err := service.ResolveAdminClassDeletePage(context.Background(), &http.Request{Method: http.MethodPost, URL: u, Header: http.Header{"Content-Type": {"application/json"}}, Body: body})
	if err != nil || result.Status != http.StatusUnsupportedMediaType || !reflect.DeepEqual(result.View, frontend.AdminClassDeletePageView{}) || result.Gate != nil || result.RedirectURL != "" || body.reads != 0 {
		t.Fatal("MIME terminal opened request/gate/business view", result, err, body.reads)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("MIME terminal queried SQL", err)
	}
}

func TestNativeAdminClassDeleteCheckManager01TerminatesBeforePasswordForOtherRoles(t *testing.T) {
	for _, level := range []string{"02", "03", "04", "010", ""} {
		page := nativeMemberResolvedPage{user: &auth.UserInfo{UserID: 71, ManagerLevel: level}, envelope: NativeMemberRequestEnvelope{Site: &auth.SiteInfo{SiteID: 1000}}}
		gate := auth.NativeMemberPasswordGate{Now: func() (time.Time, error) {
			t.Fatal("denied three-arg CheckManagerLvl reached needPassWordToAdmin", level)
			return time.Time{}, nil
		}}
		result, err := nativeAdminClassDeleteCheckManager01(gate, &http.Request{}, page, legacy.TextFromString("must not evaluate"))
		if err != nil || result.Outcome != auth.NativeAdminOperationForbidden || len(result.SetCookies) != 0 {
			t.Fatal("fixed 01 allow-level became another wrapper/bool overload", level, result, err)
		}
	}
	result, err := nativeAdminClassDeleteCheckManager01(auth.NativeMemberPasswordGate{}, nil, nativeMemberResolvedPage{}, legacy.Text{})
	if err != nil || result.Outcome != auth.NativeAdminOperationLoginRequired {
		t.Fatal("original IsLogin prefix changed", result, err)
	}
}

func TestNativeAdminClassDeleteCheckManager01UsesActualSharedPasswordPrimitive(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
	for _, level := range []string{"00", "01"} {
		page := nativeMemberResolvedPage{user: &auth.UserInfo{UserID: 71, ManagerLevel: level, Password: "native-pass"}, envelope: NativeMemberRequestEnvelope{Site: &auth.SiteInfo{SiteID: 1000}}}
		gate := auth.NativeMemberPasswordGate{Now: func() (time.Time, error) { return now, nil }, CheckCode: legacy.Text{}, PasswordPromptDisabled: legacy.TextFromString("0")}
		r := &http.Request{Header: http.Header{}}
		for _, submitted := range []string{"", "wrong", "native-pass"} {
			result, err := nativeAdminClassDeleteCheckManager01(gate, r, page, legacy.TextFromString(submitted))
			want := auth.NativeAdminOperationPasswordRequired
			if submitted == "wrong" {
				want = auth.NativeAdminOperationPasswordRejected
			}
			if submitted == "native-pass" {
				want = auth.NativeAdminOperationGranted
			}
			if err != nil || result.Outcome != want {
				t.Fatal("real password primitive changed", level, submitted, result, err)
			}
			if want == auth.NativeAdminOperationGranted {
				if result.SiteID != 1000 || result.UserID != 71 || len(result.SetCookies) != 1 || !strings.HasPrefix(result.SetCookies[0], "GET71=") || strings.Contains(result.SetCookies[0], "ADMPASS") {
					t.Fatal("shared GET cookie proof became another gate", result)
				}
				response := &http.Response{Header: http.Header{"Set-Cookie": result.SetCookies}}
				cookies := response.Cookies()
				if len(cookies) != 1 || !cookies[0].Expires.Equal(now.Add(time.Hour)) {
					t.Fatal("original one-hour cookie expiry changed", cookies)
				}
				r.AddCookie(cookies[0])
				repeat, err := nativeAdminClassDeleteCheckManager01(gate, r, page, legacy.Text{})
				if err != nil || repeat.Outcome != auth.NativeAdminOperationGranted {
					t.Fatal("actual same-day GET cookie was not accepted", repeat, err)
				}
			}
		}
	}
}

func TestNativeAdminClassDeleteGateSnapshotDoesNotMutateActualValues(t *testing.T) {
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "71", SID: "actual-sid"}}
	values, err := legacy.ParseRequestValues("siteid=1000&classid=71&id=999&lpage=8&backurl="+url.QueryEscape("/hjw/addclassWAP_del.aspx?siteid=1000&classid=71"), []byte("needpassword=secret&n=renamed-secret"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	original := legacy.RequestValues{Query: append(legacy.Values(nil), values.Query...), Form: append(legacy.Values(nil), values.Form...)}
	fields, err := nativeAdminClassDeleteGateFields(page, values)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(original, values) {
		t.Fatal("native gate migration mutated real query/form snapshot")
	}
	got := map[string]string{}
	for _, field := range fields {
		if nativeAdminWAPGateSecret(field.Name) {
			t.Fatal("deletion prompt echoed credential", field.Name)
		}
		got[field.Name] = field.Value
	}
	if got["lpage"] != "8" || got["id"] != "999" || got["sid"] != "actual-sid" || !strings.HasPrefix(got["backurl"], NativeAdminClassDeletePath+"?") {
		t.Fatal("prompt lost original actual snapshot (normal LPage still defaults empty)", got)
	}
	for _, raw := range []string{
		"/hjw/addclassWAP_del.aspx?siteid=2000&classid=71", "/hjw/addclassWAP_del.aspx?siteid=1000&needpassword=secret",
		"/hjw/addclassWAP_del.aspx?siteid=1000&backurl=" + url.QueryEscape("/hjw/addclassWAP_del.aspx?siteid=1000&n=secret"),
	} {
		if _, err := nativeAdminClassDeleteNativeBackURL(raw, "1000", 0); err == nil {
			t.Fatal("deletion gate admitted nested secret/scope change", raw)
		}
	}
}

func TestNativeAdminClassDeleteCanonicalReceiptUsesActualExecutionPrefix(t *testing.T) {
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "71", SID: "actual-sid", Lang: "0", SiteName: "actual site"},
		user: &auth.UserInfo{UserID: 1000}, display: auth.NativeMemberDisplay{Ver: legacy.TextFromString("3")}}
	view := nativeAdminClassDeleteView(page, auth.ClassInfo{ClassID: 71, ParentID: 7, Name: "actual selected class"}, "999")
	view.Action = "godel"
	if view.DeletionAttemptConfirmed || view.DeletionConfirmed {
		t.Fatal("query action manufactured execution evidence")
	}
	completed, err := nativeAdminClassDeleteOutcome(view, repository.NativeAdminWAPClassDeleteResult{Started: true, Completed: true, RetryForbidden: true}, nil)
	if err != nil || !completed.DeletionAttemptConfirmed || !completed.DeletionConfirmed || completed.Info != "OK" || completed.Confirm.URL != "" || completed.Error != nil {
		t.Fatal("completed original execution did not project real success", completed, err)
	}
	if err := frontend.ValidateAdminClassDeletePageView(completed); err != nil {
		t.Fatal("actual completed view does not meet canonical frontend ABI", err)
	}
	failed, err := nativeAdminClassDeleteOutcome(view, repository.NativeAdminWAPClassDeleteResult{Started: true, RetryForbidden: true}, errors.New("actual native execution exception"))
	if err != nil || !failed.DeletionAttemptConfirmed || failed.DeletionConfirmed || failed.Info != "" || failed.Error == nil || failed.Confirm.URL != view.Confirm.URL {
		t.Fatal("failed execution prefix became success or lost original confirmation/error", failed, err)
	}
	if err := frontend.ValidateAdminClassDeletePageView(failed); err != nil {
		t.Fatal("actual failure view does not meet canonical frontend ABI", err)
	}
	for _, branch := range []repository.NativeAdminWAPClassDeleteResult{{}, {Completed: true}, {Started: true}} {
		out, err := nativeAdminClassDeleteOutcome(view, branch, nil)
		if err == nil || !reflect.DeepEqual(out, frontend.AdminClassDeletePageView{}) {
			t.Fatal("unstarted/incomplete command acquired a private receipt", branch, out, err)
		}
	}
	before, err := nativeAdminClassDeleteOutcome(view, repository.NativeAdminWAPClassDeleteResult{}, errors.New("qualification failed before Exec"))
	if err == nil || !reflect.DeepEqual(before, frontend.AdminClassDeletePageView{}) {
		t.Fatal("metadata rejection was falsely displayed as an attempted original DELETE")
	}
}

func TestNativeAdminClassDeleteCanonicalIdentityProjectionIsOwnedAndOriginal(t *testing.T) {
	page := nativeMemberResolvedPage{context: frontend.PageContext{SiteID: "1000", ClassID: "71", SID: "actual-sid", Lang: "1", SiteName: "actual site", Stylesheets: []string{"/actual.css"}},
		user: &auth.UserInfo{UserID: 1000}, display: auth.NativeMemberDisplay{Ver: legacy.TextFromString("3")}}
	view := nativeAdminClassDeleteView(page, auth.ClassInfo{ClassID: 71, ParentID: 7, Name: "actual selected class"}, "999")
	if view.SiteID != view.PageContext.SiteID || view.ClassID != view.PageContext.ClassID || view.SID != view.PageContext.SID || view.Lang != view.PageContext.Lang || view.UserID != "1000" || view.SelectedClassID != "71" || !view.AdmissionConfirmed || !view.DisplayConfirmed || !view.SelectedConfirmed || view.CustomLayout != nil {
		t.Fatal("canonical identity/display fields were invented or normal ShowWEB_view was added", view)
	}
	view.Stylesheets[0] = "/mutated.css"
	if page.context.Stylesheets[0] != "/actual.css" {
		t.Fatal("frontend projection mutated actual page context")
	}
	if err := frontend.ValidateAdminClassDeletePageView(view); err != nil {
		t.Fatal("real unattempted source projection does not meet canonical ABI", err)
	}
}
