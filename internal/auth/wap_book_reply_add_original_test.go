package auth

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

const replyAddRawSHA = "279E74DDB9FF03B530F6B635858AB20E88C989CC935140D31B33BB4DC4A4BF23"

type replyAddInput struct {
	Name                                                                                                        string
	Content, Face, Reply, ClassID, UserID, ID, SiteID, Nickname, Send, NeedPW, IP, Daily                        *string
	Min, Closed, Guest, First, Version, Money, Expr, Rule, Pub                                                  *string
	Count, ReShow, Free, Left, IsDown, IsLock, IsCheck, SiteCheck, AllMoney, LockValue, AddResult, UpdateResult int64
	Waiting, DailyOK, BookNull, ClassNull, SiteNull, UserNull, SessionNull                                      bool
	Today                                                                                                       []bool
	SessionKind                                                                                                 string
	SessionText                                                                                                 *string
	Fail, FailN, Mutate                                                                                         int
	FailAfter                                                                                                   bool
	Target, Property                                                                                            string
	Text                                                                                                        *string
	Number                                                                                                      int64
	Expected, Info                                                                                              string
	Escaped                                                                                                     bool
}
type replyAddValue struct {
	Kind, Number, Type, Identity, Ticks string
	DateKind                            string `json:"date_kind"`
	Units                               legacy.Text
	Boolean                             bool
	Bits                                []int32
	Items                               []replyAddValue
}
type replyAddPair struct {
	Name  string
	Value replyAddValue
}
type replyAddModelRef struct {
	Identity *string
	Snapshot int
}
type replyAddModelSnapshot struct {
	Identity   string
	Properties []replyAddPair
}
type replyAddWrite struct {
	Kind          string
	Receiver, SQL replyAddValue
	Model         replyAddModelRef
}
type replyAddState struct {
	Fields, Inputs                  []replyAddPair
	Column, Site, User, Book, Reply replyAddModelRef
	Session                         struct {
		Identity *string
		Content  *replyAddValue
	}
	SecondSession struct {
		Identity *string
		Content  *replyAddValue
	} `json:"second_session"`
	Clocks, Visits, Adds, Updates int
	Writes                        []replyAddWrite
}
type replyAddEvent struct {
	Phase, Name string
	Offset      int
	Args        []replyAddValue
	Value       replyAddValue
	State       replyAddState
}
type replyAddCase struct {
	Name            string
	Input           replyAddInput
	Before, State   replyAddState
	Caught, Escaped *string
	Events          []replyAddEvent
	ModelSnapshots  []replyAddModelSnapshot `json:"model_snapshots"`
}

func TestWAPBookReplyAddOriginal(t *testing.T) {
	culture := testRuntimeWAPCulture(t)
	raw := replyCacheFrozenRaw(t, "testdata/csharp_wap_book_reply_add_v1.json.gz", replyAddRawSHA)
	var fixture struct {
		Version int
		Website string `json:"website_sha256"`
		Class   string `json:"class_sha256"`
		Audit   struct {
			Count    int      `json:"original_instruction_count"`
			Retained int      `json:"retained_original_nodes"`
			SHA      string   `json:"original_il_sha256_utf8"`
			IL       []string `json:"original_il"`
			Handlers []struct {
				Kind         string
				TryStart     int `json:"try_start"`
				TryEnd       int `json:"try_end"`
				HandlerStart int `json:"handler_start"`
				HandlerEnd   int `json:"handler_end"`
			} `json:"original_handlers"`
		}
		Cases []replyAddCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	a := fixture.Audit
	if fixture.Version != 1 || len(fixture.Cases) != 150 || fixture.Website != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.Class != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || a.Count != 1874 || a.Retained != 1874 || len(a.IL) != 1874 || a.SHA != "FB38F7D7A520057D4B5CF4C555C07BB18BC3781ABAEBA0658861FD4554D69366" || fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(a.IL, "\n")))) != a.SHA || len(a.Handlers) != 1 {
		t.Fatal("entire original Book_Re.add identity differs")
	}
	h := a.Handlers[0]
	if h.Kind != "Catch" || h.TryStart != 0x61 || h.TryEnd != 0x18ae || h.HandlerStart != 0x18ae || h.HandlerEnd != 0x18c9 {
		t.Fatal("original add EH differs")
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) { replayReplyAddOriginal(t, c, culture.IndexOf) })
	}
}

