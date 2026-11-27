package repository

import (
	"context"
	"crypto/rand"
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

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// The existing pinned driver checks every text/prepared execution. Its random
// name whitelist is reused, but this owned fixture has a purchase-only object set.
func newWAPBookViewPurchaseIsolation(t *testing.T) userVisitTemporary {
	t.Helper()
	if os.Getenv("KELIN_TEST_BBS_PURCHASE_ISOLATED") != "1" {
		t.Skip("requires separately approved owned purchase database fixtures")
	}
	admin := openUserVisitWriteReplay(t)
	before, ddls := visitInsertPersistentSnapshot(t, admin)
	wapChargeBanklogPersistentMissing(t, admin)
	ctx := context.Background()
	conn, err := admin.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var catalog, principal, uuid string
	if err := conn.QueryRowContext(ctx, "SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&catalog, &principal, &uuid); err != nil || catalog != "kelin" || principal != "root@localhost" || uuid == "" {
		t.Fatal("purchase fixture admin identity differs", err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_charge_money_verify_" + hex.EncodeToString(random[:])
	var exists int
	if !wapChargeMoneyIsolationName.MatchString(schema) {
		t.Fatal("purchase random owned name outside pinned whitelist")
	}
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("purchase owned schema not fresh", err)
	}
	owned := false
	var pool *sql.DB
	t.Cleanup(func() {
		if pool != nil {
			pool.Close()
		}
		defer func() {
			after, ddlAfter := visitInsertPersistentSnapshot(t, admin)
			if !slices.Equal(before, after) || !reflect.DeepEqual(ddls, ddlAfter) {
				t.Error("purchase fixture changed persistent complete rows/DDL")
			}
			wapChargeBanklogPersistentMissing(t, admin)
		}()
		if !owned {
			return
		}
		clean, err := admin.Conn(ctx)
		if err != nil {
			t.Error("purchase owned cleanup connection unavailable", err)
			return
		}
		defer clean.Close()
		var databaseName, current, server string
		if err := clean.QueryRowContext(ctx, "SELECT DATABASE(),CURRENT_USER(),@@server_uuid").Scan(&databaseName, &current, &server); err != nil || databaseName != "kelin" || current != principal || server != uuid || !wapChargeMoneyIsolationName.MatchString(schema) {
			t.Error("purchase cleanup identity changed; refusing DROP", err)
			return
		}
		var unrelated int
		query := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME NOT IN('user','fcount','wap_banklog') OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)"
		if err := clean.QueryRowContext(ctx, query, schema, schema, schema, schema).Scan(&unrelated); err != nil || unrelated != 0 {
			t.Error("purchase owned schema gained unrelated objects; refusing DROP", err)
			return
		}
		if _, err := clean.ExecContext(ctx, "DROP DATABASE `"+schema+"`"); err != nil {
			t.Error("purchase owned schema DROP failed", err)
			return
		}
		if err := clean.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
			t.Error("purchase owned schema remains after DROP", err)
			return
		}
		t.Logf("purchase owned schema %s DROP confirmed absent; persistent rows/DDL unchanged", schema)
	})
	if _, err := conn.ExecContext(ctx, "CREATE DATABASE `"+schema+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	owned = true
	conn.Close()
	cfg, err := config.Load(os.Getenv("KELIN_TEST_MYSQL_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("purchase target not configured managed local MySQL", err)
	}
	password, ok := os.LookupEnv("KELIN_TEST_USER_VISIT_PASSWORD")
	if !ok {
		t.Fatal("purchase fixture credential absent")
	}
	cfg.MySQL.Username, cfg.MySQL.Database = "root", schema
	driverConfig := database.LegacyCommandDriverConfig(cfg.MySQL, password)
	driverConfig.ClientFoundRows = true
	inner, err := mysql.NewConnector(driverConfig)
	if err != nil {
		t.Fatal(err)
	}
	pool = sql.OpenDB(&wapChargeMoneyIsolatedConnector{inner: inner, schema: schema, serverUUID: uuid})
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	if err := pool.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	s := userVisitTemporary{db: pool}
	conn, err = pool.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&s.session); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"user", "fcount"} {
		valid := table == "user" && userVisitWriteDDLProven(ddls[table]) || table == "fcount" && fcountVisitWriteDDLProven(ddls[table])
		if !valid || !strings.HasPrefix(ddls[table], "CREATE TABLE `"+table+"` (") {
			t.Fatal("purchase exact source DDL not proven", table)
		}
		if _, err := conn.ExecContext(ctx, ddls[table]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.ExecContext(ctx, wapChargeBanklogCandidateDDL); err != nil {
		t.Fatal(err)
	}
	if err := guardUserVisitWrite(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := guardFcountVisitWrite(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := guardWAPChargeBanklogWrite(ctx, conn); err != nil {
		t.Fatal(err)
	}
	t.Logf("purchase owned schema %s; saved session=%d; exact source user/fcount DDL; original7-column banklog candidate; root existing grants only; text/prepared identity guards", schema, s.session)
	return s
}

func purchaseOriginalUserBaseline(t *testing.T) counterSQLDataset {
	t.Helper()
	data := readWAPChargeMoneyOriginalCases(t)[0].Before
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var clone counterSQLDataset
	if err := json.Unmarshal(raw, &clone); err != nil {
		t.Fatal(err)
	}
	return clone
}

func purchaseSetExpectedMoney(t *testing.T, data *counterSQLDataset, id int64, value string) {
	t.Helper()
	for _, row := range data.Tables[0].Rows {
		if row[0].Number == strconv.FormatInt(id, 10) {
			if value == "NULL" {
				row[17] = counterSQLCell{Kind: "System.DBNull"}
			} else {
				row[17] = counterSQLCell{Kind: "System.Int64", Number: value}
			}
			return
		}
	}
	t.Fatal("expected fixture user absent", id)
}

func purchaseDDLShape(ddl string) string {
	lines := strings.Split(ddl, "\n")
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return strings.Join(lines, "\n")
}

func TestMySQLWAPBookViewPurchaseMoneyOwnedChain(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_PURCHASE_ISOLATED") != "1" {
		t.Skip("requires explicit owned purchase fixture approval")
	}
	for _, noBackslash := range []bool{false, true} {
		for _, scenario := range []string{"whole", "hidden", "flag-no-match", "buyer-no-match", "author-no-match", "buyer-null", "buyer-overflow", "author-overflow", "hidden-negative-comment", "income-pending"} {
			t.Run(fmt.Sprintf("%s/no-backslash=%t", scenario, noBackslash), func(t *testing.T) {
				s := newWAPBookViewPurchaseIsolation(t)
				ctx := context.Background()
				conn := s.acquire(t)
				mode := "STRICT_TRANS_TABLES"
				if noBackslash {
					mode += ",NO_BACKSLASH_ESCAPES"
				}
				if _, err := conn.ExecContext(ctx, "SET SESSION sql_mode=?", mode); err != nil {
					t.Fatal(err)
				}
				conn.Close()
				baseline := purchaseOriginalUserBaseline(t)
				if scenario == "buyer-overflow" {
					purchaseSetExpectedMoney(t, &baseline, 8, "-9223372036854775808")
				}
				if scenario == "author-overflow" {
					purchaseSetExpectedMoney(t, &baseline, 9, "9223372036854775807")
				}
				if scenario == "buyer-null" {
					purchaseSetExpectedMoney(t, &baseline, 8, "NULL")
				}
				wapChargeMoneySeedOriginal(t, s, baseline)
				wapChargeMoneyVerifyOriginal(t, s.db, baseline)
				conn = s.acquire(t)
				for i, row := range []struct {
					ip         string
					site, user int64
				}{{"127.0.0.1", 1000, 8}, {"127.0.0.1 ", 1000, 8}, {"127.0.0.2", 1000, 8}, {"127.0.0.1", 1001, 8}, {"127.0.0.1", 1000, 11}} {
					if _, err := conn.ExecContext(ctx, "INSERT INTO `fcount` (`fid`,`fip`,`fuserid`,`userid`,`SubMoneyFlag`) VALUES(?,?,?,?,?)", i+1, row.ip, row.site, row.user, "before"); err != nil {
						t.Fatal(err)
					}
				}
				var ddlBefore [3]string
				for i, table := range []string{"user", "fcount", "wap_banklog"} {
					var name string
					if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddlBefore[i]); err != nil || name != table {
						t.Fatal(err)
					}
				}
				conn.Close()
				var expectedFcount [][]sql.NullString
				if err := json.Unmarshal(fcountVisitWriteSnapshotAll(t, s.db), &expectedFcount); err != nil {
					t.Fatal(err)
				}
				columnRows, err := s.db.QueryContext(ctx, "SELECT * FROM `fcount` LIMIT 0")
				if err != nil {
					t.Fatal(err)
				}
				columns, err := columnRows.Columns()
				columnRows.Close()
				flagColumn := slices.Index(columns, "SubMoneyFlag")
				if err != nil || flagColumn < 0 || len(expectedFcount) != 5 {
					t.Fatal("complete synthetic fcount baseline absent", err)
				}
				state, err := auth.NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("0"), nil })
				if err != nil {
					t.Fatal(err)
				}
				buyerID, authorID := int64(8), int64(9)
				if scenario == "buyer-no-match" {
					buyerID = 999
				}
				if scenario == "author-no-match" {
					authorID = 999
				}
				state.SiteID, state.UserID, state.ID = legacy.TextFromString("1000"), legacy.TextFromString(strconv.FormatInt(buyerID, 10)), legacy.TextFromString("101")
				state.Book = auth.NewWAPBBSModel()
				state.Book.ID, state.Book.ViewMoney, state.Book.BookPub = 901, 5, legacy.TextFromString(strconv.FormatInt(authorID, 10))
				buyer := auth.NewWAPUserModel()
				buyer.UserID, buyer.Nickname = buyerID, legacy.TextFromString("buyer\\literal")
				if scenario == "income-pending" {
					buyer.Nickname = legacy.TextFromString(strings.Repeat("X", 500))
				}
				bll := wapChargeMoneySavedUserBLL(t, s.db)
				state.User, state.BLL = buyer, bll
				ip := "127.0.0.1"
				if scenario == "flag-no-match" {
					ip = "127.0.0.3"
				}
				price := "05"
				if scenario == "buyer-overflow" || scenario == "author-overflow" {
					price, state.Book.ViewMoney = "1", 1
				}
				if scenario == "hidden-negative-comment" {
					price = "-1"
				}
				first := legacy.TextFromString(fmt.Sprintf("update [fcount] set SubMoneyFlag='BBSNEED101,' where fip='%s' and fuserid=1000 and userid=%d", ip, buyerID))
				completed, resumed := 0, 0
				next := auth.WAPBookViewPurchaseContinuation{
					FirstBLL: bll, FirstSQL: first, Hidden: scenario != "whole", TextPrice: legacy.TextFromString(price),
					CompleteFirst: func(int64) error { completed++; return nil }, Resume: func() error { resumed++; return nil },
				}
				p := auth.WAPBookViewPurchaseSteps{UpdateSQL: func(owner any, sql legacy.Text) (int64, error) {
					if owner != bll {
						t.Fatal("purchase replaced saved BLL")
					}
					return bll.UpdateWAPBookViewPurchaseSQL(ctx, sql)
				}}
				p.Charge.AfterOperation = func(e *auth.WAPBookViewEvent) error {
					if e.Stage == "write-sql" {
						completed++
					}
					return nil
				}
				err = auth.LoadWAPBookViewPurchase(state, nil, nil, next, p)
				wantCompleted, wantLogs := 5, 2
				var wantError bool
				switch scenario {
				case "buyer-overflow":
					wantCompleted, wantLogs, wantError = 1, 0, true
				case "author-overflow":
					wantCompleted, wantLogs, wantError = 2, 0, true
					purchaseSetExpectedMoney(t, &baseline, 8, "8")
				case "income-pending":
					wantCompleted, wantLogs, wantError = 4, 1, true
					purchaseSetExpectedMoney(t, &baseline, 8, "4")
					purchaseSetExpectedMoney(t, &baseline, 9, "-3")
				case "hidden-negative-comment":
					purchaseSetExpectedMoney(t, &baseline, 9, "-9")
				default:
					if scenario != "buyer-no-match" && scenario != "buyer-null" {
						purchaseSetExpectedMoney(t, &baseline, 8, "4")
					}
					if scenario != "author-no-match" {
						purchaseSetExpectedMoney(t, &baseline, 9, "-3")
					}
				}
				if wantError {
					if err == nil || resumed != 0 {
						t.Fatal("partial purchase failure was swallowed", err)
					}
					if scenario == "income-pending" {
						if !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
							t.Fatal("unverified INSERT allocation became source-equivalent error", err)
						}
					} else {
						var overflow *WAPChargeMoneyWriteOverflow
						if !errors.As(err, &overflow) || overflow.SQLNumber() != 8115 {
							t.Fatal("purchase native arithmetic overflow changed", err)
						}
					}
				} else if err != nil || resumed != 1 {
					t.Fatal("purchase supported chain failed", err)
				}
				if completed != wantCompleted {
					t.Fatal("purchase completion count changed", completed, wantCompleted)
				}
				wapChargeMoneyVerifyOriginal(t, s.db, baseline)
				if scenario != "flag-no-match" && scenario != "buyer-no-match" {
					for i := 0; i < 2; i++ {
						expectedFcount[i][flagColumn] = sql.NullString{String: "BBSNEED101,", Valid: true}
					}
				}
				wantFcount, err := json.Marshal(expectedFcount)
				if err != nil || !slices.Equal(wantFcount, fcountVisitWriteSnapshotAll(t, s.db)) {
					t.Fatal("purchase complete fcount fields/partial commit differ", err)
				}
				conn = s.acquire(t)
				defer conn.Close()
				rows, err := conn.QueryContext(ctx, "SELECT fid,fip,fuserid,userid,SubMoneyFlag FROM `fcount` ORDER BY fid")
				if err != nil {
					t.Fatal(err)
				}
				for rows.Next() {
					var id, site, user int64
					var storedIP, flag string
					if err := rows.Scan(&id, &storedIP, &site, &user, &flag); err != nil {
						t.Fatal(err)
					}
					want := "before"
					if id <= 2 && scenario != "flag-no-match" && scenario != "buyer-no-match" {
						want = "BBSNEED101,"
					}
					if flag != want {
						t.Fatal("purchase flag partial commit/duplicate predicate changed", id, flag, want)
					}
				}
				rows.Close()
				var logs int
				if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `wap_banklog`").Scan(&logs); err != nil || logs != wantLogs {
					t.Fatal("purchase independent log commits changed", logs, wantLogs, err)
				}
				if logs > 0 {
					var id, site, user int64
					var remark, amount string
					if err := conn.QueryRowContext(ctx, "SELECT id,siteid,userid,remark,money FROM `wap_banklog` ORDER BY id LIMIT 1").Scan(&id, &site, &user, &remark, &amount); err != nil || id != 1 || site != 1000 || user != buyerID || remark != "\u8d2d\u4e70\u67e5\u770b\u8d34\u5b50ID101" || amount != "-"+func() string {
						if scenario == "whole" {
							return "5"
						}
						return price
					}() {
						t.Fatal("purchase buyer log raw amount/identity changed", id, site, user, remark, amount, err)
					}
				}
				if logs == 2 {
					var id, site, user int64
					var remark, amount string
					var marker sql.NullInt64
					wantPrice := price
					if scenario == "whole" {
						wantPrice = "5"
					}
					wantRemark := buyer.Nickname.String() + fmt.Sprintf("(ID:%d)\u8d2d\u4e70\u4e86\u4f60\u7684\u8d34\u5b50ID101", buyerID)
					if err := conn.QueryRowContext(ctx, "SELECT id,siteid,userid,remark,money,HangBiaoShi FROM `wap_banklog` WHERE id=2").Scan(&id, &site, &user, &remark, &amount, &marker); err != nil || id != 2 || site != 1000 || user != authorID || remark != wantRemark || amount != wantPrice || marker.Valid {
						t.Fatal("purchase author log original sign/text/identity changed", id, site, user, remark, amount, marker, err)
					}
				}
				for i, table := range []string{"user", "fcount", "wap_banklog"} {
					var name, ddl string
					if err := conn.QueryRowContext(ctx, "SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil || name != table || purchaseDDLShape(ddl) != purchaseDDLShape(ddlBefore[i]) {
						t.Fatal("purchase table structure changed", table, err)
					}
				}
				t.Logf("purchase scenario=%s completed=%d logs=%d full66 user columns/wires verified; supported prefix only; no HTTP activation; source fixture SHA=%X", scenario, completed, logs, sha256.Sum256(wapChargeMoneyDatasetBytes(t, baseline)))
			})
		}
	}
}
