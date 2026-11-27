package render

import (
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkListLatestNilConfigDelegatesRetainedOutput(t *testing.T) {
	s1, p1, out1 := linkContinuationRender()
	s2, p2, out2 := linkContinuationRender()
	ended1, err1 := RenderWAPLinkList(s1, p1)
	ended2, err2 := RenderWAPLinkListLatest(s2, p2, WAPLinkListLatestRenderSteps{})
	if ended1 != ended2 || err1 != err2 || len(*out1) != len(*out2) {
		t.Fatal("zero latest option altered original contract")
	}
	for i := range *out1 {
		if (*out1)[i].String() != (*out2)[i].String() {
			t.Fatal("zero latest option changed output")
		}
	}
}

func TestWAPLinkListLatestMissingRealLayoutOwnerStopsBeforeOutput(t *testing.T) {
	s, p, out := linkContinuationRender()
	s.Ver = legacy.TextFromString("2")
	_, err := RenderWAPLinkListLatest(s, p, WAPLinkListLatestRenderSteps{Config: &auth.WAPLinkListLatestDisplay{Layout: legacy.TextFromString("6")}, Pager: func(s *auth.WAPLinkListState, _ legacy.Text) (legacy.Text, error) { return s.LinkURL, nil }})
	if !errors.Is(err, ErrWAPLinkListRenderPending) || len(*out) != 0 {
		t.Fatal("unowned latest layout emitted pretend page")
	}
}

// The layout callback below is a boundary probe, not an implementation or
// acceptance oracle for Page_Layout geometry.
func TestWAPLinkListLatestDTOAndPaginationDOM(t *testing.T) {
	x := legacy.TextFromString
	for _, layout := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "100"} {
		s, p, out := linkContinuationRender()
		s.Ver, s.ClassID, s.Action = x("2"), x("8"), x("new")
		s.CurrentPage, s.Index = 2, 10
		s.LinkPaths = auth.WAPLinkPagePaths{View: "/link/book_view.html", List: "/link/book_list.html", Search: "/link/book_search.html", Add: "/link/add.html", Home: "/"}
		s.LinkURL = x(`<nav id="original-pager"><a href="/link/book_list.html?siteid=1000&amp;classid=8&amp;page=3">3</a></nav>`)
		date, err := legacy.CLRBusinessDateTime(time.Date(2026, 11, 25, 13, 14, 0, 0, legacy.Shanghai()), 0)
		if err != nil {
			t.Fatal(err)
		}
		row := &auth.WAPLinkModel{ID: 73, ClassID: 8, Title: x("TITLE"), Image: x("upload/logo.png"), ClassName: x("CLASS"), BookDate: date, Top: 1, Good: 1, Click: 4, Re: 5}
		s.Models = []*auth.WAPLinkModel{row}
		calls := 0
		_, err = RenderWAPLinkListLatest(s, p, WAPLinkListLatestRenderSteps{Config: &auth.WAPLinkListLatestDisplay{Layout: x(layout), Width: x("120"), Height: x("0"), ShowRank: x("0"), WMLLayout: x("template"), DownLink: x("")},
			Pager: func(state *auth.WAPLinkListState, _ legacy.Text) (legacy.Text, error) {
				if state != s {
					t.Fatal("wrong pager state")
				}
				return s.LinkURL, nil
			},
			GetWMLContent: func(template, site legacy.Text) (legacy.Text, error) {
				if template.String() != "template" || site.String() != "1000" {
					t.Fatal("unbound layout100 template")
				}
				return x("RESOLVED"), nil
			},
			GetListLayout: func(items []*auth.WAPLinkLatestLayoutItem, spec legacy.Text, w *auth.WAPWMLContext, module legacy.Text) (legacy.Text, error) {
				calls++
				if len(items) != 1 || module.String() != "link" || w != s.WML {
					t.Fatal("wrong typed layout call")
				}
				wantSpec := layout + "*120*0"
				if layout == "100" {
					wantSpec = "100*RESOLVED"
				}
				if spec.String() != wantSpec {
					t.Fatal("wrong layout args")
				}
				item := items[0]
				if item.ImageURL.String() != "http://host/link/upload/logo.png" || item.Num.String() != "11." || item.Time.String() != "2026/11/25 13:14:00" || !strings.Contains(item.Content.String(), "11-25 13:14") || !strings.Contains(item.LinkURL.String(), "siteid=1000&amp;classid=8&amp;id=73&amp;lpage=2") {
					t.Fatalf("layout %s: image=%q rank=%q date=%q content=%q link=%q", layout, item.ImageURL.String(), item.Num.String(), item.Time.String(), item.Content.String(), item.LinkURL.String())
				}
				inlineDate := layout == "0" || layout == "1" || layout == "2" || layout == "3" || layout == "4"
				if strings.Contains(item.Title.String(), "11-25 13:14") != inlineDate {
					t.Fatal("layout title/content cutoff differs")
				}
				if !strings.HasPrefix(row.Title.String(), `<img src="http://host/NetImages/jing.gif"`) || !strings.Contains(row.Title.String(), "ding.gif") {
					t.Fatal("source marker mutation/order differs")
				}
				return x(`<article id="layout-probe"></article>`), nil
			},
		})
		if err != nil || calls != 1 || len(*out) != 4 {
			t.Fatal(layout, calls, err)
		}
		doc, err := html.Parse(strings.NewReader((*out)[1].String()))
		if err != nil {
			t.Fatal(err)
		}
		pagers, probes := 0, 0
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			for _, a := range n.Attr {
				if a.Key == "id" && a.Val == "original-pager" {
					pagers++
				}
				if a.Key == "id" && a.Val == "layout-probe" {
					probes++
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
		if pagers != 1 || probes != 1 || !strings.Contains((*out)[1].String(), s.LinkURL.String()) {
			t.Fatal("pager DOM or owner layout output reconstructed")
		}
	}
}
