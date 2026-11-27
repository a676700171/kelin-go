package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func wapMessageTestConfig(name legacy.Text) (legacy.Text, error) {
	if !textEqual(name, "InstanceName") {
		return nil, errors.New("unexpected config")
	}
	return legacy.TextFromString("kelin"), nil
}

func wapMessageTestList(t *testing.T) *WAPMessageListState {
	t.Helper()
	s, err := NewWAPMessageListState(wapMessageTestConfig)
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID = legacy.TextFromString("1000"), legacy.TextFromString("101")
	s.Site = &WAPUserModel{MaxPerPageDefault: 10}
	s.ClassID, s.SID = legacy.TextFromString("0"), legacy.TextFromString("session")
	s.HTTPStart, s.Ver, s.Lang = legacy.TextFromString("/"), legacy.TextFromString("2"), legacy.TextFromString("0")
	return s
}

func wapMessageTestView(t *testing.T) *WAPMessageListViewState {
	t.Helper()
	s, err := NewWAPMessageListViewState(wapMessageTestConfig)
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID = legacy.TextFromString("1000"), legacy.TextFromString("101")
	s.BLL = &struct{ Name string }{"main"}
	return s
}

func wapMessageTestCollections(values map[string]legacy.Text) WAPMessageListPageSteps {
	return WAPMessageListPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			if value, ok := values[name.String()]; ok {
				return value, nil
			}
			return legacy.Text{}, nil
		},
		QueryGet:  func(legacy.Text) (legacy.Text, error) { return nil, nil },
		FormGet:   func(legacy.Text) (legacy.Text, error) { return nil, nil },
		URLDecode: func(value legacy.Text) (legacy.Text, error) { return value, nil },
		URLtoWAP:  func(value legacy.Text) (legacy.Text, error) { return value, nil },
		IsLogin:   func(legacy.Text, legacy.Text) error { return nil },
	}
}

func wapMessageTestViewSteps(book *WAPMessageRecord) WAPMessageListViewPageSteps {
	owner := &struct{ Name string }{"message"}
	return WAPMessageListViewPageSteps{
		RequestValue: func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil },
		QueryGet: func(name legacy.Text) (legacy.Text, error) {
			if textEqual(name, "id") {
				return legacy.TextFromString("7"), nil
			}
			return nil, nil
		},
		FormGet:       func(legacy.Text) (legacy.Text, error) { return nil, nil },
		URLDecode:     func(v legacy.Text) (legacy.Text, error) { return v, nil },
		URLtoWAP:      func(v legacy.Text) (legacy.Text, error) { return v, nil },
		IsLogin:       func(legacy.Text, legacy.Text) error { return nil },
		NewMessageBLL: func(legacy.Text) (any, error) { return owner, nil },
		GetModel:      func(any, int64) (*WAPMessageRecord, error) { return book, nil },
		GetList: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int64) (*WAPMessageList, error) {
			return &WAPMessageList{}, nil
		},
	}
}

