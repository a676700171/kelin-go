package repository

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

// These four new owned fixtures exercise the real admitted entry, not HTTP or
// the old first-user fixture. Failed assertions deliberately leave their DBs.
func TestRegistrationAdmittedNativeSuccess20261108(t *testing.T) {
	f := newRegistrationAdmittedNativeFixture20261108(t, "success", false)
	in, site := f.input()
	id, err := f.run(t, in, site)
	if id != 1077 || err != nil {
		t.Fatal("admitted registration did not finish its original sequence", id, err)
	}
	registrationAdmittedNativePrefix20261108(t, f.before, f.after, f.earliest, f.latest, true, true, true, false)
	f.qualify(t)
}

func TestRegistrationAdmittedNativeWelcomeFailure20261108(t *testing.T) {
	f := newRegistrationAdmittedNativeFixture20261108(t, "welcome-failure", false)
	in, site := f.input()
	site.MailServer = "unclosed'"
	id, err := f.run(t, in, site)
	if id != 1077 || !errors.Is(err, ErrRegistrationWritePending) {
		t.Fatal("late welcome literal failure lost the committed identity", id, err)
	}
	registrationAdmittedNativePrefix20261108(t, f.before, f.after, f.earliest, f.latest, false, false, false, false)
	f.qualify(t)
}

func TestRegistrationAdmittedNativeRewardOverflow20261108(t *testing.T) {
	f := newRegistrationAdmittedNativeFixture20261108(t, "reward-overflow", true)
	in, site := f.input()
	id, err := f.run(t, in, site)
	var serverError *mysql.MySQLError
	if id != 1077 || !errors.As(err, &serverError) || serverError.Number != 1264 {
		t.Fatal("reward overflow did not retain the real server error and user identity", id, err)
	}
	registrationAdmittedNativePrefix20261108(t, f.before, f.after, f.earliest, f.latest, true, false, false, true)
	f.qualify(t)
}

func TestRegistrationAdmittedNativeInviteFailure20261108(t *testing.T) {
	f := newRegistrationAdmittedNativeFixture20261108(t, "invite-failure", false)
	in, site := f.input()
	in.RegCode = "unclosed'"
	id, err := f.run(t, in, site)
	if id != 1077 || !errors.Is(err, ErrRegistrationWritePending) {
		t.Fatal("late invitation literal failure lost the committed identity", id, err)
	}
	registrationAdmittedNativePrefix20261108(t, f.before, f.after, f.earliest, f.latest, true, true, false, false)
	f.qualify(t)
}

func registrationAdmittedNativeColumn20261108(t *testing.T, snapshot registrationNativeFirstSnapshot20261108, name string) int {
	t.Helper()
	index := -1
	for i, column := range snapshot.Columns {
		if column == name {
			if index != -1 {
				t.Fatal("duplicate original column", name)
			}
			index = i
		}
	}
	if index == -1 {
		t.Fatal("missing original column", name)
	}
	return index
}

func registrationAdmittedNativeCell20261108(t *testing.T, cell registrationNativeFirstCell20261108, expected registrationNativeFirstCell20261108, label string) {
	t.Helper()
	if cell.Null != expected.Null || string(cell.Bytes) != string(expected.Bytes) || cell.Null && len(cell.Bytes) != 0 {
		t.Fatalf("%s: NULL=%t bytes=%q; want NULL=%t bytes=%q", label, cell.Null, cell.Bytes, expected.Null, expected.Bytes)
	}
}

func registrationAdmittedNativeLiteralRow20261108(t *testing.T, snapshot registrationNativeFirstSnapshot20261108, row int, values map[string]string, nulls []string, clockKind string, earliest, latest time.Time) {
	t.Helper()
	want := make(map[string]registrationNativeFirstCell20261108, len(snapshot.Columns))
	for name, value := range values {
		want[name] = registrationNativeFirstCell20261108{Bytes: []byte(value)}
	}
	for _, name := range nulls {
		if _, duplicate := want[name]; duplicate {
			t.Fatal("duplicate independent expected column", name)
		}
		want[name] = registrationNativeFirstCell20261108{Null: true}
	}
	if len(want) != len(snapshot.Columns) || row >= len(snapshot.Rows) || len(snapshot.Rows[row]) != len(snapshot.Columns) {
		t.Fatal("independent expectation must cover every original row cell")
	}
	seen := make(map[string]bool, len(want))
	for i, name := range snapshot.Columns {
		expected, ok := want[name]
		if !ok || seen[name] {
			t.Fatal("unexpected/duplicate original projection", name)
		}
		seen[name] = true
		cell := snapshot.Rows[row][i]
		if name == "addtime" && clockKind != "" {
			registrationAdmittedNativeClock20261108(t, cell, clockKind, earliest, latest)
		} else {
			registrationAdmittedNativeCell20261108(t, cell, expected, fmt.Sprintf("row%d/%s", row, name))
		}
	}
}

