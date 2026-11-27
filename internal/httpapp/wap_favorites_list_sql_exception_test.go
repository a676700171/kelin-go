package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

type favoritesSQLCallerHTTPCase struct {
	ID                 string      `json:"id"`
	Query              string      `json:"query"`
	Key                legacy.Text `json:"key_utf16"`
	Condition          legacy.Text `json:"condition_utf16"`
	ERROR              legacy.Text `json:"error_utf16"`
	ClientConnectionID string      `json:"sql_client_connection_id"`
	Numbers            []int       `json:"sql_error_numbers"`
	Messages           []struct {
		Number  int         `json:"number"`
		State   int         `json:"state"`
		Class   int         `json:"severity"`
		Message legacy.Text `json:"message_utf16"`
	} `json:"sql_errors"`
	After struct {
		Key            legacy.Text `json:"key"`
		Condition      legacy.Text `json:"condition"`
		ERROR          legacy.Text `json:"ERROR"`
		LinkURL        legacy.Text `json:"linkURL"`
		LinkTOP        legacy.Text `json:"linkTOP"`
		FavoriteTypeID legacy.Text `json:"favtypeid"`
		PageSize       int64       `json:"pageSize"`
		Total          int64       `json:"total"`
		CurrentPage    int64       `json:"CurrentPage"`
		Index          int64       `json:"index"`
	} `json:"after"`
	ListNull bool `json:"list_null"`
	BookNull bool `json:"book_null"`
}

