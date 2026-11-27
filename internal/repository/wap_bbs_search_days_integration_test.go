package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const bbsSearchDaysOracleRawSHA256 = "C76FDB2DBF9D5B9578B1CF6523C5281AA713DD89E1E4D059D1677E973C5CC8F8"

type bbsSearchDaysOriginalCase struct {
	bbsSearchFalseOriginalCase
	RawKey          string `json:"raw_key"`
	ClockInput      string `json:"clock_input"`
	ClockDateTime   string `json:"clock_datetime"`
	OriginalWhere   string `json:"original_getdate_where"`
	OriginalNumeric bool   `json:"original_is_numeric"`
}

type bbsSearchDaysClockCase struct {
	Input      string `json:"clock_input"`
	InputTicks string `json:"clock_input_ticks"`
	DateTime   string `json:"clock_datetime"`
	Ticks      string `json:"clock_datetime_ticks"`
	InputType  string `json:"clock_input_sql_type"`
	OutputType string `json:"clock_output_sql_type"`
}

type bbsSearchDaysFixtureRow struct {
	ID       string  `json:"id"`
	UserID   string  `json:"userid"`
	BookDate *string `json:"book_date"`
}

func bbsSearchDaysOriginalFixture(t *testing.T) ([]bbsSearchDaysOriginalCase, []bbsSearchDaysClockCase, []bbsSearchDaysFixtureRow) {
	t.Helper()
	raw, err := os.ReadFile("testdata/sql_wap_bbs_search_days_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), bbsSearchDaysOracleRawSHA256) {
		t.Fatal("independently fresh-pinned original days raw receipt changed")
	}
	var f struct {
		Version     int                         `json:"version"`
		Identity    string                      `json:"identity"`
		Procedure   string                      `json:"procedure_definition_sha256_utf8"`
		Recovered   string                      `json:"recovered_definition_sha256_utf8"`
		BeforeCount string                      `json:"source_before_count"`
		AfterCount  string                      `json:"source_after_count"`
		Before      string                      `json:"source_before_witness_sha256"`
		After       string                      `json:"source_after_witness_sha256"`
		OldPageSHA  string                      `json:"old_page_frozen_sha256"`
		OldFalseSHA string                      `json:"old_false_frozen_sha256"`
		Count       int                         `json:"case_count"`
		Counts      int                         `json:"count_case_count"`
		Pages       int                         `json:"page_case_count"`
		Parameters  []json.RawMessage           `json:"procedure_parameters"`
		Storage     []json.RawMessage           `json:"storage_cast_cases"`
		Cases       []bbsSearchDaysOriginalCase `json:"deterministic_cases"`
		Clocks      []bbsSearchDaysClockCase    `json:"clock_cases"`
		Rows        []bbsSearchDaysFixtureRow   `json:"fixture_rows"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.Version != 1 || f.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" || f.Procedure != bbsSearchFalseProcedureSHA256 || f.Recovered != f.Procedure || f.BeforeCount != "0" || f.AfterCount != "0" || f.Before == "" || f.Before != f.After {
		t.Fatal("original days readonly engine/procedure/full source witness changed")
	}
	if f.Count != 116 || f.Counts != 58 || f.Pages != 58 || len(f.Cases) != 116 || len(f.Clocks) != 14 || len(f.Rows) != 12 || len(f.Storage) != 15 || len(f.Parameters) != 10 {
		t.Fatal("original days 116/14/12/15/10 accounting changed")
	}
	for path, expected := range map[string]string{"testdata/sql_wap_bbs_page_v1.json": f.OldPageSHA, "testdata/sql_wap_bbs_search_false_v1.json": f.OldFalseSHA} {
		old, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(old)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), expected) {
			t.Fatal("prior independently frozen receipt changed", path)
		}
	}
	seen := make(map[string]bool)
	counts, pages := 0, 0
	for _, tc := range f.Cases {
		if tc.Name == "" || seen[tc.Name] || tc.Input.Table != "#bbs_days" || tc.OriginalWhere == "" {
			t.Fatal("original days case identity/shape changed", tc.Name)
		}
		seen[tc.Name] = true
		switch tc.Kind {
		case "count":
			counts++
		case "page":
			pages++
		default:
			t.Fatal("original days case kind changed", tc.Name)
		}
	}
	if counts != 58 || pages != 58 {
		t.Fatal("original days kinds do not match ledger")
	}
	return f.Cases, f.Clocks, f.Rows
}

func bbsSearchDaysOriginalPlan(t *testing.T, tc bbsSearchDaysOriginalCase) (wapBBSListPlan, WAPBBSPageQuery, error) {
	t.Helper()
	input := bbsOriginalQuery(t, tc.Input)
	input.Where = legacy.TextFromString(tc.OriginalWhere)
	if tc.Kind == "count" {
		source := legacy.TextFromString("select count(id) FROM wap_bbs  where ")
		source = append(source, input.Where...)
		plan, err := planWAPBBSListCount(source)
		return plan, input, err
	}
	plan, err := planWAPBBSListPage(input)
	return plan, input, err
}

func bbsSearchDaysFlooredClockSQL(t *testing.T, input string) string {
	t.Helper()
	clock, err := time.Parse("2006-01-02T15:04:05.0000000", input)
	if err != nil || len(input) != 27 || clock.Format("2006-01-02T15:04:05.0000000") != input {
		t.Fatal("fixed clock must be a validated seven-digit original ISO constant", input, err)
	}
	// MySQL cannot represent 100ns. Truncate before its six-digit conversion;
	// letting MySQL round 9984999 to 998500 would change the original result.
	return "CAST('" + strings.Replace(input[:26], "T", " ", 1) + "' AS DATETIME(6))"
}

func TestBBSSearchDaysPlansAgainstIndependentOriginal(t *testing.T) {
	cases, clocks, _ := bbsSearchDaysOriginalFixture(t)
	matched, pending := 0, 0
	for _, clock := range clocks {
		if clock.InputType != "datetime2" || clock.OutputType != "datetime" {
			t.Fatal("original fixed clock SQL types changed")
		}
		_ = bbsSearchDaysFlooredClockSQL(t, clock.Input)
	}
	for _, tc := range cases {
		plan, _, err := bbsSearchDaysOriginalPlan(t, tc)
		if errors.Is(err, ErrWAPBBSListStoragePending) {
			pending++
			continue
		}
		if tc.Diagnostic || err != nil || !tc.OriginalNumeric || !plan.dateClock || !strings.Contains(plan.query, "DATEDIFF("+visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")+",`book_date`) < CAST(? AS DECIMAL(38,0))") || strings.Contains(plan.query, "TIMESTAMPDIFF") {
			t.Fatal("original days grammar or diagnostic boundary changed", tc.Name, plan, err)
		}
		value, err := strconv.ParseInt(tc.RawKey, 10, 64)
		if err != nil {
			t.Fatal("unexpected original witnessed integer domain", tc.Name, err)
		}
		want := []any{"0", "1000", strconv.FormatInt(value, 10)}
		if tc.Kind == "page" {
			want = append(want, int32(4))
			if plan.classPage == nil || plan.classPage.first != 4 || plan.classPage.last != 4 {
				t.Fatal("original days inner/client page windows changed", tc.Name, plan)
			}
		}
		if !reflect.DeepEqual(plan.args, want) {
			t.Fatal("original days numeric comparison/argument order changed", tc.Name, plan.args, want)
		}
		matched++
	}
	if matched+pending != 116 || matched < 90 || pending < 20 {
		t.Fatal("original days planner ledger or explicit unsupported domains missing", matched, pending)
	}
	t.Logf("independent original days planner: %d supported plans/%d explicit pending, no clock/SQL execution", matched, pending)
}

func bbsSearchDaysFixedExecute(t *testing.T, db *sql.DB, plan wapBBSListPlan, kind string) (int64, *auth.WAPCounterDataset, error) {
	t.Helper()
	conn, err := db.Conn(context.Background())
	if err != nil {
		return 0, nil, err
	}
	defer conn.Close()
	if kind == "page" {
		data, err := queryWAPBBSListDataset(context.Background(), conn, plan)
		return 0, data, err
	}
	if err := requireBBSSearchDaysClock(context.Background(), conn); err != nil {
		return 0, nil, err
	}
	var count int64
	err = conn.QueryRowContext(context.Background(), plan.query, plan.args...).Scan(&count)
	if err != nil {
		return 0, nil, bbsListQueryError(err)
	}
	return count, nil, nil
}

type bbsSearchDaysLiveClock struct {
	Zone   string `json:"zone"`
	UTC    string `json:"utc"`
	Offset int    `json:"offset_seconds"`
	Local  string `json:"quantized_sql_local"`
}

func bbsSearchDaysLiveProfile(t *testing.T, db *sql.DB) bbsSearchDaysLiveClock {
	t.Helper()
	var clock bbsSearchDaysLiveClock
	query := "SELECT @@session.time_zone,UTC_TIMESTAMP(6),TIMESTAMPDIFF(SECOND,UTC_TIMESTAMP(6),CURRENT_TIMESTAMP(6))," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")
	if err := db.QueryRow(query).Scan(&clock.Zone, &clock.UTC, &clock.Offset, &clock.Local); err != nil {
		t.Fatal("actual same-session days clock bracket", err)
	}
	if err := validateBBSSearchDaysClock(clock.Zone, clock.UTC, clock.Offset); err != nil {
		t.Fatal("actual SQL UTC/local offset differs from embedded business Shanghai", err)
	}
	return clock
}

func bbsSearchDaysLiveControls(t *testing.T, db *sql.DB, trace *bbsSearchFalseSQLTrace, rows []bbsSearchDaysFixtureRow) map[string]any {
	t.Helper()
	before := bbsSearchDaysLiveProfile(t, db)
	local, err := time.Parse("2006-01-02 15:04:05.999999", before.Local)
	if err != nil {
		t.Fatal(err)
	}
	anchor := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	// Only fixture values are derived from the observed SQL clock. The real
	// Count/Page predicate retains independent CURRENT_TIMESTAMP sampling.
	dates := []*time.Time{}
	for _, delta := range []int{-1, 0, 1} {
		date := anchor.AddDate(0, 0, delta)
		dates = append(dates, &date)
	}
	dates = append(dates, nil)
	previousMinute, futureMinute, futureDay := anchor.Add(-time.Minute), anchor.AddDate(0, 0, 2).Add(-time.Minute), anchor.AddDate(0, 0, 2)
	dates = append(dates, &previousMinute, &futureMinute, &futureDay)
	for i, date := range dates {
		var value any
		if date != nil {
			value = date.Format("2006-01-02 15:04:05")
		}
		if _, err := db.Exec("UPDATE `wap_bbs` SET `book_date`=?,`userid`=1000 WHERE `id`=?", value, strconv.Itoa(i+1)); err != nil {
			t.Fatal("temporary live fixture date preparation", err)
		}
	}
	if _, err := db.Exec("UPDATE `wap_bbs` SET `userid`=2000 WHERE `id` IN (8,9,10,11,12)"); err != nil {
		t.Fatal(err)
	}
	liveBefore := bbsSourceWitness(t, db)
	provider := &WAPBLLConnection{CommandDB: db}
	b := &WAPBBSListBLL{dal: &wapBBSListDAL{connection: provider}, ctx: context.Background()}
	receipts := make([]map[string]any, 0, 6)
	for _, key := range []string{"0", "+1", "-1"} {
		where := legacy.TextFromString(" ischeck=0 and userid=1000 and  (DATEDIFF(dd, book_date, GETDATE()) < " + key + ") ")
		start := len(trace.Snapshot())
		count, err := b.GetListCount(where)
		if err != nil {
			t.Fatal("real live days BLL Count", key, err)
		}
		input := WAPBBSPageQuery{Fields: legacy.TextFromString("book_classid,classname,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,sendMoney,isvote,redate,isdown,hangbiaoshi,freeMoney"), OrderField: legacy.TextFromString("id"), Where: where, TotalCount: 7, PageSize: 10, PageIndex: 1, OrderType: 1}
		models, err := b.GetListVo(input.PageSize, input.PageIndex, input.Where, input.Fields, input.OrderField, input.TotalCount, input.OrderType)
		if err != nil {
			t.Fatal("real live days BLL Page", key, err)
		}
		ids := make([]string, 0, len(models))
		for _, model := range models {
			ids = append(ids, strconv.FormatInt(model.ID, 10))
		}
		commands := trace.Snapshot()[start:]
		if len(commands) != 4 || commands[0] != bbsSearchDaysClockProfileSQL || commands[2] != bbsSearchDaysClockProfileSQL || !strings.Contains(commands[1], "CURRENT_TIMESTAMP(6)") || !strings.Contains(commands[3], "CURRENT_TIMESTAMP(6)") {
			t.Fatal("live original days flow must retain separate SQL clocks/profile/Count/Page", commands)
		}
		receipts = append(receipts, map[string]any{"key": key, "kind": "count", "count": count, "actual_commands": commands[:2]}, map[string]any{"key": key, "kind": "page", "ids": ids, "actual_commands": commands[2:], "original_bll_mapper": true})
		if bbsSourceWitness(t, db) != liveBefore {
			t.Fatal("real live Count/Page changed complete temporary rows/DDL")
		}
	}
	after := bbsSearchDaysLiveProfile(t, db)
	afterLocal, err := time.Parse("2006-01-02 15:04:05.999999", after.Local)
	if err != nil || local.Format("2006-01-02") != afterLocal.Format("2006-01-02") {
		t.Fatal("live days bracket crossed midnight; preserve log and retry rather than assert unstable relative IDs", err)
	}
	for _, receipt := range receipts {
		key := receipt["key"].(string)
		ids := []string{"7"}
		if key == "0" {
			ids = []string{"7", "6", "3"}
		} else if key == "+1" {
			ids = []string{"7", "6", "3", "2"}
		}
		if receipt["kind"] == "count" {
			if receipt["count"].(int32) != int32(len(ids)) {
				t.Fatal("actual live relative day Count differs", receipt)
			}
		} else if !slices.Equal(receipt["ids"].([]string), ids) {
			t.Fatal("actual live relative day IDs differ", receipt)
		}
	}
	for _, row := range rows {
		var date any
		if row.BookDate != nil {
			date = strings.ReplaceAll(*row.BookDate, "T", " ")
		}
		if _, err := db.Exec("UPDATE `wap_bbs` SET `book_date`=?,`userid`=? WHERE `id`=?", date, row.UserID, row.ID); err != nil {
			t.Fatal("restore connection-local fixed days fixture", err)
		}
	}
	return map[string]any{"before": before, "after": after, "stable_anchor_day": true, "relative_control_verified": true, "case_count": 6, "receipts": receipts, "boundary": "actual MySQL database clock/profile and root BLL Count/Page, compared with relative fixtures; not simultaneous original-engine GETDATE clock equality"}
}

func TestMySQLBBSSearchDaysOriginalTemporaryReplay(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_SEARCH_DAYS_FIXTURES") != "1" {
		t.Skip("requires authorized managed MySQL same-session temporary days fixtures")
	}
	cases, clocks, seed := bbsSearchDaysOriginalFixture(t)
	db, trace, witness := openBBSSearchDaysReplay(t)
	before := bbsSourceWitness(t, witness)
	if bbsSourceWitness(t, db) != before {
		t.Fatal("days pinned/independent original full source witnesses differ")
	}
	var sourceCount int64
	if err := witness.QueryRow("SELECT COUNT(*) FROM `wap_bbs`").Scan(&sourceCount); err != nil || sourceCount != 0 {
		t.Fatal("days original source must stay empty", sourceCount, err)
	}
	provider := &WAPBLLConnection{CommandDB: db}
	b := &WAPBBSListBLL{dal: &wapBBSListDAL{connection: provider}, ctx: context.Background()}
	where := legacy.TextFromString(cases[0].OriginalWhere)
	if count, err := b.GetListCount(where); err != nil || count != 0 {
		t.Fatal("actual live SQL-clock original empty-source Count", count, err)
	}
	base := bbsOriginalQuery(t, cases[0].Input)
	base.Where, base.TotalCount = where, 0
	if models, err := b.GetListVo(base.PageSize, base.PageIndex, base.Where, base.Fields, base.OrderField, base.TotalCount, base.OrderType); err != nil || models != nil {
		t.Fatal("actual live SQL-clock original empty-source Page", err)
	}
	t.Cleanup(func() {
		if bbsSourceWitness(t, db) != before || bbsSourceWitness(t, witness) != before {
			t.Error("days same-session DROP/full source rows/DDL witness differs")
		}
	})
	active := make(map[string]bool)
	for _, table := range []string{"class", "wap_bbs"} {
		var name, ddl string
		if err := witness.QueryRow("SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil || name != table || !strings.HasPrefix(ddl, "CREATE TABLE `"+table+"` (") {
			t.Fatal("days original exact DDL clone prefix", table, err)
		}
		if _, err := db.Exec(strings.Replace(ddl, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1)); err != nil {
			t.Fatal(err)
		}
		active[table] = true
		t.Cleanup(func() {
			if active[table] {
				if _, err := db.Exec("DROP TEMPORARY TABLE `" + table + "`"); err != nil {
					t.Errorf("days same-session temporary cleanup failed: %v", err)
				}
				active[table] = false
			}
		})
	}
	if _, err := db.Exec("INSERT INTO `class` (`classid`,`userid`,`childid`,`classname`) VALUES(42,1000,0,'fixture')"); err != nil {
		t.Fatal(err)
	}
	for _, row := range seed {
		var date any
		if row.BookDate != nil {
			date = strings.ReplaceAll(*row.BookDate, "T", " ")
		}
		if _, err := db.Exec("INSERT INTO `wap_bbs` (`id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`redate`,`topic`,`islock`,`isvote`,`sendmoney`,`isdown`,`ischeck`,`hangbiaoshi`,`freemoney`,`freeleftmoney`,`freerule`) VALUES(?,?,42,'fixture','','',0,?,?,0,0,'2020-01-01',0,0,0,0,0,0,?,0,0,'fixture')", row.ID, row.UserID, row.ID, date, row.ID); err != nil {
			t.Fatal("original 12-row nullable SMALLDATETIME temporary seed", err)
		}
	}
	var temporaryCount int64
	if err := db.QueryRow("SELECT COUNT(*) FROM `wap_bbs`").Scan(&temporaryCount); err != nil || temporaryCount != 12 {
		t.Fatal("days original temporary 12-row accounting", temporaryCount, err)
	}
	fixtureBefore := bbsSourceWitness(t, db)
	clockReceipts := make([]map[string]any, 0, len(clocks))
	for _, clock := range clocks {
		var value string
		query := "SELECT " + visitDateTimeClockSQL(bbsSearchDaysFlooredClockSQL(t, clock.Input))
		if err := db.QueryRow(query).Scan(&value); err != nil {
			t.Fatal("actual fixed SQL DATETIME quantization", clock.Input, err)
		}
		date, err := time.Parse("2006-01-02 15:04:05.999999", value)
		if err != nil || strconv.FormatInt((date.Unix()+62135596800)*10000000+int64(date.Nanosecond()/100), 10) != clock.Ticks || date.Format("2006-01-02T15:04:05.000") != clock.DateTime {
			t.Fatal("independent original 7-digit cast ticks/date differs from floored 6-digit production SQL quantization", clock, value, err)
		}
		clockReceipts = append(clockReceipts, map[string]any{"clock_input": clock.Input, "floored_clock_sql": bbsSearchDaysFlooredClockSQL(t, clock.Input), "sql": query, "actual_datetime": value, "original_ticks": clock.Ticks})
	}
	matched, pending, executed := 0, 0, 0
	receipts := make([]map[string]any, 0, len(cases))
	for _, tc := range cases {
		if bbsSourceWitness(t, db) != fixtureBefore || bbsSourceWitness(t, witness) != before {
			t.Fatal("days complete source/temp rows/DDL changed before case", tc.Name)
		}
		plan, _, planErr := bbsSearchDaysOriginalPlan(t, tc)
		receipt := map[string]any{"name": tc.Name, "kind": tc.Kind, "original_getdate_where": tc.OriginalWhere, "original_count": tc.Expected.Count, "original_ids": tc.Expected.IDs, "original_sql_number": tc.Expected.SQLNumber, "original_exception": tc.Expected.Exception, "original_columns": tc.Expected.Columns, "original_column_types": tc.Expected.ColumnTypes, "production_sql": plan.query, "arguments": plan.args}
		if tc.Diagnostic || errors.Is(planErr, ErrWAPBBSListStoragePending) {
			pending++
			receipt["pending"], receipt["reason"] = true, "original raw SQL/NUL/overwidth/unsupported diagnostic; no normalization, invented SQL failure or new numeric domain"
			if planErr != nil {
				receipt["reason"] = planErr.Error()
			}
			receipts = append(receipts, receipt)
			continue
		}
		if planErr != nil || !plan.dateClock {
			t.Fatal("original supported days plan failed", tc.Name, planErr)
		}
		plan.query = strings.ReplaceAll(plan.query, "CURRENT_TIMESTAMP(6)", bbsSearchDaysFlooredClockSQL(t, tc.ClockInput))
		receipt["fixed_clock_helper_sql"] = plan.query
		start := len(trace.Snapshot())
		count, data, actualErr := bbsSearchDaysFixedExecute(t, db, plan, tc.Kind)
		commands := trace.Snapshot()[start:]
		if !slices.Equal(commands, []string{bbsSearchDaysClockProfileSQL, plan.query}) {
			t.Fatal("fixed days helper must preserve same-session clock profile then one actual planned SELECT", tc.Name, commands)
		}
		executed++
		receipt["actual_commands"] = commands
		if bbsSourceWitness(t, db) != fixtureBefore || bbsSourceWitness(t, witness) != before {
			t.Fatal("fixed days helper changed full source/temp rows/DDL", tc.Name)
		}
		if errors.Is(actualErr, ErrWAPBBSListStoragePending) {
			pending++
			receipt["pending"], receipt["reason"] = true, actualErr.Error()
			receipts = append(receipts, receipt)
			continue
		}
		if tc.Expected.SQLNumber != nil {
			var native *WAPBBSListSQLError
			if !errors.As(actualErr, &native) || native.Number != *tc.Expected.SQLNumber {
				t.Fatal("original primary days SQL number differs, not a full CLR-chain comparison", tc.Name, actualErr)
			}
		} else if tc.Expected.Exception != nil {
			if !slices.Contains(tc.Expected.ExceptionChain, "System.OverflowException") || !errors.Is(actualErr, legacy.ErrCLROverflow) {
				t.Fatal("original days Overflow classification differs, not a full CLR-chain comparison", tc.Name, actualErr)
			}
		} else {
			if actualErr != nil {
				t.Fatal("original successful fixed days helper failed", tc.Name, actualErr)
			}
			originalCells := bbsSearchFalseOriginalCells(t, tc.bbsSearchFalseOriginalCase)
			var cells [][]bbsSearchFalseTypedCell
			if tc.Kind == "count" {
				if tc.Expected.Count == nil || strconv.FormatInt(count, 10) != *tc.Expected.Count {
					t.Fatal("original days fixed Count differs", tc.Name, count)
				}
				cells = [][]bbsSearchFalseTypedCell{{{Kind: "System.Int32", Number: strconv.FormatInt(count, 10)}}}
				receipt["count"] = count
			} else {
				if !slices.Equal(bbsDatasetIDs(t, data), tc.Expected.IDs) {
					t.Fatal("original days fixed page IDs differ", tc.Name)
				}
				cells, actualErr = bbsSearchFalseDatasetCells(t, data, plan, tc.bbsSearchFalseOriginalCase)
				if errors.Is(actualErr, ErrWAPBBSListStoragePending) {
					pending++
					receipt["pending"], receipt["reason"] = true, actualErr.Error()
					receipts = append(receipts, receipt)
					continue
				}
				if actualErr != nil {
					t.Fatal(tc.Name, actualErr)
				}
				receipt["ids"] = bbsDatasetIDs(t, data)
			}
			if !reflect.DeepEqual(cells, originalCells) {
				t.Fatal("complete comparable original days typed cells differ", tc.Name, cells, originalCells)
			}
			receipt["typed_cells"] = cells
		}
		matched++
		receipt["matched"], receipt["boundary"] = true, "fixed-clock SQL helper, not full BLL/live-clock equality/CLR-chain/HTTP equivalence"
		receipts = append(receipts, receipt)
	}
	if matched+pending != 116 || len(receipts) != 116 || matched < 90 || executed < 90 || pending < 20 {
		t.Fatal("days complete original ledger/native helper accounting changed", matched, pending, executed)
	}
	live := bbsSearchDaysLiveControls(t, db, trace, seed)
	fixtureAfter := bbsSourceWitness(t, db)
	if fixtureAfter != fixtureBefore || bbsSourceWitness(t, witness) != before {
		t.Fatal("live fixture preparation/restoration changed original fixed/source witness")
	}
	for _, table := range []string{"wap_bbs", "class"} {
		if _, err := db.Exec("DROP TEMPORARY TABLE `" + table + "`"); err != nil {
			t.Fatal("days same-session DROP failed", table, err)
		}
		active[table] = false
	}
	after := bbsSourceWitness(t, witness)
	if after != before || bbsSourceWitness(t, db) != before {
		t.Fatal("days same-session DROP did not restore full independently witnessed source rows/DDL")
	}
	t.Logf("days: %d original matched/%d pending, %d fixed helper commands, 14 original clock casts, live source/relative controls; source0/temp12 and full source/temp rows+DDL/DROP verified; no full live-clock/CLR-chain/HTTP equality claimed", matched, pending, executed)
	if path := os.Getenv("KELIN_TEST_BBS_SEARCH_DAYS_REPORT"); path != "" {
		raw, err := json.MarshalIndent(map[string]any{"purpose": "independent original days fixed-clock helper plus actual live database-clock root controls", "oracle_raw_sha256": bbsSearchDaysOracleRawSHA256, "procedure_definition_sha256_utf8": bbsSearchFalseProcedureSHA256, "original_case_count": 116, "matched_cases": matched, "pending_cases": pending, "actual_planned_commands": executed, "clock_cast_cases_matched": len(clockReceipts), "new_clock_profile_confirmed": true, "source_row_count": sourceCount, "temporary_row_count": temporaryCount, "source_before_sha256": before, "source_after_sha256": after, "fixture_before_sha256": fixtureBefore, "fixture_after_sha256": fixtureAfter, "same_session_drop_verified": true, "clock_helper_boundary": "validated original 100ns ISO clock truncated to 6 digits before MySQL CAST; only CURRENT_TIMESTAMP expression replaced, no new binding/applicationNow/full BLL or live original clock equality", "clock_receipts": clockReceipts, "live_bracket": live, "receipts": receipts, "original_storage_cast_cases": 15, "storage_write_translation_pending": true}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(fmt.Errorf("days receipt write: %w", err))
		}
	}
}
