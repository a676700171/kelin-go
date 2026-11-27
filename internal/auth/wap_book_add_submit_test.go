package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type bookAddSubmitFixture struct {
	s                                     *WAPBookAddState
	p                                     WAPBookAddSubmitSteps
	values                                map[string]legacy.Text
	parts                                 map[int]string
	cap, checkIn, moneyReward, exprReward string
	events, updates, visits               []string
	session                               map[string]any
	owner, sessionOwner                   any
	added                                 *WAPBBSModel
	newID                                 int64
	daily, manager                        bool
	locked                                int64
	fail                                  string
	boom                                  error
}

func (f *bookAddSubmitFixture) hit(name string) error {
	f.events = append(f.events, name)
	if f.fail == name {
		return f.boom
	}
	return nil
}

func newBookAddSubmitFixture(t *testing.T) *bookAddSubmitFixture {
	t.Helper()
	text := legacy.TextFromString
	s, err := NewWAPBookAddState(func(key legacy.Text) (legacy.Text, error) {
		if textEqual(key, "KL_CheckBBSCount") {
			return text("6"), nil
		}
		return text("instance"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f := &bookAddSubmitFixture{s: s, values: map[string]legacy.Text{"book_title": text("title"), "book_content": text("content"), "needpw": text("pass"), "face": text(""), "stype": text(""), "viewtype": text("0"), "viewmoney": text("0"), "reshow": text("0"), "sendmoney": text("0")}, parts: map[int]string{24: "2", 25: "2", 21: ""}, cap: "1000", checkIn: "0", moneyReward: "5", exprReward: "7", session: map[string]any{"unrelated": "keep"}, owner: &struct{ label string }{"bbs"}, sessionOwner: &struct{ label string }{"session"}, newID: 456, daily: true, locked: -1, boom: errors.New("controlled submit boundary")}
	s.SiteID, s.ClassID, s.UserID, s.Page, s.Lang = text("1000"), text("9"), text("123"), text("2"), text("0")
	s.HTTPStart = text("http://wap.test/")
	s.Class.SmallImg, s.Class.Admin = text("class-settings"), text("123")
	s.User = &WAPUserModel{UserID: 123, Nickname: text("member"), Password: text(legacy.MD5("pass")), Money: 100, ManagerLevel: text("02"), IDName: text("member"), SessionTimeout: 2}
	s.Site = &WAPUserModel{Version: text("version-settings"), MoneyRegular: text("money-settings"), LvlRegular: text("expr-settings"), IsCheck: 1}
	s.BLL = &struct{ label string }{"main"}
	access := WAPUserModelAccessors()
	updateCalls, nowCalls := 0, 0
	f.p = WAPBookAddSubmitSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			if err := f.hit("request:" + key.String()); err != nil {
				return nil, err
			}
			return f.values[key.String()], nil
		},
		ClassText: func(model *WAPClassModel, name string) (legacy.Text, error) {
			if err := f.hit("class:" + name); err != nil {
				return nil, err
			}
			if name == "smallimg" {
				return model.SmallImg, nil
			}
			return model.Admin, nil
		},
		SiteText: func(model any, name string) (legacy.Text, error) {
			if err := f.hit("site:" + name); err != nil {
				return nil, err
			}
			return access.UserText(model, name)
		},
		SiteNumber: func(model any, name string) (int64, error) {
			if err := f.hit("site-number:" + name); err != nil {
				return 0, err
			}
			return access.UserNumber(model, name)
		},
		UserText: func(model any, name string) (legacy.Text, error) {
			if err := f.hit("user:" + name); err != nil {
				return nil, err
			}
			return access.UserText(model, name)
		},
		UserNumber: func(model any, name string) (int64, error) {
			if err := f.hit("user-number:" + name); err != nil {
				return 0, err
			}
			return access.UserNumber(model, name)
		},
		ArrayPart: func(value legacy.Text, sep uint16, index int) (legacy.Text, error) {
			if err := f.hit(fmt.Sprintf("array:%s:%d", value.String(), index)); err != nil {
				return nil, err
			}
			if sep != '|' {
				t.Fatal("array separator changed")
			}
			if value.String() == "class-settings" {
				return text(f.parts[index]), nil
			}
			if index == 22 {
				return text(f.cap), nil
			}
			return text(f.checkIn), nil
		},
		SiteDefault: func(value legacy.Text, index int32) (legacy.Text, error) {
			if err := f.hit("default:" + value.String()); err != nil {
				return nil, err
			}
			if index != 0 {
				t.Fatal("reward index changed")
			}
			if value.String() == "money-settings" {
				return text(f.moneyReward), nil
			}
			return text(f.exprReward), nil
		},
		IsNumeric: func(v legacy.Text) (bool, error) {
			if err := f.hit("numeric:" + v.String()); err != nil {
				return false, err
			}
			return legacy.CLRIsNumericZhCN(v)
		},
		ParseInt64: func(v legacy.Text) (int64, error) {
			if err := f.hit("parse:" + v.String()); err != nil {
				return 0, err
			}
			return legacy.ParseCLRInt64ZhCN(v)
		},
		IndexOf: func(v, q legacy.Text) (int, error) {
			if err := f.hit("index:" + q.String()); err != nil {
				return 0, err
			}
			return strings.Index(v.String(), q.String()), nil
		},
		Session: func() (any, error) {
			if err := f.hit("session"); err != nil {
				return nil, err
			}
			return f.sessionOwner, nil
		},
		SessionGet: func(owner any, key legacy.Text) (any, error) {
			if err := f.hit("session-get"); err != nil {
				return nil, err
			}
			if owner != f.sessionOwner || key.String() != "content" {
				t.Fatal("session getter owner/arg changed")
			}
			return f.session[key.String()], nil
		},
		SessionSet: func(owner any, key, value legacy.Text) error {
			if err := f.hit("session-set"); err != nil {
				return err
			}
			if owner != f.sessionOwner || key.String() != "content" {
				t.Fatal("session setter owner/arg changed")
			}
			f.session[key.String()] = value
			return nil
		},
		DailyCount: func(site, user, count, stype legacy.Text) (bool, error) {
			if err := f.hit("daily"); err != nil {
				return false, err
			}
			if site.String() != "1000" || user.String() != "123" || count.String() != "6" || stype.String() != "bbs" {
				t.Fatal("daily args changed")
			}
			return f.daily, nil
		},
		LockUser: func(site, user, class legacy.Text) (int64, error) {
			if err := f.hit("lock"); err != nil {
				return 0, err
			}
			if site.String() != "1000" || user.String() != "123" || class.String() != "9" {
				t.Fatal("lock args changed")
			}
			return f.locked, nil
		},
		ShowTip: func(message, url legacy.Text) error { return f.hit("tip") },
		IsCheckManager: func(allow, admin legacy.Text) (bool, error) {
			if err := f.hit("manager"); err != nil {
				return false, err
			}
			if allow.String() != "|00|01|03|04|" || admin.String() != "123" {
				t.Fatal("special manager args changed")
			}
			return f.manager, nil
		},
		MyID: func(id, lang legacy.Text) (legacy.Text, error) {
			if err := f.hit("my-id"); err != nil {
				return nil, err
			}
			return text("member"), nil
		},
		CardIDNames: func(site, levels, lang legacy.Text) (legacy.Text, error) {
			if err := f.hit("card-names"); err != nil {
				return nil, err
			}
			return text("allowed"), nil
		},
		NewBBSBLL: func(instance legacy.Text) (any, error) {
			if err := f.hit("new-bll"); err != nil {
				return nil, err
			}
			if instance.String() != "instance" {
				t.Fatal("BBS instance changed")
			}
			return f.owner, nil
		},
		NewModel: func() (*WAPBBSModel, error) {
			if err := f.hit("new-model"); err != nil {
				return nil, err
			}
			return NewWAPBBSModel(), nil
		},
		ModelSet: func(model *WAPBBSModel, name string, value any) error {
			if err := f.hit("set:" + name); err != nil {
				return err
			}
			(wapBookAddSubmitRun{}).set(model, name, value)
			return nil
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			nowCalls++
			if err := f.hit(fmt.Sprintf("now:%d", nowCalls)); err != nil {
				return legacy.CLRDateTimeValue{}, err
			}
			return legacy.CLRBusinessDateTime(time.Date(2026, 11, 2, 12, 0, nowCalls, 123000000, legacy.Shanghai()), 2)
		},
		Add: func(owner any, model *WAPBBSModel) (int64, error) {
			if err := f.hit("add"); err != nil {
				return 0, err
			}
			if owner != f.owner {
				t.Fatal("saved BBS owner changed")
			}
			f.added = model
			return f.newID, nil
		},
		UpdateSQL: func(owner any, source legacy.Text) (int64, error) {
			updateCalls++
			if err := f.hit(fmt.Sprintf("update:%d", updateCalls)); err != nil {
				return 0, err
			}
			if owner != s.BLL {
				t.Fatal("saved main owner changed")
			}
			f.updates = append(f.updates, source.String())
			return 1, nil
		},
		GetShowImg: func(title, length, module legacy.Text) (legacy.Text, error) {
			if err := f.hit("show-img"); err != nil {
				return nil, err
			}
			if length.String() != "200" || module.String() != "bbs" {
				t.Fatal("show-img args changed")
			}
			return title, nil
		},
		Visit: func(message legacy.Text) error {
			if err := f.hit("visit"); err != nil {
				return err
			}
			f.visits = append(f.visits, message.String())
			return nil
		},
		ClearBBS: func(key legacy.Text) error {
			if err := f.hit("clear-bbs"); err != nil {
				return err
			}
			if key.String() != "bbs10009" {
				t.Fatal("BBS cache key changed")
			}
			return nil
		},
		ClearTemp: func(key legacy.Text) error {
			if err := f.hit("clear-temp"); err != nil {
				return err
			}
			if key.String() != "bbsTotal10009" {
				t.Fatal("total cache key changed")
			}
			return nil
		},
		ExceptionString: func(err error) (legacy.Text, error) {
			if failure := f.hit("exception"); failure != nil {
				return nil, failure
			}
			return text("controlled original diagnostic"), nil
		},
		ErrorToString: func(value legacy.Text) (legacy.Text, error) {
			if err := f.hit("format-error"); err != nil {
				return nil, err
			}
			return text("formatted-error"), nil
		},
	}
	return f
}

func hasBookAddEvent(events []string, name string) bool {
	for _, event := range events {
		if event == name {
			return true
		}
	}
	return false
}

func TestWAPBookAddSubmitNormalModelAndIndependentWrites(t *testing.T) {
	f := newBookAddSubmitFixture(t)
	s := f.s
	originalModel, originalUser := s.BBS, s.User
	if err := LoadWAPBookAddSubmit(s, f.p); err != nil {
		t.Fatal(err)
	}
	if s.INFO.String() != "OK" || s.GetID != 456 || s.BBS != originalModel || s.User != originalUser {
		t.Fatal("submission replaced page model/user or did not complete")
	}
	if f.added == nil || f.added == s.BBS || f.added.UserID != 1000 || f.added.BookClassID != 9 || f.added.BookPub.String() != "123" || f.added.BookAuthor.String() != "member" || f.added.IsCheck != 1 || f.added.BookDate == f.added.ReDate {
		t.Fatal("local model fields/two clocks changed", f.added)
	}
	if f.added.BookTitle.String() != "title" || f.added.BookContent.String() != "content" || f.added.BookRe != 0 || f.added.FreeRule != nil {
		t.Fatal("constructor defaults changed")
	}
	if !reflect.DeepEqual(f.updates, []string{"update [user] set [money]=([money]+5-0),expR=expR+7 where userid=123"}) {
		t.Fatal("reward subtraction/order changed", f.updates)
	}
	if f.session["content"].(legacy.Text).String() != "title" || f.session["unrelated"] != "keep" {
		t.Fatal("session contents changed")
	}
	wantTail := []string{"new-bll", "new-model", "site-number:isCheck", "set:ischeck", "parse:1000", "set:userid", "parse:9", "set:book_classid", "set:book_title", "user:nickname", "set:book_author", "set:book_pub", "set:book_content", "now:1", "set:book_date", "parse:0", "set:reShow", "parse:0", "set:sendMoney", "parse:0", "set:viewmoney", "parse:0", "set:viewtype", "now:2", "set:reDate", "add", "site:moneyregular", "default:money-settings", "numeric:5", "site:lvlRegular", "default:expr-settings", "numeric:7", "update:1", "parse:0", "show-img", "visit", "clear-bbs", "clear-temp"}
	start := -1
	for i, event := range f.events {
		if event == "new-bll" {
			start = i
			break
		}
	}
	if start < 0 || !reflect.DeepEqual(f.events[start:], wantTail) {
		t.Fatalf("submit tail=%v", f.events[start:])
	}
	if len(f.visits) != 1 || f.visits[0] != "\u53d1\u8868\u65b0\u8d34:<a href=\"http://wap.test/bbs/book_view.aspx?siteid=1000&amp;classid=9&amp;id=456&amp;sid=[sid]\">title</a>" {
		t.Fatal("visit output changed", f.visits)
	}
}

func TestWAPBookAddSubmitBusinessStops(t *testing.T) {
	for _, c := range []struct {
		name, info string
		change     func(*bookAddSubmitFixture)
	}{
		{"password", "PWERROR", func(f *bookAddSubmitFixture) {
			f.s.NeedPasswordFlag = legacy.TextFromString("1")
			f.values["needpw"] = legacy.TextFromString("wrong")
		}},
		{"short title", "NULL", func(f *bookAddSubmitFixture) { f.values["book_title"] = legacy.TextFromString(" x ") }},
		{"short content", "NULL", func(f *bookAddSubmitFixture) { f.values["book_content"] = legacy.TextFromString("x") }},
		{"illegal title", "ERR_FORMAT", func(f *bookAddSubmitFixture) { f.values["book_title"] = legacy.TextFromString("$(title)") }},
		{"illegal content", "ERR_FORMAT", func(f *bookAddSubmitFixture) { f.values["book_content"] = legacy.TextFromString("$(content)") }},
		{"repeat", "REPEAT", func(f *bookAddSubmitFixture) { f.session["content"] = "title" }},
		{"daily", "MAX", func(f *bookAddSubmitFixture) { f.daily = false }},
		{"balance", "SENDMONEY", func(f *bookAddSubmitFixture) { f.values["sendmoney"] = legacy.TextFromString("101") }},
		{"locked forever", "LOCK", func(f *bookAddSubmitFixture) { f.locked = 0 }},
		{"locked temporary", "LOCK", func(f *bookAddSubmitFixture) { f.locked = 2 }},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newBookAddSubmitFixture(t)
			c.change(f)
			if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			if f.s.INFO.String() != c.info || f.added != nil || len(f.updates) != 0 || hasBookAddEvent(f.events, "session-set") || len(f.visits) != 0 {
				t.Fatal("business failure reached writes", f.s.INFO.String(), f.events)
			}
		})
	}
}

