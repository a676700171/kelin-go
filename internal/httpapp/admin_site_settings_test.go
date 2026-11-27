package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type adminSiteSettingsFixture struct {
	site             *auth.WAPUserModel
	reads, writes    int
	writtenSite      int64
	parameters       []*auth.WAPBaseSiteModifyWMLInfoParameter
	defaultSQL       legacy.Text
	readErr, saveErr error
}

func (b *adminSiteSettingsFixture) Site(context.Context, int64) (*auth.WAPUserModel, error) {
	b.reads++
	if b.readErr != nil {
		return nil, b.readErr
	}
	return b.site, nil
}
func (b *adminSiteSettingsFixture) SiteTypes(context.Context) (*auth.WAPSiteTypeList, error) {
	return &auth.WAPSiteTypeList{Values: []*auth.WAPSiteTypeModel{{ID: 1, ClassName: legacy.TextFromString("type")}}}, nil
}
func (b *adminSiteSettingsFixture) SaveInfo(_ context.Context, site int64, command int32, source legacy.Text, parameters []*auth.WAPBaseSiteModifyWMLInfoParameter) error {
	b.writes++
	b.writtenSite, b.parameters = site, parameters
	if b.saveErr != nil {
		return b.saveErr
	}
	if err := repository.ValidateAdminSiteInfo(site, command, source, parameters); err != nil {
		return err
	}
	// The test backend simulates the subsequent fresh database read.
	b.site.SiteName = parameters[0].Value
	b.site.SiteMoneyName = parameters[9].Value
	return nil
}
func (b *adminSiteSettingsFixture) SaveDefaults(_ context.Context, site int64, source legacy.Text) error {
	b.writes++
	b.writtenSite, b.defaultSQL = site, source
	if b.saveErr != nil {
		return b.saveErr
	}
	if err := repository.ValidateAdminSiteDefaults(site, source); err != nil {
		return err
	}
	value := strings.TrimPrefix(source.String(), "update [user] set version='")
	value = strings.TrimSuffix(value, "' where userid="+strconv.FormatInt(site, 10))
	b.site.Version = legacy.TextFromString(value)
	return nil
}

func newAdminSiteSettingsFixture(t *testing.T, level string) (LegacyFlow, *ASPNETSession, *adminSiteSettingsFixture) {
	t.Helper()
	sessions, err := NewASPNETSessionStore(time.Hour, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := sessions.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"Cache:ManagerLvl": level, "Cache:SiteId": "1000", "Cache:UserID": "1001", "AdminSiteSettings:CSRF": "test-token"} {
		if !s.SetString(key, value) {
			t.Fatal("session write")
		}
	}
	model := auth.NewWAPUserModel()
	model.UserID, model.SiteID, model.SiteName, model.SiteMoneyName = 1000, 1000, legacy.TextFromString("old name"), legacy.TextFromString("coin")
	model.MaxPerPageDefault, model.MaxPerPageContent, model.MaxFileSize = 20, 30, 1024
	model.UAFilter, model.CharFilter = legacy.TextFromString("ua_ip"), legacy.Text{}
	model.Version = legacy.TextFromString(strings.Repeat("0|", 32) + "old-code")
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	return LegacyFlow{Sessions: sessions, WAPSettings: settings}, s, &adminSiteSettingsFixture{site: model}
}

func adminSiteSettingsTestRequest(session *ASPNETSession, method, target string, form url.Values) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return r
}

func adminSiteSettingsTestIndex(source, value legacy.Text) (int, error) {
	return strings.Index(source.String(), value.String()), nil
}

func callAdminSiteSettingsTest(f LegacyFlow, b *adminSiteSettingsFixture, r *http.Request, defaults bool) (Response, error) {
	return f.serveAdminSiteSettingsWithBackend(context.Background(), r, defaults, legacy.TextFromString("kelinkWAP_Check"), b, adminSiteSettingsTestIndex)
}

func adminSiteSettingsTestForm(defaults bool) url.Values {
	form := url.Values{"csrf": {"test-token"}, "action": {"gomod"}}
	if defaults {
		for i := 0; i < 33; i++ {
			form.Set("par"+strconv.Itoa(i), "0")
		}
		form.Set("par29", "signature")
		form.Set("par32", "new-code")
		return form
	}
	for _, name := range adminSiteSettingsFormNames(false) {
		form.Set(name, "")
	}
	for name, value := range map[string]string{"sitename": "new name", "sitemoneyname": "coin", "MaxPerPage_Default": "20", "MaxPerPage_Content": "30", "MaxFileSize": "1024", "sitetype": "1", "UAFilter": "agent", "IPFilter": "10.0.0.1"} {
		form.Set(name, value)
	}
	return form
}