func TestWAPMessageRecordDefaultNullAndLiveAccessors(t *testing.T) {
	m := NewWAPMessageRecord()
	p := WAPMessageRecordAccessors()
	if m.Nickname != nil || m.Title != nil || m.Content != nil || m.ToNickname != nil || m.ID != 0 || m.HangBiaoShi != 0 || m.AddTime != (legacy.CLRDateTimeValue{}) {
		t.Fatal("CLR constructor defaults", m)
	}
	if _, err := p.Text(nil, "title"); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := p.ListCount(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	list := &WAPMessageList{Rows: []*WAPMessageRecord{nil, m}}
	if got, err := p.ListItem(list, 0); err != nil || got != nil {
		t.Fatal("null row was replaced", got, err)
	}
	if n, err := p.ListCount(list); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	list.Rows = append(list.Rows, NewWAPMessageRecord())
	if n, err := p.ListCount(list); n != 3 || err != nil {
		t.Fatal("list count snapshotted", n, err)
	}
	raw := legacy.Text{0xd800, '&', 0xff21}
	if err := p.SetText(m, "title", raw); err != nil {
		t.Fatal(err)
	}
	if got, err := p.Text(m, "title"); err != nil || !wapPersonalEditEqual(got, raw) {
		t.Fatal("getter normalized raw UTF16", got, err)
	}
	if err := p.SetText(m, "tonickname", legacy.Text{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := p.Text(m, "tonickname"); got == nil || len(got) != 0 {
		t.Fatal("empty collapsed into null")
	}
	if err := p.SetNumber(m, "HangBiaoShi", 9); err != nil {
		t.Fatal(err)
	}
	if got, _ := p.Number(m, "HangBiaoShi"); got != 9 {
		t.Fatal(got)
	}
	if err := p.SetDate(m, "addtime", legacy.CLRDateTimeValue{Ticks: 123}); err != nil {
		t.Fatal(err)
	}
	if got, _ := p.Date(m, "addtime"); got.Ticks != 123 {
		t.Fatal(got)
	}
}

func TestWAPMessagePagesConstructorsDeclarationOrder(t *testing.T) {
	var listEvents, viewEvents []string
	base := newWAPBaseState()
	s, err := newWAPMessageListState(&wapMessageListConstructorHooks{
		Config: func(name legacy.Text) (legacy.Text, error) {
			listEvents = append(listEvents, "config")
			return wapMessageTestConfig(name)
		},
		Store: func(s *WAPMessageListState, name string, v any) error {
			if s.WAPLoadBodyState != nil {
				t.Fatal("base initialized before field initializers")
			}
			listEvents = append(listEvents, name)
			return nil
		},
		Base: func(s *WAPMessageListState) (*WAPLoadBodyState, error) {
			listEvents = append(listEvents, "base")
			return base, nil
		},
	})
	if err != nil || s.WAPLoadBodyState != base || s.KK != 1 || s.PageSize != 10 || s.CurrentPage != 1 || s.List != nil {
		t.Fatal(s, err)
	}
	want := []string{"config", "a", "action", "linkURL", "condition", "ERROR", "key", "types", "backurl", "linkTOP", "listVo", "kk", "index", "total", "pageSize", "CurrentPage", "base"}
	if !reflect.DeepEqual(listEvents, want) {
		t.Fatal(listEvents)
	}
	v, err := newWAPMessageListViewState(&wapMessageListViewConstructorHooks{
		Config: func(name legacy.Text) (legacy.Text, error) {
			viewEvents = append(viewEvents, "config")
			return wapMessageTestConfig(name)
		},
		Store: func(s *WAPMessageListViewState, name string, value any) error {
			if s.WAPLoadBodyState != nil {
				t.Fatal("view base initialized early")
			}
			viewEvents = append(viewEvents, name)
			return nil
		},
		Base: func(s *WAPMessageListViewState) (*WAPLoadBodyState, error) {
			viewEvents = append(viewEvents, "base")
			return base, nil
		},
	})
	if err != nil || v.WAPLoadBodyState != base || v.Book == nil || v.Book.Title != nil || v.List != nil {
		t.Fatal(v, err)
	}
	want = []string{"config", "a", "action", "linkURL", "condition", "ERROR", "key", "types", "id", "backurl", "INFO", "page", "bookVo", "listVo", "base"}
	if !reflect.DeepEqual(viewEvents, want) {
		t.Fatal(viewEvents)
	}
	failure := errors.New("config failed")
	failed, err := NewWAPMessageListState(func(legacy.Text) (legacy.Text, error) { return nil, failure })
	if !errors.Is(err, failure) || failed.WAPLoadBodyState != nil || failed.Action != nil || failed.KK != 0 {
		t.Fatal("constructor continued after config failure", failed, err)
	}
}

func TestWAPMessagePagesListGodelOnlyReturnsAfterBackURLAndLogin(t *testing.T) {
	s := wapMessageTestList(t)
	var events []string
	p := WAPMessageListPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "request:"+name.String())
			return legacy.TextFromString("godel"), nil
		},
		QueryGet: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "query:"+name.String())
			return legacy.Text{}, nil
		},
		FormGet: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "form:"+name.String())
			s.SiteID = legacy.TextFromString("2000")
			return nil, nil
		},
		URLDecode: func(v legacy.Text) (legacy.Text, error) {
			events = append(events, "decode")
			if !textEqual(v, "myfile.aspx?siteid=2000") {
				t.Fatal(v)
			}
			return legacy.TextFromString("decoded"), nil
		},
		URLtoWAP: func(v legacy.Text) (legacy.Text, error) {
			events = append(events, "wap")
			return legacy.TextFromString("back"), nil
		},
		IsLogin: func(id, back legacy.Text) error {
			events = append(events, "login")
			if !textEqual(id, "101") || !textEqual(back, "back") {
				t.Fatal(id, back)
			}
			return nil
		},
	}
	if err := LoadWAPMessageListPage(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:action", "query:backurl", "form:backurl", "decode", "wap", "login"}
	if !reflect.DeepEqual(events, want) || s.List != nil || !textEqual(s.Condition, "") {
		t.Fatal(events, s)
	}
}

