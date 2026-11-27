package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type adminWebSettingsFake struct {
	model            *auth.WAPAdminDomainModel
	trace            []string
	change           repository.AdminWebSettingsText
	saveError        error
	readbackError    bool
	readbackMismatch bool
}

func (b *adminWebSettingsFake) Load(context.Context) (*auth.WAPAdminDomainModel, error) {
	b.trace = append(b.trace, "load")
	if b.readbackError && len(b.trace) > 1 {
		return nil, errors.New("controlled readback failure")
	}
	if b.model == nil {
		return nil, nil
	}
	m := *b.model
	return &m, nil
}

func (b *adminWebSettingsFake) SaveText(_ context.Context, v repository.AdminWebSettingsText) error {
	b.trace = append(b.trace, "save")
	b.change = v
	if b.saveError != nil {
		return b.saveError
	}
	b.model.Title, b.model.Email, b.model.Tel, b.model.Copyright, b.model.SiteID = v.Title, v.Email, v.Tel, v.Copyright, v.SiteID
	if b.readbackMismatch {
		b.model.Title = legacy.TextFromString("concurrent title")
	}
	return nil
}

func adminWebSettingsTestFlow(t *testing.T, level string) (LegacyFlow, string) {
	t.Helper()
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	s, _, err := store.Open(&id)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"Cache:ManagerLvl": level, "Cache:UserID": "1000", "Cache:SiteId": "1000", "AdminWebSettings:CSRF": "test-token"} {
		if !s.SetString(key, value) {
			t.Fatal("session assignment failed")
		}
	}
	return LegacyFlow{Sessions: store}, id
}

func adminWebSettingsTestModel() *auth.WAPAdminDomainModel {
	x := legacy.TextFromString
	return &auth.WAPAdminDomainModel{ID: 1, SiteID: 1000, Title: x("old"), SiteImg: x("/UploadFiles/20261115/logo.jpg"), SiteBanner: x("/UploadFiles/20261115/banner.gif"), Email: x("old-email"), Tel: x("old-tel"), Copyright: x("old-footer"), Domain: x("unchanged.test"), RealPath: x("unchanged-path")}
}

func adminWebSettingsTestForm() url.Values {
	return url.Values{"csrf": {"test-token"}, "action": {"gomod"}, "tb_title": {" <title> "}, "tb_email": {" <email> "}, "tb_tel": {" <tel> "}, "tb_copyrigth": {"line\r\n<&$"}, "tb_siteid": {"0"}}
}

func adminWebSettingsTestRequest(method, query, body, cookie, contentType string) *http.Request {
	r := httptest.NewRequest(method, "http://example.test/admin/modifyadminsite.html"+query, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: cookie})
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	return r
}

func adminWebSettingsTestToHtm(v legacy.Text) (legacy.Text, error) {
	return auth.BasePageToHtm(v, auth.BasePageToHtmSteps{Config: func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil }})
}

func TestAdminWebSettingsGETIgnoresWritesAndAlwaysReadsRoot(t *testing.T) {
	f, cookie := adminWebSettingsTestFlow(t, "00")
	b := &adminWebSettingsFake{model: adminWebSettingsTestModel()}
	r := adminWebSettingsTestRequest(http.MethodGet, "?action=gomod&ID=99&siteid=88&tb_title=bad", "", cookie, "")
	resp, err := f.serveAdminWebSettingsWithBackend(context.Background(), r, b, adminWebSettingsTestToHtm)
	if err != nil || resp.Status != http.StatusOK || !reflect.DeepEqual(b.trace, []string{"load"}) || b.model.Title.String() != "old" {
		t.Fatalf("response=%+v trace=%v err=%v", resp, b.trace, err)
	}
}

func TestAdminWebSettingsSubmitOriginalFieldsAndReadback(t *testing.T) {
	f, cookie := adminWebSettingsTestFlow(t, "00")
	b := &adminWebSettingsFake{model: adminWebSettingsTestModel()}
	r := adminWebSettingsTestRequest(http.MethodPost, "?ID=99&domainID=88&siteid=77&tb_title=query", adminWebSettingsTestForm().Encode(), cookie, "application/x-www-form-urlencoded")
	resp, err := f.serveAdminWebSettingsWithBackend(context.Background(), r, b, adminWebSettingsTestToHtm)
	if err != nil || resp.Status != http.StatusOK || !reflect.DeepEqual(b.trace, []string{"load", "save", "load"}) {
		t.Fatalf("status=%d trace=%v err=%v", resp.Status, b.trace, err)
	}
	if b.change.Title.String() != "<title>" || b.change.Email.String() != "&lt;email&gt;" || b.change.Tel.String() != " &lt;tel&gt; " || b.change.Copyright.String() != "line[br]&lt;&amp;$$" || b.change.SiteID != 1000 {
		t.Fatalf("wrong original field transformations: %+v", b.change)
	}
	if b.model.ID != 1 || b.model.Domain.String() != "unchanged.test" || b.model.SiteImg.String() != "/UploadFiles/20261115/logo.jpg" || b.model.SiteBanner.String() != "/UploadFiles/20261115/banner.gif" {
		t.Fatal("root/unrelated/image fields were changed")
	}
	if !strings.Contains(string(resp.Body), "文字设置保存成功") || strings.Contains(string(resp.Body), "&amp;lt;email") {
		t.Fatal("missing confirmed result or duplicated ToHtm entity")
	}
}

