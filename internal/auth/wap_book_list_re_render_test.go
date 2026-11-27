package auth

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type bookReRenderTrace struct {
	body  legacy.Text
	local *legacy.Text
	order []string
}

func bookReRenderFixture(t *testing.T, version, rewrite string) (*WAPBookListReState, WAPBookListReRenderSteps, *bookReRenderTrace) {
	t.Helper()
	txt := legacy.TextFromString
	base, err := NewWAPBookListState(func() (legacy.Text, error) { return txt("main"), nil })
	if err != nil {
		t.Fatal(err)
	}
	base.Action, base.Ver, base.Lang = txt("re"), txt(version), txt("cn")
	base.HTTPStart, base.SiteID, base.ClassID, base.SID = txt("/"), txt("1000"), txt("7"), txt("do-not-add")
	base.Class = NewWAPClassModel()
	base.Class.Name, base.Class.SiteImg, base.Class.Introduce = txt("Forum"), txt("NetImages/no.gif"), txt("INTRO")
	base.Class.Position, base.Class.DownTip, base.Class.ParentID = txt("left"), txt("FOOT"), 6
	base.Class.ArticleNum = 1
	base.Ad.SecondShowTop, base.Ad.SecondShowDown = txt("AD-TOP"), txt("AD-DOWN")
	base.LinkTOP, base.LinkURL, base.DownLink, base.ERROR = txt("TOPLINK"), txt("PAGES"), txt("NAV"), txt("ERR")
	base.WML = &WAPWMLContext{}
	// The independent profile must never read or replace these old collections.
	base.List, base.ListTop = &WAPBBSList{Rows: []*WAPBBSModel{nil}}, &WAPBBSList{Rows: []*WAPBBSModel{nil}}
	s := &WAPBookListReState{WAPBookListState: base, ReList: []*WAPBBSReModel{{WAPBBSModel: &WAPBBSModel{
		ID: 499, BookClassID: 7, BookTitle: txt("raw"), BookAuthor: txt("author"), BookPub: txt("42"), BookRe: 5, BookClick: 99,
	}}}}
	trace := &bookReRenderTrace{body: legacy.Text{}}
	write := func(v legacy.Text) error { trace.body = append(trace.body, v...); return nil }
	p := WAPBookListReRenderSteps{
		Hots:    txt("5000"),
		Rewrite: func() (legacy.Text, error) { trace.order = append(trace.order, "rewrite"); return txt(rewrite), nil },
		Title: func(site, title legacy.Text) (legacy.Text, error) {
			if site.String() != "1000" || title.String() != "raw" {
				t.Fatal("title input changed", site, title)
			}
			trace.order = append(trace.order, "title")
			return txt("TITLE"), nil
		},
		ShowTime: func(d legacy.CLRDateTimeValue) (legacy.Text, error) {
			trace.order = append(trace.order, "time")
			return txt("TIME"), nil
		},
		Nickname: func(id int64, nick legacy.Text) (legacy.Text, error) {
			if id != 42 || nick.String() != "author" {
				t.Fatal("nickname input changed", id, nick)
			}
			trace.order = append(trace.order, "nickname")
			return txt("NICK"), nil
		},
		Common: WAPBookListRenderSteps{
			Top: func(name legacy.Text, w *WAPWMLContext) (*legacy.Text, error) {
				trace.order = append(trace.order, "top")
				v := txt("TOP")
				return &v, nil
			},
			Down: func(*WAPWMLContext) (*legacy.Text, error) {
				trace.order = append(trace.order, "down")
				v := txt("DOWN")
				return &v, nil
			},
			Convert: func(v legacy.Text, _ *WAPWMLContext) (legacy.Text, error) {
				trace.order = append(trace.order, "convert")
				return v, nil
			},
			VS: func(*WAPWMLContext) (legacy.Text, error) {
				trace.order = append(trace.order, "vs")
				return txt("VS"), nil
			},
			WebList: func(column legacy.Text) (legacy.Text, error) {
				if column.String() != "7" {
					t.Fatal("web template column changed", column)
				}
				trace.order = append(trace.order, "web")
				return txt(""), nil
			},
			Response: func() (*WAPBookListResponse, error) {
				return &WAPBookListResponse{Write: write, WriteBuilder: func(v *legacy.Text) error {
					if v == nil {
						return write(nil)
					}
					return write(*v)
				}, Clear: func() error { trace.order = append(trace.order, "clear"); trace.body = legacy.Text{}; return nil }, End: func() error {
					trace.order = append(trace.order, "end")
					return bookReRenderEnd
				}}, nil
			},
			LiteralWrite:  write,
			ObserveBuffer: func(v *legacy.Text) error { trace.local = v; return nil },
		},
	}
	return s, p, trace
}

