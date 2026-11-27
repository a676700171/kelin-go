package auth

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

type linkAdminDel00Fixture struct {
	s      *WAPLinkAdminDel00State
	p      WAPLinkAdminDel00PageSteps
	values map[string]legacy.Text
	events []string
	owner  *struct{ name string }
}

func newLinkAdminDel00Fixture(t *testing.T) *linkAdminDel00Fixture {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPLinkAdminDel00State(func(key legacy.Text) (legacy.Text, error) {
		if key.String() != "InstanceName" {
			t.Fatal(key)
		}
		return x("saved-instance"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f := &linkAdminDel00Fixture{s: s, owner: &struct{ name string }{"saved-main"},
		values: map[string]legacy.Text{"action": x("godel"), "id": x(" +009201 "), "page": x("raw-page"), "tositeid": x("0000")}}
	f.s.UserID, f.s.SiteID, f.s.ClassID = x("7001"), x("not-a-numeric-site"), x("unrelated-class")
	f.s.User, f.s.BLL = &WAPUserModel{ManagerLevel: x("00")}, f.owner
	f.s.Class = nil
	f.p = WAPLinkAdminDel00PageSteps{
		UserText: func(user any, name string) (legacy.Text, error) {
			f.events = append(f.events, "user:"+name)
			if user != f.s.User || name != "managerlvl" {
				t.Fatal(user, name)
			}
			return user.(*WAPUserModel).ManagerLevel, nil
		},
		Query: func() (legacy.Text, error) {
			f.events = append(f.events, "query")
			return x("raw-back"), nil
		},
		SuperAdmin: func(id, lvl, back legacy.Text) error {
			f.events = append(f.events, "super")
			if id.String() != "7001" || lvl.String() != "00" || back.String() != "raw-back" {
				t.Fatal(id, lvl, back)
			}
			return nil
		},
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "read:"+key.String())
			return f.values[key.String()], nil
		},
		MainBLL: func(state *WAPLinkAdminDel00State) (any, error) {
			f.events = append(f.events, "main")
			if state != f.s {
				t.Fatal(state)
			}
			return state.BLL, nil
		},
		ParseInt64: func(value legacy.Text) (int64, error) {
			f.events = append(f.events, "parse:"+value.String())
			return legacy.ParseCLRInt64ZhCN(value)
		},
		Int64Text: func(value int64) (legacy.Text, error) {
			f.events = append(f.events, "format")
			return legacy.FormatCLRMembershipInt64ZhCN(value)
		},
		UpdateSQL: func(owner any, sql legacy.Text) (int64, error) {
			f.events = append(f.events, "update:"+sql.String())
			if owner != f.owner || sql.String() != "delete from wap_link where id=9201" {
				t.Fatal(owner, sql)
			}
			return 0, nil
		},
		ExceptionString: func(error) (legacy.Text, error) {
			f.events = append(f.events, "exception")
			return x("raw<Exception>&\r\nsecond line"), nil
		},
	}
	return f
}

func linkAdminDel00Prefix() []string {
	return []string{"user:managerlvl", "query", "super", "read:action", "read:id", "read:page", "read:tositeid"}
}

func TestWAPLinkAdminDel00ConstructorIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("setting-and-five-stores-before-inherited-base", func(t *testing.T) {
		var events []string
		base := newWAPBaseState()
		s, err := newWAPLinkAdminDel00State(func(key legacy.Text) (legacy.Text, error) {
			events = append(events, "config:"+key.String())
			return x("unused-but-read"), nil
		}, &wapLinkAdminDel00ConstructorHooks{
			Store: func(s *WAPLinkAdminDel00State, name string, value any) error {
				events = append(events, "store:"+name)
				if s.WAPLoadBodyState != nil || value.(legacy.Text) == nil {
					t.Fatal(name, s, value)
				}
				return nil
			},
			Base: func(s *WAPLinkAdminDel00State) (*WAPLoadBodyState, error) {
				events = append(events, "base")
				for _, field := range []legacy.Text{s.Action, s.ID, s.Page, s.INFO, s.ToSiteID} {
					if field == nil || len(field) != 0 {
						t.Fatal(s)
					}
				}
				return base, nil
			},
		})
		if err != nil || s.WAPLoadBodyState != base || s.InstanceName.String() != "unused-but-read" ||
			!slices.Equal(events, []string{"config:InstanceName", "store:a", "store:action", "store:id", "store:page", "store:INFO", "store:tositeid", "base"}) {
			t.Fatal(err, s, events)
		}
	})
	t.Run("config-failure-does-not-initialize-derived-or-base-fields", func(t *testing.T) {
		failure := errors.New("configuration failed")
		s, err := NewWAPLinkAdminDel00State(func(legacy.Text) (legacy.Text, error) { return x("not-stored"), failure })
		if err != failure || s.InstanceName != nil || s.Action != nil || s.WAPLoadBodyState != nil {
			t.Fatal(err, s)
		}
	})
	t.Run("missing-config-remains-pending", func(t *testing.T) {
		s, err := NewWAPLinkAdminDel00State(nil)
		if !errors.Is(err, ErrWAPLinkPending) || s.Action != nil || s.WAPLoadBodyState != nil {
			t.Fatal(err, s)
		}
	})
	for i, stop := range []string{"a", "action", "id", "page", "INFO", "tositeid"} {
		t.Run("failed-store-"+stop+"-preserves-only-assigned-prefix", func(t *testing.T) {
			failure, count := errors.New("store failed"), 0
			s, err := newWAPLinkAdminDel00State(func(legacy.Text) (legacy.Text, error) { return x("instance"), nil },
				&wapLinkAdminDel00ConstructorHooks{Store: func(_ *WAPLinkAdminDel00State, name string, _ any) error {
					count++
					if name == stop {
						return failure
					}
					return nil
				}, Base: func(*WAPLinkAdminDel00State) (*WAPLoadBodyState, error) {
					t.Fatal("base reached after failed store")
					return nil, nil
				}})
			if err != failure || count != i+1 || s.InstanceName.String() != "instance" || s.WAPLoadBodyState != nil {
				t.Fatal(err, s, count)
			}
			for j, field := range []legacy.Text{s.Action, s.ID, s.Page, s.INFO, s.ToSiteID} {
				if (field != nil) != (j < i) {
					t.Fatal(stop, j, field)
				}
			}
		})
	}
	t.Run("base-failure-keeps-completed-derived-initialization", func(t *testing.T) {
		failure := errors.New("base constructor failed")
		s, err := newWAPLinkAdminDel00State(func(legacy.Text) (legacy.Text, error) { return nil, nil },
			&wapLinkAdminDel00ConstructorHooks{Base: func(*WAPLinkAdminDel00State) (*WAPLoadBodyState, error) {
				return newWAPBaseState(), failure
			}})
		if err != failure || s.InstanceName != nil || s.ToSiteID == nil || len(s.ToSiteID) != 0 || s.WAPLoadBodyState != nil {
			t.Fatal(err, s)
		}
	})
}

