package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func latestLinkPageFixture(t *testing.T) (*WAPLinkListLatestState, WAPLinkListLatestPageSteps, map[string]legacy.Text, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	b, q, values, _ := linkContinuationPage(t)
	b.Class.SmallImg = x("||||hot|| down ||3|120*80|14||1|305")
	b.LinkPaths = WAPLinkPagePaths{List: "/link/list.html"}
	b.SID = x("must-not-appear")
	s := &WAPLinkListLatestState{WAPLinkListState: b}
	events := []string{}
	session := map[string]legacy.Text{}
	q.CheckFunction = func(legacy.Text, int64) error { events = append(events, "check"); return nil }
	p := WAPLinkListLatestPageSteps{WAPLinkListPageSteps: q, Config: WAPLinkListLatestConfigSteps{RequestValue: q.RequestValue, IsNumeric: WAPAlbumListReferenceIsNumeric,
		SessionRead: func(k legacy.Text) (legacy.Text, bool, error) {
			events = append(events, "session-read")
			v, ok := session[k.String()]
			return v, ok, nil
		},
		SessionWrite: func(k, v legacy.Text) error {
			events = append(events, "session-write")
			session[k.String()] = v
			return nil
		}},
		Rewrite:       func() (legacy.Text, error) { events = append(events, "rewrite"); return x("0"), nil },
		NativeHTMLURL: func(url legacy.Text) (legacy.Text, error) { return concatWAPGateText(url, x("&amp;page=[lpage]")), nil },
		PageLinkLatest: func(in WAPLayoutPaginationInput) (legacy.Text, error) {
			events = append(events, "pager")
			return RenderWAPLayoutPagination(in, WAPLayoutPaginationSteps{AppString: func(legacy.Text) (legacy.Text, error) { return x(""), nil }, IndexOf: latestLinkLayoutIndex})
		},
	}
	p.Count = func(_ any, where legacy.Text) (int32, error) {
		events = append(events, "count")
		if s.Display == nil {
			t.Fatal("count preceded latest configuration")
		}
		return 10, nil
	}
	p.ListVo = func(_ any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*WAPLinkModel, error) {
		events = append(events, "list")
		if s.Display == nil || size != 2 || page < 1 || fields.String() != "*" || direction != 1 {
			t.Fatal(s.Display, size, page, fields, direction)
		}
		return []*WAPLinkModel{}, nil
	}
	return s, p, values, &events
}

func TestWAPLinkListLatestGoFirstConfigBeforeQueries(t *testing.T) {
	x := legacy.TextFromString
	s, p, v, events := latestLinkPageFixture(t)
	v["action"] = x("class")
	v["go"] = x("first")
	v["buju"] = x("16")
	v["getTotal"] = x("")
	v["page"] = x("2")
	if err := LoadWAPLinkListLatestPage(s, p); err != nil {
		t.Fatal(err)
	}
	if s.Action.String() != "hot" || s.Display.Layout.String() != "16" || s.Display.Width.String() != "120" || s.Display.Height.String() != "80" || s.DownLink.String() != "down" || s.Class.Name.String() != "Links.最热内容" || s.PageSize != 2 {
		t.Fatal(s, s.Display)
	}
	if !reflect.DeepEqual(*events, []string{"session-write", "count", "rewrite", "pager", "list"}) {
		t.Fatal(*events)
	}
	pager := s.LinkURL.String()
	if !strings.Contains(pager, `class="pgs cl"`) || !strings.Contains(pager, "?action=hot&amp;siteid=1000&amp;classid=891&amp;getTotal=10") ||
		strings.Contains(pager, "?sid=") || strings.Contains(pager, "&amp;sid=") || strings.Contains(pager, "&sid=") || strings.Contains(pager, s.SID.String()) || len(s.LinkTOP) != 0 {
		t.Fatal(s.LinkURL.String(), s.LinkTOP)
	}
}

