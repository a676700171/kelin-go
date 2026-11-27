package render

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkContinuationRender() (*auth.WAPLinkListState, WAPLinkListRenderSteps, *[]legacy.Text) {
	x := legacy.TextFromString
	s := auth.NewWAPLinkListState(x("saved"))
	s.SiteID, s.ClassID, s.SID, s.HTTPStart, s.Ver = x("1000"), x("0"), x("RAW"), x("http://host/"), x("1")
	s.Class = &auth.WAPClassModel{Name: x("TITLE"), Position: x("left"), ParentID: 8, SiteImg: x("NetImages/no.gif"), Introduce: x(""), DownTip: x("")}
	s.WML = &auth.WAPWMLContext{}
	out := []legacy.Text{}
	p := WAPLinkListRenderSteps{
		Response: func() (func(legacy.Text) error, error) {
			return func(v legacy.Text) error { out = append(out, slices.Clone(v)); return nil }, nil
		},
		Top:     func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return x("TOP"), nil },
		Down:    func(*auth.WAPWMLContext) (legacy.Text, error) { return x("DOWN"), nil },
		GetVS:   func(*auth.WAPWMLContext) (legacy.Text, error) { return x("VS"), nil },
		Convert: func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return v, nil },
		WEB:     func(legacy.Text) (legacy.Text, error) { return x(""), nil },
		IndexOf: func(source, value legacy.Text) (int, error) {
			for i := 0; i+len(value) <= len(source); i++ {
				if slices.Equal(source[i:i+len(value)], value) {
					return i, nil
				}
			}
			return -1, nil
		},
		Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		Clear:     func() error { out = nil; return nil }, End: func() error { return nil },
	}
	return s, p, &out
}

