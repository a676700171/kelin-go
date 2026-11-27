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
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var smallTypeListIsolatedName = regexp.MustCompile(`^kelin_small_type_list_verify_[0-9a-f]{32}$`)

const smallTypeListSeedSQL = "INSERT INTO `wap2_smalltype` (`id`,`siteid`,`subclassName`,`maker`,`rank`,`systype`,`addtime`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?)"
const smallTypeListTriggerSQL = "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap2_smalltype'"

type smallTypeListIsolationGuard struct {
	schema  string
	session uint64
	checks  int
	queries []string
}

func (g *smallTypeListIsolationGuard) check(ctx context.Context, conn driver.Conn, query string) error {
	allowed := query == "" || query == bbsUpdateSessionSQL || query == smallTypeListCandidatesSQL || query == smallTypeListSeedSQL || query == smallTypeListTriggerSQL || query == "SET SESSION sql_mode=?" || query == "SELECT @@session.sql_mode" || query == "SHOW CREATE TABLE `wap2_smalltype`" || smallTypeListDDLProven(query)
	if !smallTypeListIsolatedName.MatchString(g.schema) || !allowed {
		return errors.New("classification list fixture outside finite SQL/owned catalog")
	}
	reader, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("classification fixture lacks actual identity reader")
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
		return errors.New("classification actual session/catalog/principal/server/port differs")
	}
	if err := rows.Next(make([]driver.Value, 5)); err != io.EOF {
		return errors.New("classification identity ambiguous")
	}
	g.session = id
	g.checks++
	if query != "" {
		g.queries = append(g.queries, query)
	}
	return nil
}

func newSmallTypeListIsolation(t *testing.T, cfg config.MySQL, output, mode string) (*sql.DB, *smallTypeListIsolationGuard) {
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
	// Only the existing SELECT-only creator identity is shared with other fixtures.
	if err := smsRegIsolationVerifyCreator(ctx, creator, 0); err != nil {
		t.Fatal(err)
	}
	var creatorID uint64
	if err := creator.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&creatorID); err != nil {
		t.Fatal(err)
	}
	var table, ddl string
	if err := creator.QueryRowContext(ctx, "SHOW CREATE TABLE `wap2_smalltype`").Scan(&table, &ddl); err != nil || table != "wap2_smalltype" || !smallTypeListDDLProven(ddl) {
		t.Fatal("actual complete eight-column classification DDL differs", err)
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_small_type_list_verify_" + hex.EncodeToString(nonce[:])
	var exists int
	if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("classification catalog must be fresh", err)
	}
	ledger := map[string]any{"database": schema, "mode": mode, "creator_session": creatorID, "creation_attempted": false, "created": false, "ready": false, "drop_confirmed_absent": false, "source_ddl_sha256": fmt.Sprintf("%X", sha256.Sum256([]byte(ddl))), "source_ddl": ddl}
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
			if exists != 1 || !smallTypeListIsolatedName.MatchString(schema) || ledger["created"] != true {
				return errors.New("classification cleanup ownership differs; refusing DROP")
			}
			var unexpected, tables int
			q := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'wap2_smalltype' OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)"
			if err := creator.QueryRowContext(ctx, q, schema, schema, schema, schema).Scan(&unexpected); err != nil || unexpected != 0 {
				return errors.New("classification cleanup unexpected objects; refusing DROP")
			}
			if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", schema).Scan(&tables); err != nil {
				return err
			}
			if tables == 1 {
				var name, actual string
				if err := creator.QueryRowContext(ctx, "SHOW CREATE TABLE `"+schema+"`.`wap2_smalltype`").Scan(&name, &actual); err != nil || name != "wap2_smalltype" || !smallTypeListDDLProven(actual) {
					return errors.New("classification cleanup full DDL differs; refusing DROP")
				}
			} else if tables != 0 {
				return errors.New("classification cleanup inventory differs")
			}
			if _, err := creator.ExecContext(ctx, "DROP DATABASE `"+schema+"`"); err != nil {
				return err
			}
			if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
				return errors.New("classification DROP absence not confirmed")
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
	g := &smallTypeListIsolationGuard{schema: schema}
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
		t.Fatal("classification actual SQL mode differs", actualMode)
	}
	if _, err := db.ExecContext(ctx, ddl); err != nil {
		t.Fatal(err)
	}
	ledger["ready"] = true
	ledger["command_session"] = g.session
	save()
	return db, g
}

