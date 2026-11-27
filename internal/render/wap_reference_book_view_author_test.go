package render

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Expectations follow root bbs/Book_View.aspx lines 461-506, not a saved page.
// Reference SHA256: 221E67151C9D6BDA6F7FBF9DEDB8D973DB7F8DC13E7E2F3274ABF025DD052A5F.
type referenceAuthorCall struct {
	name string
	args []any
}

type referenceAuthorHarness struct {
	calls          []referenceAuthorCall
	failName       string
	failOccurrence int
	failure        error
	before         func(string, []any)
}

func (h *referenceAuthorHarness) result(name, value string, args ...any) (legacy.Text, error) {
	copyArgs := make([]any, len(args))
	for i, arg := range args {
		if text, ok := arg.(legacy.Text); ok {
			copyArgs[i] = text.String()
		} else {
			copyArgs[i] = arg
		}
	}
	h.calls = append(h.calls, referenceAuthorCall{name, copyArgs})
	if h.before != nil {
		h.before(name, copyArgs)
	}
	occurrence := 0
	for _, call := range h.calls {
		if call.name == name {
			occurrence++
		}
	}
	if name == h.failName && occurrence == h.failOccurrence {
		return nil, h.failure
	}
	return legacy.TextFromString(value), nil
}

func (h *referenceAuthorHarness) count(name string) int {
	n := 0
	for _, call := range h.calls {
		if call.name == name {
			n++
		}
	}
	return n
}

func referenceAuthorFixture() (*auth.WAPBookViewState, WAPReferenceBookViewAuthorSteps, *referenceAuthorHarness) {
	text := legacy.TextFromString
	body := text("<seed>")
	s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState(), HTML: &body}
	s.HTTPStart, s.SiteID, s.ClassID = text("/root/"), text("S"), text("C")
	s.Lang, s.Ver, s.Type = text("L"), text("V"), text("T")
	s.WML = &auth.WAPWMLContext{}
	s.Book = &auth.WAPBBSModel{BookPub: text("P")}
	s.ToUser = &auth.WAPUserModel{
		UserID: 41, HeadImg: text("avatar"), IDName: text("role"), Nickname: text("nick"),
		Sex: 1, IsOnline: text("1"), LoginTimes: 67, Remark: text("REMARK"),
		Expr: 23, Money: 45, MoneyName: text("medals"), City: text("region"),
	}
	s.Site = &auth.WAPUserModel{LvlTimeImg: text("time-img"), LvlNumer: text("levels"), Version: text("site-version")}
	h := &referenceAuthorHarness{}
	p := WAPReferenceBookViewAuthorSteps{
		HeadImage: func(start, head legacy.Text) (legacy.Text, error) {
			return h.result("HeadImage", "HEAD", start, head)
		},
		ColorNickname: func(id, nick, lang, ver legacy.Text) (legacy.Text, error) {
			return h.result("ColorNickname", "NICK", id, nick, lang, ver)
		},
		SiteDefault: func(version legacy.Text, index int) (legacy.Text, error) {
			return h.result("SiteDefault", "MAX", version, index)
		},
		Medal: func(id, money, max legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			return h.result("Medal", "MEDAL", id, money, max, w)
		},
		Left: func(value legacy.Text, count int) (legacy.Text, error) {
			return h.result("Left", "CITY", value, count)
		},
		IndexOf: func(value, needle legacy.Text) (int, error) {
			_, err := h.result("IndexOf", "", value, needle)
			return strings.Index(value.String(), needle.String()), err
		},
		Common: WAPBookViewUpperRenderSteps{
			OLTime: func(start, images legacy.Text, times int64) (legacy.Text, error) {
				return h.result("OLTime", "TIME", start, images, times)
			},
			Query: func() (legacy.Text, error) { return h.result("Query", "QUERY") },
			URLEncode: func(value legacy.Text) (legacy.Text, error) {
				return h.result("URLEncode", "ENC", value)
			},
			Handle: func(levels legacy.Text, expr, money int64, kind legacy.Text) (legacy.Text, error) {
				return h.result("Handle", "HANDLE", levels, expr, money, kind)
			},
			Level: func(levels legacy.Text, expr, money int64, kind legacy.Text) (legacy.Text, error) {
				return h.result("Level", "LEVEL", levels, expr, money, kind)
			},
			MyID: func(id, lang legacy.Text) (legacy.Text, error) {
				return h.result("MyID", "GROUP", id, lang)
			},
		},
	}
	return s, p, h
}

