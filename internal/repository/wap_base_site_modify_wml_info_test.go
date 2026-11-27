package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Pure provider fixtures; these are not SQL Server conversion or MySQL proof.
func baseSiteInfoStorageParameters() []*auth.WAPBaseSiteModifyWMLInfoParameter {
	names := []string{"sitename", "MaxPerPage_Default", "MaxPerPage_Content", "MaxFileSize", "UpFileType", "CharFilter", "UAFilter", "MailServer", "MailServerPassWord", "sitemoneyname", "sitetype", "siteid"}
	values := []legacy.Text{legacy.TextFromString(" title'\x00\U0001f600 "), legacy.TextFromString(" +0040 "), legacy.TextFromString("30000"), legacy.TextFromString("-100"), legacy.TextFromString("zip|any'"), legacy.TextFromString("filter\r\n"), legacy.TextFromString("UA_IP_more"), legacy.TextFromString(" welcome&<b> "), legacy.TextFromString("00100"), legacy.TextFromString(" coin "), legacy.TextFromString(" +0007 "), legacy.TextFromString(" +0001000 ")}
	parameters := make([]*auth.WAPBaseSiteModifyWMLInfoParameter, len(names))
	for i, name := range names {
		parameters[i] = &auth.WAPBaseSiteModifyWMLInfoParameter{Name: legacy.TextFromString("@" + name), Value: values[i]}
	}
	return parameters
}

func TestWAPBaseSiteInfoStorageTwelveStringPlanAndRawTransport(t *testing.T) {
	parameters := baseSiteInfoStorageParameters()
	p, err := planWAPBaseSiteInfo(1, legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL), parameters)
	query := "UPDATE `user` SET `sitename`=?,`MaxPerPage_Default`=?,`MaxPerPage_Content`=?,`MaxFileSize`=?,`UpFileType`=?,`CharFilter`=?,`UAFilter`=?,`MailServer`=?,`MailServerPassWord`=?,`sitemoneyname`=?,`sitetype`=? WHERE `userid`=?"
	want := []any{" title'\x00\U0001f600 ", int64(40), int64(30000), int64(-100), "zip|any'", "filter\r\n", "UA_IP_more", " welcome&<b> ", "00100", " coin ", int64(7), int64(1000)}
	if err != nil || p.query != query || !reflect.DeepEqual(p.args, want) || p.packetBytes <= 4096 || strings.Count(p.query, "?") != 12 || strings.Contains(p.query, "`siteid`") || strings.Contains(p.query, "CURRENT_TIMESTAMP") {
		t.Fatal(p, err)
	}
	for i, parameter := range parameters {
		if parameter.Value == nil || i == 1 && parameter.Value.String() != " +0040 " || i == 11 && parameter.Value.String() != " +0001000 " {
			t.Fatal("source inferred strings were normalized in place", i, parameter)
		}
	}
	for _, index := range []int{0, 1, 8, 11} {
		parameters = baseSiteInfoStorageParameters()
		parameters[index].Value = nil
		p, err = planWAPBaseSiteInfo(1, legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL), parameters)
		if err != nil || p.args[index] != nil {
			t.Fatal("NULL must remain NULL including numeric targets", index, p, err)
		}
	}
	parameters = baseSiteInfoStorageParameters()
	parameters[0].Value, parameters[1].Value = legacy.Text{}, legacy.Text{}
	p, err = planWAPBaseSiteInfo(1, legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL), parameters)
	if err != nil || p.args[0] != "" || p.args[1] != int64(0) {
		t.Fatal("SQL string empty/numeric empty were conflated with NULL", p, err)
	}
}

