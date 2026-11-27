package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// These are Go-only dependency-mutation regressions for evaluation order.
// They do not claim original CLR mutation-profile or whole-page evidence.
func TestWAPBookListRenderGoOnlyPostGetterOrdering(t *testing.T) {
	s := &WAPBookListState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{}}}
	s.HTTPStart = legacy.TextFromString("old/")
	s.SiteID = legacy.TextFromString("old-site")
	s.SID = legacy.TextFromString("old-sid")
	s.CurrentPage = 1
	s.STypeLink = legacy.TextFromString("&amp;stype=7")
	row := &WAPBBSModel{ID: 101, BookClassID: 7, BookRe: 3, BookClick: 9,
		BookTitle: legacy.TextFromString("title"), BookAuthor: legacy.TextFromString("author")}
	s.List = &WAPBBSList{Rows: []*WAPBBSModel{row}}
	counts := map[string]int{}
	order := []string{}
	mutate := func(name string) {
		counts[name]++
		order = append(order, name)
		switch {
		case name == "book_classid" && counts[name] == 1:
			s.HTTPStart, s.SiteID = legacy.TextFromString("after-first/"), legacy.TextFromString("site-first")
			s.SID, s.CurrentPage = legacy.TextFromString("sid-first"), 2
		case name == "id" && counts[name] == 1:
			s.HTTPStart, s.SiteID = legacy.TextFromString("after-id/"), legacy.TextFromString("site-id")
			s.SID, s.CurrentPage = legacy.TextFromString("sid-id"), 3
		case name == "book_title":
			s.HTTPStart, s.SiteID = legacy.TextFromString("after-title/"), legacy.TextFromString("site-title")
			s.SID, s.CurrentPage = legacy.TextFromString("sid-title"), 4
		case name == "book_author":
			s.HTTPStart, s.SiteID = legacy.TextFromString("reply/"), legacy.TextFromString("reply-site")
			s.SID, s.CurrentPage = legacy.TextFromString("reply-sid"), 5
		case name == "book_classid" && counts[name] == 2:
			s.HTTPStart, s.SiteID = legacy.TextFromString("after-reply-class/"), legacy.TextFromString("after-reply-site")
			s.SID, s.CurrentPage = legacy.TextFromString("after-reply-sid"), 6
		case name == "id" && counts[name] == 2:
			s.SID, s.CurrentPage = legacy.TextFromString("final-sid"), 7
		case name == "book_re" && counts[name] == 1:
			s.SID, s.CurrentPage = legacy.TextFromString("re-sid"), 8
		case name == "book_re" && counts[name] == 2:
			s.SID, s.CurrentPage = legacy.TextFromString("late-sid"), 9
		}
	}
	r := wapBookListRenderer{s: s, p: WAPBookListRenderSteps{
		BBSNumber: func(model *WAPBBSModel, property string) (int64, error) {
			if model != row {
				t.Fatal("post helper changed row identity")
			}
			mutate(property)
			switch property {
			case "book_classid":
				return model.BookClassID, nil
			case "id":
				return model.ID, nil
			case "book_re":
				return model.BookRe, nil
			case "book_click":
				return model.BookClick, nil
			default:
				t.Fatalf("unexpected post number getter %s", property)
				return 0, nil
			}
		},
		BBSText: func(model *WAPBBSModel, property string) (legacy.Text, error) {
			if model != row {
				t.Fatal("post helper changed row identity")
			}
			mutate(property)
			if property == "book_title" {
				return model.BookTitle, nil
			}
			if property == "book_author" {
				return model.BookAuthor, nil
			}
			t.Fatalf("unexpected post text getter %s", property)
			return nil, nil
		},
	}}
	got := r.post(false, 0, "", "<br/>")
	want := legacy.TextFromString("<a href=\"old/bbs/book_view.aspx?siteid=old-site&amp;classid=7&amp;id=101&amp;lpage=3&amp;stype=7&amp;sid=sid-id\">title</a>[author/<a href=\"reply/bbs/book_re.aspx?actoin=class&amp;siteid=reply-site&amp;classid=7&amp;id=101&amp;getTotal=3&amp;lpage=8&amp;sid=re-sid\">3</a>\u56de/9\u9605]<br/>")
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("post prefix/late field read order differs\ngot: %s\nwant: %s", got.String(), want.String())
	}
	if !reflect.DeepEqual(order, []string{"book_classid", "id", "book_title", "book_author", "book_classid", "id", "book_re", "book_re", "book_click"}) {
		t.Fatalf("post getter sequence differs: %v", order)
	}
	if s.CurrentPage != 9 || s.SID.String() != "late-sid" || s.HTTPStart.String() != "after-reply-class/" {
		t.Fatal("post regression did not preserve actual getter side effects")
	}
}