const referenceAuthorBeforeHead = `<seed><div class="bbslouzhu">`
const referenceAuthorBeforeName = referenceAuthorBeforeHead + `<div class="Head"> <img src="HEAD"> </div><div class="r-item">`
const referenceAuthorBeforeOLTime = referenceAuthorBeforeName + `<div class="name"><a href="/root/bbs/userinfo.aspx?siteid=S&amp;touserid=P">NICK</a><span class="Sex"><img src="/Template/default/useinfo/mr.png" alt="." /></span></div>`
const referenceAuthorBeforeInfo = referenceAuthorBeforeOLTime + `<p>TIME REMARK</p></div></div><div class="bbsdata" id="bbsviewinfo">`
const referenceAuthorBeforeGroup = referenceAuthorBeforeInfo + `ID41 <a href="/root/bbs/tolvlinfo.aspx?siteid=S&amp;backurl=ENC">HANDLE&nbsp;LEVEL</a> `
const referenceAuthorBeforeMedal = referenceAuthorBeforeGroup + `<a href="/root/bbs/toGroupInfo.aspx?siteid=S&amp;backurl=ENC">GROUP</a>&nbsp;`
const referenceAuthorBeforeCity = referenceAuthorBeforeMedal + `MEDAL`

func referenceAuthorExpected() string {
	return referenceAuthorBeforeCity + `&nbsp;<span class="right"><a href="/root/search/book_search.aspx?siteid=S&amp;classid=C&amp;backurl=ENC">CITY</a></span><div class="info">` +
		`<a href="/root/rizhi/myrizhi.aspx?siteid=S&amp;classid=0&amp;touserid=P">` + "\u535a\u5ba2" + `</a> <a  href="/root/album/myalbum.aspx?siteid=S&amp;classid=0&amp;touserid=P">` + "\u76f8\u518c" +
		`</a> <a  href="/root/bbs/book_list.aspx?action=search&amp;siteid=S&amp;classid=0&amp;type=pub&amp;key=P">` + "\u5e16\u5b50" +
		`</a> <a  href="/root/bbs/book_re_my.aspx?action=class&amp;siteid=S&amp;classid=0&amp;touserid=P">` + "\u8ddf\u5e16" + `</a></div></div>`
}

func TestWAPReferenceBookViewAuthorLiteralAndCallOrder(t *testing.T) {
	s, p, h := referenceAuthorFixture()
	if err := AppendWAPReferenceBookViewAuthor(s, p); err != nil {
		t.Fatal(err)
	}
	if got := s.HTML.String(); got != referenceAuthorExpected() {
		t.Fatalf("literal body mismatch\ngot:  %s\nwant: %s", got, referenceAuthorExpected())
	}
	want := []referenceAuthorCall{
		{"HeadImage", []any{"/root/", "avatar"}},
		{"ColorNickname", []any{"role", "nick", "L", "V"}},
		{"OLTime", []any{"/root/", "time-img", int64(67)}},
		{"Query", []any{}}, {"URLEncode", []any{"QUERY"}},
		{"Handle", []any{"levels", int64(23), int64(45), "T"}},
		{"Level", []any{"levels", int64(23), int64(45), "T"}},
		{"MyID", []any{"role", "L"}}, {"IndexOf", []any{"GROUP", "/"}},
		{"Query", []any{}}, {"URLEncode", []any{"QUERY"}}, {"MyID", []any{"role", "L"}},
		{"SiteDefault", []any{"site-version", 47}}, {"Medal", []any{"41", "medals", "MAX", s.WML}},
		{"Query", []any{}}, {"URLEncode", []any{"QUERY"}}, {"Left", []any{"region", 6}},
	}
	if !reflect.DeepEqual(h.calls, want) {
		t.Fatalf("helper trace mismatch\ngot:  %#v\nwant: %#v", h.calls, want)
	}
}

