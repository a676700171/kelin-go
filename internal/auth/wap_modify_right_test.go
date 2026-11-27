package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type rightPageFixture struct {
	s       *WAPModifyRightState
	p       WAPModifyRightPageSteps
	events  []string
	values  map[string]legacy.Text
	version string
	sql     legacy.Text
}

func rightFixture(t *testing.T) *rightPageFixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPModifyRightState(func(legacy.Text) (legacy.Text, error) { return x("saved-main"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.UserID, s.SiteID, s.SID, s.HTTPStart = x("007"), x(" +001000 "), x("SID&raw"), x("/root/")
	u, site := NewWAPUserModel(), NewWAPUserModel()
	u.ManagerLevel = x("01")
	if err := site.Set("siteRight", int64(-17)); err != nil {
		t.Fatal(err)
	}
	s.User, s.Site = u, site
	f := &rightPageFixture{s: s, version: "1", values: map[string]legacy.Text{"action": x("display"), "siteright": x("1")}}
	f.p = WAPModifyRightPageSteps{
		IsCheckUserManager: func(id, level, admin, back legacy.Text) error {
			f.events = append(f.events, "manager")
			if id.String() != "007" || level.String() != "01" || admin == nil || len(admin) != 0 || back.String() != "admin/basesitemodifywml.aspx?siteid= +001000 " {
				t.Fatal(id, level, admin, back)
			}
			return nil
		},
		CheckFunction: func(feature legacy.Text, page int64) error {
			f.events = append(f.events, "function")
			if feature.String() != "rol" || page != 3 {
				t.Fatal(feature, page)
			}
			return nil
		},
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "request:"+name.String())
			return f.values[name.String()], nil
		},
		UserNumber: func(owner any, name string) (int64, error) {
			f.events = append(f.events, "site-number")
			if owner != site || name != "siteRight" {
				t.Fatal(owner, name)
			}
			return WAPUserModelAccessors().UserNumber(owner, name)
		},
		KLVersion: func() (legacy.Text, error) { f.events = append(f.events, "version"); return x(f.version), nil },
		Redirect: func(url legacy.Text) error {
			f.events = append(f.events, "redirect")
			if url.String() != "/root/bbs/smalltypelist.aspx?siteid= +001000 &systype=card&sid=SID&raw" {
				t.Fatal(url)
			}
			return nil
		},
		End:       func() error { f.events = append(f.events, "end"); return nil },
		UpdateSQL: func(sql legacy.Text) error { f.events = append(f.events, "main-write"); f.sql = sql; return nil },
		ExceptionText: func(error) (legacy.Text, error) {
			f.events = append(f.events, "exception")
			return x("full-native"), nil
		},
		ErrorToString: func(v legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "error-format")
			return append(x("formatted:"), v...), nil
		},
	}
	return f
}

func TestWAPModifyRightConstructorOrderPartialAssignmentsAndUnusedBuilder(t *testing.T) {
	var events []string
	base := newWAPBaseState()
	b := legacy.TextFromString("builder")
	h := &wapModifyRightConstructorHooks{
		Config: func(key legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+key.String())
			return legacy.TextFromString("saved"), nil
		},
		Store: func(_ *WAPModifyRightState, name string, _ legacy.Text) error {
			events = append(events, "store:"+name)
			return nil
		},
		Builder: func(*WAPModifyRightState) (*legacy.Text, error) { events = append(events, "builder"); return &b, nil },
		Base: func(*WAPModifyRightState) (*WAPLoadBodyState, error) {
			events = append(events, "base")
			return base, nil
		},
	}
	s, err := newWAPModifyRightState(h)
	want := []string{"config:InstanceName", "store:a", "store:INFO", "store:ERROR", "builder", "store:action", "store:siteright", "base"}
	if err != nil || !reflect.DeepEqual(events, want) || s.StrHTML != &b || s.WAPLoadBodyState != base || s.SiteRight.String() != "0" || s.Action == nil || s.INFO == nil || s.ERROR == nil {
		t.Fatal(events, s, err)
	}
	failure := errors.New("builder failure")
	h.Builder = func(*WAPModifyRightState) (*legacy.Text, error) { return nil, failure }
	s, err = newWAPModifyRightState(h)
	if err != failure || s.INFO == nil || s.Action != nil || s.SiteRight != nil || s.WAPLoadBodyState != nil {
		t.Fatal(s, err)
	}
}

func TestWAPModifyRightDisplayPreservesOriginalGateAndReadOrder(t *testing.T) {
	f := rightFixture(t)
	if err := LoadWAPModifyRightPage(f.s, f.p); err != nil || f.s.SiteRight.String() != "-17" || f.sql != nil || f.s.INFO.String() != "" {
		t.Fatal(f.s, err)
	}
	want := []string{"manager", "function", "request:action", "site-number", "version", "version"}
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events)
	}
}

