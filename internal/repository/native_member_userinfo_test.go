package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeUserInfoTestRepository(t *testing.T) (NativeMemberUserInfoRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	repo, err := NewNativeMemberUserInfoRepository(NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()})
	if err != nil {
		t.Fatal(err)
	}
	return repo, mock
}
func expectNativeUserInfoReadGuard(t *testing.T, mock sqlmock.Sqlmock, tables ...string) {
	t.Helper()
	expectNativeAdminDirectBinding(mock)
	for _, table := range tables {
		witness, err := nativeUserInfoSchema(table)
		if err != nil {
			t.Fatal(err)
		}
		if witness.Type == "BASE TABLE" {
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(table, witness.DDL))
			continue
		}
		mock.ExpectQuery(regexp.QuoteMeta("SELECT TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?")).WithArgs(table).WillReturnRows(sqlmock.NewRows([]string{"TABLE_TYPE"}).AddRow("VIEW"))
		rows := sqlmock.NewRows(witness.Columns)
		for _, source := range witness.Rows {
			values := make([]driver.Value, len(source))
			for i, cell := range source {
				if cell.Valid {
					values[i] = cell.Text
				}
			}
			rows.AddRow(values...)
		}
		mock.ExpectQuery(regexp.QuoteMeta("SELECT ORDINAL_POSITION,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_SET_NAME,COLLATION_NAME,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION")).WithArgs(table).WillReturnRows(rows)
	}
}

func TestNativeMemberUserInfoFullSchemaWitnessAndAllocatorOnly(t *testing.T) {
	names := []string{"user", "user_info", "wap2_mobile_ua", "sys_wap_all_type", "wap2_visitzone", "fcount", "wap_action", "wap_banklog", "wap_log", "wap_rizhi", "wap_rizhi_view", "wap_album", "wap_album_view", "wap2_userguessbook", "class", "wap_friends", "wap_clan_list", "wap_clan_user", "user_lock", "wap_message"}
	for _, name := range names {
		w, err := nativeUserInfoSchema(name)
		if err != nil {
			t.Fatal(name, err)
		}
		if w.Type == "VIEW" {
			if len(w.Columns) != 9 || len(w.Rows) == 0 || w.DDL != "" {
				t.Fatal("view metadata became invented definition", name)
			}
			continue
		}
		if !strings.Contains(w.DDL, "ROW_FORMAT=DYNAMIC") || !strings.Contains(w.DDL, "utf8mb4_bin") {
			t.Fatal("incomplete full DDL", name)
		}
		if nativeMemberCapturedTableDDLMatches(name, strings.Replace(w.DDL, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1)) {
			t.Fatal("row format drift admitted", name)
		}
	}
	w, _ := nativeUserInfoSchema("wap2_mobile_ua")
	if !nativeMemberCapturedTableDDLMatches("wap2_mobile_ua", strings.Replace(w.DDL, "AUTO_INCREMENT=2168", "AUTO_INCREMENT=9999", 1)) {
		t.Fatal("allocator-only drift rejected")
	}
	if _, err := nativeUserInfoSchema("arbitrary_table"); err == nil {
		t.Fatal("uncaptured table admitted")
	}
}

func TestNativeMemberUserInfoVisitReadsKeepUnscopedPredicates(t *testing.T) {
	repo, mock := nativeUserInfoTestRepository(t)
	expectNativeUserInfoReadGuard(t, mock, "wap2_visitzone")
	mock.ExpectQuery(regexp.QuoteMeta(nativeUserInfoVisitCountSQL)).WithArgs(int64(1001), int64(1002)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	count, err := repo.VisitZoneCount(context.Background(), 1001, 1002)
	if err != nil || count != 2 {
		t.Fatal(count, err)
	}
	expectNativeUserInfoReadGuard(t, mock, "wap2_visitzone")
	mock.ExpectQuery(regexp.QuoteMeta(nativeUserInfoTodayCountSQL)).WithArgs(int64(1002)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))
	count, err = repo.TodayZoneCount(context.Background(), 1002)
	if err != nil || count != 4 {
		t.Fatal(count, err)
	}
	for _, query := range []string{nativeUserInfoVisitCountSQL, nativeUserInfoVisitUpdateSQL, nativeUserInfoTodayCountSQL, nativeUserInfoZoneUpdateSQL} {
		if strings.Contains(strings.ToLower(query), "siteid") {
			t.Fatal("source-unscoped predicate was narrowed")
		}
	}
	if !strings.Contains(nativeUserInfoTodayCountSQL, "<1") {
		t.Fatal("future-date visits were excluded")
	}
}

