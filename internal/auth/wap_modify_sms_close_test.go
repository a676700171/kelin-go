package auth

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func smsCloseTestState(t *testing.T) (*WAPModifySMSCloseState, WAPModifySMSClosePageSteps, map[string]legacy.Text) {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPModifySMSCloseState(func(legacy.Text) (legacy.Text, error) { return x("saved"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID = x("+1000"), x("007")
	u := NewWAPUserModel()
	u.ManagerLevel = x("01")
	s.User = u
	values := map[string]legacy.Text{"action": x("edit"), "isclose": x("4"), "remark": x("raw \"<&\r\n")}
	p := WAPModifySMSClosePageSteps{
		RequestValue: func(k legacy.Text) (legacy.Text, error) { return values[k.String()], nil },
		IsCheckUserManager: func(id, level, admin, back legacy.Text) error {
			if id.String() != "007" || level.String() != "01" || admin == nil || len(admin) != 0 || back.String() != "admin/basesitemodifywml.aspx?siteid=+1000" {
				t.Fatal(id, level, admin, back)
			}
			return nil
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			if instance.String() != "saved" {
				t.Fatal(instance)
			}
			return "owner", nil
		},
		GetModel: func(owner any, site legacy.Text) (*WAPSMSRegModel, error) {
			if owner != "owner" || site.String() != "+1000" {
				t.Fatal(owner, site)
			}
			return nil, nil
		},
		Add:           func(any, *WAPSMSRegModel) (int32, error) { return 37, nil },
		Update:        func(any, *WAPSMSRegModel) error { return nil },
		ExceptionText: func(error) (legacy.Text, error) { return x("native<&>"), nil },
		ErrorToString: func(v legacy.Text) (legacy.Text, error) { return append(x("error:"), v...), nil },
	}
	return s, p, values
}

func TestWAPModifySMSCloseConstructorDefaultsAndOrder(t *testing.T) {
	x := legacy.TextFromString
	var events []string
	base := newWAPBaseState()
	s, err := newWAPModifySMSCloseState(&wapModifySMSCloseConstructorHooks{
		Config: func(k legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+k.String())
			return x("saved"), nil
		},
		Store: func(s *WAPModifySMSCloseState, name string, v legacy.Text) error {
			if s.WAPLoadBodyState != nil || v == nil {
				t.Fatal("base/nullable initialization order", name)
			}
			events = append(events, name)
			return nil
		},
		Builder: func(s *WAPModifySMSCloseState) (*legacy.Text, error) {
			events = append(events, "builder")
			if s.INFO == nil || s.ERROR == nil || s.StrHTML != nil || s.Action != nil || s.WAPLoadBodyState != nil {
				t.Fatal("builder order")
			}
			b := legacy.Text{}
			return &b, nil
		},
		Base: func(s *WAPModifySMSCloseState) (*WAPLoadBodyState, error) {
			events = append(events, "base")
			if s.StrHTML == nil || s.IsClose.String() != "0" {
				t.Fatal(s)
			}
			return base, nil
		},
	})
	if err != nil || s.WAPLoadBodyState != base || !reflect.DeepEqual(events, []string{"config:InstanceName", "a", "INFO", "ERROR", "builder", "action", "strisclose", "strremark", "base"}) {
		t.Fatal(err, events)
	}
	failure := errors.New("config failed")
	s, err = NewWAPModifySMSCloseState(func(legacy.Text) (legacy.Text, error) { return nil, failure })
	if err != failure || s.INFO != nil || s.StrHTML != nil || s.WAPLoadBodyState != nil {
		t.Fatal(err, s)
	}
	if err := LoadWAPModifySMSClose(&WAPModifySMSCloseState{}, WAPHomepageSteps{}, WAPModifySMSClosePageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPModifySMSCloseAdmissionBeforeActionAndOutsideCatch(t *testing.T) {
	s, p, _ := smsCloseTestState(t)
	var events []string
	p.UserText = func(m any, name string) (legacy.Text, error) {
		events = append(events, "user:"+name)
		return WAPUserModelAccessors().UserText(m, name)
	}
	failure := errors.New("original denied role/second password/End")
	p.IsCheckUserManager = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error {
		events = append(events, "gate")
		return failure
	}
	p.RequestValue = func(legacy.Text) (legacy.Text, error) { t.Fatal("read before gate"); return nil, nil }
	p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("gate caught"); return nil, nil }
	if err := LoadWAPModifySMSClosePage(s, p); err != failure || !reflect.DeepEqual(events, []string{"user:managerlvl", "gate"}) {
		t.Fatal(err, events)
	}
}

func TestWAPModifySMSCloseAddRawFieldsAndAssignmentOrder(t *testing.T) {
	s, p, values := smsCloseTestState(t)
	values["isclose"] = legacy.TextFromString("  +2147483648  ")
	var setters []string
	p.SetModel = func(m *WAPSMSRegModel, name string, value any) error {
		setters = append(setters, name)
		return m.Set(name, value)
	}
	p.Add = func(owner any, m *WAPSMSRegModel) (int32, error) {
		if owner != "owner" || m.SiteID != 1000 || m.IsClose != int64(math.MaxInt32)+1 || !slices.Equal(m.Remark, values["remark"]) || m.MyOrder == nil || m.CheckCode == nil || m.FirstName == nil || m.HangBiaoShi != 0 {
			t.Fatal(owner, m)
		}
		return -123, nil
	}
	if err := LoadWAPModifySMSClosePage(s, p); err != nil || s.INFO.String() != "ADDOK" || s.IsClose.String() != "  +2147483648  " || !slices.Equal(s.Remark, values["remark"]) {
		t.Fatal(err, s)
	}
	want := []string{"siteid", "myorder", "myorderid", "isClose", "checkCode", "remark", "firstname", "HangBiaoShi"}
	if !reflect.DeepEqual(setters, want) {
		t.Fatal(setters)
	}
}

func TestWAPModifySMSCloseUpdateSameModelAndNoRefresh(t *testing.T) {
	s, p, _ := smsCloseTestState(t)
	x := legacy.TextFromString
	m := &WAPSMSRegModel{ID: 9, SiteID: 2000, MyOrderID: 42, MyOrder: x("order"), CheckCode: x("code"), FirstName: nil, HangBiaoShi: -7}
	lookups, updates := 0, 0
	p.GetModel = func(any, legacy.Text) (*WAPSMSRegModel, error) { lookups++; return m, nil }
	var setters []string
	p.SetModel = func(m *WAPSMSRegModel, name string, value any) error {
		setters = append(setters, name)
		return m.Set(name, value)
	}
	p.Update = func(owner any, target *WAPSMSRegModel) error {
		updates++
		if owner != "owner" || target != m || target.ID != 9 || target.SiteID != 1000 || target.MyOrder.String() != "order" || target.CheckCode.String() != "code" || target.MyOrderID != 42 || target.FirstName != nil || target.HangBiaoShi != -7 {
			t.Fatal(target)
		}
		return nil // The original void method also completes with zero affected rows.
	}
	if err := LoadWAPModifySMSClosePage(s, p); err != nil || s.INFO.String() != "UPOK" || lookups != 1 || updates != 1 || !reflect.DeepEqual(setters, []string{"siteid", "isClose", "remark"}) {
		t.Fatal(err, lookups, updates, setters)
	}
}

func TestWAPModifySMSCloseNonEditReadAndMissingDefaults(t *testing.T) {
	for _, action := range []legacy.Text{nil, {}, legacy.TextFromString("EDIT"), legacy.TextFromString("edit ")} {
		s, p, values := smsCloseTestState(t)
		values["action"] = action
		p.Add = func(any, *WAPSMSRegModel) (int32, error) { t.Fatal("nonexact action wrote"); return 0, nil }
		if err := LoadWAPModifySMSClosePage(s, p); err != nil || s.IsClose.String() != "0" || s.Remark.String() != "" || s.INFO.String() != "" {
			t.Fatal(err, s)
		}
	}
	s, p, values := smsCloseTestState(t)
	values["action"] = legacy.Text{}
	p.GetModel = func(any, legacy.Text) (*WAPSMSRegModel, error) {
		return &WAPSMSRegModel{IsClose: -17, Remark: nil}, nil
	}
	if err := LoadWAPModifySMSClosePage(s, p); err != nil || s.IsClose.String() != "-17" || s.Remark != nil {
		t.Fatal(err, s)
	}
}

func TestWAPModifySMSCloseLookupAndRequestsOutsideCatch(t *testing.T) {
	for _, stage := range []string{"action", "isclose", "remark", "bll", "lookup"} {
		t.Run(stage, func(t *testing.T) {
			s, p, _ := smsCloseTestState(t)
			failure := errors.New(stage)
			read := p.RequestValue
			p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
				if k.String() == stage {
					return nil, failure
				}
				return read(k)
			}
			if stage == "bll" {
				p.NewBLL = func(legacy.Text) (any, error) { return nil, failure }
			}
			if stage == "lookup" {
				p.GetModel = func(any, legacy.Text) (*WAPSMSRegModel, error) { return nil, failure }
			}
			p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("early failure caught"); return nil, nil }
			if err := LoadWAPModifySMSClosePage(s, p); err != failure || s.ERROR.String() != "" {
				t.Fatal(err, s)
			}
		})
	}
}

func TestWAPModifySMSCloseCatchAndPostInsertFailure(t *testing.T) {
	for _, stage := range []string{"site-parse", "close-parse", "add-identity", "update"} {
		t.Run(stage, func(t *testing.T) {
			s, p, values := smsCloseTestState(t)
			if stage == "site-parse" {
				s.SiteID = legacy.TextFromString("bad")
				p.IsCheckUserManager = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return nil }
				p.GetModel = func(any, legacy.Text) (*WAPSMSRegModel, error) { return nil, nil }
			}
			if stage == "close-parse" {
				values["isclose"] = legacy.TextFromString("9223372036854775808")
			}
			committed := false
			failure := errors.New("post-insert identity conversion")
			p.Add = func(any, *WAPSMSRegModel) (int32, error) { committed = true; return 0, failure }
			if stage == "update" {
				p.GetModel = func(any, legacy.Text) (*WAPSMSRegModel, error) { return &WAPSMSRegModel{}, nil }
				p.Update = func(any, *WAPSMSRegModel) error { return failure }
			}
			caught := 0
			p.ExceptionText = func(err error) (legacy.Text, error) {
				caught++
				if stage == "add-identity" && err != failure {
					t.Fatal(err)
				}
				return legacy.TextFromString("native"), nil
			}
			if err := LoadWAPModifySMSClosePage(s, p); err != nil || caught != 1 || s.INFO.String() != "" || s.ERROR.String() != "error:native" || committed != (stage == "add-identity") {
				t.Fatal(err, caught, committed, s)
			}
		})
	}
	s, p, _ := smsCloseTestState(t)
	p.Add = nil
	if err := LoadWAPModifySMSClosePage(s, p); !errors.Is(err, ErrWAPModifySMSClosePending) || s.INFO.String() != "" || s.ERROR.String() != "" {
		t.Fatal("pending became a successful native catch", err, s)
	}
}
