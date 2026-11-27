package httpapp

import (
	"bytes"
	"database/sql"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func adminPreviewHTTPOwnedAcceptance(t *testing.T, flow LegacyFlow, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard) ([]adminLayoutTipHTTPOwnedReceipt, []adminLayoutTipHTTPOwnedReceipt) {
	t.Helper()
	password := os.Getenv("KELIN_TEST_ADMIN_LAYOUT_HTTP_PASSWORD")
	if password == "" || queryDB == nil || commandDB == nil || guard == nil || guard.base == nil || guard.base.source || !homepageChargeSchemaName.MatchString(guard.base.schema) {
		t.Fatal("preview HTTP requires existing owned acceptance prerequisites")
	}
	flow.Users.DB = commandDB
	runtime, err := NewLegacySiteRuntime(flow)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(Router(runtime, PendingAuthenticator{}, flow))
	defer server.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 150 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	base, _ := url.Parse(server.URL)
	var receipts []adminLayoutTipHTTPOwnedReceipt
	perform := func(name, method, path string, values url.Values, login bool, statuses ...int) []byte {
		t.Helper()
		before := homepageFullOwnedWitness(t, queryDB)
		guard.mu.Lock()
		guard.caseName = "preview-router-http:" + name
		start := len(guard.prefixes)
		guard.mu.Unlock()
		if login {
			encoded := url.Values{}
			for key, list := range values {
				for _, value := range list {
					data, err := legacy.EncodeSQLVarCharCP936(legacy.TextFromString(value))
					if err != nil {
						t.Fatal("preview login encoding failed")
					}
					encoded.Add(key, string(data))
				}
			}
			values = encoded
		}
		request, err := http.NewRequest(method, server.URL+path, strings.NewReader(values.Encode()))
		if err != nil {
			t.Fatal("preview request construction failed")
		}
		if method == http.MethodPost {
			request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if strings.HasPrefix(name, "position-") || strings.HasPrefix(name, "class-position-") {
				request.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
			}
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatal("preview HTTP failed", name)
		}
		body, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
		response.Body.Close()
		if err != nil || len(body) == 2<<20 {
			t.Fatal("preview response read failed", name)
		}
		after := homepageFullOwnedWitness(t, queryDB)
		guard.mu.Lock()
		prefixes, observation := slices.Clone(guard.prefixes[start:]), guard.observationError
		guard.mu.Unlock()
		if observation != nil {
			t.Fatal("preview native observation failed", name)
		}
		writeColumn := ""
		if strings.HasPrefix(name, "position-") {
			writeColumn = "siteposition"
		}
		styleWrite := strings.HasPrefix(name, "style-")
		classWrite := strings.HasPrefix(name, "class-position-") || strings.HasPrefix(name, "class-order-")
		if classWrite {
			adminIndexClassHTTPWitness(t, name, before, after, prefixes, values)
		} else if styleWrite {
			if response.StatusCode != http.StatusOK {
				t.Fatal("style HTTP failed before success", name, response.StatusCode, prefixes)
			}
			id, err := strconv.ParseInt(values.Get("css"), 10, 64)
			if err != nil {
				t.Fatal("style witness input ID invalid")
			}
			adminIndexStyleTargetWitness(t, name, before, after, id, 1000, 0)
			if len(prefixes) != 2 || !reflect.DeepEqual(prefixes[0].Before, homepageFullOwnedHashes(before)) || !reflect.DeepEqual(prefixes[0].After, prefixes[1].Before) || !reflect.DeepEqual(prefixes[1].After, homepageFullOwnedHashes(after)) {
				t.Fatal("style HTTP original two-prefix committed chain differs", name)
			}
			for _, prefix := range prefixes {
				if prefix.Error != "" || prefix.ResultError != "" || prefix.RowsAffected == nil {
					t.Fatal("style HTTP actual Exec failed", name)
				}
			}
		} else {
			adminLayoutTipHTTPWitness(t, name, before, after, login, writeColumn)
		}
		if !login && writeColumn == "" && !styleWrite && !classWrite && (!reflect.DeepEqual(before, after) || len(prefixes) != 0) {
			t.Fatal("read-only preview changed owned data", name)
		}
		wantStatus := http.StatusOK
		if len(statuses) != 0 {
			wantStatus = statuses[0]
		}
		if response.StatusCode != wantStatus {
			t.Fatal("preview status differs", name, response.StatusCode)
		}
		receipts = append(receipts, adminLayoutTipHTTPOwnedReceipt{
			Name: name, Boundary: "Actual Router + BasePage + native full style DAL + original ASPX; natural captcha login; no cross-frame/GDI equivalence claim", Method: method, URL: server.URL + path, Status: response.StatusCode, ContentType: response.Header.Get("Content-Type"), BodyBytes: len(body), BodySHA256: homepageFullReadonlyHash(body), CookieSHA256: homepageFullReadonlyJSONHash(jar.Cookies(base)), Before: homepageFullOwnedHashes(before), After: homepageFullOwnedHashes(after), Prefixes: prefixes,
		})
		return body
	}
	perform("preview-login-get", http.MethodGet, "/Admin/Login.aspx", nil, false)
	image := perform("preview-captcha-gif", http.MethodGet, "/Admin/CreatImage.aspx", nil, false)
	code, err := decodeAdminLayoutTipHTTPGIF(image)
	if err != nil {
		t.Fatal("preview captcha pixel decoder failed")
	}
	body := perform("preview-login-post", http.MethodPost, "/Admin/Login.aspx", url.Values{"ActionStatus": {"login"}, "UserName": {"wap"}, "Password": {password}, "CheckCode": {code}}, true)
	if string(body) != adminSuccessScript {
		t.Fatal("preview actual administrator login failed")
	}
	for _, input := range []struct{ method, path, form, want string }{
		{http.MethodGet, "/Admin/ubb.aspx", "", ""},
		{http.MethodGet, "/Admin/UBB.aspx?types=WEB", "", "WEB"},
		{http.MethodPost, "/ADMIN/ubb.aspx?types=WEB", "types=wap", "wap"},
	} {
		values, _ := url.ParseQuery(input.form)
		body := perform("ubb-"+input.method+"-"+input.want, input.method, input.path, values, false)
		v := legacy.TextFromString(input.want)
		if !bytes.Equal(body, []byte(expectedAdminUBB(t, [2]legacy.Text{v, v}, legacy.TextFromString(server.URL+"/")).String())) {
			t.Fatal("native UBB complete original output differs")
		}
	}
	var timeout string
	if err := queryDB.QueryRow("SELECT SidTimeOut FROM `user` WHERE userid=1000 AND siteid=1000").Scan(&timeout); err != nil || timeout == "" {
		t.Fatal("preview owned natural login SID missing")
	}
	sid, err := legacy.EncodeSIDPayload("1000_888_1000_0_" + timeout)
	if err != nil {
		t.Fatal(err)
	}
	sid += "-2-0-0-0-500"
	// Independent native projection is only the template expectation. Production
	// still reads and hydrates all ten original model columns, without LIMIT.
	rows, err := queryDB.Query("SELECT `id`,`style_type`,`style_name` FROM `wap2_style` WHERE `siteid`=1000 AND `issystem`<>1 ORDER BY `rank` ASC")
	if err != nil {
		t.Fatal(err)
	}
	var list []*auth.WAP2StyleModel
	for rows.Next() {
		m := &auth.WAP2StyleModel{}
		var name sql.NullString
		if err := rows.Scan(&m.ID, &m.StyleType, &name); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		m.StyleName = legacy.TextFromString(name.String)
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	rows.Close()
	enabled, err := flow.WAPCache.Text("enabled")
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		body := perform("site-preview-"+method, method, "/Admin/SitePreview.aspx?siteid=9999", nil, false)
		// Domain has its original empty getter default in this current native
		// login context; do not fabricate a Host fallback or patch login here.
		want := expectedSitePreview(t, list, legacy.TextFromString("1000"), legacy.TextFromString(sid), legacy.Text{}, enabled)
		if !bytes.Equal(body, []byte(want.String())) {
			t.Fatal("native SitePreview complete original output differs", method)
		}
	}
	t.Logf("preview native HTTP: %d requests; %d owned custom style rows; zero preview writes", len(receipts), len(list))
	previewReceipts := slices.Clone(receipts)
	var editReceipts []adminLayoutTipHTTPOwnedReceipt
	if os.Getenv("KELIN_TEST_ADMIN_INDEX_EDIT_HTTP_OWNED") == "1" {
		var siteName sql.NullString
		if err := queryDB.QueryRow("SELECT `sitename` FROM `user` WHERE `userid`=1000 AND `siteid`=1000").Scan(&siteName); err != nil {
			t.Fatal("owned root name projection failed")
		}
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			body := perform("wap-index-edit-"+method, method, "/Admin/WapIndexEdit.aspx?siteid=9999&classid=0", nil, false)
			// Independently match every original static byte and known template
			// expression. CSS and ToWML are reached production dependencies, not
			// an independent whole-original-HTTP oracle; inspect their output below.
			values := []legacy.Text{nil, legacy.TextFromString("0"), legacy.TextFromString(siteName.String), legacy.TextFromString("1000"), legacy.TextFromString("0"), legacy.TextFromString(server.URL + "/"), legacy.TextFromString("1000"), legacy.TextFromString("0"), legacy.TextFromString(sid), legacy.TextFromString("0"), legacy.TextFromString("0"), legacy.TextFromString("0"), legacy.TextFromString("0"), nil, legacy.TextFromString("0")}
			chunks := expectedWapIndexEditChunks(t, readWapIndexEditTemplate(t), func(index, _ int) legacy.Text { return values[index] })
			pattern := "(?s)^"
			for index, chunk := range chunks {
				if index == 1 || index == 27 {
					pattern += "(.*?)"
				} else {
					pattern += regexp.QuoteMeta(chunk.String())
				}
			}
			match := regexp.MustCompile(pattern + "$").FindSubmatch(body)
			if len(match) != 3 || len(match[1]) == 0 || !bytes.Contains(match[2], []byte("gototop(0,''")) || !bytes.Contains(match[2], []byte("gotodown(0,''")) || !bytes.Contains(match[2], []byte("selectid3('0','")) || bytes.Contains(body, []byte("LEGACY_COMPATIBILITY_PENDING")) {
				t.Fatal("native root edit original skeleton/CSS/ToWML output differs", method)
			}
		}
		for _, input := range []struct{ action, key, value string }{{"Updpostion", "siteposition", "left"}, {"updismodel", "css", "1"}, {"Order", "moveid", "1_2_3_4"}} {
			perform("wap-index-edit-case-sensitive-"+input.action, http.MethodPost, "/ADMIN/wapindexedit.aspx?classid=0", url.Values{"action": {input.action}, input.key: {input.value}}, false)
		}
		for _, input := range []struct{ action, key, value string }{{"updIsModel", "css", "bad"}, {"order", "moveid", "bad"}} {
			perform("wap-index-edit-pending-"+input.action, http.MethodPost, "/ADMIN/wapindexedit.aspx?classid=0", url.Values{"action": {input.action}, input.key: {input.value}}, false, http.StatusServiceUnavailable)
		}
		if os.Getenv("KELIN_TEST_ADMIN_INDEX_POSITION_OWNED") == "1" {
			for _, input := range []struct{ name, value string }{
				{"left-save", "left"}, {"same-value", "left"}, {"unicode-nvarchar", "\u4e2d\U0001f600"}, {"trailing-space-overflow", "aaaaaaaaaa "},
			} {
				perform("position-"+input.name, http.MethodPost, "/ADMIN/wapindexedit.aspx?siteid=9999&classid=0", url.Values{"action": {"updpostion"}, "siteposition": {input.value}}, false)
				var stored sql.NullString
				want := input.value
				if input.name == "trailing-space-overflow" {
					want = "aaaaaaaaaa"
				}
				if err := queryDB.QueryRow("SELECT siteposition FROM `user` WHERE userid=1000").Scan(&stored); err != nil || !stored.Valid || stored.String != want {
					t.Fatal("position HTTP saved original filtered Unicode/space differs", input.name)
				}
				item := receipts[len(receipts)-1]
				if len(item.Prefixes) != 1 || item.Prefixes[0].RowsAffected == nil || *item.Prefixes[0].RowsAffected != 1 || item.Prefixes[0].Error != "" || item.Prefixes[0].ResultError != "" {
					t.Fatal("position HTTP must execute one actual matched-row statement", input.name)
				}
				if input.name == "same-value" && !reflect.DeepEqual(item.Before, item.After) {
					t.Fatal("same-value position changed data")
				}
				body := perform("wap-index-edit-position-readback-"+input.name, http.MethodGet, "/Admin/WapIndexEdit.aspx?classid=0", nil, false)
				if !bytes.Contains(body, []byte("<p align=\""+want+"\">")) {
					t.Fatal("position HTTP output readback differs", input.name)
				}
			}
			body := perform("position-non-space-overflow", http.MethodPost, "/Admin/WapIndexEdit.aspx?classid=0", url.Values{"action": {"updpostion"}, "siteposition": {"aaaaaaaaaaa"}}, false, http.StatusServiceUnavailable)
			item := receipts[len(receipts)-1]
			if !reflect.DeepEqual(item.Before, item.After) || len(item.Prefixes) != 1 || item.Prefixes[0].Error == "" || !bytes.Contains(body, []byte("LEGACY_COMPATIBILITY_PENDING")) {
				t.Fatal("position HTTP overflow changed data or pretended to save")
			}
		}
		if os.Getenv("KELIN_TEST_ADMIN_INDEX_STYLE_OWNED") == "1" {
			if len(list) < 2 {
				t.Fatal("style HTTP requires two copied original custom styles; no fixture repair")
			}
			for _, input := range []struct {
				name string
				id   int64
			}{
				{"custom-select", list[0].ID}, {"same-selected", list[0].ID}, {"other-custom", list[len(list)-1].ID}, {"missing-style", -9223372036854775808},
			} {
				perform("style-"+input.name, http.MethodPost, "/Admin/WapIndexEdit.aspx?siteid=9999&classid=0", url.Values{"action": {"updIsModel"}, "css": {strconv.FormatInt(input.id, 10)}}, false)
				for _, model := range list {
					model.StyleType = 0
					if model.ID == input.id {
						model.StyleType = 1
					}
				}
				body := perform("site-preview-style-readback-"+input.name, http.MethodGet, "/Admin/SitePreview.aspx?siteid=9999", nil, false)
				want := expectedSitePreview(t, list, legacy.TextFromString("1000"), legacy.TextFromString(sid), legacy.Text{}, enabled)
				if !bytes.Equal(body, []byte(want.String())) {
					t.Fatal("style original preview selected-state readback differs", input.name)
				}
			}
		}
		if os.Getenv("KELIN_TEST_ADMIN_INDEX_CLASS_OWNED") == "1" {
			classID := strconv.FormatInt(adminIndexClassOwnedFirst, 10)
			for _, input := range []struct{ name, value, stored string }{
				{"right-save", "right", "right"}, {"same-value", "right", "right"}, {"unicode-nvarchar", "\u4e2d\U0001f600", "\u4e2d\U0001f600"},
				{"trailing-space-overflow", strings.Repeat("a", 50) + " ", strings.Repeat("a", 50)},
			} {
				perform("class-position-"+input.name, http.MethodPost, "/Admin/WapIndexEdit.aspx?siteid=9999&classid="+classID, url.Values{"action": {"updpostion"}, "classid": {classID}, "siteposition": {input.value}}, false)
				item := receipts[len(receipts)-1]
				if input.name == "same-value" && !reflect.DeepEqual(item.Before, item.After) {
					t.Fatal("same-value class position changed data")
				}
				body := perform("wap-index-edit-class-position-readback-"+input.name, http.MethodGet, "/Admin/WapIndexEdit.aspx?classid="+classID, nil, false)
				if !bytes.Contains(body, []byte("<p align=\""+input.stored+"\">")) {
					t.Fatal("class position original HTTP output readback differs", input.name)
				}
			}
			for _, input := range []struct {
				name, move, site string
				status           int
				ranks            [2]int64
			}{
				{"pair-swap", "9000001_1_9000002_2", "9999", http.StatusOK, [2]int64{2, 1}},
				{"zero-match", "-9223372036854775808_1_-9223372036854775808_2", "9999", http.StatusOK, [2]int64{2, 1}},
				{"cross-site", "9000003_3_9000003_7", "2000", http.StatusOK, [2]int64{2, 1}},
				{"second-parse-failure", "9000001_bad_9000002_7", "9999", http.StatusServiceUnavailable, [2]int64{7, 1}},
				{"pair-restore", "9000001_2_9000002_1", "9999", http.StatusOK, [2]int64{1, 2}},
			} {
				body := perform("class-order-"+input.name, http.MethodPost, "/Admin/WapIndexEdit.aspx?siteid="+input.site+"&classid=0", url.Values{"action": {"order"}, "moveid": {input.move}}, false, input.status)
				if input.status == http.StatusServiceUnavailable && !bytes.Contains(body, []byte("LEGACY_COMPATIBILITY_PENDING")) {
					t.Fatal("class order second Parse failure must preserve pending HTTP error boundary")
				}
				body = perform("wap-index-edit-class-order-readback-"+input.name, http.MethodGet, "/Admin/WapIndexEdit.aspx?classid=0", nil, false)
				adminIndexClassHTTPRankReadback(t, input.name, body, input.ranks)
			}
		}
		editReceipts = slices.Clone(receipts[len(previewReceipts):])
		for i := range editReceipts {
			editReceipts[i].Boundary = "Actual authenticated Router + complete edit Page_Load + original template; root/class position, default-style and class order saves/readback when enabled; natural session scope, zero-match and partial commit witnesses; case-sensitive no-write branches; HTTP error page not yet original-equivalent; no independent original full HTTP oracle"
		}
		t.Logf("index edit native HTTP: %d requests; original root skeleton/CSS/ToWML; root/class position, style and class order native save/readback when enabled; original error page pending", len(editReceipts))
	}
	return previewReceipts, editReceipts
}
