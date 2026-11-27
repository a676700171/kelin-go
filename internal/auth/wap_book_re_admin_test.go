package auth

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type bookReFixture struct {
	t                            *testing.T
	d                            *WAPBookReDelState
	m                            *WAPBookReModState
	u                            *WAPBookReTopState
	base                         *WAPLoadBodyState
	p                            WAPBookRePageSteps
	dp                           WAPBookReDelPageSteps
	mp                           WAPBookReModPageSteps
	tp                           WAPBookReTopPageSteps
	topic                        *WAPBBSModel
	reply                        *WAPBBSReplyModel
	attachments                  *WAPAttachmentList
	main, next, bbs, rbll, abll  any
	values                       map[string]legacy.Text
	events                       []string
	sql                          []legacy.Text
	owners                       []any
	tips                         [][2]legacy.Text
	caught                       []error
	where                        legacy.Text
	files, fileURL               legacy.Text
	fail                         string
	stop                         error
	writes                       int
	managerAllowed, checkAllowed bool
	swapMain                     bool
}

func (f *bookReFixture) step(n string) error {
	f.events = append(f.events, n)
	if n == f.fail {
		return f.stop
	}
	return nil
}

func newBookReFixture(t *testing.T, kind string) *bookReFixture {
	t.Helper()
	x := legacy.TextFromString
	config := func(legacy.Text) (legacy.Text, error) { return x("saved"), nil }
	f := &bookReFixture{t: t, main: new(int), next: new(int), bbs: new(int), rbll: new(int), abll: new(int), stop: errors.New("reply edge"), values: map[string]legacy.Text{"action": x("gomod"), "id": x(" +17 "), "reid": x(" +71 "), "page": x("3&raw"), "lpage": x("2"), "ot": x("0'"), "content": x("  New[SId]  "), "tops": x(" -2 "), "sub": x("0")}, topic: &WAPBBSModel{ID: 999, UserID: 999, BookClassID: 999, IsCheck: 1, IsLock: 2, ReShow: 0}, reply: &WAPBBSReplyModel{ID: 71, UserID: 23, DevID: x("other"), ClassID: 999, BookID: 999, Content: x("old'content[SId]"), IsCheck: 1, IsDown: 5, Reply: 7, BookTop: 9}, attachments: &WAPAttachmentList{Rows: []*WAPAttachmentModel{{BookFile: x("a.jpg")}, {BookFile: nil}}}}
	switch kind {
	case "del":
		f.d, _ = NewWAPBookReDelState(config)
		f.base = f.d.WAPLoadBodyState
		f.values["action"] = x("godel")
	case "mod":
		f.m, _ = NewWAPBookReModState(config)
		f.base = f.m.WAPLoadBodyState
	case "top":
		f.u, _ = NewWAPBookReTopState(config)
		f.base = f.u.WAPLoadBodyState
	default:
		t.Fatal(kind)
	}
	b := f.base
	b.SiteID, b.ClassID, b.UserID, b.Nickname, b.IP, b.BLL = x("1000"), x("18"), x("42"), x("base'&"), x("ip'&"), f.main
	b.Class.TypePath, b.Class.Admin = x("BBS/INDEX.ASPX"), x("admins")
	member := NewWAPUserModel()
	member.ManagerLevel = x("02")
	b.User = member
	b.Site = NewWAPUserModel()
	f.p = WAPBookRePageSteps{WAPBookEndPageSteps: WAPBookEndPageSteps{
		RequestValue: func(n legacy.Text) (legacy.Text, error) { return f.values[n.String()], f.step("request:" + n.String()) },
		NewBLL: func(a legacy.Text) (any, error) {
			if !textEqual(a, "saved") {
				t.Fatal(a)
			}
			return f.bbs, f.step("new-bbs")
		},
		GetModel: func(o any, id int64) (*WAPBBSModel, error) {
			if o != f.bbs || id != 17 {
				t.Fatal(o, id)
			}
			return f.topic, f.step("topic")
		},
		BookNumber: func(m *WAPBBSModel, n string) (int64, error) {
			if n != "reShow" || m != f.topic {
				t.Fatal("extra topic gate", n)
			}
			return m.ReShow, f.step("topic:reShow")
		},
		ClassText: func(m *WAPClassModel, n string) (legacy.Text, error) {
			if m != b.Class {
				t.Fatal(m)
			}
			err := f.step("class:" + n)
			if n == "typePath" {
				return m.TypePath, err
			}
			if n == "adminusername" {
				return m.Admin, err
			}
			t.Fatal(n)
			return nil, err
		},
		IsLogin: func(user, back legacy.Text) error {
			if !reflect.DeepEqual(user, b.UserID) || !textEqual(back, "full?godel=godel") {
				t.Fatal(user, back)
			}
			return f.step("login")
		},
		ClearCache: func(key legacy.Text) error {
			if !reflect.DeepEqual(key, concatWAPGateText(x("bbsRe"), b.SiteID, f.id())) {
				t.Fatal(key)
			}
			return f.step("clear")
		},
		UpdateSQL: func(o any, q legacy.Text) error {
			f.sql = append(f.sql, q)
			f.owners = append(f.owners, o)
			want := f.main
			if f.swapMain && len(f.sql) > 1 {
				want = f.next
			}
			if o != want {
				t.Fatal("saved Main owner", o, want)
			}
			if err := f.step(fmt.Sprint("sql:", len(f.sql))); err != nil {
				return err
			}
			f.writes++
			if f.swapMain {
				b.BLL = f.next
			}
			return nil
		},
		ShowTip: func(m, back legacy.Text) error {
			f.tips = append(f.tips, [2]legacy.Text{m, back})
			return f.step("tip")
		},
		Now: func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{Ticks: 17}, f.step("now") },
		FormatGeneral: func(d legacy.CLRDateTimeValue) (legacy.Text, error) {
			if d.Ticks != 17 {
				t.Fatal(d)
			}
			return x("2026/11/2 08:09:10"), f.step("date")
		},
		ExceptionText:       func(err error) (legacy.Text, error) { f.caught = append(f.caught, err); return x("raw-exception"), nil },
		NeedPassWordToAdmin: func() error { t.Fatal("invented direct password call"); return nil },
		CheckManager:        func(legacy.Text, legacy.Text, legacy.Text) error { t.Fatal("wrong CheckManager overload"); return nil },
	}, NewReplyBLL: func(a legacy.Text) (any, error) {
		if !textEqual(a, "saved") {
			t.Fatal(a)
		}
		return f.rbll, f.step("new-reply")
	}, GetReplyModel: func(o any, id int64) (*WAPBBSReplyModel, error) {
		if o != f.rbll || id != 71 {
			t.Fatal(o, id)
		}
		return f.reply, f.step("reply")
	}, IsCheckManagerAction: func(allow, admin, back legacy.Text) error {
		want := wapBookReBack(b, f.id(), f.page(), f.lpage(), f.ot())
		if !textEqual(allow, "|00|01|03|04|") || !textEqual(admin, "admins") || !reflect.DeepEqual(back, want) {
			t.Fatal(allow, admin, back, want)
		}
		return f.step("manager-action")
	}, QueryURL: func() (legacy.Text, error) { return x("full?godel=godel"), f.step("url") }}
	f.dp = WAPBookReDelPageSteps{WAPBookRePageSteps: f.p, SiteText: func(_ any, n string) (legacy.Text, error) {
		if n != "Version" && n != "moneyregular" && n != "lvlRegular" {
			t.Fatal(n)
		}
		return x(n), f.step("site:" + n)
	}, SiteDefault: func(v legacy.Text, i int32) (legacy.Text, error) {
		if !textEqual(v, "Version") || i != 26 {
			t.Fatal(v, i)
		}
		return x("1"), f.step("default26")
	}, MoneyRegular: func(v legacy.Text, i int32) (int64, error) {
		if !textEqual(v, "moneyregular") || i != 1 {
			t.Fatal(v, i)
		}
		return 3, f.step("money")
	}, LevelRegular: func(v legacy.Text, i int32) (int64, error) {
		if !textEqual(v, "lvlRegular") || i != 1 {
			t.Fatal(v, i)
		}
		return 4, f.step("exp")
	}, ManagerAllowed: func(l, a legacy.Text) (bool, error) {
		if !textEqual(l, "02") || !textEqual(a, "admins") {
			t.Fatal(l, a)
		}
		return f.managerAllowed, f.step("manager-bool")
	}, IsCheckManager: func(l, a legacy.Text) (bool, error) {
		if !textEqual(l, "|00|01|") || !textEqual(a, "") {
			t.Fatal(l, a)
		}
		return f.checkAllowed, f.step("check-bool")
	}, NewAttachmentBLL: func(a legacy.Text) (any, error) {
		if !textEqual(a, "saved") {
			t.Fatal(a)
		}
		return f.abll, f.step("new-attachment")
	}, GetAttachmentList: func(o any, w legacy.Text) (*WAPAttachmentList, error) {
		if o != f.abll {
			t.Fatal(o)
		}
		f.where = w
		return f.attachments, f.step("attachments")
	}, DeleteFile: func(dir, files, url legacy.Text) error {
		if !textEqual(dir, "bbs") {
			t.Fatal(dir)
		}
		f.files, f.fileURL = files, url
		return f.step("files")
	}, DeleteReply: func(o any, site, id int64) error {
		if o != f.rbll || site != 1000 || id != 71 {
			t.Fatal(o, site, id)
		}
		if err := f.step("delete-reply"); err != nil {
			return err
		}
		f.writes++
		return nil
	}}
	f.mp = WAPBookReModPageSteps{WAPBookRePageSteps: f.p, Update: func(o any, m *WAPBBSReplyModel) error {
		if o != f.rbll || m != f.reply {
			t.Fatal(o, m)
		}
		if err := f.step("update-reply"); err != nil {
			return err
		}
		f.writes++
		return nil
	}, ApplicationSet: func(key legacy.Text, v any) error {
		if !reflect.DeepEqual(key, concatWAPGateText(x("bbsRe"), b.SiteID, f.id())) || v != nil || !textEqual(f.m.INFO, "OK") {
			t.Fatal(key, v, f.m.INFO)
		}
		return f.step("application")
	}}
	f.tp = WAPBookReTopPageSteps{WAPBookRePageSteps: f.p}
	return f
}