func TestWAPBaseSiteInfoStorageWitnessedIntegerDomains(t *testing.T) {
	for _, bounds := range [][2]int64{{math.MinInt16, math.MaxInt16}, {math.MinInt32, math.MaxInt32}, {math.MinInt64, math.MaxInt64}} {
		for _, tc := range []struct {
			raw  legacy.Text
			want any
		}{{nil, nil}, {legacy.Text{}, int64(0)}, {legacy.TextFromString("   "), int64(0)}, {legacy.TextFromString("+00040"), int64(40)}, {legacy.TextFromString(" -00040 "), int64(-40)}, {legacy.TextFromString("-0"), int64(0)}, {legacy.TextFromString(strconv.FormatInt(bounds[0], 10)), bounds[0]}, {legacy.TextFromString(strconv.FormatInt(bounds[1], 10)), bounds[1]}} {
			value, err := baseSiteInfoInteger(tc.raw, bounds[0], bounds[1])
			if err != nil || !reflect.DeepEqual(value, tc.want) {
				t.Fatal(bounds, tc.raw, value, err)
			}
		}
		for _, raw := range []string{"\t1", "1\t", "\r\n", "\u30001", "\u00a01", "\uff11", "\u22121", "+", "-", "1.0", "1e2", "1 0", "++1", "--1", "0x10", "9223372036854775808", "-9223372036854775809"} {
			if _, err := baseSiteInfoInteger(legacy.TextFromString(raw), bounds[0], bounds[1]); !errors.Is(err, ErrWAPBaseSiteInfoStoragePending) {
				t.Fatal("unwitnessed SQL conversion accepted", bounds, raw, err)
			}
		}
	}
	for _, tc := range []struct {
		index int
		raw   string
	}{{1, "32768"}, {2, "-32769"}, {3, "2147483648"}, {10, "-2147483649"}, {11, "9223372036854775808"}} {
		parameters := baseSiteInfoStorageParameters()
		parameters[tc.index].Value = legacy.TextFromString(tc.raw)
		if _, err := planWAPBaseSiteInfo(1, legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL), parameters); !errors.Is(err, ErrWAPBaseSiteInfoStoragePending) {
			t.Fatal(tc, err)
		}
	}
}

func TestWAPBaseSiteInfoStorageNarrowNamesCommandLengthsAndUTF16(t *testing.T) {
	source := legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL)
	for _, change := range []func([]*auth.WAPBaseSiteModifyWMLInfoParameter){
		func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) { p[0].Name = legacy.TextFromString("@SiteName") },
		func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) { p[1], p[2] = p[2], p[1] },
		func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) { p[11].Name = legacy.TextFromString("@userid") },
		func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) {
			p[0].Value = legacy.TextFromString(strings.Repeat("x", 51))
		},
		func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) {
			p[8].Value = legacy.TextFromString(strings.Repeat("x", 11))
		},
		func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) {
			p[9].Value = legacy.TextFromString(strings.Repeat("x", 11))
		},
		func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) {
			p[4].Value = legacy.TextFromString(strings.Repeat("x", replyContentUTF16Limit+1))
		},
		func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) { p[7].Value = legacy.Text{0xd800} },
	} {
		parameters := baseSiteInfoStorageParameters()
		change(parameters)
		if _, err := planWAPBaseSiteInfo(1, source, parameters); !errors.Is(err, ErrWAPBaseSiteInfoStoragePending) {
			t.Fatal(err)
		}
	}
	parameters := baseSiteInfoStorageParameters()
	parameters[2] = nil
	if _, err := planWAPBaseSiteInfo(1, source, parameters); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil SqlParameter silently defaulted", err)
	}
	for _, tc := range []struct {
		command int32
		source  legacy.Text
		count   int
	}{{4, source, 12}, {1, nil, 12}, {1, legacy.TextFromString(strings.TrimRight(source.String(), " ")), 12}, {1, source, 11}} {
		if _, err := planWAPBaseSiteInfo(tc.command, tc.source, baseSiteInfoStorageParameters()[:tc.count]); !errors.Is(err, ErrWAPBaseSiteInfoStoragePending) {
			t.Fatal(tc, err)
		}
	}
}

