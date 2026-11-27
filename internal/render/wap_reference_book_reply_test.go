package render

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func referenceBookReplyFixture(t *testing.T) (*auth.WAPBookReplyState, WAPReferenceBookReplyRenderSteps, *legacy.Text) {
	t.Helper()
	s, old, out := bookReplyRenderFixture(t)
	x := legacy.TextFromString
	s.Ver, s.INFO = x("2"), x("unknown")
	s.UserID, s.SID, s.R = x("1000"), x("SID"), x("GO")
	s.HTTPStart = x("")
	s.Class, s.Book = auth.NewWAPClassModel(), auth.NewWAPBBSModel()
	s.Book.BookPub = x("1000")
	s.CheckIPTime, s.CheckBBSReCount = x("45"), x("9")
	text := func(value string) func(*auth.WAPBookReplyState) (legacy.Text, error) {
		return func(*auth.WAPBookReplyState) (legacy.Text, error) { return x(value), nil }
	}
	zero := func(*auth.WAPBookReplyState) (int64, error) { return 0, nil }
	counter := int64(1)
	p := WAPReferenceBookReplyRenderSteps{
		WAPBookReplyRenderSteps: old,
		ShowAjax:                text("0"), REB: text("0"), MainUserID: text("1000"), ReplyID: text("49"), ToUserID: text("1058"),
		ReplyActionToken: text("abcdef00000000000000000123456789"), MaxContentLength: text("500"), MoneyCost: text("7"), GetMyID: text("VIP"),
		NeedSecret:      func(*auth.WAPBookReplyState) (bool, error) { return false, nil },
		GetMoneyPercent: zero, GetExprPercent: zero, UserMoney: func(*auth.WAPBookReplyState) (int64, error) { return 3, nil },
		Counter:     func(*auth.WAPBookReplyState) (int64, error) { return counter, nil },
		SetCounter:  func(_ *auth.WAPBookReplyState, value int64) error { counter = value; return nil },
		CurrentPage: func(s *auth.WAPBookReplyState) (int64, error) { return int64(s.CurrentPage), nil },
		PageSize:    func(s *auth.WAPBookReplyState) (int64, error) { return int64(s.PageSize), nil },
		ReplyText: func(_ *auth.WAPBBSReplyModel, name string) (legacy.Text, error) {
			switch name {
			case "headimg":
				return x("HEAD"), nil
			case "sex", "isonline":
				return x("1"), nil
			}
			return nil, errors.New("unexpected profile field")
		},
		HeadImage: func(start, head legacy.Text) (legacy.Text, error) { return bookReplyRenderConcat(start, head), nil },
		ColorNickname: func(id, nick legacy.Text) (legacy.Text, error) {
			return bookReplyRenderConcat(x("NICK("), id, x(":"), nick, x(")")), nil
		},
		GetURLQuery: func() (legacy.Text, error) { return x("RAW QUERY"), nil },
		URLEncode:   func(v legacy.Text) (legacy.Text, error) { return bookReplyRenderConcat(x("ENC("), v, x(")")), nil },
	}
	p.FormatDate = func(legacy.CLRDateTimeValue) (legacy.Text, error) { return x("DATE"), nil }
	p.GetVS = func(*auth.WAPWMLContext) (legacy.Text, error) {
		t.Fatal("reference source has no GetVS")
		return nil, nil
	}
	return s, p, out
}

func referenceReplyRendered(t *testing.T, s *auth.WAPBookReplyState, p WAPReferenceBookReplyRenderSteps, out *legacy.Text) string {
	t.Helper()
	ended, err := RenderWAPReferenceBookReply(s, p)
	if err != nil || ended {
		t.Fatal("reference render", ended, err)
	}
	return out.String()
}

