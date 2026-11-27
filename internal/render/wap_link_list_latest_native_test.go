package render

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkListLatestNativeWMLAndSuppression(t *testing.T) {
	x := legacy.TextFromString
	s, p, out := linkContinuationRender()
	s.Action = x("hot")
	s.LinkPaths = auth.WAPLinkPagePaths{List: "/link/book_list.html", View: "/link/book_view.html", Home: "/"}
	s.Class.Introduce = x("")
	s.Models = []*auth.WAPLinkModel{{ID: 42, ClassID: 8, Title: x("T"), Click: 7, Re: 9}}
	s.Ad = auth.NewWAPAdShowModel()
	latest := WAPLinkListLatestRenderSteps{Config: &auth.WAPLinkListLatestDisplay{ShowRank: x("1"), DownLink: x("")}, Pager: func(*auth.WAPLinkListState, legacy.Text) (legacy.Text, error) { return x("PAGER"), nil }}
	if _, err := RenderWAPLinkListLatest(s, p, latest); err != nil {
		t.Fatal(err)
	}
	body := (*out)[1].String()
	if strings.Contains(body, "<select") || strings.Contains(body, "?sid=") || strings.Contains(body, "&amp;sid=") || strings.Contains(body, "&sid=") ||
		strings.Contains(body, ".aspx") || !strings.Contains(body, "/link/book_view.html?") || strings.Contains(body, "slideBox") || !strings.Contains(body, ">T(点7/返9)</a><br/>PAGER") {
		t.Fatal(body)
	}
}

func TestWAPLinkListLatestNativeLayoutsReachRealOwner(t *testing.T) {
	x := legacy.TextFromString
	for _, layout := range []string{"13", "14", "15", "16", "1000", "99"} {
		t.Run(layout, func(t *testing.T) {
			s, p, out := linkContinuationRender()
			s.Ver = x("2")
			s.Class.Introduce = x("")
			s.Models = []*auth.WAPLinkModel{}
			s.Ad = auth.NewWAPAdShowModel()
			seen := false
			latest := WAPLinkListLatestRenderSteps{Config: &auth.WAPLinkListLatestDisplay{Layout: x(layout), Width: x("0"), Height: x("0"), ShowRank: x("1"), DownLink: x("")}, Pager: func(*auth.WAPLinkListState, legacy.Text) (legacy.Text, error) { return x("PAGER"), nil }, GetListLayout: func(items []*auth.WAPLinkLatestLayoutItem, spec legacy.Text, w *auth.WAPWMLContext, function legacy.Text) (legacy.Text, error) {
				seen = true
				return auth.RenderWAPLinkPageLayoutNative(items, spec, w, function, auth.WAPLinkPageLayoutNativePaths{}, auth.WAPLinkPageLayoutSteps{IsNumeric: auth.WAPAlbumListReferenceIsNumeric})
			}}
			s.WML.Ver = x("2")
			if _, err := RenderWAPLinkListLatest(s, p, latest); err != nil || !seen || len(*out) != 4 {
				t.Fatal(seen, err, *out)
			}
		})
	}
}

func TestWAPLinkListLatestNativeNullWEBAndLateParse(t *testing.T) {
	x := legacy.TextFromString
	s, p, out := linkContinuationRender()
	s.Ver = x("2")
	s.Class.Introduce = x("")
	s.Ad = auth.NewWAPAdShowModel()
	s.Models = []*auth.WAPLinkModel{}
	latest := WAPLinkListLatestRenderSteps{Config: &auth.WAPLinkListLatestDisplay{Layout: x("0"), Width: x("0"), Height: x("0"), ShowRank: x("1"), DownLink: x("")}, Pager: func(*auth.WAPLinkListState, legacy.Text) (legacy.Text, error) { return x(""), nil }, GetListLayout: func([]*auth.WAPLinkLatestLayoutItem, legacy.Text, *auth.WAPWMLContext, legacy.Text) (legacy.Text, error) {
		return x("ROWS"), nil
	}}
	p.WEB = func(legacy.Text) (legacy.Text, error) { return nil, nil }
	if _, err := RenderWAPLinkListLatest(s, p, latest); !errors.Is(err, legacy.ErrCLRNullString) || len(*out) != 0 {
		t.Fatal("null WEB did not clear before throwing", err, *out)
	}
	s, p, out = linkContinuationRender()
	s.Ver = x("2")
	s.Ad = auth.NewWAPAdShowModel()
	s.Models = []*auth.WAPLinkModel{{Title: x("T"), Top: 1, Image: x("a.jpg")}}
	latest.Config.Layout = x("bad")
	if _, err := RenderWAPLinkListLatest(s, p, latest); err == nil || len(*out) != 1 || (*out)[0].String() != "TOP" || !strings.Contains(s.Models[0].Title.String(), "ding.gif") {
		t.Fatal("layout Parse moved ahead of source mutation/top", err, *out, s.Models[0])
	}
}

func TestWAPLinkListLatestNativeMissingLayoutPrecedesPagerAndTop(t *testing.T) {
	s, p, out := linkContinuationRender()
	s.Ver = legacy.TextFromString("2")
	p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
		t.Fatal("Top before missing layout failure")
		return nil, nil
	}
	latest := WAPLinkListLatestRenderSteps{Config: &auth.WAPLinkListLatestDisplay{}, Pager: func(*auth.WAPLinkListState, legacy.Text) (legacy.Text, error) {
		t.Fatal("Pager before missing layout failure")
		return nil, nil
	}}
	if _, err := RenderWAPLinkListLatest(s, p, latest); !errors.Is(err, ErrWAPLinkListRenderPending) || len(*out) != 0 {
		t.Fatal(err, *out)
	}
}
