package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func wapMessageSendTestConfig(name legacy.Text) (legacy.Text, error) {
	if textEqual(name, "InstanceName") {
		return legacy.TextFromString("kelin"), nil
	}
	return legacy.TextFromString("0"), nil
}

func wapMessageSendState(t *testing.T) *WAPMessageListAddState {
	t.Helper()
	s, err := NewWAPMessageListAddState(wapMessageSendTestConfig)
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID, s.ClassID = legacy.TextFromString("1000"), legacy.TextFromString("101"), legacy.TextFromString("7")
	s.Nickname = legacy.TextFromString("sender")
	s.User = &WAPUserModel{ManagerLevel: legacy.TextFromString("02"), Password: legacy.TextFromString("secret")}
	s.Site, s.Class = &WAPUserModel{}, &WAPClassModel{}
	s.Title, s.Content, s.ToUserIDListAll = legacy.TextFromString("title"), legacy.TextFromString("content"), legacy.TextFromString("202")
	return s
}

func wapMessageSendSteps() WAPMessageListAddPageSteps {
	return WAPMessageListAddPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			switch name.String() {
			case "touseridlist":
				return legacy.TextFromString("202"), nil
			case "title":
				return legacy.TextFromString("title"), nil
			}
			return legacy.Text{}, nil
		},
		QueryGet: func(legacy.Text) (legacy.Text, error) { return nil, nil },
		FormGet: func(name legacy.Text) (legacy.Text, error) {
			if textEqual(name, "content") {
				return legacy.TextFromString("form-content"), nil
			}
			return nil, nil
		},
		ToHtm:             func(v legacy.Text) (legacy.Text, error) { return v, nil },
		URLDecode:         func(v legacy.Text) (legacy.Text, error) { return v, nil },
		URLtoWAP:          func(v legacy.Text) (legacy.Text, error) { return v, nil },
		GetArrayString:    func(legacy.Text, uint16, int) (legacy.Text, error) { return legacy.TextFromString("0"), nil },
		ClassText:         func(*WAPClassModel, string) (legacy.Text, error) { return legacy.Text{}, nil },
		IsLogin:           func(legacy.Text, legacy.Text) error { return nil },
		IsUserManager:     func(legacy.Text, legacy.Text, legacy.Text) (bool, error) { return false, nil },
		IsClassAdmin:      func(legacy.Text, legacy.Text) (bool, error) { return false, nil },
		IsCheckIPTime:     func(int64) (bool, error) { return false, nil },
		IsLockUser:        func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { return -1, nil },
		NewMessageBLL:     func(legacy.Text) (any, error) { return &struct{}{}, nil },
		IsExistUser:       func(legacy.Text, legacy.Text) (bool, error) { return true, nil },
		IsExistNotFriends: func(legacy.Text, legacy.Text, legacy.Text) (bool, error) { return false, nil },
		Now:               func() (legacy.CLRDateTimeValue, error) { return legacy.CLRDateTimeValue{Ticks: 100}, nil },
		Add:               func(any, *WAPMessageRecord) (int64, error) { return 1, nil },
		Visit:             func(legacy.Text) error { return nil },
	}
}

func TestWAPMessageSendConstructorsOriginalConfigStores(t *testing.T) {
	var events []string
	s, err := newWAPMessageListAddState(&wapMessageListAddConstructorHooks{
		Config: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+name.String())
			return nil, nil
		},
		Store: func(s *WAPMessageListAddState, name string, value any) error {
			if s.WAPLoadBodyState != nil {
				t.Fatal("base initialized before derived fields")
			}
			events = append(events, name)
			return nil
		},
		Base: func(*WAPMessageListAddState) (*WAPLoadBodyState, error) {
			events = append(events, "base")
			return newWAPBaseState(), nil
		},
	})
	want := []string{"config:InstanceName", "a", "action", "page", "INFO", "ERROR", "touseridlist", "touseridlistall", "title", "content", "backurl", "types", "who", "id", "isadmin", "classadmin", "config:KL_SendMSGCount", "KL_SendMSGCount", "config:KL_CheckIPTime", "KL_CheckIPTime", "config:KL_SendMsgNeedPW", "KL_SendMsgNeedPW", "needpwFlag", "needpw", "base"}
	if err != nil || !reflect.DeepEqual(events, want) || s.KLSendMSGCount != nil || s.KLCheckIPTime != nil || s.KLSendMsgNeedPW != nil || s.NeedPW == nil {
		t.Fatal(events, s, err)
	}
	var fields []string
	d, err := newWAPMessageListDelState(&wapMessageListDelConstructorHooks{Config: wapMessageSendTestConfig, Store: func(s *WAPMessageListDelState, name string, v legacy.Text) error {
		if s.WAPLoadBodyState != nil {
			t.Fatal("del base initialized early")
		}
		fields = append(fields, name)
		return nil
	}})
	if err != nil || d.WAPLoadBodyState == nil || !reflect.DeepEqual(fields, []string{"a", "action", "linkURL", "condition", "ERROR", "key", "types", "id", "backurl", "INFO", "page"}) {
		t.Fatal(fields, d, err)
	}
}