func TestWAPMessagePagesListRawConditionRepeatedReadsAndPagination(t *testing.T) {
	for _, types := range []string{"2", "0", "other", ""} {
		t.Run(types, func(t *testing.T) {
			s := wapMessageTestList(t)
			owner := &struct{ Name string }{"saved"}
			p := wapMessageTestCollections(map[string]legacy.Text{"key": legacy.TextFromString(" A'_% "), "types": legacy.TextFromString(types)})
			counts := map[string]int{}
			prior := p.RequestValue
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				counts[name.String()]++
				if textEqual(name, "getTotal") {
					if counts["getTotal"] == 1 {
						return legacy.TextFromString("999"), nil
					}
					return legacy.TextFromString("21"), nil
				}
				if textEqual(name, "page") {
					if counts["page"] == 1 {
						return legacy.TextFromString("999"), nil
					}
					return legacy.TextFromString("2"), nil
				}
				return prior(name)
			}
			p.NewMessageBLL = func(instance legacy.Text) (any, error) { return owner, nil }
			p.Count = func(any, legacy.Text) (int32, error) { t.Fatal("count despite getTotal"); return 0, nil }
			p.CheckCurrentPage = func(total, size, page int64) (int64, error) {
				if total != 21 || size != 10 || page != 2 {
					t.Fatal(total, size, page)
				}
				return page, nil
			}
			p.LinkTOP = func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
				if total != 21 || size != 10 || page != 2 || !textEqual(ver, "2") || !textEqual(lang, "0") {
					t.Fatal(ver, lang, total, size, page)
				}
				s.Total = 22
				return legacy.TextFromString("top"), nil
			}
			p.Link = func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
				if total != 22 || !textEqual(s.LinkTOP, "top") {
					t.Fatal("not live after TOP", total, s.LinkTOP)
				}
				s.InstanceName = legacy.TextFromString("changed")
				return legacy.TextFromString("pages"), nil
			}
			p.GetList = func(b any, size, page int64, where, fields, order legacy.Text, total, direction int64) (*WAPMessageList, error) {
				newClause := " and isnew < 2 "
				if types == "2" {
					newClause = " and isnew=2 "
				}
				want := " siteid= 1000 and touserid=101" + newClause + " and  title like '% A'_% %' "
				if b != owner || size != 10 || page != 2 || total != 22 || direction != 1 || !textEqual(where, want) || !textEqual(fields, "*") || !textEqual(order, "id") || !textEqual(s.LinkURL, "pages") {
					t.Fatal(b, size, page, where.String(), total, direction)
				}
				return nil, nil
			}
			if err := LoadWAPMessageListPage(s, p); err != nil {
				t.Fatal(err)
			}
			if counts["getTotal"] != 2 || counts["page"] != 2 || s.Index != 10 || s.List != nil || types == "" && !textEqual(s.Types, "0") {
				t.Fatal(counts, s.Index, s.Types)
			}
		})
	}
}