func TestWAPBookAddSubmitTitleRulesAndSessionBeforeDecoration(t *testing.T) {
	for _, c := range []struct{ name, title, stype, face, want string }{
		{"replace", "a/[b]", "", "", "a\uff0f\uff3bb\uff3d"},
		{"type-face", "title", "\u7c7b\u522bnews", "\u8868\u60c5smile.GIF", "[img]face/smile.GIF[/img][news]title"},
		{"reject-dollar-type", "title", "news$", "x.png", "title"},
		{"non-gif", "title", "news", "smile.gif ", "[news]title"},
		{"truncate", strings.Repeat("\u4e2d", 201), "", "", strings.Repeat("\u4e2d", 200)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newBookAddSubmitFixture(t)
			f.values["book_title"], f.values["stype"], f.values["face"] = legacy.TextFromString(c.title), legacy.TextFromString(c.stype), legacy.TextFromString(c.face)
			if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			if f.s.BookTitle.String() != c.want || f.added.BookTitle.String() != c.want {
				t.Fatal("title decoration changed", f.s.BookTitle.String())
			}
			undecorated := legacy.TextFromString(c.title).Replace("/", "\uff0f").Replace("[", "\uff3b").Replace("]", "\uff3d")
			if !reflect.DeepEqual(f.session["content"], undecorated) {
				t.Fatal("session stored decorated/truncated title")
			}
		})
	}
}

