package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

type smallTypePageFixture struct {
	s           *WAPSmallTypeListState
	p           WAPSmallTypeListPageSteps
	events      []string
	values      map[string]legacy.Text
	query, form legacy.Text
	added       *WAPSmallTypeModel
	owners      []any
}

func smallTypePagePrepared(t *testing.T) *smallTypePageFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPSmallTypeListState(func(v legacy.Text) (legacy.Text, error) {
		if v.String() != "InstanceName" {
			t.Fatal(v)
		}
		return x("saved-name"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID, s.HTTPStart, s.SID = x(" +001000 "), x("0007"), x("/root/"), x("SID")
	u := NewWAPUserModel()
	u.ManagerLevel = x("01")
	s.User = u
	f := &smallTypePageFixture{s: s, values: map[string]legacy.Text{"action": x("goadd"), "subjectname": x("  raw<&>  "), "ordernum": x("+0002")}}
	f.p = WAPSmallTypeListPageSteps{
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "request:"+k.String())
			return f.values[k.String()], nil
		},
		QueryGet: func(k legacy.Text) (legacy.Text, error) {
			if k.String() != "backurl" {
				t.Fatal(k)
			}
			f.events = append(f.events, "query")
			return f.query, nil
		},
		FormGet: func(k legacy.Text) (legacy.Text, error) {
			if k.String() != "backurl" {
				t.Fatal(k)
			}
			f.events = append(f.events, "form")
			return f.form, nil
		},
		URLDecode: func(v legacy.Text) (legacy.Text, error) { f.events = append(f.events, "decode"); return v, nil },
		URLtoWAP:  func(v legacy.Text) (legacy.Text, error) { f.events = append(f.events, "url-to-wap"); return v, nil },
		UserText: func(owner any, name string) (legacy.Text, error) {
			f.events = append(f.events, "user-level")
			if owner != u || name != "managerlvl" {
				t.Fatal(owner, name)
			}
			return u.ManagerLevel, nil
		},
		IsCheckUserManager: func(id, lvl, admin, back legacy.Text) error {
			f.events = append(f.events, "manager")
			if id.String() != "0007" || lvl.String() != "01" || admin == nil || len(admin) != 0 || back.String() != "admin/basesitemodifywml.aspx?siteid= +001000 " {
				t.Fatal(id, lvl, admin, back)
			}
			return nil
		},
		NewBLL: func(name legacy.Text) (any, error) {
			f.events = append(f.events, "new-bll")
			if name.String() != "saved-name" {
				t.Fatal(name)
			}
			b := &struct{ N int }{len(f.owners)}
			f.owners = append(f.owners, b)
			return b, nil
		},
		GetList: func(b any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*WAPSmallTypeList, error) {
			f.events = append(f.events, "list")
			if b != f.owners[len(f.owners)-1] || size != 100 || page != 1 || where.String() != " siteid =  +001000  and systype='card'" || fields.String() != "*" || order.String() != "id" || total != 100 || direction != 0 {
				t.Fatal(b, size, page, where, fields, order, total, direction)
			}
			return nil, nil
		},
		Add: func(b any, m *WAPSmallTypeModel) (int32, error) {
			f.events = append(f.events, "add")
			if b != f.owners[len(f.owners)-1] {
				t.Fatal("lost saved BLL")
			}
			f.added = m
			return -17, nil
		},
		ExceptionText: func(error) (legacy.Text, error) {
			f.events = append(f.events, "exception")
			return x("actual-controlled-error"), nil
		},
		ErrorToString: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "error-format")
			return concatWAPGateText(x("formatted:"), v), nil
		},
	}
	return f
}