func TestWAPMessagePagesListCatchScopeAndNoFakeSuccess(t *testing.T) {
	failure := errors.New("count failed")
	for _, mode := range []string{"captured", "uncaptured", "pending"} {
		s := wapMessageTestList(t)
		p := wapMessageTestCollections(nil)
		p.NewMessageBLL = func(legacy.Text) (any, error) { return &struct{}{}, nil }
		p.Count = func(any, legacy.Text) (int32, error) { return 0, failure }
		if mode == "captured" {
			p.ExceptionText = func(err error) (legacy.Text, error) {
				if !errors.Is(err, failure) {
					t.Fatal(err)
				}
				return legacy.TextFromString("original captured exception"), nil
			}
		} else if mode == "pending" {
			p.IsPending = func(err error) bool { return errors.Is(err, failure) }
		}
		err := LoadWAPMessageListPage(s, p)
		switch mode {
		case "captured":
			if err != nil || !textEqual(s.ERROR, "original captured exception") || s.List != nil {
				t.Fatal(err, s)
			}
		case "uncaptured":
			if !errors.Is(err, ErrWAPMessageListPending) || !errors.Is(err, failure) || !textEqual(s.ERROR, "") {
				t.Fatal(err, s.ERROR)
			}
		case "pending":
			if !errors.Is(err, failure) || !textEqual(s.ERROR, "") {
				t.Fatal(err, s.ERROR)
			}
		}
	}
	s := wapMessageTestList(t)
	p := wapMessageTestCollections(map[string]legacy.Text{"key": nil})
	p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("Trim outside try was caught"); return nil, nil }
	if err := LoadWAPMessageListPage(s, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPMessagePagesViewQueryOrderSenderFirstAndIdOnlyGet(t *testing.T) {
	s := wapMessageTestView(t)
	book := &WAPMessageRecord{ID: 7, SiteID: 9999, UserID: 101, ToUserID: 555, IsNew: 0}
	p := wapMessageTestViewSteps(book)
	var events []string
	query := p.QueryGet
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		events = append(events, "request:"+name.String())
		return legacy.Text{}, nil
	}
	p.QueryGet = func(name legacy.Text) (legacy.Text, error) {
		events = append(events, "query:"+name.String())
		return query(name)
	}
	p.FormGet = func(name legacy.Text) (legacy.Text, error) {
		events = append(events, "form:"+name.String())
		return nil, nil
	}
	p.URLDecode = func(v legacy.Text) (legacy.Text, error) { events = append(events, "decode"); return v, nil }
	p.URLtoWAP = func(v legacy.Text) (legacy.Text, error) { events = append(events, "wap"); return v, nil }
	p.IsLogin = func(id, back legacy.Text) error { events = append(events, "login"); return nil }
	owner := &struct{}{}
	p.NewMessageBLL = func(legacy.Text) (any, error) { events = append(events, "new"); return owner, nil }
	p.GetModel = func(b any, id int64) (*WAPMessageRecord, error) {
		events = append(events, "model")
		if b != owner || id != 7 {
			t.Fatal(b, id)
		}
		return book, nil
	}
	get := WAPMessageRecordAccessors().Number
	p.Model.Number = func(m *WAPMessageRecord, name string) (int64, error) {
		events = append(events, "get:"+name)
		if name == "touserid" {
			t.Fatal("sender match did not short circuit")
		}
		return get(m, name)
	}
	p.GetList = func(b any, size, page int64, where, fields, order legacy.Text, total, direction int64) (*WAPMessageList, error) {
		events = append(events, "recent")
		if b != owner || size != 3 || page != 1 || total != 3 || direction != 1 || !textEqual(where, " siteid=1000 and  touserid=101 and userid=101 and isnew<2 and  id<>7") {
			t.Fatal(b, size, page, where, total, direction)
		}
		return &WAPMessageList{Rows: []*WAPMessageRecord{nil}}, nil
	}
	if err := LoadWAPMessageListViewPage(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:action", "query:backurl", "query:id", "query:page", "query:types", "query:backurl", "form:backurl", "decode", "wap", "login", "new", "model", "get:userid", "get:isnew", "get:userid", "recent"}
	if !reflect.DeepEqual(events, want) || s.Book != book || s.Types != nil || s.Page != nil || s.List.Rows[0] != nil {
		t.Fatal(events, s)
	}
}

func TestWAPMessagePagesViewReadUpdateBeforeRecentSavedReceiversAndLiveFields(t *testing.T) {
	s := wapMessageTestView(t)
	main := s.BLL
	book := &WAPMessageRecord{ID: 7, UserID: 202, ToUserID: 101, IsNew: 1}
	replacement := &WAPMessageRecord{UserID: 444}
	p := wapMessageTestViewSteps(book)
	message := &struct{ Name string }{"saved message"}
	p.NewMessageBLL = func(legacy.Text) (any, error) { return message, nil }
	var events []string
	parseCalls := 0
	p.ParseInt64 = func(v legacy.Text) (int64, error) {
		parseCalls++
		if parseCalls == 2 {
			s.BLL = &struct{}{}
			return 77, nil
		}
		return legacy.ParseCLRInt64ZhCN(v)
	}
	p.UpdateSQL = func(owner any, q legacy.Text) error {
		events = append(events, "update")
		if owner != main || !textEqual(q, "update wap_message set isnew=0 where id=77") || s.Book != book || book.IsNew != 1 {
			t.Fatal(owner, q, book)
		}
		s.SiteID, s.UserID, s.ID = legacy.TextFromString("2000"), legacy.TextFromString("333"), legacy.TextFromString("9")
		s.Book = replacement
		return nil
	}
	get := WAPMessageRecordAccessors().Number
	p.Model.Number = func(m *WAPMessageRecord, name string) (int64, error) {
		if m == replacement && name == "userid" {
			s.SiteID = legacy.TextFromString("3000")
		}
		return get(m, name)
	}
	p.GetList = func(owner any, size, page int64, where, fields, order legacy.Text, total, direction int64) (*WAPMessageList, error) {
		events = append(events, "recent")
		if owner != message || !textEqual(where, " siteid=2000 and  touserid=333 and userid=444 and isnew<2 and  id<>9") {
			t.Fatal(owner, where)
		}
		return &WAPMessageList{}, nil
	}
	if err := LoadWAPMessageListViewPage(s, p); err != nil || parseCalls != 2 || book.IsNew != 1 || !reflect.DeepEqual(events, []string{"update", "recent"}) {
		t.Fatal(err, parseCalls, book.IsNew, events)
	}
}

func TestWAPMessagePagesViewReadFailureAndPermissionTipStop(t *testing.T) {
	failure := errors.New("read write failed")
	s := wapMessageTestView(t)
	p := wapMessageTestViewSteps(&WAPMessageRecord{UserID: 202, ToUserID: 101, IsNew: 1})
	p.UpdateSQL = func(any, legacy.Text) error { return failure }
	p.GetList = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int64) (*WAPMessageList, error) {
		t.Fatal("recent queried after failed mandatory update")
		return nil, nil
	}
	if err := LoadWAPMessageListViewPage(s, p); !errors.Is(err, failure) || s.Book.IsNew != 1 || s.List != nil {
		t.Fatal(err, s)
	}
	s = wapMessageTestView(t)
	p = wapMessageTestViewSteps(&WAPMessageRecord{UserID: 202, ToUserID: 303, IsNew: 1})
	p.GetLang = func(v legacy.Text) (legacy.Text, error) {
		want := legacy.TextFromString("\u4f60\u6ca1\u6709\u6743\u9650\uff01|\u4f60\u6c92\u6709\u6b0a\u9650|You do not have permission")
		if !wapPersonalEditEqual(v, want) {
			t.Fatal(v)
		}
		return legacy.TextFromString("denied"), nil
	}
	p.ShowTip = func(text, back legacy.Text) error {
		if !textEqual(text, "denied") || back == nil || len(back) != 0 {
			t.Fatal(text, back)
		}
		return failure
	}
	if err := LoadWAPMessageListViewPage(s, p); !errors.Is(err, failure) || s.List != nil {
		t.Fatal(err, s)
	}
}