func TestAdminSiteSettingsDesktopRead(t *testing.T) {
	for _, defaults := range []bool{false, true} {
		f, s, b := newAdminSiteSettingsFixture(t, "01")
		response, err := callAdminSiteSettingsTest(f, b, adminSiteSettingsTestRequest(s, http.MethodGet, "/admin/siteinfo.html?siteid=9999&action=gomod", nil), defaults)
		if err != nil || response.Status != 200 || b.reads != 1 || b.writes != 0 {
			t.Fatalf("read defaults=%v status=%d reads=%d writes=%d err=%v", defaults, response.Status, b.reads, b.writes, err)
		}
		body := string(response.Body)
		if !strings.Contains(body, `name="csrf" value="test-token"`) || !strings.Contains(body, "1000") {
			t.Fatal("desktop context or CSRF missing")
		}
		for _, field := range adminSiteSettingsFormNames(defaults) {
			if !strings.Contains(body, `name="`+field+`"`) {
				t.Fatalf("field %s missing", field)
			}
		}
	}
}

func TestAdminSiteSettingsDesktopSaveAndReadback(t *testing.T) {
	for _, defaults := range []bool{false, true} {
		f, s, b := newAdminSiteSettingsFixture(t, "00")
		form := adminSiteSettingsTestForm(defaults)
		form.Set("siteid", "9999")
		response, err := callAdminSiteSettingsTest(f, b, adminSiteSettingsTestRequest(s, http.MethodPost, "/admin/siteinfo.html?siteid=9999", form), defaults)
		if err != nil || response.Status != 200 || b.reads != 2 || b.writes != 1 || b.writtenSite != 1000 {
			t.Fatalf("save defaults=%v status=%d reads=%d writes=%d target=%d err=%v body=%s", defaults, response.Status, b.reads, b.writes, b.writtenSite, err, response.Body)
		}
		if !strings.Contains(string(response.Body), "保存成功，已从数据库重新读取") {
			t.Fatal("fresh readback message missing")
		}
		if !defaults && (len(b.parameters) != 12 || b.parameters[11].Value.String() != "1000" || b.parameters[6].Value.String() != "agent_10.0.0.1") {
			t.Fatal("original twelve-parameter order or UA/IP merge changed")
		}
	}
}

func TestAdminSiteSettingsDefaultOriginalNormalization(t *testing.T) {
	f, s, b := newAdminSiteSettingsFixture(t, "01")
	b.site.IsCheckSite = 1
	form := adminSiteSettingsTestForm(true)
	for name, value := range map[string]string{"par0": "junk", "par5": "20000", "par8": "2", "par9": "1000", "par10": "a|b", "par11": "c|d", "par12": "path|tail", "par22": "junk", "par29": strings.Repeat("x", 55), "par30": "0"} {
		form.Set(name, value)
	}
	response, err := callAdminSiteSettingsTest(f, b, adminSiteSettingsTestRequest(s, http.MethodPost, "/admin/sitedefaults.html", form), true)
	if err != nil || response.Status != 200 || b.writes != 1 {
		t.Fatalf("normalization status=%d err=%v body=%s", response.Status, err, response.Body)
	}
	parts := strings.Split(b.site.Version.String(), "|")
	if len(parts) != 33 {
		t.Fatalf("serialized slots %d", len(parts))
	}
	for slot, want := range map[int]string{0: "0", 5: "10000", 8: "50", 9: "500", 10: "a｜b", 11: "c｜d", 12: "pathtail", 22: "1000", 29: strings.Repeat("x", 50), 30: "1", 32: "new-code"} {
		if parts[slot] != want {
			t.Fatalf("slot %d got %q want %q", slot, parts[slot], want)
		}
	}
}

func TestAdminSiteSettingsExtendedParametersStayReadOnlyWithoutTruncation(t *testing.T) {
	for _, suffix := range []string{"|extended", strings.Repeat("|", 34) + "Unicode tail 中文"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			f, s, b := newAdminSiteSettingsFixture(t, "01")
			original := b.site.Version.String() + suffix
			b.site.Version = legacy.TextFromString(original)
			form := adminSiteSettingsTestForm(true)
			response, err := callAdminSiteSettingsTest(f, b, adminSiteSettingsTestRequest(s, method, "/admin/sitedefaults.html", form), true)
			wantStatus := http.StatusOK
			if method == http.MethodPost {
				wantStatus = http.StatusConflict
			}
			if err != nil || response.Status != wantStatus || b.reads != 1 || b.writes != 0 || b.site.Version.String() != original {
				t.Fatal("extended settings were truncated or written", method, response.Status, b.writes, err)
			}
			body := string(response.Body)
			if !strings.Contains(body, "已禁止保存，原数据未修改") || !strings.Contains(body, `<fieldset disabled`) || strings.Contains(body, `<button type="submit">保存</button>`) || strings.Contains(body, "保存成功") {
				t.Fatal("unsupported protocol did not render an explicit read-only page")
			}
		}
	}
}

