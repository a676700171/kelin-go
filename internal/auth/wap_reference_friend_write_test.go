package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func friendWriteFixture(t *testing.T, values map[string]string) (*WAPReferenceFriendListState, WAPReferenceFriendWriteSteps, *[]string) {
	s, q, log := referenceFriendListFixture(t, values)
	p := WAPReferenceFriendWriteSteps{Request: q,
		IsPost: func() (bool, error) { *log = append(*log, "post"); return true, nil },
		ValidToken: func(action, object legacy.Text) (bool, error) {
			*log = append(*log, "token:"+action.String()+":"+object.String())
			return true, nil
		},
		ResetToken: func(action, object legacy.Text) error {
			*log = append(*log, "reset:"+action.String()+":"+object.String())
			return nil
		},
	}
	return s, p, log
}

func TestWAPReferenceFriendWriteDeleteNormalizationOrder(t *testing.T) {
	x := legacy.TextFromString
	base, p, log := friendWriteFixture(t, map[string]string{"action": " GoDeL ", "id": " +007 ", "page": "999", "friendtype": "4"})
	s := NewWAPReferenceFriendDeleteState(x("saved-instance"))
	s.WAPLoadBodyState = base.WAPLoadBodyState
	err := LoadWAPReferenceFriendDeletePage(s, WAPReferenceFriendDeletePageSteps{p, func(site, user, id int64, all bool) error {
		if site != 1000 || user != 23 || id != 7 || all {
			t.Fatal(site, user, id, all)
		}
		*log = append(*log, "delete")
		s.ID = x("changed")
		return nil
	}})
	want := []string{"action", "backurl", "id", "page", "friendtype", "login", "post", "token:bbs_friend_delete:godel:+007:0:1000:0", "delete", "reset:bbs_friend_delete:godel:+007:0:1000:0"}
	if err != nil || s.INFO.String() != "OK" || s.Page.String() != "100" || !slices.Equal(*log, want) {
		t.Fatal(err, s.INFO, s.Page, *log)
	}
}

func TestWAPReferenceFriendWriteDeleteGatesAndFailures(t *testing.T) {
	for _, tc := range []struct {
		name, action, id string
		post, token      bool
		info, problem    string
		writes, resets   int
	}{
		{"confirm", "del", "7", true, true, "", "", 0, 0},
		{"clear-confirm", "delall", "", true, true, "", "", 0, 0},
		{"get", "godel", "7", false, true, "", "Invalid action request.", 0, 0},
		{"bad-token-before-id", "godel", "bad", true, false, "", "Invalid action request.", 0, 0},
		{"bad-id", "godel", "bad", true, true, "Invalid parameter.", "", 0, 0},
		{"zero-id", "godel", "0", true, true, "Invalid parameter.", "", 0, 0},
		{"overflow", "godel", "9223372036854775808", true, true, "Invalid parameter.", "", 0, 0},
		{"clear-raw-id", "godelall", "bad", true, true, "OK", "", 1, 1},
		{"zero-row-ok", "godel", "7", true, true, "OK", "", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, p, _ := friendWriteFixture(t, map[string]string{"action": tc.action, "id": tc.id, "friendtype": "5"})
			s := NewWAPReferenceFriendDeleteState(legacy.Text{})
			s.WAPLoadBodyState = base.WAPLoadBodyState
			tokens, writes, resets := 0, 0, 0
			p.IsPost = func() (bool, error) { return tc.post, nil }
			p.ValidToken = func(_, object legacy.Text) (bool, error) {
				tokens++
				if !strings.Contains(object.String(), ":"+tc.id+":5:") {
					t.Fatal(object)
				}
				return tc.token, nil
			}
			p.ResetToken = func(legacy.Text, legacy.Text) error { resets++; return nil }
			err := LoadWAPReferenceFriendDeletePage(s, WAPReferenceFriendDeletePageSteps{p, func(_, _, id int64, all bool) error {
				writes++
				if all && id != 5 {
					t.Fatal(id)
				}
				return nil
			}})
			if err != nil || s.INFO.String() != tc.info || s.ERROR.String() != tc.problem || writes != tc.writes || resets != tc.resets || !tc.post && tokens != 0 {
				t.Fatal(err, s.INFO, s.ERROR, writes, resets, tokens)
			}
		})
	}
	for _, failure := range []string{"login", "post", "token", "delete", "reset"} {
		t.Run(failure, func(t *testing.T) {
			base, p, log := friendWriteFixture(t, map[string]string{"action": "godel", "id": "7"})
			s := NewWAPReferenceFriendDeleteState(legacy.Text{})
			s.WAPLoadBodyState = base.WAPLoadBodyState
			boom := errors.New(failure)
			w := WAPReferenceFriendDeletePageSteps{p, func(int64, int64, int64, bool) error { *log = append(*log, "delete"); return nil }}
			switch failure {
			case "login":
				w.Request.IsLogin = func(legacy.Text, legacy.Text) error { return boom }
			case "post":
				w.IsPost = func() (bool, error) { return false, boom }
			case "token":
				w.ValidToken = func(legacy.Text, legacy.Text) (bool, error) { return false, boom }
			case "delete":
				w.Delete = func(int64, int64, int64, bool) error { return boom }
			case "reset":
				w.ResetToken = func(legacy.Text, legacy.Text) error { return boom }
			}
			if err := LoadWAPReferenceFriendDeletePage(s, w); err != boom || len(s.INFO) != 0 {
				t.Fatal(err, s.INFO)
			}
		})
	}
}