func TestWAPReferenceBookViewAuthorSexOnlineBranches(t *testing.T) {
	for _, c := range []struct {
		name, online, image string
		sex                 int64
	}{
		{"male-online", "1", "mr.png", 1}, {"male-offline", "0", "mr-off.png", 1},
		{"female-online", "1", "miss.png", 0}, {"female-offline", "0", "miss-off.png", 0},
		{"male-unknown-online", "other", "miss-off.png", 1}, {"unknown-sex-online", "1", "miss-off.png", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, p, _ := referenceAuthorFixture()
			u := s.ToUser.(*auth.WAPUserModel)
			u.Sex, u.IsOnline = c.sex, legacy.TextFromString(c.online)
			if err := AppendWAPReferenceBookViewAuthor(s, p); err != nil {
				t.Fatal(err)
			}
			want := strings.Replace(referenceAuthorExpected(), "/useinfo/mr.png", "/useinfo/"+c.image, 1)
			if s.HTML.String() != want {
				t.Fatalf("wrong sex/online branch: %s", s.HTML.String())
			}
		})
	}
}

func TestWAPReferenceBookViewAuthorMyIDBranchAndRepeatedCall(t *testing.T) {
	for _, slash := range []bool{false, true} {
		t.Run(map[bool]string{false: "no-slash", true: "slash"}[slash], func(t *testing.T) {
			s, p, h := referenceAuthorFixture()
			p.Common.MyID = func(id, lang legacy.Text) (legacy.Text, error) {
				value := "FIRST"
				if slash {
					value = "A/B"
				} else if h.count("MyID") > 0 {
					value = "SECOND"
				}
				return h.result("MyID", value, id, lang)
			}
			if err := AppendWAPReferenceBookViewAuthor(s, p); err != nil {
				t.Fatal(err)
			}
			myIDs, queries := 2, 3
			group := `<a href="/root/bbs/toGroupInfo.aspx?siteid=S&amp;backurl=ENC">GROUP</a>&nbsp;`
			want := strings.Replace(referenceAuthorExpected(), ">GROUP</a>", ">SECOND</a>", 1)
			if slash {
				myIDs, queries = 1, 2
				want = strings.Replace(referenceAuthorExpected(), group, "", 1)
			}
			if h.count("MyID") != myIDs || h.count("Query") != queries || h.count("URLEncode") != queries || h.count("IndexOf") != 1 {
				t.Fatalf("wrong reached-only calls: %#v", h.calls)
			}
			if s.HTML.String() != want {
				t.Fatalf("wrong group output: %s", s.HTML.String())
			}
		})
	}
}

func TestWAPReferenceBookViewAuthorHelperFailurePrefixes(t *testing.T) {
	failure := errors.New("author-helper-failed")
	for _, c := range []struct {
		name   string
		at     int
		prefix string
	}{
		{"HeadImage", 1, referenceAuthorBeforeHead}, {"ColorNickname", 1, referenceAuthorBeforeName},
		{"OLTime", 1, referenceAuthorBeforeOLTime}, {"Query", 1, referenceAuthorBeforeInfo},
		{"URLEncode", 1, referenceAuthorBeforeInfo}, {"Handle", 1, referenceAuthorBeforeInfo},
		{"Level", 1, referenceAuthorBeforeInfo}, {"MyID", 1, referenceAuthorBeforeGroup},
		{"IndexOf", 1, referenceAuthorBeforeGroup}, {"Query", 2, referenceAuthorBeforeGroup},
		{"URLEncode", 2, referenceAuthorBeforeGroup}, {"MyID", 2, referenceAuthorBeforeGroup},
		{"SiteDefault", 1, referenceAuthorBeforeMedal}, {"Medal", 1, referenceAuthorBeforeMedal},
		{"Query", 3, referenceAuthorBeforeCity}, {"URLEncode", 3, referenceAuthorBeforeCity},
		{"Left", 1, referenceAuthorBeforeCity},
	} {
		t.Run(c.name+strings.Repeat("-again", c.at-1), func(t *testing.T) {
			s, p, h := referenceAuthorFixture()
			h.failName, h.failOccurrence, h.failure = c.name, c.at, failure
			err := AppendWAPReferenceBookViewAuthor(s, p)
			if !errors.Is(err, failure) {
				t.Fatalf("callback error lost: %v", err)
			}
			if s.HTML.String() != c.prefix {
				t.Fatalf("failed Append changed prefix\ngot:  %s\nwant: %s", s.HTML.String(), c.prefix)
			}
			last := h.calls[len(h.calls)-1]
			if last.name != c.name || h.count(c.name) != c.at {
				t.Fatalf("continued after helper failure: %#v", h.calls)
			}
		})
	}
}

