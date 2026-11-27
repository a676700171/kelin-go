package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// These fixtures exercise adapter wiring only, not native MySQL/provider proof.
func privateComposeModel() *auth.WAPMessageRecord {
	return &auth.WAPMessageRecord{SiteID: 1000, UserID: 1001, Nickname: legacy.TextFromString("sender"), Title: legacy.TextFromString("title"), Content: legacy.TextFromString("content"), ToUserID: 1002, ToNickname: nil, IsNew: 1, IsSystem: 0, AddTime: legacy.CLRDateTimeValue{Ticks: replyCivilTicks(2024, 3, 5) + 120000000}, HangBiaoShi: 7}
}
func privateComposeMock(t *testing.T) (*WAPBLLConnection, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}, mock
}
func privateComposeExpectSession(mock sqlmock.Sqlmock, mode, zone string, packet int64) {
	mock.ExpectQuery(bbsUpdateSessionSQL).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow(mode, zone, 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", packet))
}
func privateComposeExpectMetadata(mock sqlmock.Sqlmock, triggers int) {
	mock.ExpectQuery("SHOW CREATE TABLE `wap_message`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_message", wapBookReplyMessageMappedDDL))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grants"}).AddRow("GRANT INSERT, DELETE, TRIGGER ON `kelin`.`wap_message` TO `fixture`@`localhost`"))
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_message'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(triggers))
}
func privateComposeExpectGuard(mock sqlmock.Sqlmock, all bool) {
	privateComposeExpectSession(mock, "STRICT_TRANS_TABLES", "+08:00", 1<<24)
	if all {
		mock.ExpectQuery(userVisitWriteGuardSessionSQL).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "clock", "client", "connection", "results", "catalog", "roles"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "2026-11-02 12:34:56.123456", "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE"))
	}
	privateComposeExpectMetadata(mock, 0)
}
func privateComposeArgs(values []any) []driver.Value {
	result := make([]driver.Value, len(values))
	for i, value := range values {
		result[i] = value
	}
	return result
}

type privateComposeResult struct {
	rows                int64
	rowErr              error
	lastCalls, rowCalls int
}

func (r *privateComposeResult) LastInsertId() (int64, error) {
	r.lastCalls++
	return 98765, errors.New("identity must not replace the original null scalar")
}
func (r *privateComposeResult) RowsAffected() (int64, error) { r.rowCalls++; return r.rows, r.rowErr }