func favoritesSQLCallerHTTPCases(t *testing.T) []favoritesSQLCallerHTTPCase {
	t.Helper()
	data, err := os.ReadFile("../auth/testdata/favorites_sql_caller_20261110.json")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(data)
	if hex.EncodeToString(hash[:]) != "2c405215967a7597255273475296eaca1fe379e51f899555331b0ce8530e65ec" {
		t.Fatal("original SQL caller fixture hash changed")
	}
	var fixture struct {
		Schema   int                          `json:"schema"`
		Complete bool                         `json:"complete"`
		Culture  string                       `json:"culture"`
		Cases    []favoritesSQLCallerHTTPCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil || fixture.Schema != 1 || !fixture.Complete || fixture.Culture != "zh-CN" || len(fixture.Cases) != 3 {
		t.Fatal("invalid original SQL caller fixture", err)
	}
	for i, id := range []string{"caller_ascii_1001", "caller_cp936_1001", "caller_split_cp936_1003"} {
		c := fixture.Cases[i]
		if c.ID != id || !slices.Equal(c.Numbers, []int{105, 102}) || len(c.Messages) != 2 || c.ClientConnectionID == "" || !c.ListNull || !c.BookNull {
			t.Fatalf("invalid SQL caller case %d: %s", i, c.ID)
		}
		favoritesSQLHTTPTextEqual(t, "fixture key", c.After.Key, c.Key)
		favoritesSQLHTTPTextEqual(t, "fixture condition", c.After.Condition, c.Condition)
		favoritesSQLHTTPTextEqual(t, "fixture ERROR", c.After.ERROR, c.ERROR)
	}
	return fixture.Cases
}

// Controlled Go binder/page/render composition, not native HTTP or live SQL.
// Native caller observations cover ver2/lang1. WML pagers below are separately
// source-qualified using the real ver1 helpers, without altering SQL diagnostics.
func TestWAPFavoritesListSQLBindingPageAndRender(t *testing.T) {
	for _, c := range favoritesSQLCallerHTTPCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			for _, mode := range []string{"html", "wml", "custom-web"} {
				t.Run(mode, func(t *testing.T) {
					x := legacy.TextFromString
					s := auth.NewWAPFavoritesListState(x("saved"))
					s.SiteID, s.UserID, s.ClassID, s.SID = x("1000"), x("42"), x("0"), x("")
					s.HTTPStart, s.Ver, s.Lang, s.Site = x("http://fixture.invalid/"), x("2"), x("1"), &struct{}{}
					wantTOP, wantBottom := c.After.LinkTOP, c.After.LinkURL
					if mode == "wml" {
						s.Ver = x("1")
						wantTOP = legacy.Text{}
						wantBottom = x("\u7b2c 1/1 \u9875,\u5171 1 \u6761<br/>")
					}
					h := favoritesBindingHTTP(c.Query, "")
					owner := &struct{}{}
					calls := []string{}
					countCalls, detailCalls := 0, 0
					fill := &auth.WAPFavoritesListSQLFillError{ClientConnectionID: c.ClientConnectionID}
					for _, m := range c.Messages {
						fill.Messages = append(fill.Messages, auth.WAPFavoritesSQLMessage{Number: m.Number, State: m.State, Class: m.Class, Message: m.Message})
					}
					p := (LegacyFlow{}).bindFavoritesListPage(context.Background(), s, h, auth.WAPHomepageSteps{}, auth.WAPFavoritesListPageSteps{
						WAPMyFavoritesPageSteps: auth.WAPMyFavoritesPageSteps{
							NewDetails: func(instance legacy.Text) (any, error) {
								calls = append(calls, "new-details")
								favoritesSQLHTTPTextEqual(t, "saved instance", instance, x("saved"))
								return owner, nil
							},
							NewSubjects: func(legacy.Text) (any, error) { t.Fatal("Fill failure must stop before subjects"); return nil, nil },
							DetailList: func(actualOwner any, q auth.WAPFavoritesListQuery) ([]*auth.WAPFavoriteDetail, error) {
								calls = append(calls, "detail-list")
								detailCalls++
								if actualOwner != owner || q.PageSize != 10 || q.PageIndex != 1 || q.TotalCount != 1 || q.OrderType != 1 {
									t.Fatalf("controlled DetailList arguments changed: owner=%v query=%+v", actualOwner, q)
								}
								favoritesSQLHTTPTextEqual(t, "query where", q.Where, c.Condition)
								favoritesSQLHTTPTextEqual(t, "query fields", q.Fields, x("*"))
								favoritesSQLHTTPTextEqual(t, "query order field", q.OrderField, x("id"))
								favoritesSQLHTTPTextEqual(t, "TOP assigned before Fill", s.LinkTOP, wantTOP)
								favoritesSQLHTTPTextEqual(t, "bottom assigned before Fill", s.LinkURL, wantBottom)
								if s.PageSize != 10 || s.Total != 1 || s.CurrentPage != 1 || s.Index != 0 || s.List != nil || s.Book != nil || len(s.ERROR) != 0 {
									t.Fatal("page state was not fully assigned before controlled Fill")
								}
								return nil, fill
							},
							ErrorToString: func(legacy.Text) (legacy.Text, error) {
								t.Fatal("FavList must not apply ErrorToString")
								return nil, nil
							},
						},
						SiteNumber: func(actual any, field string) (int64, error) {
							calls = append(calls, "site-number")
							if actual != s.Site || field != "MaxPerPage_Default" {
								t.Fatal("wrong page-size model or field", actual, field)
							}
							return 10, nil
						},
						Count: func(any, legacy.Text) (int32, error) {
							countCalls++
							t.Fatal("getTotal=1 must bypass Count")
							return 0, nil
						},
						Subject: func(any, int64) (*auth.WAPFavoriteSubject, error) {
							t.Fatal("Fill failure must stop before Subject")
							return nil, nil
						},
					})
					request, login, check := p.RequestValue, p.IsLogin, p.CheckCurrentPage
					encode, top, bottom, format := p.URLEncode, p.PageLinkTOP, p.PageLink, p.ExceptionText
					if request == nil || login == nil || check == nil || encode == nil || top == nil || bottom == nil || format == nil {
						t.Fatal("actual binder omitted required delegates")
					}
					p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
						calls = append(calls, "request:"+name.String())
						value, err := request(name)
						if err == nil && name.String() == "key" {
							favoritesSQLHTTPTextEqual(t, "raw query key", value, c.Key)
						}
						return value, err
					}
					p.IsLogin = func(user, back legacy.Text) error {
						calls = append(calls, "login")
						favoritesSQLHTTPTextEqual(t, "login user", user, x("42"))
						favoritesSQLHTTPTextEqual(t, "login backurl", back, x("myfile.aspx?siteid=1000"))
						return login(user, back)
					}
					p.CheckCurrentPage = func(total, size, page int64) (int64, error) {
						calls = append(calls, "check-current-page")
						if total != 1 || size != 10 || page != 1 {
							t.Fatal("CheckCurrentPage arguments changed", total, size, page)
						}
						return check(total, size, page)
					}
					encodeCalls := 0
					p.URLEncode = func(value legacy.Text) (legacy.Text, error) {
						encodeCalls++
						if encodeCalls == 1 {
							calls = append(calls, "url-encode:key")
							favoritesSQLHTTPTextEqual(t, "pager raw key", value, c.Key)
						} else {
							calls = append(calls, "url-encode:backurl")
							favoritesSQLHTTPTextEqual(t, "pager backurl", value, s.BackURL)
						}
						return encode(value)
					}
					var linkInput legacy.Text
					p.PageLinkTOP = func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
						calls = append(calls, "page-top")
						favoritesSQLHTTPTextEqual(t, "TOP version", ver, s.Ver)
						favoritesSQLHTTPTextEqual(t, "TOP language", lang, x("1"))
						if total != 1 || size != 10 || page != 1 {
							t.Fatal("TOP pager arguments changed", total, size, page)
						}
						linkInput = slices.Clone(url)
						return top(ver, lang, total, size, page, url)
					}
					p.PageLink = func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
						calls = append(calls, "page-bottom")
						favoritesSQLHTTPTextEqual(t, "TOP assigned before bottom helper", s.LinkTOP, wantTOP)
						favoritesSQLHTTPTextEqual(t, "same full pager input", url, linkInput)
						return bottom(ver, lang, total, size, page, url)
					}
					p.ExceptionText = func(err error) (legacy.Text, error) {
						calls = append(calls, "exception-text")
						return format(err)
					}
					if err := auth.LoadWAPFavoritesListPage(s, p); err != nil {
						t.Fatal("actual Go favorites page rejected qualified SQL Fill failure", err)
					}
					if countCalls != 0 || detailCalls != 1 || encodeCalls != 2 {
						t.Fatal("unexpected count/Fill/encode calls", countCalls, detailCalls, encodeCalls)
					}
					wantCalls := []string{"request:action", "request:favtypeid", "login", "request:key", "site-number", "new-details", "request:getTotal", "request:getTotal", "request:page", "request:page", "check-current-page", "url-encode:key", "url-encode:backurl", "page-top", "page-bottom", "detail-list", "exception-text"}
					if !slices.Equal(calls, wantCalls) {
						t.Fatalf("actual Go page call order=%v, want %v", calls, wantCalls)
					}
					favoritesSQLHTTPTextEqual(t, "ERROR", s.ERROR, c.ERROR)
					favoritesSQLHTTPTextEqual(t, "condition", s.Condition, c.Condition)
					favoritesSQLHTTPTextEqual(t, "key", s.Key, c.Key)
					favoritesSQLHTTPTextEqual(t, "favorite type", s.FavoriteTypeID, c.After.FavoriteTypeID)
					favoritesSQLHTTPTextEqual(t, "TOP pager", s.LinkTOP, wantTOP)
					favoritesSQLHTTPTextEqual(t, "bottom pager", s.LinkURL, wantBottom)
					if s.PageSize != c.After.PageSize || s.Total != c.After.Total || s.CurrentPage != c.After.CurrentPage || s.Index != c.After.Index || s.List != nil || s.Book != nil {
						t.Fatal("original post-Fill assignment state changed")
					}
					if fill.ClientConnectionID != c.ClientConnectionID || len(fill.Messages) != len(c.Messages) {
						t.Fatal("raw controlled SQL diagnostics were mutated")
					}
					for i, message := range fill.Messages {
						if message.Number != c.Messages[i].Number || message.State != c.Messages[i].State || message.Class != c.Messages[i].Class {
							t.Fatal("SQL diagnostic fields were mutated", i)
						}
						favoritesSQLHTTPTextEqual(t, "SQL diagnostic message", message.Message, c.Messages[i].Message)
					}
					favoritesSQLHTTPRender(t, s, mode, c.ERROR)
				})
			}
		})
	}
}

