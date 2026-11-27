package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// SOURCE contracts only. These callbacks are not native WebForms, SQL, or
// culture oracles, and do not qualify the later HTTP/control lifecycle.
type desktopViewUserFixture struct {
	t                         *testing.T
	s                         *LinkDesktopViewUserState
	static                    *LinkDesktopViewUserStatics
	p                         LinkDesktopViewUserPageSteps
	events                    []string
	fail                      string
	failure                   error
	command, lower, requestID legacy.Text
	level, expectedWhere      legacy.Text
	postback                  bool
	page, bll, repeater, data any
	setterWant                any
	first, second, span       *int
	nowCalls, readCalls       int
	siteCalls, repeaterCalls  int
	milliseconds              float64
	formatted                 legacy.Text
	afterFirstStaticRead      func()
}

func newDesktopViewUserFixture(t *testing.T) *desktopViewUserFixture {
	x := legacy.TextFromString
	f := &desktopViewUserFixture{
		t: t, failure: errors.New("viewUser SOURCE boundary"),
		events: []string{},
		s: &LinkDesktopViewUserState{BasePageState: &BasePageState{},
			InstanceName: x("instance"), CommandType: x("old command"),
			CommandResult: x("old result"), Domain: x("old domain"), LoadPageTime: x("old time")},
		static:  NewLinkDesktopViewUserStatics(),
		command: x("raw CHECK"), lower: x("check"), requestID: x("9"),
		level: x("03"), expectedWhere: x(" id=9 and userid=203"),
		page: new(int), bll: new(int), repeater: new(int), data: new(int),
		first: new(int), second: new(int), span: new(int),
		milliseconds: -12.375, formatted: x("native-culture:-12,375"),
	}
	if err := f.static.WriteBookID(x("old book")); err != nil {
		t.Fatal(err)
	}
	f.setterWant = f.repeater
	f.p.Now = func() (any, error) {
		f.nowCalls++
		if f.nowCalls == 1 {
			return f.first, f.record("now-1")
		}
		if f.nowCalls != 2 {
			t.Fatal("extra DateTime.Now")
		}
		return f.second, f.record("now-2")
	}
	f.p.Page = func() (any, error) { return f.page, f.record("page") }
	f.p.IsPostBack = func(page any) (bool, error) {
		if page != f.page {
			t.Fatal("Page receiver changed")
		}
		return f.postback, f.record("is-postback")
	}
	f.p.CheckManager = func(level legacy.Text) error {
		if !textEqual(level, "03") {
			t.Fatal("not original manager03")
		}
		return f.record("manager")
	}
	f.p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
		switch {
		case textEqual(key, "CommandType"):
			return f.command, f.record("request-command")
		case textEqual(key, "bookid"):
			return f.requestID, f.record("request-bookid")
		default:
			t.Fatalf("extra BasePage request %q", key.String())
			return nil, nil
		}
	}
	f.p.Lower = func(value legacy.Text) (legacy.Text, error) {
		if !reflect.DeepEqual(value, f.command) {
			t.Fatal("command spelling changed before current-culture adapter")
		}
		return f.lower, f.record("lower")
	}
	action := func(name string) func(*LinkDesktopViewUserState) (legacy.Text, error) {
		return func(s *LinkDesktopViewUserState) (legacy.Text, error) {
			if s != f.s {
				t.Fatal("command owner replaced")
			}
			before, err := f.static.ReadBookID()
			if err != nil || !textEqual(before, "old book") {
				t.Fatal("bookid refreshed before original command")
			}
			return x("command result"), f.record(name)
		}
	}
	f.p.Check, f.p.Uncheck, f.p.Delete = action("check"), action("uncheck"), action("del")
	f.p.Static.Write = func(value legacy.Text) error {
		if err := f.record("static-write"); err != nil {
			return err
		}
		return f.static.WriteBookID(value)
	}
	f.p.Static.Read = func() (legacy.Text, error) {
		f.readCalls++
		name := "static-read-1"
		if f.readCalls == 2 {
			name = "static-read-2"
		} else if f.readCalls != 1 {
			t.Fatal("extra bookid read")
		}
		if err := f.record(name); err != nil {
			return nil, err
		}
		value, err := f.static.ReadBookID()
		if f.readCalls == 1 && f.afterFirstStaticRead != nil {
			f.afterFirstStaticRead()
		}
		return value, err
	}
	f.p.Binding.ManagerLvl = func() (legacy.Text, error) {
		return f.level, f.record("manager-level")
	}
	f.p.Binding.SiteID = func() (legacy.Text, error) {
		f.siteCalls++
		if f.siteCalls == 1 {
			return x("203"), f.record("site-1")
		}
		if f.siteCalls != 2 {
			t.Fatal("extra SiteId read")
		}
		return x("204"), f.record("site-2")
	}
	f.p.Binding.NewBLL = func(instance legacy.Text) (any, error) {
		if !reflect.DeepEqual(instance, f.s.InstanceName) {
			t.Fatal("BLL configuration changed")
		}
		return f.bll, f.record("new-bll")
	}
	f.p.Binding.Repeater = func() (any, error) {
		f.repeaterCalls++
		if f.repeaterCalls == 1 {
			return f.repeater, f.record("repeater-1")
		}
		if f.repeaterCalls != 2 {
			t.Fatal("extra TopRepeater read")
		}
		return f.repeater, f.record("repeater-2")
	}
	f.p.Binding.GetList = func(bll any, top int32, where, order legacy.Text) (any, error) {
		if bll != f.bll || top != 1 || !reflect.DeepEqual(where, f.expectedWhere) || order == nil || len(order) != 0 {
			t.Fatalf("GetList owner/top/where/order changed: %d %q %#v", top, where.String(), order)
		}
		return f.data, f.record("get-list")
	}
	f.p.Binding.SetDataSource = func(receiver, data any) error {
		if receiver != f.setterWant || data != f.data {
			t.Fatal("saved setter receiver or RHS replaced")
		}
		return f.record("data-source")
	}
	f.p.Binding.DataBind = func(receiver any) error {
		if receiver != f.repeater {
			t.Fatal("DataBind did not freshly read TopRepeater")
		}
		return f.record("data-bind")
	}
	f.p.Domain = func() (legacy.Text, error) {
		return x("domain value"), f.record("domain")
	}
	f.p.SubtractDateTime = func(second, first any) (any, error) {
		if second != f.second || first != f.first {
			t.Fatal("DateTime subtraction operands reversed or cached")
		}
		return f.span, f.record("subtract")
	}
	f.p.TotalMilliseconds = func(span any) (float64, error) {
		if span != f.span {
			t.Fatal("TimeSpan replaced")
		}
		return f.milliseconds, f.record("milliseconds")
	}
	f.p.DoubleToString = func(value float64) (legacy.Text, error) {
		if value != f.milliseconds {
			t.Fatal("milliseconds clamped, rounded, or truncated")
		}
		return f.formatted, f.record("format")
	}
	return f
}