func TestAdminWebSettingsRejectedRequestsNeverReachBackend(t *testing.T) {
	for _, tc := range []struct {
		name, level, contentType, query string
		form                            url.Values
		want                            int
	}{
		{"guest", "", "application/x-www-form-urlencoded", "", adminWebSettingsTestForm(), http.StatusFound},
		{"site owner", "01", "application/x-www-form-urlencoded", "", adminWebSettingsTestForm(), http.StatusFound},
		{"multipart", "00", "multipart/form-data; boundary=example", "", adminWebSettingsTestForm(), http.StatusUnsupportedMediaType},
		{"csrf query only", "00", "application/x-www-form-urlencoded", "?csrf=test-token", url.Values{"action": {"gomod"}}, http.StatusForbidden},
		{"incomplete", "00", "application/x-www-form-urlencoded", "", url.Values{"csrf": {"test-token"}, "action": {"gomod"}}, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, cookie := adminWebSettingsTestFlow(t, tc.level)
			b := &adminWebSettingsFake{model: adminWebSettingsTestModel()}
			resp, err := f.serveAdminWebSettingsWithBackend(context.Background(), adminWebSettingsTestRequest(http.MethodPost, tc.query, tc.form.Encode(), cookie, tc.contentType), b, adminWebSettingsTestToHtm)
			if err != nil || resp.Status != tc.want || len(b.trace) != 0 {
				t.Fatalf("status=%d trace=%v err=%v", resp.Status, b.trace, err)
			}
		})
	}
	for _, field := range []string{"file1", "file2", "tb_sitelogo", "tb_sitebar", "siteimg", "sitebanner"} {
		f, cookie := adminWebSettingsTestFlow(t, "00")
		form := adminWebSettingsTestForm()
		form.Set(field, "")
		b := &adminWebSettingsFake{model: adminWebSettingsTestModel()}
		resp, err := f.serveAdminWebSettingsWithBackend(context.Background(), adminWebSettingsTestRequest(http.MethodPost, "", form.Encode(), cookie, "application/x-www-form-urlencoded"), b, adminWebSettingsTestToHtm)
		if err != nil || resp.Status != http.StatusBadRequest || len(b.trace) != 0 {
			t.Fatalf("image %s was accepted", field)
		}
	}
}

func TestAdminWebSettingsWriteOrReadbackFailureIsNotSuccess(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		failSave, failRead, mismatch bool
		status                       int
	}{
		{"save", true, false, false, http.StatusInternalServerError},
		{"readback", false, true, false, http.StatusInternalServerError},
		{"concurrent", false, false, true, http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, cookie := adminWebSettingsTestFlow(t, "00")
			b := &adminWebSettingsFake{model: adminWebSettingsTestModel(), readbackError: tc.failRead, readbackMismatch: tc.mismatch}
			if tc.failSave {
				b.saveError = errors.New("controlled post-command uncertainty")
			}
			r := adminWebSettingsTestRequest(http.MethodPost, "", adminWebSettingsTestForm().Encode(), cookie, "application/x-www-form-urlencoded")
			resp, err := f.serveAdminWebSettingsWithBackend(context.Background(), r, b, adminWebSettingsTestToHtm)
			if err != nil || resp.Status != tc.status || strings.Contains(string(resp.Body), "文字设置保存成功") || !reflect.DeepEqual(b.trace, []string{"load", "save", "load"}) {
				t.Fatalf("status=%d trace=%v err=%v", resp.Status, b.trace, err)
			}
		})
	}
}

func TestAdminWebSettingsToHtmDependencyFailureStopsSave(t *testing.T) {
	f, cookie := adminWebSettingsTestFlow(t, "00")
	b := &adminWebSettingsFake{model: adminWebSettingsTestModel()}
	resp, err := f.serveAdminWebSettingsWithBackend(context.Background(), adminWebSettingsTestRequest(http.MethodPost, "", adminWebSettingsTestForm().Encode(), cookie, "application/x-www-form-urlencoded"), b, func(legacy.Text) (legacy.Text, error) { return nil, auth.ErrBasePageToHtmPending })
	if err != nil || resp.Status != http.StatusBadRequest || !reflect.DeepEqual(b.trace, []string{"load"}) {
		t.Fatal("unsupported filter allowed a write")
	}
}

func TestAdminWebSettingsOriginalSiteIDFallback(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int64
	}{{"0", 1000}, {"", 1000}, {"invalid", 1000}, {"9223372036854775808", 1000}, {"+0", 0}, {" 0 ", 0}, {"-1", -1}, {"42", 42}} {
		if got := adminWebSettingsSiteID(tc.input); got != tc.want {
			t.Fatalf("siteid %q: got %d want %d", tc.input, got, tc.want)
		}
	}
}
