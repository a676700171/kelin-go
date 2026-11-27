package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type smallTypeDelPageFixture struct {
	s      *WAPSmallTypeDelState
	p      WAPSmallTypeDelPageSteps
	action legacy.Text
	query  map[string]legacy.Text
	form   legacy.Text
	owner  any
	events []string
	sql    legacy.Text
}

func smallTypeDelPagePrepared(t *testing.T) *smallTypeDelPageFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPSmallTypeDelState(func(legacy.Text) (legacy.Text, error) { return x("saved-page-instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.UserID = x(" +001000 "), x("0007")
	u := NewWAPUserModel()
	u.ManagerLevel = x("01")
	s.User = u
	owner := &struct{ Name string }{"base-main-bll"}
	s.BLL = owner
	f := &smallTypeDelPageFixture{s: s, owner: owner, action: x("godel"), query: map[string]legacy.Text{"id": x("+00231"), "page": x("page-raw"), "favtypeid": x("fav-raw")}}
	f.p.WAPSmallTypeListPageSteps = WAPSmallTypeListPageSteps{
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "request:"+name.String())
			if name.String() != "action" {
				t.Fatal("Del read a Query-only field through GetRequestValue", name)
			}
			return f.action, nil
		},
		QueryGet: func(name legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "query:"+name.String())
			return f.query[name.String()], nil
		},
		FormGet: func(name legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "form:"+name.String())
			if name.String() != "backurl" {
				t.Fatal("Del read a Query-only field from Form", name)
			}
			return f.form, nil
		},
		URLDecode: func(v legacy.Text) (legacy.Text, error) { f.events = append(f.events, "decode"); return v, nil },
		URLtoWAP:  func(v legacy.Text) (legacy.Text, error) { f.events = append(f.events, "url-to-wap"); return v, nil },
		IsNumeric: func(v legacy.Text) (bool, error) {
			f.events = append(f.events, "numeric:"+v.String())
			return legacy.CLRIsNumericZhCN(v)
		},
		UserText: func(model any, name string) (legacy.Text, error) {
			f.events = append(f.events, "user-level")
			if model != u || name != "managerlvl" {
				t.Fatal(model, name)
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
		ParseInt64: func(v legacy.Text) (int64, error) {
			f.events = append(f.events, "parse:"+v.String())
			return legacy.ParseCLRInt64ZhCN(v)
		},
		NewBLL: func(legacy.Text) (any, error) {
			t.Fatal("Del constructed a smallType BLL instead of using base MainBll")
			return nil, nil
		},
		ExceptionText: func(error) (legacy.Text, error) {
			t.Fatal("Del invented a catch")
			return nil, nil
		},
		GetList: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPSmallTypeList, error) {
			t.Fatal("Del invented a reload")
			return nil, nil
		},
	}
	f.p.Int64Text = func(n int64) (legacy.Text, error) {
		f.events = append(f.events, "format:"+strconv.FormatInt(n, 10))
		return legacy.FormatCLRMembershipInt64ZhCN(n)
	}
	f.p.UpdateSQL = func(receiver any, source legacy.Text) error {
		f.events = append(f.events, "update-sql")
		if receiver != f.owner {
			t.Fatal("Del replaced the already-saved base MainBll", receiver)
		}
		f.sql = source
		return nil
	}
	return f
}

func TestWAPSmallTypeDelConstructorOrderAndPartialFailure(t *testing.T) {
	var events []string
	h := &wapSmallTypeDelConstructorHooks{
		Config: func(name legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+name.String())
			return legacy.TextFromString("saved"), nil
		},
		Store: func(_ *WAPSmallTypeDelState, name string, _ legacy.Text) error {
			events = append(events, name)
			return nil
		},
		Base: func(s *WAPSmallTypeDelState) (*WAPLoadBodyState, error) {
			events = append(events, "base")
			if s.Page == nil || s.INFO == nil || s.WAPLoadBodyState != nil {
				t.Fatal("derived defaults did not precede base")
			}
			return newWAPBaseState(), nil
		},
	}
	s, err := newWAPSmallTypeDelState(h)
	want := []string{"config:InstanceName", "a", "action", "linkURL", "condition", "ERROR", "key", "favtypeid", "id", "backurl", "INFO", "page", "base"}
	if err != nil || !reflect.DeepEqual(events, want) || s.WAPLoadBodyState == nil || s.FavTypeID == nil || s.ID == nil || s.INFO == nil || len(s.INFO) != 0 {
		t.Fatal(events, s, err)
	}
	cause := errors.New("constructor stop")
	h.Store = func(_ *WAPSmallTypeDelState, name string, _ legacy.Text) error {
		if name == "id" {
			return cause
		}
		return nil
	}
	s, err = newWAPSmallTypeDelState(h)
	if err != cause || s.ID == nil || s.BackURL != nil || s.WAPLoadBodyState != nil {
		t.Fatal("constructor failed beyond its source prefix", s, err)
	}
}

