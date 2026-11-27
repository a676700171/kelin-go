package auth

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrWAPAlbumViewPending = errors.New("original album/view.aspx dependency is pending")

type WAPAlbumViewSteps struct {
	Collection func() (legacy.Values, error)
	IsNumeric  func(legacy.Text) (bool, error)
	NewBook    func() (any, error)
	GetBook    func(any, int64) (*WAPAlbumBook, error)
}

// This is a Page wrapper, not PageWap. Resolve it before the target creates
// its session or runs base loading, charging and the page-one click command.
func ResolveWAPAlbumView(method string, p WAPAlbumViewSteps) (target, body legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	x := legacy.TextFromString
	need := func(ok bool, stage string) {
		if !ok {
			panic(wapBookActionFailure{fmt.Errorf("%w: %s", ErrWAPAlbumViewPending, stage)})
		}
	}
	id, site, class := x(""), x(""), x("")
	need(p.IsNumeric != nil, "IsNumeric")
	if !wapBookActionMust(p.IsNumeric(id)) {
		id = x("0")
	}
	var extra legacy.Text
	if strings.EqualFold(method, "GET") || strings.EqualFold(method, "POST") {
		need(p.Collection != nil, "Request collection")
		values := wapBookActionMust(p.Collection())
		seen := map[string]bool{}
		for _, field := range values {
			if field.Name == nil {
				continue
			}
			// Do not substitute Go's Unicode case folding for the as-yet
			// unqualified NameValueCollection comparer outside ASCII names.
			for _, u := range field.Name {
				need(u <= 127, "non-ASCII AllKeys comparer")
			}
			name := strings.ToLower(field.Name.String())
			if seen[name] {
				continue
			}
			seen[name] = true
			value := values.Get(field.Name.String())
			switch name {
			case "id":
				id = value
			case "siteid":
				site = value
			case "classid":
				class = value
			default:
				if value == nil || len(value) != 0 {
					extra = append(extra, '&')
					extra = append(extra, field.Name...)
					extra = append(extra, '=')
					extra = append(extra, x(legacy.URLEncode(value))...)
				}
			}
		}
	}
	if textEqual(site, "") || textEqual(class, "") {
		need(p.NewBook != nil, "wap_album_BLL constructor")
		owner := wapBookActionMust(p.NewBook())
		n := wapBookActionMust(legacy.ParseCLRInt64ZhCN(id))
		need(p.GetBook != nil, "wap_album.GetModel")
		if wapNullModelReference(owner) {
			return nil, nil, legacy.ErrCLRNullString
		}
		book := wapBookActionMust(p.GetBook(owner, n))
		if book == nil {
			return nil, concatWAPGateText(x("<html><title>\u63d0\u793a</title><body>\u62b1\u6b49\uff0c\u627e\u4e0d\u5230ID="), id, x("\u6b64\u8bb0\u5f55\uff01<br/><br/><a href=\"javascript:;\" onClick=\"javascript:history.back(-1);\">\u8fd4\u56de\u4e0a\u7ea7</a>-<a href=\"/\">\u8fd4\u56de\u9996\u9875</a></body></html>")), nil
		}
		site, class = x(strconv.FormatInt(book.UserID, 10)), x(strconv.FormatInt(book.ClassID, 10))
	}
	return concatWAPGateText(x("/album/book_view.aspx?siteid="), site, x("&classid="), class, x("&id="), id, extra), nil, nil
}
