package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeUAModelRow() referenceUserInfoRow {
	row := referenceUserInfoRow{}
	for _, name := range []string{"id", "widthpx", "heightpx", "ischeck", "userid", "siteid", "rand", "showindex"} {
		row[name] = sql.NullString{String: "0", Valid: true}
	}
	for _, name := range []string{"namecn", "nameen", "mode", "series", "osystem", "version", "ismodify", "remark"} {
		row[name] = sql.NullString{String: name, Valid: true}
	}
	row["addtime"] = sql.NullString{String: "2026-11-18 10:00:00.123", Valid: true}
	return row
}
func TestNativeMemberUAModelDetailAndListOptionalSetters(t *testing.T) {
	row := nativeUAModelRow()
	row["version"], row["ismodify"] = sql.NullString{}, sql.NullString{}
	detail, err := nativeMemberUAModel(row, true)
	if err != nil || detail.Version != nil || detail.IsModify != nil || detail.AddTime.Nanosecond() != 0 {
		t.Fatal("GetModel defaults/DataRow general date format differ", detail, err)
	}
	list, err := nativeMemberUAModel(row, false)
	if err != nil || list.Version == nil || list.IsModify == nil {
		t.Fatal("list did not execute its unconditional text setters", list, err)
	}
	row["widthpx"] = sql.NullString{}
	if _, err := nativeMemberUAModel(row, true); err != nil {
		t.Fatal("optional GetModel integer rejected", err)
	}
	if _, err := nativeMemberUAModel(row, false); err == nil {
		t.Fatal("required list integer skipped")
	}
}
func TestNativeMemberUAFilterKeepsRawKeyAndRepeatedScreenPredicate(t *testing.T) {
	ttext := legacy.TextFromString
	filter := NativeMemberUAFilter{Key: ttext(" key "), NameCN: ttext(" CN "), NameEN: ttext("EN"), Width: ttext("+0240"), Height: ttext("320"), OSystem: ttext(" OS ")}
	where, args, err := nativeMemberUAWhere(filter)
	if err != nil || strings.Count(where, "`widthpx`=?") != 2 || len(args) != 8 || args[0] != "% key %" || args[1] != " CN " || args[7] != " OS " {
		t.Fatal(where, args, err)
	}
	query, paging, err := nativeMemberUAListSQL(where, 10, 2, 15, 0)
	if err != nil || len(paging) != 2 || paging[0] != int64(20) || paging[1] != int64(5) || !strings.HasSuffix(query, "ORDER BY `id` ASC,`hangbiaoshi` ASC") {
		t.Fatal(query, paging, err)
	}
}
func TestNativeMemberUACurrentUnselectedSkipsMissingPool(t *testing.T) {
	repo := NativeMemberUARepository{}
	for _, id := range []string{"0", "", "-1", "1e2"} {
		got, err := repo.CurrentText(context.Background(), legacy.TextFromString(id), legacy.TextFromString("2"), legacy.Text{})
		if err != nil || got.String() != "\u672a\u9009" {
			t.Fatal("unselected source reached pool", id, got, err)
		}
	}
}
func TestNativeMemberUACurrentActualReadBeforeLanguageFailure(t *testing.T) {
	base, mock := nativeUserInfoTestRepository(t)
	repo := NativeMemberUARepository{Store: base}
	expectNativeUserInfoReadGuard(t, mock, "wap2_mobile_ua")
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `nameCN`,`nameEN`,`Mode`,`Remark` FROM `wap2_mobile_ua` WHERE `id`=?")).WithArgs(int64(217)).WillReturnRows(sqlmock.NewRows([]string{"nameCN", "nameEN", "Mode", "Remark"}).AddRow("CN", "EN", "model", "[sid]"))
	got, err := repo.CurrentText(context.Background(), legacy.TextFromString("217"), legacy.TextFromString("invalid"), legacy.TextFromString("admitted"))
	if !errors.Is(err, legacy.ErrCLRFormat) || got != nil {
		t.Fatal("invalid language fabricated current selection", got, err)
	}
}
func TestNativeMemberUAFourOptionsActualSourceOrder(t *testing.T) {
	base, mock := nativeUserInfoTestRepository(t)
	repo := NativeMemberUARepository{Store: base}
	expectNativeUserInfoReadGuard(t, mock, "sys_wap_all_type")
	for _, kind := range []string{"mobileBand", "mobilePlatForm", "mobileScreen", "mobileSerial"} {
		mock.ExpectQuery(regexp.QuoteMeta("SELECT * FROM `sys_wap_all_type` WHERE `systype`=? ORDER BY `rank` ASC")).WithArgs(kind).WillReturnRows(sqlmock.NewRows([]string{"typeid", "typename", "addtime", "creater", "rank", "systype", "HangBiaoShi"}).AddRow("1", kind, nil, nil, "1", kind, nil))
	}
	got, err := repo.Options(context.Background())
	if err != nil || len(got.Brand) != 1 || len(got.Platform) != 1 || len(got.Screen) != 1 || len(got.Series) != 1 || got.Brand[0].String() != "mobileBand" || got.Series[0].String() != "mobileSerial" {
		t.Fatal(got, err)
	}
}
func TestNativeMemberUAMutationNeverQualifiesReadFixture(t *testing.T) {
	base, _ := nativeUserInfoTestRepository(t)
	repo := NativeMemberUARepository{Store: base}
	receipt, err := repo.Select(context.Background(), 1000, 1001, 0)
	if err == nil || receipt.Attempted || receipt.Committed || receipt.ReadBackVerified {
		t.Fatal("unqualified fixture invented unset receipt", receipt, err)
	}
	if _, _, err := nativeMemberUAListSQL("1=1", 10, 1, 1, 2); err == nil {
		t.Fatal("unknown order admitted")
	}
}
func TestNativeMemberUAZeroTotalPageZeroStillBuildsRealSourceQuery(t *testing.T) {
	query, paging, err := nativeMemberUAListSQL("`ischeck`=0", 10, 0, 0, 0)
	if err != nil || len(paging) != 2 || paging[0] != int64(0) || paging[1] != int64(10) || !strings.Contains(query, "FROM `wap2_mobile_ua`") || !strings.HasSuffix(query, "ORDER BY `id` ASC,`hangbiaoshi` ASC") {
		t.Fatal("source total0/page0 was prematurely rejected or return window guessed", query, paging, err)
	}
	query, paging, err = nativeMemberUAListSQL("`ShowIndex`=1", 100, 1, 100, 1)
	if err != nil || paging[0] != int64(100) || paging[1] != int64(100) || !strings.HasSuffix(query, "ORDER BY `id` DESC,`hangbiaoshi` ASC") || !strings.Contains(query, "ORDER BY `id` ASC,`hangbiaoshi` DESC") {
		t.Fatal("fast direction incorrectly reversed HangBiaoShi", query, paging, err)
	}
}
