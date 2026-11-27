package auth

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func TestBBSIndexConstructorConfigAndFailureOrder(t *testing.T) {
	x := legacy.TextFromString
	for _, value := range []legacy.Text{nil, {}, append(x("raw&'"), 0xd800)} {
		calls := 0
		s, err := NewBBSIndexState(func(name legacy.Text) (legacy.Text, error) {
			calls++
			if !reflect.DeepEqual(name, x("KL_HiddenQuery")) {
				t.Fatal(name)
			}
			return value, nil
		})
		if err != nil || calls != 1 || !reflect.DeepEqual(s.HiddenQuery, value) {
			t.Fatal(err, calls, s)
		}
	}
	want := []string{"config", "store", "base"}
	for fail := 0; fail <= 3; fail++ {
		t.Run(strconv.Itoa(fail), func(t *testing.T) {
			stop := errors.New("constructor stop")
			var events []string
			record := func(stage string) error {
				events = append(events, stage)
				if len(events) == fail {
					return stop
				}
				return nil
			}
			s, err := newBBSIndexState(bbsIndexConstructorHooks{
				Config: func(legacy.Text) (legacy.Text, error) { return x("config-value"), record("config") },
				Store: func(s *BBSIndexState) error {
					if s.HiddenQuery.String() != "config-value" {
						t.Fatal("store order")
					}
					return record("store")
				},
				Base: func(s *BBSIndexState) error {
					if err := record("base"); err != nil {
						return err
					}
					s.HiddenQuery = x("base-value")
					return nil
				},
			})
			count := fail
			if fail == 0 {
				count = 3
			}
			if !reflect.DeepEqual(events, want[:count]) || (fail > 0 && !errors.Is(err, stop)) || (fail == 0 && err != nil) {
				t.Fatal(events, err)
			}
			if fail == 1 && s.HiddenQuery != nil || fail == 0 && s.HiddenQuery.String() != "base-value" {
				t.Fatal("constructor partial state", s)
			}
		})
	}
	if _, err := NewBBSIndexState(nil); !errors.Is(err, ErrBBSIndexPending) {
		t.Fatal(err)
	}
}

func TestBBSIndexFiveTargetsRawLocalsAndExactAction(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ action, path string }{
		{"webAdmin", "userlist.aspx?classid="},
		{"webAdmin00", "admin_userlist.aspx?classid="},
		{"wapAdmin", "http://HOST.test:81/bbs/admin_userlistWAP.aspx?siteid="},
		{"wapAdmin00", "http://HOST.test:81/bbs/admin_userlistWAP00.aspx?siteid="},
		{"", "http://HOST.test:81/bbs/book_list.aspx?action=class&siteid="},
		{"WAPADMIN", "http://HOST.test:81/bbs/book_list.aspx?action=class&siteid="},
		{"webAdmin ", "http://HOST.test:81/bbs/book_list.aspx?action=class&siteid="},
		{"wapAdmin,wapAdmin", "http://HOST.test:81/bbs/book_list.aspx?action=class&siteid="},
	} {
		t.Run(tc.action, func(t *testing.T) {
			var events []string
			values := map[string]legacy.Text{"siteid": x("not-number&z=1"), "classid": append(x("C'&"), 0xd800), "sid": x("S+%25"), "action": x(tc.action)}
			s := &BBSIndexState{HiddenQuery: x("unused-config")}
			var target legacy.Text
			err := LoadBBSIndex(s, BBSIndexSteps{
				QueryGet: func(name legacy.Text) (legacy.Text, error) {
					events = append(events, name.String())
					return values[name.String()], nil
				},
				ServerVariable: func(name legacy.Text) (legacy.Text, error) {
					events = append(events, name.String())
					values["classid"] = x("changed-after-read")
					s.HiddenQuery = x("ignored-mutation")
					return x("HOST.test:81"), nil
				},
				Redirect: func(value legacy.Text) error { events = append(events, "redirect"); target = value; return nil },
			})
			want := concatWAPGateText(x(tc.path), append(x("C'&"), 0xd800))
			if tc.action != "webAdmin" && tc.action != "webAdmin00" {
				want = concatWAPGateText(x(tc.path), x("not-number&z=1&classid="), append(x("C'&"), 0xd800), x("&sid=S+%25"))
			}
			if err != nil || !reflect.DeepEqual(target, want) || !reflect.DeepEqual(events, []string{"siteid", "classid", "sid", "action", "HTTP_HOST", "redirect"}) {
				t.Fatal(err, target, want, events)
			}
		})
	}
	var target legacy.Text
	err := LoadBBSIndex(&BBSIndexState{}, BBSIndexSteps{
		QueryGet:       func(legacy.Text) (legacy.Text, error) { return nil, nil },
		ServerVariable: func(legacy.Text) (legacy.Text, error) { return nil, nil },
		Redirect:       func(value legacy.Text) error { target = value; return nil },
	})
	if err != nil || target.String() != "http:///bbs/book_list.aspx?action=class&siteid=&classid=&sid=" {
		t.Fatal(err, target)
	}
}

func TestBBSIndexFailurePrefixesAndMissingBoundaries(t *testing.T) {
	for _, action := range []string{"webAdmin", "webAdmin00", "wapAdmin", "wapAdmin00", "other"} {
		for fail := 1; fail <= 6; fail++ {
			t.Run(action+"/"+strconv.Itoa(fail), func(t *testing.T) {
				stop := errors.New("boundary stop")
				calls := 0
				record := func() error {
					calls++
					if calls == fail {
						return stop
					}
					return nil
				}
				err := LoadBBSIndex(&BBSIndexState{}, BBSIndexSteps{
					QueryGet:       func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(action), record() },
					ServerVariable: func(legacy.Text) (legacy.Text, error) { return nil, record() },
					Redirect:       func(legacy.Text) error { return record() },
				})
				if !errors.Is(err, stop) || calls != fail {
					t.Fatal(err, calls)
				}
			})
		}
	}
	if err := LoadBBSIndex(nil, BBSIndexSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	for _, p := range []BBSIndexSteps{{}, {QueryGet: func(legacy.Text) (legacy.Text, error) { return nil, nil }}, {QueryGet: func(legacy.Text) (legacy.Text, error) { return nil, nil }, ServerVariable: func(legacy.Text) (legacy.Text, error) { return nil, nil }}} {
		if err := LoadBBSIndex(&BBSIndexState{}, p); !errors.Is(err, ErrBBSIndexPending) {
			t.Fatal(err)
		}
	}
}
