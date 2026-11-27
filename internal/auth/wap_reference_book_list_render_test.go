package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type referenceBookListRenderTrace struct {
	body  legacy.Text
	local *legacy.Text
	order []string
}

func referenceBookListRenderFixture(t *testing.T, rewrite string) (*WAPBookListState, WAPReferenceBookListRenderSteps, *referenceBookListRenderTrace) {
	t.Helper()
	txt := legacy.TextFromString
	s, err := NewWAPBookListState(func() (legacy.Text, error) { return txt("main"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.Action, s.Ver, s.Lang = txt("new"), txt("3"), txt("cn")
	s.HTTPStart, s.SiteID, s.ClassID, s.SID = txt("/"), txt("1000"), txt("7"), txt("must-not-leak")
	s.Class = NewWAPClassModel()
	s.Class.Name, s.Class.SiteImg, s.Class.Introduce = txt("Forum"), txt("NetImages/no.gif"), txt("INTRO")
	s.Class.DownTip, s.Class.ParentID, s.Class.ArticleNum = txt("FOOT"), 6, 1
	s.Ad.SecondShowTop, s.Ad.SecondShowDown = txt("AD-TOP"), txt("AD-DOWN")
	s.LinkTOP, s.LinkURL, s.DownLink, s.ERROR = txt("TOPLINK"), txt("PAGES"), txt("NAV"), txt("ERR")
	s.WML = &WAPWMLContext{}
	s.List = &WAPBBSList{Rows: []*WAPBBSModel{{ID: 499, BookClassID: 7, BookTitle: txt("raw"),
		BookAuthor: txt("author"), BookPub: txt("42"), BookRe: 5, BookClick: 99}}}
	s.ListTop = &WAPBBSList{Rows: []*WAPBBSModel{}}
	trace := &referenceBookListRenderTrace{body: legacy.Text{}}
	write := func(v legacy.Text) error {
		trace.order = append(trace.order, "write")
		trace.body = append(trace.body, v...)
		return nil
	}
	p := WAPReferenceBookListRenderSteps{
		Hots: txt("5000"), TitleColor: txt(""),
		Rewrite: func() (legacy.Text, error) { trace.order = append(trace.order, "rewrite"); return txt(rewrite), nil },
		Title: func(site, title legacy.Text) (legacy.Text, error) {
			if site.String() != "1000" || title.String() != "raw" {
				t.Fatal("title input changed", site, title)
			}
			trace.order = append(trace.order, "title")
			return txt("TITLE"), nil
		},
		ShowTime: func(legacy.CLRDateTimeValue) (legacy.Text, error) {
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
		MarkSixWin: func(*WAPBBSModel) (int64, error) { return 0, nil },
		ArrayPart: func(_ legacy.Text, sep uint16, index int) (legacy.Text, error) {
			if sep != '|' || index != 39 {
				t.Fatal("marksix array arguments changed", sep, index)
			}
			return txt(""), nil
		},
		Common: WAPBookListRenderSteps{
			Top: func(name legacy.Text, _ *WAPWMLContext) (*legacy.Text, error) {
				if name.String() != "Forum" {
					t.Fatal("class title changed", name)
				}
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
					t.Fatal("ShowWEB_list column changed", column)
				}
				trace.order = append(trace.order, "web")
				return txt(""), nil
			},
			Response: func() (*WAPBookListResponse, error) {
				trace.order = append(trace.order, "response")
				return &WAPBookListResponse{Write: write, WriteBuilder: func(v *legacy.Text) error {
					if v == nil {
						return write(nil)
					}
					return write(*v)
				}, Clear: func() error {
					trace.order = append(trace.order, "clear")
					trace.body = legacy.Text{}
					return nil
				}, End: func() error { trace.order = append(trace.order, "end"); return nil }}, nil
			},
			LiteralWrite: func(v legacy.Text) error {
				trace.order = append(trace.order, "literal")
				trace.body = append(trace.body, v...)
				return nil
			},
			ObserveBuffer: func(v *legacy.Text) error { trace.local = v; return nil },
		},
	}
	return s, p, trace
}

func referenceBookListExpectedRow(line, href, flags, title, gap string) string {
	return "<div class=\"" + line + "\">" + flags + "<span class=\"biaoti\"><a href=\"" + href +
		"\">" + title + "</a></span><span class=\"right\">TIME</span><br/>NICK" + gap +
		"<span class=\"huifu\"><a href=\"/bbs/book_re.aspx?actoin=class&amp;siteid=1000&amp;classid=7&amp;id=499&amp;getTotal=5&amp;lpage=1\">5</a></span><span class=\"yue\">99</span></div>"
}

// Byte expectations are transcribed from root Book_List.aspx, not a CLR run.
func TestWAPReferenceBookListSourceOrdinaryBytesAndResponseOrder(t *testing.T) {
	for _, rewrite := range []string{"0", "1", "01", " 1"} {
		t.Run(rewrite, func(t *testing.T) {
			s, p, trace := referenceBookListRenderFixture(t, rewrite)
			href := "/bbs/view.aspx?id=499"
			if rewrite == "1" {
				href = "/bbs-499.html"
			}
			want := "TOPINTROAD-TOP<!--listS-->" + referenceBookListExpectedRow("bbsline1", href, "", "TITLE", "") +
				"<!--listE-->PAGESAD-DOWNNAVVSFOOTERRDOWN\r\n"
			order := []string{"response", "top", "write", "web", "rewrite", "title", "time", "nickname", "vs",
				"response", "convert", "write", "response", "write", "response", "down", "write", "literal"}
			if err := RenderWAPReferenceBookList(s, p); err != nil || trace.body.String() != want || !slices.Equal(trace.order, order) {
				t.Fatalf("source output/order changed: %v\nbody=%s\nwant=%s\norder=%v", err, trace.body.String(), want, trace.order)
			}
			if s.Index != 1 || strings.Contains(trace.body.String(), "TOPLINK") || strings.Contains(trace.body.String(), "&amp;sid=") || strings.Contains(trace.body.String(), s.SID.String()) {
				t.Fatal("index, commented top navigation or SID contract changed")
			}
		})
	}
}

func TestWAPReferenceBookListTopOrdinaryFlagsAndIndependentAlternation(t *testing.T) {
	s, p, trace := referenceBookListRenderFixture(t, "0")
	m := s.List.Rows[0]
	m.BookTop, m.Topic, m.BookGood, m.IsLock, m.SendMoney, m.IsVote, m.IsDown, m.FreeMoney = 2, 1, 1, 2, 1, 1, 2, 1
	s.List.Rows, s.ListTop.Rows = []*WAPBBSModel{m, m}, []*WAPBBSModel{m, m}
	p.Hots, p.MarkSixWin = legacy.TextFromString("99"), func(*WAPBBSModel) (int64, error) { return 1, nil }
	if err := RenderWAPReferenceBookList(s, p); err != nil {
		t.Fatal(err)
	}
	flags := "<span class=\"hot\">\u70ed\u95e8</span><span class=\"zhuanti\">\u4e13\u9898</span><span class=\"jinghua\">\u7cbe\u534e</span><span class=\"jieshu\">\u7ed3\u675f</span><span class=\"xuanshang\">\u60ac\u8d4f</span><span class=\"toupiao\">\u6295\u7968</span>"
	topFlags := "<span class=\"quanding\">\u5168\u9876</span>" + flags + "<span class=\"chentie\">\u6c89\u5e16</span>"
	flags += "pan class=\"chentie\">\u6c89\u5e16</span>"
	tailFlags := "<span class=\"hot\">\u9001\u793c</span><span class=\"hot\">\u4e2d\u5f69</span>"
	want := "TOPINTROAD-TOP<!--listS-->"
	for _, spec := range []struct{ flags, gap string }{{topFlags + tailFlags, " "}, {flags + tailFlags, ""}} {
		for _, line := range []string{"bbsline1", "bbsline2"} {
			want += referenceBookListExpectedRow(line, "/bbs/view.aspx?id=499", spec.flags, "TITLE", spec.gap)
		}
	}
	want += "<!--listE-->PAGESAD-DOWNNAVVSFOOTERRDOWN\r\n"
	if trace.body.String() != want || s.Index != 2 {
		t.Fatal("top/ordinary markup or independent index changed", trace.body.String())
	}
}

func TestWAPReferenceBookListTopColorSetterAndRepeatedConversion(t *testing.T) {
	s, p, trace := referenceBookListRenderFixture(t, "0")
	m := s.List.Rows[0]
	s.ListTop.Rows, s.List.Rows = []*WAPBBSModel{m}, []*WAPBBSModel{}
	p.TitleColor = legacy.TextFromString(" raw ")
	var inputs []string
	p.Title = func(_, v legacy.Text) (legacy.Text, error) {
		inputs = append(inputs, v.String())
		return wapBookRenderConcat("C(", v, ")"), nil
	}
	if err := RenderWAPReferenceBookList(s, p); err != nil {
		t.Fatal(err)
	}
	colored := "<font color=\"# raw \">C(raw)</font>"
	if m.BookTitle.String() != colored || !slices.Equal(inputs, []string{"raw", colored}) ||
		!strings.Contains(trace.body.String(), ">C("+colored+")</a>") || s.Index != 0 {
		t.Fatal("raw color, real setter or repeated Title conversion changed", m.BookTitle, inputs)
	}
}

func TestWAPReferenceBookListSetterCapturesRowBeforeTitleSideEffect(t *testing.T) {
	s, p, trace := referenceBookListRenderFixture(t, "0")
	original := s.List.Rows[0]
	replacement := *original
	s.ListTop.Rows, s.List.Rows = []*WAPBBSModel{original}, []*WAPBBSModel{}
	p.TitleColor = legacy.TextFromString("red")
	p.Title = func(_, v legacy.Text) (legacy.Text, error) {
		s.ListTop.Rows[0] = &replacement
		return legacy.TextFromString("TITLE"), nil
	}
	var receiver *WAPBBSModel
	p.SetText = func(m *WAPBBSModel, name string, v legacy.Text) error {
		receiver = m
		if name != "book_title" {
			t.Fatal(name)
		}
		m.BookTitle = v
		return nil
	}
	if err := RenderWAPReferenceBookList(s, p); err != nil || receiver != original ||
		original.BookTitle.String() != "<font color=\"#red\">TITLE</font>" || replacement.BookTitle.String() != "raw" ||
		!strings.Contains(trace.body.String(), ">TITLE</a>") {
		t.Fatal("setter receiver was reloaded after RHS", err, receiver)
	}
}

func TestWAPReferenceBookListRewriteLPageAndRealSTypeLinkMutation(t *testing.T) {
	for _, rewrite := range []string{"0", "1"} {
		for _, page := range []int64{0, 1, 2} {
			t.Run(rewrite+"/"+strconv.FormatInt(page, 10), func(t *testing.T) {
				s, p, trace := referenceBookListRenderFixture(t, rewrite)
				s.CurrentPage, s.STypeLink = page, legacy.TextFromString("&amp;stype=x&amp;more=y")
				s.ListTop.Rows = []*WAPBBSModel{s.List.Rows[0]}
				if err := RenderWAPReferenceBookList(s, p); err != nil {
					t.Fatal(err)
				}
				lpage, href := "", "/bbs/view.aspx?id=499"
				if page > 1 {
					lpage = "&amp;lpage=2"
				}
				link := "&amp;stype=x&amp;more=y"
				ordinaryLink := link
				if rewrite == "1" {
					href = "/bbs-499.html"
					if page > 1 {
						lpage = "?lpage=2"
					} else {
						ordinaryLink = "?stype=x?more=y"
					}
				}
				if !strings.Contains(trace.body.String(), "href=\""+href+lpage+link+"\">") ||
					!strings.Contains(trace.body.String(), "href=\""+href+lpage+ordinaryLink+"\">") || s.STypeLink.String() != ordinaryLink {
					t.Fatal("top/ordinary rewrite lpage or mutation changed", trace.body.String(), s.STypeLink)
				}
			})
		}
	}
}

func TestWAPReferenceBookListFixedButtonsAndRepeatedMarksixGetter(t *testing.T) {
	for _, marksix := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "marksix"}[marksix], func(t *testing.T) {
			s, p, trace := referenceBookListRenderFixture(t, "0")
			s.Action = legacy.TextFromString("class")
			calls := 0
			p.ArrayPart = func(_ legacy.Text, sep uint16, index int) (legacy.Text, error) {
				calls++
				if sep != '|' || index != 39 {
					t.Fatal("array arguments changed")
				}
				if marksix {
					if calls == 1 {
						return legacy.TextFromString("first"), nil
					}
					return legacy.TextFromString("second"), nil
				}
				return legacy.TextFromString(""), nil
			}
			if err := RenderWAPReferenceBookList(s, p); err != nil {
				t.Fatal(err)
			}
			add, rank, wantCalls := "bbs/book_view_add.aspx?", "bbs/book_list_rank.aspx?", 1
			if marksix {
				add, rank, wantCalls = "bbs/marksix/doit.aspx?mymarksix=second&amp;", "bbs/marksix/rank.aspx?", 2
			}
			wantTop := "<div class=\"btBox\"><div class=\"bt5\"><a href=\"/" + add +
				"page=1&amp;classid=7&amp;siteid=1000\">\u53d1\u5e16</a> <a href=\"/bbs/showadmin.aspx?classid=7&amp;siteid=1000&amp;page=1\">\u7248\u52a1</a> <a href=\"/bbs/book_list.aspx?action=good&amp;classid=7&amp;siteid=1000\">\u7cbe\u534e</a> <a href=\"/bbs/showTopic.aspx?classid=7&amp;siteid=1000\">\u4e13\u9898</a> <a href=\"/" + rank + "classid=7&amp;siteid=1000\">\u6392\u884c</a></div></div>"
			wantBottom := "<div class=\"btBox\"><div class=\"bt5\"><a href=\"/bbs/book_search.aspx?siteid=1000&amp;classid=7\">\u641c\u7d22</a> <a href=\"/bbs/book_list.aspx?action=search&amp;siteid=1000&amp;classid=7&amp;type=days&amp;key=1\">\u4eca\u65e5</a> <a href=\"/bbs/Log_List.aspx?action=class&amp;siteid=1000&amp;classid=7\">\u65e5\u5fd7</a> <a href=\"/bbs/onlist.aspx?siteid=1000&amp;classid=7\">\u5728\u7ebf</a> <a href=\"/bbs/lockuser_list.aspx?action=class&amp;backurlid=3&amp;siteid=1000&amp;classid=7\">\u76d1\u72f1</a></div></div>"
			if calls != wantCalls || !strings.HasPrefix(trace.local.String(), wantTop+"<!--listS-->") ||
				!strings.HasSuffix(trace.local.String(), "<!--listE-->PAGES"+wantBottom) || strings.Contains(trace.body.String(), "&amp;sid=") || strings.Contains(trace.body.String(), s.SID.String()) {
				t.Fatal("fixed buttons source markup changed", calls, trace.local.String())
			}
		})
	}
}

