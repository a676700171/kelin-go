package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bbsPageOriginalInput struct {
	Table     string  `json:"table"`
	Fields    *string `json:"fields"`
	Order     *string `json:"order_field"`
	Total     string  `json:"total_count"`
	Size      string  `json:"page_size"`
	Index     string  `json:"page_index"`
	Recount   int32   `json:"is_recount"`
	Direction int32   `json:"order_type"`
	Where     *string `json:"where"`
	Stat      *string `json:"stat_field"`
}

type bbsPageOriginalCase struct {
	Name     string               `json:"name"`
	Input    bbsPageOriginalInput `json:"input"`
	Expected struct {
		IDs       []string `json:"ids"`
		Exception *string  `json:"exception"`
		SQLNumber *int     `json:"sql_number"`
	} `json:"expected"`
}

type bbsPageFixtureRow struct {
	ID     string `json:"id"`
	UserID string `json:"userid"`
	Click  string `json:"book_click"`
	Top    int32  `json:"book_top"`
	Date   string `json:"redate"`
	Hang   *int32 `json:"hangbiaoshi"`
}

func bbsOriginalFixture(t *testing.T) ([]bbsPageOriginalCase, []bbsPageFixtureRow) {
	t.Helper()
	raw, err := os.ReadFile("testdata/sql_wap_bbs_page_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []bbsPageOriginalCase `json:"cases"`
		Rows  []bbsPageFixtureRow   `json:"fixture_rows"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 118 || len(fixture.Rows) != 12 {
		t.Fatal("original forum page fixture accounting", err)
	}
	return fixture.Cases, fixture.Rows
}

func bbsOriginalQuery(t *testing.T, input bbsPageOriginalInput) WAPBBSPageQuery {
	t.Helper()
	parse := func(value string) int64 {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	text := func(value *string) legacy.Text {
		if value == nil {
			return nil
		}
		return legacy.TextFromString(*value)
	}
	return WAPBBSPageQuery{Fields: text(input.Fields), OrderField: text(input.Order), Where: text(input.Where), TotalCount: parse(input.Total), PageSize: parse(input.Size), PageIndex: parse(input.Index), OrderType: input.Direction}
}

func bbsSourceWitness(t *testing.T, db *sql.DB) string {
	t.Helper()
	var evidence []any
	for _, table := range []string{"wap_bbs", "class"} {
		rows, err := db.Query("SELECT * FROM `" + table + "`")
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		var encoded []string
		for rows.Next() {
			cells := make([]sql.NullString, len(columns))
			dest := make([]any, len(cells))
			for i := range cells {
				dest[i] = &cells[i]
			}
			if err := rows.Scan(dest...); err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(cells)
			if err != nil {
				t.Fatal(err)
			}
			encoded = append(encoded, string(raw))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
		slices.Sort(encoded)
		var name, ddl string
		if err := db.QueryRow("SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
			t.Fatal(err)
		}
		evidence = append(evidence, []any{name, columns, ddl, encoded})
	}
	raw, err := json.Marshal(evidence)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func bbsDatasetIDs(t *testing.T, dataset *auth.WAPCounterDataset) []string {
	t.Helper()
	if dataset == nil || dataset.Tables == nil || len(dataset.Tables.Values) != 1 || dataset.Tables.Values[0] == nil || dataset.Tables.Values[0].Rows == nil {
		t.Fatal("actual forum DataSet shape")
	}
	var ids []string
	for _, row := range dataset.Tables.Values[0].Rows.Values {
		id, ok := row.Cells["id"].(*auth.WAPCountInt64)
		if !ok || id == nil {
			t.Fatal("boxed actual forum id")
		}
		ids = append(ids, strconv.FormatInt(id.Value, 10))
	}
	return ids
}

func TestMySQLBBSListOriginalTemporaryReplay(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_LIST_FIXTURES") != "1" {
		t.Skip("requires authorized managed MySQL connection-local forum fixtures")
	}
	db := openUserVisitWriteReplay(t)
	var inner driver.Connector
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Raw(func(actual any) error {
		pinned, ok := actual.(*userVisitWritePinnedConn)
		if !ok {
			return errors.New("actual forum fixture connector not pinned")
		}
		inner = pinned.owner.inner
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	witness := sql.OpenDB(inner)
	witness.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = witness.Close() })
	before := bbsSourceWitness(t, witness)
	t.Cleanup(func() {
		if bbsSourceWitness(t, db) != before || bbsSourceWitness(t, witness) != before {
			t.Error("temporary DROP/source witness differs after cleanup")
		} else {
			t.Log("temporary DROP independently confirmed by pinned and independent full source rows/DDL")
		}
	})
	provider := &WAPBLLConnection{CommandDB: db}
	count, err := provider.QueryWAPBBSListCount(context.Background(), legacy.TextFromString("select count(id) FROM wap_bbs where userid=1000"))
	if err != nil || count != 0 {
		t.Fatal("original source scope must remain empty, not seed development data", count, err)
	}
	cases, seed := bbsOriginalFixture(t)
	var sourceReceipts []map[string]any
	for _, tc := range cases {
		if tc.Input.Table != "wap_bbs_view" {
			continue
		}
		data, err := provider.QueryWAPBBSListPage(context.Background(), bbsOriginalQuery(t, tc.Input))
		if err != nil || tc.Expected.Exception != nil || !slices.Equal(bbsDatasetIDs(t, data), tc.Expected.IDs) {
			t.Fatalf("%s original empty source: %v", tc.Name, err)
		}
		list, err := auth.MapWAPBBSList(data)
		if err != nil || list != nil || bbsSourceWitness(t, db) != before || bbsSourceWitness(t, witness) != before {
			t.Fatal("original empty source mapper/null or source witness", tc.Name, err)
		}
		sourceReceipts = append(sourceReceipts, map[string]any{"name": tc.Name, "ids": tc.Expected.IDs, "source_empty": true, "mapper_null": true})
	}
	for _, table := range []string{"class", "wap_bbs"} {
		// MySQL rejects same-name CREATE TEMPORARY ... LIKE (1066).
		// Replay the independently witnessed DDL with only TEMPORARY added.
		var name, ddl string
		prefix := "CREATE TABLE `" + table + "` ("
		if err := witness.QueryRow("SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil || name != table || !strings.HasPrefix(ddl, prefix) {
			t.Fatal("source forum DDL prefix", table, err)
		}
		if _, err := db.Exec(strings.Replace(ddl, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1)); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := db.Exec("DROP TEMPORARY TABLE `" + table + "`"); err != nil {
				t.Errorf("temporary forum table cleanup failed: %v", err)
			}
		})
	}
	if _, err := db.Exec("INSERT INTO `class` (`classid`,`userid`,`childid`,`classname`) VALUES(42,1000,0,'fixture')"); err != nil {
		t.Fatal(err)
	}
	for _, row := range seed {
		var hang any
		if row.Hang != nil {
			hang = *row.Hang
		}
		_, err := db.Exec("INSERT INTO `wap_bbs` (`id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`reDate`,`topic`,`islock`,`isVote`,`sendMoney`,`isdown`,`isCheck`,`HangBiaoShi`,`freeMoney`,`freeLeftMoney`,`freeRule`) VALUES(?,?,42,'fixture','','',0,?,'2020-01-01',0,?,?,0,0,0,0,0,0,?,0,0,'fixture')", row.ID, row.UserID, row.Click, row.Top, strings.ReplaceAll(row.Date, "T", " "), hang)
		if err != nil {
			t.Fatal(err)
		}
	}
	fixtureBefore := bbsSourceWitness(t, db)
	matched, executed, pending := len(sourceReceipts), len(sourceReceipts), 0
	receipts := sourceReceipts
	for _, tc := range cases {
		if tc.Input.Table == "wap_bbs_view" {
			continue
		}
		if tc.Input.Table != "#bbs_page" || tc.Input.Recount != 0 || tc.Input.Stat == nil || *tc.Input.Stat != "" {
			pending++
			receipts = append(receipts, map[string]any{"name": tc.Name, "pending": true, "reason": "procedure diagnostic outside original GetListVo fixed parameter shape"})
			continue
		}
		input := bbsOriginalQuery(t, tc.Input)
		plan, planErr := planWAPBBSListPage(input)
		if errors.Is(planErr, ErrWAPBBSListStoragePending) {
			pending++
			receipts = append(receipts, map[string]any{"name": tc.Name, "pending": true})
			continue
		}
		data, err := provider.QueryWAPBBSListPage(context.Background(), input)
		if planErr == nil {
			executed++
		}
		if errors.Is(err, ErrWAPBBSListStoragePending) {
			if bbsSourceWitness(t, db) != fixtureBefore {
				t.Fatal("a pending forum SELECT changed full temporary rows or DDL")
			}
			pending++
			receipts = append(receipts, map[string]any{"name": tc.Name, "pending": true, "reason": err.Error(), "sql": plan.query})
			continue
		}
		if tc.Expected.SQLNumber != nil {
			var sqlErr *WAPBBSListSQLError
			if !errors.As(err, &sqlErr) || sqlErr.Number != *tc.Expected.SQLNumber {
				t.Fatalf("%s original SQL failure: %v; want %d", tc.Name, err, *tc.Expected.SQLNumber)
			}
		} else if tc.Expected.Exception != nil {
			if *tc.Expected.Exception != "System.OverflowException" || !errors.Is(err, legacy.ErrCLROverflow) {
				t.Fatalf("%s original parameter failure: %v", tc.Name, err)
			}
		} else {
			if err != nil || !slices.Equal(bbsDatasetIDs(t, data), tc.Expected.IDs) {
				t.Fatalf("%s original ids: %v; want %v", tc.Name, err, tc.Expected.IDs)
			}
		}
		if bbsSourceWitness(t, db) != fixtureBefore {
			t.Fatal("a forum SELECT changed full temporary rows or DDL")
		}
		matched++
		receipts = append(receipts, map[string]any{"name": tc.Name, "sql": plan.query, "arguments": plan.args, "ids": tc.Expected.IDs, "sql_number": tc.Expected.SQLNumber, "exception": tc.Expected.Exception})
	}
	count, err = provider.QueryWAPBBSListCount(context.Background(), legacy.TextFromString("select count(id) FROM wap_bbs where ischeck=0 and userid=1000"))
	if err != nil || count != 11 {
		t.Fatal("original count includes pinned rows", count, err)
	}
	b := &WAPBBSListBLL{dal: &wapBBSListDAL{connection: provider}, ctx: context.Background()}
	top, err := b.GetListVoTop(legacy.TextFromString("userid=1000 and book_top=1 or (userid=1000 and book_top=2)"))
	if err != nil || len(top) != 2 || top[0].ID != 10 || top[1].ID != 9 || top[0].ClassName != nil || top[0].ReDate.Ticks != 0 || top[0].HangBiaoShi != 0 {
		t.Fatal("original pinned mapper output/defaults", top, err)
	}
	fields := legacy.TextFromString("book_classid,classname,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,sendMoney,isvote,isdown,hangbiaoshi,freeMoney")
	list, err := b.GetListVo(10, 1, legacy.TextFromString("ischeck=0 and userid=1000"), fields, legacy.TextFromString("id"), 11, 1)
	if err != nil || len(list) != 10 || list[0].ID != 12 || list[0].ClassName.String() != "fixture" || list[0].ReDate.Ticks != 0 || list[0].HangBiaoShi != 0 || list[0].FreeLeftMoney != 0 || list[0].FreeRule != nil {
		t.Fatal("original ordinary mapper output/defaults", list, err)
	}
	if bbsSourceWitness(t, db) != fixtureBefore || bbsSourceWitness(t, witness) != before {
		t.Fatal("forum replay changed source or temporary fixture")
	}
	if matched < 40 || executed < 20 {
		t.Fatal("too little actual native replay", matched, executed, pending)
	}
	t.Logf("forum native page: %d matched original cases, %d actual MySQL SELECTs, %d explicit unsupported diagnostic/SQL boundaries; count/top/page mappers passed; full source and fixture unchanged", matched, executed, pending)
	if path := os.Getenv("KELIN_TEST_BBS_LIST_REPORT"); path != "" {
		raw, err := json.MarshalIndent(map[string]any{"purpose": "connection-local forum DAL replay; not original HTTP equivalence", "source_before_sha256": before, "source_after_sha256": bbsSourceWitness(t, witness), "matched_cases": matched, "actual_page_selects": executed, "pending_cases": pending, "page_receipts": receipts, "count": count, "top_ids": []int64{top[0].ID, top[1].ID}, "list_count": len(list)}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(fmt.Errorf("forum receipt write: %w", err))
		}
	}
}