func TestWAPReferenceBookViewAuthorMissingHelperPending(t *testing.T) {
	for _, c := range []struct {
		name   string
		clear  func(*WAPReferenceBookViewAuthorSteps)
		prefix string
	}{
		{"HeadImage", func(p *WAPReferenceBookViewAuthorSteps) { p.HeadImage = nil }, referenceAuthorBeforeHead},
		{"ColorNickname", func(p *WAPReferenceBookViewAuthorSteps) { p.ColorNickname = nil }, referenceAuthorBeforeName},
		{"Query", func(p *WAPReferenceBookViewAuthorSteps) { p.Common.Query = nil }, referenceAuthorBeforeInfo},
		{"Handle", func(p *WAPReferenceBookViewAuthorSteps) { p.Common.Handle = nil }, referenceAuthorBeforeInfo},
		{"Level", func(p *WAPReferenceBookViewAuthorSteps) { p.Common.Level = nil }, referenceAuthorBeforeInfo},
		{"MyID", func(p *WAPReferenceBookViewAuthorSteps) { p.Common.MyID = nil }, referenceAuthorBeforeGroup},
		{"IndexOf", func(p *WAPReferenceBookViewAuthorSteps) { p.IndexOf = nil }, referenceAuthorBeforeGroup},
		{"SiteDefault", func(p *WAPReferenceBookViewAuthorSteps) { p.SiteDefault = nil }, referenceAuthorBeforeMedal},
		{"Medal", func(p *WAPReferenceBookViewAuthorSteps) { p.Medal = nil }, referenceAuthorBeforeMedal},
		{"Left", func(p *WAPReferenceBookViewAuthorSteps) { p.Left = nil }, referenceAuthorBeforeCity},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, p, _ := referenceAuthorFixture()
			c.clear(&p)
			if err := AppendWAPReferenceBookViewAuthor(s, p); !errors.Is(err, auth.ErrWAPBookViewPending) {
				t.Fatalf("missing helper must remain pending: %v", err)
			}
			if s.HTML.String() != c.prefix {
				t.Fatalf("missing helper changed prefix: %s", s.HTML.String())
			}
		})
	}
}

func TestWAPReferenceBookViewAuthorAppendReceiverCapturedBeforeCallback(t *testing.T) {
	s, p, h := referenceAuthorFixture()
	old := s.HTML
	newBody := legacy.TextFromString("<new-owner>")
	h.before = func(name string, _ []any) {
		if name == "HeadImage" {
			s.HTML = &newBody
		}
	}
	if err := AppendWAPReferenceBookViewAuthor(s, p); err != nil {
		t.Fatal(err)
	}
	head := referenceAuthorBeforeHead + `<div class="Head"> <img src="HEAD"> </div>`
	if old.String() != head || s.HTML != &newBody {
		t.Fatalf("head Append did not retain old receiver: old=%s", old.String())
	}
	if got, want := newBody.String(), "<new-owner>"+strings.TrimPrefix(referenceAuthorExpected(), head); got != want {
		t.Fatalf("later Appends did not use new receiver\ngot: %s\nwant: %s", got, want)
	}
}

func TestWAPReferenceBookViewAuthorNilReceiverPreservesEvaluationOrder(t *testing.T) {
	t.Run("initial-nil", func(t *testing.T) {
		s, p, h := referenceAuthorFixture()
		s.HTML = nil
		err := AppendWAPReferenceBookViewAuthor(s, p)
		if err == nil || err.Error() != "System.NullReferenceException" || len(h.calls) != 0 {
			t.Fatalf("first literal Append must fail before helpers: err=%v calls=%#v", err, h.calls)
		}
	})
	t.Run("head-clears-next-receiver", func(t *testing.T) {
		s, p, h := referenceAuthorFixture()
		old := s.HTML
		h.before = func(name string, _ []any) {
			if name == "HeadImage" {
				s.HTML = nil
			}
		}
		err := AppendWAPReferenceBookViewAuthor(s, p)
		want := referenceAuthorBeforeHead + `<div class="Head"> <img src="HEAD"> </div>`
		if err == nil || err.Error() != "System.NullReferenceException" || old.String() != want || len(h.calls) != 1 {
			t.Fatalf("old receiver should append before next null receiver: err=%v body=%s calls=%#v", err, old.String(), h.calls)
		}
	})
}