func TestWAPSmallTypeListConstructorDefaultsOrderAndPartialFailure(t *testing.T) {
	var events []string
	h := &wapSmallTypeListConstructorHooks{Config: func(legacy.Text) (legacy.Text, error) {
		events = append(events, "config")
		return legacy.TextFromString("saved"), nil
	}, Store: func(_ *WAPSmallTypeListState, name string, _ any) error { events = append(events, name); return nil }, Base: func(*WAPSmallTypeListState) (*WAPLoadBodyState, error) {
		events = append(events, "base")
		return newWAPBaseState(), nil
	}}
	s, err := newWAPSmallTypeListState(h)
	want := []string{"config", "a", "action", "linkURL", "condition", "ERROR", "INFO", "key", "friendtype", "backurl", "linkTOP", "favtypeid", "subjectname", "ordernum", "sublistVo", "base"}
	if err != nil || !reflect.DeepEqual(events, want) || s.List != nil || s.SubjectName == nil || s.OrderNum == nil || s.INFO == nil || s.WAPLoadBodyState == nil {
		t.Fatal(s, events, err)
	}
	failure := errors.New("partial constructor")
	h.Store = func(_ *WAPSmallTypeListState, name string, _ any) error {
		if name == "friendtype" {
			return failure
		}
		return nil
	}
	s, err = newWAPSmallTypeListState(h)
	if err != failure || s.FriendType == nil || s.BackURL != nil || s.WAPLoadBodyState != nil {
		t.Fatal(s, err)
	}
	model := &WAPSmallTypeModel{}
	if model.SubclassName != nil || model.SysType != nil || model.ID != 0 || model.SiteID != 0 || model.Maker != 0 || model.Rank != 0 {
		t.Fatal("six original model defaults changed", model)
	}
}

func TestWAPSmallTypeListBackURLActionBeforeManagerAndDefaultDispatch(t *testing.T) {
	x := legacy.TextFromString
	for _, action := range []legacy.Text{nil, x(""), x("class"), x("CLASS"), x("unknown")} {
		for _, q := range []legacy.Text{nil, {}, x("query")} {
			f := smallTypePagePrepared(t)
			f.values["action"], f.query, f.form = action, q, x("form")
			if err := LoadWAPSmallTypeListPage(f.s, f.p); err != nil || f.added != nil {
				t.Fatal(action, q, err)
			}
			want := []string{"request:action", "query"}
			expected := q
			if len(q) == 0 {
				want = append(want, "form")
				expected = f.form
			}
			want = append(want, "decode", "url-to-wap", "user-level", "manager", "new-bll", "list")
			if !reflect.DeepEqual(f.events, want) || !slices.Equal(f.s.BackURL, expected) {
				t.Fatal(f.events, f.s.BackURL)
			}
		}
	}
	f := smallTypePagePrepared(t)
	f.values["action"] = x("class")
	if err := LoadWAPSmallTypeListPage(f.s, f.p); err != nil || f.s.BackURL.String() != "admin/basesitemodifywml.aspx?siteid= +001000 " {
		t.Fatal(f.s.BackURL, err)
	}
	f = smallTypePagePrepared(t)
	failure := errors.New("admission abort")
	f.p.IsCheckUserManager = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return failure }
	if err := LoadWAPSmallTypeListPage(f.s, f.p); err != failure || len(f.owners) != 0 || f.s.SubjectName.String() != "" || f.s.Action.String() != "goadd" {
		t.Fatal(f.events, err)
	}
}

func TestWAPSmallTypeListAddPreservesRawNameFiveFieldsAndFreshListOwner(t *testing.T) {
	f := smallTypePagePrepared(t)
	if err := LoadWAPSmallTypeListPage(f.s, f.p); err != nil || f.s.INFO.String() != "ADDOK" || f.added == nil {
		t.Fatal(f.events, err)
	}
	m := f.added
	if m.ID != 0 || m.SiteID != 1000 || m.Maker != 7 || m.Rank != 2 || m.SubclassName.String() != "  raw<&>  " || m.SysType.String() != "card" || len(f.owners) != 2 || f.owners[0] == f.owners[1] || f.s.OrderNum.String() != "+0002" {
		t.Fatal(m, f.owners)
	}
	if !reflect.DeepEqual(f.events[len(f.events)-4:], []string{"new-bll", "add", "new-bll", "list"}) {
		t.Fatal(f.events)
	}
}

func TestWAPSmallTypeListNumericFallbackIsInt64NotCurrencyBooleanOrInt32(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		raw        legacy.Text
		rank       int64
		normalized string
	}{{nil, 0, "0"}, {x(""), 0, "0"}, {x("1.9"), 0, "0"}, {x("bad"), 0, "0"}, {x("9223372036854775808"), 0, "0"}, {x("-9223372036854775808"), -9223372036854775808, "-9223372036854775808"}, {x("9223372036854775807"), 9223372036854775807, "9223372036854775807"}, {x("-0"), 0, "-0"}, {x("3"), 3, "3"}} {
		f := smallTypePagePrepared(t)
		f.values["ordernum"] = c.raw
		if err := AddWAPSmallTypeList(f.s, f.p); err != nil || f.added.Rank != c.rank || f.s.OrderNum.String() != c.normalized {
			t.Fatal(c, f.added, err)
		}
	}
}