func TestWAPBookAddSubmitNumericFallbackCapsAndRewardZero(t *testing.T) {
	f := newBookAddSubmitFixture(t)
	text := legacy.TextFromString
	f.parts[24], f.parts[25] = "bad", "0"
	f.cap = "bad"
	f.moneyReward, f.exprReward = "bad", "bad"
	for _, key := range []string{"reshow", "sendmoney", "viewmoney", "viewtype"} {
		f.values[key] = text("bad")
	}
	if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if f.s.TitleMax.String() != "2" || f.s.ContentMax.String() != "2" || f.s.ViewType.String() != "0" || f.s.GetMoney.String() != "0" || f.s.GetExpr.String() != "0" || !reflect.DeepEqual(f.updates, []string{"update [user] set [money]=([money]+0-0),expR=expR+0 where userid=123"}) {
		t.Fatal("numeric fallback or zero update changed", f.updates)
	}
	f = newBookAddSubmitFixture(t)
	f.cap = "3"
	f.values["sendmoney"], f.values["reshow"], f.values["viewmoney"], f.values["viewtype"] = text("9"), text("8"), text("7"), text("6")
	f.checkIn = "1"
	if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil {
		t.Fatal(err)
	}
	if f.s.SendMoney.String() != "3" || f.s.ReShow.String() != "3" || f.s.ViewMoney.String() != "3" || len(f.updates) != 2 || f.updates[1] != "insert into wap_banklog(siteid,userid,remark,money)values(1000,123,'\u53d1\u5e03\u8d4f\u8d34[456]3','-3')" {
		t.Fatal("reward caps or banklog source changed", f.updates)
	}
}

