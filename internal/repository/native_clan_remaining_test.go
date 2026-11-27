package repository

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

func clanRemainingObjectFixture(l *NativeClanLease, m sqlmock.Sqlmock, name string) {
	ddl := "unit-fixture-extra:" + name
	l.repository.Schema.Objects[name] = NativeClanSchemaDigest(ddl)
	m.ExpectQuery("SHOW CREATE TABLE `" + name + "`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(name, ddl))
}

func TestNativeClanRemainingAnyMemberReadsUnorderedBaseTOP1WithoutClan(t *testing.T) {
	l, m := clanReviewTestLease(t)
	m.ExpectQuery("SELECT "+nativeClanProjection(nativeClanMemberColumns[:11])+" FROM `wap_clan_user` WHERE `siteid`=? AND `userid`=? LIMIT ? OFFSET ?").WithArgs(int64(1000), int64(7), int64(1), int64(0)).WillReturnRows(sqlmock.NewRows(nativeClanMemberColumns[:11]).AddRow("1", "1000", "7", "0", "3", "2026-11-20 00:00:00", "10", "20", "1", "2", nil))
	member, err := l.AnyBaseMember(1000, 7)
	if err != nil || member == nil || member.ClanID != 3 || member.Power != 10 {
		t.Fatal(member, err)
	}
	if err = m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeClanRemainingPurchasePowerUpdatesEveryMembershipAndPreservesNull(t *testing.T) {
	l, m := clanReviewTestLease(t)
	clanReviewExpectCommandGuard(m, "wap_clan_user")
	query := "SELECT " + nativeClanProjection([]string{"id", "power"}) + " FROM `wap_clan_user` WHERE `siteid`=? AND `userid`=?"
	m.ExpectQuery(query).WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id", "power"}).AddRow("1", "10").AddRow("2", nil).AddRow("3", "3"))
	m.ExpectExec("UPDATE `wap_clan_user` SET `power`=`power`+? WHERE `siteid`=? AND `userid`=?").WithArgs(int64(15), int64(1000), int64(7)).WillReturnResult(sqlmock.NewResult(0, 2))
	m.ExpectQuery(query).WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id", "power"}).AddRow("3", "18").AddRow("1", "25").AddRow("2", nil))
	receipt, err := l.AddPurchasePowerForUser(1000, 7, 15)
	if err != nil || !receipt.Committed || !receipt.ReadBackVerified || receipt.Affected != 2 {
		t.Fatal(receipt, err)
	}
	if err = m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeClanRemainingPKReadUsesActualViewColumnsNotGuessedJoin(t *testing.T) {
	l, m := clanReviewTestLease(t)
	clanRemainingObjectFixture(l, m, "wap_clan_pk_view")
	m.ExpectQuery("SELECT "+nativeClanProjection(nativeClanPKColumns)+" FROM `wap_clan_pk_view` WHERE `siteid`=? AND `userid`=? LIMIT ? OFFSET ?").WithArgs(int64(1000), int64(7), int64(1), int64(0)).WillReturnRows(sqlmock.NewRows(nativeClanPKColumns).AddRow("1", "1000", "7", "2026-11-20 00:00:00", "2026-11-20 00:00:00", "0", "8", "actor", "id-label"))
	pk, err := l.PK(1000, 7)
	if err != nil || pk == nil || pk.PassTime != 8 || pk.Nickname != "actor" {
		t.Fatal(pk, err)
	}
	if err = m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeClanRemainingAttackMessageDoesNotInventTimeClanOrHang(t *testing.T) {
	l, m := clanReviewTestLease(t)
	clanRemainingObjectFixture(l, m, "wap_clan_pk_message")
	clanReviewExpectCommandGuard(m, "wap_clan_pk_message")
	m.ExpectExec("INSERT INTO `wap_clan_pk_message` (`siteid`,`userid`,`nickname`,`douserid`,`donickname`,`type`,`message`) VALUES (?,?,?,?,?,?,?)").WithArgs(int64(1000), int64(7), "actor", int64(8), "victim", int64(2), "success").WillReturnResult(sqlmock.NewResult(9, 1))
	m.ExpectQuery("SELECT "+nativeClanProjection(nativeClanPKMessageColumns)+" FROM `wap_clan_pk_message` WHERE `id`=? LIMIT ? OFFSET ?").WithArgs(int64(9), int64(1), int64(0)).WillReturnRows(sqlmock.NewRows(nativeClanPKMessageColumns).AddRow("9", "1000", "7", "actor", "8", "victim", nil, "2", "success", nil))
	receipt, err := l.AddPKMessage(1000, 7, 8, 2, "actor", "victim", "success", nil, false)
	if err != nil || !receipt.ReadBackVerified {
		t.Fatal(receipt, err)
	}
	if err = m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeClanRemainingAttackTargetsAllOwnMembershipsInOriginalArithmetic(t *testing.T) {
	l, m := clanReviewTestLease(t)
	clanReviewExpectCommandGuard(m, "wap_clan_user")
	cols := []string{"id", "mark", "power", "pk_attack", "pk_attacked"}
	query := "SELECT " + nativeClanProjection(cols) + " FROM `wap_clan_user` WHERE `siteid`=? AND `userid`=?"
	m.ExpectQuery(query).WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows(cols).AddRow("1", "20", "100", "1", "2").AddRow("2", "30", "200", "5", "6"))
	m.ExpectExec("UPDATE `wap_clan_user` SET `mark`=`mark`+?,`power`=`power`-?,`pk_attack`=`pk_attack`+1 WHERE `siteid`=? AND `userid`=?").WithArgs(int64(11), int64(1), int64(1000), int64(7)).WillReturnResult(sqlmock.NewResult(0, 2))
	m.ExpectQuery(query).WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows(cols).AddRow("2", "41", "199", "6", "6").AddRow("1", "31", "99", "2", "2"))
	receipt, err := l.AttackMember(1000, 7, auth.NativeClanAttackDelta{OwnMark: 11, OwnPower: 1, VictimPower: 10}, false)
	if err != nil || !receipt.ReadBackVerified {
		t.Fatal(receipt, err)
	}
	if err = m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