func (f *bookReFixture) id() legacy.Text {
	if f.d != nil {
		return f.d.ID
	}
	if f.m != nil {
		return f.m.ID
	}
	return f.u.ID
}
func (f *bookReFixture) page() legacy.Text {
	if f.d != nil {
		return f.d.Page
	}
	if f.m != nil {
		return f.m.Page
	}
	return f.u.Page
}
func (f *bookReFixture) lpage() legacy.Text {
	if f.d != nil {
		return f.d.LPage
	}
	if f.m != nil {
		return f.m.LPage
	}
	return f.u.LPage
}
func (f *bookReFixture) ot() legacy.Text {
	if f.d != nil {
		return f.d.OT
	}
	if f.m != nil {
		return f.m.OT
	}
	return f.u.OT
}
func (f *bookReFixture) info() legacy.Text {
	if f.d != nil {
		return f.d.INFO
	}
	if f.m != nil {
		return f.m.INFO
	}
	return f.u.INFO
}
func (f *bookReFixture) errorText() legacy.Text {
	if f.d != nil {
		return f.d.ERROR
	}
	if f.m != nil {
		return f.m.ERROR
	}
	return f.u.ERROR
}
func (f *bookReFixture) load() error {
	if f.d != nil {
		return LoadWAPBookReDelPage(f.d, f.dp)
	}
	if f.m != nil {
		return LoadWAPBookReModPage(f.m, f.mp)
	}
	return LoadWAPBookReTopPage(f.u, f.tp)
}