func TestWAPReferenceBookListSmallimgDefaultAndCallbackReadActualReceiver(t *testing.T) {
	for _, custom := range []bool{false, true} {
		s, p, trace := referenceBookListRenderFixture(t, "0")
		s.Action = legacy.TextFromString("class")
		first := s.Class
		first.SmallImg = legacy.TextFromString("first")
		second := *first
		second.SmallImg = legacy.TextFromString("second")
		var inputs []string
		var receivers []*WAPClassModel
		if custom {
			p.Common.ClassText = func(m *WAPClassModel, name string) (legacy.Text, error) {
				if name == "smallimg" {
					receivers = append(receivers, m)
					return wapBookRenderConcat("callback-", m.SmallImg), nil
				}
				return wapIndexClassText(m, name)
			}
		}
		p.ArrayPart = func(value legacy.Text, sep uint16, index int) (legacy.Text, error) {
			if value == nil || sep != '|' || index != 39 {
				t.Fatal("default getter omitted real smallimg", value, sep, index)
			}
			inputs = append(inputs, value.String())
			s.Class = &second
			return value, nil
		}
		wantInputs, slot := []string{"first", "second"}, "second"
		if custom {
			wantInputs, slot = []string{"callback-first", "callback-second"}, "callback-second"
		}
		if err := RenderWAPReferenceBookList(s, p); err != nil || !slices.Equal(inputs, wantInputs) ||
			!strings.Contains(trace.body.String(), "mymarksix="+slot+"&amp;page=1") ||
			(custom && !slices.Equal(receivers, []*WAPClassModel{first, &second})) {
			t.Fatal("smallimg default/custom getter or repeated actual receiver changed", custom, err, inputs, receivers)
		}
	}
}

