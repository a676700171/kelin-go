package httpapp

import (
	"bytes"
	"database/sql"
	"errors"
	"image/color"
	"image/gif"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type adminLayoutTipHTTPOwnedReceipt struct {
	Name         string                    `json:"name"`
	Boundary     string                    `json:"boundary"`
	Method       string                    `json:"method"`
	URL          string                    `json:"url"`
	Status       int                       `json:"status"`
	ContentType  string                    `json:"content_type"`
	BodyBytes    int                       `json:"body_bytes"`
	BodySHA256   string                    `json:"body_sha256"`
	CookieSHA256 string                    `json:"cookie_jar_sha256"`
	Before       map[string]string         `json:"full_table_rows_ddl_before_sha256"`
	After        map[string]string         `json:"full_table_rows_ddl_after_sha256"`
	Prefixes     []homepageFullOwnedPrefix `json:"actual_native_exec_prefixes"`
}

// This helper is called only by the existing opt-in owned-database gate.
// Authentication crosses HTTP and the standard cookie jar, never session APIs.
func adminLayoutTipHTTPOwnedAcceptance(t *testing.T, flow LegacyFlow, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard) []adminLayoutTipHTTPOwnedReceipt {
	t.Helper()
	password := os.Getenv("KELIN_TEST_ADMIN_LAYOUT_HTTP_PASSWORD")
	if password == "" || queryDB == nil || commandDB == nil || guard == nil || guard.base == nil || flow.WAPSettings == nil {
		t.Fatal("layout HTTP owned prerequisites missing")
	}
	if !regexp.MustCompile(`^kelin_charge_sequence_verify_[0-9a-f]{32}$`).MatchString(guard.base.schema) || guard.base.source {
		t.Fatal("layout HTTP requires existing owned acceptance schema")
	}
	for _, db := range []*sql.DB{queryDB, commandDB} {
		var catalog, uuid string
		if err := db.QueryRow("SELECT DATABASE(),@@server_uuid").Scan(&catalog, &uuid); err != nil || catalog != guard.base.schema || uuid != guard.base.serverUUID {
			t.Fatal("layout HTTP owned pool identity mismatch")
		}
	}
	guard.mu.Lock()
	capture := guard.capture
	guard.mu.Unlock()
	if !capture {
		t.Fatal("layout HTTP native guard capture must already be enabled")
	}
	flow.Users.DB, flow.AdminCheckCode = commandDB, "1"
	runtime, err := NewLegacySiteRuntime(flow)
	if err != nil {
		t.Fatal("layout HTTP runtime initialization failed")
	}
	server := httptest.NewServer(Router(runtime, PendingAuthenticator{}, flow))
	defer server.Close()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal("layout HTTP cookie jar initialization failed")
	}
	client := &http.Client{Jar: jar, Timeout: 150 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	baseURL, err := url.Parse(server.URL)
	if err != nil || baseURL.Hostname() != "127.0.0.1" {
		t.Fatal("layout HTTP requires signed 127.0.0.1 host")
	}
	var receipts []adminLayoutTipHTTPOwnedReceipt
	request := func(name, method, path string, form url.Values, login bool, classExpected ...adminLayoutClassTipHTTPExpectation) ([]byte, adminLayoutTipHTTPOwnedReceipt) {
		t.Helper()
		before := homepageFullOwnedWitness(t, queryDB)
		guard.mu.Lock()
		guard.caseName = "layout-router-http:" + name
		start := len(guard.prefixes)
		guard.mu.Unlock()
		encoded := ""
		if form != nil {
			encoded = form.Encode()
			if login {
				cp936 := url.Values{}
				for key, values := range form {
					for _, value := range values {
						data, encodingErr := legacy.EncodeSQLVarCharCP936(legacy.TextFromString(value))
						if encodingErr != nil {
							t.Fatal("layout HTTP login form encoding failed")
						}
						cp936.Add(key, string(data))
					}
				}
				encoded = cp936.Encode()
			}
		}
		req, requestErr := http.NewRequest(method, server.URL+path, strings.NewReader(encoded))
		if requestErr != nil {
			t.Fatal("layout HTTP request construction failed", name)
		}
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		response, requestErr := client.Do(req)
		if requestErr != nil {
			t.Fatal("layout HTTP transport failed", name)
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 2<<20))
		closeErr := response.Body.Close()
		if readErr != nil || closeErr != nil || len(body) == 2<<20 {
			t.Fatal("layout HTTP response read failed", name)
		}
		after := homepageFullOwnedWitness(t, queryDB)
		guard.mu.Lock()
		prefixes, observationErr := slices.Clone(guard.prefixes[start:]), guard.observationError
		guard.mu.Unlock()
		if observationErr != nil {
			t.Fatal("layout HTTP native observation failed", name)
		}
		item := adminLayoutTipHTTPOwnedReceipt{
			Name: name, Boundary: "Actual Gin Router + BasePage lifecycle + HTTP captcha/login/cookie jar + original form rendering + saved-owner native DAL. Owned schema only; no browser cross-frame execution claim.",
			Method: method, URL: server.URL + path, Status: response.StatusCode, ContentType: response.Header.Get("Content-Type"), BodyBytes: len(body),
			BodySHA256: homepageFullReadonlyHash(body), CookieSHA256: homepageFullReadonlyJSONHash(jar.Cookies(baseURL)),
			Before: homepageFullOwnedHashes(before), After: homepageFullOwnedHashes(after), Prefixes: prefixes,
		}
		if len(classExpected) != 0 {
			if login || len(classExpected) != 1 {
				t.Fatal("class tip HTTP expectation shape differs", name)
			}
			adminLayoutClassTipNativeWitness(t, name, before, after, prefixes, classExpected[0])
			item.Boundary = "Actual authenticated Router + BasePage + nonroot AddTop/AddDown Page_Load + saved-owner native DAL + entire original form; natural captcha/cookie jar, exact matched rows/eight-table prefix and session-site scope. No independent original full HTTP or browser cross-frame equivalence claim."
		} else {
			adminLayoutTipHTTPWitness(t, name, before, after, login, "")
		}
		if !login && !strings.Contains(name, "save") && (len(prefixes) != 0 || !reflect.DeepEqual(before, after)) {
			t.Fatal("layout HTTP read/rejection wrote native rows", name)
		}
		receipts = append(receipts, item)
		t.Logf("layout HTTP case=%s status=%d body_sha256=%s native_exec=%d", name, item.Status, item.BodySHA256, len(prefixes))
		return body, item
	}
	loginBody, loginGet := request("admin-login-get", http.MethodGet, "/Admin/Login.aspx", nil, false)
	if loginGet.Status != http.StatusOK || !bytes.Contains(loginBody, []byte("ActionStatus")) || len(jar.Cookies(baseURL)) == 0 {
		t.Fatal("layout HTTP login form/cookie unavailable")
	}
	cookieHash := loginGet.CookieSHA256
	imageBody, captcha := request("admin-captcha-gif", http.MethodGet, "/Admin/CreatImage.aspx", nil, false)
	if captcha.Status != http.StatusOK || !strings.EqualFold(captcha.ContentType, "image/gif") || captcha.CookieSHA256 != cookieHash {
		t.Fatal("layout HTTP captcha response/cookie differs")
	}
	code, err := decodeAdminLayoutTipHTTPGIF(imageBody)
	if err != nil {
		t.Fatal("layout HTTP captcha pixel decoding failed")
	}
	loginBody, loginPost := request("admin-login-post", http.MethodPost, "/Admin/Login.aspx", url.Values{
		"ActionStatus": {"login"}, "UserName": {"wap"}, "Password": {password}, "CheckCode": {code},
	}, true)
	if loginPost.Status != http.StatusOK || string(loginBody) != adminSuccessScript || loginPost.CookieSHA256 != cookieHash {
		t.Fatal("layout HTTP actual administrator login failed", loginPost.Status, loginPost.BodySHA256)
	}
	logWrites := 0
	for _, prefix := range loginPost.Prefixes {
		if prefix.Error != "" || prefix.ResultError != "" || prefix.RowsAffected == nil || *prefix.RowsAffected != 1 {
			t.Fatal("layout HTTP login native result differs")
		}
		switch prefix.NativeSQL {
		case "INSERT INTO wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip) VALUES (?,?,?,2,'\u767b\u5f55\u6210\u529f!',?)":
			logWrites++
		case "UPDATE `user` SET SidTimeOut = ? WHERE siteid = ? AND userid = ?":
		default:
			t.Fatal("layout HTTP login reached unexpected native statement")
		}
	}
	if logWrites != 1 || len(loginPost.Prefixes) > 2 {
		t.Fatal("layout HTTP original login log was not written exactly once")
	}
	patterns, err := flow.WAPSettings.GetAppString(legacy.TextFromString("KL_In"))
	if err != nil {
		t.Fatal("layout HTTP original filter configuration unavailable")
	}
	const success = "<script>alert('\u66f4\u65b0\u6210\u529f!!!');window.parent.preview1.location.reload();</script>"
	assertForm := func(body []byte, item adminLayoutTipHTTPOwnedReceipt, down, saved bool, top legacy.Text) {
		t.Helper()
		state := &auth.AdminLayoutTipState{ClassID: legacy.TextFromString("0"), Top: top}
		want := expectedAdminLayoutTipText(t, readAdminLayoutTipTemplate(t, down), state, legacy.TextFromString("1000")).String()
		if saved {
			want = success + want
		}
		if item.Status != http.StatusOK || item.ContentType != "text/html; charset=utf-8" || string(body) != want || item.CookieSHA256 != cookieHash {
			t.Fatal("layout HTTP entire original form/state/cookie differs", item.Name, item.Status, item.BodySHA256)
		}
	}
	readTip := func(down bool) legacy.Text {
		t.Helper()
		column := "siteuptip"
		if down {
			column = "sitedowntip"
		}
		var value sql.NullString
		if err := queryDB.QueryRow("SELECT `" + column + "` FROM `user` WHERE userid=1000").Scan(&value); err != nil {
			t.Fatal("layout HTTP owned root tip read failed")
		}
		return legacy.TextFromString(value.String)
	}
	for _, down := range []bool{false, true} {
		name, path, column, input := "root-top", "/Admin/AddTop.aspx?siteid=1000&classid=0", "siteuptip", "\u9876\u90e8\r\n<b>&amp;\"'$[br]\U0001f642</b>"
		if down {
			name, path, column, input = "root-down", "/Admin/AddDown.aspx?siteid=1000&classid=0", "sitedowntip", "\u5e95\u90e8\r\n<a>&\"'$[br]\U0001f642</a>"
		}
		original := readTip(down)
		body, item := request(name+"-get", http.MethodGet, path, nil, false)
		assertForm(body, item, down, false, original)
		filtered, err := (legacy.InputFilter{KLIn: patterns.String()}).Admin(legacy.TextFromString(input))
		if err != nil {
			t.Fatal("layout HTTP original filter expectation failed")
		}
		postTop, err := auth.AdminLayoutURLtoWAP(filtered)
		if err != nil {
			t.Fatal("layout HTTP original URLtoWAP expectation failed")
		}
		stored, err := legacy.ClassSQLText(postTop, 0)
		if err != nil {
			t.Fatal("layout HTTP original non-N storage expectation failed")
		}
		beforeSave := homepageFullOwnedWitness(t, queryDB)
		// The form's hidden classid wins over the conflicting query value.
		body, item = request(name+"-save", http.MethodPost, strings.Replace(path, "classid=0", "classid=1", 1), url.Values{"Action": {"add"}, "classid": {"0"}, "top": {input}}, false)
		assertForm(body, item, down, true, postTop)
		afterSave := homepageFullOwnedWitness(t, queryDB)
		adminLayoutTipHTTPWitness(t, name+"-save-target", beforeSave, afterSave, false, column)
		if len(item.Prefixes) != 1 || item.Prefixes[0].NativeSQL != "UPDATE `user` SET `"+column+"`=? WHERE `userid`=CAST(? AS DECIMAL(38,0))" || item.Prefixes[0].RowsAffected == nil || *item.Prefixes[0].RowsAffected != 1 || item.Prefixes[0].Error != "" || item.Prefixes[0].ResultError != "" || readTip(down).String() != stored {
			t.Fatal("layout HTTP native save/storage/matched row differs", name)
		}
		body, item = request(name+"-readback", http.MethodGet, path, nil, false)
		assertForm(body, item, down, false, legacy.TextFromString(stored))
	}
	body, item := request("action-uppercase-rejected", http.MethodPost, "/Admin/AddTop.aspx?siteid=1000&classid=0", url.Values{"Action": {"ADD"}, "top": {"must-not-write"}}, false)
	assertForm(body, item, false, false, readTip(false))
	body, item = request("classid-nonnumeric-rejected", http.MethodPost, "/Admin/AddTop.aspx?siteid=1000&classid=bad", url.Values{"Action": {"add"}, "top": {"must-not-write"}}, false)
	if item.Status != http.StatusOK || !bytes.Contains(body, []byte("\u53c2\u6570")) || bytes.Contains(body, []byte("<form")) || bytes.Contains(body, []byte(success)) || item.CookieSHA256 != cookieHash {
		t.Fatal("layout HTTP numeric rejection differs", item.Status, item.BodySHA256)
	}
	var absent int
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `class` WHERE `classid`=?", adminLayoutClassTipHTTPAbsent).Scan(&absent); err != nil || absent != 0 {
		t.Fatal("layout HTTP positive class must be absent; no fixture repair", err)
	}
	body, item = request("absent-positive-class-zero-row-save", http.MethodPost, "/Admin/AddDown.aspx?siteid=1000&classid=9000004", url.Values{"Action": {"add"}, "top": {"absent"}}, false, adminLayoutClassTipHTTPExpectation{ID: adminLayoutClassTipHTTPAbsent, SiteID: 1000, Column: "sitedowntip", Stored: "absent", Saving: true})
	want := success + expectedAdminLayoutTipText(t, readAdminLayoutTipTemplate(t, true), &auth.AdminLayoutTipState{ClassID: legacy.TextFromString("9000004"), Top: legacy.TextFromString("absent")}, legacy.TextFromString("1000")).String()
	if item.Status != http.StatusOK || item.ContentType != "text/html; charset=utf-8" || string(body) != want || item.CookieSHA256 != cookieHash {
		t.Fatal("layout HTTP zero-match must emit original success and complete form", item.Status, item.BodySHA256)
	}
	if len(receipts) != 12 {
		t.Fatal("layout HTTP original root collector count changed", len(receipts))
	}
	if os.Getenv("KELIN_TEST_ADMIN_LAYOUT_CLASS_TIP_OWNED") == "1" {
		adminLayoutClassTipHTTPOwnedCases(t, queryDB, commandDB, guard, patterns, cookieHash, request)
		if len(receipts) != 40 {
			t.Fatal("layout HTTP root/class combined exact receipt count differs", len(receipts))
		}
	}
	return receipts
}