func (f *desktopViewUserFixture) record(event string) error {
	f.events = append(f.events, event)
	if f.fail == event {
		return f.failure
	}
	return nil
}

func desktopViewUserPageEvents() []string {
	return []string{"now-1", "page", "is-postback", "manager", "request-command", "lower", "check",
		"request-bookid", "static-write", "static-read-1", "static-read-2", "manager-level",
		"site-1", "site-2", "new-bll", "repeater-1", "get-list", "data-source",
		"repeater-2", "data-bind", "domain", "now-2", "subtract", "milliseconds", "format"}
}

func TestLinkDesktopViewUserStaticsIncrement(t *testing.T) {
	t.Run("empty-initial-value-and-independent-lifetimes", func(t *testing.T) {
		a, b := NewLinkDesktopViewUserStatics(), NewLinkDesktopViewUserStatics()
		if err := a.WriteBookID(legacy.TextFromString("a")); err != nil {
			t.Fatal(err)
		}
		value, err := b.ReadBookID()
		if err != nil || value == nil || len(value) != 0 {
			t.Fatalf("other lifetime changed: %#v %v", value, err)
		}
	})
	t.Run("immutable-reference-snapshots-preserve-UTF16", func(t *testing.T) {
		s := NewLinkDesktopViewUserStatics()
		value := legacy.Text{0xd800, '"', '&'}
		if err := s.WriteBookID(value); err != nil {
			t.Fatal(err)
		}
		value[0] = 'x'
		first, err := s.ReadBookID()
		if err != nil || !reflect.DeepEqual(first, legacy.Text{0xd800, '"', '&'}) {
			t.Fatalf("input was aliased %#v %v", first, err)
		}
		first[0] = 'y'
		second, err := s.ReadBookID()
		if err != nil || second[0] != 0xd800 {
			t.Fatal("returned snapshot mutated stored string")
		}
	})
	t.Run("null-is-not-empty", func(t *testing.T) {
		s := NewLinkDesktopViewUserStatics()
		if err := s.WriteBookID(nil); err != nil {
			t.Fatal(err)
		}
		value, err := s.ReadBookID()
		if err != nil || value != nil {
			t.Fatal("null normalized to empty")
		}
		if err := s.WriteBookID(legacy.Text{}); err != nil {
			t.Fatal(err)
		}
		value, err = s.ReadBookID()
		if err != nil || value == nil || len(value) != 0 {
			t.Fatal("empty normalized to null")
		}
	})
	for _, tc := range []struct {
		name string
		s    *LinkDesktopViewUserStatics
	}{{"nil-lifetime", nil}, {"zero-lifetime", &LinkDesktopViewUserStatics{}}} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.s.ReadBookID(); !errors.Is(err, ErrLinkDesktopViewUserPending) {
				t.Fatal("missing type lifetime was not pending")
			}
			if err := tc.s.WriteBookID(legacy.Text{}); !errors.Is(err, ErrLinkDesktopViewUserPending) {
				t.Fatal("missing type lifetime write was not pending")
			}
		})
	}
}