func TestWAPReferenceBookListNilAndEmptyCollectionsDiffer(t *testing.T) {
	for _, nilList := range []bool{false, true} {
		s, p, trace := referenceBookListRenderFixture(t, "0")
		s.List.Rows = nil
		if nilList {
			s.List = nil
		}
		p.Title, p.ShowTime, p.Nickname, p.MarkSixWin, p.Rewrite = nil, nil, nil, nil, nil
		if err := RenderWAPReferenceBookList(s, p); err != nil ||
			strings.Contains(trace.body.String(), "\u6682\u65e0\u8bb0\u5f55") != nilList || s.Index != 0 {
			t.Fatal("nil/empty distinction or lazy row dependencies changed", nilList, err, trace.body.String())
		}
	}
}

func TestWAPReferenceBookListWEBReplacesOnlyLocalAndEnds(t *testing.T) {
	for _, endError := range []error{nil, errors.New("ended")} {
		s, p, trace := referenceBookListRenderFixture(t, "0")
		p.Common.WebList = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("WEB[view]/[view]END"), nil }
		response := p.Common.Response
		p.Common.Response = func() (*WAPBookListResponse, error) {
			r, err := response()
			r.End = func() error { trace.order = append(trace.order, "end"); return endError }
			return r, err
		}
		var converted legacy.Text
		p.Common.Convert = func(v legacy.Text, _ *WAPWMLContext) (legacy.Text, error) {
			trace.order = append(trace.order, "convert")
			converted = v
			return wapBookRenderConcat("C(", v, ")"), nil
		}
		if err := RenderWAPReferenceBookList(s, p); !errors.Is(err, endError) {
			t.Fatal("End error changed", err, endError)
		}
		want := "WEB" + trace.local.String() + "/" + trace.local.String() + "END"
		endAt := slices.Index(trace.order, "end")
		if endAt < 6 || !slices.Equal(trace.order[endAt-6:endAt+1], []string{"response", "clear", "response", "convert", "write", "response", "end"}) {
			t.Fatal("WEB response order changed", trace.order)
		}
		if endError != nil {
			if converted.String() != want || trace.body.String() != "C("+want+")" || s.HTML.String() != "INTROAD-TOP" ||
				slices.Contains(trace.order, "vs") || slices.Contains(trace.order, "down") || slices.Contains(trace.order, "literal") {
				t.Fatal("terminal WEB included outer content or continued footer", s.HTML, trace.order)
			}
		} else {
			outer := "INTROAD-TOPAD-DOWNNAVVSFOOT"
			if converted.String() != outer || trace.body.String() != "C("+want+")C("+outer+")ERRDOWN\r\n" || s.HTML.String() != outer {
				t.Fatal("returning End failed to retain source fallthrough", s.HTML, trace.body, trace.order)
			}
		}
	}
}