func TestWAPSmallTypeDelPageOrderAndMainBLLCommand(t *testing.T) {
	f := smallTypeDelPagePrepared(t)
	if err := LoadWAPSmallTypeDelPage(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || f.s.ERROR.String() != "" || f.sql.String() != "delete  from wap2_smallType where siteid=1000 and systype='card' and id=231" || f.s.Page.String() != "page-raw" || f.s.FavTypeID.String() != "fav-raw" {
		t.Fatal(f.events, f.s, f.sql, err)
	}
	want := []string{"request:action", "query:backurl", "query:id", "query:page", "query:favtypeid", "query:backurl", "form:backurl", "decode", "url-to-wap", "numeric:+00231", "user-level", "manager", "parse: +001000 ", "format:1000", "parse:+00231", "format:231", "update-sql"}
	if !reflect.DeepEqual(f.events, want) || f.s.BackURL.String() != "admin/basesitemodifywml.aspx?siteid= +001000 " {
		t.Fatal("Del request/normalization/manager/command source order changed", f.events, f.s.BackURL)
	}
}

func TestWAPSmallTypeDelRepeatedQueryBackURLPrecedence(t *testing.T) {
	x := legacy.TextFromString
	for _, final := range []legacy.Text{nil, {}, x("second-query")} {
		f := smallTypeDelPagePrepared(t)
		f.action, f.form = x("del"), x("form-back")
		backReads := 0
		original := f.p.QueryGet
		f.p.QueryGet = func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "backurl" {
				f.events = append(f.events, "query:backurl")
				backReads++
				if backReads == 1 {
					return x("first-query-must-be-overwritten"), nil
				}
				return final, nil
			}
			return original(name)
		}
		if err := LoadWAPSmallTypeDelPage(f.s, f.p); err != nil || backReads != 2 || f.sql != nil {
			t.Fatal(f.events, err)
		}
		want := final
		if len(final) == 0 {
			want = f.form
		}
		if !slices.Equal(f.s.BackURL, want) || slices.Contains(f.events, "form:backurl") != (len(final) == 0) {
			t.Fatal("second backurl query/Form precedence changed", f.events, f.s.BackURL)
		}
	}
}

func TestWAPSmallTypeDelQueryOnlyIDNormalizationBeforeManager(t *testing.T) {
	x := legacy.TextFromString
	for _, id := range []legacy.Text{nil, {}, x("bad"), x("1.9"), x("9223372036854775808")} {
		f := smallTypeDelPagePrepared(t)
		f.query["id"] = id
		originalManager := f.p.IsCheckUserManager
		f.p.IsCheckUserManager = func(a, b, c, d legacy.Text) error {
			if f.s.ID.String() != "0" {
				t.Fatal("manager ran before original numeric fallback", f.s.ID)
			}
			return originalManager(a, b, c, d)
		}
		if err := LoadWAPSmallTypeDelPage(f.s, f.p); err != nil || f.sql.String() != "delete  from wap2_smallType where siteid=1000 and systype='card' and id=0" || f.s.INFO.String() != "OK" {
			t.Fatal(id, f.events, f.sql, err)
		}
	}
	for _, id := range []string{"-9223372036854775808", "9223372036854775807"} {
		f := smallTypeDelPagePrepared(t)
		f.query["id"] = x(id)
		if err := LoadWAPSmallTypeDelPage(f.s, f.p); err != nil || f.sql.String() != "delete  from wap2_smallType where siteid=1000 and systype='card' and id="+id {
			t.Fatal(id, f.sql, err)
		}
	}
}

