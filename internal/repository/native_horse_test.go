package repository

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

func nativeHorseReadFixture(t *testing.T) (NativeHorseRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return NativeHorseRepository{Pool: NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second, Binding: NativeMemberCommonEffectsBinding{ServerUUID: "horse-test", Schema: "kelin", Actor: "fixture@localhost"}}}, mock
}
func nativeHorseExpectReadBinding(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow("horse-test", "kelin", "fixture@localhost", 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
}
func TestNativeHorseConfigReadUsesActualHorseScope(t *testing.T) {
	repo, mock := nativeHorseReadFixture(t)
	nativeHorseExpectReadBinding(mock)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT " + nativeWaBaoConfigColumns + " FROM `wap2_games_config` WHERE gameen='horse' AND siteid=? LIMIT 1")).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(strings.Split(nativeWaBaoConfigColumns, ",")).AddRow("9", "1000", "horse", auth.NativeHorseGameName, auth.NativeHorseDefaultConfig, "3", "100", "2026-11-19 12:00:00", "2026-11-19 12:00:00", "0"))
	got, err := repo.HorseConfig(context.Background(), 1000)
	if err != nil || got == nil || got.Config != auth.NativeHorseDefaultConfig || got.GameEN != "horse" {
		t.Fatalf("scope/mapper %+v %v", got, err)
	}
}
func TestNativeHorseRoundMissingIsRealNil(t *testing.T) {
	repo, mock := nativeHorseReadFixture(t)
	nativeHorseExpectReadBinding(mock)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT " + nativeHorseRoundColumns + " FROM `wap2_games_horse` WHERE siteid=? ORDER BY id DESC LIMIT 1")).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows(strings.Split(nativeHorseRoundColumns, ",")))
	got, err := repo.HorseRound(context.Background(), 1000, nil, false)
	if err != nil || got != nil {
		t.Fatalf("missing model replaced %+v %v", got, err)
	}
}
func TestNativeHorseNullSumIsOriginalZero(t *testing.T) {
	repo, mock := nativeHorseReadFixture(t)
	nativeHorseExpectReadBinding(mock)
	period, user := int64(1001), int64(1000)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT SUM(myMoney) FROM `wap2_games_horseuser` WHERE siteid=? AND userid=? AND periodID=?")).WithArgs(int64(1000), user, period).WillReturnRows(sqlmock.NewRows([]string{"sum"}).AddRow(nil))
	got, err := repo.TotalHorseBets(context.Background(), auth.NativeHorseFilter{SiteID: 1000, UserID: &user, PeriodID: &period})
	if err != nil || got != 0 {
		t.Fatal(got, err)
	}
}
func TestNativeHorseSourceWindowDirectionsAndZeroPage(t *testing.T) {
	for _, descending := range []bool{false, true} {
		query, args, err := nativeHorseWindow(nativeHorseBetColumns, "wap2_games_horseuser", "siteid=?", auth.NativeWaBaoListWindow{Size: 10, Page: 2, Total: 13}, descending)
		if err != nil || !reflect.DeepEqual(args, []any{int32(20), int32(3)}) {
			t.Fatal(query, args, err)
		}
		first := "id ASC,HangBiaoShi ASC"
		if descending {
			first = "id DESC,HangBiaoShi ASC"
		}
		if !strings.Contains(query, "ORDER BY "+first+" LIMIT ?") {
			t.Fatal(query)
		}
	}
	_, args, err := nativeHorseWindow(nativeHorseBetColumns, "wap2_games_horseuser", "siteid=?", auth.NativeWaBaoListWindow{Size: 10, Page: 0, Total: 0}, true)
	if err != nil || !reflect.DeepEqual(args, []any{int32(0), int32(10)}) {
		t.Fatal(args, err)
	}
}
func TestNativeHorseOriginalBetHasNoInventedDateOrState(t *testing.T) {
	args, err := nativeHorseBetArgs(auth.NativeHorseBet{SiteID: 1000, UserID: 1000, Nickname: "n", PeriodID: 1001, Type: 2, TypesName: "2\u53f7\u9a6c", Money: 100})
	if err != nil || len(args) != 10 || args[8] != int64(0) || args[9] != int64(0) || strings.Contains(nativeHorseBetColumns, "time") {
		t.Fatal(args, err)
	}
}
func TestNativeHorseUnqualifiedCommandPoolCannotExecuteDeletion(t *testing.T) {
	repo, _ := nativeHorseReadFixture(t)
	err := repo.PruneHorseHistory(context.Background(), 1000)
	if !errors.Is(err, ErrNativeAdminDirectPool) {
		t.Fatalf("nonqualified command pool reached original delete: %v", err)
	}
}