func TestWAPReferenceBookListNullWEBFailsAfterClearBeforeConvert(t *testing.T) {
	s, p, trace := referenceBookListRenderFixture(t, "0")
	p.Common.WebList = func(legacy.Text) (legacy.Text, error) { return nil, nil }
	if err := RenderWAPReferenceBookList(s, p); !errors.Is(err, legacy.ErrCLRNullString) || len(trace.body) != 0 ||
		!slices.Equal(trace.order[len(trace.order)-3:], []string{"response", "clear", "response"}) ||
		slices.Contains(trace.order, "convert") || slices.Contains(trace.order, "end") || s.HTML.String() != "INTROAD-TOP" {
		t.Fatal("NULL WEB cleared/evaluated out of order", err, trace.order, trace.body)
	}
}

func TestWAPReferenceBookListRowFailuresKeepOnlyPriorAppendsAndIndex(t *testing.T) {
	failure := errors.New("row boundary")
	for _, boundary := range []string{"title", "date", "time", "pub", "nickname", "hots", "marksix", "null-stype"} {
		t.Run(boundary, func(t *testing.T) {
			s, p, trace := referenceBookListRenderFixture(t, "0")
			wantErr := failure
			switch boundary {
			case "title":
				p.Title = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, failure }
			case "date":
				p.Date = func(*WAPBBSModel) (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{}, failure }
			case "time":
				p.ShowTime = func(legacy.CLRDateTimeValue) (legacy.Text, error) { return nil, failure }
			case "pub":
				s.List.Rows[0].BookPub = nil
				wantErr = legacy.ErrCLRInt64ArgumentNull
			case "nickname":
				p.Nickname = func(int64, legacy.Text) (legacy.Text, error) { return nil, failure }
			case "hots":
				p.Hots = nil
				wantErr = legacy.ErrCLRInt64ArgumentNull
			case "marksix":
				p.MarkSixWin = nil
				wantErr = ErrWAPBookListPending
			case "null-stype":
				p.Rewrite = func() (legacy.Text, error) { return legacy.TextFromString("1"), nil }
				s.STypeLink = nil
				wantErr = legacy.ErrCLRNullString
			}
			if err := RenderWAPReferenceBookList(s, p); !errors.Is(err, wantErr) || trace.body.String() != "TOP" ||
				trace.local.String() != "<!--listS--><div class=\"bbsline1\">" || s.Index != 1 ||
				s.HTML.String() != "INTROAD-TOP" || slices.Contains(trace.order, "convert") {
				t.Fatal("failed whole-row Append leaked substring or lost prior state", boundary, err, trace.local, trace.body)
			}
		})
	}
}

