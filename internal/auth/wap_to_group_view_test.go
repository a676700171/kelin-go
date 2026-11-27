package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func toGroupViewPageFixture(t *testing.T, requests map[string][]legacy.Text) (*WAPToGroupViewState, WAPToGroupViewPageSteps, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPToGroupViewState(func(legacy.Text) (legacy.Text, error) { return x("instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.ClassID, s.SID, s.HTTPStart, s.Ver, s.Lang = x("1000"), x("0"), x("raw&sid"), x("/"), x("1"), x("0")
	events := []string{}
	reads := map[string]int{}
	owner := &struct{ Saved bool }{true}
	p := WAPToGroupViewPageSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			name := key.String()
			events = append(events, "request:"+name)
			values := requests[name]
			i := reads[name]
			reads[name]++
			if len(values) == 0 {
				return legacy.Text{}, nil
			}
			if i >= len(values) {
				i = len(values) - 1
			}
			return values[i], nil
		},
		NewSmallTypeBLL: func(instance legacy.Text) (any, error) {
			events = append(events, "small:new")
			if instance.String() != "instance" {
				t.Fatal("small instance changed")
			}
			return owner, nil
		},
		GetSmallTypes: func(saved any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*WAPSmallTypeList, error) {
			events = append(events, "small:list")
			if saved != owner || size != 100 || page != 1 || where.String() != " siteid = 1000 and systype='card'" || fields.String() != "*" || order.String() != "id" || total != 100 || direction != 0 {
				t.Fatal("small list arguments changed")
			}
			return &WAPSmallTypeList{Rows: []*WAPSmallTypeModel{{ID: 7, SubclassName: x("raw/name")}}}, nil
		},
		SiteNumber:  func(any, string) (int64, error) { events = append(events, "site:max"); return 10, nil },
		NewClassBLL: func(legacy.Text) (any, error) { events = append(events, "class:new"); return owner, nil },
		GetListCount: func(saved any, where legacy.Text) (int32, error) {
			events = append(events, "class:count")
			if saved != owner {
				t.Fatal("saved class receiver changed")
			}
			return 21, nil
		},
		LinkTOP: func(_, _ legacy.Text, _, _, _ int64, url legacy.Text) (legacy.Text, error) {
			events = append(events, "link:top")
			return x("TOP:" + url.String()), nil
		},
		Link: func(_, _ legacy.Text, _, _, _ int64, url legacy.Text) (legacy.Text, error) {
			events = append(events, "link:all")
			return x("LINK:" + url.String()), nil
		},
		GetListVo: func(saved any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*WAPClassList, error) {
			events = append(events, "class:list")
			if saved != owner || size != 10 || fields.String() != "*" || order.String() != "classid" || total != s.Total || direction != 1 {
				t.Fatal("class view arguments changed")
			}
			return &WAPClassList{}, nil
		},
	}
	return s, p, &events
}

func TestWAPToGroupViewConstructorOrderAndFailurePrefix(t *testing.T) {
	events := []string{}
	h := &wapToGroupViewConstructorHooks{
		Config: func(legacy.Text) (legacy.Text, error) {
			events = append(events, "config")
			return legacy.TextFromString("saved"), nil
		},
		Store: func(_ *WAPToGroupViewState, name string, _ any) error { events = append(events, name); return nil },
		NewBuilder: func(*WAPToGroupViewState) (legacy.Text, error) {
			events = append(events, "builder:new")
			return legacy.Text{}, nil
		},
		Base: func(s *WAPToGroupViewState) (*WAPLoadBodyState, error) {
			events = append(events, "base")
			if s.KK != 1 || s.PageSize != 10 || s.CurrentPage != 1 || s.HTML == nil || s.Action == nil || s.List != nil || s.SmallTypes != nil {
				t.Fatal("derived constructor did not precede base")
			}
			return newWAPBaseState(), nil
		},
	}
	if _, err := newWAPToGroupViewState(h); err != nil {
		t.Fatal(err)
	}
	want := []string{"config", "a", "action", "linkURL", "linkTOP", "condition", "ERROR", "key", "toidname", "toid", "listVo", "builder:new", "strhtml", "kk", "index", "total", "pageSize", "CurrentPage", "sublistVo", "base"}
	if !reflect.DeepEqual(events, want) {
		t.Fatal(events)
	}
	stop := errors.New("constructor stop")
	events = nil
	h.Store = func(_ *WAPToGroupViewState, name string, _ any) error {
		events = append(events, name)
		if name == "toid" {
			return stop
		}
		return nil
	}
	s, err := newWAPToGroupViewState(h)
	if !errors.Is(err, stop) || s.WAPLoadBodyState != nil || s.HTML != nil || s.KK != 0 {
		t.Fatal("constructor failure continued", err)
	}
}

func TestWAPToGroupViewRepeatedRequestsSavedBLLAndRawLinks(t *testing.T) {
	x := legacy.TextFromString
	s, p, events := toGroupViewPageFixture(t, map[string][]legacy.Text{"action": {x("search")}, "toid": {x("7"), x("+009")}, "page": {x("2"), x("3")}})
	if err := LoadWAPToGroupViewPage(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"request:action", "request:toid", "small:new", "small:list", "request:toid", "site:max", "class:new", "class:count", "request:page", "request:page", "link:top", "link:all", "class:list"}
	if !reflect.DeepEqual(*events, want) || s.ToIDName.String() != "raw/name" || s.ToID.String() != "+009" || s.Condition.String() != " userid=1000 and allowuser is not null and allowuser<>''  and '|'+allowuser+'|' like '%|9|%'" || s.CurrentPage != 3 || s.Index != 20 || s.LinkURL.String() != "LINK:/bbs/toGroupView.aspx?siteid=1000&amp;classid=0&amp;toid=+009&amp;getTotal=21&amp;sid=raw&sid" {
		t.Fatal("original order/raw values changed", *events, s)
	}
}

func TestWAPToGroupViewEmptyZeroAliasAndNullToID(t *testing.T) {
	x := legacy.TextFromString
	for _, raw := range []string{"", "0", "007"} {
		s, p, _ := toGroupViewPageFixture(t, map[string][]legacy.Text{"toid": {x(raw)}})
		if err := LoadWAPToGroupViewPage(s, p); err != nil {
			t.Fatal(raw, err)
		}
		if s.ToID.String() != raw || (raw == "007" && s.ToIDName.String() != "") || (raw != "007" && s.ToIDName.String() != "\u6240\u6709\u8eab\u4efd(\u9664\u666e\u901a)") {
			t.Fatal("raw lookup/default overwritten incorrectly", raw)
		}
	}
	s, p, events := toGroupViewPageFixture(t, map[string][]legacy.Text{"toid": {nil}})
	p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("toid parse entered catch"); return nil, nil }
	if err := LoadWAPToGroupViewPage(s, p); err == nil || s.ToID != nil || s.ERROR.String() != "" || (*events)[len(*events)-1] != "request:toid" {
		t.Fatal("null toid did not fail outside try", err, *events)
	}
}