func TestWAPLinkListContinuationRender(t *testing.T) {
	x := legacy.TextFromString
	t.Run("wml-null-text-and-literal-output", func(t *testing.T) {
		s, p, out := linkContinuationRender()
		p.WEB = func(legacy.Text) (legacy.Text, error) { t.Fatal("WML called WEB"); return nil, nil }
		ended, err := RenderWAPLinkList(s, p)
		if err != nil || ended || len(*out) != 4 || (*out)[0].String() != "TOP" || (*out)[2].String() != "" || (*out)[3].String() != "DOWN" {
			t.Fatal(ended, err, *out)
		}
		want := "<p align=\"left\"><br/><select name=\"sort\" value=\"\"><option value=\"hot\" onpick=\"http://host/link/book_list.aspx?action=hot&amp;classid=0&amp;siteid=1000&amp;sid=RAW\">\u4eba\u6c14\u6392\u884c</option><option value=\"new\" onpick=\"http://host/link/book_list.aspx?action=new&amp;classid=0&amp;siteid=1000&amp;sid=RAW\">\u6700\u65b0\u6392\u884c</option><option value=\"back\" onpick=\"http://host/link/book_list.aspx?action=back&amp;classid=0&amp;siteid=1000&amp;sid=RAW\">\u94fe\u5165\u6392\u884c</option><option value=\"smalltype\" onpick=\"http://host/link/book_list.aspx?action=smalltype&amp;classid=0&amp;siteid=1000&amp;sid=RAW\">\u6295\u7968\u6392\u884c</option><option value=\"good\" onpick=\"http://host/link/book_list.aspx?action=good&amp;classid=0&amp;siteid=1000&amp;sid=RAW\">\u63a8\u8350\u7f51\u7ad9</option><option value=\"checking\" onpick=\"http://host/link/book_list.aspx?action=checking&amp;classid=0&amp;siteid=1000&amp;sid=RAW\">\u5ba1\u6838\u4e2d\u7f51\u7ad9</option></select>-<b><a href=\"http://host/link/admin_WAPadd.aspx?action=go&amp;siteid=1000&amp;classid=0&amp;page=1&amp;sid=RAW\">\u52a0\u5165\u7f51\u7ad9</a></b><br/>\u6682\u65e0\u8bb0\u5f55\uff01<br/><br/><a href=\"http://host/wapindex.aspx?siteid=1000&amp;classid=8&amp;sid=RAW\">\u8fd4\u56de\u4e0a\u7ea7</a> <a href=\"http://host/wapindex.aspx?siteid=1000&amp;classid=0&amp;sid=RAW\">\u8fd4\u56de\u9996\u9875</a>VS</p>"
		if (*out)[1].String() != want {
			t.Fatal("WML literal differs", (*out)[1].String())
		}
	})
	t.Run("html-raw-row-and-empty-list-distinction", func(t *testing.T) {
		s, p, out := linkContinuationRender()
		s.Ver = x("2")
		s.ClassID = x("00")
		s.Action = x("hot")
		s.Index = 4
		s.Models = []*auth.WAPLinkModel{{ID: 42, ClassID: 9, Top: 1, Good: 2, Click: 7, Re: 3, Title: x("<raw>")}, {ID: 43, ClassID: 10, Top: 2, Good: 1, Title: x("B")}}
		if _, err := RenderWAPLinkList(s, p); err != nil {
			t.Fatal(err)
		}
		body := (*out)[1].String()
		for _, v := range []string{"<option value=\"class\">\u52a8\u6001\u6392\u884c</option>", "<option value=\"hot\" selected >", "<div class=\"line1\">5.", "<div class=\"line2\">6.", "classid=9&amp;id=42&amp;lpage=1", ">\u003craw\u003e(\u70b97/\u8fd43)</a>"} {
			if !strings.Contains(body, v) {
				t.Fatal(v, body)
			}
		}
		if strings.Count(body, "NetImages/ding.gif") != 1 || strings.Count(body, "NetImages/jing.gif") != 1 || strings.Contains(body, "\u6682\u65e0\u8bb0\u5f55") {
			t.Fatal(body)
		}
		s, p, out = linkContinuationRender()
		s.Ver = x("2")
		s.Models = []*auth.WAPLinkModel{}
		if _, err := RenderWAPLinkList(s, p); err != nil || strings.Contains((*out)[1].String(), "\u6682\u65e0\u8bb0\u5f55") {
			t.Fatal(err, *out)
		}
	})
	t.Run("wrapper-first-subtitle-utf16-and-end", func(t *testing.T) {
		s, p, out := linkContinuationRender()
		s.Ver = x("3")
		s.Class.Introduce = append(x("PRE<div class=\"subtitle\">EARLY"), uint16(0xd800))
		var seen legacy.Text
		index := p.IndexOf
		p.IndexOf = func(a, b legacy.Text) (int, error) { seen = slices.Clone(a); return index(a, b) }
		p.WEB = func(legacy.Text) (legacy.Text, error) { s.Ad = nil; return x("A[view]B[view]C"), nil }
		p.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) { t.Fatal("VS after End"); return nil, nil }
		p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { t.Fatal("footer after End"); return nil, nil }
		ended, err := RenderWAPLinkList(s, p)
		if err != nil || !ended || len(*out) != 1 {
			t.Fatal(ended, err, *out)
		}
		i, e := index(seen, x("<div class=\"subtitle\">"))
		if e != nil || i != 3 {
			t.Fatal(i, e)
		}
		want := linkListRenderConcat(x("A"), seen[i:], x("B"), seen[i:], x("C"))
		if !slices.Equal((*out)[0], want) || !slices.Contains((*out)[0], uint16(0xd800)) {
			t.Fatal("UTF16 wrapper replacement differs")
		}
	})
	t.Run("substring-before-clear-and-null-web-after-clear", func(t *testing.T) {
		for _, missing := range []bool{true, false} {
			s, p, out := linkContinuationRender()
			s.Ver = x("3")
			clears := 0
			p.Clear = func() error { clears++; *out = nil; return nil }
			p.End = func() error { t.Fatal("End after wrapper error"); return nil }
			if missing {
				p.WEB = func(legacy.Text) (legacy.Text, error) { return x("[view]"), nil }
				p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return -1, nil }
			} else {
				p.WEB = func(legacy.Text) (legacy.Text, error) { return nil, nil }
			}
			_, err := RenderWAPLinkList(s, p)
			if missing {
				var e *WAPLinkListSubstringError
				if !errors.As(err, &e) || clears != 0 || len(*out) != 1 {
					t.Fatal(err, clears, *out)
				}
			} else if !errors.Is(err, legacy.ErrCLRNullString) || clears != 1 || len(*out) != 0 {
				t.Fatal(err, clears, *out)
			}
		}
	})
	t.Run("clear-and-end-reacquire-response", func(t *testing.T) {
		for _, stop := range []int{2, 4} {
			s, p, out := linkContinuationRender()
			s.Ver = x("3")
			p.WEB = func(legacy.Text) (legacy.Text, error) { return x("[view]"), nil }
			response := p.Response
			calls, clears, ends := 0, 0, 0
			p.Response = func() (func(legacy.Text) error, error) {
				calls++
				if calls == stop {
					return nil, nil
				}
				return response()
			}
			clear := p.Clear
			p.Clear = func() error { clears++; return clear() }
			p.End = func() error { ends++; return nil }
			_, err := RenderWAPLinkList(s, p)
			if !errors.Is(err, legacy.ErrCLRNullString) || ends != 0 || calls != stop {
				t.Fatal(err, calls, ends)
			}
			if stop == 2 && (clears != 0 || (*out)[0].String() != "TOP") {
				t.Fatal(clears, *out)
			}
			if stop == 4 && (clears != 1 || len(*out) != 1) {
				t.Fatal(clears, *out)
			}
		}
	})
	t.Run("append-captures-builder-before-helper", func(t *testing.T) {
		s, p, _ := linkContinuationRender()
		old := s.HTML
		replacement := x("NEW")
		p.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) { s.HTML = &replacement; return x("VALUE"), nil }
		r := linkListRenderer{s, p}
		r.appendBuild(func() legacy.Text { return linkListRenderMust(p.GetVS(s.WML)) })
		if old.String() != "VALUE" || replacement.String() != "NEW" {
			t.Fatal(old.String(), replacement.String())
		}
		s.HTML = nil
		func() {
			defer func() {
				v := recover()
				f, ok := v.(linkListRenderFailure)
				if !ok || !errors.Is(f.err, legacy.ErrCLRNullString) {
					t.Fatal(v)
				}
			}()
			r.appendBuild(func() legacy.Text { return linkListRenderMust(p.GetVS(s.WML)) })
			t.Fatal("nil captured receiver succeeded")
		}()
	})
	t.Run("row-null-after-number-keeps-prefix", func(t *testing.T) {
		s, p, out := linkContinuationRender()
		s.Ver = x("2")
		s.Models = []*auth.WAPLinkModel{{ID: 1}}
		p.AfterAppend = func(s *auth.WAPLinkListState) error {
			if strings.HasSuffix(s.HTML.String(), "<div class=\"line1\">1.") {
				s.Models = nil
			}
			return nil
		}
		_, err := RenderWAPLinkList(s, p)
		if !errors.Is(err, legacy.ErrCLRNullString) || len(*out) != 1 || !strings.HasSuffix(s.HTML.String(), "<div class=\"line1\">1.") {
			t.Fatal(err, *out, s.HTML.String())
		}
	})
}