func TestWAPMessageSendPageInputRolePasswordWhoOrder(t *testing.T) {
	s := wapMessageSendState(t)
	s.KLSendMsgNeedPW = legacy.TextFromString("1")
	p := wapMessageSendSteps()
	var events []string
	request, form := p.RequestValue, p.FormGet
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		events = append(events, "request:"+name.String())
		if textEqual(name, "who") {
			return legacy.TextFromString("admin"), nil
		}
		return request(name)
	}
	p.FormGet = func(name legacy.Text) (legacy.Text, error) {
		events = append(events, "form:"+name.String())
		return form(name)
	}
	p.ToHtm = func(v legacy.Text) (legacy.Text, error) {
		events = append(events, "tohtm")
		return legacy.TextFromString("converted"), nil
	}
	get := WAPUserModelAccessors().UserText
	p.UserText = func(m any, name string) (legacy.Text, error) {
		events = append(events, "user:"+name)
		return get(m, name)
	}
	p.GetArrayString = func(v legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
		events = append(events, "array")
		if delimiter != '|' || index != 31 {
			t.Fatal(delimiter, index)
		}
		return legacy.TextFromString("1"), nil
	}
	p.QueryGet = func(name legacy.Text) (legacy.Text, error) {
		events = append(events, "query:"+name.String())
		return nil, nil
	}
	p.URLDecode = func(v legacy.Text) (legacy.Text, error) { events = append(events, "decode"); return v, nil }
	p.URLtoWAP = func(v legacy.Text) (legacy.Text, error) { events = append(events, "wap"); return v, nil }
	p.IsLogin = func(id, back legacy.Text) error {
		events = append(events, "login")
		if !textEqual(back, "bbs/messagelist.aspx?siteid=1000&amp;classid=7&amp;types=0") {
			t.Fatal(back)
		}
		return nil
	}
	p.NeedPasswordToAdmin = func() error { events = append(events, "password"); return nil }
	p.ClassText = func(*WAPClassModel, string) (legacy.Text, error) {
		events = append(events, "class:adminusername")
		return legacy.Text{}, nil
	}
	p.IsUserManager = func(legacy.Text, legacy.Text, legacy.Text) (bool, error) {
		events = append(events, "manager")
		return false, nil
	}
	p.IsClassAdmin = func(legacy.Text, legacy.Text) (bool, error) { events = append(events, "classadmin"); return true, nil }
	p.GetAllAdmin = func(legacy.Text) (legacy.Text, error) {
		events = append(events, "alladmin")
		return legacy.TextFromString("202."), nil
	}
	if err := LoadWAPMessageListAddPage(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:action", "request:types", "request:who", "request:touseridlist", "request:title", "form:content", "tohtm", "request:id", "request:needpw", "user:Version", "array", "query:backurl", "form:backurl", "decode", "wap", "login", "password", "user:managerlvl", "class:adminusername", "manager", "classadmin", "alladmin", "password"}
	if !reflect.DeepEqual(events, want) || !textEqual(s.Content, "converted") || !textEqual(s.ToUserIDListAll, "202.") || !s.ClassAdmin {
		t.Fatal(events, s)
	}
}

func TestWAPMessageSendForwardIdOnlyBeforeActionAndOutsideCatch(t *testing.T) {
	s := wapMessageSendState(t)
	p := wapMessageSendSteps()
	request := p.RequestValue
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if textEqual(name, "id") {
			return legacy.TextFromString("99"), nil
		}
		return request(name)
	}
	owner := &struct{}{}
	p.NewMessageBLL = func(legacy.Text) (any, error) { return owner, nil }
	alloc := 0
	p.NewRecord = func() (*WAPMessageRecord, error) { alloc++; return NewWAPMessageRecord(), nil }
	p.GetModel = func(b any, id int64) (*WAPMessageRecord, error) {
		if b != owner || id != 99 || alloc != 1 {
			t.Fatal(b, id, alloc)
		}
		return &WAPMessageRecord{SiteID: 8888, UserID: 333, ToUserID: 444, Title: legacy.TextFromString("foreign title"), Content: legacy.Text{0xd800}}, nil
	}
	if err := LoadWAPMessageListAddPage(s, p); err != nil || !textEqual(s.Title, "foreign title") || !wapPersonalEditEqual(s.Content, legacy.Text{0xd800}) {
		t.Fatal(err, s)
	}
	failure := errors.New("forward failed")
	p.GetModel = func(any, int64) (*WAPMessageRecord, error) { return nil, failure }
	p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("forward outside try caught"); return nil, nil }
	if err := LoadWAPMessageListAddPage(s, p); !errors.Is(err, failure) || !textEqual(s.ERROR, "") {
		t.Fatal(err, s.ERROR)
	}
}

