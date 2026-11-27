package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceBookListPaginationKeepsQueryAndSourceURLs(t *testing.T) {
	x := legacy.TextFromString
	for _, rewrite := range []string{"0", "1"} {
		for _, action := range []string{"class", "new", "hot", "good", "search", "unknown"} {
			s, err := NewWAPBookListState(func() (legacy.Text, error) { return x("instance"), nil })
			if err != nil {
				t.Fatal(err)
			}
			s.Action, s.HTTPStart, s.ClassID, s.SID = x(action), x("/"), x("875"), x("private-sid")
			s.Total, s.STypeLink, s.Type, s.Key = 31, x("&amp;stype=7"), x("pub"), x("a&sid=b")
			s.Class = &WAPClassModel{SmallImg: x("style-source")}
			var got WAPLayoutPaginationInput
			var trace []string
			old := WAPBookListNewSteps{Count: func(any, legacy.Text) (int32, error) { return 31, nil }}
			p := BindWAPReferenceBookListPagination(s, old, WAPReferenceBookListPaginationSteps{
				Rewrite: func() (legacy.Text, error) { trace = append(trace, "rewrite"); return x(rewrite), nil },
				ArrayPart: func(v legacy.Text, d uint16, i int) (legacy.Text, error) {
					if v.String() != "style-source" || d != '|' || i != 40 {
						t.Fatal(v, d, i)
					}
					trace = append(trace, "style")
					return x("3"), nil
				},
				PageLink: func(in WAPLayoutPaginationInput) (legacy.Text, error) {
					got = in
					trace = append(trace, "pager")
					return x("PAGES"), nil
				},
			})
			url := x("/bbs/book_list.aspx?action=" + action + "&amp;classid=875&amp;key=a%26sid%3Db&amp;sid=private-sid")
			if v, err := p.LinkTOP(x("2"), x("0"), 31, 10, 2, url); err != nil || len(v) != 0 || len(trace) != 0 {
				t.Fatal(v, err, trace)
			}
			if v, err := p.Link(x("2"), x("0"), 31, 10, 2, url); err != nil || v.String() != "PAGES" {
				t.Fatal(v, err)
			}
			if got.URL.String() != "/bbs/book_list.aspx?action="+action+"&amp;classid=875&amp;key=a%26sid%3Db" || got.Total != 31 || got.PageSize != 10 || got.CurrentPage != 2 || got.Style.String() != "3" || !reflect.DeepEqual(trace, []string{"rewrite", "style", "pager"}) {
				t.Fatal(got, trace)
			}
			if got.Rewrite != (rewrite == "1") {
				t.Fatal(got)
			}
			if rewrite == "1" {
				a := action
				if a == "unknown" {
					a = "class"
				}
				want := "/bbslist-875-[lpage].html?action=" + a
				if action == "search" {
					want += "&amp;type=pub&amp;key=a%26sid%3db"
				}
				want += "&amp;getTotal=31&amp;stype=7"
				if got.HTMLURL.String() != want {
					t.Fatalf("got %s want %s", got.HTMLURL.String(), want)
				}
			} else if got.HTMLURL != nil {
				t.Fatal("built unused rewrite URL")
			}
			if n, err := p.Count(nil, nil); err != nil || n != 31 {
				t.Fatal("old count replaced")
			}
		}
	}
}

func TestWAPReferenceBookListPaginationFailureAndActualHTML(t *testing.T) {
	x := legacy.TextFromString
	s, _ := NewWAPBookListState(func() (legacy.Text, error) { return x("i"), nil })
	s.SID = x("token")
	s.Class = &WAPClassModel{SmallImg: x("")}
	stop := errors.New("rewrite failed")
	p := BindWAPReferenceBookListPagination(s, WAPBookListNewSteps{}, WAPReferenceBookListPaginationSteps{
		Rewrite: func() (legacy.Text, error) { return nil, stop },
		PageLink: func(in WAPLayoutPaginationInput) (legacy.Text, error) {
			return RenderWAPLayoutPagination(in, WAPLayoutPaginationSteps{AppString: func(legacy.Text) (legacy.Text, error) { return x("3"), nil }})
		},
	})
	if _, err := p.Link(x("2"), x("0"), 31, 10, 2, x("/?x=1")); !errors.Is(err, ErrWAPBookListPending) {
		t.Fatal(err)
	}
	if _, err := p.Link(x("2"), x("0"), 31, 10, 2, x("/?x=1&amp;sid=token")); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	p = BindWAPReferenceBookListPagination(s, p, WAPReferenceBookListPaginationSteps{
		Rewrite: func() (legacy.Text, error) { return x("0"), nil },
		PageLink: func(in WAPLayoutPaginationInput) (legacy.Text, error) {
			return RenderWAPLayoutPagination(in, WAPLayoutPaginationSteps{AppString: func(legacy.Text) (legacy.Text, error) { return x("3"), nil }})
		},
	})
	v, err := p.Link(x("2"), x("0"), 31, 10, 2, x("/bbs/book_list.aspx?classid=875&amp;sid=token"))
	if err != nil || !strings.Contains(v.String(), "pgs cl") || !strings.Contains(v.String(), "&amp;page=3") || strings.Contains(v.String(), "token") {
		t.Fatal(v.String(), err)
	}
}