func TestWAPBookAddSubmitSpecialPermissionTipsRetainOriginalContinuation(t *testing.T) {
	for _, c := range []struct {
		name, view, content  string
		wantManager, wantTip bool
	}{
		{"ordinary", "0", "content", false, false},
		{"special view", "3", "content", true, true},
		{"closing tag at zero ignored", "0", "[/reply]content", false, false},
		{"closing tag after zero", "0", "x[/reply]", true, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newBookAddSubmitFixture(t)
			f.parts[21] = "9"
			f.values["viewtype"], f.values["book_content"] = legacy.TextFromString(c.view), legacy.TextFromString(c.content)
			if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			if hasBookAddEvent(f.events, "manager") != c.wantManager || hasBookAddEvent(f.events, "tip") != c.wantTip || f.s.INFO.String() != "OK" {
				t.Fatal("special permission branch/tip continuation changed", f.events)
			}
		})
	}
	f := newBookAddSubmitFixture(t)
	f.values["reshow"] = legacy.TextFromString("1")
	if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil || !hasBookAddEvent(f.events, "tip") || f.s.INFO.String() != "OK" {
		t.Fatal("returned check-in tip stopped original continuation", err, f.events)
	}
}

func TestWAPBookAddSubmitReachedFailuresPreservePrefix(t *testing.T) {
	for _, stage := range []string{"request:book_title", "request:book_content", "session-get", "daily", "lock", "session-set", "new-bll", "new-model", "set:book_content", "now:2", "add", "default:money-settings", "update:1", "show-img", "visit", "clear-bbs", "clear-temp"} {
		t.Run(stage, func(t *testing.T) {
			f := newBookAddSubmitFixture(t)
			f.fail = stage
			f.s.BookTitle, f.s.BookContent, f.s.ERROR = legacy.TextFromString("old-title"), legacy.TextFromString("old-content"), legacy.TextFromString("old-error")
			if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil {
				t.Fatal("controlled original catch did not return", err)
			}
			if f.s.ERROR.String() != "formatted-error" {
				t.Fatal("catch formatter missing")
			}
			if stage == "request:book_title" && f.s.BookTitle.String() != "old-title" || stage == "request:book_content" && (f.s.BookTitle.String() != "title" || f.s.BookContent.String() != "old-content") {
				t.Fatal("failed request overwrote field")
			}
			if stage == "new-bll" || stage == "new-model" || stage == "set:book_content" || stage == "now:2" || stage == "add" || stage == "default:money-settings" || stage == "update:1" || stage == "show-img" || stage == "visit" || stage == "clear-bbs" || stage == "clear-temp" {
				if f.session["content"].(legacy.Text).String() != "title" {
					t.Fatal("completed session store rolled back")
				}
			}
			if stage == "default:money-settings" || stage == "update:1" || stage == "show-img" || stage == "visit" || stage == "clear-bbs" || stage == "clear-temp" {
				if f.s.GetID != 456 || f.added == nil {
					t.Fatal("completed INSERT/id rolled back")
				}
			}
			if stage == "show-img" || stage == "visit" || stage == "clear-bbs" || stage == "clear-temp" {
				if len(f.updates) != 1 {
					t.Fatal("completed reward rolled back")
				}
			}
			if stage == "clear-bbs" || stage == "clear-temp" {
				if f.s.INFO.String() != "OK" || len(f.visits) != 1 {
					t.Fatal("completed Visit/OK rolled back")
				}
			}
			if stage == "clear-bbs" && hasBookAddEvent(f.events, "clear-temp") {
				t.Fatal("cache failure continued")
			}
		})
	}
}