func TestWAPBaseSiteInfoStorageOpenBeforePlanAndMatchedGuard(t *testing.T) {
	opens := 0
	failure := errors.New("controlled Open failure")
	pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
		opens++
		if _, ok := ctx.Deadline(); ok {
			t.Fatal("command timeout installed before Open")
		}
		return nil, failure
	})
	c := &WAPBLLConnection{CommandDB: pool, userVisitWriteFoundRows: true}
	if _, err := c.ExecuteWAPBaseSiteModifyWMLInfo(context.Background(), 4, nil, nil); err != failure || opens != 1 {
		t.Fatal("command/parameters validated before Open", err, opens)
	}
	for _, missing := range []*WAPBLLConnection{nil, {}, {Users: Users{DB: pool}}} {
		if _, err := missing.ExecuteWAPBaseSiteModifyWMLInfo(context.Background(), 1, nil, nil); !errors.Is(err, ErrWAPBaseSiteInfoStoragePending) || opens != 1 {
			t.Fatal("missing owner used Users.DB fallback", err, opens)
		}
	}
	for _, validPlan := range []bool{false, true} {
		var events []string
		pool := orderWriteProbePool(t, func(context.Context) (driver.Conn, error) {
			events = append(events, "open")
			return &orderWriteProbeConn{t: t, events: &events}, nil
		})
		params := baseSiteInfoStorageParameters()
		if !validPlan {
			params[0].Name = legacy.TextFromString("bad")
		}
		c := &WAPBLLConnection{CommandDB: pool, userVisitWriteFoundRows: false}
		if _, err := c.ExecuteWAPBaseSiteModifyWMLInfo(context.Background(), 1, legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL), params); !errors.Is(err, ErrWAPBaseSiteInfoStoragePending) || !reflect.DeepEqual(events, []string{"open", "close"}) {
			t.Fatal("plan/matched guard queried or mutated", err, events)
		}
	}
}

