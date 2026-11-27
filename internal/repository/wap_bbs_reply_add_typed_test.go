package repository

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const replyAddMappedDDL = "CREATE TABLE `wap_bbsre` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `devid` varchar(255) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `userid` bigint DEFAULT '0',\n" +
	"  `nickname` varchar(100) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `classid` bigint DEFAULT '0',\n" +
	"  `bookid` bigint DEFAULT '0',\n" +
	"  `content` longtext COLLATE utf8mb4_bin,\n" +
	"  `redate` datetime DEFAULT CURRENT_TIMESTAMP,\n" +
	"  `myGetMoney` int DEFAULT NULL,\n" +
	"  `book_top` smallint NOT NULL DEFAULT '0',\n" +
	"  `isCheck` bigint DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  `isdown` bigint DEFAULT NULL,\n" +
	"  `reply` bigint DEFAULT NULL,\n" +
	"  UNIQUE KEY `PK_id` (`id`),\n" +
	"  KEY `PK_wap_bbsre` (`devid`,`bookid`),\n" +
	"  KEY `PK_userid` (`userid`),\n" +
	"  KEY `PK_bookid` (`bookid`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"

func replyTypedModel() *auth.WAPBBSReplyModel {
	return &auth.WAPBBSReplyModel{DevID: legacy.TextFromString("1000"), UserID: 42, ClassID: 7, BookID: 101,
		Nickname: legacy.TextFromString("nick"), Content: legacy.TextFromString("reply"),
		ReDate: legacy.CLRDateTimeValue{Ticks: 638448068699983334}, MyGetMoney: 3, HangBiaoShi: 2, Reply: 19}
}