func TestLinkDesktopViewUserConstructorIncrement(t *testing.T) {
	for _, name := range []string{"source-order-fresh-base-config", "derived-config-failure", "base-config-failure", "missing-derived", "missing-base"} {
		t.Run(name, func(t *testing.T) {
			x := legacy.TextFromString
			failure := errors.New("constructor SOURCE boundary")
			static := NewLinkDesktopViewUserStatics()
			if err := static.WriteBookID(x("shared before constructor")); err != nil {
				t.Fatal(err)
			}
			var events []string
			var p LinkDesktopViewUserConstructorSteps
			p.Config = func(key legacy.Text) (legacy.Text, error) {
				if !textEqual(key, "InstanceName") {
					t.Fatal("derived config key")
				}
				events = append(events, "derived-config")
				if name == "derived-config-failure" {
					return nil, failure
				}
				return x("derived instance"), nil
			}
			p.Base.Config = func(key legacy.Text) (legacy.Text, error) {
				if !textEqual(key, "InstanceName") {
					t.Fatal("base config key")
				}
				events = append(events, "base-config")
				if name == "base-config-failure" {
					return nil, failure
				}
				return x("base instance"), nil
			}
			p.Base.Connection = func(instance legacy.Text) (legacy.Text, error) {
				if !textEqual(instance, "base instance") {
					t.Fatal("derived cached config reused for base")
				}
				events = append(events, "connection")
				return x("connection"), nil
			}
			model := &WAPWMLContext{}
			p.Base.NewWML = func() (*WAPWMLContext, error) {
				events = append(events, "original-model")
				return model, nil
			}
			p.Base.PageConstructor = func() error {
				events = append(events, "page-constructor")
				return nil
			}
			p.Base.SubscribeLoad = func() error {
				events = append(events, "load-subscription")
				return nil
			}
			if name == "missing-derived" {
				p.Config = nil
			}
			if name == "missing-base" {
				p.Base = BasePageInitSteps{}
			}
			s, err := NewLinkDesktopViewUserState(p)
			switch name {
			case "source-order-fresh-base-config":
				want := []string{"derived-config", "base-config", "connection", "original-model", "page-constructor", "load-subscription"}
				if err != nil || !reflect.DeepEqual(events, want) || s.WML != model || !textEqual(s.InstanceName, "derived instance") {
					t.Fatalf("constructor events %v state %#v error %v", events, s, err)
				}
			case "derived-config-failure":
				if err != failure || !reflect.DeepEqual(events, []string{"derived-config"}) || s.CommandType != nil {
					t.Fatal("derived failure reached later initializers/base")
				}
			case "base-config-failure":
				if err != failure || !reflect.DeepEqual(events, []string{"derived-config", "base-config"}) {
					t.Fatal("base failure boundary changed")
				}
			case "missing-derived":
				if !errors.Is(err, ErrLinkDesktopViewUserPending) || len(events) != 0 || s.CommandType != nil {
					t.Fatal("missing derived adapter succeeded")
				}
			case "missing-base":
				if !errors.Is(err, ErrBasePagePending) || !reflect.DeepEqual(events, []string{"derived-config"}) {
					t.Fatal("missing base was replaced by a WAP lifecycle")
				}
			}
			if name != "derived-config-failure" && name != "missing-derived" {
				for _, value := range []legacy.Text{s.CommandType, s.CommandResult, s.HangBiaoShi, s.Domain, s.LoadPageTime} {
					if value == nil || len(value) != 0 {
						t.Fatal("derived empty-string initializer missing")
					}
				}
			}
			value, readErr := static.ReadBookID()
			if readErr != nil || !textEqual(value, "shared before constructor") {
				t.Fatal("instance constructor reset type-static bookid")
			}
		})
	}
}