func TestWAPMessagePagesViewInvalidQueryIDDefaultsBeforeLoginAndNullModel(t *testing.T) {
	s := wapMessageTestView(t)
	p := wapMessageTestViewSteps(nil)
	query := p.QueryGet
	p.QueryGet = func(name legacy.Text) (legacy.Text, error) {
		if textEqual(name, "id") {
			return legacy.TextFromString("bad"), nil
		}
		return query(name)
	}
	p.FormGet = func(name legacy.Text) (legacy.Text, error) {
		if !textEqual(name, "backurl") {
			t.Fatal("view id was obtained from form", name)
		}
		return nil, nil
	}
	p.IsLogin = func(legacy.Text, legacy.Text) error {
		if !textEqual(s.ID, "0") {
			t.Fatal("invalid id reset after login", s.ID)
		}
		return nil
	}
	p.GetModel = func(any, int64) (*WAPMessageRecord, error) { return nil, nil }
	p.Model.Number = func(*WAPMessageRecord, string) (int64, error) {
		t.Fatal("null model reached a getter")
		return 0, nil
	}
	if err := LoadWAPMessageListViewPage(s, p); !errors.Is(err, legacy.ErrCLRNullString) || s.Book != nil || s.List != nil {
		t.Fatal(err, s)
	}
}