func TestWAPReferenceBookReplyAllSourceInfoMessages(t *testing.T) {
	cases := []struct{ info, want string }{
		{"NULL", "<div class=\"tip\"><!--listX--><b>\u56de\u590d\u5185\u5bb9\u6700\u5c112\u5b57\uff01</b><!--listY--><br/></div>"},
		{"TITLEMAX", "<div class=\"tip\"><!--listX--><b>\u5185\u5bb9\u6700\u5927500\u5b57\u3002</b><!--listY--></div>"},
		{"ERR_FORMAT", "<div class=\"tip\"><!--listX--><b>\u53d6\u5230\u975e\u6cd5\u503c:\u201c$$(\u201d\u8bf7\u66f4\u6362\u624b\u673a\u6d4f\u89c8\u5668\u6216\u91cd\u65b0\u7f16\u8f91\uff01</b><!--listY--><br/></div>"},
		{"REPEAT", "<div class=\"tip\"><!--listX--><b>\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01</b><!--listY--><br/></div>"},
		{"ERROR_Secret", "<div class=\"tip\"><!--listX--><b>\u6697\u53f7\u9519\u8bef\uff0c\u5982\u679c\u5fd8\u8bb0\u8054\u7cfb\u7ad9\u957f\u7d22\u53d6\uff01</b><!--listY--><br/></div>"},
		{"WAITING", "<div class=\"tip\"><!--listX--><b>\u8bf7\u518d\u8fc745\u79d2\u540e\u64cd\u4f5c\uff01</b><!--listY--><br/></div>"},
		{"MAX", "<div class=\"tip\"><!--listX--><b>\u4eca\u5929\u4f60\u5df2\u8d85\u8fc7\u56de\u5e16\u9650\u5236\uff1a9 \u4e2a\u56de\u5e16\u4e86\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01</b><!--listY--><br/></div>"},
		{"LOCK", "<div class=\"tip\"><!--listX--><b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u5e16\u89c4\u5219\uff01</b><!--listY--><br/></div>"},
		{"NOMONEY", "<div class=\"tip\"><!--listX--><b>\u4f60\u5f53\u524d\u7684\u53ea\u6709:3\u4e2a\uff0c\u53d1\u5e16\u9700\u8981\u6263\u6389\uff1a7\u4e2a</b><!--listY--></div>"},
		{"unknown", ""},
	}
	for _, tc := range cases {
		t.Run(tc.info, func(t *testing.T) {
			s, p, out := referenceBookReplyFixture(t)
			s.INFO, s.ERROR = legacy.TextFromString(tc.info), legacy.TextFromString("<raw-error/>")
			got := referenceReplyRendered(t, s, p, out)
			want := "TOP<!--web--><!--listX--><raw-error/><!--listY-->" + tc.want + "<script type=\"text/javascript\">\nfunction fnTrue"
			if !strings.HasPrefix(got, want) || strings.Contains(got, `<div id="bbsrelist">`) || !strings.HasSuffix(got, "DOWN\r\n") {
				t.Fatal(tc.info, got)
			}
		})
	}
}

func TestWAPReferenceBookReplyInfoAjaxAndLockedMatrix(t *testing.T) {
	for _, info := range []string{"", "REPEAT"} {
		for _, ajax := range []string{"0", "1", "2"} {
			for _, locked := range []bool{false, true} {
				t.Run(info+"/"+ajax+"/"+strconv.FormatBool(locked), func(t *testing.T) {
					s, p, out := referenceBookReplyFixture(t)
					s.INFO = legacy.TextFromString(info)
					p.ShowAjax = func(*auth.WAPBookReplyState) (legacy.Text, error) { return legacy.TextFromString(ajax), nil }
					if locked {
						s.Book.IsLock = 1
						p.NeedSecret, p.ReplyActionToken, p.ReplyID, p.ToUserID, p.REB = nil, nil, nil, nil, nil
					}
					got := referenceReplyRendered(t, s, p, out)
					content := info == "" || ajax == "1"
					if strings.Contains(got, `<div id="bbsrelist">`) != content || strings.Contains(got, `<form name="f"`) != (content && !locked) {
						t.Fatal("conditional content/form", got)
					}
					if content && !locked {
						button := `<input type="submit" name="g"`
						if ajax != "0" {
							button = `<input type="button" name="g"`
						}
						if !strings.Contains(got, button) {
							t.Fatal("button branch", got)
						}
					}
				})
			}
		}
	}
}