func TestLinkDesktopViewUserPageSourceIncrement(t *testing.T) {
	for _, name := range []string{"edit", "check", "uncheck", "del", "other", "nil-lower"} {
		t.Run(name, func(t *testing.T) {
			f := newDesktopViewUserFixture(t)
			f.lower = legacy.TextFromString(name)
			if name == "nil-lower" {
				f.lower = nil
			}
			if name == "edit" || name == "other" || name == "nil-lower" {
				f.p.Check, f.p.Uncheck, f.p.Delete = nil, nil, nil
			}
			if err := LoadLinkDesktopViewUserPage(f.s, f.p); err != nil {
				t.Fatal(err)
			}
			want := desktopViewUserPageEvents()
			switch name {
			case "edit", "other", "nil-lower":
				want = append(append([]string{}, want[:6]...), want[7:]...)
			case "uncheck", "del":
				want[6] = name
			}
			if !reflect.DeepEqual(f.events, want) || !reflect.DeepEqual(f.s.CommandType, f.command) || !reflect.DeepEqual(f.s.LoadPageTime, f.formatted) {
				t.Fatalf("events %v state %#v", f.events, f.s)
			}
			expectedResult := "command result"
			if name == "edit" {
				expectedResult = ""
			}
			if name == "other" || name == "nil-lower" {
				expectedResult = "old result"
			}
			if !textEqual(f.s.CommandResult, expectedResult) {
				t.Fatal("command result branch changed")
			}
		})
	}
	t.Run("postback-skips-only-local-manager-check", func(t *testing.T) {
		f := newDesktopViewUserFixture(t)
		f.postback, f.p.CheckManager = true, nil
		if err := LoadLinkDesktopViewUserPage(f.s, f.p); err != nil {
			t.Fatal(err)
		}
		want := desktopViewUserPageEvents()
		want = append(append([]string{}, want[:3]...), want[4:]...)
		if !reflect.DeepEqual(f.events, want) {
			t.Fatalf("postback skipped other work %v", f.events)
		}
	})
	t.Run("raw-UTF16-command-and-current-culture-format-seams", func(t *testing.T) {
		f := newDesktopViewUserFixture(t)
		f.command = legacy.Text{0xd800, 0x0130}
		f.lower = legacy.TextFromString("del")
		if err := LoadLinkDesktopViewUserPage(f.s, f.p); err != nil || !reflect.DeepEqual(f.s.CommandType, f.command) || !reflect.DeepEqual(f.s.LoadPageTime, f.formatted) {
			t.Fatalf("culture/raw value changed: %v %#v", err, f.s)
		}
	})
	t.Run("null-command-fault-precedes-lower-and-bookid", func(t *testing.T) {
		f := newDesktopViewUserFixture(t)
		f.command = nil
		err := LoadLinkDesktopViewUserPage(f.s, f.p)
		if err != ErrLinkDesktopViewUserNullReference || !reflect.DeepEqual(f.events, desktopViewUserPageEvents()[:5]) || f.s.CommandType != nil {
			t.Fatalf("null branch %v events %v", err, f.events)
		}
	})
	t.Run("missing-constructed-state-is-pending", func(t *testing.T) {
		if !errors.Is(LoadLinkDesktopViewUserPage(nil, LinkDesktopViewUserPageSteps{}), ErrLinkDesktopViewUserPending) ||
			!errors.Is(LoadLinkDesktopViewUserPage(&LinkDesktopViewUserState{}, LinkDesktopViewUserPageSteps{}), ErrLinkDesktopViewUserPending) {
			t.Fatal("unconstructed page accepted")
		}
	})
	t.Run("shared-bookid-across-two-page-instances", func(t *testing.T) {
		first, second := newDesktopViewUserFixture(t), newDesktopViewUserFixture(t)
		second.static = first.static
		second.lower = legacy.TextFromString("other")
		second.requestID = legacy.TextFromString("10")
		second.expectedWhere = legacy.TextFromString(" id=10 and userid=203")
		original := second.p.RequestValue
		second.p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if textEqual(key, "CommandType") {
				value, err := second.static.ReadBookID()
				if err != nil || !textEqual(value, "9") {
					t.Fatal("second page did not retain first page's type-static value")
				}
			}
			return original(key)
		}
		if err := LoadLinkDesktopViewUserPage(first.s, first.p); err != nil {
			t.Fatal(err)
		}
		if err := LoadLinkDesktopViewUserPage(second.s, second.p); err != nil {
			t.Fatal(err)
		}
		value, err := first.static.ReadBookID()
		if err != nil || !textEqual(value, "10") || first.s == second.s {
			t.Fatal("shared static was replaced by per-page state")
		}
	})
}

