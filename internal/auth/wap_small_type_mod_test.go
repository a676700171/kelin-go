package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

type smallTypeModPageFixture struct {
	s           *WAPSmallTypeModState
	p           WAPSmallTypeModPageSteps
	values      map[string]legacy.Text
	query, form legacy.Text
	model       *WAPSmallTypeModel
	owner       any
	events      []string
	writes      int
}

func smallTypeModPagePrepared(t *testing.T) *smallTypeModPageFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPSmallTypeModState(func(legacy.Text) (legacy.Text, error) { return x("saved-name"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID = x("1000"), x("0007")
	u := NewWAPUserModel()
	u.ManagerLevel = x("01")
	s.User = u
	f := &smallTypeModPageFixture{
		s: s, values: map[string]legacy.Text{"action": x("gomod"), "id": x("+00231"), "subjectname": x("  raw<&>  "), "ordernum": x("3")},
		model: &WAPSmallTypeModel{ID: 231, SiteID: 1000, Maker: 2000, Rank: 41, SubclassName: x("loaded"), SysType: x("identity")},
		owner: &struct{ N int }{1},
	}
	f.p.WAPSmallTypeListPageSteps = WAPSmallTypeListPageSteps{
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "request:"+k.String())
			return f.values[k.String()], nil
		},
		QueryGet:  func(legacy.Text) (legacy.Text, error) { f.events = append(f.events, "query"); return f.query, nil },
		FormGet:   func(legacy.Text) (legacy.Text, error) { f.events = append(f.events, "form"); return f.form, nil },
		URLDecode: func(v legacy.Text) (legacy.Text, error) { f.events = append(f.events, "decode"); return v, nil },
		URLtoWAP:  func(v legacy.Text) (legacy.Text, error) { f.events = append(f.events, "url-to-wap"); return v, nil },
		UserText: func(owner any, name string) (legacy.Text, error) {
			f.events = append(f.events, "user-level")
			if owner != u || name != "managerlvl" {
				t.Fatal(owner, name)
			}
			return u.ManagerLevel, nil
		},
		IsCheckUserManager: func(id, level, admin, back legacy.Text) error {
			f.events = append(f.events, "manager")
			if id.String() != "0007" || level.String() != "01" || admin == nil || len(admin) != 0 || back.String() != "admin/basesitemodifywml.aspx?siteid="+f.s.SiteID.String() {
				t.Fatal(id, level, admin, back)
			}
			return nil
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			f.events = append(f.events, "new-bll")
			if instance.String() != "saved-name" {
				t.Fatal(instance)
			}
			return f.owner, nil
		},
		ParseInt64: func(v legacy.Text) (int64, error) {
			f.events = append(f.events, "parse:"+v.String())
			return legacy.ParseCLRInt64ZhCN(v)
		},
		SetText: func(m *WAPSmallTypeModel, name string, v legacy.Text) error {
			f.events = append(f.events, "set:"+name)
			if m != f.model || name != "subclassName" {
				t.Fatal(m, name)
			}
			m.SubclassName = v
			return nil
		},
		SetNumber: func(m *WAPSmallTypeModel, name string, v int64) error {
			f.events = append(f.events, "set:"+name)
			if m != f.model || name != "rank" {
				t.Fatal(m, name)
			}
			m.Rank = v
			return nil
		},
		IsNumeric: func(v legacy.Text) (bool, error) {
			f.events = append(f.events, "numeric")
			return legacy.CLRIsNumericZhCN(v)
		},
		Trim: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "trim")
			if v == nil {
				return nil, legacy.ErrCLRNullString
			}
			return v.Trim(), nil
		},
		ExceptionText: func(error) (legacy.Text, error) {
			f.events = append(f.events, "exception")
			return x("controlled-error"), nil
		},
		ErrorToString: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "error-format")
			return concatWAPGateText(x("formatted:"), v), nil
		},
		GetList: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPSmallTypeList, error) {
			t.Fatal("Mod invented a list reload")
			return nil, nil
		},
	}
	f.p.GetModel = func(owner any, id int64) (*WAPSmallTypeModel, error) {
		f.events = append(f.events, "get-model")
		if owner != f.owner || id != 231 {
			t.Fatal(owner, id)
		}
		return f.model, nil
	}
	f.p.Update = func(owner any, m *WAPSmallTypeModel) error {
		f.events = append(f.events, "update")
		if owner != f.owner || m != f.model {
			t.Fatal(owner, m)
		}
		f.writes++
		return nil
	}
	f.p.ModelNumber = func(m *WAPSmallTypeModel, name string) (int64, error) {
		f.events = append(f.events, "model-number:"+name)
		if m == nil {
			return 0, legacy.ErrCLRNullString
		}
		return m.SiteID, nil
	}
	f.p.Int64Text = func(v int64) (legacy.Text, error) {
		f.events = append(f.events, "number-text")
		return legacy.FormatCLRMembershipInt64ZhCN(v)
	}
	f.p.ModelText = func(m *WAPSmallTypeModel, name string) (legacy.Text, error) {
		f.events = append(f.events, "model-text:"+name)
		if m == nil {
			return nil, legacy.ErrCLRNullString
		}
		return m.SubclassName, nil
	}
	return f
}

