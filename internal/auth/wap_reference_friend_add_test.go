package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func friendAddFixture(t *testing.T, values map[string]string) (*WAPReferenceFriendListState, WAPReferenceFriendAddSteps, *[]string) {
	x := legacy.TextFromString
	s, w, log := friendWriteFixture(t, values)
	p := WAPReferenceFriendAddSteps{WAPReferenceFriendWriteSteps: w,
		NewUser: func(legacy.Text) (any, error) { *log = append(*log, "newuser"); return &struct{}{}, nil },
		GetUser: func(_ any, target, site legacy.Text) (any, error) {
			*log = append(*log, "getuser")
			if target.String() != "24" || site.String() != "1000" {
				t.Fatal(target, site)
			}
			return &struct{}{}, nil
		},
		UserText:   func(any, string) (legacy.Text, error) { *log = append(*log, "nickname"); return x("target nick"), nil },
		TodayCount: func() (int64, error) { *log = append(*log, "today"); return 0, nil },
		IsLockUser: func(site, user, cl legacy.Text) (int64, error) {
			*log = append(*log, "lock")
			if site.String() != "1000" || user.String() != "23" || cl.String() != "0" {
				t.Fatal(site, user, cl)
			}
			return -1, nil
		},
		InsertFriend: func(target int64, nick legacy.Text) (bool, error) {
			*log = append(*log, "insert")
			if target != 24 || nick.String() != "target nick" {
				t.Fatal(target, nick)
			}
			return true, nil
		},
		GetLang: func(v legacy.Text) (legacy.Text, error) { *log = append(*log, "lang:"+v.String()); return v, nil },
		Now: func() (legacy.CLRDateTimeValue, error) {
			*log = append(*log, "now")
			return legacy.CLRDateTimeValue{}, nil
		},
		DateTimeText: func(legacy.CLRDateTimeValue) (legacy.Text, error) { *log = append(*log, "date"); return x("NOW"), nil },
		InsertMessage: func(target int64, title, body legacy.Text) error {
			*log = append(*log, "message")
			if target != 24 || !strings.HasSuffix(title.String(), "his friend") || body.String() != "????|????|Operation Time:NOW" {
				t.Fatal(target, title, body)
			}
			return nil
		},
		ActionUserDo: func(action int32) error {
			*log = append(*log, "action")
			if action != 6 {
				t.Fatal(action)
			}
			return nil
		},
	}
	return s, p, log
}

func TestWAPReferenceFriendWriteAddOrder(t *testing.T) {
	s, p, log := friendAddFixture(t, map[string]string{"touserid": " +0024 ", "friendtype": "00"})
	if err := AddWAPReferenceFriend(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"touserid", "friendtype", "post", "token:bbs_friend_add:24:0:1000:0", "newuser", "getuser", "new", "today", "lock", "nickname", "insert", "lang:????|????|to", "lang:TA???|TA???|his friend", "lang:????|????|Operation Time", "now", "date", "message", "reset:bbs_friend_add:24:0:1000:0", "action", "key", "size", "new", "getTotal", "count", "page", "top", "pager", "list"}
	if s.INFO.String() != "OK" || !slices.Equal(*log, want) {
		t.Fatal(s.INFO, *log)
	}
}

