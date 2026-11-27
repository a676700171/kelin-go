package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookListSearchDefaultDispatchPreservesOriginalBranches(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct {
		typ, key, full, condition, finalKey string
		configCalls, numericCalls           int
	}{
		{"content", "needle", "0", "", "needle", 0, 0},
		{"unknown", "needle", "0", "", "needle", 0, 0},
		{"Title", "needle", "0", "", "needle", 0, 0},
		{"title", "needle", "0", " and book_title like '%needle%' ", "needle", 1, 0},
		{"title", "needle", "1", "and CONTAINS(book_title,'\"needle\"') ", "needle", 1, 0},
		{"author", "[a]%_", "0", " and book_author like '%[[]a][%][_]%' ", "[[]a][%][_]", 0, 0},
		{"days", "invalid", "0", " and  (DATEDIFF(dd, book_date, GETDATE()) < 0) ", "0", 0, 1},
		{"days", "7", "0", " and  (DATEDIFF(dd, book_date, GETDATE()) < 7) ", "7", 0, 1},
		{"pub", "invalid", "0", " and 1=2 ", "invalid", 0, 1},
		{"pub", "001", "0", " and book_pub='001'", "001", 0, 1},
	} {
		t.Run(tc.typ+"/"+tc.key+"/"+tc.full, func(t *testing.T) {
			s, common, list, ad := bookListPendingFixture(t)
			s.SID = text("token")
			common.Query = func() (legacy.Text, error) { t.Fatal("search invoked Query"); return nil, nil }
			common.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				switch name.String() {
				case "action":
					return text("search"), nil
				case "key":
					return text(tc.key), nil
				case "type":
					return text(tc.typ), nil
				default:
					return text(""), nil
				}
			}
			stages := []string{}
			common.Observe = func(e *WAPBookListEvent) error {
				if e.Stage == "bbs-count" || e.Stage == "bbs-list" || e.Stage == "ad-query" || e.Stage == "visit" {
					stages = append(stages, e.Stage)
				}
				if e.Stage == "func-check" || e.Stage == "bbs-top" || strings.HasPrefix(e.Stage, "cache-") {
					t.Fatal("search inherited a class-only operation", e.Stage)
				}
				return nil
			}
			wantCondition := " ischeck=0 and userid=1000" + tc.condition
			count := common.Count
			common.Count = func(owner any, where legacy.Text) (int32, error) {
				if where.String() != wantCondition {
					t.Fatal("changed original search condition", where, wantCondition)
				}
				return count(owner, where)
			}
			wantKey := tc.finalKey
			common.LinkTOP = func(_, _ legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
				want := "http://site.test/bbs/book_list.aspx?action=search&amp;siteid=1000&amp;classid=0&amp;type=" + tc.typ + "&amp;key=" + legacy.URLEncode(text(wantKey)) + "&amp;getTotal=27&amp;sid=token"
				if total != 27 || size != 10 || page != 2 || url.String() != want {
					t.Fatal("changed original search pagination URL", url, want)
				}
				return text("top"), nil
			}
			common.Visit = func(action legacy.Text) error {
				if action.String() != "\u6b63\u5728\u8bba\u575b\u67e5\u8be2\u5173\u952e\u5b57:"+wantKey {
					t.Fatal("search action includes non-original query/link/title data", action)
				}
				return nil
			}
			configs, numerics := 0, 0
			p := WAPBookListPageSteps{
				New: common, IsManager: func(legacy.Text, legacy.Text) (bool, error) { return true, nil },
				SearchSteps: WAPBookListSearchSteps{
					Config: func(name legacy.Text) (legacy.Text, error) {
						configs++
						if name.String() != "KL_FULLSEARCH_bbs" {
							t.Fatal("search read another configuration key", name)
						}
						return text(tc.full), nil
					},
					Numeric: func(value legacy.Text) (bool, error) { numerics++; return legacy.CLRIsNumericZhCN(value) },
				},
			}
			if err := LoadWAPBookListPage(s, p); err != nil || configs != tc.configCalls || numerics != tc.numericCalls || s.List != list || s.Ad != ad || !textEqual(s.ERROR, "untouched-error") {
				t.Fatal("search did not run on the common frame", err, configs, numerics, s.ERROR)
			}
			originalKey := text(tc.key).Replace("[", "[[]").Replace("%", "[%]").Replace("_", "[_]")
			if !textEqual(s.Key, wantKey) || !reflect.DeepEqual(s.Class.Name, text("\u67e5\u8be2\u5185\u5bb9:"+originalKey.String())) {
				t.Fatal("search repaired a title/key contrary to the original", s.Key, s.Class.Name)
			}
			if !reflect.DeepEqual(stages, []string{"bbs-count", "bbs-list", "ad-query", "visit"}) {
				t.Fatal("original list/ad/visit order changed", stages)
			}
			stop := errors.New("explicit search override")
			p.Search = func(current *WAPBookListState) error {
				if current != s {
					t.Fatal("search override received a copied frame")
				}
				return stop
			}
			if err := LoadWAPBookListPage(s, p); err != stop {
				t.Fatal("explicit search override replaced", err)
			}
		})
	}
}