func TestWAPSmallTypeModConstructorOrderAndPartialFailure(t *testing.T) {
	var events []string
	h := &wapSmallTypeModConstructorHooks{
		Config: func(legacy.Text) (legacy.Text, error) {
			events = append(events, "config")
			return legacy.TextFromString("saved"), nil
		},
		Store: func(_ *WAPSmallTypeModState, name string, _ any) error { events = append(events, name); return nil },
		NewModel: func(*WAPSmallTypeModState) (*WAPSmallTypeModel, error) {
			events = append(events, "new-model")
			return &WAPSmallTypeModel{}, nil
		},
		Base: func(s *WAPSmallTypeModState) (*WAPLoadBodyState, error) {
			events = append(events, "base")
			if s.BookVo == nil || s.BLL != nil {
				t.Fatal("derived defaults missing before base")
			}
			return newWAPBaseState(), nil
		},
	}
	s, err := newWAPSmallTypeModState(h)
	want := []string{"config", "a", "action", "linkURL", "condition", "ERROR", "INFO", "key", "friendtype", "backurl", "linkTOP", "favtypeid", "id", "new-model", "bookVo", "bll", "base"}
	if err != nil || !reflect.DeepEqual(events, want) || s.ID == nil || s.INFO == nil || s.BookVo.SubclassName != nil || s.BookVo.Rank != 0 || s.WAPLoadBodyState == nil {
		t.Fatal(events, s, err)
	}
	cause := errors.New("constructor stop")
	h.Store = func(_ *WAPSmallTypeModState, name string, _ any) error {
		if name == "id" {
			return cause
		}
		return nil
	}
	s, err = newWAPSmallTypeModState(h)
	if err != cause || s.ID == nil || s.BookVo != nil || s.WAPLoadBodyState != nil {
		t.Fatal("partial constructor continued", s, err)
	}
}

func TestWAPSmallTypeModPageReadOrderAndRawLoadedModelSave(t *testing.T) {
	f := smallTypeModPagePrepared(t)
	if err := LoadWAPSmallTypeModPage(f.s, f.p); err != nil || f.writes != 1 || f.s.BookVo != f.model || f.s.BLL != f.owner || f.s.INFO.String() != "MODOK" || f.model.SubclassName.String() != "  raw<&>  " || f.model.Rank != 3 || f.model.Maker != 2000 || f.model.SysType.String() != "identity" {
		t.Fatal(f.events, f.s, f.model, err)
	}
	want := []string{"request:action", "query", "form", "decode", "url-to-wap", "request:id", "user-level", "manager", "new-bll", "parse:+00231", "get-model", "model-number:siteid", "number-text", "request:subjectname", "set:subclassName", "request:ordernum", "numeric", "parse:3", "set:rank", "model-text:subclassName", "trim", "update"}
	if !reflect.DeepEqual(f.events, want) || f.s.BackURL.String() != "admin/basesitemodifywml.aspx?siteid=1000" {
		t.Fatal("original request/manager/model/save order changed", f.events, f.s.BackURL)
	}
}

