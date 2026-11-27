package repository

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeMessageDeleteDistinguishesAbsentEmptyAndInvalidSystem(t *testing.T) {
	in := NativeMemberMessageDelete{Scope: auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, Operation: "delall", Types: "0"}
	where, args, write, e := nativeMessageDeletePredicate(in)
	if e != nil || write || where != "" || args != nil {
		t.Fatalf("%s %v %v %v", where, args, write, e)
	}
	empty := ""
	in.System = &empty
	where, args, write, e = nativeMessageDeletePredicate(in)
	if e != nil || !write || strings.Contains(where, "issystem") || len(args) != 2 {
		t.Fatalf("%s %v %v %v", where, args, write, e)
	}
	invalid := "x"
	in.System = &invalid
	where, args, write, e = nativeMessageDeletePredicate(in)
	if e != nil || write || where != "" || args != nil {
		t.Fatalf("%s %v %v %v", where, args, write, e)
	}
}
func TestNativeMessageDeleteConversationAndOutboxProtectFavorites(t *testing.T) {
	in := NativeMemberMessageDelete{Scope: auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, ID: 3, PeerID: 1002, Operation: "delother"}
	where, args, write, e := nativeMessageDeletePredicate(in)
	if e != nil || !write || !strings.Contains(where, "m.`isnew`<2 AND m.`issystem`<>2") || !slices.Equal(args, []any{int64(1000), int64(1001), int64(1002), int64(1002), int64(1001)}) {
		t.Fatalf("%s %v %v %v", where, args, write, e)
	}
	in.Operation, in.Types = "delall", "2"
	where, args, write, e = nativeMessageDeletePredicate(in)
	if e != nil || !write || !strings.Contains(where, "m.`isnew`=2 AND m.`issystem`<>2") || len(args) != 2 {
		t.Fatalf("%s %v %v %v", where, args, write, e)
	}
}
func TestNativeMessagePredicateAlwaysBindsActorAndSite(t *testing.T) {
	in := NativeMemberMessageDelete{Scope: auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, ID: 3, Operation: "del"}
	where, args, write, e := nativeMessageDeletePredicate(in)
	if e != nil || !write || !strings.Contains(where, "m.`siteid`=? AND m.`touserid`=?") || !slices.Equal(args, []any{int64(1000), int64(1001), int64(3)}) {
		t.Fatalf("%s %v %v %v", where, args, write, e)
	}
	in.Scope.UserID = 0
	if _, _, _, e := nativeMessageDeletePredicate(in); e == nil {
		t.Fatal("guest mutation admitted")
	}
}
func TestNativeMessageListNullableSystemIsAnExplicitNoFilter(t *testing.T) {
	q := NativeMemberMessageQuery{Scope: auth.NativeMemberMessageScope{SiteID: 1000, UserID: 1001}, Key: legacy.Text{}}
	where, args, e := nativeMessageListWhere(q)
	if e != nil || strings.Contains(where, "issystem") || len(args) != 2 {
		t.Fatalf("%s %v %v", where, args, e)
	}
	system := int64(-1)
	q.System = &system
	q.Outbox = true
	where, args, e = nativeMessageListWhere(q)
	if e != nil || !strings.Contains(where, "m.`isnew`=2") || !strings.Contains(where, "m.`issystem`=?") || len(args) != 3 || args[2] != system {
		t.Fatalf("%s %v %v", where, args, e)
	}
}
func TestNativeMessageReadbackDistinguishesSQLNullAndEmpty(t *testing.T) {
	got := []sql.NullString{{}, {String: "", Valid: true}, {String: "01", Valid: true}}
	if !nativeMessageCellsEqual(got, []any{nil, "", "01"}) || nativeMessageCellsEqual(got, []any{"", "", "1"}) {
		t.Fatal("NULL/raw text conflated")
	}
}
func TestNativeMessageActionNumericProofPreservesNullAndRejectsOverflow(t *testing.T) {
	got, e := nativeMessageAddNumber(sql.NullString{}, 1)
	if e != nil || got.Valid {
		t.Fatalf("%+v %v", got, e)
	}
	got, e = nativeMessageAddNumber(sql.NullString{String: "2", Valid: true}, 3)
	if e != nil || got.String != "5" || !got.Valid {
		t.Fatalf("%+v %v", got, e)
	}
	if _, e := nativeMessageAddNumber(sql.NullString{String: "9223372036854775807", Valid: true}, 1); e == nil {
		t.Fatal("overflow admitted")
	}
	if _, e := nativeMessageAddNumber(sql.NullString{String: "-9223372036854775808", Valid: true}, -1); e == nil {
		t.Fatal("underflow admitted")
	}
}
func TestNativeMessageProjectionKeepsOriginalTwelveColumnsAndDate(t *testing.T) {
	query := nativeMessageProjection("m")
	if strings.Count(query, ", AS ") != 0 || !strings.Contains(query, "DATE_FORMAT(m.`addtime`,'%Y-%m-%d %H:%i:%s') AS `addtime`") || !strings.HasSuffix(query, "m.`HangBiaoShi`") {
		t.Fatal(query)
	}
}