func TestWAPReferenceBookReplyFormMarkerBoundariesAndRawValues(t *testing.T) {
	s, p, out := referenceBookReplyFixture(t)
	x := legacy.TextFromString
	s.INFO, s.Reply, s.ReplyShowInfo, s.LinkURL = x(""), x("2"), x("<prepared&raw>"), x("<pagination/>")
	p.NeedSecret = func(*auth.WAPBookReplyState) (bool, error) { return true, nil }
	got := referenceReplyRendered(t, s, p, out)
	for _, want := range []string{
		`bbs/book_re.aspx" method="post">`, `<prepared&raw></textarea>`, `name="secret" value="" size="10"`,
		`name="action" value="add"/><input type="hidden" name="actiontoken" value="abcdef00000000000000000123456789"/>`,
		`name="replyid" value="49"/>`, `name="touserid" value="1058"/>`, `name="sid" value="SID"/>`, `name="sendmsg2"`,
		"<!--listS--><div class=\"tip\">\u6682\u65e0\u56de\u590d\u8bb0\u5f55\uff01</div><!--listE--></div><pagination/>",
		"if( '0'=='0' && '1000'=='0')", `myajax('POST',getFormUrl(f),'bbsre')`,
	} {
		if !strings.Contains(got, want) {
			t.Fatal("missing source form", want, got)
		}
	}
	start, end := strings.Index(got, "<!--listS-->"), strings.Index(got, "<!--listE-->")
	if strings.Contains(got[start:end], "actiontoken") || strings.Contains(got[start:end], "pagination") {
		t.Fatal("form/pager entered list markers")
	}
	if strings.Contains(got, "klSyncReplyActionToken") {
		t.Fatal("default source JS was changed")
	}
	if strings.Contains(got, "&amp;sid=SID") {
		t.Fatal("invented sid navigation parameter", got)
	}
	if !strings.Contains(got, "num.indexOf('<!--list' + 'X-->')") || !strings.Contains(got, "num.substring(st + 12,et)") {
		t.Fatal("source callback markers changed")
	}
}

