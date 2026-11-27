package repository

import (
	"database/sql"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
)

func nativeAdminForumReviewSQLFixture() ([]string, []sql.NullString, []sql.NullString, []sql.NullString, auth.NativeAdminForumReviewAdmission) {
	columns := []string{"userid", "siteid", "managerlvl", "LockUser"}
	actor := []sql.NullString{{String: "8", Valid: true}, {String: "9", Valid: true}, {String: "00", Valid: true}, {String: "0", Valid: true}}
	owner := []sql.NullString{{String: "7", Valid: true}, {String: "7", Valid: true}, {String: "01", Valid: true}, {String: "0", Valid: true}}
	post := make([]sql.NullString, 37)
	post[0] = sql.NullString{String: "71", Valid: true}
	post[1] = sql.NullString{String: "99", Valid: true}
	post[2] = sql.NullString{String: "999", Valid: true}
	post[13] = sql.NullString{String: "2026-11-16 21:00:00.123", Valid: true}
	post[24] = sql.NullString{String: "2", Valid: true}
	admission := auth.NativeAdminForumReviewAdmission{ScopeSiteID: 7, ActorID: 8, ActorSiteID: 9, OwnerID: 7, ActorRole: "00", Index: 0, PostID: 71, Desired: 0}
	return columns, post, actor, owner, admission
}

func TestNativeAdminForumReviewSQLUsesGlobalIDAndOnlyIsCheckSET(t *testing.T) {
	columns, post, actor, owner, admission := nativeAdminForumReviewSQLFixture()
	query, args, packet, err := nativeAdminForumReviewSQL(columns, post, actor, owner, admission)
	if err != nil || packet <= int64(len(query)) || len(args) != 6+37+8 || strings.Count(query, " <=> BINARY ?") != 45 { t.Fatal(query, len(args), packet, err) }
	if !strings.Contains(query, "SET t.`isCheck`=? WHERE t.`id`=?") || strings.Contains(query, "AND t.`userid`=?") || strings.Contains(query, "AND t.`book_classid`=?") || strings.Contains(query, "JOIN `class`") || strings.Contains(query, "book_top`=") || strings.Contains(query, "book_good`=") { t.Fatal("ordinary site/top/good scope substituted", query) }
	if args[0] != int64(8) || args[1] != int64(7) || args[2] != int64(0) || args[3] != int64(71) || args[4] != int64(9) || args[5] != int64(7) { t.Fatal(args[:6]) }
	for _, name := range nativeAdminForumReviewPostColumns { if !strings.Contains(query, "BINARY t.`"+name+"` <=> BINARY ?") { t.Fatal("missing raw target cell", name) } }
}

func TestNativeAdminForumReviewSQLPreservesNullRawTargetAndActorCells(t *testing.T) {
	columns, post, actor, owner, admission := nativeAdminForumReviewSQLFixture()
	post[1] = sql.NullString{}
	post[6] = sql.NullString{String: "<raw>&text", Valid: true}
	_, args, _, err := nativeAdminForumReviewSQL(columns, post, actor, owner, admission)
	if err != nil || args[6+8+1] != nil || args[6+8+6] != "<raw>&text" || args[6+8+13] != "2026-11-16 21:00:00.123" { t.Fatal(args, err) }
}

func TestNativeAdminForumReviewReadbackAllowsNullDeletedAndOtherOldStates(t *testing.T) {
	_, base, _, _, _ := nativeAdminForumReviewSQLFixture()
	states := []sql.NullString{{}, {String: "0", Valid: true}, {String: "1", Valid: true}, {String: "2", Valid: true}, {String: "-32768", Valid: true}, {String: "32767", Valid: true}}
	for _, old := range states {
		for _, desired := range []int64{0, 1} {
			before := slices.Clone(base); before[24] = old
			after := slices.Clone(before); after[24] = sql.NullString{String: strconv.FormatInt(desired, 10), Valid: true}
			if !nativeAdminForumReviewReadback(before, after, desired) { t.Fatal(old, desired) }
		}
	}
}