func friendModifyFixture(t *testing.T, values map[string]string) (*WAPReferenceFriendModifyState, WAPReferenceFriendModifyPageSteps, *[]string) {
	x := legacy.TextFromString
	base, w, log := friendWriteFixture(t, values)
	s := NewWAPReferenceFriendModifyState(x("saved-instance"))
	s.WAPLoadBodyState = base.WAPLoadBodyState
	book := &WAPReferenceFriendListItem{ID: 7, SiteID: 1000, UserID: 23, FriendUserID: 24, FriendNickname: x("raw nick"), FriendType: 2, Rank: 8, HangBiaoShi: 3}
	p := WAPReferenceFriendModifyPageSteps{WAPReferenceFriendWriteSteps: w,
		GetModel: func(_ any, id int64) (*WAPReferenceFriendListItem, error) {
			*log = append(*log, "model")
			if id != 7 {
				t.Fatal(id)
			}
			return book, nil
		},
		GetModelByFriend: func(_ any, site, user int64, kind int32, target int64) (*WAPReferenceFriendListItem, error) {
			*log = append(*log, "byfriend")
			if site != 1000 || user != 23 || kind != 0 || target != 24 {
				t.Fatal(site, user, kind, target)
			}
			return book, nil
		},
		ModelNumber: func(_ any, field string) (int64, error) {
			*log = append(*log, field)
			if field == "siteid" {
				return 1000, nil
			}
			return 23, nil
		},
		Left: func(v legacy.Text, n int) (legacy.Text, error) {
			*log = append(*log, "left")
			if n != 30 {
				t.Fatal(n)
			}
			return v[:min(len(v), n)], nil
		},
		Update: func(_ any, v *WAPReferenceFriendListItem) error {
			*log = append(*log, "update")
			if v != book {
				t.Fatal("model replaced")
			}
			return nil
		},
		ShowTip: func(v, _ legacy.Text) error { *log = append(*log, "tip:"+v.String()); return nil },
	}
	return s, p, log
}