func TestWAPReferenceBookReplyCompleteListProfilesAndIndex(t *testing.T) {
	for _, ot := range []string{"0", "1"} {
		t.Run(ot, func(t *testing.T) {
			s, p, out := referenceBookReplyFixture(t)
			x := legacy.TextFromString
			s.INFO, s.OT, s.LinkURL = x(""), x(ot), x("<PAGER/>")
			s.Book.IsLock, s.Book.SendMoney = 1, 4
			s.CurrentPage, s.PageSize, s.Total = 3, 10, 40
			list := &auth.WAPBBSReplyList{}
			for i := 0; i < 6; i++ {
				list.Rows = append(list.Rows, &auth.WAPBBSReplyModel{ID: int64(49 - i), UserID: 1000, Nickname: x("<nick>"), Content: x("<prepared" + strconv.Itoa(i) + "/>"), IsDown: 2})
			}
			list.Rows[0].MyGetMoney = 3
			s.ReplyList = list
			queries, managers := 0, 0
			p.GetURLQuery = func() (legacy.Text, error) { queries++; return x("RAW QUERY"), nil }
			p.CheckManager = func(level, admin legacy.Text) (bool, error) {
				managers++
				if level.String() != "|00|01|03|04|" {
					t.Fatal(level)
				}
				return managers%2 == 0, nil
			}
			p.ReplyText = func(row *auth.WAPBBSReplyModel, name string) (legacy.Text, error) {
				if name == "headimg" {
					return x("HEAD"), nil
				}
				i := 49 - row.ID
				if name == "sex" {
					return x(strconv.FormatInt((i/2)%2, 10)), nil
				}
				return x(strconv.FormatInt(i%2, 10)), nil
			}
			got := referenceReplyRendered(t, s, p, out)
			counter, err := p.Counter(s)
			if err != nil || queries != 12 || managers != 6 || counter != 26 || s.K != 1 || s.Index != map[string]int64{"0": 15, "1": 26}[ot] {
				t.Fatal("complete list/index/order", queries, managers, counter, s.K, s.Index, err)
			}
			if strings.Count(got, `<div class="line4">`) != 3 || strings.Count(got, `<div class="line5">`) != 3 {
				t.Fatal("first-five truncation/row colors", got)
			}
			for i := 0; i < 6; i++ {
				if !strings.Contains(got, "<prepared"+strconv.Itoa(i)+"/>") {
					t.Fatal("prepared body missing", i)
				}
			}
			for _, want := range []string{`backurl=ENC(RAW QUERY)`, `NICK(1000:<nick>)`, `mr.png`, `mr-off.png`, `miss.png`, `miss-off.png`, `&amp;lpage=2&amp;page=3&amp;reid=`, `&amp;replyid=44&amp;id=41&amp;touserid=1000&amp;ot=0`, `&amp;mainuserid=1000&go=GO`, "<!--listE--></div><PAGER/>"} {
				if !strings.Contains(got, want) {
					t.Fatal("profile/link/list mismatch", want, got)
				}
			}
			if strings.Contains(got, "RAW-SECRET") {
				t.Fatal("raw book content used")
			}
		})
	}
	// The second package declares all page counters as long. The retained
	// original Int32 fields must neither narrow the reference values nor mutate.
	for _, tc := range []struct {
		name                                               string
		counter, page, size, total, wantIndex, wantCounter int64
		ot                                                 string
	}{
		{"past-Int32", math.MaxInt32, 2, 1, 0, math.MaxInt32 + 1, math.MaxInt32 + 1, "1"},
		{"Int64-wrap", math.MaxInt64, 2, 1, 0, math.MinInt64, math.MinInt64, "1"},
		{"long-page-product", 1, math.MaxInt32 + 1, 2, 0, 4294967295, 4294967295, "1"},
		{"long-product-wrap", 1, 2, math.MaxInt64, 0, math.MinInt64, math.MinInt64, "1"},
		{"descending-wrap", -1, 1, 10, math.MaxInt64, math.MinInt64 + 1, -1, "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, p, out := referenceBookReplyFixture(t)
			s.INFO, s.OT, s.Book.IsLock = legacy.TextFromString(""), legacy.TextFromString(tc.ot), 1
			s.Total = tc.total
			counter := tc.counter
			p.Counter = func(*auth.WAPBookReplyState) (int64, error) { return counter, nil }
			p.SetCounter = func(_ *auth.WAPBookReplyState, value int64) error { counter = value; return nil }
			p.CurrentPage = func(*auth.WAPBookReplyState) (int64, error) { return tc.page, nil }
			p.PageSize = func(*auth.WAPBookReplyState) (int64, error) { return tc.size, nil }
			s.ReplyList = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{UserID: 1}}}
			referenceReplyRendered(t, s, p, out)
			if s.Index != tc.wantIndex || counter != tc.wantCounter || s.K != 1 || s.CurrentPage != 1 || s.PageSize != 10 {
				t.Fatal("reference long arithmetic/old-frame isolation", s.Index, counter, s.K, s.CurrentPage, s.PageSize)
			}
		})
	}
}

func TestWAPReferenceBookReplyNilEmptyListAndReachedDependencies(t *testing.T) {
	for _, empty := range []bool{false, true} {
		s, p, out := referenceBookReplyFixture(t)
		s.INFO, s.Book.IsLock = legacy.TextFromString(""), 1
		if empty {
			s.ReplyList = &auth.WAPBBSReplyList{}
		}
		p.ShowAjax, p.NeedSecret, p.ReplyActionToken, p.HeadImage, p.ColorNickname, p.GetURLQuery, p.URLEncode, p.ReplyText, p.CheckManager = nil, nil, nil, nil, nil, nil, nil, nil, nil
		got := referenceReplyRendered(t, s, p, out)
		if strings.Contains(got, "\u6682\u65e0\u56de\u590d\u8bb0\u5f55") == empty {
			t.Fatal("nil versus empty list", got)
		}
	}
	for _, helper := range []string{"show", "main", "secret", "token", "replyid", "touserid", "reb", "head", "profile", "query", "encode", "nickname", "manager", "money-percent", "expr-percent", "max-content", "cost", "user-money", "counter", "set-counter", "current-page", "page-size"} {
		t.Run(helper, func(t *testing.T) {
			s, p, _ := referenceBookReplyFixture(t)
			s.INFO = legacy.TextFromString("")
			s.ReplyList = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{UserID: 5}}}
			switch helper {
			case "show":
				p.ShowAjax = nil
			case "main":
				p.MainUserID = nil
			case "secret":
				p.NeedSecret = nil
			case "token":
				p.ReplyActionToken = nil
			case "replyid":
				p.ReplyID = nil
			case "touserid":
				p.ToUserID = nil
			case "reb":
				p.REB = nil
			case "head":
				p.HeadImage = nil
			case "profile":
				p.ReplyText = nil
			case "query":
				p.GetURLQuery = nil
			case "encode":
				p.URLEncode = nil
			case "nickname":
				p.ColorNickname = nil
			case "manager":
				p.CheckManager = nil
			case "money-percent":
				s.INFO = legacy.TextFromString("OK")
				p.GetMoneyPercent = nil
			case "expr-percent":
				s.INFO = legacy.TextFromString("OK")
				p.GetExprPercent = nil
			case "max-content":
				s.INFO = legacy.TextFromString("TITLEMAX")
				p.MaxContentLength = nil
			case "cost":
				s.INFO = legacy.TextFromString("NOMONEY")
				p.MoneyCost = nil
			case "user-money":
				s.INFO = legacy.TextFromString("NOMONEY")
				p.UserMoney = nil
			case "counter":
				p.Counter = nil
			case "set-counter":
				p.SetCounter = nil
			case "current-page":
				p.CurrentPage = nil
			case "page-size":
				p.PageSize = nil
			}
			ended, err := RenderWAPReferenceBookReply(s, p)
			if !errors.Is(err, auth.ErrWAPBookReplyPending) || ended || s.ERROR.String() != "" {
				t.Fatal("reached dependency fabricated/caught", helper, ended, err, s.ERROR)
			}
		})
	}
}