func TestWAPBookAddSubmitPendingNeverCaughtOrWritten(t *testing.T) {
	for _, stage := range []string{"daily", "lock", "new-bll", "add", "update", "banklog"} {
		t.Run(stage, func(t *testing.T) {
			f := newBookAddSubmitFixture(t)
			switch stage {
			case "daily":
				f.p.DailyCount = nil
			case "lock":
				f.p.LockUser = nil
			case "new-bll":
				f.p.NewBBSBLL = nil
			case "add":
				f.p.Add = nil
			case "update":
				f.p.UpdateSQL = nil
			case "banklog":
				f.values["sendmoney"] = legacy.TextFromString("1")
				original := f.p.UpdateSQL
				f.p.UpdateSQL = func(owner any, source legacy.Text) (int64, error) {
					if strings.HasPrefix(source.String(), "insert into") {
						return 0, wapBookAddPending("unbound banklog")
					}
					return original(owner, source)
				}
			}
			if err := LoadWAPBookAddSubmit(f.s, f.p); !errors.Is(err, ErrWAPBookAddPending) {
				t.Fatal("missing reached dependency accepted", err)
			}
			if hasBookAddEvent(f.events, "exception") || hasBookAddEvent(f.events, "visit") || f.s.INFO.String() == "OK" {
				t.Fatal("pending swallowed into original catch/success", f.events)
			}
		})
	}
}

