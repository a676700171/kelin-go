package render

import (
	"net/url"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestLatestLinkVoteShareRetainsOriginAndTransfersToDetail(t *testing.T) {
	for _, origin := range []string{"http://share.test:8080/", "/"} {
		s, p, response, _ := linkViewLatestFixture()
		x := legacy.TextFromString
		s.HTTPStart = x(origin)
		s.LinkPaths = auth.WAPLinkPagePaths{Vote: "/link/vote.html", View: "/link/book_view.html", List: "/link/book_list.html", Home: "/", Go: "/link/go.html"}
		if _, err := RenderWAPLinkView(s, p); err != nil {
			t.Fatal(err)
		}
		var share string
		tokens := html.NewTokenizer(strings.NewReader(response.body.String()))
		for {
			tt := tokens.Next()
			if tt == html.ErrorToken {
				break
			}
			if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
				continue
			}
			tag := tokens.Token()
			if tag.Data != "input" {
				continue
			}
			for _, a := range tag.Attr {
				if a.Key == "value" && strings.HasPrefix(a.Val, "大家快来投我一票：A site ") {
					share = strings.TrimPrefix(a.Val, "大家快来投我一票：A site ")
				}
			}
		}
		if share != origin+"link/vote.html?id=1000-8-73" {
			t.Fatalf("copied vote address: %q", share)
		}
		u, err := url.Parse(share)
		if err != nil {
			t.Fatal(err)
		}
		var target string
		err = auth.LoadWAPLinkVote(auth.WAPLinkVoteSteps{
			QueryGet: func(k legacy.Text) (legacy.Text, error) { return x(u.Query().Get(k.String())), nil },
			Trim:     auth.TrimWAPLinkListText, IsNumeric: legacy.CLRIsNumericZhCN, ViewPath: s.LinkPaths.ViewPagePath(),
			Transfer: func(v legacy.Text) error { target = v.String(); return nil },
		})
		if err != nil || target != "/link/book_view.html?action=smalltype&siteid=1000&classid=8&id=73" {
			t.Fatal("vote landing did not retain public detail identity", target, err)
		}
	}
}