var bookReRenderEnd = errors.New("test response ended")

func bookReHTMLRow(href, flags string) string {
	return "<div class=\"bbsline1\">" + flags + "<span class=\"biaoti\"><a href=\"" + href +
		"\">TITLE</a></span><span class=\"right\">TIME</span><br/>NICK<span class=\"huifu\"><a href=\"/bbs/book_re.aspx?actoin=class&amp;siteid=1000&amp;classid=7&amp;id=499&amp;getTotal=5&amp;lpage=1\">5</a></span><span class=\"yue\">99</span></div>"
}

// Expected bytes come from the permitted ASPX source, not a native oracle.
func TestWAPBookListReRenderSourceHTMLAndWML(t *testing.T) {
	for _, version := range []string{"1", "2", "3", "4", "0"} {
		for _, rewrite := range []string{"0", "1", "01", " 1"} {
			t.Run(version+"/"+rewrite, func(t *testing.T) {
				s, p, trace := bookReRenderFixture(t, version, rewrite)
				oldList, oldTop := s.List, s.ListTop
				href := "/bbs/view.aspx?id=499"
				if rewrite == "1" {
					href = "/bbs-499.html"
				}
				want := "TOPINTROAD-TOP<!--listS-->" + bookReHTMLRow(href, "") + "<!--listE-->PAGESAD-DOWNNAVVSFOOTERRDOWN\r\n"
				order := []string{"top", "web", "rewrite", "title", "time", "nickname", "vs", "convert", "down"}
				if version == "1" {
					want = "TOP<p align=\"left\">INTRO<br/>AD-TOP<br/>------------<br/>TOPLINK1.<a href=\"/bbs/book_view.aspx?siteid=1000&amp;classid=7&amp;id=499&amp;lpage=1\">TITLE</a><br/>[NICK/<a href=\"/bbs/book_re.aspx?actoin=class&amp;siteid=1000&amp;classid=7&amp;id=499&amp;getTotal=5&amp;lpage=1\">5</a>\u56de/99\u9605]<br/>------------<br/>PAGESAD-DOWN<br/>NAVVS<br/>FOOT</p>ERRDOWN\r\n"
					order = []string{"top", "title", "nickname", "vs", "convert", "down"}
				}
				if err := RenderWAPBookListRe(s, p); err != nil || trace.body.String() != want || !slices.Equal(trace.order, order) {
					t.Fatalf("source bytes/order differ: err=%v\nbody=%s\nwant=%s\norder=%v", err, trace.body.String(), want, trace.order)
				}
				if s.Index != 1 || s.List != oldList || s.ListTop != oldTop || strings.Contains(trace.body.String(), "&amp;sid=") {
					t.Fatal("state isolation, index or source SID contract changed")
				}
			})
		}
	}
}

func TestWAPBookListReRenderSourceFlagsAndAlternation(t *testing.T) {
	for _, version := range []string{"1", "3"} {
		t.Run(version, func(t *testing.T) {
			s, p, trace := bookReRenderFixture(t, version, "0")
			m := s.ReList[0]
			m.Topic, m.BookGood, m.IsLock, m.SendMoney, m.IsVote, m.IsDown, m.FreeMoney, m.MarkSixWin = 1, 1, 2, 1, 1, 2, 1, 1
			p.Hots = legacy.TextFromString("99")
			s.ReList = append(s.ReList, m)
			if err := RenderWAPBookListRe(s, p); err != nil {
				t.Fatal(err)
			}
			flags := "<span class=\"hot\">\u70ed\u95e8</span><span class=\"zhuanti\">\u4e13\u9898</span><span class=\"jinghua\">\u7cbe\u534e</span><span class=\"jieshu\">\u7ed3\u675f</span><span class=\"xuanshang\">\u60ac\u8d4f</span><span class=\"toupiao\">\u6295\u7968</span>pan class=\"chentie\">\u6c89\u5e16</span><span class=\"hot\">\u9001\u793c</span><span class=\"hot\">\u4e2d\u5f69</span>"
			if version == "1" {
				flags = "<b>[\u4e13]</b><b>[\u706b]</b><b>[\u7cbe]</b><b>[\u7ed3]</b><b>[\u8d4f]</b><b>[\u6295]</b><b>[\u6c89]</b><b>[\u793c]</b><b>[\u4e2d]</b>"
				if !strings.Contains(trace.body.String(), "TOPLINK1."+flags) || !strings.Contains(trace.body.String(), "<br/>2."+flags) {
					t.Fatal("WML flag order/index differs", trace.body.String())
				}
			} else if !strings.Contains(trace.body.String(), "<div class=\"bbsline1\">"+flags) || !strings.Contains(trace.body.String(), "<div class=\"bbsline2\">"+flags) {
				t.Fatal("HTML flag order/alternation differs", trace.body.String())
			}
			if s.Index != 2 || strings.Count(trace.body.String(), flags) != 2 {
				t.Fatal("list rows were skipped or duplicated")
			}
		})
	}
}

