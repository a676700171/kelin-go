package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type bookDelManagerProbe struct {
	p      WAPInputManagerSteps
	events []string
	stop   error
	fail   int
	level  legacy.Text
	user   any
	url    legacy.Text
	match  bool
}

func newBookDelManagerProbe(t *testing.T) *bookDelManagerProbe {
	t.Helper()
	x := legacy.TextFromString
	r := &bookDelManagerProbe{stop: errors.New("manager callback boundary"), fail: -1, level: x("04"), user: &struct{ ID int }{2}, url: x("/BBS/book_view_del.aspx")}
	step := func(name string) error {
		r.events = append(r.events, name)
		if len(r.events)-1 == r.fail {
			return r.stop
		}
		return nil
	}
	r.p = WAPInputManagerSteps{
		UserID: func() (legacy.Text, error) { return x("23"), step("userid") },
		IndexOf: func(source, value legacy.Text) (int, error) {
			if !reflect.DeepEqual(source, x("|admins|")) || !reflect.DeepEqual(value, x("|23|")) {
				t.Fatal("culture class-admin inputs", source, value)
			}
			e := step("index")
			if r.match {
				return 0, e
			}
			return -1, e
		},
		User: func() (any, error) { return r.user, step("user") },
		ManagerLevel: func(user any) (legacy.Text, error) {
			if user != r.user {
				t.Fatal("manager User receiver")
			}
			return r.level, step("level")
		},
		RequestURL: func() (legacy.Text, error) { return r.url, step("url") },
		Lower: func(url legacy.Text) (legacy.Text, error) {
			if !reflect.DeepEqual(url, r.url) {
				t.Fatal("URL lower receiver")
			}
			return legacy.TextFromString(strings.ToLower(url.String())), step("lower")
		},
		StartsWith: func(url, prefix legacy.Text) (bool, error) {
			if !textEqual(prefix, "/bbs/") {
				t.Fatal(prefix)
			}
			return strings.HasPrefix(url.String(), prefix.String()), step("starts")
		},
	}
	return r
}

func TestWAPBookDelManagerFullLevelsAndReadOrder(t *testing.T) {
	for _, allow := range []string{"00", "01", "02", "03", "04", "99", ""} {
		for _, level := range []string{"00", "01", "02", "03", "04", "99", ""} {
			for _, bbs := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/bbs=%v", allow, level, bbs), func(t *testing.T) {
					r := newBookDelManagerProbe(t)
					r.level = legacy.TextFromString(level)
					if !bbs {
						r.url = legacy.TextFromString("/admin/delete.aspx")
					}
					got, err := CheckWAPBookDelManager(legacy.TextFromString(allow), legacy.TextFromString("admins"), r.p)
					if err != nil {
						t.Fatal(err)
					}
					want := []string{"userid", "userid", "index"}
					accepted := []string{}
					switch allow {
					case "00":
						accepted = []string{"00"}
					case "01":
						accepted = []string{"00", "01"}
					case "03":
						accepted = []string{"00", "01", "03"}
					case "04":
						accepted = []string{"00", "01", "03", "04"}
					}
					allowed := false
					for _, current := range accepted {
						want = append(want, "user", "level")
						if level == current {
							allowed = true
							if current == "04" {
								want = append(want, "url", "lower", "starts")
								allowed = bbs
							}
							break
						}
					}
					if got != allowed || !reflect.DeepEqual(r.events, want) {
						t.Fatal(got, allowed, r.events, want)
					}
				})
			}
		}
	}
}

