package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLinkIndexConfiguredDesktopPaths(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, action, target string
		paths                WAPLinkPagePaths
	}{
		{name: "ordinary-native", action: "webAdmin", target: "/link/userlist.html?classid=-002", paths: WAPLinkPagePaths{AdminDesktopList: "/link/userlist.html"}},
		{name: "super-native", action: "webAdmin00", target: "/link/admin_userlist.html?classid=-002", paths: WAPLinkPagePaths{AdminDesktopList00: "/link/admin_userlist.html"}},
		{name: "ordinary-relative", action: "webAdmin", target: "link/userlist.html?classid=-002", paths: WAPLinkPagePaths{AdminDesktopList: "link/userlist.html"}},
		{name: "ordinary-unconfigured", action: "webAdmin", target: "userlist.aspx?classid=-002", paths: WAPLinkPagePaths{AdminDesktopList00: "/link/admin_userlist.html"}},
		{name: "super-unconfigured", action: "webAdmin00", target: "admin_userlist.aspx?classid=-002", paths: WAPLinkPagePaths{AdminDesktopList: "/link/userlist.html"}},
		{name: "public-default", action: "", target: "http://host.test:8080/link/book_list.aspx?go=first&action=class&siteid=+001000&classid=-002&sid=A&x=+%25"},
		{name: "wap-default", action: "wapAdmin", target: "http://host.test:8080/link/admin_userlistWAP.aspx?siteid=+001000&classid=-002&sid=A&x=+%25"},
		{name: "wap-super-default", action: "wapAdmin00", target: "http://host.test:8080/link/admin_userlistWAP00.aspx?siteid=+001000&classid=-002&sid=A&x=+%25"},
		{name: "public-native", action: "", target: "/link/book_list.html?go=first&action=class&siteid=+001000&classid=-002&sid=A&x=+%25", paths: WAPLinkPagePaths{List: "/link/book_list.html"}},
		{name: "wap-native", action: "wapAdmin", target: "/link/admin_list.html?siteid=+001000&classid=-002&sid=A&x=+%25", paths: WAPLinkPagePaths{AdminList: "/link/admin_list.html"}},
		{name: "wap-super-native", action: "wapAdmin00", target: "/link/admin_list00.html?siteid=+001000&classid=-002&sid=A&x=+%25", paths: WAPLinkPagePaths{AdminList00: "/link/admin_list00.html"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.action != "webAdmin" && tc.action != "webAdmin00" {
				tc.paths.AdminDesktopList = "/link/userlist.html"
				tc.paths.AdminDesktopList00 = "/link/admin_userlist.html"
			}
			var events []string
			stop := errors.New("redirect termination")
			s := &WAPLinkIndexState{LinkPaths: tc.paths}
			err := LoadWAPLinkIndex(s, WAPLinkIndexSteps{
				QueryGet: func(key legacy.Text) (legacy.Text, error) {
					events = append(events, key.String())
					return x(map[string]string{"siteid": "+001000", "classid": "-002", "sid": "A&x=+%25", "action": tc.action}[key.String()]), nil
				},
				ServerVariable: func(key legacy.Text) (legacy.Text, error) {
					events = append(events, key.String())
					return x("host.test:8080"), nil
				},
				Redirect: func(target legacy.Text) error {
					events = append(events, "redirect")
					if target.String() != tc.target {
						t.Fatalf("dispatcher target = %q, want %q", target, tc.target)
					}
					return stop
				},
			})
			if err != stop || !reflect.DeepEqual(events, []string{"siteid", "classid", "sid", "action", "HTTP_HOST", "redirect"}) {
				t.Fatal("dispatcher order or termination changed", events, err)
			}
		})
	}
}

