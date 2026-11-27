package render

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func rankRenderFixture() (*auth.WAPBookListRankState, WAPBookListRankRenderSteps, *string, *[]string) {
	x := legacy.TextFromString
	s := auth.NewWAPBookListRankState(x("instance"))
	s.Class = &auth.WAPClassModel{Name: x("old"), Position: x("left"), SmallImg: x("")}
	s.Site = &auth.WAPUserModel{SiteMoneyName: x("coins")}
	s.SiteID, s.ClassID, s.HTTPStart, s.SID, s.Ver, s.Lang = x("1000"), x("876"), x("http://local/"), x("sid-value"), x("5"), x("0")
	s.LinkTOP, s.LinkURL, s.Index = x("TOP-PAGER"), x("BOTTOM-PAGER"), 10
	s.ERROR = x("ORIGINAL-ERROR")
	m := auth.NewWAPLayoutUserModel()
	m.UserID, m.Nickname, m.IDName = 123, x("nick"), x("color")
	m.Money, m.Expr, m.BBSCount, m.BBSReCount, m.ZoneCount, m.TJCount = 7, 8, 9, 10, 11, 12
	s.List = []*auth.WAPLayoutUserModel{m}
	output := ""
	events := []string{}
	p := WAPBookListRankRenderSteps{ReferenceTemplate: true}
	p.Top = func(title legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		events = append(events, "top:"+title.String())
		return x("TOP"), nil
	}
	p.Write = func(v legacy.Text) error { events = append(events, "write"); output += v.String(); return nil }
	p.WEB = func(legacy.Text) (legacy.Text, error) { events = append(events, "web"); return x(""), nil }
	p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		events = append(events, "convert")
		return v, nil
	}
	p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { events = append(events, "down"); return x("DOWN"), nil }
	p.VS = func(*auth.WAPWMLContext) (legacy.Text, error) { events = append(events, "vs"); return x("VS"), nil }
	p.Query = func() (legacy.Text, error) { events = append(events, "query"); return x("return-path"), nil }
	p.URLEncode = func(v legacy.Text) (legacy.Text, error) {
		events = append(events, "encode")
		return x("encoded-" + v.String()), nil
	}
	p.ColorNickname = func(id, nick, lang, ver legacy.Text) (legacy.Text, error) {
		events = append(events, "nickname")
		return nick, nil
	}
	p.Clear = func() error { events = append(events, "clear"); output = ""; return nil }
	p.End = func() error { events = append(events, "end"); return nil }
	return s, p, &output, &events
}

func TestWAPBookListRankRenderProfiles20261111(t *testing.T) {
	for stype := 0; stype < 6; stype++ {
		for _, mode := range []string{"html", "wml", "web"} {
			t.Run(fmt.Sprintf("%d_%s", stype, mode), func(t *testing.T) {
				s, p, out, events := rankRenderFixture()
				s.SType = legacy.TextFromString(fmt.Sprint(stype))
				if mode == "wml" {
					s.Ver = legacy.TextFromString("1")
				}
				if mode == "web" {
					p.WEB = func(legacy.Text) (legacy.Text, error) {
						*events = append(*events, "web")
						return legacy.TextFromString("TEMPLATE:[view]"), nil
					}
					p.Convert = func(v legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
						*events = append(*events, "convert")
						if strings.Contains(v.String(), "[view]") || !strings.Contains(v.String(), "TOP11.") {
							t.Fatal("view must be replaced before conversion", v)
						}
						return v, nil
					}
				}
				end, err := RenderWAPBookListRank(s, p)
				if err != nil || end != (mode == "web") {
					t.Fatal(end, err)
				}
				titles := []string{"\u5e16\u5b50\u6392\u884c", "\u56de\u5e16\u6392\u884c", "\u91d1\u5e01\u6392\u884c", "\u7ecf\u9a8c\u6392\u884c", "\u4eba\u6c14\u6392\u884c", "\u63a8\u8350\u6392\u884c"}
				if (*events)[0] != "top:"+titles[stype] {
					t.Fatal("original title", *events)
				}
				metrics := []string{"&amp;type=pub", "bbs/book_re_my.aspx?action=class", "coins(7)", "\u7ecf\u9a8c(8)", "\u7a7a\u95f4\u4eba\u6c14(11)", "\u5df2\u63a8\u835012\u4e2a\u4f1a\u5458"}
				if !strings.Contains(*out, metrics[stype]) {
					t.Fatal("original metric", *out)
				}
				if strings.Contains(strings.Join(*events, ","), "vs") != (mode == "wml") {
					t.Fatal("VS branch", *events)
				}
				for _, part := range []string{"TOP11.", "touserid=123&amp;backurl=encoded-return-path", "nick</a>(ID123)", "BOTTOM-PAGER"} {
					if !strings.Contains(*out, part) {
						t.Fatal(part, *out)
					}
				}
				want := []string{"query", "encode", "nickname"}
				var got []string
				for _, e := range *events {
					if e == "query" || e == "encode" || e == "nickname" {
						got = append(got, e)
					}
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatal(*events)
				}
				if mode == "wml" && !strings.Contains(*out, "TOP-PAGER") || mode != "wml" && strings.Contains(*out, "TOP-PAGER") {
					t.Fatal("TOP pager branch")
				}
				if mode == "wml" && strings.Contains(*out, "&amp;sid=") || mode != "wml" && stype < 2 && !strings.Contains(*out, "&amp;sid=sid-value") {
					t.Fatal("original SID branch", *out)
				}
				if mode == "web" {
					if !reflect.DeepEqual((*events)[len(*events)-4:], []string{"clear", "convert", "write", "end"}) || strings.Contains(*out, "DOWN") || strings.Contains(*out, "ORIGINAL-ERROR") || strings.Contains(*out, "\u8fd4\u56de\u4e0a\u7ea7") {
						t.Fatal(*events, *out)
					}
				} else if !strings.HasSuffix(*out, "ORIGINAL-ERRORDOWN") {
					t.Fatal(*out)
				}
			})
		}
	}
}

func TestWAPBookListRankRenderEdge20261111(t *testing.T) {
	for _, kind := range []string{"nil-list", "empty-list", "encode-error", "unsupported"} {
		t.Run(kind, func(t *testing.T) {
			s, p, out, events := rankRenderFixture()
			s.SType = legacy.TextFromString("0")
			marker := errors.New("encode failed")
			switch kind {
			case "nil-list":
				s.List = nil
			case "empty-list":
				s.List = []*auth.WAPLayoutUserModel{}
			case "encode-error":
				p.URLEncode = func(legacy.Text) (legacy.Text, error) { return nil, marker }
			case "unsupported":
				p.ReferenceTemplate = false
			}
			_, err := RenderWAPBookListRank(s, p)
			if kind == "encode-error" {
				if !errors.Is(err, marker) || strings.Contains(strings.Join(*events, ","), "nickname") {
					t.Fatal(err, *events)
				}
				return
			}
			if kind == "unsupported" {
				if !errors.Is(err, auth.ErrWAPBookListRankPending) || *out != "" {
					t.Fatal(err, *out)
				}
				return
			}
			if err != nil || strings.Contains(*out, "\u6682\u65e0\u8bb0\u5f55") != (kind == "nil-list") {
				t.Fatal(err, *out)
			}
		})
	}
}