// Compare rows by primary key because the shared full witness sorts all cells.
func adminLayoutTipHTTPWitness(t *testing.T, name string, before, after map[string]homepageChargeTableWitness, login bool, tipColumn string) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatal("layout HTTP witness table set changed", name)
	}
	for table, old := range before {
		current, ok := after[table]
		if !ok || !reflect.DeepEqual(old.Rows.Columns, current.Rows.Columns) {
			t.Fatal("layout HTTP table/columns changed", name, table)
		}
		if old.DDL != current.DDL {
			// A real login INSERT advances only wap_log's allocator, not schema.
			allocator := regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)
			if !login || table != "wap_log" || allocator.ReplaceAllString(old.DDL, "") != allocator.ReplaceAllString(current.DDL, "") {
				t.Fatal("layout HTTP DDL changed", name, table)
			}
		}
		if table != "user" && !(login && table == "wap_log") {
			if !reflect.DeepEqual(old.Rows, current.Rows) {
				t.Fatal("layout HTTP unrelated table changed", name, table)
			}
			continue
		}
		key := "userid"
		if table == "wap_log" {
			key = "id"
		}
		id := slices.Index(old.Rows.Columns, key)
		if id < 0 {
			t.Fatal("layout HTTP witness primary key missing", name, table)
		}
		newRows := map[string][]sql.NullString{}
		for _, row := range current.Rows.Rows {
			if !row[id].Valid || newRows[row[id].String] != nil {
				t.Fatal("layout HTTP witness primary key invalid", name, table)
			}
			newRows[row[id].String] = row
		}
		for _, row := range old.Rows.Rows {
			newRow, exists := newRows[row[id].String]
			if !exists || len(row) != len(newRow) {
				t.Fatal("layout HTTP existing row removed/reshaped", name, table)
			}
			for column, cell := range row {
				allowed := table == "user" && row[id].String == "1000" && (old.Rows.Columns[column] == tipColumn || login && strings.EqualFold(old.Rows.Columns[column], "SidTimeOut"))
				if !allowed && !reflect.DeepEqual(cell, newRow[column]) {
					// Only the original tip collector defers its exact target proof.
					deferredTip := tipColumn == "" && (name == "root-top-save" && old.Rows.Columns[column] == "siteuptip" || name == "root-down-save" && old.Rows.Columns[column] == "sitedowntip")
					if deferredTip && table == "user" && row[id].String == "1000" {
						continue
					}
					t.Fatal("layout HTTP unrelated row/cell changed", name, table, old.Rows.Columns[column])
				}
			}
			delete(newRows, row[id].String)
		}
		if table == "user" && len(newRows) != 0 || table == "wap_log" && len(newRows) != 1 {
			t.Fatal("layout HTTP native row count differs", name, table)
		}
		if table == "wap_log" {
			for _, row := range newRows {
				for field, want := range map[string]string{"siteid": "1000", "oper_userid": "1000", "oper_type": "2", "log_info": "\u767b\u5f55\u6210\u529f!", "oper_ip": "127.0.0.1"} {
					index := slices.Index(old.Rows.Columns, field)
					if index < 0 || !row[index].Valid || row[index].String != want {
						t.Fatal("layout HTTP new login log field differs", name, field)
					}
				}
			}
		}
	}
}