func TestWAPReferenceBookListNormalFooterModesAndSingleConversion(t *testing.T) {
	for _, mode := range []string{"search", "good", "good-zero", "plain"} {
		for _, rewrite := range []string{"0", "1"} {
			t.Run(mode+"/"+rewrite, func(t *testing.T) {
				s, p, trace := referenceBookListRenderFixture(t, rewrite)
				s.List.Rows, s.DownLink = nil, legacy.TextFromString("")
				wantExtra := ""
				switch mode {
				case "search":
					s.Action = legacy.TextFromString("search")
					wantExtra = "<div class=\"bt1\"><a href=\"/bbs/book_search.aspx?siteid=1000&amp;classid=7\">\u8fd4\u56de\u641c\u7d22</a> </div>"
				case "good", "good-zero":
					s.Action = legacy.TextFromString("good")
					if mode == "good-zero" {
						s.ClassID = legacy.TextFromString("0")
						p.Common.WebList = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(""), nil }
					} else {
						wantExtra = "<div class=\"bt1\"><a href=\"/bbs/book_list.aspx?action=good&amp;siteid=1000&amp;classid=0\">\u5168\u90e8\u7cbe\u534e</a> </div>"
					}
				}
				parent, home := "/wapindex.aspx?siteid=1000&amp;classid=6", "/wapindex.aspx?siteid=1000&amp;classid=0"
				if rewrite == "1" {
					parent, home = "/wapindex-1000-6.html", "/wapindex-1000-0.html"
				}
				want := "TOPINTROAD-TOP<!--listS--><!--listE-->PAGESAD-DOWN" + wantExtra +
					"<div class=\"btBox\"><div class=\"bt2\"><a href=\"" + parent + "\">\u8fd4\u56de\u4e0a\u7ea7</a> <a href=\"" + home + "\">\u8fd4\u56de\u9996\u9875</a></div></div>VSFOOTERRDOWN\r\n"
				var converted []string
				p.Common.Convert = func(v legacy.Text, _ *WAPWMLContext) (legacy.Text, error) {
					converted = append(converted, v.String())
					return v, nil
				}
				if err := RenderWAPReferenceBookList(s, p); err != nil || trace.body.String() != want || len(converted) != 1 ||
					converted[0] != strings.TrimSuffix(strings.TrimPrefix(want, "TOP"), "ERRDOWN\r\n") {
					t.Fatal("footer markup or single whole HTML ToWML changed", err, trace.body.String(), converted)
				}
			})
		}
	}
}