func replyTypedParameters(t *testing.T, model *auth.WAPBBSReplyModel) []*auth.WAPBBSReplyParameter {
	t.Helper()
	var parameters []*auth.WAPBBSReplyParameter
	_, err := auth.WAPBBSReplyAdd(model, auth.WAPBBSReplyAddSteps{Connection: func() (any, error) { return nil, nil }, ExecuteScalar: func(_ any, _ int32, _ legacy.Text, p []*auth.WAPBBSReplyParameter) (any, error) {
		parameters = p
		return nil, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return parameters
}

type replyParameterOriginalValue struct {
	Type, Ticks, Text string
	Kind              int32
}

func TestWAPBBSReplyTypedOriginal108Parameters(t *testing.T) {
	f, err := os.Open("testdata/csharp_bbs_reply_parameters_readonly_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	raw, err := io.ReadAll(g)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "1BC4B42E4BFB0DB9C375BF568CE51A58939F080543242FEEFE17F593DB4DE290" {
		t.Fatal("pinned independent SELECT-only original receipt changed", err)
	}
	var fixture struct {
		ReadonlySelectOnly  bool `json:"readonly_select_only"`
		StrictFixedOutcomes bool `json:"strict_fixed_outcomes"`
		Cases               []struct {
			Name    string
			SQLType int32 `json:"sql_type"`
			SQL     string
			Input   replyParameterOriginalValue
			Error   *struct{ Type string }
			Rows    [][]struct {
				SQLDayTicks  int64 `json:"sql_day_ticks"`
				SQLTimeTicks int64 `json:"sql_time_ticks"`
				Value        replyParameterOriginalValue
			}
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || !fixture.ReadonlySelectOnly || !fixture.StrictFixedOutcomes || len(fixture.Cases) != 108 {
		t.Fatal("original parameter fixture scope differs", err)
	}
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			if tc.SQLType != 4 {
				input, err := strconv.ParseInt(tc.Input.Text, 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				actual, err := replyInt64Provider(input, tc.SQLType)
				if tc.Error != nil {
					if tc.Error.Type != "System.OverflowException" || !errors.Is(err, legacy.ErrCLROverflow) {
						t.Fatal("integer original provider error changed", actual, err)
					}
				} else if err != nil || actual != input {
					t.Fatal("original boxed Int64 changed", actual, err)
				}
				return
			}
			ticks, err := strconv.ParseInt(tc.Input.Ticks, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			value := legacy.CLRDateTimeValue{Ticks: ticks, Kind: tc.Input.Kind}
			day, clock, err := replySQLDateTime300(value)
			if tc.Error != nil && tc.Error.Type != "System.Data.SqlClient.SqlException" {
				var sqlType *replyDateSqlTypeError
				if tc.Error.Type == "System.OverflowException" && !errors.Is(err, legacy.ErrCLROverflow) || tc.Error.Type == "System.Data.SqlTypes.SqlTypeException" && !errors.As(err, &sqlType) {
					t.Fatal("original date provider error changed", day, clock, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.Error != nil {
				if _, err := replySmallDateTime(value); !errors.Is(err, auth.ErrWAPBBSReplyAddPending) {
					t.Fatal("server SQL242/identity error was not kept pending", err)
				}
				return
			}
			if len(tc.Rows) != 1 || day != tc.Rows[0][0].SQLDayTicks || clock != tc.Rows[0][0].SQLTimeTicks {
				t.Fatal("original independent DATETIME 300 Hz differs", day, clock, tc.Rows)
			}
			if len(tc.Rows[0]) == 2 {
				small, err := replySmallDateTime(value)
				if err != nil || small != tc.Rows[0][1].Value.Text[:19] {
					t.Fatal("original DATETIME then SMALLDATETIME differs", small, err)
				}
			}
		})
	}
	t.Log("108 original readonly provider probes matched; INSERT data-error order and identity burns remain pending")
}

func TestWAPBBSReplyTypedPlanAndPending(t *testing.T) {
	model := replyTypedModel()
	model.Nickname = legacy.TextFromString("\u4e2d\U0001f600\x00'\\")
	model.Content = legacy.Text{}
	parameters := replyTypedParameters(t, model)
	plan, err := planWAPBBSReplyAdd(1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), parameters)
	if err != nil || len(plan.args) != 13 || plan.args[6] != "2024-02-29 12:35:00" || plan.args[2] != model.Nickname.String() || plan.args[5] != "" {
		t.Fatal(plan, err)
	}
	if _, ok := parameters[7].Value.(int64); !ok {
		t.Fatal("boxed Int64 changed during preparation")
	}
	parameters[5].Value = legacy.Text(nil)
	if plan, err := planWAPBBSReplyAdd(1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), parameters); err != nil || plan.args[5] != nil {
		t.Fatal("same-array null to DBNull differs", plan, err)
	}
	if _, ok := parameters[5].Value.(*auth.WAPCountDBNull); !ok {
		t.Fatal("original null helper did not mutate caller's parameter object")
	}
	for _, bad := range []struct {
		index int
		value any
	}{{0, legacy.TextFromString(strings.Repeat("x", 256))}, {2, legacy.Text{0xD800}}, {2, legacy.TextFromString(strings.Repeat("x", 101))}, {5, legacy.TextFromString(strings.Repeat("x", replyContentUTF16Limit+1))}, {8, &auth.WAPCountDBNull{}}, {7, int64(math.MaxInt32) + 1}, {8, int64(math.MinInt16) - 1}, {6, legacy.CLRDateTimeValue{}}, {6, legacy.CLRDateTimeValue{Ticks: legacy.CLRDateTimeMaxTicks}}, {12, "42"}} {
		p := replyTypedParameters(t, replyTypedModel())
		p[bad.index].Value = bad.value
		if _, err := executeWAPBBSReplyAddTyped(context.Background(), &WAPBLLConnection{CommandDB: &sql.DB{}}, 1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), p); !errors.Is(err, auth.ErrWAPBBSReplyAddPending) {
			t.Fatal("predictable unsupported domain reached connection/INSERT", bad.index, err)
		}
	}
	if err := (&WAPBBSReplyBLL{dal: &wapBBSReplyDAL{connection: &WAPBLLConnection{CommandDB: &sql.DB{}}}}).ValidateAddModel(model); err != nil {
		t.Fatal("pure model preflight connected", err)
	}
}

func TestWAPBBSReplyTypedFullDDLGuard(t *testing.T) {
	for _, good := range []string{replyAddMappedDDL, strings.Replace(replyAddMappedDDL, ") ENGINE=InnoDB ", ") ENGINE=InnoDB AUTO_INCREMENT=222 ", 1)} {
		if !replyAddDDLProven(good) {
			t.Fatal("complete pinned mapped DDL rejected")
		}
	}
	for _, old := range []string{"varchar(100)", "smallint NOT NULL", "UNIQUE KEY", "DEFAULT '0'", "COLLATE utf8mb4_bin"} {
		if replyAddDDLProven(strings.Replace(replyAddMappedDDL, old, "unproved", 1)) {
			t.Fatal("schema mutation admitted", old)
		}
	}
}

func replyTypedMockGuard(mock sqlmock.Sqlmock) {
	mock.ExpectExec(regexp.QuoteMeta("SET SESSION information_schema_stats_expiry=0")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT @@session.sql_mode").WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "increment", "offset", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "fixture", "NONE", 1, 1, 67108864))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_bbsre`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_bbsre", replyAddMappedDDL))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT ALL PRIVILEGES ON *.* TO `root`@`localhost`"))
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM information_schema.TRIGGERS").WillReturnRows(sqlmock.NewRows([]string{"triggers"}).AddRow(0))
	mock.ExpectQuery("SELECT AUTO_INCREMENT FROM information_schema.TABLES").WillReturnRows(sqlmock.NewRows([]string{"allocator"}).AddRow(1))
}

func TestWAPBBSReplyTypedSavedCommandAndIdentity(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users, usersMock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer users.Close()
	p := replyTypedParameters(t, replyTypedModel())
	plan, err := planWAPBBSReplyAdd(1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), p)
	if err != nil {
		t.Fatal(err)
	}
	args := make([]driver.Value, len(plan.args))
	for i := range args {
		args[i] = plan.args[i]
	}
	replyTypedMockGuard(mock)
	mock.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnResult(sqlmock.NewResult(999, 1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(int64(77)))
	identity, err := (&WAPBLLConnection{CommandDB: db, Users: Users{DB: users}}).ExecuteWAPBBSReplyAdd(context.Background(), 1, legacy.TextFromString(auth.WAPBBSReplyAddCommand), p)
	if err != nil || !reflect.DeepEqual(identity, int64(77)) {
		t.Fatal("read wrong pool/result identity or inserted without guarded session", identity, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := usersMock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