func TestWAPBookListRenderGoOnlyLogoGetterOrdering(t *testing.T) {
	for _, wml := range []bool{false, true} {
		t.Run(map[bool]string{false: "html", true: "wml"}[wml], func(t *testing.T) {
			s := &WAPBookListState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{}}}
			s.Class = NewWAPClassModel()
			s.Ad = NewWAPAdShowModel()
			s.Ad.SecondShowTop = legacy.TextFromString("")
			s.HTTPStart = legacy.TextFromString("old/")
			html := legacy.Text{}
			s.HTML = &html
			calls := 0
			r := wapBookListRenderer{s: s, p: WAPBookListRenderSteps{ClassText: func(model *WAPClassModel, property string) (legacy.Text, error) {
				if model != s.Class {
					t.Fatal("logo helper changed class identity")
				}
				switch property {
				case "siteimg":
					calls++
					if calls == 3 {
						s.HTTPStart = legacy.TextFromString("new/")
					}
					return legacy.TextFromString("logo.png"), nil
				case "introduce":
					return legacy.TextFromString(""), nil
				default:
					t.Fatalf("unexpected logo getter %s", property)
					return nil, nil
				}
			}}}
			r.intro(wml)
			want := "<div class=\"logo\"><img src=\"old/logo.png\" alt=\"LOGO\"/></div>"
			if wml {
				want = "<img src=\"old/logo.png\" alt=\"LOGO\"/><br/>"
			}
			if calls != 3 || !reflect.DeepEqual(html, legacy.TextFromString(want)) || s.HTTPStart.String() != "new/" {
				t.Fatalf("logo getter must retain captured old prefix but preserve new HTTPStart: calls=%d body=%s start=%s", calls, html.String(), s.HTTPStart.String())
			}
		})
	}
}

func TestWAPBookListRenderGoOnlyNameGetterBeforeWML(t *testing.T) {
	s := &WAPBookListState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{}}}
	s.Class = NewWAPClassModel()
	s.SType = legacy.TextFromString("")
	oldContext, newContext := &WAPWMLContext{}, &WAPWMLContext{}
	s.WML = oldContext
	stop := errors.New("Go-only stop after Top boundary")
	order := []string{}
	err := RenderWAPBookList(s, WAPBookListRenderSteps{
		Response: func() (*WAPBookListResponse, error) {
			order = append(order, "response")
			return &WAPBookListResponse{}, nil
		},
		ClassText: func(model *WAPClassModel, property string) (legacy.Text, error) {
			order = append(order, "class-name")
			if model != s.Class || property != "classname" {
				t.Fatal("unexpected name getter")
			}
			s.WML = newContext
			return legacy.TextFromString("page-title"), nil
		},
		Top: func(title legacy.Text, context *WAPWMLContext) (*legacy.Text, error) {
			order = append(order, "top")
			if title.String() != "page-title" || context != newContext || context == oldContext {
				t.Fatal("Top must acquire WML after the class-name getter")
			}
			return nil, stop
		},
	})
	if !errors.Is(err, stop) || s.WML != newContext || !reflect.DeepEqual(order, []string{"response", "class-name", "top"}) {
		t.Fatalf("name/WML evaluation order differs: err=%v order=%v", err, order)
	}
}
