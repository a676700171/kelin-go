package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

type groupBuyFixtureGuard struct {
	schema  string
	session uint64
	allowed map[string]bool
	writes  []map[string]any
}

func (g *groupBuyFixtureGuard) check(ctx context.Context, c driver.Conn, q string) error {
	if !groupBuyOwnedName.MatchString(g.schema) || q != "" && !g.allowed[q] {
		return errors.New("membership fixture command outside reviewed catalog/SQL")
	}
	reader, ok := c.(driver.QueryerContext)
	if !ok {
		return errors.New("identity reader missing")
	}
	r, err := reader.QueryContext(ctx, smallTypeDeleteIsolationIdentitySQL, nil)
	if err != nil {
		return err
	}
	defer r.Close()
	v := make([]driver.Value, 5)
	if err := r.Next(v); err != nil {
		return err
	}
	id, err := strconv.ParseUint(smallTypeDeleteIsolationDriverText(v[0]), 10, 64)
	if err != nil || id == 0 || g.session != 0 && g.session != id || smallTypeDeleteIsolationDriverText(v[1]) != g.schema || smallTypeDeleteIsolationDriverText(v[2]) != "root@localhost" || smallTypeDeleteIsolationDriverText(v[3]) != smallTypeDeleteIsolationUUID || smallTypeDeleteIsolationDriverText(v[4]) != "13306" {
		return errors.New("membership fixture session/server/principal changed")
	}
	if err := r.Next(make([]driver.Value, 5)); err != io.EOF {
		return errors.New("ambiguous identity")
	}
	g.session = id
	return nil
}
func (g *groupBuyFixtureGuard) observe(ctx context.Context, _ driver.Conn, q string, args []driver.NamedValue, result driver.Result, err error) {
	if !strings.HasPrefix(q, "UPDATE ") && !strings.HasPrefix(q, "INSERT INTO `chinabank_wap_order`") {
		return
	}
	_, deadline := ctx.Deadline()
	r := map[string]any{"sql": q, "args": args, "deadline_present": deadline, "error": nil}
	if err != nil {
		r["error"] = err.Error()
	} else if result != nil {
		count, e := result.RowsAffected()
		r["count"] = count
		if e != nil {
			r["count_error"] = e.Error()
		}
	}
	g.writes = append(g.writes, r)
}
func groupBuyFixtureSave(t *testing.T, path string, v any) {
	t.Helper()
	smallTypeDeleteIsolationSave(t, path, v, true)
}

func groupBuyFixtureDDL(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	u := strings.TrimRight(string(raw), "\r\n")
	if !userVisitWriteDDLProven(u) {
		t.Fatal("full user DDL witness changed")
	}
	return map[string]string{"user": smallTypeDeleteIsolationAllocator.ReplaceAllString(u, "AUTO_INCREMENT=1"), "chinabank_wap_order": strings.Replace(wapBookViewPurchaseOrderMappedDDL, "AUTO_INCREMENT=0", "AUTO_INCREMENT=1", 1)}
}
func groupBuyFixtureSeedSQL(p groupBuyFixturePlan) string {
	names := make([]string, len(p.Tables[0].Columns))
	marks := make([]string, len(names))
	for i, c := range p.Tables[0].Columns {
		names[i] = "`" + c.Name + "`"
		marks[i] = "?"
	}
	return "INSERT INTO `user` (" + strings.Join(names, ",") + ") VALUES (" + strings.Join(marks, ",") + ")"
}
func groupBuyFixtureAllowed(p groupBuyFixturePlan, ddl map[string]string) map[string]bool {
	a := map[string]bool{userVisitWriteGuardSessionSQL: true, wapBookViewPurchaseRMBStoredDomainSQL: true, "SHOW GRANTS": true, "SELECT @@session.auto_increment_increment,@@session.auto_increment_offset": true, "SET SESSION sql_mode=?": true, "SELECT @@session.sql_mode": true, "SELECT CURRENT_TIMESTAMP(6)": true, groupBuyFixtureSeedSQL(p): true}
	for table, d := range ddl {
		a[d] = true
		a["DROP TABLE `"+table+"`"] = true
		a["SHOW CREATE TABLE `"+table+"`"] = true
		a["SELECT * FROM `"+table+"` ORDER BY `"+map[string]string{"user": "userid", "chinabank_wap_order": "id"}[table]+"`"] = true
		a["SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='"+table+"'"] = true
	}
	for _, c := range p.Cases {
		for _, s := range []string{c.Update, c.Order} {
			if plan, err := planWAPToGroupBuyWrite(legacy.TextFromString(s)); err == nil {
				a[plan.query] = true
			}
		}
	}
	return a
}