func TestLinkDesktopViewUserPageFailureIncrement(t *testing.T) {
	events := desktopViewUserPageEvents()
	for i, event := range events {
		t.Run(event, func(t *testing.T) {
			f := newDesktopViewUserFixture(t)
			f.fail = event
			err := LoadLinkDesktopViewUserPage(f.s, f.p)
			if err != f.failure || !reflect.DeepEqual(f.events, events[:i+1]) {
				t.Fatalf("error %v events %v", err, f.events)
			}
			command, result, id, domain := "old command", "old result", "old book", "old domain"
			if i > 4 {
				command = "raw CHECK"
			}
			if i > 6 {
				result = "command result"
			}
			if i > 8 {
				id = "9"
			}
			if i > 20 {
				domain = "domain value"
			}
			currentID, readErr := f.static.ReadBookID()
			if readErr != nil || !textEqual(currentID, id) || !textEqual(f.s.CommandType, command) ||
				!textEqual(f.s.CommandResult, result) || !textEqual(f.s.Domain, domain) || !textEqual(f.s.LoadPageTime, "old time") {
				t.Fatalf("failed stage changed completed state %#v bookid %#v", f.s, currentID)
			}
		})
	}
}

func TestLinkDesktopViewUserPendingIncrement(t *testing.T) {
	cases := []struct {
		event string
		clear func(*LinkDesktopViewUserPageSteps)
	}{
		{"now-1", func(p *LinkDesktopViewUserPageSteps) { p.Now = nil }},
		{"page", func(p *LinkDesktopViewUserPageSteps) { p.Page = nil }},
		{"is-postback", func(p *LinkDesktopViewUserPageSteps) { p.IsPostBack = nil }},
		{"manager", func(p *LinkDesktopViewUserPageSteps) { p.CheckManager = nil }},
		{"request-command", func(p *LinkDesktopViewUserPageSteps) { p.RequestValue = nil }},
		{"lower", func(p *LinkDesktopViewUserPageSteps) { p.Lower = nil }},
		{"check", func(p *LinkDesktopViewUserPageSteps) { p.Check = nil }},
		{"static-write", func(p *LinkDesktopViewUserPageSteps) { p.Static.Write = nil }},
		{"static-read-1", func(p *LinkDesktopViewUserPageSteps) { p.Static.Read = nil }},
		{"manager-level", func(p *LinkDesktopViewUserPageSteps) { p.Binding.ManagerLvl = nil }},
		{"site-1", func(p *LinkDesktopViewUserPageSteps) { p.Binding.SiteID = nil }},
		{"new-bll", func(p *LinkDesktopViewUserPageSteps) { p.Binding.NewBLL = nil }},
		{"repeater-1", func(p *LinkDesktopViewUserPageSteps) { p.Binding.Repeater = nil }},
		{"get-list", func(p *LinkDesktopViewUserPageSteps) { p.Binding.GetList = nil }},
		{"data-source", func(p *LinkDesktopViewUserPageSteps) { p.Binding.SetDataSource = nil }},
		{"data-bind", func(p *LinkDesktopViewUserPageSteps) { p.Binding.DataBind = nil }},
		{"domain", func(p *LinkDesktopViewUserPageSteps) { p.Domain = nil }},
		{"subtract", func(p *LinkDesktopViewUserPageSteps) { p.SubtractDateTime = nil }},
		{"milliseconds", func(p *LinkDesktopViewUserPageSteps) { p.TotalMilliseconds = nil }},
		{"format", func(p *LinkDesktopViewUserPageSteps) { p.DoubleToString = nil }},
	}
	for _, tc := range cases {
		t.Run(tc.event, func(t *testing.T) {
			f := newDesktopViewUserFixture(t)
			tc.clear(&f.p)
			want := desktopViewUserPageEvents()
			stop := 0
			for want[stop] != tc.event {
				stop++
			}
			err := LoadLinkDesktopViewUserPage(f.s, f.p)
			if !errors.Is(err, ErrLinkDesktopViewUserPending) || !reflect.DeepEqual(f.events, want[:stop]) {
				t.Fatalf("pending %v events %v", err, f.events)
			}
		})
	}
	for _, name := range []string{"uncheck-action", "del-action"} {
		t.Run(name, func(t *testing.T) {
			f := newDesktopViewUserFixture(t)
			if name == "uncheck-action" {
				f.lower, f.p.Uncheck = legacy.TextFromString("uncheck"), nil
			} else {
				f.lower, f.p.Delete = legacy.TextFromString("del"), nil
			}
			err := LoadLinkDesktopViewUserPage(f.s, f.p)
			if !errors.Is(err, ErrLinkDesktopViewUserPending) || !reflect.DeepEqual(f.events, desktopViewUserPageEvents()[:6]) {
				t.Fatalf("missing command fabricated success: %v %v", err, f.events)
			}
		})
	}
}