func TestWAPBookReConstructors(t *testing.T) {
	stop := errors.New("constructor")
	for _, kind := range []string{"del", "mod", "top"} {
		want := []string{"config", "a", "action", "id", "reid", "page", "lpage", "ot", "INFO", "ERROR"}
		if kind == "del" {
			want = append(want, "sub")
		}
		if kind == "top" {
			want = append(want, "tops")
		}
		want = append(want, "bbsReVo", "base")
		for fail := -1; fail < len(want); fail++ {
			t.Run(fmt.Sprint(kind, fail), func(t *testing.T) {
				var events []string
				step := func(n string) error {
					events = append(events, n)
					if len(events)-1 == fail {
						return stop
					}
					return nil
				}
				cfg := func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved"), step("config") }
				var frame *WAPLoadBodyState
				var err error
				switch kind {
				case "del":
					s, e := newWAPBookReDelState(cfg, &wapBookReDelConstructorHooks{Store: func(s *WAPBookReDelState, n string, _ any) error {
						if s.WAPLoadBodyState != nil {
							t.Fatal("early base")
						}
						return step(n)
					}, Base: func(s *WAPBookReDelState) (*WAPLoadBodyState, error) {
						if s.Reply != nil || s.Sub == nil {
							t.Fatal(s)
						}
						return newWAPBaseState(), step("base")
					}})
					frame, err = s.WAPLoadBodyState, e
				case "mod":
					s, e := newWAPBookReModState(cfg, &wapBookReModConstructorHooks{Store: func(s *WAPBookReModState, n string, _ any) error {
						if s.WAPLoadBodyState != nil {
							t.Fatal("early base")
						}
						return step(n)
					}, Base: func(s *WAPBookReModState) (*WAPLoadBodyState, error) {
						if s.Reply != nil || s.ERROR == nil {
							t.Fatal(s)
						}
						return newWAPBaseState(), step("base")
					}})
					frame, err = s.WAPLoadBodyState, e
				case "top":
					s, e := newWAPBookReTopState(cfg, &wapBookReTopConstructorHooks{Store: func(s *WAPBookReTopState, n string, _ any) error {
						if s.WAPLoadBodyState != nil {
							t.Fatal("early base")
						}
						return step(n)
					}, Base: func(s *WAPBookReTopState) (*WAPLoadBodyState, error) {
						if s.Reply != nil || s.Tops == nil {
							t.Fatal(s)
						}
						return newWAPBaseState(), step("base")
					}})
					frame, err = s.WAPLoadBodyState, e
				}
				n := len(want)
				if fail >= 0 {
					n = fail + 1
					if err != stop || frame != nil {
						t.Fatal("constructor boundary", err, frame)
					}
				} else if err != nil || frame == nil {
					t.Fatal(err, frame)
				}
				if !reflect.DeepEqual(events, want[:n]) {
					t.Fatal(events, want[:n])
				}
			})
		}
	}
}

