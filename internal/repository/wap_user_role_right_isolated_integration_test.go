package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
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

var roleRightIsolatedName = regexp.MustCompile(`^kelin_role_right_verify_[0-9a-f]{32}$`)

const roleRightSeedSQL = "INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`siteRight`) VALUES (1,1000,'role-a','role-a','keep-a',0),(2,1000,'role-b','role-b','keep-b',1),(3,1000,'role-c','role-c','keep-c',7),(4,2000,'role-other','role-other','keep-other',9)"
const roleRightSnapshotSQL = "SELECT `userid`,`siteid`,`siteRight` FROM `user` ORDER BY `userid`"

type roleRightIsolationGuard struct {
	schema, protectedSQL string
	session              uint64
	checks               int
	queries              []string
}

func (g *roleRightIsolationGuard) check(ctx context.Context, conn driver.Conn, query string) error {
	allowed := query == "" || query == bbsUpdateSessionSQL || query == roleRightUpdateQuery || query == roleRightSeedSQL || query == roleRightSnapshotSQL || query == g.protectedSQL || query == "SET SESSION sql_mode=?" || query == "SELECT @@session.sql_mode" || query == "SHOW CREATE TABLE `user`" || query == "SHOW GRANTS" || query == "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='user'" || userVisitWriteDDLProven(query)
	if !roleRightIsolatedName.MatchString(g.schema) || !allowed {
		return errors.New("role fixture outside finite user-only SQL/owned catalog")
	}
	reader, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("role fixture lacks actual driver identity reader")
	}
	rows, err := reader.QueryContext(ctx, smsRegIsolationIdentitySQL, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	values := make([]driver.Value, 5)
	if err := rows.Next(values); err != nil {
		return err
	}
	id, err := strconv.ParseUint(smsRegIsolationDriverText(values[0]), 10, 64)
	if err != nil || id == 0 || smsRegIsolationDriverText(values[1]) != g.schema || smsRegIsolationDriverText(values[2]) != "root@localhost" || smsRegIsolationDriverText(values[3]) != smsRegIsolationUUID || smsRegIsolationDriverText(values[4]) != "13306" || g.session != 0 && g.session != id {
		return errors.New("role actual session/catalog/principal/server/port differs")
	}
	if err := rows.Next(make([]driver.Value, 5)); err != io.EOF {
		return errors.New("role actual identity ambiguous")
	}
	g.session = id
	g.checks++
	if query != "" {
		g.queries = append(g.queries, query)
	}
	return nil
}

