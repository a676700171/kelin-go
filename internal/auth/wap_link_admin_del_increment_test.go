package auth

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

type linkAdminDelFixture struct {
	s      *WAPLinkAdminDelState
	p      WAPLinkAdminDelSteps
	values map[string]legacy.Text
	events []string
}

func newLinkAdminDelFixture(t *testing.T) *linkAdminDelFixture {
	t.Helper()
	x := legacy.TextFromString
	f := &linkAdminDelFixture{s: NewWAPLinkAdminDelState(x("saved-instance")),
		values: map[string]legacy.Text{"action": x("godel"), "id": x("9201"), "page": x("raw-page")}}
	f.s.SiteID, f.s.ClassID = x("1000"), x("41")
	f.s.Class = &WAPClassModel{Admin: x("|1001|")}
	f.p = WAPLinkAdminDelSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			f.events = append(f.events, "read:"+key.String())
			return f.values[key.String()], nil
		},
		Query: func() (legacy.Text, error) { f.events = append(f.events, "query"); return x("raw-back"), nil },
		CheckManager: func(allow, admin, back legacy.Text) error {
			f.events = append(f.events, "manager")
			if allow.String() != "03" || admin.String() != "|1001|" || back.String() != "raw-back" {
				t.Fatal(allow, admin, back)
			}
			return nil
		},
		NewLink: func(instance legacy.Text) (any, error) {
			f.events = append(f.events, "constructor")
			if instance.String() != "saved-instance" {
				t.Fatal(instance)
			}
			return "saved-owner", nil
		},
		Delete: func(owner any, site, id int64) error {
			f.events = append(f.events, "delete")
			if owner != "saved-owner" || site != 1000 || id != 9201 {
				t.Fatal(owner, site, id)
			}
			return nil
		},
		ExceptionString: func(error) (legacy.Text, error) {
			f.events = append(f.events, "exception")
			return x("raw<Exception>\r\n"), nil
		},
	}
	return f
}

func TestWAPLinkAdminDelIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("ordered-three-argument-permission-and-void-delete", func(t *testing.T) {
		f := newLinkAdminDelFixture(t)
		if err := LoadWAPLinkAdminDelPage(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || f.s.Page.String() != "raw-page" ||
			!slices.Equal(f.events, []string{"read:action", "read:id", "read:page", "query", "manager", "constructor", "delete"}) {
			t.Fatal(err, f.s, f.events)
		}
	})
	t.Run("case-sensitive-confirmation-skips-construction-and-parsing", func(t *testing.T) {
		for _, action := range []legacy.Text{x(""), x("GODEL"), nil} {
			f := newLinkAdminDelFixture(t)
			f.values["action"], f.values["id"], f.s.SiteID = action, x("bad-id"), x("bad-site")
			if err := LoadWAPLinkAdminDelPage(f.s, f.p); err != nil || f.s.INFO.String() != "" ||
				!slices.Equal(f.events, []string{"read:action", "read:id", "read:page", "query", "manager"}) {
				t.Fatal(err, f.events)
			}
		}
	})
	t.Run("each-read-error-preserves-assigned-prefix-outside-catch", func(t *testing.T) {
		for i, key := range []string{"action", "id", "page"} {
			f := newLinkAdminDelFixture(t)
			failure := errors.New("request getter failed")
			original := f.p.RequestValue
			f.p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
				if k.String() == key {
					f.events = append(f.events, "read:"+key)
					return x("must-not-assign"), failure
				}
				return original(k)
			}
			err := LoadWAPLinkAdminDelPage(f.s, f.p)
			fields := []legacy.Text{f.s.Action, f.s.ID, f.s.Page}
			want := []legacy.Text{x("godel"), x("9201"), x("raw-page")}
			if err != failure || len(f.events) != i+1 || f.s.INFO.String() != "" {
				t.Fatal(err, f.events)
			}
			for j := range fields {
				if j >= i {
					want[j] = x("")
				}
				if !slices.Equal(fields[j], want[j]) {
					t.Fatal(key, fields)
				}
			}
		}
	})
	t.Run("class-null-before-query-and-permission", func(t *testing.T) {
		f := newLinkAdminDelFixture(t)
		f.s.Class = nil
		if err := LoadWAPLinkAdminDelPage(f.s, f.p); err != legacy.ErrCLRNullString || len(f.events) != 3 || f.s.Page.String() != "raw-page" {
			t.Fatal(err, f.events)
		}
	})
	t.Run("query-and-manager-errors-not-caught", func(t *testing.T) {
		for _, stage := range []string{"query", "manager"} {
			f := newLinkAdminDelFixture(t)
			failure := errors.New(stage)
			if stage == "query" {
				f.p.Query = func() (legacy.Text, error) { f.events = append(f.events, stage); return nil, failure }
			} else {
				f.p.CheckManager = func(legacy.Text, legacy.Text, legacy.Text) error { f.events = append(f.events, stage); return failure }
			}
			if err := LoadWAPLinkAdminDelPage(f.s, f.p); err != failure || f.s.INFO.String() != "" || slices.Contains(f.events, "exception") || slices.Contains(f.events, "constructor") {
				t.Fatal(err, f.events)
			}
		}
	})
	t.Run("constructor-failure-precedes-invalid-arguments-and-is-caught", func(t *testing.T) {
		f := newLinkAdminDelFixture(t)
		failure := errors.New("constructor failure")
		f.s.SiteID, f.values["id"] = x("bad-site"), x("bad-id")
		f.p.NewLink = func(legacy.Text) (any, error) { f.events = append(f.events, "constructor"); return nil, failure }
		f.p.ExceptionString = func(err error) (legacy.Text, error) {
			if err != failure {
				t.Fatal(err)
			}
			f.events = append(f.events, "exception")
			return x("constructor raw"), nil
		}
		if err := LoadWAPLinkAdminDelPage(f.s, f.p); err != nil || f.s.INFO.String() != "constructor raw" || slices.Contains(f.events, "delete") {
			t.Fatal(err, f.events)
		}
	})
	t.Run("site-parse-before-id-and-null-owner-after-arguments", func(t *testing.T) {
		for _, stage := range []string{"site", "id", "null-owner"} {
			f := newLinkAdminDelFixture(t)
			want := legacy.ErrCLRNullString
			if stage == "site" {
				f.s.SiteID, f.values["id"] = x("bad-site"), x("9223372036854775808")
				want = legacy.ErrCLRFormat
			}
			if stage == "id" {
				f.values["id"] = x("9223372036854775808")
				want = legacy.ErrCLROverflow
			}
			if stage == "null-owner" {
				f.p.NewLink = func(legacy.Text) (any, error) { f.events = append(f.events, "constructor"); return nil, nil }
			}
			f.p.ExceptionString = func(err error) (legacy.Text, error) {
				if !errors.Is(err, want) {
					t.Fatal(stage, err)
				}
				f.events = append(f.events, "exception")
				return x(stage), nil
			}
			if err := LoadWAPLinkAdminDelPage(f.s, f.p); err != nil || f.s.INFO.String() != stage || slices.Contains(f.events, "delete") {
				t.Fatal(err, f.events)
			}
		}
	})
	t.Run("delete-error-raw-exception-no-ok", func(t *testing.T) {
		f := newLinkAdminDelFixture(t)
		f.p.Delete = func(any, int64, int64) error {
			f.events = append(f.events, "delete")
			return errors.New("native delete")
		}
		if err := LoadWAPLinkAdminDelPage(f.s, f.p); err != nil || f.s.INFO.String() != "raw<Exception>\r\n" || f.events[len(f.events)-1] != "exception" {
			t.Fatal(err, f.events)
		}
	})
	t.Run("pending-and-terminal-never-format", func(t *testing.T) {
		for _, kind := range []string{"pending", "terminal"} {
			f := newLinkAdminDelFixture(t)
			failure := errors.New(kind)
			if kind == "pending" {
				f.p.IsPending = func(err error) bool { return err == failure }
			} else {
				f.p.IsTerminal = func(err error) bool { return err == failure }
			}
			f.p.Delete = func(any, int64, int64) error { return failure }
			if err := LoadWAPLinkAdminDelPage(f.s, f.p); err != failure || f.s.INFO.String() != "" || slices.Contains(f.events, "exception") {
				t.Fatal(err, f.events)
			}
		}
	})
	t.Run("missing-exception-string-stays-pending", func(t *testing.T) {
		f := newLinkAdminDelFixture(t)
		f.p.ExceptionString = nil
		f.p.Delete = func(any, int64, int64) error { return errors.New("unobserved native") }
		if err := LoadWAPLinkAdminDelPage(f.s, f.p); !errors.Is(err, ErrWAPLinkPending) || f.s.INFO.String() != "" {
			t.Fatal(err, f.s.INFO)
		}
	})
	t.Run("exception-string-failure-does-not-assign-info", func(t *testing.T) {
		f := newLinkAdminDelFixture(t)
		failure := errors.New("Exception.ToString failed")
		f.s.INFO = x("retained")
		f.p.Delete = func(any, int64, int64) error { return errors.New("original failure") }
		f.p.ExceptionString = func(error) (legacy.Text, error) { return x("must-not-assign"), failure }
		if err := LoadWAPLinkAdminDelPage(f.s, f.p); err != failure || f.s.INFO.String() != "retained" {
			t.Fatal(err, f.s.INFO)
		}
	})
	t.Run("int64-values-no-class-ownership-predicate", func(t *testing.T) {
		f := newLinkAdminDelFixture(t)
		f.s.SiteID, f.values["id"], f.s.ClassID = x("-9223372036854775808"), x("9223372036854775807"), x("unrelated-class")
		f.p.Delete = func(owner any, site, id int64) error {
			if owner != "saved-owner" || site != -9223372036854775808 || id != 9223372036854775807 {
				t.Fatal(owner, site, id)
			}
			return nil
		}
		if err := LoadWAPLinkAdminDelPage(f.s, f.p); err != nil || f.s.INFO.String() != "OK" {
			t.Fatal(err, f.s.INFO)
		}
	})
}