func TestWAPBookReModOriginalContentUpdateAndApplication(t *testing.T) {
	f := newBookReFixture(t, "mod")
	f.base.ClassID = legacy.TextFromString("non-bbs")
	f.base.Class.TypePath = nil
	before := *f.reply
	if err := f.load(); err != nil || f.writes != 1 || !textEqual(f.m.INFO, "OK") || !reflect.DeepEqual(f.reply.Content, f.values["content"]) {
		t.Fatal(err, f.events)
	}
	before.Content = f.values["content"]
	if !reflect.DeepEqual(*f.reply, before) {
		t.Fatal("extra model mutation", f.reply)
	}
	want := []string{"request:action", "request:id", "request:reid", "request:page", "request:lpage", "request:ot", "class:adminusername", "manager-action", "new-reply", "reply", "clear", "request:content", "update-reply", "application"}
	if !reflect.DeepEqual(f.events, want) || len(f.sql) != 0 {
		t.Fatal(f.events)
	}
	for _, content := range []legacy.Text{legacy.TextFromString(" \u2003x\r\n"), legacy.Text{}, nil, {0xD83D, 0xDE00}} {
		f := newBookReFixture(t, "mod")
		f.values["content"] = content
		old := f.reply.Content
		err := f.load()
		if content == nil {
			if err != nil || len(f.caught) != 1 || f.caught[0] != legacy.ErrCLRNullString || !textEqual(f.m.ERROR, "raw-exception") {
				t.Fatal("null content inside try", err, f.caught)
			}
			continue
		}
		if len(content.Trim()) < 2 {
			if err != nil || !textEqual(f.m.INFO, "NULL") || f.writes != 0 || !reflect.DeepEqual(f.reply.Content, old) || slices.Contains(f.events, "application") {
				t.Fatal("trim-only minimum", err, f.events)
			}
		} else if err != nil || f.writes != 1 {
			t.Fatal(err, f.events)
		}
	}
	for _, action := range []legacy.Text{legacy.TextFromString("GOMOD"), nil, legacy.TextFromString("")} {
		f := newBookReFixture(t, "mod")
		f.values["action"] = action
		f.reply = nil
		if err := f.load(); err != nil || f.m.Reply != nil || f.writes != 0 || slices.Contains(f.events, "clear") {
			t.Fatal("GET missing reply is not gated", err, f.events)
		}
	}
}