func TestWAPSmallTypeModBackURLAndExactActionDispatch(t *testing.T) {
	x := legacy.TextFromString
	for _, action := range []legacy.Text{nil, {}, x("mod"), x("GOMOD"), x("unknown")} {
		for _, query := range []legacy.Text{nil, {}, x("query")} {
			f := smallTypeModPagePrepared(t)
			f.values["action"], f.query, f.form = action, query, x("form")
			if err := LoadWAPSmallTypeModPage(f.s, f.p); err != nil || f.writes != 0 || f.model.SubclassName.String() != "loaded" || f.s.BookVo != f.model {
				t.Fatal(action, query, f.events, err)
			}
			wantBack := query
			if query == nil || len(query) == 0 {
				wantBack = f.form
			}
			if !slices.Equal(f.s.BackURL, wantBack) || slices.Contains(f.events, "form") != (len(query) == 0) || f.events[len(f.events)-1] != "number-text" {
				t.Fatal("backurl precedence or default action changed", f.events, f.s.BackURL)
			}
		}
	}
}

func TestWAPSmallTypeModAdmissionNullModelAndRawSiteMismatch(t *testing.T) {
	cause := errors.New("response ended")
	f := smallTypeModPagePrepared(t)
	f.p.IsCheckUserManager = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return cause }
	if err := LoadWAPSmallTypeModPage(f.s, f.p); err != cause || f.s.BLL != nil || f.writes != 0 || slices.Contains(f.events, "exception") {
		t.Fatal("manager failure crossed its boundary", f.events, err)
	}
	f = smallTypeModPagePrepared(t)
	f.model = nil
	if err := LoadWAPSmallTypeModPage(f.s, f.p); !errors.Is(err, legacy.ErrCLRNullString) || f.s.BookVo != nil || f.writes != 0 || slices.Contains(f.events, "exception") {
		t.Fatal("missing GetModel was rendered or caught", f.events, err)
	}
	f = smallTypeModPagePrepared(t)
	f.s.SiteID = legacy.TextFromString("01000")
	f.p.End = func() error { f.events = append(f.events, "end"); return cause }
	if err := LoadWAPSmallTypeModPage(f.s, f.p); err != cause || f.writes != 0 || f.events[len(f.events)-1] != "end" || f.model.SubclassName.String() != "loaded" {
		t.Fatal("raw site text comparison or Response.End changed", f.events, err)
	}
	f.p.End = func() error { return nil }
	if err := LoadWAPSmallTypeModPage(f.s, f.p); err != nil || f.writes != 1 {
		t.Fatal("controlled nonaborting End did not continue original source", err)
	}
}

func TestWAPSmallTypeModNumericFallbackAndCatchBoundaries(t *testing.T) {
	x := legacy.TextFromString
	for _, order := range []legacy.Text{nil, {}, x("bad"), x("1.9"), x("9223372036854775808")} {
		f := smallTypeModPagePrepared(t)
		f.values["ordernum"] = order
		if err := LoadWAPSmallTypeModPage(f.s, f.p); err != nil || f.writes != 1 || f.model.Rank != 41 || slices.Contains(f.events, "set:rank") {
			t.Fatal("Mod nonnumeric rank did not retain loaded rank", order, f.events, err)
		}
	}
	cause := errors.New("numeric parse stop")
	f := smallTypeModPagePrepared(t)
	f.p.IsNumeric = func(legacy.Text) (bool, error) { return true, nil }
	f.p.ParseInt64 = func(v legacy.Text) (int64, error) {
		if v.String() == "3" {
			return 0, cause
		}
		return legacy.ParseCLRInt64ZhCN(v)
	}
	if err := LoadWAPSmallTypeModPage(f.s, f.p); err != cause || f.model.SubclassName.String() != "  raw<&>  " || f.model.Rank != 41 || f.writes != 0 || slices.Contains(f.events, "exception") {
		t.Fatal("rank parse entered save catch", f.events, err)
	}
	f = smallTypeModPagePrepared(t)
	f.values["id"] = x("invalid")
	if err := LoadWAPSmallTypeModPage(f.s, f.p); err == nil || f.s.BLL != f.owner || slices.Contains(f.events, "get-model") || slices.Contains(f.events, "exception") {
		t.Fatal("id parse order changed", f.events, err)
	}
}