func TestWAPReferenceBookReplySuccessPreludeRewardsAndErrorOrder(t *testing.T) {
	for _, money := range []int64{0, 2} {
		for _, expr := range []int64{0, 3} {
			s, p, out := referenceBookReplyFixture(t)
			x := legacy.TextFromString
			s.INFO, s.ERROR, s.Class.SmallImg, s.AllMoney, s.GetExpr = x("OK"), x("FIRST"), x("x|1"), 9, x("4")
			identities := 0
			p.GetMoneyPercent = func(*auth.WAPBookReplyState) (int64, error) { return money, nil }
			p.GetExprPercent = func(*auth.WAPBookReplyState) (int64, error) { return expr, nil }
			p.GetMyID = func(*auth.WAPBookReplyState) (legacy.Text, error) { identities++; return x("VIP"), nil }
			p.SiteNumber = func(any, string) (int64, error) { return 1, nil }
			got := referenceReplyRendered(t, s, p, out)
			if s.WML.Timer.String() != "3" || s.WML.URL.String() != "bbs/book_view.aspx?siteid=1000&amp;classid=7&amp;id=41&amp;lpage=2" {
				t.Fatal("timer target", s.WML.Timer, s.WML.URL)
			}
			if !strings.HasPrefix(got, "TOP<!--web--><!--listX-->FIRST<!--listY--><div class=\"tip\"><!--listX--><b>\u56de\u590d\u6210\u529f\uff01</b> <b>\u5ba1\u6838\u540e\u663e\u793a\uff01</b> \u83b7\u5f97COIN:9,\u7ecf\u9a8c:4") {
				t.Fatal("success/error source order", got)
			}
			wantIDs := 0
			if money != 0 || expr != 0 {
				wantIDs = 1
			}
			if identities != wantIDs || !strings.Contains(got, "window.location.href='bbs/book_view.aspx?siteid=1000&classid=7&id=41&lpage=2';},4000)") {
				t.Fatal("identity/redirect", identities, got)
			}
		}
	}
}