func TestLinkDesktopViewUserBindSourceIncrement(t *testing.T) {
	for _, name := range []string{"manager00-skips-site-reads", "raw-UTF16-and-unused-fresh-bookid", "saved-setter-fresh-bind", "null-dataset-forwarded", "missing-bind-state"} {
		t.Run(name, func(t *testing.T) {
			f := newDesktopViewUserFixture(t)
			if err := f.static.WriteBookID(legacy.TextFromString("9")); err != nil {
				t.Fatal(err)
			}
			if name == "missing-bind-state" {
				err := BindLinkDesktopViewUser(nil, f.p.Static, f.p.Binding)
				if !errors.Is(err, ErrLinkDesktopViewUserPending) || len(f.events) != 0 {
					t.Fatal("missing bind state accepted")
				}
				return
			}
			if name == "manager00-skips-site-reads" {
				f.level, f.expectedWhere, f.p.Binding.SiteID = legacy.TextFromString("00"), legacy.TextFromString(" id=9"), nil
			}
			if name == "raw-UTF16-and-unused-fresh-bookid" {
				raw := legacy.Text{0xd800, '"', '&'}
				if err := f.static.WriteBookID(raw); err != nil {
					t.Fatal(err)
				}
				f.expectedWhere = append(append(legacy.TextFromString(" id="), raw...), legacy.TextFromString(" and userid=203")...)
				f.afterFirstStaticRead = func() {
					if err := f.static.WriteBookID(legacy.TextFromString("different unused id")); err != nil {
						t.Fatal(err)
					}
				}
			}
			if name == "saved-setter-fresh-bind" {
				original := f.p.Binding.GetList
				f.p.Binding.GetList = func(bll any, top int32, where, order legacy.Text) (any, error) {
					data, err := original(bll, top, where, order)
					f.repeater = new(int)
					return data, err
				}
			}
			if name == "null-dataset-forwarded" {
				f.data = nil
			}
			if err := BindLinkDesktopViewUser(f.s, f.p.Static, f.p.Binding); err != nil {
				t.Fatal(err)
			}
			want := desktopViewUserPageEvents()[9:20]
			if name == "manager00-skips-site-reads" {
				want = append(append([]string{}, want[:3]...), want[5:]...)
			}
			if !reflect.DeepEqual(f.events, want) || f.readCalls != 2 || f.repeaterCalls != 2 {
				t.Fatalf("bind sequence %v", f.events)
			}
		})
	}
}