func TestWAPSmallTypeModEmptyNullNameUpdateAndPendingCatch(t *testing.T) {
	x := legacy.TextFromString
	f := smallTypeModPagePrepared(t)
	f.values["subjectname"] = x(" \t\u3000 ")
	if err := LoadWAPSmallTypeModPage(f.s, f.p); err != nil || f.s.INFO.String() != "NULL" || f.writes != 0 || f.model.Rank != 3 || f.model.SubclassName.String() != " \t\u3000 " {
		t.Fatal("blank name validation moved before setters", f.events, err)
	}
	f = smallTypeModPagePrepared(t)
	f.values["subjectname"] = nil
	if err := LoadWAPSmallTypeModPage(f.s, f.p); err != nil || f.s.ERROR.String() != "formatted:controlled-error" || f.s.INFO.String() != "" || f.writes != 0 {
		t.Fatal("Trim null did not enter the original save catch", f.events, err)
	}
	cause := errors.New("update failure")
	f = smallTypeModPagePrepared(t)
	f.p.Update = func(any, *WAPSmallTypeModel) error { return cause }
	if err := LoadWAPSmallTypeModPage(f.s, f.p); err != nil || f.s.ERROR.String() != "formatted:controlled-error" || f.s.INFO.String() != "" || f.events[len(f.events)-1] != "error-format" {
		t.Fatal("Update catch or no-reload changed", f.events, err)
	}
	f = smallTypeModPagePrepared(t)
	f.p.Update = nil
	if err := LoadWAPSmallTypeModPage(f.s, f.p); !errors.Is(err, ErrWAPSmallTypeListPending) || f.s.INFO.String() != "" || slices.Contains(f.events, "exception") {
		t.Fatal("pending Update became success or a formatted exception", f.events, err)
	}
	f = smallTypeModPagePrepared(t)
	f.p.Update = func(any, *WAPSmallTypeModel) error { return cause }
	f.p.IsPending = func(err error) bool { return err == cause }
	if err := LoadWAPSmallTypeModPage(f.s, f.p); err != cause || slices.Contains(f.events, "exception") {
		t.Fatal("external pending failure swallowed", f.events, err)
	}
}

func TestWAPSmallTypeModReceiverEvaluationBeforeArguments(t *testing.T) {
	f := smallTypeModPagePrepared(t)
	originalParse := f.p.ParseInt64
	f.p.ParseInt64 = func(v legacy.Text) (int64, error) {
		if v.String() == "+00231" {
			f.s.BLL = "changed-after-receiver-load"
		}
		return originalParse(v)
	}
	originalGet := f.p.GetModel
	f.p.GetModel = func(owner any, id int64) (*WAPSmallTypeModel, error) {
		m, err := originalGet(owner, id)
		f.s.BLL = f.owner
		return m, err
	}
	originalRequest := f.p.RequestValue
	f.p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if name.String() == "subjectname" {
			f.s.BookVo = &WAPSmallTypeModel{SiteID: 1000}
		}
		return originalRequest(name)
	}
	originalSet := f.p.SetText
	f.p.SetText = func(m *WAPSmallTypeModel, name string, v legacy.Text) error {
		err := originalSet(m, name, v)
		f.s.BookVo = f.model
		return err
	}
	if err := LoadWAPSmallTypeModPage(f.s, f.p); err != nil || f.writes != 1 || f.model.SubclassName.String() != "  raw<&>  " {
		t.Fatal("BLL/model receiver was read after argument evaluation", f.events, err)
	}
	if err := LoadWAPSmallTypeMod(nil, WAPHomepageSteps{}, WAPSmallTypeModPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil lifecycle state accepted", err)
	}
}