func TestWAPMessageSendValidationOrderAndOriginalStatuses(t *testing.T) {
	for _, status := range []string{"PWERROR", "NULL", "WAITING", "MAX1", "MAX", "LOCK"} {
		t.Run(status, func(t *testing.T) {
			s := wapMessageSendState(t)
			p := wapMessageSendSteps()
			p.NewMessageBLL = func(legacy.Text) (any, error) { t.Fatal("BLL constructed after rejected validation"); return nil, nil }
			switch status {
			case "PWERROR":
				s.NeedPWFlag, s.NeedPW, s.Content = legacy.TextFromString("1"), legacy.TextFromString("wrong"), legacy.Text{}
			case "NULL":
				s.Content = legacy.TextFromString(" ")
			case "WAITING":
				p.IsCheckIPTime = func(int64) (bool, error) { return true, nil }
			case "MAX1":
				s.KLSendMSGCount, s.ToUserIDListAll = legacy.TextFromString("1"), legacy.TextFromString("202.")
			case "MAX":
				s.KLSendMSGCount = legacy.TextFromString("1")
				p.CheckSendMSGCount = func(legacy.Text, legacy.Text) (int64, error) { return 2, nil }
			case "LOCK":
				p.IsLockUser = func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { return 0, nil }
			}
			if err := SendWAPMessageListAdd(s, p); err != nil || !textEqual(s.INFO, status) {
				t.Fatal(err, s.INFO)
			}
		})
	}
	// Original quota comparisons are <=, not <, and classadmin still has the
	// recipient-array limit while bypassing only the daily count check.
	s := wapMessageSendState(t)
	s.KLSendMSGCount = legacy.TextFromString("1")
	p := wapMessageSendSteps()
	p.CheckSendMSGCount = func(legacy.Text, legacy.Text) (int64, error) { return 1, nil }
	if err := SendWAPMessageListAdd(s, p); err != nil || !textEqual(s.INFO, "OK") {
		t.Fatal(err, s.INFO)
	}
	s = wapMessageSendState(t)
	s.ClassAdmin, s.KLSendMSGCount, s.ToUserIDListAll = true, legacy.TextFromString("1"), legacy.TextFromString("202.")
	if err := SendWAPMessageListAdd(s, p); err != nil || !textEqual(s.INFO, "MAX1") {
		t.Fatal(err, s.INFO)
	}
}

func TestWAPMessageSendTitleUTF16AndStickyRecipients(t *testing.T) {
	for _, reason := range []string{"missing", "blacklist"} {
		s := wapMessageSendState(t)
		s.Title = legacy.TextFromString(" ")
		s.Content = append(legacy.TextFromString("a&"+strings.Repeat("x", 17)), 0xd800, 'z')
		s.ToUserIDListAll = legacy.TextFromString("bad.202.")
		p := wapMessageSendSteps()
		var exist, friends []string
		p.IsExistUser = func(site, to legacy.Text) (bool, error) {
			exist = append(exist, to.String())
			return reason != "missing" || !textEqual(to, "bad"), nil
		}
		p.IsExistNotFriends = func(site, user, to legacy.Text) (bool, error) {
			friends = append(friends, to.String())
			return reason == "blacklist" && textEqual(to, "bad"), nil
		}
		p.Add = func(any, *WAPMessageRecord) (int64, error) { t.Fatal("sticky flags were reset"); return 0, nil }
		if err := SendWAPMessageListAdd(s, p); err != nil || !textEqual(s.INFO, "OK") || !reflect.DeepEqual(exist, []string{"bad", "202", ""}) || !reflect.DeepEqual(friends, exist) || s.ToUserIDList == nil || len(s.ToUserIDList) != 0 {
			t.Fatal(err, s, exist, friends)
		}
		want := append(legacy.TextFromString("a&amp;"+strings.Repeat("x", 17)), 0xd800)
		want = append(want, '.', '.', '.')
		if !wapPersonalEditEqual(s.Title, want) {
			t.Fatal("substring/Replace changed raw UTF16", s.Title, want)
		}
	}
}