func TestWAPToGroupViewZeroCountDefaultAndExplicitPageZero(t *testing.T) {
	for _, raw := range []string{"", "0"} {
		s, p, _ := toGroupViewPageFixture(t, map[string][]legacy.Text{"page": {legacy.TextFromString(raw)}})
		p.GetListCount = func(any, legacy.Text) (int32, error) { return 0, nil }
		if err := LoadWAPToGroupViewPage(s, p); err != nil {
			t.Fatal(err)
		}
		if raw == "" && (s.CurrentPage != 0 || s.Index != -10) || raw == "0" && (s.CurrentPage != 1 || s.Index != 0) {
			t.Fatal("zero count was newly clamped", raw, s.CurrentPage, s.Index)
		}
	}
}

func TestWAPToGroupViewCatchPrefixAndPendingRemainDistinct(t *testing.T) {
	s, p, events := toGroupViewPageFixture(t, nil)
	actual := errors.New("controlled count failure")
	p.GetListCount = func(any, legacy.Text) (int32, error) { *events = append(*events, "class:fail"); return 0, actual }
	p.ExceptionText = func(e error) (legacy.Text, error) {
		if e != actual {
			t.Fatal("actual error lost")
		}
		*events = append(*events, "exception:text")
		return legacy.TextFromString("captured-error"), nil
	}
	if err := LoadWAPToGroupViewPage(s, p); !errors.Is(err, ErrWAPToGroupViewPending) || (*events)[len(*events)-1] != "exception:text" {
		t.Fatal("formatter precheck skipped ex.ToString", err, *events)
	}
	s, p, events = toGroupViewPageFixture(t, nil)
	p.GetListCount = func(any, legacy.Text) (int32, error) { return 0, ErrWAPToGroupViewClassPending }
	p.ExceptionText = func(error) (legacy.Text, error) {
		t.Fatal("migration pending formatted as native error")
		return nil, nil
	}
	if err := LoadWAPToGroupViewPage(s, p); !errors.Is(err, ErrWAPToGroupViewClassPending) || s.ERROR.String() != "" {
		t.Fatal(err)
	}
}

func TestWAPToGroupViewSmallItemDoubleReadAndEarlyFailure(t *testing.T) {
	x := legacy.TextFromString
	s, p, _ := toGroupViewPageFixture(t, map[string][]legacy.Text{"toid": {x("7")}})
	reads := 0
	p.SmallItem = func(l *WAPSmallTypeList, i int) (*WAPSmallTypeModel, error) {
		reads++
		if reads == 2 {
			return &WAPSmallTypeModel{SubclassName: x("second-item-name")}, nil
		}
		return l.Rows[i], nil
	}
	if err := LoadWAPToGroupViewPage(s, p); err != nil || reads != 2 || s.ToIDName.String() != "second-item-name" {
		t.Fatal("match must reread item", reads, err)
	}
	s, p, events := toGroupViewPageFixture(t, map[string][]legacy.Text{"action": {x("raw-action")}, "toid": {x("7")}})
	p.NewSmallTypeBLL = nil
	if err := LoadWAPToGroupViewPage(s, p); !errors.Is(err, ErrWAPToGroupViewPending) || len(*events) != 2 || s.Action.String() != "raw-action" || s.ToID.String() != "7" {
		t.Fatal("missing BLL preempted request prefix", err, *events)
	}
}