func TestNativeAdminForumReviewReadbackRequiresEveryOtherCellUnchanged(t *testing.T) {
	_, before, _, _, _ := nativeAdminForumReviewSQLFixture()
	after := slices.Clone(before); after[24] = sql.NullString{String: "0", Valid: true}
	if !nativeAdminForumReviewReadback(before, after, 0) { t.Fatal("valid complete readback rejected") }
	for index := range after {
		if index == 24 { continue }
		mutated := slices.Clone(after); mutated[index] = sql.NullString{String: "drift", Valid: true}
		if nativeAdminForumReviewReadback(before, mutated, 0) { t.Fatal("unchecked raw cell", index, nativeAdminForumReviewPostColumns[index]) }
	}
	if nativeAdminForumReviewReadback(before, after[:36], 0) || nativeAdminForumReviewReadback(nil, nil, 2) { t.Fatal("incomplete or invalid readback admitted") }
}

func TestNativeAdminForumReviewSQLZeroMatchCannotWriteAppearingRow(t *testing.T) {
	columns, _, actor, owner, admission := nativeAdminForumReviewSQLFixture()
	query, args, _, err := nativeAdminForumReviewSQL(columns, nil, actor, owner, admission)
	if err != nil || !strings.Contains(query, " AND 1=0") || len(args) != 14 || !nativeAdminForumReviewReadback(nil, nil, 0) { t.Fatal(query, args, err) }
	if nativeAdminForumReviewReadback(nil, make([]sql.NullString, 37), 0) { t.Fatal("concurrently appearing target called confirmed absence") }
}

func TestNativeAdminForumReviewSQLRejectsWrongAuthorityAndTargetIdentity(t *testing.T) {
	columns, post, actor, owner, admission := nativeAdminForumReviewSQLFixture()
	for _, role := range []string{"01", "02", "03", "04"} {
		wrong := slices.Clone(actor); wrong[2] = sql.NullString{String: role, Valid: true}
		if _, _, _, err := nativeAdminForumReviewSQL(columns, post, wrong, owner, admission); err == nil { t.Fatal("non00 authority accepted", role) }
	}
	wrong := slices.Clone(post); wrong[0].String = "72"
	if _, _, _, err := nativeAdminForumReviewSQL(columns, wrong, actor, owner, admission); err == nil { t.Fatal("cross-target snapshot accepted") }
	locked := slices.Clone(owner); locked[3].String = "1"
	if _, _, _, err := nativeAdminForumReviewSQL(columns, post, actor, locked, admission); err == nil { t.Fatal("locked owner accepted") }
}

func TestNativeAdminForumReviewAuthorityMatchesNativeFreshNotLockEqualsZeroSubset(t *testing.T) {
	columns, post, actor, owner, admission := nativeAdminForumReviewSQLFixture()
	for _, cell := range []sql.NullString{{}, {String: "0", Valid: true}, {String: "2", Valid: true}} {
		a, o := slices.Clone(actor), slices.Clone(owner); a[3], o[3] = cell, cell
		query, _, _, err := nativeAdminForumReviewSQL(columns, post, a, o, admission)
		if err != nil || !strings.Contains(query, "a.`LockUser`<>1 OR a.`LockUser` IS NULL") { t.Fatal(cell, query, err) }
	}
}

func TestNativeAdminForumReviewCurrentWitnessHas37ColumnsAndCorrectIsCheckOffset(t *testing.T) {
	if len(nativeAdminForumReviewPostColumns) != 37 || nativeAdminForumReviewPostColumns[24] != "isCheck" || nativeAdminForumReviewPostColumns[13] != "reDate" || nativeAdminForumReviewPostColumns[33] != "myGetMoney" { t.Fatal(nativeAdminForumReviewPostColumns) }
	if nativeAdminForumReviewBBSHash != "629BF98174DA92351481147245BC680ED6495A4FC75E27A45C49504D81D2109E" { t.Fatal("current DDL pin drift") }
}