func smallTypeListIsolationState(t *testing.T, db *sql.DB) ([][8]sql.NullString, string) {
	t.Helper()
	rows, err := db.Query(smallTypeListCandidatesSQL)
	if err != nil {
		t.Fatal(err)
	}
	var state [][8]sql.NullString
	for rows.Next() {
		var cells [8]sql.NullString
		dest := make([]any, 8)
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		state = append(state, cells)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	var table, ddl string
	if err := db.QueryRow("SHOW CREATE TABLE `wap2_smalltype`").Scan(&table, &ddl); err != nil || table != "wap2_smalltype" || !smallTypeListDDLProven(ddl) {
		t.Fatal("classification full DDL changed", err)
	}
	var triggers int
	if err := db.QueryRow(smallTypeListTriggerSQL).Scan(&triggers); err != nil || triggers != 0 {
		t.Fatal("classification trigger inventory differs", err)
	}
	return state, ddl
}

func TestWAPSmallTypeListMySQLIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_SMALL_TYPE_LIST_ISOLATED") != "owned-classification-list-only" {
		t.Skip("requires approved classification-only independent MySQL list runner")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	output := os.Getenv("KELIN_TEST_SMALL_TYPE_LIST_OUTPUT")
	rel, err := filepath.Rel(filepath.Join(root, ".tools"), output)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		t.Fatal("classification output escaped project .tools")
	}
	native, err := os.ReadFile(filepath.Join(root, ".tools", "small-type-native-isolated-7330a7c22f0348f4afe1216ec89c8fc7", "receipt.json"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(native)) != "9647CC153BA6B2FE39168A9750124897DD02DED178C64DD78336D7BD1A1F9A18" {
		t.Fatal("closed original classification native receipt differs", err)
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_SMALL_TYPE_LIST_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("classification config differs", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_SMALL_TYPE_LIST_ROOT_PASSWORD"
	f := loadSmallTypeNativeList(t)
	var reports []map[string]any
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			db, g := newSmallTypeListIsolation(t, cfg.MySQL, output, mode)
			owner := &WAPBLLConnection{CommandDB: db}
			resolves := 0
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return owner, nil }}
			b, err := runtime.NewSmallTypeBLL(context.Background(), legacy.TextFromString("saved-classification-list"))
			if err != nil {
				t.Fatal(err)
			}
			runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
				t.Fatal("saved classification DAL refreshed")
				return nil, nil
			}
			seeded := false
			var before [][8]sql.NullString
			var ddlBefore string
			var records []map[string]any
			for _, c := range f.Cases {
				if c.Name != "empty-list" && !seeded {
					for _, row := range f.Rows {
						values := make([]any, 8)
						for i, name := range smallTypeListColumns {
							values[i] = smallTypeNativeValue(t, row[name])
						}
						if _, err := db.Exec(smallTypeListSeedSQL, values...); err != nil {
							t.Fatal(err)
						}
					}
					seeded = true
					before, ddlBefore = smallTypeListIsolationState(t, db)
					if len(before) != 131 {
						t.Fatal("classification full seed inventory differs")
					}
					for i, row := range f.Rows {
						for j, name := range smallTypeListColumns {
							value := smallTypeNativeValue(t, row[name])
							want := sql.NullString{}
							if value != nil {
								want = sql.NullString{Valid: true, String: fmt.Sprint(value)}
							}
							if before[i][j] != want {
								t.Fatal("classification native full seed differs", i, name, before[i][j], want)
							}
						}
					}
				}
				if c.Exception != nil || c.Name == "empty-list" && seeded {
					t.Fatal("native case order/domain differs")
				}
				size, _ := strconv.ParseInt(c.Arguments[0].Value, 10, 64)
				index, _ := strconv.ParseInt(c.Arguments[1].Value, 10, 64)
				total, _ := strconv.ParseInt(c.Arguments[5].Value, 10, 64)
				direction, _ := strconv.ParseInt(c.Arguments[6].Value, 10, 32)
				list, err := b.GetListVo(size, index, c.Arguments[2].UTF16, c.Arguments[3].UTF16, c.Arguments[4].UTF16, total, int32(direction))
				var result []map[string]smallTypeNativeBox
				if list != nil {
					result = []map[string]smallTypeNativeBox{}
					for _, m := range list.Rows {
						result = append(result, smallTypeNativeSnapshot(m))
					}
				}
				record := map[string]any{"name": c.Name, "result": result, "error": nil, "arguments": c.Arguments, "command_session": g.session}
				if err != nil {
					record["error"] = err.Error()
				}
				smsRegIsolationSave(t, filepath.Join(output, g.schema+"-case-"+c.Name+".json"), record)
				if err != nil || !reflect.DeepEqual(result, c.Result) {
					t.Fatal("actual saved MySQL list differs from original native output", c.Name, err)
				}
				state, ddl := smallTypeListIsolationState(t, db)
				if seeded {
					if !reflect.DeepEqual(state, before) || ddl != ddlBefore {
						t.Fatal("classification list changed full rows/allocator/DDL")
					}
				} else if len(state) != 0 {
					t.Fatal("empty list created rows")
				}
				records = append(records, record)
			}
			if resolves != 1 || !seeded || len(records) != 6 {
				t.Fatal("classification saved owner/case scope differs")
			}
			report := map[string]any{"database": g.schema, "mode": mode, "records": records, "saved_BLL_DAL": true, "full_seed_rows": len(before), "full_rows_and_DDL_unchanged_by_lists": true, "native_list_outputs_equal": true, "command_session": g.session, "guard_checks": g.checks, "queries": g.queries, "explicit_seed_ids_100_230": true, "copied_MySQL_allocator_not_native_fresh_identity": true, "native_cases_replayed": false, "Add_Update_Delete_or_HTTP_verified": false}
			smsRegIsolationSave(t, filepath.Join(output, g.schema+"-report.json"), report)
			reports = append(reports, report)
		})
	}
	smsRegIsolationSave(t, filepath.Join(output, "list-report.json"), reports)
}