func registrationAdmittedNativeClock20261108(t *testing.T, cell registrationNativeFirstCell20261108, kind string, earliest, latest time.Time) {
	t.Helper()
	if cell.Null || latest.Before(earliest) || latest.Sub(earliest) > 30*time.Second {
		t.Fatal("native statement timestamp lacks a bounded independent clock bracket")
	}
	stamp, err := time.ParseInLocation("2006-01-02 15:04:05.999999999", string(cell.Bytes), earliest.Location())
	if err != nil {
		t.Fatal("native original datetime transport", err)
	}
	var round func(time.Time) time.Time
	switch kind {
	case "small":
		round = func(value time.Time) time.Time {
			minute := value.Truncate(time.Minute)
			if value.Sub(minute) >= 29*time.Second+998500*time.Microsecond {
				minute = minute.Add(time.Minute)
			}
			return minute
		}
		if stamp.Second() != 0 || stamp.Nanosecond() != 0 {
			t.Fatal("native message timestamp was not minute-quantized")
		}
	case "datetime":
		// The saved cast path rounds to milliseconds, then 1/300-second ticks,
		// then their three-decimal transport. This is a live bracket, not a new
		// original-engine clock oracle or a copy of generated plan arguments.
		round = func(value time.Time) time.Time {
			millis := (value.Nanosecond() + 500000) / 1000000
			ticks := (millis*3 + 5) / 10
			transportMillis := (ticks*1000 + 150) / 300
			return value.Truncate(time.Second).Add(time.Duration(transportMillis) * time.Millisecond)
		}
		millis := stamp.Nanosecond() / int(time.Millisecond)
		if stamp.Nanosecond()%int(time.Millisecond) != 0 || millis%10 != 0 && millis%10 != 3 && millis%10 != 7 {
			t.Fatal("native friend timestamp was not original datetime tick transport")
		}
	default:
		t.Fatal("unknown independent native timestamp kind", kind)
	}
	if stamp.Before(round(earliest)) || stamp.After(round(latest)) {
		t.Fatal("native statement timestamp escaped independent server samples", cell.Bytes, earliest, latest)
	}
}