func TestWAPBookReModTryScopePartialAndSavedOwner(t *testing.T) {
	for _, fail := range []string{"manager-action", "reply", "clear", "request:content", "update-reply", "application"} {
		f := newBookReFixture(t, "mod")
		f.fail = fail
		err := f.load()
		outside := fail == "manager-action" || fail == "reply" || fail == "clear"
		if outside {
			if err != f.stop || len(f.caught) != 0 {
				t.Fatal("try outside", fail, err, f.caught)
			}
		} else if err != nil || len(f.caught) != 1 || f.caught[0] != f.stop {
			t.Fatal("try inside", fail, err, f.caught)
		}
		if fail == "application" && (!textEqual(f.m.INFO, "OK") || f.writes != 1) {
			t.Fatal("committed update/INFO before Application", f.events)
		}
		if fail == "update-reply" && !reflect.DeepEqual(f.reply.Content, f.values["content"]) {
			t.Fatal("setter survives Update failure")
		}
	}
	f := newBookReFixture(t, "mod")
	f.mp.Update = nil
	f.mp.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("missing leaf must not serialize"); return nil, nil }
	if err := f.load(); !errors.Is(err, ErrWAPBookReModPending) {
		t.Fatal(err)
	}
	f = newBookReFixture(t, "mod")
	next := NewWAPBBSReplyModel()
	old := f.reply
	f.mp.ReplySet = func(receiver *WAPBBSReplyModel, n string, v any) error {
		if receiver != old || n != "content" {
			t.Fatal(receiver, n)
		}
		receiver.Content = v.(legacy.Text)
		f.m.Reply = next
		f.m.InstanceName = legacy.TextFromString("changed")
		return nil
	}
	f.mp.Update = func(owner any, model *WAPBBSReplyModel) error {
		if owner != f.rbll || model != next {
			t.Fatal("saved BLL/live model", owner, model)
		}
		return nil
	}
	if err := f.load(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPBookReTopExactSQLNoAddedLookupAndPartial(t *testing.T) {
	for _, tops := range []string{" -2 ", "0", " +9 "} {
		f := newBookReFixture(t, "top")
		f.values["tops"] = legacy.TextFromString(tops)
		f.base.SiteID = legacy.TextFromString("1000'")
		f.tp.NewReplyBLL = func(legacy.Text) (any, error) { t.Fatal("invented top lookup"); return nil, nil }
		f.tp.NewBLL = func(legacy.Text) (any, error) { t.Fatal("invented topic lookup"); return nil, nil }
		if err := f.load(); err != nil || f.writes != 1 || f.u.Reply != nil || !textEqual(f.u.INFO, "OK") {
			t.Fatal(err, f.events)
		}
		n, _ := legacy.ParseCLRInt64ZhCN(f.values["tops"])
		want := concatWAPGateText(legacy.TextFromString("update wap_bbsre set book_top="), wapBookActionNumber(n), legacy.TextFromString(" where devid='1000'' and  id=71"))
		if !reflect.DeepEqual(f.sql, []legacy.Text{want}) || !reflect.DeepEqual(f.events[len(f.events)-2:], []string{"sql:1", "clear"}) {
			t.Fatal(f.events, f.sql)
		}
	}
	for _, fail := range []string{"class:typePath", "manager-action", "sql:1", "clear"} {
		f := newBookReFixture(t, "top")
		f.fail = fail
		err := f.load()
		outside := fail == "class:typePath" || fail == "manager-action"
		if outside {
			if err != f.stop || len(f.caught) != 0 {
				t.Fatal(fail, err)
			}
		} else if err != nil || len(f.caught) != 1 {
			t.Fatal(fail, err, f.caught)
		}
		if fail == "clear" && (!textEqual(f.u.INFO, "OK") || f.writes != 1) {
			t.Fatal("INFO before cache", f.events)
		}
	}
	f := newBookReFixture(t, "top")
	f.values["tops"] = nil
	if err := f.load(); err != nil || len(f.caught) != 1 || f.caught[0] != legacy.ErrCLRInt64ArgumentNull || f.writes != 0 {
		t.Fatal("tops parse inside try", err, f.caught)
	}
	f = newBookReFixture(t, "top")
	f.values["reid"] = legacy.TextFromString("bad")
	if err := f.load(); err != nil || len(f.caught) != 1 || f.writes != 0 {
		t.Fatal("reid parse inside try", err, f.caught)
	}
	f = newBookReFixture(t, "top")
	f.tp.UpdateSQL = nil
	if err := f.load(); !errors.Is(err, ErrWAPBookReTopPending) || len(f.caught) != 0 {
		t.Fatal("storage pending", err, f.caught)
	}
	f = newBookReFixture(t, "top")
	f.values["action"] = legacy.TextFromString("GOMOD")
	if err := f.load(); err != nil || f.writes != 0 || slices.Contains(f.events, "clear") {
		t.Fatal(err, f.events)
	}
}

func TestWAPBookReDelOriginalOrderRawSQLAndFiles(t *testing.T) {
	f := newBookReFixture(t, "del")
	f.swapMain = true
	if err := f.load(); err != nil || f.writes != 6 || !textEqual(f.d.INFO, "OK") || f.d.Reply != f.reply {
		t.Fatal(err, f.events, f.writes)
	}
	if !textEqual(f.where, " siteid=1000 and book_type ='bbsre' and book_id=71") || !textEqual(f.files, "a.jpg||") || !textEqual(f.fileURL, "full?go=go") {
		t.Fatal(f.where, f.files, f.fileURL)
	}
	want := []legacy.Text{
		legacy.TextFromString("delete from wap2_attachment where siteid=1000 and book_type ='bbsre' and book_id=71"),
		legacy.TextFromString("update wap_bbs set book_re=book_re-1 where id=17"),
		legacy.TextFromString("update [user] set money=money -0,expR=expR-0  where siteid=1000 and userid=23"),
		legacy.TextFromString("insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,42,'base'&','\u60a8\u7684\u4e00\u6761\u56de\u590d\u5220\u9664\uff0c\u6263\u9664:0\u4e2a\u5e01\uff0c\u6263\u9664:0\u4e2a\u7ecf\u9a8c','[br]\u5220\u9664\u65f6\u95f4\uff1a2026/11/2 08:09:10[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid=1000&amp;classid=18&amp;id= +17 &amp;sid=[sid]]\u70b9\u51fb\u6b64\u67e5\u770b[/url]',23,0)"),
		legacy.TextFromString("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(1000,42,'base'&',0,'\u7528\u6237ID:42\u5220\u9664\u7528\u6237ID:23\u53d1\u8868\u7684ID= +71 \u56de\u590d:old'content[SId]','ip'&')"),
	}
	if !reflect.DeepEqual(f.sql, want) || !reflect.DeepEqual(f.owners, []any{f.main, f.next, f.next, f.next, f.next}) {
		t.Fatal("independent raw Main SQL", f.sql, f.owners)
	}
	if !reflect.DeepEqual(f.events, []string{"class:typePath", "request:action", "request:id", "request:reid", "request:page", "request:lpage", "request:ot", "request:sub", "url", "login", "new-bbs", "topic", "topic:reShow", "new-reply", "reply", "class:adminusername", "manager-action", "clear", "new-attachment", "attachments", "url", "files", "sql:1", "delete-reply", "sql:2", "site:moneyregular", "money", "site:lvlRegular", "exp", "sql:3", "now", "date", "sql:4", "sql:5"}) {
		t.Fatal(f.events)
	}
	for _, list := range []*WAPAttachmentList{nil, {Rows: []*WAPAttachmentModel{}}} {
		f := newBookReFixture(t, "del")
		f.attachments = list
		if err := f.load(); err != nil || f.writes != 6 || f.files == nil || len(f.files) != 0 {
			t.Fatal("empty list still DeleteFile then DML", err, f.events)
		}
	}
}

func TestWAPBookReDelPunishmentBranchesAndReturningGates(t *testing.T) {
	for _, self := range []bool{false, true} {
		for _, sub := range []legacy.Text{legacy.TextFromString("0"), legacy.TextFromString("2"), legacy.TextFromString("1"), nil} {
			f := newBookReFixture(t, "del")
			f.values["sub"] = sub
			if self {
				f.base.UserID = legacy.TextFromString("23")
			}
			if err := f.load(); err != nil || f.writes != 6 {
				t.Fatal(err, f.events)
			}
			money, exp := 3, 4
			if self || textEqual(sub, "2") {
				money *= 2
				exp *= 2
			} else if textEqual(sub, "0") {
				money = 0
				exp = 0
			}
			if !strings.Contains(f.sql[2].String(), fmt.Sprintf("money=money -%d,expR=expR-%d", money, exp)) {
				t.Fatal(f.sql[2])
			}
			if self {
				if len(f.tips) != 1 || !strings.Contains(f.tips[0][0].String(), "\u5173\u95ed") || !slices.Contains(f.events, "manager-bool") || slices.Contains(f.events, "manager-action") || !strings.Contains(f.sql[3].String(), "\u81ea\u5df1\u5220\u9664\u81ea\u5df1") {
					t.Fatal("self closed tip returns, double penalty", f.events, f.sql)
				}
			} else if slices.Contains(f.events, "manager-bool") || len(f.tips) != 0 {
				t.Fatal(f.events, f.tips)
			}
		}
	}
	f := newBookReFixture(t, "del")
	f.base.UserID = legacy.TextFromString("23")
	f.managerAllowed = true
	if err := f.load(); err != nil || slices.Contains(f.events, "default26") || len(f.tips) != 0 {
		t.Fatal("self manager skips closed setting", err, f.events)
	}
	for _, allow := range []bool{false, true} {
		f := newBookReFixture(t, "del")
		f.topic.ReShow = 1
		f.checkAllowed = allow
		if err := f.load(); err != nil || f.writes != 6 || len(f.tips) != map[bool]int{false: 1, true: 0}[allow] {
			t.Fatal("daily签到 exact level gate tip return", err, f.events)
		}
	}
	f = newBookReFixture(t, "del")
	f.topic = nil
	if err := f.load(); err != nil || len(f.tips) != 1 || f.writes != 6 {
		t.Fatal("missing topic tip rejoins reply lookup", err, f.events)
	}
	f = newBookReFixture(t, "del")
	f.reply = nil
	if err := f.load(); err != legacy.ErrCLRNullString || len(f.tips) != 1 || len(f.caught) != 0 || slices.Contains(f.events, "clear") {
		t.Fatal("missing reply then live author null outside try", err, f.events)
	}
	f = newBookReFixture(t, "del")
	f.values["action"] = legacy.TextFromString("GODEL")
	if err := f.load(); err != nil || f.writes != 0 || slices.Contains(f.events, "clear") {
		t.Fatal(err, f.events)
	}
}

func TestWAPBookReDelPartialFailureScope(t *testing.T) {
	for _, fail := range []string{"login", "topic", "reply", "manager-action", "clear", "attachments", "files", "sql:1", "delete-reply", "sql:2", "money", "exp", "sql:3", "now", "sql:4", "sql:5"} {
		f := newBookReFixture(t, "del")
		f.fail = fail
		err := f.load()
		outside := fail == "login" || fail == "topic" || fail == "reply" || fail == "manager-action"
		if outside {
			if err != f.stop || len(f.caught) != 0 {
				t.Fatal("outside try", fail, err, f.events)
			}
		} else if err != nil || len(f.caught) != 1 || f.caught[0] != f.stop || !textEqual(f.d.ERROR, "raw-exception") {
			t.Fatal("inside try", fail, err, f.caught)
		}
		want := map[string]int{"sql:1": 0, "delete-reply": 1, "sql:2": 2, "money": 3, "exp": 3, "sql:3": 3, "now": 4, "sql:4": 4, "sql:5": 5}[fail]
		if f.writes != want || !textEqual(f.d.INFO, "") {
			t.Fatal("partial commits no rollback", fail, f.writes, want, f.d.INFO)
		}
	}
	f := newBookReFixture(t, "del")
	f.dp.DeleteFile = nil
	f.dp.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("pending should escape"); return nil, nil }
	if err := f.load(); !errors.Is(err, ErrWAPBookReDelPending) || f.writes != 0 {
		t.Fatal("files capability pending before DML", err, f.events)
	}
	f = newBookReFixture(t, "del")
	f.values["reid"] = nil
	f.dp.GetReplyModel = nil
	if err := f.load(); err != legacy.ErrCLRInt64ArgumentNull || len(f.caught) != 0 {
		t.Fatal("outer reid parse before missing GetModel", err, f.caught)
	}
}