func TestWAPReferenceBookListPreludeAndAppendCaptureReceivers(t *testing.T) {
	s, p, trace := referenceBookListRenderFixture(t, "0")
	original := s.Class
	replacement := NewWAPClassModel()
	s.SType, s.STypeName = legacy.TextFromString("x"), legacy.TextFromString("Kind")
	p.Common.ClassText = func(m *WAPClassModel, name string) (legacy.Text, error) {
		if name == "classname" && m == original {
			s.Class = replacement
		}
		return wapIndexClassText(m, name)
	}
	p.Common.Top = func(name legacy.Text, _ *WAPWMLContext) (*legacy.Text, error) {
		if name != nil {
			t.Fatal("showTop reloaded wrong class", name)
		}
		v := legacy.TextFromString("TOP")
		return &v, nil
	}
	originalHTML := s.HTML
	var newHTML legacy.Text
	p.Common.VS = func(*WAPWMLContext) (legacy.Text, error) {
		s.HTML = &newHTML
		return legacy.TextFromString("VS"), nil
	}
	if err := RenderWAPReferenceBookList(s, p); err != nil || original.Name.String() != "Kind(Forum)" ||
		!strings.HasSuffix(originalHTML.String(), "VS") || replacement.Name != nil || strings.Contains(trace.body.String(), "VS") {
		t.Fatal("assignment/Append receiver moved behind RHS", err, original.Name, originalHTML, trace.body)
	}
}