func registrationAdmittedNativePrefix20261108(t *testing.T, beforeTables, afterTables map[string]registrationNativeFirstSnapshot20261108, earliest, latest time.Time, welcome, reward, invite, overflow bool) {
	t.Helper()
	if len(beforeTables) != 4 || len(afterTables) != 4 {
		t.Fatal("all four original tables must be independently snapshotted")
	}
	for table, width := range map[string]int{"user": 71, "wap_message": 12, "wap_friends": 10, "user_regcode": 5} {
		before, beforeOK := beforeTables[table]
		after, afterOK := afterTables[table]
		if !beforeOK || !afterOK || len(before.Columns) != width || !reflect.DeepEqual(before.Columns, after.Columns) ||
			registrationProfileAllocatorDDL20261108(before.DDL, "0") != registrationProfileAllocatorDDL20261108(after.DDL, "0") {
			t.Fatal("full original DDL/projection changed beyond allocator", table)
		}
		for _, snapshot := range []registrationNativeFirstSnapshot20261108{before, after} {
			for _, row := range snapshot.Rows {
				if len(row) != width {
					t.Fatal("incomplete native row", table)
				}
			}
		}
	}
	userBefore, userAfter := beforeTables["user"], afterTables["user"]
	if userBefore.Allocator != 1077 || len(userBefore.Rows) != 1 || userAfter.Allocator != 1078 || len(userAfter.Rows) != 2 {
		t.Fatal("native user/referrer row and allocator prefix differs")
	}
	userid := registrationAdmittedNativeColumn20261108(t, userBefore, "userid")
	if string(userBefore.Rows[0][userid].Bytes) != "42" || userBefore.Rows[0][userid].Null {
		t.Fatal("exact original seeded referrer identity required")
	}
	money := registrationAdmittedNativeColumn20261108(t, userBefore, "money")
	experience := registrationAdmittedNativeColumn20261108(t, userBefore, "expR")
	siteid := registrationAdmittedNativeColumn20261108(t, userBefore, "siteid")
	seedMoney := "75"
	if overflow {
		seedMoney = strconv.FormatInt(math.MaxInt64, 10)
	}
	for index, value := range map[int]string{money: seedMoney, experience: "4", siteid: "1000"} {
		registrationAdmittedNativeCell20261108(t, userBefore.Rows[0][index], registrationNativeFirstCell20261108{Bytes: []byte(value)}, "referrer baseline")
	}
	wantReferrer := append([]registrationNativeFirstCell20261108(nil), userBefore.Rows[0]...)
	if reward {
		wantReferrer[money] = registrationNativeFirstCell20261108{Bytes: []byte("87")}
		wantReferrer[experience] = registrationNativeFirstCell20261108{Bytes: []byte("7")}
	}
	if string(userAfter.Rows[0][userid].Bytes) != "42" || string(userAfter.Rows[1][userid].Bytes) != "1077" {
		t.Fatal("full native user projection did not retain primary ordering")
	}
	for i, expected := range wantReferrer {
		registrationAdmittedNativeCell20261108(t, userAfter.Rows[0][i], expected, "referrer/"+userBefore.Columns[i])
	}
	newUser := userAfter
	newUser.Rows = userAfter.Rows[1:]
	registrationNativeFirstRows20261108Check(t, newUser, 1, earliest, latest)

	messages := afterTables["wap_message"]
	wantMessages := 0
	if welcome {
		wantMessages++
	}
	if reward {
		wantMessages++
	}
	if len(beforeTables["wap_message"].Rows) != 0 || beforeTables["wap_message"].Allocator != 103 || len(messages.Rows) != wantMessages || messages.Allocator != int64(103+wantMessages) {
		t.Fatal("message statement/allocator prefix differs")
	}
	if !reflect.DeepEqual(messages.Columns, []string{"id", "siteid", "userid", "nickname", "title", "content", "touserid", "tonickname", "isnew", "issystem", "addtime", "HangBiaoShi"}) {
		t.Fatal("message expectation must cover all original twelve columns")
	}
	if welcome {
		registrationAdmittedNativeLiteralRow20261108(t, messages, 0, map[string]string{
			"id": "103", "siteid": "1000", "userid": "1000", "nickname": "owner", "title": "site \u6b22\u8fce\u60a8\uff01",
			"content": "welcome body", "touserid": "1077", "isnew": "1", "issystem": "1", "addtime": "",
		}, []string{"tonickname", "HangBiaoShi"}, "small", earliest, latest)
	}
	if reward {
		registrationAdmittedNativeLiteralRow20261108(t, messages, 1, map[string]string{
			"id": "104", "siteid": "1000", "userid": "1000", "nickname": "owner",
			"title":   "\u65b0\u4f1a\u5458 native \u6ce8\u518c\u6210\u529f\uff0c\u4f60\u83b7\u5f9712\u4e2acoins\u5956\u52b1\uff01\u7ecf\u9a8c\u83b7\u5f97\uff1a3",
			"content": "\u63a8\u8350\u6210\u529f", "touserid": "42", "isnew": "1", "issystem": "1", "addtime": "",
		}, []string{"tonickname", "HangBiaoShi"}, "small", earliest, latest)
	}
	friends := afterTables["wap_friends"]
	wantFriends := 0
	if reward {
		wantFriends = 1
	}
	if len(beforeTables["wap_friends"].Rows) != 0 || beforeTables["wap_friends"].Allocator != 1 || len(friends.Rows) != wantFriends || friends.Allocator != int64(1+wantFriends) {
		t.Fatal("friend statement/allocator prefix differs")
	}
	if !reflect.DeepEqual(friends.Columns, []string{"id", "siteid", "userid", "frienduserid", "friendusername", "friendnickname", "rank", "addtime", "friendtype", "HangBiaoShi"}) {
		t.Fatal("friend expectation must cover all original ten columns")
	}
	if reward {
		registrationAdmittedNativeLiteralRow20261108(t, friends, 0, map[string]string{
			"id": "1", "siteid": "1000", "userid": "42", "frienduserid": "1077", "friendusername": "", "friendnickname": "native", "rank": "0", "addtime": "", "friendtype": "5",
		}, []string{"HangBiaoShi"}, "datetime", earliest, latest)
	}
	inviteBefore, inviteAfter := beforeTables["user_regcode"], afterTables["user_regcode"]
	if inviteBefore.Allocator != 5 || inviteAfter.Allocator != 5 || len(inviteBefore.Rows) != 4 || len(inviteAfter.Rows) != 4 ||
		!reflect.DeepEqual(inviteBefore.Columns, []string{"id", "siteid", "regcode", "userid", "HangBiaoShi"}) {
		t.Fatal("original invitation table/allocator projection differs")
	}
	for i, seed := range []struct{ id, site, code, user string }{
		{"1", "1000", "abc", "11"}, {"2", "2000", "ABC", "22"}, {"3", "1000", "AbC ", "33"}, {"4", "1000", "other", "44"},
	} {
		values := map[string]string{"id": seed.id, "siteid": seed.site, "regcode": seed.code, "userid": seed.user}
		registrationAdmittedNativeLiteralRow20261108(t, inviteBefore, i, values, []string{"HangBiaoShi"}, "", earliest, latest)
		if invite && (seed.id == "1" || seed.id == "3") {
			values["userid"] = "1077"
		}
		registrationAdmittedNativeLiteralRow20261108(t, inviteAfter, i, values, []string{"HangBiaoShi"}, "", earliest, latest)
	}
}