func TestWAPBookReIndependentLifecycles(t *testing.T) {
	f := newBookReFixture(t, "del")
	if err := LoadWAPBookReDel(f.d, WAPHomepageSteps{}, f.dp); !errors.Is(err, ErrWAPBootstrapPending) || len(f.events) != 0 {
		t.Fatal(err, f.events)
	}
	f = newBookReFixture(t, "mod")
	if err := LoadWAPBookReMod(f.m, WAPHomepageSteps{}, f.mp); !errors.Is(err, ErrWAPBootstrapPending) || len(f.events) != 0 {
		t.Fatal(err, f.events)
	}
	f = newBookReFixture(t, "top")
	if err := LoadWAPBookReTop(f.u, WAPHomepageSteps{}, f.tp); !errors.Is(err, ErrWAPBootstrapPending) || len(f.events) != 0 {
		t.Fatal(err, f.events)
	}
	if LoadWAPBookReDelPage(nil, WAPBookReDelPageSteps{}) != legacy.ErrCLRNullString || LoadWAPBookReModPage(&WAPBookReModState{}, WAPBookReModPageSteps{}) != legacy.ErrCLRNullString || LoadWAPBookReTopPage(&WAPBookReTopState{WAPLoadBodyState: &WAPLoadBodyState{}}, WAPBookReTopPageSteps{}) != legacy.ErrCLRNullString {
		t.Fatal("invalid state")
	}
}

