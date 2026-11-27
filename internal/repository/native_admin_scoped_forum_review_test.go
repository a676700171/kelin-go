package repository

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
)

func nativeAdminScopedForumSQLFixture() ([]string, []sql.NullString, []sql.NullString, []sql.NullString, auth.NativeAdminScopedForumReviewAdmission) {
	columns := []string{"userid", "siteid", "managerlvl", "LockUser", "isCheck"}
	actor := []sql.NullString{{String: "1001", Valid: true}, {String: "1000", Valid: true}, {String: "01", Valid: true}, {String: "0", Valid: true}, {String: "0", Valid: true}}
	owner := slices.Clone(actor)
	owner[0].String = "1000"
	post := make([]sql.NullString, 37)
	post[0] = sql.NullString{String: "71", Valid: true}
	post[1] = sql.NullString{String: "1000", Valid: true}
	post[2] = sql.NullString{String: "9", Valid: true}
	post[24] = sql.NullString{String: "1", Valid: true}
	admission := auth.NativeAdminScopedForumReviewAdmission{SiteID: 1000, ActorID: 1001, OwnerID: 1000, Role: "01", Index: 0, PostID: 71, Desired: 0}
	return columns, post, actor, owner, admission
}

func TestNativeAdminScopedForumReviewSQLIsSiteBoundAndNotGlobal00(t *testing.T) {
	columns, post, actor, owner, admission := nativeAdminScopedForumSQLFixture()
	query, args, packet, err := nativeAdminScopedForumReviewSQL(columns, post, actor, owner, admission)
	if err != nil || packet <= int64(len(query)) || len(args) != 7+10+37 {
		t.Fatal(query, len(args), packet, err)
	}
	for _, required := range []string{"SET t.`isCheck`=?", "AND t.`userid`=?", "BINARY a.`managerlvl`=BINARY '01'", "o.`isCheck`<>1 OR o.`isCheck` IS NULL"} {
		if !strings.Contains(query, required) {
			t.Fatal("missing real scope guard", required, query)
		}
	}
	if strings.Contains(query, "isCheckSite") || strings.Contains(query, "BINARY '00'") || strings.Contains(query, "t.`book_classid`=?") || strings.Contains(query, "book_top`=") || strings.Contains(query, "book_good`=") {
		t.Fatal("derived column, global or unrelated action substituted", query)
	}
	for _, name := range nativeAdminForumReviewPostColumns {
		if !strings.Contains(query, "BINARY t.`"+name+"` <=> BINARY ?") {
			t.Fatal("missing complete target cell", name)
		}
	}
}

func TestNativeAdminScopedForumReviewSQLRejectsForeignTargetAndActor(t *testing.T) {
	columns, post, actor, owner, admission := nativeAdminScopedForumSQLFixture()
	wrongPost := slices.Clone(post)
	wrongPost[1].String = "1002"
	if _, _, _, err := nativeAdminScopedForumReviewSQL(columns, wrongPost, actor, owner, admission); err == nil {
		t.Fatal("foreign site target admitted")
	}
	wrongActor := slices.Clone(actor)
	wrongActor[1].String = "1002"
	if _, _, _, err := nativeAdminScopedForumReviewSQL(columns, post, wrongActor, owner, admission); err == nil {
		t.Fatal("foreign site actor admitted")
	}
	for _, role := range []string{"00", "03", "04"} {
		wrongActor := slices.Clone(actor)
		wrongActor[2].String = role
		if _, _, _, err := nativeAdminScopedForumReviewSQL(columns, post, wrongActor, owner, admission); err == nil {
			t.Fatal("second allow01 gate bypassed", role)
		}
	}
}

func TestNativeAdminScopedForumReviewSQLPreservesForcedSiteApprovalDenial(t *testing.T) {
	columns, post, actor, owner, admission := nativeAdminScopedForumSQLFixture()
	owner[4].String = "1"
	if _, _, _, err := nativeAdminScopedForumReviewSQL(columns, post, actor, owner, admission); err == nil {
		t.Fatal("forced-site approval bypassed")
	}
	for _, cell := range []sql.NullString{{}, {String: "0", Valid: true}, {String: "2", Valid: true}} {
		owner[4] = cell
		if _, _, _, err := nativeAdminScopedForumReviewSQL(columns, post, actor, owner, admission); err != nil {
			t.Fatal("original !=1 domain narrowed", cell, err)
		}
	}
}

func TestNativeAdminScopedForumReviewSQLZeroMatchCannotWriteAppearingRow(t *testing.T) {
	columns, _, actor, owner, admission := nativeAdminScopedForumSQLFixture()
	query, args, _, err := nativeAdminScopedForumReviewSQL(columns, nil, actor, owner, admission)
	if err != nil || !strings.Contains(query, "AND 1=0") || len(args) != 17 {
		t.Fatal(query, args, err)
	}
}

func TestNativeAdminScopedForumReviewSQLLocksAndAllRawSnapshotsRemainBound(t *testing.T) {
	columns, post, actor, owner, admission := nativeAdminScopedForumSQLFixture()
	actor[3].String = "1"
	if _, _, _, err := nativeAdminScopedForumReviewSQL(columns, post, actor, owner, admission); err == nil {
		t.Fatal("locked actor admitted")
	}
	actor[3] = sql.NullString{}
	post[6] = sql.NullString{String: "<raw>&stored", Valid: true}
	query, args, _, err := nativeAdminScopedForumReviewSQL(columns, post, actor, owner, admission)
	if err != nil || !strings.Contains(query, "a.`LockUser`<>1 OR a.`LockUser` IS NULL") || args[7+10+6] != "<raw>&stored" {
		t.Fatal(query, args, err)
	}
}

func TestNativeAdminScopedForumSiteApprovalUsesRawIsCheckNotDTOName(t *testing.T) {
	columns, _, _, owner, _ := nativeAdminScopedForumSQLFixture()
	wrongColumns := slices.Clone(columns)
	wrongColumns[4] = "isCheckSite"
	if err := nativeAdminScopedForumSiteApproval(wrongColumns, owner); err == nil {
		t.Fatal("derived DTO name admitted as raw storage column")
	}
	columns = append(columns, "isCheckSite")
	owner = append(owner, sql.NullString{String: "1", Valid: true})
	if err := nativeAdminScopedForumSiteApproval(columns, owner); err != nil {
		t.Fatal("derived value overrode raw zero", err)
	}
	owner[4] = sql.NullString{String: "1", Valid: true}
	owner[5] = sql.NullString{String: "0", Valid: true}
	if err := nativeAdminScopedForumSiteApproval(columns, owner); err == nil {
		t.Fatal("raw forced-site approval bypassed by derived zero")
	}
	for _, value := range []string{"01", "bad"} {
		owner[4] = sql.NullString{String: value, Valid: true}
		if err := nativeAdminScopedForumSiteApproval(columns, owner); err == nil {
			t.Fatal("malformed raw cell admitted", value)
		}
	}
}