func newRoleRightIsolation(t *testing.T, cfg config.MySQL, output, mode string) (*sql.DB, *roleRightIsolationGuard) {
	t.Helper()
	ctx := context.Background()
	admin, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	creator, err := admin.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = creator.Close() })
	// Reuse only the existing SELECT-only pinned creator identity, not SMS cases.
	if err := smsRegIsolationVerifyCreator(ctx, creator, 0); err != nil {
		t.Fatal(err)
	}
	var creatorID uint64
	if err := creator.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&creatorID); err != nil {
		t.Fatal(err)
	}
	var table, ddl string
	if err := creator.QueryRowContext(ctx, "SHOW CREATE TABLE `user`").Scan(&table, &ddl); err != nil || table != "user" || !userVisitWriteDDLProven(ddl) {
		t.Fatal("actual complete user DDL differs", err)
	}
	var columns []string
	for _, match := range regexp.MustCompile("(?m)^  `([^`]+)` ").FindAllStringSubmatch(ddl, -1) {
		if !strings.EqualFold(match[1], "siteRight") {
			columns = append(columns, "`"+match[1]+"`")
		}
	}
	if len(columns) < 65 {
		t.Fatal("incomplete protected-column projection")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_role_right_verify_" + hex.EncodeToString(nonce[:])
	var exists int
	if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("role fixture must be fresh", err)
	}
	ledger := map[string]any{"database": schema, "mode": mode, "creation_attempted": false, "created": false, "ready": false, "drop_confirmed_absent": false, "creator_session": creatorID, "source_ddl_sha256": fmt.Sprintf("%X", sha256.Sum256([]byte(ddl)))}
	save := func() { smsRegIsolationSave(t, filepath.Join(output, schema+"-ledger.json"), ledger) }
	save()
	var db *sql.DB
	t.Cleanup(func() {
		if db != nil {
			_ = db.Close()
		}
		cleanup := func() error {
			if err := smsRegIsolationVerifyCreator(ctx, creator, creatorID); err != nil {
				return err
			}
			if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil {
				return err
			}
			if exists == 0 {
				ledger["drop_confirmed_absent"] = true
				return nil
			}
			if exists != 1 || !roleRightIsolatedName.MatchString(schema) {
				return errors.New("role cleanup ownership differs")
			}
			var unexpected, tables int
			q := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'user' OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)"
			if err := creator.QueryRowContext(ctx, q, schema, schema, schema, schema).Scan(&unexpected); err != nil || unexpected != 0 {
				return errors.New("role cleanup unexpected objects; refusing DROP")
			}
			if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", schema).Scan(&tables); err != nil {
				return err
			}
			if tables == 1 {
				var name, actual string
				if err := creator.QueryRowContext(ctx, "SHOW CREATE TABLE `"+schema+"`.`user`").Scan(&name, &actual); err != nil || name != "user" || !userVisitWriteDDLProven(actual) {
					return errors.New("role cleanup full DDL differs; refusing DROP")
				}
			} else if tables != 0 {
				return errors.New("role cleanup inventory differs")
			}
			if _, err := creator.ExecContext(ctx, "DROP DATABASE `"+schema+"`"); err != nil {
				return err
			}
			if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
				return errors.New("role DROP absence not confirmed")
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
	if err := smsRegIsolationVerifyCreator(ctx, creator, creatorID); err != nil {
		t.Fatal(err)
	}
	if _, err := creator.ExecContext(ctx, "CREATE DATABASE `"+schema+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	ledger["created"] = true
	save()
	cfg.Database = schema
	g := &roleRightIsolationGuard{schema: schema, protectedSQL: "SELECT JSON_ARRAY(" + strings.Join(columns, ",") + ") FROM `user` ORDER BY `userid`"}
	db, err = database.OpenGuardedLegacyCommandPool(cfg, g.check, nil)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.ExecContext(ctx, "SET SESSION sql_mode=?", mode); err != nil {
		t.Fatal(err)
	}
	var actualMode string
	if err := db.QueryRowContext(ctx, "SELECT @@session.sql_mode").Scan(&actualMode); err != nil {
		t.Fatal(err)
	}
	want, actual := strings.Split(mode, ","), strings.Split(actualMode, ",")
	slices.Sort(want)
	slices.Sort(actual)
	if !slices.Equal(want, actual) {
		t.Fatal("role actual SQL mode differs", actualMode)
	}
	if _, err := db.ExecContext(ctx, ddl); err != nil {
		t.Fatal(err)
	}
	ledger["ready"] = true
	ledger["command_session"] = g.session
	ledger["protected_column_count"] = len(columns)
	save()
	return db, g
}

func roleRightIsolationState(t *testing.T, db *sql.DB, g *roleRightIsolationGuard) map[string]any {
	t.Helper()
	rows, err := db.Query(roleRightSnapshotSQL)
	if err != nil {
		t.Fatal(err)
	}
	var rights []any
	var ids, sites []int64
	for rows.Next() {
		var id, site int64
		var right sql.NullInt64
		if err := rows.Scan(&id, &site, &right); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
		sites = append(sites, site)
		if right.Valid {
			rights = append(rights, right.Int64)
		} else {
			rights = append(rights, nil)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if !slices.Equal(ids, []int64{1, 2, 3, 4}) || !slices.Equal(sites, []int64{1000, 1000, 1000, 2000}) {
		t.Fatal("role row inventory/scope changed", ids, sites)
	}
	rows, err = db.Query(g.protectedSQL)
	if err != nil {
		t.Fatal(err)
	}
	var protected []string
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		protected = append(protected, raw)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	var name, ddl string
	if err := db.QueryRow("SHOW CREATE TABLE `user`").Scan(&name, &ddl); err != nil || name != "user" || !userVisitWriteDDLProven(ddl) {
		t.Fatal("role full DDL changed", err)
	}
	return map[string]any{"rights": rights, "protected_rows": protected, "ddl": ddl, "command_session": g.session}
}

func TestWAPUserRoleRightNormalIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_ROLE_RIGHT_ISOLATED") != "owned-role-only" {
		t.Skip("requires separately approved role-only independent MySQL fixture runner")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	output := os.Getenv("KELIN_TEST_ROLE_RIGHT_OUTPUT")
	rel, err := filepath.Rel(filepath.Join(root, ".tools"), output)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		t.Fatal("role output escaped project .tools")
	}
	native, err := os.ReadFile(filepath.Join(root, ".tools", "role-right-native-isolated-2e6144c7611c48b29c1b8fb11efe0ed3", "receipt.json"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(native)) != "A08DDD6ECFB0B2FE01A3A5E24010FE673B0A434965D7D72AC3BE636799E547C8" {
		t.Fatal("closed original role native receipt differs", err)
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_ROLE_RIGHT_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("role fixture config differs", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_ROLE_RIGHT_ROOT_PASSWORD"
	var reports []map[string]any
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			db, g := newRoleRightIsolation(t, cfg.MySQL, output, mode)
			if _, err := db.Exec(roleRightSeedSQL); err != nil {
				t.Fatal(err)
			}
			before := roleRightIsolationState(t, db, g)
			owner := &WAPBLLConnection{CommandDB: db, userVisitWriteFoundRows: true}
			resolves := 0
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return owner, nil }}
			b, err := runtime.NewUserBLL(legacy.TextFromString("saved-role-main"))
			if err != nil {
				t.Fatal(err)
			}
			runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("saved Main DAL refreshed"); return nil, nil }
			var records []map[string]any
			checkState := func() map[string]any {
				t.Helper()
				state := roleRightIsolationState(t, db, g)
				if !slices.Equal(state["protected_rows"].([]string), before["protected_rows"].([]string)) || state["ddl"] != before["ddl"] || state["rights"].([]any)[3] != int64(9) {
					t.Fatal("unrelated columns/allocator/other site changed")
				}
				return state
			}
			for _, tc := range []struct {
				name, raw, site string
				right           any
				count           int64
			}{
				{"non-Boolean-two", "2", "1000", int64(2), 3}, {"noop-matched-all-site", "2", "1000", int64(2), 3}, {"zero-match", "2", "9999", int64(2), 0}, {"nullable-right", "NULL", "1000", nil, 3}, {"minimum-smallint", "-32768", "1000", int64(-32768), 3}, {"maximum-smallint", "32767", "1000", int64(32767), 3}, {"negative-zero", "-0", "1000", int64(0), 3}, {"leading-plus-zeros", "+0001", "1000", int64(1), 3},
			} {
				raw := "update [user] set siteright=" + tc.raw + " where siteid=" + tc.site
				count, err := b.UpdateSQLRoleRight(context.Background(), legacy.TextFromString(raw))
				state := checkState()
				record := map[string]any{"name": tc.name, "sql": raw, "result": count, "state": state}
				records = append(records, record)
				smsRegIsolationSave(t, filepath.Join(output, g.schema+"-case-"+tc.name+".json"), record)
				if err != nil || count != tc.count {
					t.Fatal(tc.name, count, err)
				}
				for _, right := range state["rights"].([]any)[:3] {
					if right != tc.right {
						t.Fatal(tc.name, state["rights"])
					}
				}
			}
			// These native successes/errors do not yet have a complete raw adapter.
			for _, rawValue := range []string{"32768", "-32769", "'not-a-number'", "", "true", "'2'", "1.9"} {
				stateBefore := checkState()
				_, err := b.UpdateSQLRoleRight(context.Background(), legacy.TextFromString("update [user] set siteright="+rawValue+" where siteid=1000"))
				state := checkState()
				if !errors.Is(err, ErrWAPUserRoleRightPending) || !slices.Equal(state["rights"].([]any), stateBefore["rights"].([]any)) {
					t.Fatal("unimplemented raw domain must not fake native success/error", rawValue, err)
				}
			}
			var nativeErrors []map[string]any
			for _, value := range []int64{32768, -32769} {
				stateBefore := checkState()
				_, err := db.Exec(roleRightUpdateQuery, value, int64(1000))
				state := checkState()
				var native *mysql.MySQLError
				if !errors.As(err, &native) || native.Number != 1264 || string(native.SQLState[:]) != "22003" || !slices.Equal(state["rights"].([]any), stateBefore["rights"].([]any)) {
					t.Fatal("native MySQL SMALLINT failure/state differs", err)
				}
				nativeErrors = append(nativeErrors, map[string]any{"value": value, "number": native.Number, "sqlstate": string(native.SQLState[:]), "raw": native.Error(), "state": state, "test_only_bypass_of_pending_planner": true})
			}
			for _, rawValue := range []string{"0", "1"} {
				page, err := auth.NewWAPModifyRightState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("saved-role-main"), nil })
				if err != nil {
					t.Fatal(err)
				}
				page.SiteID, page.UserID = legacy.TextFromString("1000"), legacy.TextFromString("1")
				page.User, page.Site, page.BLL = auth.NewWAPUserModel(), auth.NewWAPUserModel(), b
				if err := page.User.(*auth.WAPUserModel).Set("managerlvl", legacy.TextFromString("00")); err != nil {
					t.Fatal(err)
				}
				if err := page.Site.(*auth.WAPUserModel).Set("siteRight", int64(7)); err != nil {
					t.Fatal(err)
				}
				var events []string
				var actualCount int64
				steps := auth.WAPModifyRightPageSteps{
					IsCheckUserManager: func(id, level, admin, back legacy.Text) error {
						events = append(events, "manager")
						if id.String() != "1" || level.String() != "00" || admin.String() != "" || back.String() != "admin/basesitemodifywml.aspx?siteid=1000" {
							t.Fatal("manager arguments")
						}
						return nil
					},
					CheckFunction: func(fun legacy.Text, id int64) error {
						events = append(events, "function")
						if fun.String() != "rol" || id != 3 {
							t.Fatal("function gate arguments")
						}
						return nil
					},
					RequestValue: func(name legacy.Text) (legacy.Text, error) {
						events = append(events, "request:"+name.String())
						if name.String() == "action" {
							return legacy.TextFromString("gomod"), nil
						}
						if name.String() == "siteright" {
							return legacy.TextFromString(rawValue), nil
						}
						t.Fatal(name)
						return nil, nil
					},
					KLVersion: func() (legacy.Text, error) {
						events = append(events, "version")
						return legacy.TextFromString("1"), nil
					},
					UpdateSQL: func(raw legacy.Text) error {
						events = append(events, "main-write")
						var err error
						actualCount, err = b.UpdateSQLRoleRight(context.Background(), raw)
						return err
					},
					IsPending: func(err error) bool { return errors.Is(err, ErrWAPUserRoleRightPending) },
				}
				if err := auth.LoadWAPModifyRightPage(page, steps); err != nil || page.INFO.String() != "OK" || page.SiteRight.String() != rawValue || actualCount != 3 {
					t.Fatal("real page/writer joint save", err, page.INFO, actualCount)
				}
				if right, err := auth.WAPUserModelAccessors().UserNumber(page.Site, "siteRight"); err != nil || right != 7 {
					t.Fatal("source siteVo unexpectedly refreshed", right, err)
				}
				want := []string{"manager", "function", "request:action", "version", "version", "request:siteright", "main-write"}
				if !slices.Equal(events, want) {
					t.Fatal("page operation order", events)
				}
				state := checkState()
				wantRight, _ := strconv.ParseInt(rawValue, 10, 64)
				for _, right := range state["rights"].([]any)[:3] {
					if right != wantRight {
						t.Fatal(state["rights"])
					}
				}
				records = append(records, map[string]any{"name": "joint-page-" + rawValue, "result": actualCount, "state": state, "events": events, "INFO": page.INFO.String(), "unchanged_siteVo": true, "controlled_manager_function_receivers": true, "authenticated_HTTP_proof": false})
			}
			if resolves != 1 {
				t.Fatal(resolves)
			}
			report := map[string]any{"database": g.schema, "mode": mode, "records": records, "native_errors": nativeErrors, "saved_BLL_DAL": true, "all_site_and_noop_matched": true, "joint_page_0_1": true, "raw_quoted_decimal_and_native_errors_pending": true, "native_SQL220_vs_MySQL1264_mismatch": true, "command_session": g.session, "guard_checks": g.checks, "queries": g.queries, "original_native_cases_replayed": false, "full_HTTP_or_exception_parity": false}
			smsRegIsolationSave(t, filepath.Join(output, g.schema+"-report.json"), report)
			reports = append(reports, report)
		})
	}
	smsRegIsolationSave(t, filepath.Join(output, "normal-report.json"), reports)
}