func TestWAPLinkIndexIncrement(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ name, action, target string }{
		{"default", "", "http://host.test:8080/link/book_list.aspx?go=first&action=class&siteid=+001000&classid=-002&sid=A&x=+%25"},
		{"webAdmin", "webAdmin", "userlist.aspx?classid=-002"},
		{"webAdmin00", "webAdmin00", "admin_userlist.aspx?classid=-002"},
		{"wapAdmin", "wapAdmin", "http://host.test:8080/link/admin_userlistWAP.aspx?siteid=+001000&classid=-002&sid=A&x=+%25"},
		{"wapAdmin00", "wapAdmin00", "http://host.test:8080/link/admin_userlistWAP00.aspx?siteid=+001000&classid=-002&sid=A&x=+%25"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &WAPLinkIndexState{}
			var events []string
			stop := errors.New("original redirect termination")
			p := WAPLinkIndexSteps{QueryGet: func(key legacy.Text) (legacy.Text, error) {
				events = append(events, key.String())
				return x(map[string]string{"siteid": "+001000", "classid": "-002", "sid": "A&x=+%25", "action": tc.action}[key.String()]), nil
			}, ServerVariable: func(key legacy.Text) (legacy.Text, error) {
				events = append(events, key.String())
				return x("host.test:8080"), nil
			}, Redirect: func(target legacy.Text) error {
				events = append(events, "redirect")
				if target.String() != tc.target {
					t.Fatal("raw dispatcher target changed", target)
				}
				return stop
			}}
			if err := LoadWAPLinkIndex(s, p); err != stop || !reflect.DeepEqual(events, []string{"siteid", "classid", "sid", "action", "HTTP_HOST", "redirect"}) || s.SiteID.String() != "+001000" || s.HTTPStart.String() != "http://host.test:8080/" {
				t.Fatal("dispatcher order/termination changed", events, s, err)
			}
		})
	}
	t.Run("null-and-ordinal-action", func(t *testing.T) {
		for _, action := range []legacy.Text{nil, x("WEBADMIN"), x("webAdmin "), x("webAdmin,wapAdmin")} {
			var target legacy.Text
			err := LoadWAPLinkIndex(&WAPLinkIndexState{}, WAPLinkIndexSteps{QueryGet: func(key legacy.Text) (legacy.Text, error) {
				if key.String() == "action" {
					return action, nil
				}
				return nil, nil
			}, ServerVariable: func(legacy.Text) (legacy.Text, error) { return nil, nil }, Redirect: func(value legacy.Text) error { target = value; return nil }})
			if err != nil || target.String() != "http:///link/book_list.aspx?go=first&action=class&siteid=&classid=&sid=" {
				t.Fatal("null concatenation or ordinal action changed", target, err)
			}
		}
	})
	t.Run("explicit-native-list-target", func(t *testing.T) {
		s := &WAPLinkIndexState{LinkPaths: WAPLinkPagePaths{List: "link/list.html"}}
		var target legacy.Text
		err := LoadWAPLinkIndex(s, WAPLinkIndexSteps{
			QueryGet: func(key legacy.Text) (legacy.Text, error) {
				return x(map[string]string{"siteid": "1000", "classid": "9", "sid": "token", "action": ""}[key.String()]), nil
			},
			ServerVariable: func(legacy.Text) (legacy.Text, error) { return x("example.test"), nil },
			Redirect:       func(value legacy.Text) error { target = value; return nil },
		})
		if err != nil || target.String() != "http://example.test/link/list.html?go=first&action=class&siteid=1000&classid=9&sid=token" {
			t.Fatal(target, err)
		}
	})
	t.Run("failure-prefix-and-partial-state", func(t *testing.T) {
		for at := 1; at <= 6; at++ {
			calls := 0
			stop := errors.New("scoped dependency failure")
			read := func(key legacy.Text) (legacy.Text, error) {
				calls++
				if calls == at {
					return nil, stop
				}
				return x(key.String() + "-value"), nil
			}
			s := &WAPLinkIndexState{}
			err := LoadWAPLinkIndex(s, WAPLinkIndexSteps{QueryGet: read, ServerVariable: read, Redirect: func(legacy.Text) error {
				calls++
				if at == calls {
					return stop
				}
				return nil
			}})
			if err != stop || calls != at {
				t.Fatal("failure outranked original prefix", at, calls, err)
			}
			fields := []legacy.Text{s.SiteID, s.ClassID, s.SID, s.Action}
			for i, value := range fields {
				if (i+1 < at) != (value != nil) {
					t.Fatal("failed getter assigned a field", at, i, value)
				}
			}
			if at <= 5 && s.HTTPStart != nil {
				t.Fatal("failed host read assigned prefix", at, s.HTTPStart)
			}
		}
	})
	t.Run("missing-dependency-boundaries", func(t *testing.T) {
		if err := LoadWAPLinkIndex(nil, WAPLinkIndexSteps{}); err != legacy.ErrCLRNullString {
			t.Fatal("null state became success", err)
		}
		if err := LoadWAPLinkIndex(&WAPLinkIndexState{}, WAPLinkIndexSteps{}); !errors.Is(err, ErrWAPLinkPending) {
			t.Fatal("missing query became success", err)
		}
		p := WAPLinkIndexSteps{QueryGet: func(legacy.Text) (legacy.Text, error) { return nil, nil }}
		if err := LoadWAPLinkIndex(&WAPLinkIndexState{}, p); !errors.Is(err, ErrWAPLinkPending) {
			t.Fatal("missing host became success", err)
		}
		p.ServerVariable = func(legacy.Text) (legacy.Text, error) { return nil, nil }
		if err := LoadWAPLinkIndex(&WAPLinkIndexState{}, p); !errors.Is(err, ErrWAPLinkPending) {
			t.Fatal("missing redirect became success", err)
		}
	})
}