func favoritesSQLHTTPRender(t *testing.T, s *auth.WAPFavoritesListState, mode string, wantError legacy.Text) {
	t.Helper()
	x := legacy.TextFromString
	writes := []legacy.Text{}
	clears, ends, downs, webCalls, writeCalls := 0, 0, 0, 0, 0
	r := render.WAPFavoritesListRenderSteps{
		WAPBookLockRenderSteps: render.WAPBookLockRenderSteps{
			Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return x("<top>"), nil },
			Down: func(*auth.WAPWMLContext) (legacy.Text, error) {
				downs++
				if len(writes) != 4 {
					t.Fatal("footer ran before body and standalone ERROR writes", len(writes))
				}
				favoritesSQLHTTPTextEqual(t, "raw ERROR before footer callback", writes[3], wantError)
				return x("<down>"), nil
			},
			WEB: func(legacy.Text) (legacy.Text, error) {
				webCalls++
				if mode == "custom-web" {
					return x("<custom>[view]</custom>"), nil
				}
				return x(""), nil
			},
			Convert: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return v, nil },
			Write:   func(v legacy.Text) error { writeCalls++; writes = append(writes, slices.Clone(v)); return nil },
			Clear: func() error {
				clears++
				if len(writes) != 2 {
					t.Fatal("custom WEB Clear must precede body/ERROR/footer", len(writes))
				}
				writes = nil
				return nil
			},
			End: func() error { ends++; return nil },
		},
		URLEncode: favoritesURLEncode,
		GetVS:     func(*auth.WAPWMLContext) (legacy.Text, error) { return x(""), nil },
	}
	ended, err := render.RenderWAPFavoritesList(s, r)
	if err != nil {
		t.Fatal("controlled Go renderer failed", err)
	}
	if mode == "custom-web" {
		if !ended || clears != 1 || ends != 1 || downs != 0 || webCalls != 1 || writeCalls != 3 || len(writes) != 1 {
			t.Fatal("custom WEB must Clear/End without standalone ERROR or Down", ended, clears, ends, downs, webCalls, writeCalls, len(writes))
		}
		body := writes[0].String()
		if !strings.HasPrefix(body, "<custom>") || !strings.HasSuffix(body, "</custom>") || strings.Contains(body, wantError.String()) || strings.Contains(body, "ClientConnectionId:") || strings.Contains(body, "<down>") {
			t.Fatal("custom WEB leaked ERROR/footer or failed view replacement")
		}
	} else {
		wantWEBCalls := 1
		if mode == "wml" {
			wantWEBCalls = 0
		}
		if ended || clears != 0 || ends != 0 || downs != 1 || webCalls != wantWEBCalls || writeCalls != 6 || len(writes) != 6 {
			t.Fatal("raw ERROR render write sequence changed", ended, clears, ends, downs, webCalls, writeCalls, len(writes))
		}
		favoritesSQLHTTPTextEqual(t, "leading literal", writes[0], x("\r\n"))
		favoritesSQLHTTPTextEqual(t, "TOP write", writes[1], x("<top>"))
		favoritesSQLHTTPTextEqual(t, "standalone raw ERROR write", writes[3], wantError)
		favoritesSQLHTTPTextEqual(t, "Down write", writes[4], x("<down>"))
		favoritesSQLHTTPTextEqual(t, "trailing literal", writes[5], x("\r\n\r\n\r\n"))
		body := writes[2].String()
		if strings.Contains(body, wantError.String()) || strings.Contains(body, "ClientConnectionId:") {
			t.Fatal("ERROR was embedded in body instead of written independently")
		}
		if mode == "wml" && (!strings.HasPrefix(body, "<p align=\"left\">") || strings.Contains(body, "<form name=\"f\"")) {
			t.Fatal("actual ver1 WML body branch was not rendered")
		}
		if mode == "html" && (!strings.HasPrefix(body, "<div class=\"title\">") || !strings.Contains(body, "<form name=\"f\"")) {
			t.Fatal("actual HTML body branch was not rendered")
		}
	}
	favoritesSQLHTTPTextEqual(t, "render retained raw ERROR", s.ERROR, wantError)
	if s.List != nil || s.Book != nil || s.Index != 0 {
		t.Fatal("null list/book or index changed during render")
	}
}

func favoritesSQLHTTPTextEqual(t *testing.T, name string, actual, expected legacy.Text) {
	t.Helper()
	if slices.Equal(actual, expected) {
		return
	}
	for i := 0; i < len(actual) && i < len(expected); i++ {
		if actual[i] != expected[i] {
			t.Fatalf("%s UTF16[%d]=0x%04x, want 0x%04x (length %d/%d)", name, i, actual[i], expected[i], len(actual), len(expected))
		}
	}
	t.Fatalf("%s UTF16 length=%d, want %d", name, len(actual), len(expected))
}