func TestWAPSmallTypeDelExactActionsAndGodelallNoSQL(t *testing.T) {
	x := legacy.TextFromString
	for _, action := range []legacy.Text{nil, {}, x("del"), x("delall"), x("GODEL"), x("GODELALL"), x("unknown"), x("godelall")} {
		f := smallTypeDelPagePrepared(t)
		f.action = action
		f.s.SiteID = x("invalid-site-that-noop-must-not-parse")
		f.p.ParseInt64 = func(legacy.Text) (int64, error) {
			t.Fatal("confirmation/no-op godelall parsed an argument")
			return 0, nil
		}
		f.p.UpdateSQL = func(any, legacy.Text) error { t.Fatal("godelall/confirmation performed a DELETE"); return nil }
		if err := LoadWAPSmallTypeDelPage(f.s, f.p); err != nil {
			t.Fatal(action, err)
		}
		want := ""
		if action.String() == "godelall" {
			want = "OK"
		}
		if f.s.INFO.String() != want || f.events[len(f.events)-1] != "manager" {
			t.Fatal("exact action/no-op dispatch changed", action, f.events, f.s.INFO)
		}
	}
	s := &WAPSmallTypeDelState{}
	if err := DeleteAllWAPSmallTypeList(s, WAPSmallTypeDelPageSteps{}); err != nil || s.INFO.String() != "OK" {
		t.Fatal("godelall gained a base/BLL/SQL dependency", s, err)
	}
}

func TestWAPSmallTypeDelManagerParseAndUpdateFailuresHaveNoCatch(t *testing.T) {
	cause := errors.New("source failure")
	f := smallTypeDelPagePrepared(t)
	f.p.IsCheckUserManager = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return cause }
	if err := LoadWAPSmallTypeDelPage(f.s, f.p); err != cause || f.sql != nil || f.s.INFO.String() != "" || slices.Contains(f.events, "parse: +001000 ") {
		t.Fatal("manager failure crossed command boundary", f.events, err)
	}
	f = smallTypeDelPagePrepared(t)
	f.p.ParseInt64 = func(legacy.Text) (int64, error) { return 0, cause }
	if err := LoadWAPSmallTypeDelPage(f.s, f.p); err != cause || f.sql != nil || f.s.INFO.String() != "" || f.s.ERROR.String() != "" {
		t.Fatal("Del parse failure was caught/successful", f.events, err)
	}
	f = smallTypeDelPagePrepared(t)
	f.p.UpdateSQL = func(any, legacy.Text) error { return cause }
	if err := LoadWAPSmallTypeDelPage(f.s, f.p); err != cause || f.s.INFO.String() != "" || f.s.ERROR.String() != "" {
		t.Fatal("Del UpdateSQL failure was caught or ignored", err)
	}
	f = smallTypeDelPagePrepared(t)
	f.p.UpdateSQL = nil
	if err := LoadWAPSmallTypeDelPage(f.s, f.p); !errors.Is(err, ErrWAPSmallTypeListPending) || f.s.INFO.String() != "" {
		t.Fatal("pending writer became INFO=OK", err)
	}
}

func TestWAPSmallTypeDelNullReceiverAfterArgumentsAndCapturedOwner(t *testing.T) {
	f := smallTypeDelPagePrepared(t)
	f.s.BLL = (*struct{ N int })(nil)
	if err := LoadWAPSmallTypeDelPage(f.s, f.p); !errors.Is(err, legacy.ErrCLRNullString) || f.sql != nil || !reflect.DeepEqual(f.events[len(f.events)-4:], []string{"parse: +001000 ", "format:1000", "parse:+00231", "format:231"}) {
		t.Fatal("null MainBll checked before argument evaluation", f.events, err)
	}
	f = smallTypeDelPagePrepared(t)
	parse := f.p.ParseInt64
	f.p.ParseInt64 = func(v legacy.Text) (int64, error) { f.s.BLL = nil; return parse(v) }
	if err := LoadWAPSmallTypeDelPage(f.s, f.p); err != nil || f.sql == nil || f.s.INFO.String() != "OK" {
		t.Fatal("Del reread MainBll after evaluating SQL arguments", f.events, err)
	}
	if err := LoadWAPSmallTypeDel(nil, WAPHomepageSteps{}, WAPSmallTypeDelPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil lifecycle state accepted", err)
	}
	if err := DeleteAllWAPSmallTypeList(nil, WAPSmallTypeDelPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("godelall null this accepted", err)
	}
}