func TestWAPReferenceBookReplyWEBEndAndRejectedState(t *testing.T) {
	s, p, out := referenceBookReplyFixture(t)
	*s.HTML = legacy.TextFromString("BEFORE")
	p.WEB = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("A[view]B[view]"), nil }
	converted := legacy.Text{}
	p.Convert = func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) {
		converted = slices.Clone(value)
		return value, nil
	}
	p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { t.Fatal("Down after WEB End"); return nil, nil }
	ended, err := RenderWAPReferenceBookReply(s, p)
	if !ended || err != nil || strings.Contains(out.String(), "BEFORE") || strings.Contains(out.String(), "TOP") || strings.HasSuffix(out.String(), "\r\n") {
		t.Fatal("WEB terminal slicing", ended, err, out.String())
	}
	body := s.HTML.String()[len("BEFORE"):]
	if converted.String() != "A"+body+"B"+body {
		t.Fatal("WEB repeated substitution", converted.String())
	}
	for _, mode := range []string{"WML", "missing-marker", "nil-WEB", "end-error"} {
		t.Run(mode, func(t *testing.T) {
			s, p, out := referenceBookReplyFixture(t)
			p.WEB = func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("[view]"), nil }
			clears, ends := 0, 0
			p.Clear = func() error { clears++; *out = legacy.Text{}; return nil }
			boom := errors.New("end failed")
			p.End = func() error { ends++; return boom }
			switch mode {
			case "WML":
				s.Ver = legacy.TextFromString("1")
			case "missing-marker":
				p.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return -1, nil }
			case "nil-WEB":
				p.WEB = func(legacy.Text) (legacy.Text, error) { return nil, nil }
			}
			ended, err := RenderWAPReferenceBookReply(s, p)
			switch mode {
			case "WML":
				if ended || !errors.Is(err, auth.ErrWAPBookReplyPending) || len(*out) != 0 || len(*s.HTML) != 0 {
					t.Fatal("WML modified", ended, err)
				}
			case "missing-marker":
				if ended || err == nil || clears != 0 || ends != 0 {
					t.Fatal("bad substring continued", ended, err, clears, ends)
				}
			case "nil-WEB":
				if ended || err == nil || clears != 1 || ends != 0 || len(*out) != 0 {
					t.Fatal("null Replace ordering", ended, err, clears, ends)
				}
			case "end-error":
				if !ended || !errors.Is(err, boom) || clears != 1 || ends != 1 {
					t.Fatal("false End", ended, err, clears, ends)
				}
			}
		})
	}
}

func TestWAPReferenceBookReplyReceiverCaptureFailureAndTokenOptIn(t *testing.T) {
	// The source DESC subtraction reads total before the reached kk getter.
	s, p, out := referenceBookReplyFixture(t)
	s.INFO, s.Book.IsLock, s.Total = legacy.TextFromString(""), 1, 40
	s.ReplyList = &auth.WAPBBSReplyList{Rows: []*auth.WAPBBSReplyModel{{UserID: 5}}}
	counter, reads := int64(1), 0
	p.Counter = func(*auth.WAPBookReplyState) (int64, error) {
		reads++
		if reads == 2 {
			s.Total = 400
		}
		return counter, nil
	}
	p.SetCounter = func(_ *auth.WAPBookReplyState, value int64) error { counter = value; return nil }
	referenceReplyRendered(t, s, p, out)
	if s.Index != 40 || s.Total != 400 {
		t.Fatal("DESC total read after Counter callback", s.Index, s.Total)
	}
	s, p, out = referenceBookReplyFixture(t)
	s.INFO, s.Book.IsLock = legacy.TextFromString(""), 1
	old := s.HTML
	other := legacy.Text{}
	p.MainUserID = func(*auth.WAPBookReplyState) (legacy.Text, error) {
		s.HTML = &other
		return legacy.TextFromString("LIVE"), nil
	}
	referenceReplyRendered(t, s, p, out)
	if !strings.Contains(old.String(), "&amp;mainuserid=LIVE") || strings.Contains(other.String(), "&amp;mainuserid=LIVE") {
		t.Fatal("Append receiver evaluated after callback")
	}
	s, p, _ = referenceBookReplyFixture(t)
	boom := errors.New("WEB failed")
	p.WEB = func(legacy.Text) (legacy.Text, error) { return nil, boom }
	if ended, err := RenderWAPReferenceBookReply(s, p); ended || !errors.Is(err, boom) || len(*s.HTML) != 0 {
		t.Fatal("failed WEB fabricated body", ended, err)
	}
	s, p, out = referenceBookReplyFixture(t)
	p.SynchronizeReplyToken = true
	got := referenceReplyRendered(t, s, p, out)
	if strings.Count(got, "klSyncReplyActionToken(num);") != 1 || !strings.Contains(got, "}else if(messageid=='bbsre'){\nklSyncReplyActionToken(num); document.getElementById('submit')") || !strings.Contains(got, referenceReplyTokenSyncScript) {
		t.Fatal("explicit token synchronization not isolated", got)
	}
}