func TestWAPBookDelManagerEarlyReturnsAndLiveReads(t *testing.T) {
	x := legacy.TextFromString
	r := newBookDelManagerProbe(t)
	r.p = WAPInputManagerSteps{UserID: func() (legacy.Text, error) { r.events = append(r.events, "guest"); return x("0"), nil }}
	if got, err := CheckWAPBookDelManager(nil, nil, r.p); got || err != nil || !reflect.DeepEqual(r.events, []string{"guest"}) {
		t.Fatal(got, err, r.events)
	}
	r = newBookDelManagerProbe(t)
	r.match = true
	r.p.User = nil
	r.p.ManagerLevel = nil
	r.p.RequestURL = nil
	if got, err := CheckWAPBookDelManager(x("02"), x("admins"), r.p); !got || err != nil || !reflect.DeepEqual(r.events, []string{"userid", "userid", "index"}) {
		t.Fatal(got, err, r.events)
	}
	for _, allow := range []legacy.Text{nil, x("02"), x("unknown")} {
		r = newBookDelManagerProbe(t)
		r.p.User = nil
		if got, err := CheckWAPBookDelManager(allow, x("admins"), r.p); got || err != nil || len(r.events) != 3 {
			t.Fatal("unknown allow read user", got, err, r.events)
		}
	}
	r = newBookDelManagerProbe(t)
	ids := 0
	r.p.UserID = func() (legacy.Text, error) {
		ids++
		if ids == 1 {
			return x("first"), nil
		}
		return x("second"), nil
	}
	r.p.IndexOf = func(source, value legacy.Text) (int, error) {
		if !reflect.DeepEqual(source, x("||")) || !reflect.DeepEqual(value, x("|second|")) {
			t.Fatal(source, value)
		}
		return 0, nil
	}
	if got, err := CheckWAPBookDelManager(x("02"), nil, r.p); !got || err != nil || ids != 2 {
		t.Fatal(got, err, ids)
	}
	r = newBookDelManagerProbe(t)
	calls := 0
	r.p.User = func() (any, error) { calls++; r.user = &struct{ N int }{calls}; return r.user, nil }
	r.p.ManagerLevel = func(model any) (legacy.Text, error) {
		if model != r.user {
			t.Fatal("stale user")
		}
		if calls == 1 {
			return x("01"), nil
		}
		return x("01"), nil
	}
	if got, err := CheckWAPBookDelManager(x("01"), x("admins"), r.p); !got || err != nil || calls != 2 {
		t.Fatal("cached level/user", got, err, calls)
	}
}

func TestWAPBookDelManagerCallbackFailurePrefixes(t *testing.T) {
	x := legacy.TextFromString
	r := newBookDelManagerProbe(t)
	if _, err := CheckWAPBookDelManager(x("04"), x("admins"), r.p); err != nil {
		t.Fatal(err)
	}
	all := r.events
	for i := range all {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			r := newBookDelManagerProbe(t)
			r.fail = i
			got, err := CheckWAPBookDelManager(x("04"), x("admins"), r.p)
			if got && i != len(all)-1 || err != r.stop || !reflect.DeepEqual(r.events, all[:i+1]) {
				t.Fatal(got, err, r.events)
			}
		})
	}
	for _, kind := range []string{"id", "index", "user", "level", "url", "lower", "starts", "null-user", "null-url", "null-lower"} {
		t.Run(kind, func(t *testing.T) {
			r := newBookDelManagerProbe(t)
			want := error(ErrWAPBookDelPending)
			switch kind {
			case "id":
				r.p.UserID = nil
			case "index":
				r.p.IndexOf = nil
			case "user":
				r.p.User = nil
			case "level":
				r.p.ManagerLevel = nil
			case "url":
				r.p.RequestURL = nil
			case "lower":
				r.p.Lower = nil
			case "starts":
				r.p.StartsWith = nil
			case "null-user":
				r.user = (*WAPUserModel)(nil)
				want = legacy.ErrCLRNullString
			case "null-url":
				r.url = nil
				want = legacy.ErrCLRNullString
			case "null-lower":
				r.p.Lower = func(legacy.Text) (legacy.Text, error) { return nil, nil }
				want = legacy.ErrCLRNullString
			}
			if got, err := CheckWAPBookDelManager(x("04"), x("admins"), r.p); got || !errors.Is(err, want) {
				t.Fatal(got, err, r.events)
			}
		})
	}
}
