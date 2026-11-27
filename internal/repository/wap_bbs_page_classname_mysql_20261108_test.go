package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type bbsClassnameScopeSavedCase struct {
	Scenario    string      `json:"scenario"`
	Mode        string      `json:"mode"`
	Album       int         `json:"album"`
	BadRow      int         `json:"bad_rowid"`
	Count       int         `json:"fixture_row_count"`
	ErrorNumber int         `json:"error_number"`
	Rows        [][]*string `json:"rows"`
}

// Replace only the two physical input tables with statement-local fixtures.
// The old view expressions, planner, window tie census and mapper still run.
func bbsClassnameScopeFixtureSQL(t *testing.T, plan wapBBSListPlan, tc bbsClassnameScopeSavedCase) string {
	t.Helper()
	var rows []string
	for id := 101; id < 101+tc.Count; id++ {
		cid, user, topic := "1", 1000, 0
		if id >= 103 {
			cid = "2"
		}
		if id == 103 {
			user, topic = 1001, 1
		}
		if id == tc.BadRow {
			cid = "10000000000000000"
		}
		rows = append(rows, fmt.Sprintf("SELECT CAST(%d AS SIGNED) AS id,CAST(%s AS SIGNED) AS book_classid,CAST(%d AS SIGNED) AS userid,CAST(%d AS SIGNED) AS topic,CAST(%d AS SIGNED) AS HangBiaoShi", id, cid, user, topic, id))
	}
	var padding []string
	for _, name := range []string{"book_title", "book_author", "book_pub", "book_content", "book_good", "book_top", "book_re", "book_click", "book_date", "sysid", "islock", "isCheck", "reDate", "isVote", "isdown", "sendMoney", "freeMoney", "freeLeftMoney", "freeRule"} {
		padding = append(padding, "NULL AS `"+name+"`")
	}
	from := "FROM `wap_bbs` a LEFT JOIN `class` b"
	if strings.Count(plan.query, from) != 1 {
		t.Fatal("old physical source splice must be unique")
	}
	query := strings.Replace(plan.query, from, "FROM fixture_a a LEFT JOIN fixture_b b", 1)
	return "WITH fixture_raw AS (" + strings.Join(rows, " UNION ALL ") + "),fixture_a AS (SELECT fixture_raw.*," + strings.Join(padding, ",") + " FROM fixture_raw),fixture_b AS (SELECT CAST(1 AS SIGNED) AS classid,CAST('safe' AS CHAR(50)) AS classname UNION ALL SELECT 2,'two' UNION ALL SELECT 10000000000000000,'present') " + query
}

func bbsClassnameSavedCell(t *testing.T, v any) *string {
	t.Helper()
	var text string
	switch value := v.(type) {
	case *auth.WAPCountDBNull:
		return nil
	case *auth.WAPCountInt64:
		text = strconv.FormatInt(value.Value, 10)
	case *auth.WAPCounterInt32:
		text = strconv.FormatInt(int64(value.Value), 10)
	case *auth.WAPCountString:
		bytes := make([]byte, len(value.Value)*2)
		for i, unit := range value.Value {
			bytes[2*i], bytes[2*i+1] = byte(unit), byte(unit>>8)
		}
		text = base64.StdEncoding.EncodeToString(bytes)
	default:
		t.Fatalf("unexpected CLR cell %T", v)
	}
	return &text
}