func TestWAPReferenceFriendWriteModifyFullModelAndOrder(t *testing.T) {
	s, p, log := friendModifyFixture(t, map[string]string{"action": " GOMOD ", "id": " +007 ", "touserid": "wrong", "friendtype": "5", "page": "-2", "remark": strings.Repeat("x", 29) + "\U0001f600"})
	if err := LoadWAPReferenceFriendModifyPage(s, p); err != nil {
		t.Fatal(err)
	}
	want := []string{"action", "id", "touserid", "page", "friendtype", "backurl", "login", "new", "model", "siteid", "userid", "post", "token:bbs_friend_modify:7:1000:23:0", "remark", "left", "update", "reset:bbs_friend_modify:7:1000:23:0"}
	if !slices.Equal(*log, want) || s.INFO.String() != "OK" || s.ID.String() != "7" || s.Page.String() != "1" || s.Book.FriendType != 2 || s.FriendType.String() != "5" || len(s.Book.FriendUsername) != 30 || s.Book.FriendUsername[29] != 0xd83d {
		t.Fatal(*log, s, s.Book)
	}
}

func TestWAPReferenceFriendWriteModifyLookupAndOwnership(t *testing.T) {
	for _, branch := range []string{"byfriend", "invalid", "missing", "foreign-site", "foreign-user", "GET", "bad-token", "update-error", "reset-error"} {
		t.Run(branch, func(t *testing.T) {
			values := map[string]string{"action": "gomod", "id": "7", "friendtype": "2", "remark": "remark"}
			if branch == "byfriend" {
				values["id"] = "bad"
				values["touserid"] = "24"
			}
			if branch == "invalid" {
				values["id"] = "bad"
			}
			s, p, log := friendModifyFixture(t, values)
			get := p.GetModel
			p.GetModel = func(o any, id int64) (*WAPReferenceFriendListItem, error) {
				v, e := get(o, id)
				switch branch {
				case "missing":
					return nil, e
				case "foreign-site":
					v.SiteID = 999
				case "foreign-user":
					v.UserID = 999
				}
				return v, e
			}
			if branch == "GET" {
				p.IsPost = func() (bool, error) { return false, nil }
			}
			if branch == "bad-token" {
				p.ValidToken = func(legacy.Text, legacy.Text) (bool, error) { return false, nil }
			}
			boom := errors.New(branch)
			if branch == "update-error" {
				p.Update = func(any, *WAPReferenceFriendListItem) error { return boom }
			}
			if branch == "reset-error" {
				p.ResetToken = func(legacy.Text, legacy.Text) error { return boom }
			}
			err := LoadWAPReferenceFriendModifyPage(s, p)
			if strings.HasSuffix(branch, "error") {
				if err != boom || len(s.INFO) != 0 {
					t.Fatal(err, s.INFO)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			switch branch {
			case "byfriend":
				if s.INFO.String() != "OK" || s.ID.String() != "7" || !slices.Contains(*log, "byfriend") {
					t.Fatal(s, *log)
				}
			case "GET", "bad-token":
				if s.ERROR.String() != "Invalid action request." || slices.Contains(*log, "update") {
					t.Fatal(s, *log)
				}
			default:
				if !strings.HasPrefix((*log)[len(*log)-1], "tip:") || slices.Contains(*log, "post") || slices.Contains(*log, "update") {
					t.Fatal(*log)
				}
			}
		})
	}
}

func TestWAPReferenceFriendWriteModifyResetRecomputesObject(t *testing.T) {
	s, p, log := friendModifyFixture(t, map[string]string{"id": "7", "action": "gomod"})
	prior := p.Update
	p.Update = func(o any, v *WAPReferenceFriendListItem) error {
		s.ID = legacy.TextFromString("8")
		return prior(o, v)
	}
	if err := LoadWAPReferenceFriendModifyPage(s, p); err != nil || (*log)[len(*log)-1] != "reset:bbs_friend_modify:8:1000:23:0" {
		t.Fatal(err, *log)
	}
}

func TestWAPReferenceFriendWritePageBoundaries(t *testing.T) {
	for raw, want := range map[string]string{"": "1", "-1": "1", "0": "1", "bad": "1", "+0012": "12", "100": "100", "101": "100", "9223372036854775808": "1"} {
		if got := referenceFriendPage(legacy.TextFromString(raw)); got.String() != want {
			t.Fatal(raw, got)
		}
	}
}