func TestNativeMemberUserInfoFlagAndClanReadOrder(t *testing.T) {
	repo, mock := nativeUserInfoTestRepository(t)
	expectNativeUserInfoReadGuard(t, mock, "fcount")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `SubMoneyFlag` FROM `fcount` WHERE `fip`=? AND `fuserid`=? AND `userid`=? ORDER BY `fid` DESC LIMIT 1")).WithArgs("ip", int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows([]string{"SubMoneyFlag"}).AddRow("ZONE1002,"))
	flag, err := repo.ReadZoneFlag(context.Background(), 1000, 1001, legacy.TextFromString("ip"))
	if err != nil || flag.String() != "ZONE1002," {
		t.Fatal(flag, err)
	}
	expectNativeUserInfoReadGuard(t, mock, "wap_clan_list", "wap_clan_user")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT a.`id`,a.`clan_name` FROM `wap_clan_list` a,`wap_clan_user` b WHERE a.`id`=b.`clan_id` AND b.`userid`=?")).WithArgs(int64(1002)).WillReturnRows(sqlmock.NewRows([]string{"id", "clan_name"}).AddRow("21", "Clan"))
	clans, err := repo.ReadClan(context.Background(), 1002)
	if err != nil || len(clans) != 1 || clans[0][0].String() != "21" || clans[0][1].String() != "Clan" {
		t.Fatal(clans, err)
	}
}

func TestNativeMemberUserInfoNoQualifiedCommandNoSyntheticReceipt(t *testing.T) {
	repo, _ := nativeUserInfoTestRepository(t)
	receipt, err := repo.IncrementZone(context.Background(), 1000, 1002)
	if err == nil || receipt.Attempted || receipt.Committed || receipt.ReadBackVerified {
		t.Fatal("read-admitted pool invented a command receipt", receipt, err)
	}
	if _, err := NewNativeMemberUserInfoRepository(NativeAdminDirectPool{}); err == nil {
		t.Fatal("missing actual binding admitted")
	}
}

func TestNativeMemberUserInfoReceiptKeepsAttemptAndCommitBoundary(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	private := errors.New("private write failure")
	mock.ExpectExec("UPDATE fixture").WillReturnError(private)
	receipt := NativeMemberUserInfoReceipt{Stage: "effect"}
	err = nativeUserInfoExec(context.Background(), conn, &receipt, "UPDATE fixture")
	if !errors.Is(err, private) || !receipt.Attempted || receipt.Committed || receipt.ReadBackVerified {
		t.Fatal("failed attempt was confirmed", receipt, err)
	}
	mock.ExpectExec("INSERT fixture").WillReturnResult(sqlmock.NewResult(44, 1))
	receipt = NativeMemberUserInfoReceipt{Stage: "effect"}
	if err = nativeUserInfoExec(context.Background(), conn, &receipt, "INSERT fixture"); err != nil || !receipt.Attempted || !receipt.Committed || receipt.ReadBackVerified || receipt.InsertID != 44 || receipt.Affected != 1 {
		t.Fatal("autocommit was equated with readback", receipt, err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeMemberUserInfoAffectedRowIntegerAndFullReadbackRules(t *testing.T) {
	row := referenceUserInfoRow{"money": {String: "10", Valid: true}, "private": {String: "untouched", Valid: true}}
	want := referenceUserInfoRow{"money": {String: "12", Valid: true}, "private": {String: "untouched", Valid: true}}
	if err := nativeUserInfoReplaceInteger(row, "money", 2); err != nil || !nativeUserInfoRowsEqual([]referenceUserInfoRow{row}, []referenceUserInfoRow{want}) {
		t.Fatal("expected full row differs", err)
	}
	changed := referenceUserInfoRow{"money": {String: "12", Valid: true}, "private": {String: "changed", Valid: true}}
	if nativeUserInfoRowsEqual([]referenceUserInfoRow{row}, []referenceUserInfoRow{changed}) {
		t.Fatal("unrelated column mutation ignored")
	}
	nullable := referenceUserInfoRow{"money": sql.NullString{}}
	if err := nativeUserInfoReplaceInteger(nullable, "money", 2); err != nil || nullable["money"].Valid {
		t.Fatal("SQL NULL arithmetic was replaced by zero", err)
	}
	if _, err := nativeUserInfoAdd(math.MaxInt64, 1); !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal("overflow admitted")
	}
	if !strings.Contains(referenceUserInfoActionSQL, "SET `state`=") || strings.Index(referenceUserInfoActionSQL, "`state`=") > strings.Index(referenceUserInfoActionSQL, "`numFinish`=`numFinish`+1") {
		t.Fatal("state must evaluate OLD numFinish before MySQL increment")
	}
}
