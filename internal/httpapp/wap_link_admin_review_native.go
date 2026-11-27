package httpapp

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The request holds the session lock through render and update. A change of
// member, site, column, or SID invalidates the previous review form.
func linkReviewToken(session *ASPNETSession, s *auth.WAPLinkAdminList00State, issue bool) (string, error) {
	if s == nil {
		return "", errWAPLinkAdminList00Denied
	}
	return nativeLinkReviewToken(session, s.WAPLoadBodyState, s.LinkPaths.AdminList00, issue)
}

func nativeLinkReviewToken(session *ASPNETSession, s *auth.WAPLoadBodyState, path string, issue bool) (string, error) {
	if session == nil || s == nil || s.SIDReadState == nil || len(s.SID1) == 0 {
		return "", errWAPLinkAdminList00Denied
	}
	uid, err := strconv.ParseInt(s.UserID.String(), 10, 64)
	if err != nil || uid <= 0 {
		return "", errWAPLinkAdminList00Denied
	}
	site, siteErr := legacy.ParseCLRInt64ZhCN(s.SiteID)
	class, classErr := legacy.ParseCLRInt64ZhCN(s.ClassID)
	if siteErr != nil || site <= 0 || classErr != nil || class < 0 ||
		(path != nativeWAPLinkAdminList00Path && path != "/link/admin_userlistwap.html") {
		return "", errWAPLinkAdminList00Denied
	}
	target := path + "?siteid=" + strconv.FormatInt(site, 10) + "&classid=" + strconv.FormatInt(class, 10)
	key := "NativeLinkAdminReview:" + path
	hash := sha256.Sum256([]byte(strings.Join([]string{target, s.UserID.String(), s.SID1.String()}, "\x00")))
	proof := hex.EncodeToString(hash[:])
	old, _ := session.GetString(key)
	if binding, token, ok := strings.Cut(old, ":"); ok && binding == proof && len(token) == 64 {
		return token, nil
	}
	if !issue {
		return "", errWAPLinkAdminList00Denied
	}
	var data [32]byte
	if _, err := rand.Read(data[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(data[:])
	if !session.SetString(key, proof+":"+token) {
		return "", errWAPLinkAdminList00Denied
	}
	return token, nil
}

// Check the exact submitted command at the write boundary as well as the
// original role/password gate. Query parameters cannot select a write.
func checkLinkReviewForm(method string, values legacy.RequestValues, site, class, token, command string) error {
	return checkNativeLinkReviewForm(method, values, site, class, token, command, true)
}

func checkNativeLinkReviewForm(method string, values legacy.RequestValues, site, class, token, command string, superAdmin bool) error {
	if method != http.MethodPost || len(values.Query) != 0 || len(token) != 64 {
		return errWAPLinkAdminList00Denied
	}
	form := make(map[string]string, len(values.Form))
	for _, param := range values.Form {
		name := param.Name.String()
		switch name {
		case "siteid", "classid", "tositeid", "page", "action", "id", "ishidden", "csrf", "sid":
		default:
			return errWAPLinkAdminList00Denied
		}
		if _, exists := form[name]; exists {
			return errWAPLinkAdminList00Denied
		}
		form[name] = param.Value.String()
	}
	if site == "" || class == "" || form["siteid"] != site || form["classid"] != class ||
		subtle.ConstantTimeCompare([]byte(form["csrf"]), []byte(token)) != 1 {
		return errWAPLinkAdminList00Denied
	}
	state := form["ishidden"]
	if state != "0" && state != "1" {
		return errWAPLinkAdminList00Denied
	}
	action, column := form["action"], "ishidden"
	if !superAdmin {
		switch action {
		case "gotop":
			column = "book_top"
		case "gogood":
			column = "book_good"
		}
	}
	want := "update wap_link set " + column + "=" + state
	if !superAdmin {
		want += " where userid=" + site + " and"
	} else {
		want += " where"
	}
	switch action {
	case "gocheck", "gotop", "gogood":
		if superAdmin && action != "gocheck" {
			return errWAPLinkAdminList00Denied
		}
		id, err := strconv.ParseInt(form["id"], 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != form["id"] {
			return errWAPLinkAdminList00Denied
		}
		want += " id=" + form["id"]
	case "gocheckall":
		if _, exists := form["id"]; exists {
			return errWAPLinkAdminList00Denied
		}
		want += " ishidden <>" + state
	default:
		return errWAPLinkAdminList00Denied
	}
	if command != want {
		return errWAPLinkAdminList00Denied
	}
	return nil
}

// Reject malformed mutations before the password/Visit lifecycle. The full
// token binding and exact SQL check still run immediately before storage.
func nativeLinkReviewRequestShape(method string, values legacy.RequestValues, superAdmin bool) error {
	mutating := false
	for _, collection := range []legacy.Values{values.Form, values.Query} {
		for _, param := range collection {
			if strings.EqualFold(param.Name.String(), "action") {
				switch strings.ToLower(param.Value.String()) {
				case "gocheck", "gocheckall", "gotop", "gogood":
					mutating = true
				}
			}
		}
	}
	if !mutating {
		return nil
	}
	site, class := values.Form.Get("siteid").String(), values.Form.Get("classid").String()
	token := values.Form.Get("csrf").String()
	state, action := values.Form.Get("ishidden").String(), values.Form.Get("action").String()
	column := "ishidden"
	if !superAdmin {
		if action == "gotop" {
			column = "book_top"
		}
		if action == "gogood" {
			column = "book_good"
		}
	}
	command := "update wap_link set " + column + "=" + state + " where"
	if !superAdmin {
		command += " userid=" + site + " and"
	}
	if action == "gocheckall" {
		command += " ishidden <>" + state
	} else {
		command += " id=" + values.Form.Get("id").String()
	}
	return checkNativeLinkReviewForm(method, values, site, class, token, command, superAdmin)
}