func TestLinkDesktopViewUserNullReceiverIncrement(t *testing.T) {
	cases := []struct {
		name  string
		kind  string
		typed bool
		stop  int
	}{
		{"nil-page", "page", false, 2},
		{"typed-nil-page", "page", true, 2},
		{"nil-bll", "bll", false, 16},
		{"typed-nil-bll", "bll", true, 16},
		{"nil-setter", "setter", false, 17},
		{"typed-nil-setter", "setter", true, 17},
		{"nil-fresh-bind", "bind", false, 19},
		{"typed-nil-fresh-bind", "bind", true, 19},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newDesktopViewUserFixture(t)
			var receiver any
			if tc.typed {
				var pointer *int
				receiver = pointer
			}
			switch tc.kind {
			case "page":
				f.page = receiver
			case "bll":
				f.bll = receiver
			case "setter":
				f.repeater = receiver
			case "bind":
				original := f.p.Binding.SetDataSource
				f.p.Binding.SetDataSource = func(target, data any) error {
					err := original(target, data)
					f.repeater = receiver
					return err
				}
			}
			err := LoadLinkDesktopViewUserPage(f.s, f.p)
			if err != ErrLinkDesktopViewUserNullReference || !reflect.DeepEqual(f.events, desktopViewUserPageEvents()[:tc.stop]) {
				t.Fatalf("receiver error %v events %v", err, f.events)
			}
		})
	}
	t.Run("null-setter-does-not-mask-RHS-failure", func(t *testing.T) {
		f := newDesktopViewUserFixture(t)
		f.repeater, f.fail = nil, "get-list"
		err := LoadLinkDesktopViewUserPage(f.s, f.p)
		if err != f.failure || !reflect.DeepEqual(f.events, desktopViewUserPageEvents()[:17]) {
			t.Fatalf("RHS failure order %v %v", err, f.events)
		}
	})
}