func TestWAPModifyRightVersionsTwoThreeRedirectBeforeSave(t *testing.T) {
	for _, version := range []string{"2", "3"} {
		f := rightFixture(t)
		f.version = version
		if err := LoadWAPModifyRightPage(f.s, f.p); err != nil || f.sql != nil || f.s.SiteRight.String() != "-17" || f.events[len(f.events)-1] != "end" {
			t.Fatal(version, f.events, err)
		}
		want := []string{"manager", "function", "request:action", "site-number", "version"}
		if version == "3" {
			want = append(want, "version")
		}
		want = append(want, "redirect", "end")
		if !reflect.DeepEqual(f.events, want) {
			t.Fatal(version, f.events)
		}
	}
	f := rightFixture(t)
	f.version = "2"
	abort := errors.New("original Redirect abort")
	f.p.Redirect = func(legacy.Text) error { return abort }
	f.p.End = func() error { t.Fatal("End after aborted Redirect"); return nil }
	if err := LoadWAPModifyRightPage(f.s, f.p); err != abort {
		t.Fatal(err)
	}
	f = rightFixture(t)
	f.version, f.values["action"] = "2", legacy.TextFromString("gomod")
	if err := LoadWAPModifyRightPage(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || !reflect.DeepEqual(f.events[len(f.events)-4:], []string{"redirect", "end", "request:siteright", "main-write"}) {
		t.Fatal("nonaborting controlled receivers changed source continuation", f.events, err)
	}
}

func TestWAPModifyRightAdmissionAndFunctionFailuresDoNotReadAction(t *testing.T) {
	for _, stage := range []string{"manager", "function"} {
		f := rightFixture(t)
		failure := errors.New(stage)
		if stage == "manager" {
			f.p.IsCheckUserManager = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return failure }
		} else {
			f.p.CheckFunction = func(legacy.Text, int64) error { return failure }
		}
		f.p.RequestValue = func(legacy.Text) (legacy.Text, error) { t.Fatal("action before admission/function"); return nil, nil }
		if err := LoadWAPModifyRightPage(f.s, f.p); err != failure || f.s.SiteRight.String() != "0" || f.s.Action.String() != "" {
			t.Fatal(stage, f.s, err)
		}
	}
}

func TestWAPModifyRightRawSaveNotBooleanParseOrUserOnlyScope(t *testing.T) {
	for _, value := range []legacy.Text{nil, {}, legacy.TextFromString(" -32768 "), legacy.TextFromString("7"), legacy.TextFromString("1;raw'"), {0xd800}} {
		f := rightFixture(t)
		f.values["action"], f.values["siteright"] = legacy.TextFromString("gomod"), value
		if err := LoadWAPModifyRightPage(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || !reflect.DeepEqual(f.s.SiteRight, value) {
			t.Fatal(f.s, err)
		}
		want := concatWAPGateText(legacy.TextFromString("update [user] set siteright="), value, legacy.TextFromString(" where siteid= +001000 "))
		if !reflect.DeepEqual(f.sql, want) || f.s.Site.(*WAPUserModel).SiteRight != -17 {
			t.Fatal("raw SQL/siteVo changed", f.sql, want)
		}
	}
}

func TestWAPModifyRightWriteFailureCaughtWithoutReloadOrSiteMutation(t *testing.T) {
	f := rightFixture(t)
	f.values["action"] = legacy.TextFromString("gomod")
	f.p.UpdateSQL = func(legacy.Text) error {
		f.events = append(f.events, "main-write")
		return errors.New("after committed command")
	}
	if err := LoadWAPModifyRightPage(f.s, f.p); err != nil || f.s.ERROR.String() != "formatted:full-native" || f.s.INFO.String() != "" || f.s.SiteRight.String() != "1" || f.s.Site.(*WAPUserModel).SiteRight != -17 {
		t.Fatal(f.s, err)
	}
	if !reflect.DeepEqual(f.events[len(f.events)-3:], []string{"main-write", "exception", "error-format"}) {
		t.Fatal(f.events)
	}
}

func TestWAPModifyRightRequestFailureIsOutsideSaveCatch(t *testing.T) {
	f := rightFixture(t)
	f.values["action"] = legacy.TextFromString("gomod")
	request := f.p.RequestValue
	failure := errors.New("request read failed")
	f.p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
		if key.String() == "siteright" {
			return nil, failure
		}
		return request(key)
	}
	f.p.ExceptionText = func(error) (legacy.Text, error) { t.Fatal("request caught as SQL error"); return nil, nil }
	if err := LoadWAPModifyRightPage(f.s, f.p); err != failure || f.s.SiteRight.String() != "-17" || f.sql != nil {
		t.Fatal(f.s, err)
	}
}

func TestWAPModifyRightPendingAndCatchFailuresAreNotSuccessful(t *testing.T) {
	for _, stage := range []string{"write", "exception", "format"} {
		f := rightFixture(t)
		f.values["action"] = legacy.TextFromString("gomod")
		failure := errors.New(stage)
		f.p.UpdateSQL = func(legacy.Text) error { return failure }
		if stage == "write" {
			f.p.IsPending = func(err error) bool { return err == failure }
		} else if stage == "exception" {
			f.p.ExceptionText = func(error) (legacy.Text, error) { return nil, failure }
		} else {
			f.p.ErrorToString = func(legacy.Text) (legacy.Text, error) { return nil, failure }
		}
		if err := LoadWAPModifyRightPage(f.s, f.p); err != failure || f.s.INFO.String() != "" || f.s.ERROR.String() != "" {
			t.Fatal(stage, f.s, err)
		}
	}
}

func TestWAPModifyRightRequiredCallbacksAndInvalidReceiversStayPending(t *testing.T) {
	for _, s := range []*WAPModifyRightState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPModifyRightPage(s, WAPModifyRightPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	if _, err := NewWAPModifyRightState(nil); !errors.Is(err, ErrWAPModifyRightPending) {
		t.Fatal(err)
	}
	f := rightFixture(t)
	f.p.CheckFunction = nil
	if err := LoadWAPModifyRightPage(f.s, f.p); !errors.Is(err, ErrWAPModifyRightPending) {
		t.Fatal(err)
	}
	if err := LoadWAPModifyRight(nil, WAPHomepageSteps{}, WAPModifyRightPageSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}
