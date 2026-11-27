package httpapp

import (
	"bytes"
	"database/sql"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// BasePage strips '-' before its Int64 IsNumeric check, so MININT is not a
// reachable HTTP save input even though the native Page_Load/DAL accepts it.
const adminLayoutClassTipHTTPAbsent int64 = 9000004

func adminLayoutClassTipHTTPOwnedCases(t *testing.T, queryDB, commandDB *sql.DB, guard *homepageFullOwnedCommandGuard, patterns legacy.Text, cookieHash string, request func(string, string, string, url.Values, bool, ...adminLayoutClassTipHTTPExpectation) ([]byte, adminLayoutTipHTTPOwnedReceipt)) {
	t.Helper()
	adminLayoutClassTipOwnedPrerequisites(t, queryDB, commandDB, guard)
	var absent int
	if err := queryDB.QueryRow("SELECT COUNT(*) FROM `class` WHERE `classid`=?", adminLayoutClassTipHTTPAbsent).Scan(&absent); err != nil || absent != 0 {
		t.Fatal("class tip HTTP positive zero-match fixture must be absent; no repair", err)
	}
	count := 0
	assertForm := func(body []byte, item adminLayoutTipHTTPOwnedReceipt, down, saved bool, classID string, top legacy.Text) {
		t.Helper()
		want := expectedAdminLayoutTipText(t, readAdminLayoutTipTemplate(t, down), &auth.AdminLayoutTipState{ClassID: legacy.TextFromString(classID), Top: top}, legacy.TextFromString("1000")).String()
		if saved {
			want = adminLayoutClassTipSuccess + want
		}
		if item.Status != http.StatusOK || item.ContentType != "text/html; charset=utf-8" || string(body) != want || item.CookieSHA256 != cookieHash {
			t.Fatal("class tip HTTP complete original form/post-state/session differs", item.Name, item.Status, item.BodySHA256)
		}
		count++
	}
	readCell := func(id int64, column string) legacy.Text {
		t.Helper()
		var cell sql.NullString
		if err := queryDB.QueryRow("SELECT `"+column+"` FROM `class` WHERE `classid`=? AND `userid`=?", id, int64(1000)).Scan(&cell); err != nil {
			t.Fatal("class tip HTTP native cell read failed", err)
		}
		return legacy.TextFromString(cell.String)
	}
	for _, down := range []bool{false, true} {
		name, endpoint, column, id := "class-top-http", "/Admin/AddTop.aspx", "introduce", adminIndexClassOwnedFirst
		if down {
			name, endpoint, column, id = "class-down-http", "/Admin/AddDown.aspx", "sitedowntip", adminIndexClassOwnedSecond
		}
		classID := strconv.FormatInt(id, 10)
		path := endpoint + "?siteid=9999&classid=" + classID
		body, item := request(name+"-get", http.MethodGet, path, nil, false, adminLayoutClassTipHTTPExpectation{})
		assertForm(body, item, down, false, classID, readCell(id, column))
		for _, input := range []struct {
			name, text string
		}{
			{"unicode-save", "\u680f\u76ee\r\n<b>&amp;\"'$[br]\U0001f642</b>"},
			{"same-value-save", "\u680f\u76ee\r\n<b>&amp;\"'$[br]\U0001f642</b>"},
			{"trailing-characters-save", "tail[br]& \"'\r\n  "},
			{"empty-save", ""},
			{"hidden-classid-priority-save", "\u9690\u85cf\u8868\u5355&tail  "},
		} {
			filtered, err := (legacy.InputFilter{KLIn: patterns.String()}).Admin(legacy.TextFromString(input.text))
			if err != nil {
				t.Fatal("class tip HTTP original input filter failed", err)
			}
			postTop, err := auth.AdminLayoutURLtoWAP(filtered)
			if err != nil {
				t.Fatal("class tip HTTP original URLtoWAP failed", err)
			}
			stored, err := legacy.ClassSQLText(postTop, 0)
			if err != nil {
				t.Fatal("class tip HTTP original non-N CP936 expectation failed", err)
			}
			postPath := path
			if input.name == "hidden-classid-priority-save" {
				postPath = endpoint + "?siteid=2000&classid=" + strconv.FormatInt(adminIndexClassOwnedOther, 10)
			}
			body, item = request(name+"-"+input.name, http.MethodPost, postPath, url.Values{"Action": {"add"}, "classid": {classID}, "top": {input.text}}, false, adminLayoutClassTipHTTPExpectation{ID: id, SiteID: 1000, Column: column, Stored: stored, Saving: true})
			assertForm(body, item, down, true, classID, postTop)
			if readCell(id, column).String() != stored || input.name == "same-value-save" && !sameAdminLayoutTipHTTPHashes(item.Before, item.After) {
				t.Fatal("class tip HTTP native storage/same matched row differs", input.name)
			}
			// The same-value POST still has a full original form and matched row;
			// the preceding Unicode save already established its native readback.
			if input.name != "same-value-save" {
				body, item = request(name+"-"+input.name+"-readback", http.MethodGet, path, nil, false, adminLayoutClassTipHTTPExpectation{})
				assertForm(body, item, down, false, classID, legacy.TextFromString(stored))
			}
		}
		for _, zero := range []struct {
			name string
			id   int64
		}{{"positive-absent-zero-match-save", adminLayoutClassTipHTTPAbsent}, {"cross-site-zero-match-save", adminIndexClassOwnedOther}} {
			zeroID := strconv.FormatInt(zero.id, 10)
			body, item = request(name+"-"+zero.name, http.MethodPost, endpoint+"?siteid=2000&classid="+zeroID, url.Values{"Action": {"add"}, "top": {"not-matched"}}, false, adminLayoutClassTipHTTPExpectation{ID: zero.id, SiteID: 1000, Column: column, Stored: "not-matched", Saving: true})
			assertForm(body, item, down, true, zeroID, legacy.TextFromString("not-matched"))
		}
		body, item = request(name+"-uppercase-action-rejected", http.MethodPost, path, url.Values{"Action": {"ADD"}, "top": {"must-not-write"}}, false, adminLayoutClassTipHTTPExpectation{})
		assertForm(body, item, down, false, classID, readCell(id, column))
		body, item = request(name+"-nonnumeric-class-rejected", http.MethodPost, endpoint+"?siteid=9999&classid=bad", url.Values{"Action": {"add"}, "top": {"must-not-write"}}, false, adminLayoutClassTipHTTPExpectation{})
		if item.Status != http.StatusOK || item.CookieSHA256 != cookieHash || !bytes.Contains(body, []byte("\u53c2\u6570")) || bytes.Contains(body, []byte("<form")) || bytes.Contains(body, []byte(adminLayoutClassTipSuccess)) {
			t.Fatal("class tip HTTP numeric rejection emitted form/success", item.Status, item.BodySHA256)
		}
		count++
	}
	if count != 28 {
		t.Fatal("class tip HTTP collector exact request count differs", count)
	}
	t.Logf("class tip authenticated HTTP: %d added requests; natural captcha cookie jar, original forms, native exact eight-table prefix, zero-match success and session scope", count)
}

func sameAdminLayoutTipHTTPHashes(before, after map[string]string) bool {
	if len(before) != len(after) {
		return false
	}
	for table, value := range before {
		if after[table] != value {
			return false
		}
	}
	return true
}