func TestWAPBookListReRenderSourceRewriteState(t *testing.T) {
	for _, page := range []int64{0, 1, 2} {
		for _, rewrite := range []string{"1", "0", "01"} {
			t.Run(wapBookRenderConcat(page, rewrite).String(), func(t *testing.T) {
				s, p, trace := bookReRenderFixture(t, "3", rewrite)
				s.CurrentPage, s.STypeLink = page, legacy.TextFromString("&amp;stype=7&amp;x=8")
				wantStyle, pageLink := "&amp;stype=7&amp;x=8", ""
				if page > 1 {
					pageLink = "&amp;lpage=2"
					if rewrite == "1" {
						pageLink = "?lpage=2"
					}
				} else if rewrite == "1" {
					wantStyle = "?stype=7?x=8"
				}
				href := "/bbs/view.aspx?id=499" + pageLink + wantStyle
				if rewrite == "1" {
					href = "/bbs-499.html" + pageLink + wantStyle
				}
				if err := RenderWAPBookListRe(s, p); err != nil || !strings.Contains(trace.body.String(), "href=\""+href+"\"") || s.STypeLink.String() != wantStyle {
					t.Fatal("source rewrite/state mutation differs", err, s.STypeLink, trace.body.String())
				}
				rewriteCalls := 0
				for _, stage := range trace.order {
					if stage == "rewrite" {
						rewriteCalls++
					}
				}
				wantCalls := 1
				if page > 1 {
					wantCalls++
				}
				if rewriteCalls != wantCalls {
					t.Fatal("rewrite property was eagerly cached", trace.order)
				}
			})
		}
	}
}

func TestWAPBookListReRenderSourceNullEmptyAndLazyDependencies(t *testing.T) {
	for _, version := range []string{"1", "3"} {
		for _, null := range []bool{false, true} {
			t.Run(version+map[bool]string{false: "empty", true: "null"}[null], func(t *testing.T) {
				s, p, trace := bookReRenderFixture(t, version, "0")
				s.ReList = []*WAPBBSReModel{}
				if null {
					s.ReList = nil
				}
				p.Hots, p.Title, p.ShowTime, p.Nickname, p.Rewrite = nil, nil, nil, nil, nil
				if err := RenderWAPBookListRe(s, p); err != nil || strings.Contains(trace.body.String(), "\u6682\u65e0\u8bb0\u5f55") != null || s.Index != 0 {
					t.Fatal("nil/empty distinction or lazy dependencies lost", err, trace.body.String())
				}
			})
		}
	}
}

func TestWAPBookListReRenderSourceTemplateTerminal(t *testing.T) {
	s, p, trace := bookReRenderFixture(t, "3", "0")
	p.Common.WebList = func(legacy.Text) (legacy.Text, error) {
		trace.order = append(trace.order, "web")
		return legacy.TextFromString("DB:[view]|[view]"), nil
	}
	if err := RenderWAPBookListRe(s, p); !errors.Is(err, bookReRenderEnd) {
		t.Fatal("source Response.End was swallowed", err)
	}
	list := "<!--listS-->" + bookReHTMLRow("/bbs/view.aspx?id=499", "") + "<!--listE-->PAGES"
	if trace.body.String() != "DB:"+list+"|"+list || !slices.Equal(trace.order, []string{"top", "web", "rewrite", "title", "time", "nickname", "clear", "convert", "end"}) {
		t.Fatal("dynamic template replacement/clear/terminal order differs", trace.body.String(), trace.order)
	}
	if s.HTML.String() != "INTROAD-TOP" {
		t.Fatal("source separate intro builder was lost", s.HTML)
	}
}