func TestAdminSiteSettingsRejectsBeforeWrite(t *testing.T) {
	for _, tc := range []struct {
		name, level string
		defaults    bool
		mutate      func(url.Values)
		want        int
	}{
		{"permission", "02", false, func(url.Values) {}, 403},
		{"csrf", "01", true, func(v url.Values) { v.Set("csrf", "wrong") }, 403},
		{"missing", "01", true, func(v url.Values) { v.Del("par32") }, 400},
		{"empty", "01", false, func(v url.Values) { v.Set("sitename", "") }, 400},
		{"number", "01", false, func(v url.Values) { v.Set("MaxFileSize", "1.5") }, 400},
		{"overflow", "01", false, func(v url.Values) { v.Set("MaxPerPage_Default", "32768") }, 400},
		{"parse", "01", true, func(v url.Values) { v.Set("par5", "2147483648") }, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, s, b := newAdminSiteSettingsFixture(t, tc.level)
			form := adminSiteSettingsTestForm(tc.defaults)
			tc.mutate(form)
			response, err := callAdminSiteSettingsTest(f, b, adminSiteSettingsTestRequest(s, http.MethodPost, "/admin/siteinfo.html", form), tc.defaults)
			if err != nil || response.Status != tc.want || b.writes != 0 {
				t.Fatalf("status=%d want=%d writes=%d err=%v", response.Status, tc.want, b.writes, err)
			}
		})
	}
}

func TestAdminSiteSettingsPreservesOriginalInputEscapes(t *testing.T) {
	for _, defaults := range []bool{false, true} {
		f, s, b := newAdminSiteSettingsFixture(t, "01")
		form := adminSiteSettingsTestForm(defaults)
		name := "sitename"
		if defaults {
			name = "par29"
		}
		form.Set(name, "don't <b>\"x\"&$\r\n")
		response, err := callAdminSiteSettingsTest(f, b, adminSiteSettingsTestRequest(s, http.MethodPost, "/admin/siteinfo.html", form), defaults)
		if err != nil || response.Status != 200 || b.writes != 1 {
			t.Fatalf("escaped save defaults=%v status=%d err=%v body=%s", defaults, response.Status, err, response.Body)
		}
		want := "don‘t &lt;b&gt;“x“&amp;$$[br]"
		got := b.site.SiteName.String()
		if defaults {
			got = strings.Split(b.site.Version.String(), "|")[29]
		}
		if got != want || strings.Contains(string(response.Body), "<b>") {
			t.Fatalf("input conversion defaults=%v got=%q want=%q", defaults, got, want)
		}
	}
}

func TestAdminSiteSettingsUsesConfiguredManagerFilter(t *testing.T) {
	f, s, b := newAdminSiteSettingsFixture(t, "01")
	in, all := "bad", "red"
	var err error
	f.WAPSettings, err = legacy.NewAppSettings(map[string]*string{"KL_In": &in, "KL_Filter_All": &all})
	if err != nil {
		t.Fatal(err)
	}
	b.site.SiteList, b.site.CharFilter = 3, legacy.TextFromString("keep")
	form := adminSiteSettingsTestForm(true)
	form.Set("par29", "bad RED keep [sid]")
	response, err := callAdminSiteSettingsTest(f, b, adminSiteSettingsTestRequest(s, http.MethodPost, "/admin/sitedefaults.html", form), true)
	if err != nil || response.Status != 200 || b.writes != 1 {
		t.Fatalf("configured filter status=%d err=%v body=%s", response.Status, err, response.Body)
	}
	if got := strings.Split(b.site.Version.String(), "|")[29]; got != "* * keep [sid]" {
		t.Fatalf("configured manager filter got %q", got)
	}
}

func TestAdminSiteSettingsNeverClaimsFailedSave(t *testing.T) {
	f, s, b := newAdminSiteSettingsFixture(t, "01")
	b.saveErr = errors.New("private database details")
	response, err := callAdminSiteSettingsTest(f, b, adminSiteSettingsTestRequest(s, http.MethodPost, "/admin/siteinfo.html", adminSiteSettingsTestForm(false)), false)
	if err != nil || response.Status != 500 || b.reads != 1 || b.writes != 1 || strings.Contains(string(response.Body), "保存成功") || strings.Contains(string(response.Body), b.saveErr.Error()) {
		t.Fatalf("failed save status=%d err=%v reads=%d writes=%d", response.Status, err, b.reads, b.writes)
	}
}

func TestAdminSiteSettingsRequiresCultureBeforeWrite(t *testing.T) {
	f, s, b := newAdminSiteSettingsFixture(t, "01")
	_, err := f.serveAdminSiteSettingsWithBackend(context.Background(), adminSiteSettingsTestRequest(s, http.MethodPost, "/admin/siteinfo.html", adminSiteSettingsTestForm(false)), false, legacy.TextFromString("kelinkWAP_Check"), b, nil)
	if !errors.Is(err, auth.ErrWAPBaseSiteModifyWMLInfoPending) || b.reads != 0 || b.writes != 0 {
		t.Fatal("missing display prerequisite allowed a write")
	}
}