func TestWAPLinkAdminDel00PageIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("superadmin-before-four-reads-and-id-only-zero-row-success", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		want := append(linkAdminDel00Prefix(), "main", "parse: +009201 ", "format", "update:delete from wap_link where id=9201")
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || f.s.ID.String() != " +009201 " ||
			f.s.ToSiteID.String() != "0000" || f.s.Page.String() != "raw-page" || !slices.Equal(f.events, want) {
			t.Fatal(err, f.s, f.events)
		}
	})
	t.Run("non-godel-still-reads-all-four-fields-without-parsing", func(t *testing.T) {
		for _, action := range []legacy.Text{x("go"), x("GODEL"), x("godel "), x(""), nil} {
			f := newLinkAdminDel00Fixture(t)
			f.values["action"], f.values["id"], f.values["tositeid"] = action, x("bad-id"), x("raw+destination")
			if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || f.s.INFO.String() != "" || f.s.ToSiteID.String() != "raw+destination" || !slices.Equal(f.events, linkAdminDel00Prefix()) {
				t.Fatal(action, err, f.events)
			}
		}
	})
	t.Run("superadmin-operands-captured-before-later-callback-mutations", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		user := f.s.User
		f.p.UserText = func(model any, name string) (legacy.Text, error) {
			if model != user || name != "managerlvl" {
				t.Fatal(model, name)
			}
			f.s.UserID, f.s.User = x("changed-userid"), &WAPUserModel{ManagerLevel: x("03")}
			return x("00"), nil
		}
		f.p.Query = func() (legacy.Text, error) {
			f.s.User = nil
			return x("raw-back"), nil
		}
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || f.s.INFO.String() != "OK" {
			t.Fatal(err, f.events)
		}
	})
	t.Run("default-user-accessor-without-class-model", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		f.p.UserText = nil
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || f.s.INFO.String() != "OK" {
			t.Fatal(err, f.events)
		}
	})
	t.Run("null-user-precedes-query-permission-and-derived-reads", func(t *testing.T) {
		for _, user := range []any{nil, (*WAPUserModel)(nil)} {
			f := newLinkAdminDel00Fixture(t)
			f.s.User = user
			if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != legacy.ErrCLRNullString || len(f.events) != 0 || f.s.Action.String() != "" {
				t.Fatal(err, f.events)
			}
		}
	})
	for _, stage := range []string{"user", "query", "super"} {
		t.Run(stage+"-failure-is-outside-delete-catch", func(t *testing.T) {
			f := newLinkAdminDel00Fixture(t)
			failure := errors.New(stage + " failed")
			switch stage {
			case "user":
				f.p.UserText = func(any, string) (legacy.Text, error) { return x("not-committed"), failure }
			case "query":
				f.p.Query = func() (legacy.Text, error) { return x("not-committed"), failure }
			case "super":
				f.p.SuperAdmin = func(legacy.Text, legacy.Text, legacy.Text) error { return failure }
			}
			if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != failure || f.s.Action.String() != "" || f.s.INFO.String() != "" || slices.Contains(f.events, "exception") {
				t.Fatal(err, f.events)
			}
		})
	}
	for i, key := range []string{"action", "id", "page", "tositeid"} {
		t.Run("read-"+key+"-failure-preserves-assigned-prefix-outside-catch", func(t *testing.T) {
			f := newLinkAdminDel00Fixture(t)
			failure, original := errors.New(key+" failed"), f.p.RequestValue
			f.p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
				if k.String() == key {
					f.events = append(f.events, "read:"+key)
					return x("not-assigned"), failure
				}
				return original(k)
			}
			if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != failure || !slices.Equal(f.events, linkAdminDel00Prefix()[:4+i]) || f.s.INFO.String() != "" {
				t.Fatal(err, f.events)
			}
			fields := []legacy.Text{f.s.Action, f.s.ID, f.s.Page, f.s.ToSiteID}
			want := []legacy.Text{x("godel"), x(" +009201 "), x("raw-page"), x("0000")}
			for j, field := range fields {
				if j >= i {
					want[j] = x("")
				}
				if !slices.Equal(field, want[j]) {
					t.Fatal(key, j, fields)
				}
			}
		})
	}
	t.Run("inherited-bootstrap-failure-does-not-enter-derived-page", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		failure := errors.New("bootstrap failed")
		base := WAPHomepageSteps{Bootstrap: WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) {
			f.events = append(f.events, "base-close-tip")
			return nil, failure
		}}}
		if err := LoadWAPLinkAdminDel00(f.s, base, f.p); err != failure || !slices.Equal(f.events, []string{"base-close-tip"}) || f.s.Action.String() != "" {
			t.Fatal(err, f.events)
		}
	})
	t.Run("saved-main-receiver-survives-rhs-mutations", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		original := f.p.ParseInt64
		f.p.ParseInt64 = func(value legacy.Text) (int64, error) {
			f.s.BLL = "replacement"
			return original(value)
		}
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || f.s.BLL != "replacement" {
			t.Fatal(err, f.events)
		}
	})
	t.Run("main-getter-precedes-live-id-parse", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		f.p.MainBLL = func(*WAPLinkAdminDel00State) (any, error) {
			f.events = append(f.events, "main")
			f.s.ID = x("9201")
			return f.owner, nil
		}
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || !slices.Contains(f.events, "parse:9201") || f.s.ID.String() != "9201" {
			t.Fatal(err, f.events)
		}
	})
	t.Run("default-main-and-numeric-adapters-retain-raw-id", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		f.p.MainBLL, f.p.ParseInt64, f.p.Int64Text = nil, nil, nil
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || f.s.ID.String() != " +009201 " || f.s.INFO.String() != "OK" ||
			!slices.Equal(f.events, append(linkAdminDel00Prefix(), "update:delete from wap_link where id=9201")) {
			t.Fatal(err, f.events)
		}
	})
	for _, stage := range []string{"main", "parse", "format", "update"} {
		t.Run(stage+"-failure-formats-raw-info-without-error-pipeline", func(t *testing.T) {
			f := newLinkAdminDel00Fixture(t)
			failure := errors.New(stage + " failure")
			switch stage {
			case "main":
				f.p.MainBLL = func(*WAPLinkAdminDel00State) (any, error) { return nil, failure }
			case "parse":
				f.p.ParseInt64 = func(legacy.Text) (int64, error) { return 0, failure }
			case "format":
				f.p.Int64Text = func(int64) (legacy.Text, error) { return x("not-sql"), failure }
			case "update":
				f.p.UpdateSQL = func(any, legacy.Text) (int64, error) { return 19, failure }
			}
			f.p.ExceptionString = func(err error) (legacy.Text, error) {
				if err != failure {
					t.Fatal(err)
				}
				f.events = append(f.events, "exception")
				return x("raw<Exception>&\r\nsecond line"), nil
			}
			if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || f.s.INFO.String() != "raw<Exception>&\r\nsecond line" || f.events[len(f.events)-1] != "exception" {
				t.Fatal(err, f.s.INFO, f.events)
			}
		})
	}
	t.Run("null-main-checked-after-parse-and-format", func(t *testing.T) {
		for _, owner := range []any{nil, (*struct{ name string })(nil)} {
			f := newLinkAdminDel00Fixture(t)
			f.s.BLL = owner
			f.p.ExceptionString = func(err error) (legacy.Text, error) {
				if err != legacy.ErrCLRNullString {
					t.Fatal(err)
				}
				f.events = append(f.events, "exception")
				return x("null-main"), nil
			}
			if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || f.s.INFO.String() != "null-main" ||
				!slices.Equal(f.events, append(linkAdminDel00Prefix(), "main", "parse: +009201 ", "format", "exception")) {
				t.Fatal(err, f.events)
			}
		}
	})
	t.Run("rhs-failure-wins-over-null-main", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		failure := errors.New("RHS parse failure")
		f.s.BLL = nil
		f.p.ParseInt64 = func(legacy.Text) (int64, error) { return 0, failure }
		f.p.ExceptionString = func(err error) (legacy.Text, error) {
			if err != failure {
				t.Fatal(err)
			}
			return x("parse failed"), nil
		}
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || f.s.INFO.String() != "parse failed" {
			t.Fatal(err, f.events)
		}
	})
	t.Run("int64-extremes-and-negative-affected-add-no-site-predicate", func(t *testing.T) {
		for _, id := range []string{"-9223372036854775808", "9223372036854775807"} {
			f := newLinkAdminDel00Fixture(t)
			f.values["id"] = x(id)
			f.p.UpdateSQL = func(owner any, sql legacy.Text) (int64, error) {
				if owner != f.owner || sql.String() != "delete from wap_link where id="+id {
					t.Fatal(owner, sql)
				}
				return -1, nil
			}
			if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || f.s.ID.String() != id {
				t.Fatal(err, f.events)
			}
		}
	})
	t.Run("clr-id-failures-do-not-format-or-call-update", func(t *testing.T) {
		for _, tc := range []struct {
			id   legacy.Text
			want error
		}{{nil, legacy.ErrCLRInt64ArgumentNull}, {x(""), legacy.ErrCLRFormat}, {x("bad-id"), legacy.ErrCLRFormat}, {x("9223372036854775808"), legacy.ErrCLROverflow}} {
			f := newLinkAdminDel00Fixture(t)
			f.values["id"] = tc.id
			f.p.ExceptionString = func(err error) (legacy.Text, error) {
				if !errors.Is(err, tc.want) {
					t.Fatal(tc.id, err, tc.want)
				}
				return x("parse-error"), nil
			}
			if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || slices.Contains(f.events, "format") || f.s.INFO.String() != "parse-error" {
				t.Fatal(err, f.events)
			}
		}
	})
	t.Run("pending-and-terminal-propagate-without-info-formatting", func(t *testing.T) {
		for _, kind := range []string{"builtin", "custom-pending", "terminal"} {
			f := newLinkAdminDel00Fixture(t)
			failure := errors.New(kind)
			switch kind {
			case "builtin":
				failure = fmt.Errorf("%w: dedicated id-only storage", ErrWAPLinkPending)
			case "custom-pending":
				f.p.IsPending = func(err error) bool { return err == failure }
			case "terminal":
				f.p.IsTerminal = func(err error) bool { return err == failure }
			}
			f.s.INFO = x("retained")
			f.p.UpdateSQL = func(any, legacy.Text) (int64, error) { return 0, failure }
			if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != failure || f.s.INFO.String() != "retained" || slices.Contains(f.events, "exception") {
				t.Fatal(err, f.events)
			}
		}
	})
	t.Run("missing-exception-capture-preserves-failure-and-pending", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		failure := errors.New("unobserved native exception")
		f.p.ExceptionString = nil
		f.p.UpdateSQL = func(any, legacy.Text) (int64, error) { return 0, failure }
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); !errors.Is(err, ErrWAPLinkPending) || !errors.Is(err, failure) || f.s.INFO.String() != "" {
			t.Fatal(err, f.s.INFO)
		}
	})
	t.Run("exception-string-failure-does-not-assign-info", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		failure := errors.New("exception formatting failed")
		f.s.INFO = x("retained")
		f.p.UpdateSQL = func(any, legacy.Text) (int64, error) { return 0, errors.New("original") }
		f.p.ExceptionString = func(error) (legacy.Text, error) { return x("not-assigned"), failure }
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != failure || f.s.INFO.String() != "retained" {
			t.Fatal(err, f.s.INFO)
		}
	})
	t.Run("missing-delete-capability-is-not-rendered-as-success", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		f.p.UpdateSQL = nil
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); !errors.Is(err, ErrWAPLinkPending) || f.s.INFO.String() != "" || slices.Contains(f.events, "exception") {
			t.Fatal(err, f.events)
		}
	})
	t.Run("invalid-frame-does-not-run-callbacks", func(t *testing.T) {
		for _, s := range []*WAPLinkAdminDel00State{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
			f := newLinkAdminDel00Fixture(t)
			if err := LoadWAPLinkAdminDel00Page(s, f.p); err != legacy.ErrCLRNullString || len(f.events) != 0 {
				t.Fatal(err, f.events)
			}
			if err := LoadWAPLinkAdminDel00(s, WAPHomepageSteps{}, f.p); err != legacy.ErrCLRNullString || len(f.events) != 0 {
				t.Fatal(err, f.events)
			}
		}
	})
}

