package repository

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func clanReviewTestLease(t *testing.T) (*NativeClanLease, sqlmock.Sqlmock) {
	l, m := clanReadTestLease(t)
	l.command = true
	l.repository.Pool.Binding = NativeMemberCommonEffectsBinding{ServerUUID: "fixture-server", Schema: "fixture", Actor: "fixture@localhost"}
	l.repository.Schema.Objects = map[string][32]byte{}
	// These deliberately synthetic pins exist only inside sqlmock. They are
	// never exported as runtime metadata or used to enable a real repository.
	for _, name := range nativeClanRequiredObjects {
		l.repository.Schema.Objects[name] = NativeClanSchemaDigest("unit-fixture:" + name)
	}
	return l, m
}

func clanReviewExpectGrants(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`"))
}

func clanReviewExpectCommandGuard(mock sqlmock.Sqlmock, table string) {
	clanReviewExpectCommandGuardTables(mock, []string{table}, 1)
}

func clanReviewExpectCommandGuardTables(mock sqlmock.Sqlmock, tables []string, privileges int) {
	mock.ExpectQuery(nativeMemberOnlineBindingSQL).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow("fixture-server", "fixture", "fixture@localhost", 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
	for _, name := range nativeClanRequiredObjects {
		mock.ExpectQuery("SHOW CREATE TABLE `" + name + "`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(name, "unit-fixture:"+name))
	}
	clanReviewExpectGrants(mock)
	mock.ExpectQuery("SELECT @@global.partial_revokes").WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(0))
	for _, table := range tables {
		mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?").WithArgs(table).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.KEY_COLUMN_USAGE WHERE (TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND REFERENCED_TABLE_NAME IS NOT NULL) OR (REFERENCED_TABLE_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)").WithArgs(table, table).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	}
	for i := 0; i < privileges; i++ {
		clanReviewExpectGrants(mock)
	}
}

func clanReviewExpectRequest(mock sqlmock.Sqlmock, found bool) {
	rows := sqlmock.NewRows(nativeClanRequestColumns[:10])
	if found {
		rows.AddRow("9", "1000", "7", "0", "3", "0", "request", "2026-11-20 04:00:00", "1", "0")
	}
	mock.ExpectQuery("SELECT "+nativeClanProjection(nativeClanRequestColumns[:10])+" FROM `wap_clan_request` WHERE `siteid`=? AND `userid`=? AND `clan_id`=? LIMIT ? OFFSET ?").WithArgs(int64(1000), int64(7), int64(3), int64(1), int64(0)).WillReturnRows(rows)
}

func clanReviewExpectDelete(mock sqlmock.Sqlmock) {
	clanReviewExpectCommandGuard(mock, "wap_clan_request")
	mock.ExpectExec("DELETE FROM `wap_clan_request` WHERE `siteid`=? AND `userid`=? AND `clan_id`=?").WithArgs(int64(1000), int64(7), int64(3)).WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectQuery("SELECT COUNT(*) FROM `wap_clan_request` WHERE `siteid`=? AND `userid`=? AND `clan_id`=?").WithArgs(int64(1000), int64(7), int64(3)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func TestNativeClanReviewRepeatedUsesBaseTOP1AndNeverWrites(t *testing.T) {
	l, m := clanReviewTestLease(t)
	clanReviewExpectRequest(m, false)
	out, err := l.ReviewJoinRequest(&NativeClan{SiteID: 1000, ID: 3}, 7, "0007", 1000, "reviewer", "fixture-ip", true)
	if err != nil || !out.Repeated || len(out.Receipts) != 0 {
		t.Fatal(out, err)
	}
}

func TestNativeClanReviewSettingFailureKeepsDeletedDuplicateRequests(t *testing.T) {
	l, m := clanReviewTestLease(t)
	clanReviewExpectRequest(m, true)
	clanReviewExpectDelete(m)
	m.ExpectQuery("SELECT "+nativeClanProjection(nativeClanSettingColumns)+" FROM `wap_clan_setting` WHERE `siteid`=? LIMIT ? OFFSET ?").WithArgs(int64(1000), int64(1), int64(0)).WillReturnRows(sqlmock.NewRows(nativeClanSettingColumns))
	out, err := l.ReviewJoinRequest(&NativeClan{SiteID: 1000, ID: 3}, 7, "7", 1000, "reviewer", "fixture-ip", true)
	if !errors.Is(err, legacy.ErrCLRNullString) || out.Repeated || len(out.Receipts) != 1 || !out.Receipts[0].Committed || !out.Receipts[0].ReadBackVerified || out.Receipts[0].Affected != 2 {
		t.Fatal(out, err)
	}
}

func TestNativeClanApprovedInlineMemberKeepsDatabaseClockAndNullHang(t *testing.T) {
	l, m := clanReviewTestLease(t)
	clanReviewExpectCommandGuard(m, "wap_clan_user")
	m.ExpectExec("INSERT INTO `wap_clan_user` (`siteid`,`userid`,`ismaster`,`clan_id`,`clan_joindate`,`power`,`mark`,`pk_attack`,`pk_attacked`) VALUES (?,?,0,?,"+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")+",?,0,0,0)").WithArgs(int64(1000), int64(7), int64(3), int64(90)).WillReturnResult(sqlmock.NewResult(12, 1))
	m.ExpectQuery("SELECT "+nativeClanProjection(nativeClanMemberColumns[:11])+" FROM `wap_clan_user` WHERE `id`=? LIMIT ? OFFSET ?").WithArgs(int64(12), int64(1), int64(0)).WillReturnRows(sqlmock.NewRows(nativeClanMemberColumns[:11]).AddRow("12", "1000", "7", "0", "3", "2026-11-20 04:00:00.123", "90", "0", "0", "0", nil))
	receipt, err := l.AddApprovedMember(1000, 7, 3, 90)
	if err != nil || !receipt.ReadBackVerified || receipt.InsertID != 12 {
		t.Fatal(receipt, err)
	}
}

func TestNativeClanReviewRejectDoesNotReadSettingAndMessageFailureKeepsDelete(t *testing.T) {
	l, m := clanReviewTestLease(t)
	clanReviewExpectRequest(m, true)
	clanReviewExpectDelete(m)
	clanReviewExpectCommandGuard(m, "wap_message")
	m.ExpectQuery("SHOW CREATE TABLE `wap_message`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_message", nativeMessageCapturedMappedDDL))
	failed := errors.New("message insert fixture failure")
	m.ExpectExec("INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`tonickname`,`isnew`,`issystem`,`addtime`) VALUES (?,?,?,?,?,?,'',1,?,"+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")+")").WithArgs(int64(1000), int64(1000), "reviewer", "\u62b1\u6b49\u60a8\u6ca1\u6709\u901a\u8fc7\u5bb6\u65cf\u5ba1\u6838\u5e76\u5df2\u9000\u5e01", "\u5bb6\u65cf\uff1afamily[br]\u5ba1\u6838\u4eba:reviewer(ID:1000)", int64(7), int64(0)).WillReturnError(failed)
	out, err := l.ReviewJoinRequest(&NativeClan{SiteID: 1000, ID: 3, Name: "family"}, 7, "7", 1000, "reviewer", "fixture-ip", false)
	if !errors.Is(err, failed) || len(out.Receipts) != 2 || !out.Receipts[0].ReadBackVerified || !out.Receipts[1].Attempted || out.Receipts[1].Committed || NativeClanReceiptsVerified(out.Receipts) {
		t.Fatal(out, err)
	}
}