func TestWAPReferenceFriendWriteAddGates(t *testing.T) {
	for _, branch := range []string{"invalid-user", "invalid-type", "type5", "get", "token", "missing", "limit", "self", "lock", "duplicate", "black", "love"} {
		t.Run(branch, func(t *testing.T) {
			values := map[string]string{"touserid": "24", "friendtype": "0"}
			switch branch {
			case "invalid-user":
				values["touserid"] = "bad"
			case "invalid-type":
				values["friendtype"] = "4"
			case "type5":
				values["friendtype"] = "5"
			case "black":
				values["friendtype"] = "1"
			case "love":
				values["friendtype"] = "2"
			}
			s, p, log := friendAddFixture(t, values)
			want := "OK"
			switch branch {
			case "invalid-user":
				want = "NOTUSER"
			case "invalid-type", "type5":
				want = "INVALID"
			case "get":
				want = "CONFIRM"
				p.IsPost = func() (bool, error) { return false, nil }
			case "token":
				want = ""
				p.ValidToken = func(legacy.Text, legacy.Text) (bool, error) { return false, nil }
			case "missing":
				want = "NOTUSER"
				p.GetUser = func(any, legacy.Text, legacy.Text) (any, error) { return nil, nil }
			case "limit":
				want = "MAX"
				p.TodayCount = func() (int64, error) { return 10, nil }
			case "self":
				want = "MY"
				s.UserID = legacy.TextFromString("24")
			case "lock":
				want = "LOCK"
				p.IsLockUser = func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { return 0, nil }
			case "duplicate":
				want = "HASEXIST"
				p.InsertFriend = func(int64, legacy.Text) (bool, error) { return false, nil }
			case "love":
				p.InsertMessage = func(_ int64, title, _ legacy.Text) error {
					*log = append(*log, "message")
					if !strings.HasSuffix(title.String(), "his love") {
						t.Fatal(title)
					}
					return nil
				}
			}
			if err := AddWAPReferenceFriend(s, p); err != nil || s.INFO.String() != want || !slices.Contains(*log, "list") {
				t.Fatal(err, s.INFO, *log)
			}
			if branch == "token" && s.ERROR.String() != "Invalid action request." {
				t.Fatal(s.ERROR)
			}
			if slices.Contains(*log, "message") != (branch == "love") {
				t.Fatal("unexpected message", *log)
			}
			if slices.Contains(*log, "action") != (branch == "black" || branch == "love") {
				t.Fatal("unexpected action", *log)
			}
		})
	}
}

func TestWAPReferenceFriendWriteAddPartialFailure(t *testing.T) {
	for _, stage := range []string{"getuser", "newfriends", "today", "lock", "insert", "message", "reset", "action", "list"} {
		t.Run(stage, func(t *testing.T) {
			s, p, log := friendAddFixture(t, map[string]string{"touserid": "24", "friendtype": "0"})
			boom := errors.New(stage)
			switch stage {
			case "getuser":
				p.GetUser = func(any, legacy.Text, legacy.Text) (any, error) { return nil, boom }
			case "newfriends":
				p.Request.NewFriends = func(legacy.Text) (any, error) { return nil, boom }
			case "today":
				p.TodayCount = func() (int64, error) { return 0, boom }
			case "lock":
				p.IsLockUser = func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { return 0, boom }
			case "insert":
				p.InsertFriend = func(int64, legacy.Text) (bool, error) { return false, boom }
			case "message":
				p.InsertMessage = func(int64, legacy.Text, legacy.Text) error { return boom }
			case "reset":
				p.ResetToken = func(legacy.Text, legacy.Text) error { return boom }
			case "action":
				p.ActionUserDo = func(int32) error { return boom }
			case "list":
				p.Request.List = func(any, WAPReferenceUserInfoListQuery, bool) ([]*WAPReferenceFriendListItem, error) {
					return nil, boom
				}
			}
			err := AddWAPReferenceFriend(s, p)
			if stage == "list" {
				if err != nil || s.ERROR.String() != "Operation failed." {
					t.Fatal(err, s.ERROR)
				}
			} else if err != boom {
				t.Fatal(err)
			}
			committed := stage == "message" || stage == "reset" || stage == "action" || stage == "list"
			if slices.Contains(*log, "insert") != committed {
				t.Fatal(stage, *log)
			}
			infoOK := stage == "reset" || stage == "action" || stage == "list"
			if (s.INFO.String() == "OK") != infoOK {
				t.Fatal(stage, s.INFO)
			}
		})
	}
}

func TestWAPReferenceFriendWriteLimitRetainsValidSpelling(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		n         int64
	}{{"bad", "10", 10}, {"0", "10", 10}, {"-2", "10", 10}, {"101", "100", 100}, {" +0010 ", " +0010 ", 10}, {"100", "100", 100}} {
		s := NewWAPReferenceFriendListState(legacy.Text{}, legacy.TextFromString(tc.raw))
		if n := WAPReferenceFriendAddLimit(s); n != tc.n || s.AddFriendCount.String() != tc.want {
			t.Fatal(tc, n, s.AddFriendCount)
		}
	}
}