func TestWAPLinkAdminDel00SuperAdminIntegrationIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("exact00-enters-login-and-password-before-derived-reads", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		f.p.SuperAdmin = func(id, lvl, back legacy.Text) error {
			return CheckWAPLinkSuperAdmin(id, lvl, back, WAPLinkSuperAdminSteps{
				IsLogin: func(id, back legacy.Text) error {
					f.events = append(f.events, "login")
					if id.String() != "7001" || back.String() != "raw-back" {
						t.Fatal(id, back)
					}
					return nil
				},
				NeedPassword: func() error { f.events = append(f.events, "password"); return nil },
			})
		}
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || !slices.Equal(f.events[:5], []string{"user:managerlvl", "query", "login", "password", "read:action"}) || f.s.INFO.String() != "OK" {
			t.Fatal(err, f.events)
		}
	})
	t.Run("returning-permission-tip-still-calls-password-and-continues", func(t *testing.T) {
		for _, lvl := range []legacy.Text{x("03"), x(" 00"), x("00 "), nil} {
			f := newLinkAdminDel00Fixture(t)
			f.s.User.(*WAPUserModel).ManagerLevel = lvl
			f.p.SuperAdmin = func(id, lvl, back legacy.Text) error {
				return CheckWAPLinkSuperAdmin(id, lvl, back, WAPLinkSuperAdminSteps{
					IsLogin: func(legacy.Text, legacy.Text) error { f.events = append(f.events, "login"); return nil },
					URLtoWAP: func(value legacy.Text) (legacy.Text, error) {
						f.events = append(f.events, "url")
						return x("converted-back"), nil
					},
					GetLang: func(value legacy.Text) (legacy.Text, error) {
						f.events = append(f.events, "permission-lang")
						if value.String() != "\u60a8\u6ca1\u6709\u6743\u9650\uff01|\u60a8\u6c92\u6709\u6b0a\u9650\uff01|You do not have permission!" {
							t.Fatal(value)
						}
						return x("denied"), nil
					},
					ShowTip: func(message, back legacy.Text) error {
						f.events = append(f.events, "tip")
						if message.String() != "denied" || back.String() != "converted-back" {
							t.Fatal(message, back)
						}
						return nil
					},
					NeedPassword: func() error { f.events = append(f.events, "password"); return nil },
				})
			}
			if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != nil || !slices.Equal(f.events[:8], []string{"user:managerlvl", "query", "login", "url", "permission-lang", "tip", "password", "read:action"}) || f.s.INFO.String() != "OK" {
				t.Fatal(lvl, err, f.events)
			}
		}
	})
	t.Run("password-termination-prevents-all-derived-reads-and-delete-catch", func(t *testing.T) {
		f := newLinkAdminDel00Fixture(t)
		terminal := errors.New("Response.End")
		f.p.SuperAdmin = func(id, lvl, back legacy.Text) error {
			return CheckWAPLinkSuperAdmin(id, lvl, back, WAPLinkSuperAdminSteps{
				IsLogin:      func(legacy.Text, legacy.Text) error { return nil },
				NeedPassword: func() error { return terminal },
			})
		}
		if err := LoadWAPLinkAdminDel00Page(f.s, f.p); err != terminal || f.s.Action.String() != "" || f.s.INFO.String() != "" || !slices.Equal(f.events, []string{"user:managerlvl", "query"}) {
			t.Fatal(err, f.events)
		}
	})
}