func TestWAPPrivateMessageComposeSnapshotTypedSlotsAndDefaults(t *testing.T) {
	m := privateComposeModel()
	values, err := snapshotPrivateMessageInsert(m, false)
	want := []any{int64(1000), int64(1001), m.Nickname, m.Title, m.Content, int64(1002), legacy.Text(nil), int64(1), int64(0), m.AddTime, int64(7)}
	if err != nil || !reflect.DeepEqual(values, want) {
		t.Fatal("Add eleven slots changed", values, err)
	}
	all, err := snapshotPrivateMessageInsert(m, true)
	if err != nil || !reflect.DeepEqual(all, []any{int64(1000), int64(1001), m.Nickname, m.Title, m.Content, int64(1000)}) {
		t.Fatal("AddALL six slots changed", all, err)
	}
	m.Nickname = legacy.TextFromString("replacement")
	m.SiteID = 999
	m.AddTime = legacy.CLRDateTimeValue{}
	if !reflect.DeepEqual(values, want) || all[0] != int64(1000) || all[5] != int64(1000) {
		t.Fatal("parameter fields were read after preparation")
	}
	empty, err := snapshotPrivateMessageInsert(auth.NewWAPMessageRecord(), false)
	if err != nil || len(empty) != 11 || empty[9] != (legacy.CLRDateTimeValue{}) {
		t.Fatal("default DateTime was replaced", empty, err)
	}
	for _, i := range []int{2, 3, 4, 6} {
		if value, ok := empty[i].(legacy.Text); !ok || value != nil {
			t.Fatal("null string was replaced", i, empty[i])
		}
	}
	for _, all := range []bool{false, true} {
		if _, err := snapshotPrivateMessageInsert(nil, all); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
}
func TestWAPPrivateMessageComposeTypedPlanDatesAndOmittedDefaults(t *testing.T) {
	m := privateComposeModel()
	values, _ := snapshotPrivateMessageInsert(m, false)
	p, err := planPrivateMessageInsert(values, false)
	wantQuery := "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`tonickname`,`isnew`,`issystem`,`addtime`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?,?,?)"
	wantArgs := []any{int64(1000), int64(1001), "sender", "title", "content", int64(1002), nil, int64(1), int64(0), "2024-03-05 00:00:00", int64(7)}
	if err != nil || p.query != wantQuery || !reflect.DeepEqual(p.args, wantArgs) || p.packetBytes <= 4096 {
		t.Fatal(p, err)
	}
	for _, tc := range []struct {
		ticks int64
		want  string
	}{{299983333, "2024-03-05 00:00:00"}, {299983334, "2024-03-05 00:01:00"}} {
		for _, kind := range []int32{0, 1, 2} {
			values[9] = legacy.CLRDateTimeValue{Ticks: replyCivilTicks(2024, 3, 5) + tc.ticks, Kind: kind}
			p, err := planPrivateMessageInsert(values, false)
			if err != nil || p.args[9] != tc.want {
				t.Fatal("DateTime provider rounding/Kind changed", kind, p.args, err)
			}
		}
	}
	allValues, _ := snapshotPrivateMessageInsert(auth.NewWAPMessageRecord(), true)
	all, err := planPrivateMessageInsert(allValues, true)
	wantAll := "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`,`addtime`) SELECT ?,?,?,?,?,`userid`,1," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + " FROM `user` WHERE `siteid`=?"
	if err != nil || all.query != wantAll || !reflect.DeepEqual(all.args, []any{int64(0), int64(0), nil, nil, nil, int64(0)}) || strings.Contains(all.query, "`isnew`") || strings.Contains(all.query, "`tonickname`") || strings.Contains(all.query, "HangBiaoShi") {
		t.Fatal("AddALL omitted defaults or six parameters changed", all, err)
	}
	values[9] = legacy.CLRDateTimeValue{}
	if _, err := planPrivateMessageInsert(values, false); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
		t.Fatal("Add default DateTime cannot silently become server Now", err)
	}
}
func TestWAPPrivateMessageComposeNarrowTypedAdmission(t *testing.T) {
	valid, _ := snapshotPrivateMessageInsert(privateComposeModel(), false)
	for _, tc := range []struct {
		index int
		value any
	}{
		{2, legacy.TextFromString(strings.Repeat("x", 51))}, {6, legacy.TextFromString(strings.Repeat("x", 51))},
		{3, legacy.Text{0xd800}}, {4, legacy.TextFromString(strings.Repeat("x", replyContentUTF16Limit+1))},
		{7, int64(math.MaxInt16) + 1}, {8, int64(math.MinInt16) - 1}, {10, int64(math.MaxInt32) + 1}, {0, true},
	} {
		values := append([]any{}, valid...)
		values[tc.index] = tc.value
		if _, err := planPrivateMessageInsert(values, false); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
			t.Fatal(tc.index, err)
		}
	}
	for _, all := range []bool{false, true} {
		if _, err := planPrivateMessageInsert(nil, all); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
			t.Fatal(err)
		}
	}
	valid[2] = legacy.TextFromString(strings.Repeat("x", 50))
	valid[6] = legacy.Text{}
	valid[7] = int64(math.MaxInt16)
	valid[8] = int64(math.MinInt16)
	valid[10] = int64(math.MinInt32)
	p, err := planPrivateMessageInsert(valid, false)
	if err != nil || p.args[6] != "" {
		t.Fatal("empty string became SQL NULL or native limits rejected", p, err)
	}
}
func TestWAPPrivateMessageComposeThreeDeleteShapes(t *testing.T) {
	cases := []struct {
		source, query string
		args          []any
	}{
		{"delete  from wap_message where siteid=1000 and touserid=1001 and id=17", "DELETE FROM `wap_message` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `touserid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))", []any{"1000", "1001", "17"}},
		{"delete  from wap_message where siteid=1000 and isnew=2 and touserid=1001", "DELETE FROM `wap_message` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `isnew`=CAST(? AS DECIMAL(38,0)) AND `touserid`=CAST(? AS DECIMAL(38,0))", []any{"1000", "2", "1001"}},
		{"delete  from wap_message where siteid=1000 and isnew<2 and touserid=1001", "DELETE FROM `wap_message` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `isnew`<CAST(? AS DECIMAL(38,0)) AND `touserid`=CAST(? AS DECIMAL(38,0))", []any{"1000", "2", "1001"}},
	}
	for _, tc := range cases {
		q, args, err := planPrivateMessageDelete(legacy.TextFromString(tc.source))
		if err != nil || q != tc.query || !reflect.DeepEqual(args, tc.args) {
			t.Fatal(q, args, err)
		}
	}
	for _, source := range []string{
		"delete from wap_message where siteid=1000 and id=17",
		"delete from wap_message where siteid=1000 and userid=1001 and id=17",
		"delete from wap_message where siteid=1000 and touserid=1001 and id=17 and isnew=2",
		"delete from wap_message where siteid=1000 and isnew=1 and touserid=1001",
		"delete from wap_message where touserid=1001 and siteid=1000 and id=17",
		"delete from wap_message where siteid=1000 and touserid=1001 and id=17;delete from user",
	} {
		if _, _, err := planPrivateMessageDelete(legacy.TextFromString(source)); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
			t.Fatal(source, err)
		}
	}
}
func TestWAPPrivateMessageComposeOpenBeforePlanningAfterNullModel(t *testing.T) {
	connection, mock := privateComposeMock(t)
	mock.ExpectClose()
	if err := connection.CommandDB.Close(); err != nil {
		t.Fatal(err)
	}
	_, openErr := connection.CommandDB.Conn(context.Background())
	if openErr == nil {
		t.Fatal("closed mock pool")
	}
	b := &WAPPrivateMessageBLL{connection: connection, ctx: context.Background()}
	for _, all := range []bool{false, true} {
		if _, err := b.insert(nil, all); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null model must precede Open", err)
		}
		m := privateComposeModel()
		m.Nickname = legacy.Text{0xd800}
		if _, err := b.insert(m, all); err == nil || err.Error() != openErr.Error() {
			t.Fatal("typed conversion must follow Open", err, openErr)
		}
	}
	user := &WAPUserBLL{dal: &wapUserDAL{connection: connection}}
	if err := user.DeleteSQLPrivateMessage(context.Background(), nil); err == nil || err.Error() != openErr.Error() {
		t.Fatal("DELETE parsing must follow saved Open", err, openErr)
	}
}
func TestWAPPrivateMessageComposeSavedInsertReturnsNullScalarOne(t *testing.T) {
	for _, all := range []bool{false, true} {
		t.Run(privateComposeName(all), func(t *testing.T) {
			connection, mock := privateComposeMock(t)
			decoy, _ := privateComposeMock(t)
			connection.Users.DB = decoy.CommandDB
			resolveCalls := 0
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolveCalls++; return connection, nil }}
			b, err := runtime.NewPrivateMessageBLL(context.Background(), legacy.TextFromString("saved-compose"))
			if err != nil {
				t.Fatal(err)
			}
			runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("provider replayed"); return nil, nil }
			m := privateComposeModel()
			values, _ := snapshotPrivateMessageInsert(m, all)
			plan, _ := planPrivateMessageInsert(values, all)
			privateComposeExpectGuard(mock, all)
			result := &privateComposeResult{rows: 0}
			mock.ExpectExec(plan.query).WithArgs(privateComposeArgs(plan.args)...).WillReturnResult(result)
			var scalar int64
			if all {
				scalar, err = b.AddALL(m)
			} else {
				scalar, err = b.Add(m)
			}
			if err != nil || scalar != 1 || resolveCalls != 1 || result.lastCalls != 0 || result.rowCalls != 0 {
				t.Fatal("null scalar was replaced by identity or matched rows", scalar, err, resolveCalls, result)
			}
		})
	}
}
func privateComposeName(all bool) string {
	if all {
		return "AddALL"
	}
	return "Add"
}
func TestWAPPrivateMessageComposeSavedDeleteCountsAndFoundRows(t *testing.T) {
	source := legacy.TextFromString("delete from wap_message where siteid=1000 and touserid=1001 and id=17")
	q, args, _ := planPrivateMessageDelete(source)
	for _, rows := range []int64{0, math.MaxInt32, int64(math.MaxInt32) + 1, int64(math.MinInt32) - 1} {
		connection, mock := privateComposeMock(t)
		decoy, _ := privateComposeMock(t)
		connection.Users.DB = decoy.CommandDB
		privateComposeExpectGuard(mock, false)
		result := &privateComposeResult{rows: rows}
		mock.ExpectExec(q).WithArgs(privateComposeArgs(args)...).WillReturnResult(result)
		err := (&WAPUserBLL{dal: &wapUserDAL{connection: connection}}).DeleteSQLPrivateMessage(context.Background(), source)
		if rows >= math.MinInt32 && rows <= math.MaxInt32 {
			if err != nil {
				t.Fatal(err)
			}
		} else if !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
			t.Fatal(rows, err)
		}
		if result.lastCalls != 0 || result.rowCalls != 1 {
			t.Fatal("DELETE ExecuteQuery result order changed", result)
		}
	}
	connection, _ := privateComposeMock(t)
	connection.userVisitWriteFoundRows = false
	if err := (&WAPUserBLL{dal: &wapUserDAL{connection: connection}}).DeleteSQLPrivateMessage(context.Background(), source); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
		t.Fatal("unproved matched-row connector accepted", err)
	}
}
func TestWAPPrivateMessageComposeGuardStopsBeforeMutation(t *testing.T) {
	for _, tc := range []struct {
		mode, zone string
		packet     int64
	}{
		{"NO_ENGINE_SUBSTITUTION", "+08:00", 1 << 24}, {"STRICT_ALL_TABLES", "+00:00", 1 << 24}, {"STRICT_TRANS_TABLES", "+08:00", 4096},
	} {
		connection, mock := privateComposeMock(t)
		privateComposeExpectSession(mock, tc.mode, tc.zone, tc.packet)
		if _, err := (&WAPPrivateMessageBLL{connection: connection, ctx: context.Background()}).Add(privateComposeModel()); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
			t.Fatal(tc, err)
		}
	}
	connection, mock := privateComposeMock(t)
	privateComposeExpectSession(mock, "STRICT_ALL_TABLES", "+08:00", 1<<24)
	privateComposeExpectMetadata(mock, 1)
	if _, err := (&WAPPrivateMessageBLL{connection: connection, ctx: context.Background()}).Add(privateComposeModel()); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
		t.Fatal("trigger cannot cross no-scalar contract", err)
	}
}
func TestWAPPrivateMessageComposeExecutorErrorsAndSavedMissing(t *testing.T) {
	failure := errors.New("mock insert failed after guards")
	connection, mock := privateComposeMock(t)
	m := privateComposeModel()
	values, _ := snapshotPrivateMessageInsert(m, false)
	p, _ := planPrivateMessageInsert(values, false)
	privateComposeExpectGuard(mock, false)
	mock.ExpectExec(p.query).WithArgs(privateComposeArgs(p.args)...).WillReturnError(failure)
	if n, err := (&WAPPrivateMessageBLL{connection: connection, ctx: context.Background()}).Add(m); n != 0 || !errors.Is(err, failure) {
		t.Fatal(n, err)
	}
	if _, err := (*WAPPrivateMessageBLL)(nil).Add(m); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if _, err := (&WAPPrivateMessageBLL{ctx: context.Background()}).Add(m); !errors.Is(err, ErrWAPPrivateMessageStoragePending) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&WAPPrivateMessageBLL{connection: connection, ctx: ctx}).Add(m); !errors.Is(err, context.Canceled) {
		t.Fatal("saved canceled context was replaced", err)
	}
	if err := (*WAPUserBLL)(nil).DeleteSQLPrivateMessage(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}