func TestWAPLinkListLatestClassAndActionQueryRules(t *testing.T) {
	x := legacy.TextFromString
	for _, mode := range []string{"class", "new", "hot", "smalltype", "back", "good", "checking", "search", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			s, p, v, _ := latestLinkPageFixture(t)
			v["action"] = x(mode)
			v["getTotal"] = x("")
			v["page"] = x("1")
			v["key"] = x("a%_")
			v["type"] = x("title")
			var condition, order legacy.Text
			p.ListVo = func(_ any, size, page int64, where, fields, by legacy.Text, total int64, direction int32) ([]*WAPLinkModel, error) {
				condition, order = where, by
				return nil, nil
			}
			if err := LoadWAPLinkListLatestPage(s, p); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(condition.String(), "book_classid in (select classid from [class] where childid=891 union select '891') ") || s.PageSize != 2 {
				t.Fatal(condition, s.PageSize)
			}
			wantAction := mode
			if mode == "back" {
				wantAction = "new"
			}
			if mode == "unknown" {
				wantAction = "class"
			}
			if !strings.Contains(s.LinkURL.String(), "action="+wantAction+"&amp;") {
				t.Fatal(s.LinkURL.String())
			}
			if mode == "class" || mode == "unknown" {
				if order.String() != "book_top desc,last_time" {
					t.Fatal(order)
				}
			}
			if mode == "good" && !strings.Contains(condition.String(), "book_good=1") {
				t.Fatal(condition)
			}
			if mode == "checking" && (!strings.HasPrefix(condition.String(), " userid=") || !strings.Contains(condition.String(), "ishidden=1")) {
				t.Fatal(condition)
			}
			if mode == "search" && (!strings.Contains(condition.String(), "a[%][_]") || !strings.Contains(s.LinkURL.String(), "type=title&amp;key=")) {
				t.Fatal(condition, s.LinkURL)
			}
		})
	}
}

func TestWAPLinkListLatestPagerOverloadsAndConfigFailure(t *testing.T) {
	x := legacy.TextFromString
	s, p, v, _ := latestLinkPageFixture(t)
	v["action"] = x("hot")
	v["getTotal"] = x("2147483648")
	p.Rewrite = func() (legacy.Text, error) { return x("1"), nil }
	called := false
	p.PageLinkLatest = func(in WAPLayoutPaginationInput) (legacy.Text, error) {
		called = true
		if !in.Rewrite || in.Total != 2147483648 || !strings.Contains(in.HTMLURL.String(), "page=[lpage]") || strings.Contains(in.HTMLURL.String(), ".aspx") {
			t.Fatal(in)
		}
		return x("HTML-PAGER"), nil
	}
	if err := LoadWAPLinkListLatestPage(s, p); err != nil || !called || s.LinkURL.String() != "HTML-PAGER" {
		t.Fatal(s.LinkURL, called, err)
	}
	s, p, v, _ = latestLinkPageFixture(t)
	v["getTotal"] = x("")
	stop := errors.New("session writer failed")
	p.Config.RequestValue = func(legacy.Text) (legacy.Text, error) { return x("6"), nil }
	p.Config.SessionWrite = func(legacy.Text, legacy.Text) error { return stop }
	p.Count = func(any, legacy.Text) (int32, error) { t.Fatal("count after config failure"); return 0, nil }
	if err := LoadWAPLinkListLatestPage(s, p); err != stop || s.Display != nil {
		t.Fatal(s.Display, err)
	}
}

func TestWAPLinkListLatestLifecycleStopsBeforeConfig(t *testing.T) {
	stop := errors.New("bootstrap sentinel")
	s := &WAPLinkListLatestState{WAPLinkListState: NewWAPLinkListState(legacy.TextFromString("saved"))}
	initialClass := s.Class
	p := WAPLinkListLatestPageSteps{Config: WAPLinkListLatestConfigSteps{RequestValue: func(legacy.Text) (legacy.Text, error) { t.Fatal("config before lifecycle"); return nil, nil }}}
	base := WAPHomepageSteps{Bootstrap: WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) { return nil, stop }}}
	if err := LoadWAPLinkListLatest(s, base, p); !errors.Is(err, stop) || s.Class != initialClass || s.Display != nil {
		t.Fatal(s, err)
	}
}
