package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func clanReadTestLease(t *testing.T) (*NativeClanLease, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
		mock.ExpectClose()
		if err := db.Close(); err != nil {
			t.Error(err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return &NativeClanLease{conn: conn, ctx: context.Background()}, mock
}

func clanTestPageSQL(table string, columns []string, where, order string, descending bool) string {
	forward, reverse := "`"+order+"` ASC", "`"+order+"` DESC"
	if descending {
		forward, reverse = reverse, forward
	}
	parts := make([]string, len(columns))
	projection := make([]string, len(columns))
	for i, name := range columns {
		parts[i] = "`" + name + "`"
		projection[i] = "CAST(`" + name + "` AS BINARY) AS `" + name + "`"
	}
	return "SELECT " + strings.Join(projection, ",") + " FROM (SELECT * FROM (SELECT " + strings.Join(parts, ",") + " FROM `" + table + "` WHERE " + where + " ORDER BY " + forward + " LIMIT ?) AS `_clan_first` ORDER BY " + reverse + " LIMIT ?) AS `_clan_last` ORDER BY `_clan_last`." + forward
}

func TestNativeClanMembersNestedTOPKeepsNumericOrderAndCallerTotal(t *testing.T) {
	lease, mock := clanReadTestLease(t)
	query := clanTestPageSQL("wap_clan_user_view", nativeClanMemberColumns, "`siteid`=? AND `clan_id`=?", "mark", true)
	mock.ExpectQuery(query).WithArgs(int64(1000), int64(7), int32(30), int32(5)).WillReturnRows(sqlmock.NewRows(nativeClanMemberColumns).AddRow("10", "1000", "1001", "false", "7", "2026-11-20 12:00:00", "100", "10", "1", "2", "0", "family", "4", "50", "nickname", "badge"))
	rows, err := lease.Members(1000, 7, 3, 10, 25, true)
	if err != nil || len(rows) != 1 || rows[0].Mark != 10 || rows[0].ID != 10 {
		t.Fatal(rows, err)
	}
}

func TestNativeClanRequestPagedAscendingButApproveAllUnordered(t *testing.T) {
	lease, mock := clanReadTestLease(t)
	mock.ExpectQuery(clanTestPageSQL("wap_clan_request_view", nativeClanRequestColumns, "`siteid`=? AND `clan_id`=?", "id", false)).WithArgs(int64(1000), int64(7), int32(10), int32(2)).WillReturnRows(sqlmock.NewRows(nativeClanRequestColumns))
	rows, err := lease.Requests(1000, 7, 2, 5, 7)
	if err != nil || rows != nil {
		t.Fatal(rows, err)
	}
	query := "SELECT " + nativeClanProjection(nativeClanRequestColumns) + " FROM `wap_clan_request_view` WHERE `siteid`=? AND `clan_id`=?"
	mock.ExpectQuery(query).WithArgs(int64(1000), int64(7)).WillReturnRows(sqlmock.NewRows(nativeClanRequestColumns))
	rows, err = lease.AllRequests(1000, 7)
	if err != nil || rows != nil {
		t.Fatal(rows, err)
	}
}

func TestNativeClanPageZeroRetainsOriginalTOPZero(t *testing.T) {
	lease, mock := clanReadTestLease(t)
	mock.ExpectQuery(clanTestPageSQL("wap_clan_list", nativeClanColumns, "`siteid`=?", "clan_memberCount", true)).WithArgs(int64(1000), int32(0), int32(5)).WillReturnRows(sqlmock.NewRows(nativeClanColumns))
	rows, err := lease.Clans(1000, 0, 5, 100, "clan_memberCount")
	if err != nil || rows != nil {
		t.Fatal(rows, err)
	}
}

func TestNativeClanOrderNameCannotBecomeSQLInput(t *testing.T) {
	lease, _ := clanReadTestLease(t)
	if _, err := lease.Clans(1000, 1, 5, 100, "id DESC;DELETE"); err == nil {
		t.Fatal("unregistered order admitted")
	}
}