func TestWAPMessageSendTwoCopiesSameModelSeparateClocksNoDedup(t *testing.T) {
	s := wapMessageSendState(t)
	s.ToUserIDListAll = legacy.TextFromString("101.202.202")
	p := wapMessageSendSteps()
	owner := &struct{}{}
	p.NewMessageBLL = func(legacy.Text) (any, error) { return owner, nil }
	var model *WAPMessageRecord
	var snapshots []WAPMessageRecord
	var events []string
	clocks := int64(0)
	p.Now = func() (legacy.CLRDateTimeValue, error) {
		clocks++
		events = append(events, "clock")
		return legacy.CLRDateTimeValue{Ticks: clocks}, nil
	}
	p.Add = func(b any, m *WAPMessageRecord) (int64, error) {
		events = append(events, "add")
		if model == nil {
			model = m
		}
		if b != owner || m != model || m.ToNickname != nil || m.IsSystem != 0 || m.HangBiaoShi != 0 || !textEqual(m.Nickname, "sender") {
			t.Fatal(b, m)
		}
		snapshots = append(snapshots, *m)
		return 1, nil
	}
	p.Visit = func(action legacy.Text) error {
		events = append(events, "visit")
		if !wapPersonalEditEqual(action, legacy.TextFromString("\u53d1\u4e86\u4e00\u6761\u7ad9\u5185\u4fe1\u606f\uff01")) || s.ToUserIDList == nil || len(s.ToUserIDList) != 0 {
			t.Fatal(action, s.ToUserIDList)
		}
		return nil
	}
	if err := SendWAPMessageListAdd(s, p); err != nil || len(snapshots) != 6 || clocks != 6 || !textEqual(s.INFO, "OK") {
		t.Fatal(err, snapshots, clocks)
	}
	for i, to := range []int64{101, 202, 202} {
		in, out := snapshots[2*i], snapshots[2*i+1]
		if in.UserID != 101 || in.ToUserID != to || in.IsNew != 1 || out.UserID != to || out.ToUserID != 101 || out.IsNew != 2 || in.AddTime.Ticks != int64(2*i+1) || out.AddTime.Ticks != int64(2*i+2) {
			t.Fatal(in, out)
		}
	}
	if !reflect.DeepEqual(events, []string{"clock", "add", "clock", "add", "visit", "clock", "add", "clock", "add", "visit", "clock", "add", "clock", "add", "visit"}) {
		t.Fatal(events)
	}
}

func TestWAPMessageSendPartialWriteCatchKeepsInfoAndPriorModelSetters(t *testing.T) {
	for _, captured := range []bool{false, true} {
		s := wapMessageSendState(t)
		p := wapMessageSendSteps()
		failure := errors.New("second insert failed")
		calls := 0
		var model *WAPMessageRecord
		p.Add = func(anyValue any, m *WAPMessageRecord) (int64, error) {
			calls++
			model = m
			if calls == 2 {
				return 0, failure
			}
			return 1, nil
		}
		p.Visit = func(legacy.Text) error { t.Fatal("Visit after partial pair failure"); return nil }
		if captured {
			p.ExceptionText = func(err error) (legacy.Text, error) { return legacy.TextFromString("CLR exception"), nil }
			p.ErrorToString = func(text legacy.Text) (legacy.Text, error) {
				if !textEqual(text, "CLR exception") {
					t.Fatal(text)
				}
				return legacy.TextFromString("error-display"), nil
			}
		}
		err := SendWAPMessageListAdd(s, p)
		if calls != 2 || model.IsNew != 2 || model.UserID != 202 || !textEqual(s.INFO, "OK") || !textEqual(s.ToUserIDList, "202") {
			t.Fatal(calls, model, s)
		}
		if captured && (err != nil || !textEqual(s.ERROR, "error-display")) || !captured && (!errors.Is(err, ErrWAPMessageListAddPending) || !errors.Is(err, failure) || !textEqual(s.ERROR, "")) {
			t.Fatal(captured, err, s.ERROR)
		}
	}
}