func TestWAPBookReSavedReceiverLiveLookupAndObjectDateOrder(t *testing.T) {
	x := legacy.TextFromString
	f := newBookReFixture(t, "mod")
	f.mp.NewReplyBLL = func(instance legacy.Text) (any, error) {
		if !textEqual(instance, "saved") {
			t.Fatal(instance)
		}
		f.m.ReID = x("72")
		return f.rbll, nil
	}
	f.mp.GetReplyModel = func(owner any, id int64) (*WAPBBSReplyModel, error) {
		if owner != f.rbll || id != 72 {
			t.Fatal("live reid after saved BLL constructor", owner, id)
		}
		return f.reply, nil
	}
	if err := f.load(); err != nil {
		t.Fatal(err)
	}
	f = newBookReFixture(t, "del")
	f.dp.UpdateSQL = func(owner any, query legacy.Text) error {
		f.owners = append(f.owners, owner)
		f.sql = append(f.sql, query)
		return nil
	}
	f.dp.Now = func() (legacy.CLRDateTimeValue, error) {
		f.base.BLL = f.next
		f.base.SiteID, f.base.ClassID, f.base.UserID, f.base.Nickname = x("2000"), x("99"), x("84"), x("after-now")
		return legacy.CLRDateTimeValue{Ticks: 17}, nil
	}
	f.dp.FormatGeneral = func(legacy.CLRDateTimeValue) (legacy.Text, error) {
		f.base.ClassID = x("999")
		f.reply.UserID = 85
		return x("DATE"), nil
	}
	if err := f.load(); err != nil || !reflect.DeepEqual(f.owners, []any{f.main, f.main, f.main, f.main, f.next}) {
		t.Fatal("each Main receiver before its own expression", err, f.owners)
	}
	message, log := f.sql[3].String(), f.sql[4].String()
	if !strings.HasPrefix(message, "insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,42,'base'&'") || !strings.Contains(message, "DATE[br]\u8bba\u575b\u4e3b\u9898:[url=/bbs/book_view.aspx?siteid=2000&amp;classid=99&amp;id= +17 ") || !strings.HasSuffix(message, "[/url]',23,0)") || !strings.Contains(log, "values(2000,84,'after-now'") || !strings.Contains(log, "\u5220\u9664\u7528\u6237ID:85") {
		t.Fatal("object[] captures remaining args before DateTime.ToString; next SQL reads live state", message, log)
	}
}

func TestWAPBookReInnerPendingClassifiersAndMissingModel(t *testing.T) {
	marker := errors.New("adapter pending")
	for _, kind := range []string{"del", "mod", "top"} {
		f := newBookReFixture(t, kind)
		classify := func(err error) bool { return errors.Is(err, marker) }
		switch kind {
		case "del":
			f.dp.IsPending = classify
			f.dp.DeleteFile = func(legacy.Text, legacy.Text, legacy.Text) error { return marker }
		case "mod":
			f.mp.IsPending = classify
			f.mp.ApplicationSet = func(legacy.Text, any) error { return marker }
		case "top":
			f.tp.IsPending = classify
			f.tp.ClearCache = func(legacy.Text) error { return marker }
		}
		if err := f.load(); err != marker || len(f.caught) != 0 || !textEqual(f.errorText(), "") {
			t.Fatal("pending cannot be serialized as a native exception", kind, err, f.caught)
		}
		if kind != "del" && !textEqual(f.info(), "OK") {
			t.Fatal("original success prefix survives later pending", kind, f.info())
		}
	}
	f := newBookReFixture(t, "mod")
	f.reply = nil
	if err := f.load(); err != nil || len(f.caught) != 1 || f.caught[0] != legacy.ErrCLRNullString || !textEqual(f.m.INFO, "") {
		t.Fatal("Mod's loaded null model fails only at setter inside try", err, f.caught)
	}
}

