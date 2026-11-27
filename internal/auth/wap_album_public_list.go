package auth

import (
	"errors"
	"fmt"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrWAPAlbumPublicListPending = errors.New("original album/list.aspx dependency is pending")

type WAPAlbumPublicListSteps struct {
	Collection       func(post bool) (legacy.Values, error)
	Lower, URLEncode func(legacy.Text) (legacy.Text, error)
	Host             func() (legacy.Text, error)
	ClassSite        func(int64, legacy.Text) (legacy.Text, error)
}

// NameValueCollection.Add ignores null values, while retaining the key.
// Keep this wrapper's null-vs-empty branch without changing shared Values.Get.
func albumPublicListValue(values legacy.Values, name string) legacy.Text {
	var result legacy.Text
	for _, field := range values {
		if field.Name == nil || !strings.EqualFold(field.Name.String(), name) || field.Value == nil {
			continue
		}
		if result == nil {
			result = legacy.Text{}
		} else {
			result = append(result, ',')
		}
		result = append(result, field.Value...)
	}
	return result
}

// This Page wrapper only chooses a transfer target. The target owns the
// original session, base loading, authorization and dynamic rendering.
func ResolveWAPAlbumPublicList(method legacy.Text, p WAPAlbumPublicListSteps) (target legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	x := legacy.TextFromString
	need := func(ok bool, stage string) {
		if !ok {
			panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPAlbumPublicListPending, stage)})
		}
	}
	lower := func(value legacy.Text) legacy.Text {
		if value == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		need(p.Lower != nil, "String.ToLower")
		return wapBookActionMust(p.Lower(value))
	}
	site, class, extra := x(""), x(""), x("")
	read := func(post bool) {
		need(p.Collection != nil, "Request collection")
		values := wapBookActionMust(p.Collection(post))
		seen := map[string]bool{}
		for _, field := range values {
			if field.Name == nil {
				continue
			}
			// As in the other Page wrappers, do not invent a Unicode
			// NameValueCollection comparer outside the witnessed ASCII domain.
			for _, unit := range field.Name {
				need(unit <= 127, "non-ASCII AllKeys comparer")
			}
			key := strings.ToLower(field.Name.String())
			if seen[key] {
				continue
			}
			seen[key] = true
			if textEqual(lower(field.Name), "siteid") {
				site = albumPublicListValue(values, "siteid")
			} else if textEqual(lower(field.Name), "classid") {
				class = albumPublicListValue(values, "classid")
			} else if !textEqual(albumPublicListValue(values, field.Name.String()), "") {
				need(p.URLEncode != nil, "HttpUtility.UrlEncode")
				extra = concatWAPGateText(extra, x("&"), field.Name, x("="), wapBookActionMust(p.URLEncode(albumPublicListValue(values, field.Name.String()))))
			}
		}
	}
	if textEqual(lower(method), "get") {
		read(false)
	}
	if textEqual(lower(method), "post") {
		read(true)
	}
	if textEqual(site, "") {
		need(p.Host != nil, "HTTP_HOST")
		host := wapBookActionMust(p.Host())
		if host == nil {
			return nil, legacy.ErrCLRNullString
		}
		n := wapBookActionMust(legacy.ParseCLRInt64ZhCN(class))
		need(p.ClassSite != nil, "GetClassToSiteid")
		site = wapBookActionMust(p.ClassSite(n, host))
	}
	return concatWAPGateText(x("/album/book_list.aspx?siteid="), site, x("&classid="), class, extra), nil
}