func TestWAPReferenceBookListRejectsWMLBeforeMutationAndDependencies(t *testing.T) {
	s, p, trace := referenceBookListRenderFixture(t, "0")
	s.Ver, s.SType, s.STypeName = legacy.TextFromString("1"), legacy.TextFromString("x"), legacy.TextFromString("Kind")
	before := *s.Class
	if err := RenderWAPReferenceBookList(s, WAPReferenceBookListRenderSteps{}); !errors.Is(err, ErrWAPBookListPending) ||
		!reflect.DeepEqual(*s.Class, before) || len(trace.body) != 0 || len(trace.order) != 0 || s.Index != 0 {
		t.Fatal("WML ran prelude before caller fallback", err)
	}
	for _, state := range []*WAPBookListState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := RenderWAPReferenceBookList(state, p); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("missing base frame did not fail explicitly", err)
		}
	}
}

func TestWAPReferenceBookListSourceAlternativeFlagsAndSubtypeGate(t *testing.T) {
	for _, subtype := range []string{"", "x"} {
		s, p, trace := referenceBookListRenderFixture(t, "0")
		m := s.List.Rows[0]
		m.BookTop, m.Topic, m.IsLock, m.IsDown = 1, 1, 1, 1
		s.ListTop.Rows, s.List.Rows = []*WAPBBSModel{m}, []*WAPBBSModel{}
		s.SType, s.STypeName = legacy.TextFromString(subtype), legacy.TextFromString("Kind")
		p.Common.Top = func(legacy.Text, *WAPWMLContext) (*legacy.Text, error) {
			v := legacy.TextFromString("TOP")
			return &v, nil
		}
		flags := "<span class=\"zhiding\">\u7f6e\u9876</span>"
		if subtype == "" {
			flags += "<span class=\"zhuanti\">\u4e13\u9898</span>"
		}
		flags += "<span class=\"suoding\">\u9501\u5b9a</span><span class=\"fujian\">\u9644\u4ef6</span>"
		if err := RenderWAPReferenceBookList(s, p); err != nil ||
			!strings.Contains(trace.body.String(), referenceBookListExpectedRow("bbsline1", "/bbs/view.aspx?id=499", flags, "TITLE", " ")) {
			t.Fatal("alternative flags or subtype gate changed", err, trace.body.String())
		}
	}
}

func TestWAPReferenceBookListPubManagerLinkRemainsOuterAndRaw(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		s, p, trace := referenceBookListRenderFixture(t, "0")
		s.Type, s.Key, s.UserID, s.User = legacy.TextFromString("pub"), legacy.TextFromString("raw&key"), legacy.TextFromString("42"), &struct{}{}
		var sequence []string
		p.Common.Model.UserText = func(user any, name string) (legacy.Text, error) {
			if user != s.User || name != "managerlvl" {
				t.Fatal("manager getter changed")
			}
			sequence = append(sequence, "get")
			return legacy.TextFromString("04"), nil
		}
		p.Common.HTMLManager = func(id, level, extra legacy.Text) (bool, error) {
			if id.String() != "42" || level.String() != "04" || extra == nil || len(extra) != 0 {
				t.Fatal("manager args changed", id, level, extra)
			}
			sequence = append(sequence, "manager")
			return allowed, nil
		}
		if err := RenderWAPReferenceBookList(s, p); err != nil || !slices.Equal(sequence, []string{"get", "manager"}) {
			t.Fatal("pub permission sequence changed", err, sequence)
		}
		link := "<div class=\"tip\"><a class=\"urlbtn\" href=\"/bbs/Book_List_delmy.aspx?action=go&amp;siteid=1000&amp;classid=7&amp;page=1&amp;touserid=raw&key\">\u6e05\u7a7a(raw&key)\u7684\u6240\u6709\u5e16\u5b50</a></div>"
		if strings.Contains(trace.body.String(), link) != allowed || strings.Contains(trace.local.String(), "Book_List_delmy") {
			t.Fatal("permission link escaped, included in WEB local or wrongly selected", trace.body.String())
		}
	}
}