func TestWAPBookReManagerActionOriginalTwoMembershipsAndPassword(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("manager")
	for _, adminHit := range []bool{false, true} {
		for _, levelHit := range []bool{false, true} {
			s := newWAPBaseState()
			s.UserID = x("42")
			u := NewWAPUserModel()
			u.ManagerLevel = x("02")
			s.User = u
			var events []string
			calls := 0
			p := WAPIsCheckManagerActionSteps{IsLogin: func(id, back legacy.Text) error {
				events = append(events, "login")
				if !textEqual(id, "42") || !textEqual(back, "back") {
					t.Fatal(id, back)
				}
				return nil
			}, UserText: func(user any, n string) (legacy.Text, error) {
				events = append(events, "level")
				if user != u || n != "managerlvl" {
					t.Fatal(user, n)
				}
				return x("02"), nil
			}, IndexOf: func(a, b legacy.Text) (int, error) {
				events = append(events, "index")
				calls++
				if calls == 1 {
					if !textEqual(a, "|admins|") || !textEqual(b, "|42|") {
						t.Fatal(a, b)
					}
					if adminHit {
						return 1, nil
					}
				} else {
					if !textEqual(a, "||00|01|03|04||") || !textEqual(b, "|02|") {
						t.Fatal(a, b)
					}
					if levelHit {
						return 1, nil
					}
				}
				return -1, nil
			}, Lang: func(v legacy.Text) (legacy.Text, error) { events = append(events, "lang"); return x("denied"), nil }, ShowTip: func(v, back legacy.Text) error { events = append(events, "tip"); return nil }, NeedPassWordToAdmin: func() error { events = append(events, "password"); return stop }}
			if err := RequireWAPIsCheckManager(s, x("|00|01|03|04|"), x("admins"), x("back"), p); err != stop {
				t.Fatal(err)
			}
			want := []string{"login", "index", "level", "index"}
			if !adminHit && !levelHit {
				want = append(want, "lang", "tip")
			}
			want = append(want, "password")
			if !reflect.DeepEqual(events, want) {
				t.Fatal(events, want)
			}
		}
	}
}

func TestWAPBookReManagerBooleanExactAllowCodes(t *testing.T) {
	x := legacy.TextFromString
	for _, allow := range []string{"00", "01", "02", "03", "04", "|00|01|03|04|", ""} {
		for _, level := range []string{"00", "01", "02", "03", "04"} {
			for _, bbs := range []bool{false, true} {
				var reads []string
				s := newWAPBaseState()
				s.UserID = x("42")
				u := NewWAPUserModel()
				u.ManagerLevel = x(level)
				s.User = u
				p := WAPInputManagerFromState(s, WAPInputManagerSteps{IndexOf: func(a, b legacy.Text) (int, error) { reads = append(reads, "index"); return -1, nil }, RequestURL: func() (legacy.Text, error) {
					reads = append(reads, "url")
					if bbs {
						return x("/BBS/Book_re_del.aspx"), nil
					}
					return x("/admin/"), nil
				}, Lower: legacy.CLRLowerZhCN, StartsWith: func(v, q legacy.Text) (bool, error) { return strings.HasPrefix(v.String(), q.String()), nil }})
				got, err := CheckWAPManagerLevel(x(allow), x("admins"), p)
				want := false
				switch allow {
				case "00":
					want = level == "00"
				case "01":
					want = level == "00" || level == "01"
				case "03":
					want = level == "00" || level == "01" || level == "03"
				case "04":
					want = level == "00" || level == "01" || level == "03" || level == "04" && bbs
				}
				if err != nil || got != want {
					t.Fatal(allow, level, bbs, got, err)
				}
				if slices.Contains(reads, "url") != (allow == "04" && level == "04") {
					t.Fatal("URL only exact manager04", reads)
				}
			}
		}
	}
	if got, err := CheckWAPManagerLevel(x("unknown"), nil, WAPInputManagerSteps{UserID: func() (legacy.Text, error) { return x("0"), nil }}); got || err != nil {
		t.Fatal("guest before missing index", got, err)
	}
	if got, err := CheckWAPManagerLevel(x("unknown"), nil, WAPInputManagerSteps{UserID: func() (legacy.Text, error) { return x("42"), nil }, IndexOf: func(legacy.Text, legacy.Text) (int, error) { return 0, nil }}); !got || err != nil {
		t.Fatal("admin before unknown level and User", got, err)
	}
}