func replayReplyAddOriginal(t *testing.T, c replyAddCase, indexOf WAPCultureIndexOf) {
	t.Helper()
	in := c.Input
	text := func(s *string) legacy.Text {
		if s == nil {
			return nil
		}
		return legacy.TextFromString(*s)
	}
	str := legacy.TextFromString
	s := &WAPBookReplyState{WAPLoadBodyState: newWAPBaseState()}
	initial := func(n string) legacy.Text { return str("initial:" + n) }
	s.InstanceName, s.Action, s.LinkURL, s.Condition, s.ERROR, s.INFO = str("instance-A"), initial("action"), initial("linkURL"), initial("condition"), str(""), str("initial")
	s.ID, s.LPage, s.OT, s.ReplyShowInfo = text(in.ID), str("7"), str("0"), initial("reShowInfo")
	s.GetMoney, s.GetExpr, s.Reply = initial("getmoney"), initial("getexpr"), initial("reply")
	s.CheckBBSReCount, s.CheckIPTime, s.NeedPasswordFlag, s.ContentMax, s.SendMsg = text(in.Daily), text(in.IP), text(in.NeedPW), initial("contentmax"), text(in.Send)
	s.AllMoney = in.AllMoney
	s.SiteID, s.ClassID, s.UserID, s.Nickname, s.SID, s.HTTPStart, s.Ver, s.Lang = text(in.SiteID), text(in.ClassID), text(in.UserID), text(in.Nickname), str("fixture-sid"), str("/fixture/"), str("1"), str("zh-CN")
	s.Class = NewWAPClassModel()
	s.Class.ParentID = 42
	parts := make([]string, 30)
	for i := range parts {
		parts[i] = "0"
	}
	parts[3], parts[9], parts[12], parts[26] = text(in.Closed).String(), text(in.First).String(), text(in.Guest).String(), text(in.Min).String()
	s.Class.SmallImg = str(strings.Join(parts, "|"))
	site, user := NewWAPUserModel(), NewWAPUserModel()
	v := make([]string, 20)
	for i := range v {
		v[i] = "0"
	}
	v[15] = text(in.Version).String()
	site.Version = str(strings.Join(v, "|"))
	site.MoneyRegular = concatWAPGateText(str("0|"), text(in.Money))
	site.LvlRegular = concatWAPGateText(str("0|"), text(in.Expr))
	site.IsCheck = in.SiteCheck
	user.UserID = 23
	user.RegTime = time.Date(2026, 1, 2, 3, 0, 0, 0, legacy.Shanghai())
	s.Site, s.User = site, user
	s.Book = &WAPBBSModel{ID: 101, BookClassID: 42, BookTitle: str("fixture-title"), BookPub: text(in.Pub), BookRe: in.Count, ReShow: in.ReShow, FreeMoney: in.Free, FreeLeftMoney: in.Left, FreeRule: text(in.Rule), IsDown: in.IsDown, IsLock: in.IsLock, IsCheck: in.IsCheck}
	if in.ClassNull {
		s.Class = nil
	}
	if in.SiteNull {
		s.Site = (*WAPUserModel)(nil)
	}
	if in.UserNull {
		s.User = (*WAPUserModel)(nil)
	}
	if in.BookNull {
		s.Book = nil
	}
	type ref struct{ Name string }
	main, secondMain, bll := &ref{"main-bll"}, &ref{"second-main-bll"}, &ref{"reply-bll"}
	s.BLL = main
	type sessionRef struct {
		Name    string
		Content any
	}
	session := &sessionRef{Name: "session"}
	secondSession := &sessionRef{Name: "second-session"}
	if in.SessionKind == "text" {
		session.Content = text(in.SessionText)
	} else if in.SessionKind == "number" {
		session.Content = int64(1)
	}
	if in.SessionNull {
		session = nil
	}
	var reply *WAPBBSReplyModel
	clocks, visits, adds, updates, todayReads := 0, 0, 0, 0, 0
	writes := []replyAddWrite{}
	tokens := map[any]string{s: "page", main: "main-bll", secondMain: "second-main-bll", bll: "reply-bll", secondSession: "second-session"}
	register := func(v any, n string) {
		if !wapNullModelReference(v) {
			tokens[v] = n
		}
	}
	register(s.Class, "column")
	register(s.Site, "site")
	register(s.User, "user")
	register(s.Book, "book")
	register(session, "session")
	replyToken := "reply"
	if c.State.Reply.Identity != nil {
		replyToken = *c.State.Reply.Identity
	}
	var value func(any) replyAddValue
	value = func(v any) replyAddValue {
		rv := reflect.ValueOf(v)
		if v == nil || (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map || rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) && rv.IsNil() {
			return replyAddValue{Kind: "null"}
		}
		switch x := v.(type) {
		case legacy.Text:
			return replyAddValue{Kind: "text", Units: x}
		case string:
			return replyAddValue{Kind: "text", Units: str(x)}
		case int64:
			return replyAddValue{Kind: "number", Number: fmt.Sprint(x), Type: "System.Int64"}
		case int32:
			return replyAddValue{Kind: "number", Number: fmt.Sprint(x), Type: "System.Int32"}
		case int:
			return replyAddValue{Kind: "number", Number: fmt.Sprint(x), Type: "System.Int32"}
		case bool:
			return replyAddValue{Kind: "bool", Boolean: x}
		case legacy.CLRDateTimeValue:
			return replyAddValue{Kind: "date", Ticks: fmt.Sprint(x.Ticks), DateKind: []string{"Unspecified", "Utc", "Local"}[x.Kind]}
		case time.Time:
			d, e := legacy.CLRBusinessDateTime(x, 0)
			if e != nil {
				t.Fatal(e)
			}
			return value(d)
		case legacy.Decimal:
			if x.String() != "0" {
				t.Fatal("unexpected nonzero Decimal fixture")
			}
			return replyAddValue{Kind: "decimal", Bits: []int32{0, 0, 0, 0}}
		}
		if n, ok := tokens[v]; ok {
			return replyAddValue{Kind: "reference", Identity: n}
		}
		t.Fatalf("unmapped original add value %T", v)
		return replyAddValue{}
	}
	assertValue := func(label string, want replyAddValue, actual any) {
		if want.Type == "System.Char" {
			if x, ok := actual.(uint16); !ok || x != '|' {
				t.Fatalf("%s char differs", label)
			}
			return
		}
		got := value(actual)
		want.Type = ""
		got.Type = ""
		if !reflect.DeepEqual(want, got) {
			t.Fatalf("%s value differs: original=%+v Go=%+v", label, want, got)
		}
	}
	modelValues := func(m any) map[string]any {
		out := map[string]any{}
		if wapNullModelReference(m) {
			return out
		}
		if r, ok := m.(*WAPBBSReplyModel); ok {
			return map[string]any{"id": r.ID, "userid": r.UserID, "classid": r.ClassID, "bookid": r.BookID, "devid": r.DevID, "nickname": r.Nickname, "content": r.Content, "redate": r.ReDate, "book_top": r.BookTop, "myGetMoney": r.MyGetMoney, "isdown": r.IsDown, "ischeck": r.IsCheck, "reply": r.Reply, "HangBiaoShi": r.HangBiaoShi}
		}
		rv := reflect.ValueOf(m).Elem()
		rt := rv.Type()
		for i := 0; i < rv.NumField(); i++ {
			n := rt.Field(i).Tag.Get("legacy")
			if n == "" {
				n = rt.Field(i).Tag.Get("json")
			}
			if n != "" {
				out[n] = rv.Field(i).Interface()
			}
		}
		return out
	}
	assertModel := func(label string, want replyAddModelRef, m any) {
		if want.Identity == nil {
			if !wapNullModelReference(m) {
				t.Fatalf("%s model should be null", label)
			}
			return
		}
		if wapNullModelReference(m) || tokens[m] != *want.Identity {
			t.Fatalf("%s model identity differs", label)
		}
		if want.Snapshot < 0 || want.Snapshot >= len(c.ModelSnapshots) {
			t.Fatal("snapshot reference out of range")
		}
		snap := c.ModelSnapshots[want.Snapshot]
		if snap.Identity != *want.Identity {
			t.Fatal("model snapshot identity differs")
		}
		props := modelValues(m)
		if len(props) != len(snap.Properties) {
			t.Fatalf("%s complete property count: %d != %d", label, len(props), len(snap.Properties))
		}
		for _, p := range snap.Properties {
			v, ok := props[p.Name]
			if !ok {
				t.Fatalf("%s missing original property %s", label, p.Name)
			}
			assertValue(label+"."+p.Name, p.Value, v)
		}
	}
	fields := func() map[string]any {
		return map[string]any{"a": s.InstanceName, "action": s.Action, "linkURL": s.LinkURL, "condition": s.Condition, "ERROR": s.ERROR, "INFO": s.INFO, "id": s.ID, "lpage": s.LPage, "ot": s.OT, "facelist": s.Faces, "facelistImg": s.FaceImages, "reShowInfo": s.ReplyShowInfo, "listVo": s.ReplyList, "listVoTop": s.ReplyListTop, "bookVo": s.Book, "bbsbll": s.BBSBLL, "strhtml": s.HTML, "kk": s.K, "index": s.Index, "total": s.Total, "pageSize": s.PageSize, "CurrentPage": s.CurrentPage, "getmoney": s.GetMoney, "getexpr": s.GetExpr, "getTodayMoney": s.GetTodayMoney, "allMoney": s.AllMoney, "reply": s.Reply, "KL_CheckBBSreCount": s.CheckBBSReCount, "KL_CheckIPTime": s.CheckIPTime, "needpwFlag": s.NeedPasswordFlag, "contentmax": s.ContentMax, "sendmsg": s.SendMsg, "siteid": s.SiteID, "classid": s.ClassID, "userid": s.UserID, "nickname": s.Nickname, "sid": s.SID, "http_start": s.HTTPStart, "ver": s.Ver, "lang": s.Lang, "MainBll": s.BLL}
	}
	assertState := func(label string, want replyAddState) {
		f := fields()
		for _, p := range append(slices.Clone(want.Fields), want.Inputs...) {
			assertValue(label+"."+p.Name, p.Value, f[p.Name])
		}
		assertModel(label+".column", want.Column, s.Class)
		assertModel(label+".site", want.Site, s.Site)
		assertModel(label+".user", want.User, s.User)
		assertModel(label+".book", want.Book, s.Book)
		assertModel(label+".reply", want.Reply, reply)
		if want.Clocks != clocks || want.Visits != visits || want.Adds != adds || want.Updates != updates {
			t.Fatalf("%s side-effect counts differ original=%d/%d/%d/%d Go=%d/%d/%d/%d", label, want.Clocks, want.Visits, want.Adds, want.Updates, clocks, visits, adds, updates)
		}
		if want.Session.Identity == nil {
			if session != nil {
				t.Fatal("expected null Session")
			}
		} else {
			if session == nil || session.Name != *want.Session.Identity {
				t.Fatal("live Session identity differs")
			}
			assertValue(label+".Session.content", *want.Session.Content, session.Content)
		}
		assertValue(label+".secondSession.content", *want.SecondSession.Content, secondSession.Content)
		if len(want.Writes) != len(writes) {
			t.Fatalf("%s partial write count %d != %d", label, len(want.Writes), len(writes))
		}
		for i, w := range want.Writes {
			g := writes[i]
			if w.Kind != g.Kind || w.Receiver.Identity != g.Receiver.Identity || !reflect.DeepEqual(w.SQL, g.SQL) {
				t.Fatalf("%s write[%d] differs: original=%+v Go=%+v", label, i, w, g)
			}
			if w.Kind == "add" {
				assertModel(label+".written-reply", w.Model, reply)
			}
		}
	}
	mutate := func() {
		var m any
		switch in.Target {
		case "book":
			m = s.Book
		case "site":
			m = s.Site
		case "user":
			m = s.User
		case "column":
			m = s.Class
		case "main":
			s.BLL = secondMain
			return
		case "session":
			session = secondSession
			return
		case "page":
			switch in.Property {
			case "userid":
				s.UserID = text(in.Text)
			}
			return
		}
		if wapNullModelReference(m) {
			t.Fatal("null mutation target")
		}
		rv := reflect.ValueOf(m).Elem()
		rt := rv.Type()
		for i := 0; i < rv.NumField(); i++ {
			n := rt.Field(i).Tag.Get("legacy")
			if n == "" {
				n = rt.Field(i).Tag.Get("json")
			}
			if n == in.Property {
				if rv.Field(i).Type() == reflect.TypeFor[legacy.Text]() {
					rv.Field(i).Set(reflect.ValueOf(text(in.Text)))
				} else {
					rv.Field(i).SetInt(in.Number)
				}
				return
			}
		}
		t.Fatal("unknown mutation property " + in.Property)
	}
	var expected []replyAddEvent
	for _, e := range c.Events {
		if strings.HasPrefix(e.Name, "System.String::Concat") || e.Offset == 0x18b4 {
			continue
		}
		expected = append(expected, e)
	}
	pos := 0
	occurrences := map[string]int{}
	controlled := errors.New("controlled original add failure")
	classify := func(e error) string {
		if errors.Is(e, controlled) {
			return "System.InvalidOperationException"
		}
		return viewContentErrorType(e)
	}
	steps := WAPBookReplyAddSteps{
		RequestValue: func(n legacy.Text) (legacy.Text, error) {
			switch n.String() {
			case "content":
				return text(in.Content), nil
			case "face":
				return text(in.Face), nil
			case "reply":
				return text(in.Reply), nil
			}
			return str("ignored-backurl"), nil
		},
		IndexOf: indexOf,
		Now: func() (legacy.CLRDateTimeValue, error) {
			d, e := legacy.CLRBusinessDateTime(time.Date(2026, 1, 2, 3, 4, 5+clocks, 0, legacy.Shanghai()), 2)
			clocks++
			return d, e
		},
		Session: func() (any, error) { return session, nil }, SessionGet: func(s any, _ legacy.Text) (any, error) { return s.(*sessionRef).Content, nil }, SessionSet: func(s any, _ legacy.Text, v legacy.Text) error { s.(*sessionRef).Content = v; return nil },
		ShowTip: func(legacy.Text, legacy.Text) error { return nil }, NeedPassword: func() error { return nil }, IsLogin: func(legacy.Text, legacy.Text) error { return nil },
		IPTime: func(int64) (bool, error) { return in.Waiting, nil }, DailyCount: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) (bool, error) { return in.DailyOK, nil }, LockUser: func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { return in.LockValue, nil }, HasReplyToday: func(legacy.Text, legacy.Text, legacy.Text) (bool, error) {
			v := in.Today[min(todayReads, len(in.Today)-1)]
			todayReads++
			return v, nil
		},
		NewModel: func() (*WAPBBSReplyModel, error) {
			reply = NewWAPBBSReplyModel()
			register(reply, replyToken)
			return reply, nil
		},
		NewReplyBLL: func(legacy.Text) (any, error) { return bll, nil }, Add: func(receiver any, m *WAPBBSReplyModel) (int64, error) {
			adds++
			writes = append(writes, replyAddWrite{Kind: "add", Receiver: value(receiver), Model: replyAddModelRef{Identity: &replyToken}})
			return in.AddResult, nil
		},
		UpdateSQL: func(receiver any, sql legacy.Text) (int64, error) {
			updates++
			writes = append(writes, replyAddWrite{Kind: "sql", Receiver: value(receiver), SQL: value(sql)})
			return in.UpdateResult, nil
		}, ClearCache: func(legacy.Text) error { return nil }, GetShowImg: func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return str("controlled-title"), nil }, Visit: func(legacy.Text) error { visits++; return nil }, ShowClass: func(*WAPBookReplyState) error { return nil }, ExceptionString: func(e error) (legacy.Text, error) { return str(classify(e)), nil }, ErrorToString: func(v legacy.Text) (legacy.Text, error) { return concatWAPGateText(str("controlled-error:"), v), nil },
	}
	steps.ConcatBoxes = func(v []any) (legacy.Text, error) {
		s, e := legacy.ConcatCLRVisitBoxesZhCN(v)
		if e == nil && in.Mutate == 0x04e4 && len(v) > 0 && strings.HasPrefix(v[0].(legacy.Text).String(), "update [wap_bbs]") {
			mutate()
		}
		return s, e
	}
	steps.Observe = func(e *WAPBookReplyEvent) error {
		if e.Stage == "parse" || e.Stage == "parse-completed" || e.Stage == "convert" || e.Stage == "convert-completed" || strings.HasPrefix(e.Stage, "index-of") || strings.HasPrefix(e.Stage, "lower") || strings.HasPrefix(e.Stage, "string-equals-object") {
			return nil
		}
		if pos >= len(expected) {
			t.Fatalf("unexpected Go event %+v", e)
		}
		want := expected[pos]
		phase := "call"
		if strings.HasSuffix(e.Stage, "-completed") {
			phase = "completed"
		} else if strings.HasPrefix(e.Stage, "store-") {
			phase = "store"
		} else if e.Stage == "outer-catch" {
			phase = "catch"
		}
		if want.Offset != e.Offset || want.Phase != phase {
			t.Fatalf("event[%d] original=%s/%04x/%s Go=%s/%04x/%s", pos, want.Phase, want.Offset, want.Name, phase, e.Offset, e.Stage)
		}
		if e.Stage == "getter" || e.Stage == "getter-completed" || e.Stage == "setter" || e.Stage == "setter-completed" {
			prefix := "::get_"
			if strings.HasPrefix(e.Stage, "setter") {
				prefix = "::set_"
			}
			_, property, found := strings.Cut(want.Name, prefix)
			if !found || e.Name != property {
				t.Fatalf("%04x original property %s != Go %s", e.Offset, property, e.Name)
			}
		}
		assertState(fmt.Sprintf("event[%d] %04x/%s", pos, e.Offset, phase), want.State)
		if phase == "call" {
			args := e.Args
			if e.Stage == "getter" {
				args = args[1:]
			}
			if strings.HasPrefix(want.Name, "KeLin.WebSite.PageWap::") || strings.HasPrefix(want.Name, "System.Web.UI.Page::") {
				if len(want.Args) > 0 {
					want.Args = want.Args[1:]
				}
			}
			if len(want.Args) != len(args) {
				t.Fatalf("%04x arguments %d != %d", e.Offset, len(want.Args), len(args))
			}
			for i, a := range want.Args {
				assertValue(fmt.Sprintf("%04x arg%d", e.Offset, i), a, args[i])
			}
		}
		if phase == "completed" && want.Value.Kind != "null" {
			assertValue(fmt.Sprintf("%04x result", e.Offset), want.Value, e.Value)
		}
		if phase == "store" {
			assertValue(fmt.Sprintf("%04x store", e.Offset), want.Value, e.Value)
		}
		pos++
		key := strconv.Itoa(e.Offset) + ":" + phase
		occurrences[key]++
		if in.Fail == e.Offset && in.FailAfter == (phase == "completed") && occurrences[key] == in.FailN {
			return controlled
		}
		if phase == "completed" && in.Mutate == e.Offset {
			mutate()
		}
		return nil
	}
	assertState("before", c.Before)
	err := LoadWAPBookReplyAdd(s, steps)
	if c.Escaped == nil {
		if err != nil {
			t.Fatal("unexpected escape", err)
		}
	} else if err == nil || classify(err) != *c.Escaped {
		t.Fatal("escaped exception differs", err)
	}
	if pos != len(expected) {
		t.Fatalf("trace ended at %d of %d", pos, len(expected))
	}
	assertState("final", c.State)
}
