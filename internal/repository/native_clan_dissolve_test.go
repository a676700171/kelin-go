package repository

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func clanDissolveExpectZeroNotice(mock sqlmock.Sqlmock) {
	clanReviewExpectCommandGuardTables(mock, []string{"wap_message", "wap_clan_user"}, 2)
	mock.ExpectQuery("SHOW CREATE TABLE `wap_message`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_message", nativeMessageCapturedMappedDDL))
	mock.ExpectQuery("SELECT CAST(`userid` AS BINARY) AS `userid` FROM `wap_clan_user` WHERE `siteid`=? AND `id`=? LIMIT ? OFFSET ?").WithArgs(int64(1000), int64(3), int64(1), int64(0)).WillReturnRows(sqlmock.NewRows([]string{"userid"}))
	mock.ExpectExec("INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`) SELECT ?,?,'\u7cfb\u7edf',?,?,`userid`,1 FROM `wap_clan_user` WHERE `siteid`=? AND `id`=?").WithArgs(int64(1000), int64(1000), "title", "content", int64(1000), int64(3)).WillReturnResult(sqlmock.NewResult(0, 0))
}

func TestNativeClanDissolveNoticeZeroMembershipIDIsStillARealCommittedCommand(t *testing.T) {
	l, m := clanReviewTestLease(t)
	clanDissolveExpectZeroNotice(m)
	receipt, err := l.DissolveNotice(1000, 3, "title", "content")
	if err != nil || !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified || receipt.Affected != 0 || receipt.InsertID != 0 {
		t.Fatal(receipt, err)
	}
}

func TestNativeClanDissolveSecondCommandFailureDoesNotRollbackNotice(t *testing.T) {
	l, m := clanReviewTestLease(t)
	clanDissolveExpectZeroNotice(m)
	clanReviewExpectCommandGuard(m, "wap_clan_user")
	failed := errors.New("delete-members fixture failure")
	m.ExpectExec("DELETE FROM `wap_clan_user` WHERE `clan_id`=? AND `siteid`=?").WithArgs(int64(3), int64(1000)).WillReturnError(failed)
	receipts, err := l.DissolveClan(1000, 3, "title", "content")
	if !errors.Is(err, failed) || len(receipts) != 2 || !receipts[0].ReadBackVerified || !receipts[1].Attempted || receipts[1].Committed {
		t.Fatal(receipts, err)
	}
}

func TestNativeClanDissolveNoticeOmittedFieldsRemainNullAndUsesDifferentMembership(t *testing.T) {
	l, m := clanReviewTestLease(t)
	clanReviewExpectCommandGuardTables(m, []string{"wap_message", "wap_clan_user"}, 2)
	m.ExpectQuery("SHOW CREATE TABLE `wap_message`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_message", nativeMessageCapturedMappedDDL))
	m.ExpectQuery("SELECT CAST(`userid` AS BINARY) AS `userid` FROM `wap_clan_user` WHERE `siteid`=? AND `id`=? LIMIT ? OFFSET ?").WithArgs(int64(1000), int64(3), int64(1), int64(0)).WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow("99"))
	m.ExpectExec("INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`) SELECT ?,?,'\u7cfb\u7edf',?,?,`userid`,1 FROM `wap_clan_user` WHERE `siteid`=? AND `id`=?").WithArgs(int64(1000), int64(1000), "title", "content", int64(1000), int64(3)).WillReturnResult(sqlmock.NewResult(17, 1))
	columns := []string{"id", "siteid", "userid", "nickname", "title", "content", "touserid", "tonickname", "isnew", "issystem", "addtime", "HangBiaoShi"}
	m.ExpectQuery("SELECT "+nativeClanProjection(columns)+" FROM `wap_message` WHERE `id`=? LIMIT ? OFFSET ?").WithArgs(int64(17), int64(1), int64(0)).WillReturnRows(sqlmock.NewRows(columns).AddRow("17", "1000", "1000", "\u7cfb\u7edf", "title", "content", "99", nil, "1", "1", nil, nil))
	receipt, err := l.DissolveNotice(1000, 3, "title", "content")
	if err != nil || !receipt.ReadBackVerified {
		t.Fatal(receipt, err)
	}
}