func TestWAPBookListReRenderSourceFailuresKeepEffects(t *testing.T) {
	failure := errors.New("controlled renderer failure")
	for _, stage := range []string{"title", "time", "nickname", "pub", "hots", "rewrite", "row"} {
		t.Run(stage, func(t *testing.T) {
			s, p, trace := bookReRenderFixture(t, "3", "1")
			s.STypeLink = legacy.TextFromString("&amp;stype=7")
			wantErr := failure
			switch stage {
			case "title":
				p.Title = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, failure }
			case "time":
				p.ShowTime = func(legacy.CLRDateTimeValue) (legacy.Text, error) { return nil, failure }
			case "nickname":
				p.Nickname = func(int64, legacy.Text) (legacy.Text, error) { return nil, failure }
			case "pub":
				s.ReList[0].BookPub, wantErr = legacy.TextFromString("no"), legacy.ErrCLRFormat
			case "hots":
				p.Hots, wantErr = legacy.TextFromString("no"), legacy.ErrCLRFormat
			case "rewrite":
				p.Rewrite = func() (legacy.Text, error) { return nil, failure }
			case "row":
				s.ReList[0], wantErr = nil, legacy.ErrCLRNullString
			}
			if err := RenderWAPBookListRe(s, p); !errors.Is(err, wantErr) {
				t.Fatal("failure changed", err, wantErr)
			}
			if s.Index != 1 || trace.body.String() != "TOP" || trace.local == nil || trace.local.String() != "<!--listS--><div class=\"bbsline1\">" || s.HTML.String() != "INTROAD-TOP" {
				t.Fatal("preceding state/output or append atomicity changed", s.Index, trace.body, trace.local, s.HTML)
			}
			if slices.Contains([]string{"title", "time", "nickname", "pub"}, stage) && s.STypeLink.String() != "?stype=7" {
				t.Fatal("failure rolled back source style mutation")
			}
			if stage == "pub" && (!slices.Contains(trace.order, "time") || slices.Contains(trace.order, "nickname")) {
				t.Fatal("pub parse must follow ShowTime and precede nickname", trace.order)
			}
		})
	}
}

func TestWAPBookListReRenderSourceMissingAndUTF16(t *testing.T) {
	for _, stage := range []string{"title", "time", "nickname", "rewrite"} {
		t.Run(stage, func(t *testing.T) {
			s, p, _ := bookReRenderFixture(t, "3", "0")
			switch stage {
			case "title":
				p.Title = nil
			case "time":
				p.ShowTime = nil
			case "nickname":
				p.Nickname = nil
			case "rewrite":
				p.Rewrite = nil
			}
			if err := RenderWAPBookListRe(s, p); !errors.Is(err, ErrWAPBookListPending) {
				t.Fatal("missing dependency silently defaulted", err)
			}
		})
	}
	s, p, trace := bookReRenderFixture(t, "3", "0")
	raw := legacy.Text{0xd800, '[', 'b', ']', 0xdc00}
	p.Title = func(legacy.Text, legacy.Text) (legacy.Text, error) { return raw, nil }
	if err := RenderWAPBookListRe(s, p); err != nil || !slices.ContainsFunc(trace.body, func(v uint16) bool { return v == 0xd800 }) || !slices.ContainsFunc(trace.body, func(v uint16) bool { return v == 0xdc00 }) {
		t.Fatal("unpaired UTF16 was normalized", err)
	}
	for _, state := range []*WAPBookListReState{nil, {}, {WAPBookListState: &WAPBookListState{}}} {
		if err := RenderWAPBookListRe(state, p); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("nil frame accepted", err)
		}
	}
	s.Action = legacy.TextFromString("hot")
	before := append(legacy.Text{}, trace.body...)
	if err := RenderWAPBookListRe(s, p); !errors.Is(err, ErrWAPBookListPending) || !reflect.DeepEqual(before, trace.body) {
		t.Fatal("re renderer adopted an old action", err)
	}
}

func TestWAPBookListReRenderSourceFallbackNavigation(t *testing.T) {
	for _, version := range []string{"1", "3"} {
		for _, rewrite := range []string{"0", "1"} {
			t.Run(version+rewrite, func(t *testing.T) {
				s, p, trace := bookReRenderFixture(t, version, rewrite)
				s.DownLink, s.ReList = legacy.TextFromString(""), nil
				if err := RenderWAPBookListRe(s, p); err != nil {
					t.Fatal(err)
				}
				want := "<a href=\"/wapindex.aspx?siteid=1000&amp;classid=6\">\u8fd4\u56de\u4e0a\u7ea7</a> <a href=\"/wapindex.aspx?siteid=1000&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a>"
				if version == "1" {
					want = strings.Replace(want, "</a> <a", "</a>-<a", 1)
				} else {
					if rewrite == "1" {
						want = "<a href=\"/wapindex-1000-6.html\">\u8fd4\u56de\u4e0a\u7ea7</a> <a href=\"/wapindex-1000-0.html\">\u8fd4\u56de\u9996\u9875</a>"
					}
					want = "<div class=\"btBox\"><div class=\"bt2\">" + want + "</div></div>"
				}
				if !strings.Contains(trace.body.String(), want+"VS") || strings.Contains(trace.body.String(), "&amp;sid=") {
					t.Fatal("fallback navigation differs", trace.body.String(), want)
				}
			})
		}
	}
}
