package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeLatestUserInfoCells() [48]sql.NullString {
	var cells [48]sql.NullString
	for i := range cells {
		cells[i] = sql.NullString{String: "0", Valid: true}
	}
	for _, i := range []int{21, 23, 32, 35, 45} {
		cells[i] = sql.NullString{}
	}
	cells[4].String = "[nick]'<>"
	cells[27].String = "[remark]"
	return cells
}

func nativeLatestUserInfoRows(cells [48]sql.NullString) *sqlmock.Rows {
	columns := make([]string, len(cells))
	values := make([]driver.Value, len(cells))
	for i, cell := range cells {
		columns[i] = fmt.Sprintf("cell%d", i)
		if cell.Valid {
			values[i] = cell.String
		}
	}
	return sqlmock.NewRows(columns).AddRow(values...)
}

func TestNativeLatestUserInfoSameJoinedRead(t *testing.T) {
	cells := nativeLatestUserInfoCells()
	cells[43].String, cells[44].String, cells[47].String = "11", "12", "13"
	cells[45] = sql.NullString{String: "2026-11-18 10:20:30.123456", Valid: true}
	cells[46].String = "raw.001.2.3"
	repo, mock := testRepo(t)
	at := time.Date(2026, 11, 18, 10, 20, 30, 0, legacy.Shanghai())
	mock.ExpectQuery(nativeLatestUserInfoByID).WithArgs("2026-11-18", int64(1000), int64(1001)).WillReturnRows(nativeLatestUserInfoRows(cells))
	user, err := repo.GetUserInfo(context.Background(), 1001, 1000, at)
	if err != nil || user == nil || !user.LatestProfileFieldsRead {
		t.Fatalf("latest read failed: %v", err)
	}
	if user.UserID != 1001 || user.SiteID != 1000 || user.BBSCount != 11 || user.BBSReCount != 12 || user.TJCount != 13 || user.ActionState != "raw.001.2.3" || user.ActionTime.Nanosecond() != 0 {
		t.Fatal("latest same-row/DataRow date mapping differs")
	}
	if user.Nickname != "\uff3bnick\uff3d\u2019\u300a\u300b" || user.Remark != "\uff3bremark\uff3d" {
		t.Fatalf("latest nickname/remark conversion differs: nickname=%q remark=%q", user.Nickname, user.Remark)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToUpper(nativeLatestUserInfoByID), "ORDER BY") || !strings.Contains(nativeLatestUserInfoByID, "ON u.userid=f.userid") || strings.Contains(nativeLatestUserInfoByID, "f.siteid") {
		t.Fatal("original first-row/join changed")
	}
}

func TestNativeLatestUserInfoNullAndEmptyLatestDefaults(t *testing.T) {
	for _, valid := range []bool{false, true} {
		cells := nativeLatestUserInfoCells()
		for _, i := range []int{43, 44, 45, 46, 47} {
			cells[i] = sql.NullString{Valid: valid}
		}
		user, err := decodeNativeLatestUserInfo(cells, 1001, 1000)
		if err != nil || user == nil || !user.LatestProfileFieldsRead || user.ActionTime.Year() != 1 || user.ActionState != "0" || user.BBSCount != 0 || user.BBSReCount != 0 || user.TJCount != 0 {
			t.Fatalf("null/empty defaults differ: %v", err)
		}
	}
}

func TestNativeLatestUserInfoActualConversionOrder(t *testing.T) {
	for _, tc := range []struct {
		indices []int
		column  string
	}{
		{[]int{18, 32, 43}, "money"},
		{[]int{32, 43}, "endTime"},
		{[]int{43, 44, 45, 47}, "bbsCount"},
		{[]int{44, 45, 47}, "bbsReCount"},
		{[]int{45, 47}, "actionTime"},
		{[]int{47}, "TJCount"},
	} {
		cells := nativeLatestUserInfoCells()
		for _, i := range tc.indices {
			cells[i] = sql.NullString{String: "invalid", Valid: true}
		}
		user, err := decodeNativeLatestUserInfo(cells, 1001, 1000)
		var column *UserInfoColumnError
		if user != nil || !errors.As(err, &column) || column.Column != tc.column {
			t.Fatalf("want first failure %s: %v", tc.column, err)
		}
	}
}

func TestNativeLatestUserInfoDateSharedCatchAndPrecision(t *testing.T) {
	cells := nativeLatestUserInfoCells()
	cells[21] = sql.NullString{String: "invalid", Valid: true}
	cells[23] = sql.NullString{String: "2026-11-18 10:20:30.654321", Valid: true}
	user, err := decodeNativeLatestUserInfo(cells, 1001, 1000)
	if err != nil || user == nil || user.RegTime.Year() != 1 || user.LastLoginTime.Year() != 1 {
		t.Fatalf("bad RegTime must skip LastLoginTime: %v", err)
	}
	cells[21] = sql.NullString{String: "2026-11-18 10:20:30.123456", Valid: true}
	cells[23] = sql.NullString{String: "invalid", Valid: true}
	cells[32] = sql.NullString{String: "2026-11-19 10:20:30.333333", Valid: true}
	user, err = decodeNativeLatestUserInfo(cells, 1001, 1000)
	if err != nil || user == nil || user.RegTime.Nanosecond() != 0 || user.LastLoginTime.Year() != 1 || user.EndTime.Nanosecond() != 0 {
		t.Fatalf("shared catch/DataRow general-format precision differs: %v", err)
	}
}

func TestNativeLatestUserInfoNoRowsAndNoOld43Fallback(t *testing.T) {
	repo, mock := testRepo(t)
	at := time.Date(2026, 11, 18, 0, 0, 0, 0, legacy.Shanghai())
	latestColumns := make([]string, 48)
	for i := range latestColumns {
		latestColumns[i] = fmt.Sprintf("cell%d", i)
	}
	mock.ExpectQuery(nativeLatestUserInfoByID).WithArgs("2026-11-18", int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows(latestColumns))
	user, err := repo.GetUserInfo(context.Background(), 1001, 1000, at)
	if err != nil || user != nil {
		t.Fatalf("missing row is not a constructed guest: %v", err)
	}
	columns := make([]string, 43)
	values := make([]driver.Value, 43)
	for i := range columns {
		columns[i], values[i] = fmt.Sprintf("old%d", i), "0"
	}
	mock.ExpectQuery(nativeLatestUserInfoByID).WithArgs("2026-11-18", int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows(columns).AddRow(values...))
	user, err = repo.GetUserInfo(context.Background(), 1001, 1000, at)
	if err == nil || user != nil {
		t.Fatal("old43 row silently admitted as native48")
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeLatestUserInfoNicknameGetterPrecedesDALReplacements(t *testing.T) {
	cells := nativeLatestUserInfoCells()
	cells[4].String = "&/[nick]\u3000'<>"
	user, err := decodeNativeLatestUserInfo(cells, 1001, 1000)
	if err != nil || user == nil {
		t.Fatalf("latest profile mapping: %v", err)
	}
	// The latest Model getter changes ASCII brackets before DAL removes them.
	if want := "\uff06\uff5c\uff3bnick\uff3d\u7a7a\u683c\u2019\u300a\u300b"; user.Nickname != want {
		t.Fatalf("getter/DAL ordering: got=%q want=%q", user.Nickname, want)
	}
}
