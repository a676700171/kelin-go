package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Explicit, read-only verification against the already restored work copy.
// No fixtures, schema changes, HTTP requests or SQL Server startup are involved.
func TestBBSReRestoredReadOnly(t *testing.T) {
	if os.Getenv("KELIN_RE_READONLY") != "1" {
		t.Skip("explicit restored-work read-only check not requested")
	}
	password := os.Getenv("KELIN_STAGE_ACTOR_PASSWORD")
	if password == "" {
		t.Fatal("restored actor credential not supplied")
	}
	const database = "kelin_runtime_work_a996309d38784182af838919cb9d3ae6"
	const user = "kelin_actor_a996309d38784182"
	config := mysql.NewConfig()
	config.Net, config.Addr, config.User, config.Passwd, config.DBName = "tcp", "127.0.0.1:13306", user, password, database
	config.Params = map[string]string{"charset": "utf8mb4"}
	db, err := sql.Open("mysql", config.FormatDSN())
	if err != nil {
		t.Fatal("open restored actor configuration failed")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var actualDB, actualUser string
	if err := conn.QueryRowContext(ctx, "SELECT DATABASE(),CURRENT_USER()").Scan(&actualDB, &actualUser); err != nil || actualDB != database || actualUser != user+"@127.0.0.1" {
		t.Fatal("restored database/actor identity mismatch", err)
	}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for name, wantType := range map[string]string{"book_img": "varchar", "MarkSixBetID": "bigint", "MarkSixWin": "int", "suport": "bigint", "oppose": "bigint"} {
		var typ string
		if err := tx.QueryRowContext(ctx, "SELECT DATA_TYPE FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbs' AND COLUMN_NAME=?", name).Scan(&typ); err != nil || typ != wantType {
			t.Fatal("restored reply-list field type mismatch", name, typ, err)
		}
	}
	for _, classID := range []int64{0, 879} {
		where := "ischeck=0 and userid=1000"
		if classID != 0 {
			where += fmt.Sprintf(" and book_classid in (select classid from [class] where childid=%d union select %d)", classID, classID)
		}
		var total int64
		plainWhere := strings.ReplaceAll(strings.ReplaceAll(where, "[class]", "`class`"), "ischeck", "`ischeck`")
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(id) FROM wap_bbs WHERE "+plainWhere).Scan(&total); err != nil {
			t.Fatal(err)
		}
		columns := strings.Split(strings.ToLower(WAPBBSReColumns), ",")
		candidates, err := readWAPBBSRePhysicalRows(ctx, tx, "SELECT "+WAPBBSReColumns+" FROM wap_bbs_view WHERE "+plainWhere, columns)
		if err != nil {
			t.Fatal("complete physical candidates", err)
		}
		for _, page := range []int64{1, 2} {
			input := WAPBBSPageQuery{Fields: legacy.TextFromString(WAPBBSReColumns), OrderField: legacy.TextFromString("book_re"), Where: legacy.TextFromString(where), TotalCount: total, PageSize: 10, PageIndex: page, OrderType: 1}
			if total == 0 {
				input.PageIndex = 0
			} else if page > (total+9)/10 {
				continue
			}
			plan, err := planWAPBBSRePage(input)
			if err != nil {
				t.Fatal(err)
			}
			data, err := queryWAPBBSListDataset(ctx, conn, plan)
			if err != nil {
				t.Fatal("restored re adapter", classID, page, err)
			}
			got, err := auth.MapWAPBBSReList(data)
			if err != nil {
				t.Fatal(err)
			}
			// Independent physical restored view and literal three-TOP translation.
			query := fmt.Sprintf("SELECT * FROM (SELECT * FROM (SELECT %s FROM wap_bbs_view WHERE %s ORDER BY book_re DESC,hangbiaoshi ASC LIMIT %d) first_rows ORDER BY book_re ASC,hangbiaoshi DESC LIMIT %d) last_rows ORDER BY book_re DESC,hangbiaoshi ASC", WAPBBSReColumns, plainWhere, plan.classPage.first, plan.classPage.last)
			expectedRows, err := readWAPBBSRePhysicalRows(ctx, tx, query, plan.columns)
			if err != nil {
				t.Fatal(err)
			}
			// Same two-key sequence, but any tied row may fill that position.
			// Validate all 24 raw cells and multiplicity against the full snapshot,
			// including hangbiaoshi which the page model does not assign.
			matched, err := matchWAPBBSReTiedPage(data.Tables.Values[0].Rows.Values, expectedRows, candidates)
			if err != nil {
				t.Fatal("approved tied-order comparison", classID, page, err)
			}
			want, err := auth.MapWAPBBSReList(auth.NewWAPCounterDataset(matched))
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("full 24-field restored view/list difference", classID, page, err)
			}
			var ids []int64
			for _, row := range got {
				ids = append(ids, row.ID)
			}
			t.Logf("class=%d total=%d page=%d matched=%d ids=%v", classID, total, input.PageIndex, len(got), ids)
		}
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	t.Log("read-only restored-work snapshot rolled back")
}

func readWAPBBSRePhysicalRows(ctx context.Context, tx *sql.Tx, query string, columns []string) ([]*auth.WAPCounterRow, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if len(names) != len(columns) || len(columns) != 24 {
		return nil, fmt.Errorf("physical re projection width differs")
	}
	for i := range names {
		if !strings.EqualFold(names[i], columns[i]) {
			return nil, fmt.Errorf("physical re column %d differs", i)
		}
	}
	var result []*auth.WAPCounterRow
	for rows.Next() {
		cells, err := bbsPubScanRow(rows, len(columns))
		if err != nil {
			return nil, err
		}
		row := &auth.WAPCounterRow{Cells: map[string]any{}}
		for i, name := range columns {
			row.Cells[name], err = bbsReCell(name, cells[i])
			if err != nil {
				return nil, err
			}
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, rows.Close()
}

func matchWAPBBSReTiedPage(actual, keyOrder, candidates []*auth.WAPCounterRow) ([]*auth.WAPCounterRow, error) {
	if len(actual) != len(keyOrder) {
		return nil, fmt.Errorf("page row count differs")
	}
	used := make([]bool, len(candidates))
	var matched []*auth.WAPCounterRow
	for i, row := range actual {
		if row == nil || keyOrder[i] == nil {
			return nil, fmt.Errorf("null page row %d", i)
		}
		for _, key := range []string{"book_re", "hangbiaoshi"} {
			a, aOK := row.Cells[key]
			b, bOK := keyOrder[i].Cells[key]
			if !aOK || !bOK || !reflect.DeepEqual(a, b) {
				return nil, fmt.Errorf("ordered key %s differs at row %d", key, i)
			}
		}
		found := -1
		for j, candidate := range candidates {
			if !used[j] && reflect.DeepEqual(row, candidate) {
				found = j
				break
			}
		}
		if found < 0 {
			return nil, fmt.Errorf("complete physical row or multiplicity differs at row %d", i)
		}
		used[found] = true
		matched = append(matched, candidates[found])
	}
	return matched, nil
}
