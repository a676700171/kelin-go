package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type linkClassConfigAllFixture struct {
	s      *WAPLinkClassConfigAllState
	p      WAPLinkClassConfigAllPageSteps
	values map[string]legacy.Text
	events []string
	sql    legacy.Text
	owner  *struct{ id int }
}

func newLinkClassConfigAllFixture(t *testing.T) *linkClassConfigAllFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPLinkClassConfigAllState(func(key legacy.Text) (legacy.Text, error) {
		if key.String() != "InstanceName" {
			t.Fatal(key)
		}
		return x("unused-instance"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f := &linkClassConfigAllFixture{s: s, owner: &struct{ id int }{7}, values: map[string]legacy.Text{
		"action": x("gomod"), "page": x("raw-page"), "chkall": x("no"),
	}}
	for i := range 8 {
		f.values["top"+strconv.Itoa(i)] = x("submitted" + strconv.Itoa(i))
	}
	f.s.Class = &WAPClassModel{Admin: x("|manager|"), SmallImg: x("bad| +001 |2|-5|hot|99|six|seven")}
	f.s.User, f.s.BLL = &WAPUserModel{ManagerLevel: x("03")}, f.owner
	f.s.SiteID, f.s.ClassID = x(" raw-site "), x("raw-class")
	f.p = WAPLinkClassConfigAllPageSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "read:"+key.String())
			return f.values[key.String()], nil
		},
		ClassText: func(class *WAPClassModel, name string) (legacy.Text, error) {
			f.events = append(f.events, "class:"+name)
			if class != f.s.Class {
				t.Fatal("stale class receiver")
			}
			if name == "adminusername" {
				return class.Admin, nil
			}
			if name != "smallimg" {
				t.Fatal(name)
			}
			return class.SmallImg, nil
		},
		Query: func() (legacy.Text, error) { f.events = append(f.events, "query"); return x("raw-back"), nil },
		CheckManager: func(allow, admin, back legacy.Text) error {
			f.events = append(f.events, "manager")
			if allow.String() != "03" || admin.String() != "|manager|" || back.String() != "raw-back" {
				t.Fatal(allow, admin, back)
			}
			return nil
		},
		SiteDefault: func(value legacy.Text, index int32) (legacy.Text, error) {
			f.events = append(f.events, "default:"+strconv.Itoa(int(index)))
			return legacy.WAPSiteDefault(value, index), nil
		},
		IsNumeric: func(value legacy.Text) (bool, error) {
			f.events = append(f.events, "numeric:"+value.String())
			return legacy.CLRIsNumericZhCN(value)
		},
		UserText: func(user any, name string) (legacy.Text, error) {
			f.events = append(f.events, "user:"+name)
			if name != "managerlvl" || user != f.s.User {
				t.Fatal(user, name)
			}
			return user.(*WAPUserModel).ManagerLevel, nil
		},
		MainBLL: func(state *WAPLinkClassConfigAllState) (any, error) {
			f.events = append(f.events, "main")
			if state != f.s {
				t.Fatal(state)
			}
			return state.BLL, nil
		},
		UpdateSQL: func(owner any, sql legacy.Text) (int64, error) {
			f.events = append(f.events, "update")
			if owner != f.owner {
				t.Fatal("saved MainBLL lost", owner)
			}
			f.sql = sql
			return 0, nil
		},
		ExceptionString: func(error) (legacy.Text, error) {
			f.events = append(f.events, "exception")
			return x("raw<Exception>&\r\nsecond line"), nil
		},
	}
	return f
}

func linkClassConfigAllLoadedPrefix() []string {
	events := []string{"read:action", "read:page", "class:adminusername", "query", "manager"}
	for i := range 8 {
		events = append(events, "class:smallimg", "default:"+strconv.Itoa(i))
	}
	return append(events, "numeric:bad", "numeric: +001 ", "numeric:2", "numeric:-5", "numeric:99")
}

func TestWAPLinkClassConfigAllConstructorIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("config-ad-null-twelve-text-stores-before-base", func(t *testing.T) {
		var events []string
		base := newWAPBaseState()
		s, err := newWAPLinkClassConfigAllState(func(key legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+key.String())
			return x("instance"), nil
		}, &wapLinkClassConfigAllConstructorHooks{
			Store: func(s *WAPLinkClassConfigAllState, name string, _ any) error {
				events = append(events, name)
				if s.WAPLoadBodyState != nil {
					t.Fatal("base initialized too early")
				}
				return nil
			},
			Base: func(s *WAPLinkClassConfigAllState) (*WAPLoadBodyState, error) {
				events = append(events, "base")
				if s.Ad != nil {
					t.Fatal("unused ad created")
				}
				for _, v := range s.Top {
					if v == nil || len(v) != 0 {
						t.Fatal(s.Top)
					}
				}
				return base, nil
			},
		})
		want := []string{"config:InstanceName", "a", "adVo", "action", "page", "INFO", "ERROR"}
		for i := range 8 {
			want = append(want, "top"+strconv.Itoa(i))
		}
		want = append(want, "base")
		if err != nil || s.WAPLoadBodyState != base || s.InstanceName.String() != "instance" || !slices.Equal(events, want) {
			t.Fatal(err, s, events)
		}
	})
	t.Run("config-failure-and-missing-config-precede-field-initialization", func(t *testing.T) {
		failure := errors.New("config failed")
		s, err := NewWAPLinkClassConfigAllState(func(legacy.Text) (legacy.Text, error) { return x("not-stored"), failure })
		if err != failure || s.InstanceName != nil || s.Action != nil || s.Top[0] != nil || s.WAPLoadBodyState != nil {
			t.Fatal(err, s)
		}
		s, err = NewWAPLinkClassConfigAllState(nil)
		if !errors.Is(err, ErrWAPLinkPending) || s.Action != nil || s.WAPLoadBodyState != nil {
			t.Fatal(err, s)
		}
	})
	t.Run("every-constructor-store-failure-keeps-assigned-prefix", func(t *testing.T) {
		names := []string{"a", "adVo", "action", "page", "INFO", "ERROR"}
		for i := range 8 {
			names = append(names, "top"+strconv.Itoa(i))
		}
		for stopIndex, stop := range names {
			failure, n := errors.New("store failure"), 0
			s, err := newWAPLinkClassConfigAllState(func(legacy.Text) (legacy.Text, error) { return x("instance"), nil },
				&wapLinkClassConfigAllConstructorHooks{Store: func(_ *WAPLinkClassConfigAllState, name string, _ any) error {
					n++
					if name == stop {
						return failure
					}
					return nil
				}, Base: func(*WAPLinkClassConfigAllState) (*WAPLoadBodyState, error) {
					t.Fatal("base after failed store")
					return nil, nil
				}})
			if err != failure || n != stopIndex+1 || s.WAPLoadBodyState != nil || s.InstanceName.String() != "instance" {
				t.Fatal(stop, err, s, n)
			}
			fields := append([]legacy.Text{s.Action, s.Page, s.INFO, s.ERROR}, s.Top[:]...)
			for i, value := range fields {
				if (value != nil) != (i+2 <= stopIndex) {
					t.Fatal(stop, i, fields)
				}
			}
		}
	})
	t.Run("base-failure-retains-all-derived-fields-and-null-instance", func(t *testing.T) {
		failure := errors.New("base failed")
		s, err := newWAPLinkClassConfigAllState(func(legacy.Text) (legacy.Text, error) { return nil, nil },
			&wapLinkClassConfigAllConstructorHooks{Base: func(*WAPLinkClassConfigAllState) (*WAPLoadBodyState, error) { return newWAPBaseState(), failure }})
		if err != failure || s.InstanceName != nil || s.Top[7] == nil || s.WAPLoadBodyState != nil {
			t.Fatal(err, s)
		}
	})
}

func TestWAPLinkClassConfigAllPageIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("ordered-loaded-defaults-and-single-raw-sql-zero-row-success", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		want := linkClassConfigAllLoadedPrefix()
		for i := range 8 {
			want = append(want, "read:top"+strconv.Itoa(i))
		}
		want = append(want, "read:chkall", "main", "update")
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || !slices.Equal(f.events, want) ||
			f.sql.String() != "update [class] set smallimg='submitted0|submitted1|submitted2|submitted3|submitted4|submitted5|submitted6|submitted7' where userid= raw-site  and classid=raw-class" {
			t.Fatal(err, f.events, f.sql)
		}
		if f.s.Class.SmallImg.String() != "bad| +001 |2|-5|hot|99|six|seven" || f.s.Ad != nil {
			t.Fatal("model/cache overwritten", f.s)
		}
	})
	t.Run("only-exact-gomod-submits-but-all-actions-load-defaults", func(t *testing.T) {
		for _, action := range []legacy.Text{x("go"), x("GOMOD"), x("gomod "), x(""), nil} {
			f := newLinkClassConfigAllFixture(t)
			f.values["action"] = action
			if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || !slices.Equal(f.events, linkClassConfigAllLoadedPrefix()) || f.s.INFO.String() != "" {
				t.Fatal(action, err, f.events)
			}
			want := []string{"1", " +001 ", "2", "-5", "hot", "99", "six", "seven"}
			for i, value := range f.s.Top {
				if value.String() != want[i] {
					t.Fatal(i, f.s.Top)
				}
			}
		}
	})
	t.Run("default-adapters-preserve-null-smallimg-and-check-only-five-slots", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		f.values["action"] = x("go")
		f.s.Class.SmallImg = nil
		f.p.ClassText, f.p.SiteDefault, f.p.IsNumeric = nil, nil, nil
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil {
			t.Fatal(err)
		}
		for i, value := range f.s.Top {
			want := ""
			if i < 3 {
				want = "1"
			}
			if i == 3 || i == 5 {
				want = "0"
			}
			if value == nil || value.String() != want {
				t.Fatal(i, f.s.Top)
			}
		}
	})
	t.Run("fresh-class-smallimg-read-for-every-loaded-slot", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		f.values["action"] = x("go")
		original := f.p.SiteDefault
		f.p.SiteDefault = func(value legacy.Text, index int32) (legacy.Text, error) {
			if index == 1 && value.String() != "8|7|6|5|new|4|changed-six|changed-seven" {
				t.Fatal("smallimg was snapshotted", value)
			}
			if index == 0 {
				f.s.Class = &WAPClassModel{SmallImg: x("8|7|6|5|new|4|changed-six|changed-seven")}
			}
			return original(value, index)
		}
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || f.s.Top[0].String() != "1" || f.s.Top[1].String() != "7" || f.s.Top[7].String() != "changed-seven" {
			t.Fatal(err, f.s.Top)
		}
	})
	t.Run("manager-admin-operand-captured-before-query-mutates-class", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		f.p.Query = func() (legacy.Text, error) { f.s.Class.Admin = x("replacement"); return x("raw-back"), nil }
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("numeric-callback-order-and-later-live-slot-mutation", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		f.values["action"] = x("go")
		original, n := f.p.IsNumeric, 0
		f.p.IsNumeric = func(value legacy.Text) (bool, error) {
			n++
			if n == 1 {
				f.s.Top[1] = x(" +0009 ")
			}
			return original(value)
		}
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || n != 5 || f.s.Top[1].String() != " +0009 " {
			t.Fatal(err, f.s.Top, f.events)
		}
	})
	t.Run("checkbox-case-and-padding-stay-single-no-user-read", func(t *testing.T) {
		for _, value := range []legacy.Text{x("YES"), x(" yes"), x("yes "), x(""), nil} {
			f := newLinkClassConfigAllFixture(t)
			f.values["chkall"], f.s.User = value, nil
			if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || !strings.HasSuffix(f.sql.String(), " and classid=raw-class") || slices.Contains(f.events, "user:managerlvl") || f.s.INFO.String() != "OK" {
				t.Fatal(value, err, f.events)
			}
		}
	})
	t.Run("all-00-short-circuit-vs-01-double-read-and-site-scoped-subquery", func(t *testing.T) {
		for _, role := range []string{"00", "01"} {
			f := newLinkClassConfigAllFixture(t)
			f.values["chkall"] = x("yes")
			f.s.User.(*WAPUserModel).ManagerLevel = x(role)
			if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || !strings.HasSuffix(f.sql.String(), "' where userid= raw-site  and typeid =(select top 1 typeid from [systype] where typepath='link/index.aspx')") {
				t.Fatal(role, err, f.sql)
			}
			n := 0
			for _, event := range f.events {
				if event == "user:managerlvl" {
					n++
				}
			}
			want := 1
			if role == "01" {
				want = 2
			}
			if n != want {
				t.Fatal(role, f.events)
			}
		}
	})
	t.Run("lower-manager-exact-yes-has-no-write-but-ok", func(t *testing.T) {
		for _, role := range []legacy.Text{x("03"), x("00 "), x(" 01"), nil} {
			f := newLinkClassConfigAllFixture(t)
			f.values["chkall"] = x("yes")
			f.s.User.(*WAPUserModel).ManagerLevel = role
			f.p.MainBLL, f.p.UpdateSQL = nil, nil
			f.s.BLL = nil
			if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || f.sql != nil || f.s.INFO.String() != "OK" || slices.Contains(f.events, "main") {
				t.Fatal(role, err, f.events)
			}
		}
	})
	t.Run("second-role-read-uses-replacement-live-user", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		f.values["chkall"] = x("yes")
		n := 0
		first := f.s.User
		f.p.UserText = func(user any, name string) (legacy.Text, error) {
			n++
			if name != "managerlvl" {
				t.Fatal(name)
			}
			if n == 1 {
				if user != first {
					t.Fatal(user)
				}
				f.s.User = &WAPUserModel{ManagerLevel: x("01")}
				return x("03"), nil
			}
			if user != f.s.User {
				t.Fatal("stale user")
			}
			return user.(*WAPUserModel).ManagerLevel, nil
		}
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || n != 2 || f.sql == nil {
			t.Fatal(err, f.events)
		}
	})
	t.Run("submitted-null-pipes-apostrophes-not-revalidated-and-text-captured-before-checkbox", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		f.values["top0"], f.values["top1"], f.values["top7"] = nil, x("raw'|extra"), legacy.Text{0xd800}
		original := f.p.RequestValue
		f.p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "chkall" {
				f.s.Top[1] = x("later-replaced")
			}
			return original(key)
		}
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil {
			t.Fatal(err)
		}
		want := concatWAPGateText(x("update [class] set smallimg='|raw'|extra|submitted2|submitted3|submitted4|submitted5|submitted6|"), legacy.Text{0xd800}, x("' where userid= raw-site  and classid=raw-class"))
		if !slices.Equal(f.sql, want) || f.s.Top[1].String() != "later-replaced" {
			t.Fatal(f.sql, f.s.Top)
		}
	})
	t.Run("saved-main-before-rhs-live-site-class-with-no-local-cache-update", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		f.p.MainBLL = func(s *WAPLinkClassConfigAllState) (any, error) {
			old := s.BLL
			s.BLL = "replacement"
			s.SiteID, s.ClassID = x("new-site"), x("new-class")
			return old, nil
		}
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || !strings.HasSuffix(f.sql.String(), "userid=new-site and classid=new-class") || f.s.BLL != "replacement" {
			t.Fatal(err, f.sql)
		}
	})
	t.Run("default-saved-main-and-user-accessors", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		f.values["chkall"] = x("yes")
		f.s.User.(*WAPUserModel).ManagerLevel = x("01")
		f.p.MainBLL, f.p.UserText = nil, nil
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || f.sql == nil || f.s.INFO.String() != "OK" {
			t.Fatal(err, f.sql)
		}
	})
	t.Run("null-class-after-two-reads-not-in-submission-catch", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		f.s.Class = nil
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != legacy.ErrCLRNullString || !slices.Equal(f.events, []string{"read:action", "read:page"}) || f.s.ERROR.String() != "" {
			t.Fatal(err, f.events)
		}
	})
	t.Run("outside-catch-prefix-failures-never-format-error", func(t *testing.T) {
		for _, stage := range []string{"action", "page", "admin", "query", "manager", "default", "numeric"} {
			f := newLinkClassConfigAllFixture(t)
			failure := errors.New(stage)
			switch stage {
			case "action", "page":
				original := f.p.RequestValue
				f.p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
					if key.String() == stage {
						return x("not-assigned"), failure
					}
					return original(key)
				}
			case "admin":
				f.p.ClassText = func(*WAPClassModel, string) (legacy.Text, error) { return nil, failure }
			case "query":
				f.p.Query = func() (legacy.Text, error) { return nil, failure }
			case "manager":
				f.p.CheckManager = func(legacy.Text, legacy.Text, legacy.Text) error { return failure }
			case "default":
				f.p.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { return nil, failure }
			case "numeric":
				f.p.IsNumeric = func(legacy.Text) (bool, error) { return false, failure }
			}
			if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != failure || slices.Contains(f.events, "exception") || f.s.ERROR.String() != "" || f.sql != nil {
				t.Fatal(stage, err, f.events)
			}
		}
	})
	t.Run("loaded-default-failure-keeps-only-assigned-top-prefix", func(t *testing.T) {
		for stop := range 8 {
			f := newLinkClassConfigAllFixture(t)
			failure := errors.New("loaded default failed")
			f.p.SiteDefault = func(_ legacy.Text, index int32) (legacy.Text, error) {
				if int(index) == stop {
					return x("not-assigned"), failure
				}
				return x("loaded" + strconv.Itoa(int(index))), nil
			}
			if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != failure {
				t.Fatal(err)
			}
			for i, value := range f.s.Top {
				want := ""
				if i < stop {
					want = "loaded" + strconv.Itoa(i)
				}
				if value.String() != want {
					t.Fatal(stop, i, f.s.Top)
				}
			}
		}
	})
	t.Run("each-submitted-field-failure-keeps-mixed-loaded-and-submitted-prefix", func(t *testing.T) {
		for stop := range 8 {
			f := newLinkClassConfigAllFixture(t)
			failure, original := errors.New("submitted read failed"), f.p.RequestValue
			f.p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
				if key.String() == "top"+strconv.Itoa(stop) {
					return x("not-assigned"), failure
				}
				return original(key)
			}
			if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || f.s.ERROR.String() != "raw<Exception>&\r\nsecond line" || f.sql != nil {
				t.Fatal(err, f.events)
			}
			loaded := []string{"1", " +001 ", "2", "-5", "hot", "99", "six", "seven"}
			for i, value := range f.s.Top {
				want := loaded[i]
				if i < stop {
					want = "submitted" + strconv.Itoa(i)
				}
				if value.String() != want {
					t.Fatal(stop, i, f.s.Top)
				}
			}
		}
	})
	t.Run("checkbox-role-main-write-failures-use-raw-exception-error-not-info", func(t *testing.T) {
		for _, stage := range []string{"checkbox", "role", "main", "update"} {
			f := newLinkClassConfigAllFixture(t)
			failure := errors.New(stage)
			switch stage {
			case "checkbox":
				original := f.p.RequestValue
				f.p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
					if key.String() == "chkall" {
						return nil, failure
					}
					return original(key)
				}
			case "role":
				f.values["chkall"] = x("yes")
				f.p.UserText = func(any, string) (legacy.Text, error) { return nil, failure }
			case "main":
				f.p.MainBLL = func(*WAPLinkClassConfigAllState) (any, error) { return nil, failure }
			case "update":
				f.p.UpdateSQL = func(any, legacy.Text) (int64, error) { return 11, failure }
			}
			f.p.ExceptionString = func(err error) (legacy.Text, error) {
				if err != failure {
					t.Fatal(err)
				}
				return x("raw<Exception>&\r\nsecond line"), nil
			}
			if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || f.s.ERROR.String() != "raw<Exception>&\r\nsecond line" || f.s.INFO.String() != "" {
				t.Fatal(stage, err, f.s)
			}
		}
	})
	t.Run("exact-yes-null-and-typed-null-user-is-caught-no-update", func(t *testing.T) {
		for _, user := range []any{nil, (*WAPUserModel)(nil)} {
			f := newLinkClassConfigAllFixture(t)
			f.values["chkall"], f.s.User = x("yes"), user
			f.p.ExceptionString = func(err error) (legacy.Text, error) {
				if err != legacy.ErrCLRNullString {
					t.Fatal(err)
				}
				return x("null-user"), nil
			}
			if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || f.s.ERROR.String() != "null-user" || f.sql != nil {
				t.Fatal(err, f.events)
			}
		}
	})
	t.Run("null-main-does-not-call-update-and-zero-negative-result-ignored", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		f.s.BLL = (*struct{ id int })(nil)
		f.p.ExceptionString = func(err error) (legacy.Text, error) {
			if err != legacy.ErrCLRNullString {
				t.Fatal(err)
			}
			return x("null-main"), nil
		}
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || f.s.ERROR.String() != "null-main" || f.sql != nil {
			t.Fatal(err, f.events)
		}
		f = newLinkClassConfigAllFixture(t)
		f.p.UpdateSQL = func(any, legacy.Text) (int64, error) { return -1, nil }
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != nil || f.s.INFO.String() != "OK" {
			t.Fatal(err)
		}
	})
	t.Run("pending-and-terminal-never-become-hosted-exception-text", func(t *testing.T) {
		for _, kind := range []string{"builtin", "custom", "terminal"} {
			f := newLinkClassConfigAllFixture(t)
			failure := errors.New(kind)
			if kind == "builtin" {
				failure = fmt.Errorf("%w: finite class write", ErrWAPLinkPending)
			}
			if kind == "custom" {
				f.p.IsPending = func(err error) bool { return err == failure }
			}
			if kind == "terminal" {
				f.p.IsTerminal = func(err error) bool { return err == failure }
			}
			f.p.UpdateSQL = func(any, legacy.Text) (int64, error) { return 0, failure }
			if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != failure || f.s.ERROR.String() != "" || slices.Contains(f.events, "exception") {
				t.Fatal(err, f.events)
			}
		}
	})
	t.Run("missing-exception-capture-keeps-original-failure-as-pending", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		failure := errors.New("native uncaptured")
		f.p.ExceptionString = nil
		f.p.UpdateSQL = func(any, legacy.Text) (int64, error) { return 0, failure }
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); !errors.Is(err, ErrWAPLinkPending) || !errors.Is(err, failure) || f.s.ERROR.String() != "" {
			t.Fatal(err, f.s)
		}
	})
	t.Run("exception-formatter-failure-keeps-prior-error-and-propagates", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		failure := errors.New("formatter failed")
		f.s.ERROR = x("retained")
		f.p.UpdateSQL = func(any, legacy.Text) (int64, error) { return 0, errors.New("write failed") }
		f.p.ExceptionString = func(error) (legacy.Text, error) { return x("not-assigned"), failure }
		if err := LoadWAPLinkClassConfigAllPage(f.s, f.p); err != failure || f.s.ERROR.String() != "retained" {
			t.Fatal(err, f.s.ERROR)
		}
	})
	t.Run("base-bootstrap-failure-prevents-derived-and-invalid-frames-call-nothing", func(t *testing.T) {
		f := newLinkClassConfigAllFixture(t)
		failure := errors.New("bootstrap failed")
		base := WAPHomepageSteps{Bootstrap: WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) { return nil, failure }}}
		if err := LoadWAPLinkClassConfigAll(f.s, base, f.p); err != failure || len(f.events) != 0 {
			t.Fatal(err, f.events)
		}
		for _, s := range []*WAPLinkClassConfigAllState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
			if err := LoadWAPLinkClassConfigAllPage(s, f.p); err != legacy.ErrCLRNullString || len(f.events) != 0 {
				t.Fatal(err)
			}
			if err := LoadWAPLinkClassConfigAll(s, base, f.p); err != legacy.ErrCLRNullString {
				t.Fatal(err)
			}
		}
	})
}