// Decode only the returned GIF's colored glyph pixels. White noise is unknown;
// all remaining pixels must uniquely fit one digit, without guessing a seed.
func decodeAdminLayoutTipHTTPGIF(data []byte) (string, error) {
	img, err := gif.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() != 70 || img.Bounds().Dy() != 20 {
		return "", errors.New("invalid captcha image")
	}
	glyphs := [10][7]byte{
		{14, 17, 19, 21, 25, 17, 14}, {4, 12, 4, 4, 4, 4, 14},
		{14, 17, 1, 2, 4, 8, 31}, {30, 1, 1, 14, 1, 1, 30},
		{2, 6, 10, 18, 31, 2, 2}, {31, 16, 16, 30, 1, 1, 30},
		{14, 16, 16, 30, 17, 17, 14}, {31, 1, 2, 4, 8, 8, 8},
		{14, 17, 17, 14, 17, 17, 14}, {14, 17, 17, 15, 1, 1, 14},
	}
	colors := [4]color.RGBA{{0, 0, 255, 255}, {42, 42, 213, 255}, {85, 85, 170, 255}, {128, 128, 128, 255}}
	result := make([]byte, 4)
	for position := range 4 {
		matches := 0
		for digit, rows := range glyphs {
			valid := true
			for row, bits := range rows {
				for column := range 5 {
					wantInk := bits&(1<<(4-column)) != 0
					for dy := range 2 {
						for dx := range 2 {
							pixel := color.RGBAModel.Convert(img.At(2+position*11+column*2+dx, 3+row*2+dy)).(color.RGBA)
							if pixel == (color.RGBA{255, 255, 255, 255}) {
								continue
							}
							if (pixel == colors[min(row/2, 3)]) != wantInk {
								valid = false
							}
						}
					}
				}
			}
			if valid {
				matches++
				result[position] = byte('0' + digit)
			}
		}
		if matches != 1 {
			return "", errors.New("ambiguous captcha glyph")
		}
	}
	return string(result), nil
}

func TestAdminLayoutTipHTTPGIFPixelDecoder(t *testing.T) {
	for seed := int32(0); seed < 100; seed++ {
		for _, code := range []string{"0123", "4567", "8901", "7777", "9999"} {
			data, err := renderAdminCaptcha(code, legacy.NewFrameworkRandom(seed))
			if err != nil {
				t.Fatal("captcha image fixture generation failed")
			}
			got, err := decodeAdminLayoutTipHTTPGIF(data)
			if err != nil || got != code {
				t.Fatal("captcha pixel decoder mismatch")
			}
		}
	}
	if _, err := decodeAdminLayoutTipHTTPGIF([]byte("not-a-gif")); err == nil {
		t.Fatal("captcha decoder accepted invalid image")
	}
}