func TestWAPMessageSendAddALLOnlyOriginalFiveSetters(t *testing.T) {
	s := wapMessageSendState(t)
	s.IsAdmin, s.ToUserIDListAll = true, legacy.TextFromString("all")
	p := wapMessageSendSteps()
	p.Now = func() (legacy.CLRDateTimeValue, error) {
		t.Fatal("AddALL evaluated clock")
		return legacy.CLRDateTimeValue{}, nil
	}
	p.Add = func(any, *WAPMessageRecord) (int64, error) { t.Fatal("AddALL created sent copy"); return 0, nil }
	p.Visit = func(legacy.Text) error { t.Fatal("AddALL logged single-send action"); return nil }
	p.AddALL = func(b any, m *WAPMessageRecord) (int64, error) {
		if m.SiteID != 1000 || m.UserID != 101 || !textEqual(m.Nickname, "sender") || !textEqual(m.Title, "title") || !textEqual(m.Content, "content") || m.ToUserID != 0 || m.IsNew != 0 || m.IsSystem != 0 || m.ToNickname != nil || m.AddTime.Ticks != 0 || m.HangBiaoShi != 0 {
			t.Fatal(m)
		}
		return 1, nil
	}
	if err := SendWAPMessageListAdd(s, p); err != nil || !textEqual(s.INFO, "OK") {
		t.Fatal(err, s.INFO)
	}
}

func TestWAPMessageDeleteSavedMainParseOrderAndTypes(t *testing.T) {
	for _, types := range []legacy.Text{nil, legacy.Text{}, legacy.TextFromString("2"), legacy.TextFromString("other")} {
		s, _ := NewWAPMessageListDelState(wapMessageSendTestConfig)
		s.SiteID, s.UserID, s.ID, s.Types = legacy.TextFromString("1000"), legacy.TextFromString("101"), legacy.TextFromString("7"), types
		main := &struct{}{}
		s.BLL = main
		var values []string
		p := WAPMessageListDelPageSteps{ParseInt64: func(v legacy.Text) (int64, error) {
			values = append(values, v.String())
			if len(values) == 1 {
				s.BLL, s.UserID = &struct{}{}, legacy.TextFromString("202")
			}
			return legacy.ParseCLRInt64ZhCN(v)
		}}
		p.UpdateSQL = func(owner any, query legacy.Text) error {
			clause := "isnew<2"
			if textEqual(types, "2") {
				clause = "isnew=2"
			}
			if owner != main || !textEqual(query, "delete  from wap_message where siteid=1000 and "+clause+" and touserid=202") {
				t.Fatal(owner, query)
			}
			return nil
		}
		if err := DeleteAllWAPMessageList(s, p); err != nil || !textEqual(s.INFO, "OK") || !reflect.DeepEqual(values, []string{"1000", "202"}) {
			t.Fatal(err, values, s.INFO)
		}
	}
	s, _ := NewWAPMessageListDelState(wapMessageSendTestConfig)
	s.SiteID, s.UserID, s.ID, s.BLL = legacy.TextFromString("1000"), legacy.TextFromString("101"), legacy.TextFromString("7"), &struct{}{}
	failure := errors.New("delete failed")
	p := WAPMessageListDelPageSteps{UpdateSQL: func(any, legacy.Text) error { return failure }}
	if err := DeleteWAPMessageList(s, p); !errors.Is(err, failure) || !textEqual(s.INFO, "") {
		t.Fatal(err, s.INFO)
	}
}

func TestWAPMessageDeletePageDuplicateQueryInvalidIDBeforeLogin(t *testing.T) {
	s, _ := NewWAPMessageListDelState(wapMessageSendTestConfig)
	s.SiteID, s.UserID = legacy.TextFromString("1000"), legacy.TextFromString("101")
	var events []string
	p := WAPMessageListDelPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "request:"+name.String())
			return legacy.Text{}, nil
		},
		QueryGet: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "query:"+name.String())
			if textEqual(name, "id") {
				return legacy.TextFromString("bad"), nil
			}
			return nil, nil
		},
		FormGet: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "form:"+name.String())
			return nil, nil
		},
		URLDecode: func(v legacy.Text) (legacy.Text, error) { return v, nil },
		URLtoWAP:  func(v legacy.Text) (legacy.Text, error) { return v, nil },
		IsLogin: func(user, back legacy.Text) error {
			events = append(events, "login")
			if !textEqual(s.ID, "0") || !textEqual(back, "myfile.aspx?siteid=1000") {
				t.Fatal(s.ID, back)
			}
			return nil
		},
		UpdateSQL: func(any, legacy.Text) error { t.Fatal("non-delete action wrote"); return nil },
	}
	if err := LoadWAPMessageListDelPage(s, p); err != nil || !reflect.DeepEqual(events, []string{"request:action", "query:backurl", "query:id", "query:page", "query:types", "query:backurl", "form:backurl", "login"}) {
		t.Fatal(err, events)
	}
}