func TestWAPSmallTypeListEmptyNullNameAndCaughtAddFailureStillShowClass(t *testing.T) {
	x := legacy.TextFromString
	for _, name := range []legacy.Text{nil, x(" \t\u3000 ")} {
		f := smallTypePagePrepared(t)
		f.values["subjectname"] = name
		if err := AddWAPSmallTypeList(f.s, f.p); err != nil || f.added != nil || len(f.owners) != 1 || f.events[len(f.events)-1] != "list" {
			t.Fatal(f.events, err)
		}
		if name == nil {
			if f.s.ERROR.String() != "formatted:actual-controlled-error" || f.s.INFO.String() != "" {
				t.Fatal(f.s)
			}
		} else if f.s.INFO.String() != "NULL" {
			t.Fatal(f.s.INFO)
		}
	}
	f := smallTypePagePrepared(t)
	f.p.Add = func(any, *WAPSmallTypeModel) (int32, error) {
		f.events = append(f.events, "failed-add")
		return 0, errors.New("native-looking fixture error")
	}
	if err := AddWAPSmallTypeList(f.s, f.p); err != nil || f.s.INFO.String() != "" || f.s.ERROR.String() != "formatted:actual-controlled-error" || len(f.owners) != 2 || !reflect.DeepEqual(f.events[len(f.events)-5:], []string{"failed-add", "exception", "error-format", "new-bll", "list"}) {
		t.Fatal(f.s, f.events, err)
	}
}

func TestWAPSmallTypeListConstructionParseAndSetterFailureStayOutsideCatch(t *testing.T) {
	for _, stage := range []string{"request", "new-model", "siteid", "subclassName", "maker", "rank", "systype"} {
		f := smallTypePagePrepared(t)
		failure := errors.New(stage)
		f.p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("pre-catch stage moved into catch", stage); return nil, nil }
		if stage == "request" {
			f.p.RequestValue = func(legacy.Text) (legacy.Text, error) { return nil, failure }
		} else if stage == "new-model" {
			f.p.NewModel = func() (*WAPSmallTypeModel, error) { return nil, failure }
		} else {
			f.p.SetText = func(_ *WAPSmallTypeModel, name string, _ legacy.Text) error {
				if name == stage {
					return failure
				}
				return nil
			}
			f.p.SetNumber = func(_ *WAPSmallTypeModel, name string, _ int64) error {
				if name == stage {
					return failure
				}
				return nil
			}
		}
		if err := AddWAPSmallTypeList(f.s, f.p); err != failure || len(f.owners) != 0 || f.s.INFO.String() != "" {
			t.Fatal(stage, f.events, err)
		}
	}
	f := smallTypePagePrepared(t)
	f.s.SiteID = legacy.TextFromString("junk")
	if err := AddWAPSmallTypeList(f.s, f.p); err == nil || len(f.owners) != 0 || f.s.ERROR.String() != "" {
		t.Fatal(f.events, err)
	}
}

func TestWAPSmallTypeListShowCatchKeepsOldListAndPendingNeverReportsSuccess(t *testing.T) {
	f := smallTypePagePrepared(t)
	old := &WAPSmallTypeList{}
	f.s.List = old
	f.p.GetList = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPSmallTypeList, error) {
		return nil, errors.New("list failure")
	}
	if err := ShowWAPSmallTypeList(f.s, f.p); err != nil || f.s.List != old || f.s.ERROR.String() != "formatted:actual-controlled-error" {
		t.Fatal(f.s, err)
	}
	f = smallTypePagePrepared(t)
	f.p.Add = nil
	f.p.ExceptionText = func(error) (legacy.Text, error) {
		t.Fatal("missing adapter fabricated as native failure")
		return nil, nil
	}
	if err := AddWAPSmallTypeList(f.s, f.p); !errors.Is(err, ErrWAPSmallTypeListPending) || f.s.INFO.String() != "" || len(f.owners) != 1 {
		t.Fatal(f.s, f.events, err)
	}
	if err := LoadWAPSmallTypeList(nil, WAPHomepageSteps{}, WAPSmallTypeListPageSteps{}); err == nil {
		t.Fatal("null lifecycle accepted")
	}
}
