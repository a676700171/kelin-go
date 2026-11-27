package repository

import (
	"database/sql"
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
)

func nativeAdminForumRepliesReviewTestAuthority(role string) ([]string, []sql.NullString, auth.NativeAdminForumRepliesAdmission) {
	names := []string{"userid", "siteid", "LockUser", "managerlvl", "isCheck"}
	cell := func(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }
	actor := []sql.NullString{cell("1000"), cell("1000"), cell("0"), cell(role), cell("0")}
	a := auth.NativeAdminForumRepliesAdmission{SiteID: 1000, ActorID: 1000, ActorSiteID: 1000, OwnerID: 1000, Role: role, IsCheckSite: "0", Index: 0, ReplyID: 9, Command: "check"}
	return names, actor, a
}

func TestNativeAdminForumRepliesReviewSQLBindsFullAuthorityAndAbsentTarget(t *testing.T) {
	names, actor, a := nativeAdminForumRepliesReviewTestAuthority("01")
	q, args, packet, err := nativeAdminForumRepliesReviewSQL(names, nil, actor, actor, a)
	if err != nil || packet <= int64(len(q)) || !strings.Contains(q, " AND t.`devid`=?") || !strings.Contains(q, " AND (o.`isCheck`<>1 OR o.`isCheck` IS NULL)") || !strings.Contains(q, " AND 1=0") || !strings.Contains(q, " AND BINARY a.`managerlvl` <=> BINARY ?") || !strings.Contains(q, " AND BINARY o.`LockUser` <=> BINARY ?") || args[7] != "1000" {
		t.Fatal(q, args, packet, err)
	}
	a.Global, a.Role = true, "00"
	actor[3].String = "00"
	q, _, _, err = nativeAdminForumRepliesReviewSQL(names, nil, actor, actor, a)
	if err != nil || strings.Contains(q, "t.`devid`") || strings.Contains(q, "o.`isCheck`<>1") {
		t.Fatal("global writer accidentally scoped or site-blocked", q, err)
	}
}

func TestNativeAdminForumRepliesReviewSQLRejects03AndSiteApproval(t *testing.T) {
	names, actor, a := nativeAdminForumRepliesReviewTestAuthority("03")
	if _, _, _, err := nativeAdminForumRepliesReviewSQL(names, nil, actor, actor, a); !errors.Is(err, auth.ErrNativeAdminForumRepliesDenied) {
		t.Fatal(err)
	}
	names, actor, a = nativeAdminForumRepliesReviewTestAuthority("01")
	actor[4] = sql.NullString{String: "1", Valid: true}
	if _, _, _, err := nativeAdminForumRepliesReviewSQL(names, nil, actor, actor, a); err == nil {
		t.Fatal("live site approval restriction bypassed")
	}
}

func TestNativeAdminForumRepliesReviewSQLKeepsNullTargetSnapshot(t *testing.T) {
	names, actor, a := nativeAdminForumRepliesReviewTestAuthority("00")
	a.Global = true
	target := make([]sql.NullString, 14)
	target[0] = sql.NullString{String: "9", Valid: true}
	target[9] = sql.NullString{String: "0", Valid: true}
	q, args, _, err := nativeAdminForumRepliesReviewSQL(names, target, actor, actor, a)
	if err != nil || strings.Contains(q, " AND 1=0") || !strings.Contains(q, " AND BINARY t.`isCheck` <=> BINARY ?") || args[len(args)-4] != nil {
		t.Fatal(q, args, err)
	}
	a.Command = "del"
	if _, _, _, err := nativeAdminForumRepliesReviewSQL(names, target, actor, actor, a); err == nil {
		t.Fatal("delete silently interpreted as review")
	}
}
