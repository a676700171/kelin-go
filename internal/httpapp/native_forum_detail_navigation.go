package httpapp

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/frontend"
)

var ErrNativeForumNavigation = errors.New("native forum navigation context is invalid")

// Return context belongs to the query, not the selected post's actual class.
// Totals remain a display hint; repositories must count the current records.
type NativeForumReturnContext struct {
	SiteID, ClassID, Page, TotalHint int64
	Action, SearchType, SearchKey    string
	SID, SubType                     string
}

func (s NativeForumReturnContext) URL() (string, error) {
	maxPage, maxTotal := int64(1000), int64(1000000)
	if s.Action == "new" {
		maxPage, maxTotal = 1<<31-1, 1<<31-1
	}
	if s.SiteID <= 0 || s.ClassID < 0 || s.Page < 1 || s.Page > maxPage || s.TotalHint < 0 || s.TotalHint > maxTotal {
		return "", ErrNativeForumNavigation
	}
	if s.Action != "" && s.Action != "class" && s.Action != "search" && s.Action != "new" {
		return "", ErrNativeForumNavigation
	}
	if s.SearchType != "" && s.SearchType != "title" && s.SearchType != "content" && s.SearchType != "author" && s.SearchType != "pub" && s.SearchType != "days" {
		return "", ErrNativeForumNavigation
	}
	for _, text := range []string{s.SearchKey, s.SID, s.SubType} {
		if !utf8.ValidString(text) || len(text) > 2048 || strings.ContainsAny(text, "\x00\r\n") {
			return "", ErrNativeForumNavigation
		}
	}
	if s.SubType != "" {
		if _, err := strconv.ParseInt(s.SubType, 10, 64); err != nil {
			return "", ErrNativeForumNavigation
		}
	}
	values := url.Values{
		"siteid":   {strconv.FormatInt(s.SiteID, 10)},
		"classid":  {strconv.FormatInt(s.ClassID, 10)},
		"page":     {strconv.FormatInt(s.Page, 10)},
		"getTotal": {strconv.FormatInt(s.TotalHint, 10)},
		"action":   {s.Action},
	}
	if s.Action == "search" {
		values.Set("type", s.SearchType)
		values.Set("key", s.SearchKey)
	}
	// The public return target never carries an authentication token. The
	// detail request carries the verified canonical SID separately; cookies alone
	// do not grant member access to subsequent native detail pages.
	if s.SubType != "" {
		values.Set("stype", s.SubType)
	}
	return frontend.BookListPath + "?" + values.Encode(), nil
}

func ParseNativeForumReturnContext(raw string, siteID int64) (NativeForumReturnContext, error) {
	var result NativeForumReturnContext
	if siteID <= 0 || len(raw) > 8192 || strings.ContainsAny(raw, "\\\x00\r\n") {
		return result, ErrNativeForumNavigation
	}
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.User != nil || u.Fragment != "" || u.Opaque != "" || u.Path != frontend.BookListPath {
		return result, ErrNativeForumNavigation
	}
	values, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return result, ErrNativeForumNavigation
	}
	allowed := map[string]bool{"siteid": true, "classid": true, "page": true, "getTotal": true, "action": true, "type": true, "key": true, "sid": true, "stype": true}
	for key, values := range values {
		if !allowed[key] || len(values) != 1 {
			return result, ErrNativeForumNavigation
		}
	}
	readNumber := func(key string, fallback int64) (int64, error) {
		if _, found := values[key]; !found {
			return fallback, nil
		}
		return strconv.ParseInt(values.Get(key), 10, 64)
	}
	if result.SiteID, err = readNumber("siteid", 0); err != nil || result.SiteID != siteID {
		return NativeForumReturnContext{}, ErrNativeForumNavigation
	}
	if result.ClassID, err = readNumber("classid", 0); err != nil {
		return NativeForumReturnContext{}, ErrNativeForumNavigation
	}
	if result.Page, err = readNumber("page", 1); err != nil {
		return NativeForumReturnContext{}, ErrNativeForumNavigation
	}
	if result.TotalHint, err = readNumber("getTotal", 0); err != nil {
		return NativeForumReturnContext{}, ErrNativeForumNavigation
	}
	result.Action, result.SearchType, result.SearchKey = values.Get("action"), values.Get("type"), values.Get("key")
	result.SubType = values.Get("stype")
	if _, err := result.URL(); err != nil {
		return NativeForumReturnContext{}, err
	}
	return result, nil
}

func NativeForumDetailURL(postID, postClassID int64, back NativeForumReturnContext) (string, error) {
	if postID <= 0 || postClassID <= 0 {
		return "", ErrNativeForumNavigation
	}
	returnURL, err := back.URL()
	if err != nil {
		return "", err
	}
	values := url.Values{"siteid": {strconv.FormatInt(back.SiteID, 10)}, "classid": {strconv.FormatInt(postClassID, 10)},
		"id": {strconv.FormatInt(postID, 10)}, "lpage": {strconv.FormatInt(back.Page, 10)}, "return": {returnURL}}
	if back.SID != "" {
		values.Set("sid", back.SID)
	}
	return "/bbs/view.html?" + values.Encode(), nil
}