func TestWAPReferenceBookViewAuthorLiveFieldsAfterCallbacks(t *testing.T) {
	s, p, h := referenceAuthorFixture()
	text := legacy.TextFromString
	h.before = func(name string, _ []any) {
		switch name {
		case "HeadImage":
			s.HTTPStart, s.SiteID = text("/changed/"), text("S2")
			u := *s.ToUser.(*auth.WAPUserModel)
			u.IDName, u.Nickname = text("new-role"), text("new-nick")
			s.ToUser = &u
		case "ColorNickname":
			s.HTTPStart, s.SiteID = text("/later/"), text("S3")
			s.Book.BookPub = text("P2")
			u := s.ToUser.(*auth.WAPUserModel)
			u.Sex, u.IsOnline = 0, text("1")
		case "OLTime":
			s.ToUser.(*auth.WAPUserModel).Remark = text("NEW-REMARK")
		case "Query":
			if h.count("Query") == 1 {
				s.HTTPStart, s.SiteID = text("/query/"), text("S4")
				u := *s.ToUser.(*auth.WAPUserModel)
				u.Expr, u.Money = 101, 202
				s.ToUser = &u
				s.Site = &auth.WAPUserModel{LvlNumer: text("new-levels"), Version: text("new-version")}
			}
		}
	}
	if err := AppendWAPReferenceBookViewAuthor(s, p); err != nil {
		t.Fatal(err)
	}
	body := s.HTML.String()
	for _, want := range []string{
		`<a href="/changed/bbs/userinfo.aspx?siteid=S2&amp;touserid=P">NICK`,
		`/useinfo/miss.png`, `<p>TIME NEW-REMARK</p>`,
		`ID41 <a href="/later/bbs/tolvlinfo.aspx?siteid=S3&amp;backurl=ENC">`,
		`<a href="/query/bbs/toGroupInfo.aspx?siteid=S4&amp;backurl=ENC">`,
		`<a href="/query/rizhi/myrizhi.aspx?siteid=S4&amp;classid=0&amp;touserid=P2">`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("live-field order missing %q in %s", want, body)
		}
	}
	for _, want := range []referenceAuthorCall{
		{"ColorNickname", []any{"new-role", "new-nick", "L", "V"}},
		{"OLTime", []any{"/later/", "time-img", int64(67)}},
		{"Handle", []any{"new-levels", int64(101), int64(202), "T"}},
		{"Level", []any{"new-levels", int64(101), int64(202), "T"}},
		{"SiteDefault", []any{"new-version", 47}},
	} {
		found := false
		for _, got := range h.calls {
			found = found || reflect.DeepEqual(got, want)
		}
		if !found {
			t.Fatalf("missing live arguments %#v in %#v", want, h.calls)
		}
	}
}

func TestWAPReferenceBookViewAuthorNestedArgumentsBeforeSiteDefault(t *testing.T) {
	s, p, h := referenceAuthorFixture()
	oldWML := s.WML
	newWML := &auth.WAPWMLContext{}
	h.before = func(name string, _ []any) {
		if name == "SiteDefault" {
			u := *s.ToUser.(*auth.WAPUserModel)
			u.UserID, u.MoneyName, u.City = 99, legacy.TextFromString("new-medals"), legacy.TextFromString("new-city")
			s.ToUser, s.WML = &u, newWML
		}
	}
	if err := AppendWAPReferenceBookViewAuthor(s, p); err != nil {
		t.Fatal(err)
	}
	if oldWML == newWML {
		t.Fatal("fixture WML pointers unexpectedly equal")
	}
	wantMedal := referenceAuthorCall{"Medal", []any{"41", "medals", "MAX", newWML}}
	wantLeft := referenceAuthorCall{"Left", []any{"new-city", 6}}
	foundMedal, foundLeft := false, false
	for _, got := range h.calls {
		foundMedal = foundMedal || reflect.DeepEqual(got, wantMedal)
		foundLeft = foundLeft || reflect.DeepEqual(got, wantLeft)
	}
	if !foundMedal || !foundLeft {
		t.Fatalf("nested argument order changed: %#v", h.calls)
	}
}