func TestWAPBaseSiteInfoStorageTimeoutNoClockAndOriginalMatchedResult(t *testing.T) {
	raw, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimRight(string(raw), "\r\n")
	parameters := baseSiteInfoStorageParameters()
	source := legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL)
	p, _ := planWAPBaseSiteInfo(1, source, parameters)
	for _, shortParent := range []bool{false, true} {
		ctx := context.Background()
		cancel := func() {}
		if shortParent {
			ctx, cancel = context.WithTimeout(ctx, 5*time.Second)
		}
		var events []string
		result := &privateComposeResult{rows: 0}
		checkDeadline := func(ctx context.Context) {
			t.Helper()
			if !shortParent {
				assertReplyCommandTimeout(t, ctx)
				return
			}
			d, ok := ctx.Deadline()
			if !ok || time.Until(d) <= 0 || time.Until(d) > 5*time.Second {
				t.Fatal("command replaced earlier parent deadline")
			}
		}
		pool := orderWriteProbePool(t, func(ctx context.Context) (driver.Conn, error) {
			events = append(events, "open")
			if _, deadline := ctx.Deadline(); deadline != shortParent {
				t.Fatal("Open timeout boundary", deadline)
			}
			return &replyCommandProbeConn{t: t, query: func(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
				checkDeadline(ctx)
				if len(args) != 0 || strings.Contains(q, "CURRENT_TIMESTAMP") || strings.Contains(q, "GETDATE") {
					t.Fatal("unoriginal clock/parameters", q, args)
				}
				events = append(events, q)
				switch q {
				case bbsUpdateSessionSQL:
					return &replyCommandProbeRows{columns: []string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}, values: [][]driver.Value{{"STRICT_ALL_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(1 << 24)}}}, nil
				case "SHOW CREATE TABLE `user`":
					return &replyCommandProbeRows{columns: []string{"table", "ddl"}, values: [][]driver.Value{{"user", ddl}}}, nil
				case "SHOW GRANTS":
					return &replyCommandProbeRows{columns: []string{"grants"}, values: [][]driver.Value{{"GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"}}}, nil
				case "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'":
					return &replyCommandProbeRows{columns: []string{"n"}, values: [][]driver.Value{{int64(0)}}}, nil
				default:
					t.Fatal("new query or clock", q)
					return nil, nil
				}
			}, exec: func(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
				checkDeadline(ctx)
				events = append(events, "execute")
				var values []any
				for _, arg := range args {
					values = append(values, arg.Value)
				}
				if q != p.query || !reflect.DeepEqual(values, p.args) {
					t.Fatal(q, values)
				}
				return result, nil
			}}, nil
		})
		c := &WAPBLLConnection{CommandDB: pool, userVisitWriteFoundRows: true}
		rows, err := c.ExecuteWAPBaseSiteModifyWMLInfo(ctx, 1, source, parameters)
		cancel()
		if err != nil || rows != 0 || len(events) != 6 || events[0] != "open" || events[5] != "execute" || result.lastCalls != 0 || result.rowCalls != 1 {
			t.Fatal(rows, err, events, result)
		}
	}
	for _, tc := range []struct {
		rows int64
		err  error
	}{{math.MaxInt32, nil}, {math.MinInt32, nil}, {math.MaxInt32 + 1, ErrWAPBaseSiteInfoStoragePending}, {math.MinInt32 - 1, ErrWAPBaseSiteInfoStoragePending}} {
		c, mock := userVisitWriteTestConnection(t)
		expectUserPersonalGuard(t, mock)
		result := &privateComposeResult{rows: tc.rows}
		mock.ExpectExec(regexp.QuoteMeta(p.query)).WithArgs(privateComposeArgs(p.args)...).WillReturnResult(result)
		rows, err := c.ExecuteWAPBaseSiteModifyWMLInfo(context.Background(), 1, source, parameters)
		if tc.err == nil && (err != nil || rows != tc.rows) || tc.err != nil && !errors.Is(err, tc.err) || result.lastCalls != 0 || result.rowCalls != 1 {
			t.Fatal(tc, rows, err, result)
		}
	}
}

func TestWAPBaseSiteInfoStorageProfileMetadataAndProviderFailures(t *testing.T) {
	source := legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL)
	params := baseSiteInfoStorageParameters()
	for _, profile := range [][]any{
		{"NO_ENGINE_SUBSTITUTION", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536},
		{"STRICT_ALL_TABLES", "+00:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536},
		{"STRICT_ALL_TABLES", "+08:00", 0, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536},
		{"STRICT_ALL_TABLES", "+08:00", 1, "latin1", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536},
		{"STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "active_role", 65536},
		{"STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 4096},
	} {
		c, mock := userVisitWriteTestConnection(t)
		mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow(privateComposeArgs(profile)...))
		if _, err := c.ExecuteWAPBaseSiteModifyWMLInfo(context.Background(), 1, source, params); !errors.Is(err, ErrWAPBaseSiteInfoStoragePending) {
			t.Fatal(profile, err)
		}
	}
	raw, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range []string{"ddl", "grants", "triggers"} {
		c, mock := userVisitWriteTestConnection(t)
		mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 65536))
		ddl := strings.TrimRight(string(raw), "\r\n")
		if stage == "ddl" {
			ddl = "CREATE TABLE user (userid bigint)"
		}
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("user", ddl))
		if stage != "ddl" {
			grant := "GRANT TRIGGER ON `kelin`.`user` TO `fixture`@`localhost`"
			if stage == "grants" {
				grant = "GRANT SELECT ON `kelin`.`user` TO `fixture`@`localhost`"
			}
			mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant))
			if stage == "triggers" {
				mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'")).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(1))
			}
		}
		if _, err := c.ExecuteWAPBaseSiteModifyWMLInfo(context.Background(), 1, source, params); !errors.Is(err, ErrWAPBaseSiteInfoStoragePending) {
			t.Fatal(stage, err)
		}
	}
	p, _ := planWAPBaseSiteInfo(1, source, params)
	for _, resultError := range []bool{false, true} {
		failure := errors.New("controlled execute/result failure")
		c, mock := userVisitWriteTestConnection(t)
		expectUserPersonalGuard(t, mock)
		expected := mock.ExpectExec(regexp.QuoteMeta(p.query)).WithArgs(privateComposeArgs(p.args)...)
		if resultError {
			expected.WillReturnResult(&privateComposeResult{rowErr: failure})
		} else {
			expected.WillReturnError(failure)
		}
		if rows, err := c.ExecuteWAPBaseSiteModifyWMLInfo(context.Background(), 1, source, params); rows != 0 || err != failure {
			t.Fatal(rows, err)
		}
	}
}