func TestWAPBookAddSubmitTailAndCaughtFormatterFailures(t *testing.T) {
	f := newBookAddSubmitFixture(t)
	f.s.INFO = legacy.TextFromString("WAITING")
	f.fail = "new-bll"
	if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil || len(f.visits) != 1 || f.visits[0] != "\u53d1\u8868\u65b0\u8d34\u3002" {
		t.Fatal("original WAITING tail was lost", err, f.events)
	}
	f = newBookAddSubmitFixture(t)
	f.s.ERROR = legacy.TextFromString("old-error")
	f.fail = "new-bll"
	f.p.ErrorToString = func(legacy.Text) (legacy.Text, error) { return nil, f.boom }
	if err := LoadWAPBookAddSubmit(f.s, f.p); err != f.boom || f.s.ERROR.String() != "old-error" {
		t.Fatal("failed formatter replaced field or error", err)
	}
	if f.session["content"].(legacy.Text).String() != "title" {
		t.Fatal("formatter failure rolled back session")
	}
}

func TestWAPBookAddSubmitDisabledDailyNullAndPasswordCompatibility(t *testing.T) {
	f := newBookAddSubmitFixture(t)
	f.s.CheckBBSCount = legacy.TextFromString("0")
	f.p.DailyCount = nil
	if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil || hasBookAddEvent(f.events, "daily") {
		t.Fatal("disabled daily helper was reached", err)
	}
	for _, key := range []string{"book_title", "book_content", "stype", "face"} {
		t.Run(key, func(t *testing.T) {
			f := newBookAddSubmitFixture(t)
			f.values[key] = nil
			if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil || f.s.ERROR.String() != "formatted-error" || f.added != nil {
				t.Fatal("null string became normal value", err, f.events)
			}
		})
	}
	f = newBookAddSubmitFixture(t)
	f.s.NeedPasswordFlag = legacy.TextFromString("1")
	f.values["needpw"] = legacy.TextFromString(legacy.MD5("pass"))
	if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil || f.s.INFO.String() != "PWERROR" {
		t.Fatal("submit password incorrectly accepted stored hash like login", err)
	}
}