func TestWAPReferenceBookListResponseReceiverPrecedesTopAndConvert(t *testing.T) {
	for _, boundary := range []string{"top", "convert"} {
		s, p, trace := referenceBookListRenderFixture(t, "0")
		originalResponse := p.Common.Response
		calls := 0
		p.Common.Response = func() (*WAPBookListResponse, error) {
			calls++
			if (boundary == "top" && calls == 1) || (boundary == "convert" && calls == 2) {
				trace.order = append(trace.order, "nil-response")
				return nil, nil
			}
			return originalResponse()
		}
		if err := RenderWAPReferenceBookList(s, p); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null response not preserved", err)
		}
		at := slices.Index(trace.order, "nil-response")
		if at < 0 || at+1 >= len(trace.order) || trace.order[at+1] != boundary || trace.order[len(trace.order)-1] != boundary ||
			slices.Contains(trace.order, "down") {
			t.Fatal("Response getter did not precede RHS or failure continued", boundary, trace.order)
		}
	}
}

func TestWAPReferenceBookListTopColorFailureKeepsPrefixAndSetterEffect(t *testing.T) {
	for _, boundary := range []string{"null-color", "setter", "second-title"} {
		s, p, trace := referenceBookListRenderFixture(t, "0")
		m := s.List.Rows[0]
		m.BookTop = 1
		s.ListTop.Rows, s.List.Rows = []*WAPBBSModel{m}, []*WAPBBSModel{}
		p.TitleColor = legacy.TextFromString("red")
		failure := errors.New("color boundary")
		wantErr := failure
		switch boundary {
		case "null-color":
			p.TitleColor = nil
			wantErr = legacy.ErrCLRNullString
		case "setter":
			p.SetText = func(m *WAPBBSModel, _ string, value legacy.Text) error { m.BookTitle = value; return failure }
		case "second-title":
			calls := 0
			p.Title = func(legacy.Text, legacy.Text) (legacy.Text, error) {
				calls++
				if calls == 2 {
					return nil, failure
				}
				return legacy.TextFromString("TITLE"), nil
			}
		}
		if err := RenderWAPReferenceBookList(s, p); !errors.Is(err, wantErr) || trace.body.String() != "TOP" ||
			trace.local.String() != "<!--listS--><div class=\"bbsline1\"><span class=\"zhiding\">\u7f6e\u9876</span>" || s.Index != 0 {
			t.Fatal("color failure leaked whole-row Append or lost flags", boundary, err, trace.local)
		}
		wantTitle := "<font color=\"#red\">TITLE</font>"
		if boundary == "null-color" {
			wantTitle = "raw"
		}
		if m.BookTitle.String() != wantTitle {
			t.Fatal("setter's prior side effect was rolled back", boundary, m.BookTitle)
		}
	}
}

func TestWAPReferenceBookListFooterLatchAndFailureDoesNotContinue(t *testing.T) {
	s, p, trace := referenceBookListRenderFixture(t, "0")
	s.Action = legacy.TextFromString("search")
	p.Common.Observe = func(event *WAPBookListEvent) error {
		if event.Stage == "append" && s.HTML != nil && strings.HasSuffix(s.HTML.String(), "<div class=\"bt1\">") {
			s.Action = legacy.TextFromString("good")
		}
		return nil
	}
	if err := RenderWAPReferenceBookList(s, p); err != nil || !strings.Contains(trace.body.String(), "\u8fd4\u56de\u641c\u7d22</a> ") ||
		strings.Contains(trace.body.String(), "\u5168\u90e8\u7cbe\u534e") {
		t.Fatal("footer re-selected source if branch after append", err, trace.body)
	}
	for _, boundary := range []string{"convert", "write"} {
		s, p, trace := referenceBookListRenderFixture(t, "0")
		failure := errors.New("footer failure")
		if boundary == "convert" {
			p.Common.Convert = func(legacy.Text, *WAPWMLContext) (legacy.Text, error) { return nil, failure }
		} else {
			response := p.Common.Response
			calls := 0
			p.Common.Response = func() (*WAPBookListResponse, error) {
				r, err := response()
				calls++
				if calls == 2 {
					r.Write = func(v legacy.Text) error { trace.body = append(trace.body, v...); return failure }
				}
				return r, err
			}
		}
		if err := RenderWAPReferenceBookList(s, p); !errors.Is(err, failure) || slices.Contains(trace.order, "down") ||
			slices.Contains(trace.order, "literal") || strings.Contains(trace.body.String(), "ERR") || !strings.HasSuffix(s.HTML.String(), "VSFOOT") {
			t.Fatal("footer failure continued or lost prepared buffer", boundary, err, trace.body)
		}
	}
}
