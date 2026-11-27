package frontend

import (
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
)

// PageWap.IsLogin redirects before the manager role/password branch. It is not
// a synthetic 401 denial and cannot carry ordinary page or monetary state.
func ValidateWaBaoLoginRedirectResult(result WaBaoResult) error {
	if result.Status != http.StatusFound || result.PasswordChallenge != nil || !reflect.DeepEqual(result.View, WaBaoView{}) {
		return errors.New("waBao original login redirect mixed terminal or ordinary state")
	}
	if _, err := NativePageURL(result.LoginRedirect); err != nil {
		return err
	}
	login, err := url.Parse(result.LoginRedirect)
	if err != nil || login.Path != LoginPath || login.RawPath != "" || login.Fragment != "" || login.ForceQuery {
		return errors.New("waBao login redirect is not the native original target")
	}
	q, err := url.ParseQuery(login.RawQuery)
	if err != nil || len(q) != 3 {
		return errors.New("waBao login redirect query differs")
	}
	for _, key := range []string{"siteid", "classid", "backurl"} {
		if len(q[key]) != 1 || q.Get(key) == "" {
			return errors.New("waBao login redirect scope is absent or repeated")
		}
	}
	for _, key := range []string{"siteid", "classid"} {
		n, e := strconv.ParseInt(q.Get(key), 10, 64)
		if e != nil || n < 0 || key == "siteid" && n == 0 || strconv.FormatInt(n, 10) != q.Get(key) {
			return errors.New("waBao native login redirect scope is not actual canonical numeric identity")
		}
	}
	if _, err = NativePageURL(q.Get("backurl")); err != nil {
		return err
	}
	back, err := url.Parse(q.Get("backurl"))
	if err != nil || back.Path != waBaoPath(WaBaoIndex) || back.RawPath != "" || back.Fragment != "" || back.ForceQuery {
		return errors.New("waBao original manager Back differs")
	}
	b, err := url.ParseQuery(back.RawQuery)
	if err != nil || len(b) != 2 || len(b["siteid"]) != 1 || len(b["classid"]) != 1 || b.Get("siteid") != q.Get("siteid") || b.Get("classid") != q.Get("classid") {
		return errors.New("waBao original login Back scope changed")
	}
	for _, cookie := range result.SetCookies {
		if strings.ContainsAny(cookie, "\r\n") {
			return errors.New("invalid native page cookie line")
		}
		if _, err = http.ParseSetCookie(cookie); err != nil {
			return err
		}
	}
	return nil
}