func TestWAPBookAddSubmitNullOwnersPreserveArgumentOrder(t *testing.T) {
	for _, kind := range []string{"bll", "typed-bll", "model"} {
		t.Run(kind, func(t *testing.T) {
			f := newBookAddSubmitFixture(t)
			if kind == "model" {
				f.p.NewModel = func() (*WAPBBSModel, error) { f.events = append(f.events, "new-model"); return nil, nil }
			} else {
				var typed *struct{}
				f.p.NewBBSBLL = func(legacy.Text) (any, error) {
					f.events = append(f.events, "new-bll")
					if kind == "typed-bll" {
						return typed, nil
					}
					return nil, nil
				}
			}
			if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil || f.s.ERROR.String() != "formatted-error" {
				t.Fatal("null reference catch changed", err)
			}
			if kind == "model" {
				if !hasBookAddEvent(f.events, "site-number:isCheck") || hasBookAddEvent(f.events, "set:ischeck") {
					t.Fatal("null setter receiver preempted site getter", f.events)
				}
			} else if !hasBookAddEvent(f.events, "set:reDate") || hasBookAddEvent(f.events, "add") {
				t.Fatal("null Add receiver preempted model stores", f.events)
			}
			if f.s.BBS == nil || f.s.GetID != 0 || f.session["content"].(legacy.Text).String() != "title" {
				t.Fatal("null local owner changed original page/prefix")
			}
		})
	}
}

func TestWAPBookAddSubmitSavedTitleAndVisitPrefix(t *testing.T) {
	f := newBookAddSubmitFixture(t)
	f.session["content"] = "title"
	originalSession := f.p.Session
	f.p.Session = func() (any, error) {
		owner, err := originalSession()
		f.s.BookTitle = legacy.TextFromString("changed")
		return owner, err
	}
	if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil || f.s.INFO.String() != "REPEAT" {
		t.Fatal("Equals receiver reread after Session acquisition", err)
	}
	f = newBookAddSubmitFixture(t)
	originalImg := f.p.GetShowImg
	f.p.GetShowImg = func(title, length, module legacy.Text) (legacy.Text, error) {
		f.s.GetID = 999
		return originalImg(title, length, module)
	}
	if err := LoadWAPBookAddSubmit(f.s, f.p); err != nil || len(f.visits) != 1 || !strings.Contains(f.visits[0], "&amp;id=456&amp;sid=[sid]") {
		t.Fatal("Visit prefix reread after helper", err, f.visits)
	}
}