func TestMySQLBBSPageClassnameAdapterSavedScope20261108(t *testing.T) {
	if os.Getenv("KELIN_DB_CLASSNAME_ADAPTER_READONLY") != "1" {
		t.Skip("explicit read-only adapter integration required")
	}
	raw, err := os.ReadFile(os.Getenv("KELIN_DB_CLASSNAME_SCOPE_MANIFEST"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "333C3FC1A050128392CEA1C41CE876A5F7401D4BD48AB7AF228E39448B20AC90" {
		t.Fatal("saved native scope evidence changed")
	}
	var saved struct {
		Complete bool                         `json:"complete"`
		Cases    []bbsClassnameScopeSavedCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil || !saved.Complete || len(saved.Cases) != 18 {
		t.Fatal("saved scope accounting", err)
	}
	const probe = "kelin_cast_probe_9daa9046a5547666c6ddad5f4d097446"
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd = "root", os.Getenv("KELIN_DB_CLASSNAME_ADAPTER_PASSWORD")
	if cfg.Passwd == "" {
		t.Fatal("missing scoped password")
	}
	cfg.Net, cfg.Addr, cfg.DBName, cfg.Collation = "tcp", "127.0.0.1:13306", probe, "utf8mb4_bin"
	cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 10*time.Second, 20*time.Second, 20*time.Second
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal("open managed MySQL configuration")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var uuid, database string
	if err := conn.QueryRowContext(ctx, "SELECT @@server_uuid,DATABASE()").Scan(&uuid, &database); err != nil || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || database != probe {
		t.Fatal("isolated managed MySQL identity mismatch", err)
	}
	if _, err := conn.ExecContext(ctx, "START TRANSACTION READ ONLY"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := conn.ExecContext(context.Background(), "ROLLBACK"); err != nil {
			t.Error(err)
		}
	}()
	tested := 0
	for _, tc := range saved.Cases {
		if tc.Album != 0 {
			continue
		}
		tested++
		t.Run(tc.Scenario+"/"+tc.Mode, func(t *testing.T) {
			fields, sourceIndexes := "id,book_classid,classname,userid,topic,hangbiaoshi", []int{0, 1, 2, 3, 5, 6}
			if tc.Mode == "only-id" {
				fields, sourceIndexes = "id,hangbiaoshi", []int{0, 1}
			}
			// The native fixture's raw nullable ischeck is not the old view's
			// IFNULL(ischeck,0); omit that column rather than changing business.
			where, total := "", tc.Count
			if tc.Mode == "filtered" {
				var ids []string
				for id := 101; id < 101+tc.Count; id++ {
					if id != tc.BadRow {
						ids = append(ids, strconv.Itoa(id))
					}
				}
				where, total = "id IN ("+strings.Join(ids, ",")+")", total-1
			}
			plan, err := planWAPBBSListPage(WAPBBSPageQuery{Fields: legacy.TextFromString(fields), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString(where), TotalCount: int64(total), PageSize: 2, PageIndex: 2})
			if err != nil {
				t.Fatal(err)
			}
			plan.query = bbsClassnameScopeFixtureSQL(t, plan, tc)
			data, err := queryWAPBBSListDataset(ctx, conn, plan)
			if tc.ErrorNumber != 0 {
				var native *WAPBBSListSQLError
				if !errors.As(err, &native) || native.Number != tc.ErrorNumber || data != nil {
					t.Fatal("saved native error number differs", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			_ = bbsDatasetIDs(t, data)
			actual := data.Tables.Values[0].Rows.Values
			if len(actual) != len(tc.Rows) {
				t.Fatal("saved native row count differs")
			}
			for i, row := range actual {
				if len(row.Cells) != len(plan.columns) {
					t.Fatal("hidden adapter columns leaked")
				}
				var values, expected []*string
				for j, column := range plan.columns {
					values = append(values, bbsClassnameSavedCell(t, row.Cells[column]))
					expected = append(expected, tc.Rows[i][sourceIndexes[j]])
				}
				if !slices.EqualFunc(values, expected, func(a, b *string) bool {
					if a == nil || b == nil {
						return a == b
					}
					return *a == *b
				}) {
					t.Fatal("saved ordered selected values differ", i)
				}
			}
		})
	}
	if tested != 9 {
		t.Fatal("expected nine bbs scope cases", tested)
	}
	t.Log("nine saved bbs scope cases; six-column projection excludes raw nullable ischeck; no native metadata/error-message/state/class claim; statement-local fixtures only")
}