func groupBuyFixtureOpen(t *testing.T, cfg config.MySQL, out, mode string, p groupBuyFixturePlan) (*sql.DB, *groupBuyFixtureGuard) {
	t.Helper()
	admin, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	conn, err := admin.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	creator := &smallTypeDeleteIsolationCreator{conn: conn}
	if err := creator.verify(); err != nil {
		t.Fatal(err)
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_group_buy_mysql_" + hex.EncodeToString(nonce[:])
	var exists int
	if err := creator.scan("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", []any{schema}, &exists); err != nil || exists != 0 {
		t.Fatal("fresh membership schema required", err)
	}
	ledger := map[string]any{"database": schema, "mode": mode, "created": false, "drop_confirmed_absent": false, "server_uuid": smallTypeDeleteIsolationUUID, "principal": "root@localhost", "port": 13306, "creator_session": creator.session}
	save := func() { smallTypeDeleteIsolationSave(t, filepath.Join(out, schema+"-ledger.json"), ledger, false) }
	save()
	var db *sql.DB
	t.Cleanup(func() {
		if db != nil {
			_ = db.Close()
		}
		cleanup := func() error {
			if err := creator.scan("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", []any{schema}, &exists); err != nil {
				return err
			}
			if exists == 0 {
				ledger["drop_confirmed_absent"] = true
				return nil
			}
			if exists != 1 || ledger["created"] != true || !groupBuyOwnedName.MatchString(schema) {
				return errors.New("membership cleanup ownership differs")
			}
			var unexpected int
			q := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME NOT IN ('user','chinabank_wap_order') OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)"
			if err := creator.scan(q, []any{schema, schema, schema, schema}, &unexpected); err != nil || unexpected != 0 {
				return errors.New("unexpected owned objects; refuse DROP")
			}
			for _, table := range []string{"user", "chinabank_wap_order"} {
				var count int
				if err := creator.scan("SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME=?", []any{schema, table}, &count); err != nil {
					return err
				}
				if count == 0 {
					continue
				}
				var name, ddl string
				if err := creator.scan("SHOW CREATE TABLE `"+schema+"`.`"+table+"`", nil, &name, &ddl); err != nil {
					return err
				}
				if name != table || table == "user" && !userVisitWriteDDLProven(ddl) || table == "chinabank_wap_order" && !wapBookViewPurchaseOrderWriteDDLProven(ddl) {
					return errors.New("cleanup full DDL differs")
				}
			}
			if err := creator.exec("DROP DATABASE `" + schema + "`"); err != nil {
				return err
			}
			if err := creator.scan("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", []any{schema}, &exists); err != nil || exists != 0 {
				return errors.New("owned DROP absence unconfirmed")
			}
			ledger["drop_confirmed_absent"] = true
			return nil
		}
		if err := cleanup(); err != nil {
			ledger["cleanup_error"] = err.Error()
			t.Error(err)
		}
		save()
	})
	ledger["creation_attempted"] = true
	save()
	if err := creator.exec("CREATE DATABASE `" + schema + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	ledger["created"] = true
	save()
	cfg.Database = schema
	g := &groupBuyFixtureGuard{schema: schema, allowed: groupBuyFixtureAllowed(p, groupBuyFixtureDDL(t))}
	db, err = database.OpenGuardedLegacyCommandPool(cfg, g.check, g.observe)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	if _, err := db.Exec("SET SESSION sql_mode=?", mode); err != nil {
		t.Fatal(err)
	}
	var actual string
	if err := db.QueryRow("SELECT @@session.sql_mode").Scan(&actual); err != nil {
		t.Fatal(err)
	}
	x, y := strings.Split(mode, ","), strings.Split(actual, ",")
	sort.Strings(x)
	sort.Strings(y)
	if !reflect.DeepEqual(x, y) {
		t.Fatal("fixture mode differs")
	}
	ledger["command_session"] = g.session
	save()
	return db, g
}

type groupBuyMySQLState struct {
	Users, Orders []map[string]*string
	NextID        string
}

func groupBuyFixtureState(t *testing.T, db *sql.DB) groupBuyMySQLState {
	t.Helper()
	s := groupBuyMySQLState{}
	for _, table := range []string{"user", "chinabank_wap_order"} {
		key := "userid"
		if table != "user" {
			key = "id"
		}
		r, err := db.Query("SELECT * FROM `" + table + "` ORDER BY `" + key + "`")
		if err != nil {
			t.Fatal(err)
		}
		cols, err := r.Columns()
		if err != nil {
			t.Fatal(err)
		}
		want := 66
		if table != "user" {
			want = 13
		}
		if len(cols) != want {
			t.Fatal("full column inventory differs")
		}
		var data []map[string]*string
		for r.Next() {
			v := make([]sql.NullString, len(cols))
			dest := make([]any, len(cols))
			for i := range v {
				dest[i] = &v[i]
			}
			if err := r.Scan(dest...); err != nil {
				t.Fatal(err)
			}
			row := map[string]*string{}
			for i, c := range cols {
				if v[i].Valid {
					value := v[i].String
					row[strings.ToLower(c)] = &value
				} else {
					row[strings.ToLower(c)] = nil
				}
			}
			data = append(data, row)
		}
		if err := r.Err(); err != nil {
			t.Fatal(err)
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
		if table == "user" {
			s.Users = data
		} else {
			s.Orders = data
		}
		var name, ddl string
		if err := db.QueryRow("SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil {
			t.Fatal(err)
		}
		if table == "user" && !userVisitWriteDDLProven(ddl) || table != "user" && !wapBookViewPurchaseOrderWriteDDLProven(ddl) {
			t.Fatal("full owned DDL changed")
		}
		if table != "user" {
			matches := smallTypeDeleteIsolationAllocator.FindAllStringSubmatch(ddl, -1)
			s.NextID = "1"
			if len(matches) == 1 {
				s.NextID = matches[0][1]
			} else if len(matches) > 1 {
				t.Fatal("ambiguous allocator")
			}
		}
	}
	return s
}
func groupBuyFixtureClock(t *testing.T, db *sql.DB) time.Time {
	t.Helper()
	var raw string
	if err := db.QueryRow("SELECT CURRENT_TIMESTAMP(6)").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	v, err := time.Parse("2006-01-02 15:04:05.999999", raw)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func groupBuyCompareState(native groupBuyNativeState, actual groupBuyMySQLState) error {
	if err := groupBuyCompareRows(native.Users, actual.Users, false); err != nil {
		return err
	}
	if err := groupBuyCompareRows(native.Orders, actual.Orders, true); err != nil {
		return err
	}
	if len(native.Allocator) != 1 {
		return errors.New("native allocator absent")
	}
	cell := native.Allocator[0]["last_value"]
	next := int64(1)
	if cell != nil {
		n, ok := new(big.Int).SetString(strings.Split(cell.Value, ".")[0], 10)
		if !ok || !n.IsInt64() {
			return errors.New("invalid native identity")
		}
		next = n.Int64() + 1
	}
	if actual.NextID != strconv.FormatInt(next, 10) {
		return errors.New("next identity differs")
	}
	return nil
}

// Explicit opt-in only. The ordinary source gate excludes this test by name;
// full go test skips it before reading credentials or opening any database.
func TestMembershipPurchaseMySQLIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_GROUP_BUY_ISOLATED") != "owned-membership-user-order" {
		t.Skip("requires approved fresh membership user/order MySQL fixture and completed native evidence")
	}
	p := groupBuyLoadPlan(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	out := os.Getenv("KELIN_TEST_GROUP_BUY_OUTPUT")
	rel, err := filepath.Rel(filepath.Join(root, ".tools"), out)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		t.Fatal("fixture output outside project")
	}
	raw, err := os.ReadFile(os.Getenv("KELIN_TEST_GROUP_BUY_NATIVE_RECEIPT"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != os.Getenv("KELIN_TEST_GROUP_BUY_NATIVE_SHA256") {
		t.Fatal("native receipt pin differs", err)
	}
	var native struct {
		Complete        bool
		SourceUnchanged bool `json:"source_unchanged"`
		DropAbsent      bool `json:"drop_absence_verified"`
		Cases           []groupBuyNativeCase
		Grants          int
		SourceDML       int  `json:"source_DML"`
		DevelopmentDML  int  `json:"development_DML"`
		Payment         bool `json:"normal_payment_enabled"`
	}
	if err := json.Unmarshal(raw, &native); err != nil {
		t.Fatal(err)
	}
	if !native.Complete || !native.SourceUnchanged || !native.DropAbsent || native.Payment || native.Grants != 0 || native.SourceDML != 0 || native.DevelopmentDML != 0 || len(native.Cases) != 13 {
		t.Fatal("native receipt not closed")
	}
	for i, c := range native.Cases {
		if c.Name != p.Cases[i].Name {
			t.Fatal("native case order differs")
		}
		if err := groupBuyValidateNativeCase(c, p.Cases[i].Update, p.Cases[i].Order); err != nil {
			t.Fatal(c.Name, err)
		}
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_GROUP_BUY_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("pinned local config differs", err)
	}
	cfg.MySQL.Username = "root"
	cfg.MySQL.PasswordEnv = "KELIN_TEST_GROUP_BUY_ROOT_PASSWORD"
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			db, g := groupBuyFixtureOpen(t, cfg.MySQL, out, mode, p)
			owner := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: database.LegacyCommandUsesMatchedRows(db)}
			resolves := 0
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return owner, nil }}
			b, err := runtime.NewUserBLL(legacy.TextFromString("membership-owned"))
			if err != nil {
				t.Fatal(err)
			}
			runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
				t.Fatal("saved membership provider refreshed")
				return nil, nil
			}
			ddl := groupBuyFixtureDDL(t)
			records := []map[string]any{}
			matched, pending := 0, 0
			for i, c := range p.Cases {
				if i > 0 {
					for _, table := range []string{"chinabank_wap_order", "user"} {
						if _, err := db.Exec("DROP TABLE `" + table + "`"); err != nil {
							t.Fatal(err)
						}
					}
				}
				for _, table := range []string{"user", "chinabank_wap_order"} {
					if _, err := db.Exec(ddl[table]); err != nil {
						t.Fatal(err)
					}
				}
				for _, seed := range p.Seeds {
					args := make([]any, len(p.Tables[0].Columns))
					for j, col := range p.Tables[0].Columns {
						if value := seed[col.Name]; value != nil {
							args[j] = *value
							if col.Type == "datetime" || col.Type == "smalldatetime" {
								args[j] = strings.ReplaceAll(*value, "T", " ")
							}
						}
					}
					if _, err := db.Exec(groupBuyFixtureSeedSQL(p), args...); err != nil {
						t.Fatal(err)
					}
				}
				before := groupBuyFixtureState(t, db)
				if err := groupBuyCompareState(native.Cases[i].Before, before); err != nil {
					t.Fatal(c.Name, "initial native baseline differs", err)
				}
				diverged := false
				var actualErr error
				var stages []map[string]any
				for j, sqlText := range []string{c.Update, c.Order, native.Cases[i].Probe.Returned.SQL} {
					if j == 1 && actualErr != nil {
						continue
					}
					stage := []string{"update", "order", "allocator-probe"}[j]
					n := []*groupBuyNativeStage{native.Cases[i].Update, native.Cases[i].Order, native.Cases[i].Probe}[j]
					clockBefore := groupBuyFixtureClock(t, db)
					writeStart := len(g.writes)
					count, e := b.UpdateSQLToGroupBuyCandidate(context.Background(), legacy.TextFromString(sqlText))
					actualErr = e
					ret := map[string]any{"stage": stage, "sql": sqlText, "count": count, "error": nil, "pending": errors.Is(e, auth.ErrWAPUserVisitDALPending), "actual_driver_executions": append([]map[string]any(nil), g.writes[writeStart:]...), "observed_before_state": true}
					if e != nil {
						ret["error"] = e.Error()
					}
					groupBuyFixtureSave(t, filepath.Join(out, g.schema+"-"+c.Name+"-"+stage+"-return.json"), ret)
					clockAfter := groupBuyFixtureClock(t, db)
					after := groupBuyFixtureState(t, db)
					groupBuyFixtureSave(t, filepath.Join(out, g.schema+"-"+c.Name+"-"+stage+"-observed.json"), map[string]any{"return": ret, "before": before, "after": after, "clock_before": clockBefore, "clock_after": clockAfter})
					for k, row := range before.Orders {
						if k >= len(after.Orders) || !reflect.DeepEqual(row["id"], after.Orders[k]["id"]) || !reflect.DeepEqual(row["addtime"], after.Orders[k]["addtime"]) {
							t.Fatal("previously inserted order/clock changed")
						}
					}
					for k := len(before.Orders); k < len(after.Orders); k++ {
						value := after.Orders[k]["addtime"]
						if value == nil {
							t.Fatal("order server clock missing")
						}
						stamp, err := time.Parse("2006-01-02 15:04:05.999999", *value)
						if err != nil || stamp.Before(clockBefore.Add(-4*time.Millisecond)) || stamp.After(clockAfter.Add(4*time.Millisecond)) || stamp.Nanosecond()%1000000 != 0 || stamp.Nanosecond()/1000000%10 != 0 && stamp.Nanosecond()/1000000%10 != 3 && stamp.Nanosecond()/1000000%10 != 7 {
							t.Fatal("order DATETIME clock/quantization differs", err)
						}
					}
					if errors.Is(e, auth.ErrWAPUserVisitDALPending) {
						expected := map[string]string{"negative-comment": "order", "update-date-range": "update", "zero-row-date-range": "update", "order-truncation": "order", "order-money-overflow": "order", "order-null": "order"}
						if expected[c.Name] != stage {
							t.Fatal("unexpected pending blocked supported fixture", c.Name, stage, e)
						}
					}
					if n == nil || errors.Is(e, auth.ErrWAPUserVisitDALPending) {
						diverged = true
						pending++
					} else if !diverged {
						if groupBuyHasError(n.Returned.Error) {
							var overflow *WAPBookViewPurchaseRMBOverflow
							if !errors.As(e, &overflow) || !groupBuyNativeSQLOverflow(n.Returned.Error) {
								t.Fatal(c.Name, stage, "unmapped native failure", e)
							}
						} else if e != nil || n.Returned.Result == nil || count != *n.Returned.Result {
							t.Fatal(c.Name, stage, "affected count differs", count, e)
						}
						if err := groupBuyCompareState(n.State, after); err != nil {
							t.Fatal(c.Name, stage, err)
						}
						matched++
					}
					if errors.Is(e, auth.ErrWAPUserVisitDALPending) && len(g.writes) == writeStart && !reflect.DeepEqual(before, after) {
						t.Fatal("rejected candidate changed stored state")
					}
					row := map[string]any{"return": ret, "before": before, "after": after, "native_stage": n, "comparison_pending": diverged, "clock_before": clockBefore, "clock_after": clockAfter}
					groupBuyFixtureSave(t, filepath.Join(out, g.schema+"-"+c.Name+"-"+stage+"-state.json"), row)
					stages = append(stages, row)
					before = after
				}
				records = append(records, map[string]any{"name": c.Name, "stages": stages, "full_native_parity": !diverged})
			}
			if resolves != 1 || pending != 6 {
				t.Fatal("saved owner/pending inventory differs", resolves, pending)
			}
			groupBuyFixtureSave(t, filepath.Join(out, g.schema+"-report.json"), map[string]any{"database": g.schema, "mode": mode, "records": records, "case_count": len(records), "matched_stages": matched, "pending_stages": pending, "saved_provider_resolves": resolves, "normal_payment_enabled": false, "whole_migration_complete": false, "native_receipt_sha256": os.Getenv("KELIN_TEST_GROUP_BUY_NATIVE_SHA256")})
		})
	}
}
