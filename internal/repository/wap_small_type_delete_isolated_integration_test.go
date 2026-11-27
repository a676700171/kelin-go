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
	"os"
	"path/filepath"
	"reflect"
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

const smallTypeDeleteIsolationIdentitySQL = "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid,@@port"
const smallTypeDeleteIsolationUUID = "9389647c-d2a4-11f1-92c6-e43a6e12ac2d"
const smallTypeDeleteIsolationSeedSQL = "INSERT INTO `wap2_smalltype` (`id`,`siteid`,`subclassName`,`maker`,`rank`,`systype`,`addtime`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?)"
const smallTypeDeleteIsolationTriggersSQL = "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap2_smalltype'"

var smallTypeDeleteIsolationName = regexp.MustCompile(`^kelin_small_type_delete_verify_[0-9a-f]{32}$`)
var smallTypeDeleteIsolationAllocator = regexp.MustCompile(`\bAUTO_INCREMENT=([0-9]+)\b`)

func smallTypeDeleteIsolationSave(t *testing.T, path string, value any, exclusive bool) {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if exclusive {
		flags = os.O_WRONLY | os.O_CREATE | os.O_EXCL
	}
	f, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := f.Write(append(raw, '\n'))
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatal(writeErr, closeErr)
	}
}

type smallTypeDeleteIsolationCreator struct {
	conn    *sql.Conn
	session uint64
}

func (c *smallTypeDeleteIsolationCreator) verify() error {
	var id uint64
	var catalog, principal, uuid, port string
	if err := c.conn.QueryRowContext(context.Background(), smallTypeDeleteIsolationIdentitySQL).Scan(&id, &catalog, &principal, &uuid, &port); err != nil {
		return err
	}
	if id == 0 || c.session != 0 && c.session != id || catalog != "kelin" || principal != "root@localhost" || uuid != smallTypeDeleteIsolationUUID || port != "13306" {
		return errors.New("Delete creator session/catalog/root/server/port differs")
	}
	c.session = id
	return nil
}

func (c *smallTypeDeleteIsolationCreator) scan(query string, args []any, destinations ...any) error {
	if err := c.verify(); err != nil {
		return err
	}
	return c.conn.QueryRowContext(context.Background(), query, args...).Scan(destinations...)
}

func (c *smallTypeDeleteIsolationCreator) exec(query string) error {
	if err := c.verify(); err != nil {
		return err
	}
	_, err := c.conn.ExecContext(context.Background(), query)
	return err
}

type smallTypeDeleteIsolationGuard struct {
	schema     string
	session    uint64
	checks     int
	queries    []string
	executions []map[string]any
}

func smallTypeDeleteIsolationDriverText(value driver.Value) string {
	if raw, ok := value.([]byte); ok {
		return string(raw)
	}
	return fmt.Sprint(value)
}

func (g *smallTypeDeleteIsolationGuard) check(ctx context.Context, conn driver.Conn, query string) error {
	allowed := query == "" || query == smallTypeDeleteQuery || query == smallTypeDeleteIsolationSeedSQL || query == smallTypeListCandidatesSQL || query == bbsUpdateSessionSQL || query == "SHOW GRANTS" || query == "SHOW CREATE TABLE `wap2_smalltype`" || query == smallTypeDeleteIsolationTriggersSQL || query == "SET SESSION sql_mode=?" || query == "SELECT @@session.sql_mode" || smallTypeListDDLProven(query)
	if !smallTypeDeleteIsolationName.MatchString(g.schema) || !allowed {
		return errors.New("Delete fixture command outside finite SQL/owned catalog")
	}
	reader, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("Delete fixture driver lacks identity reader")
	}
	rows, err := reader.QueryContext(ctx, smallTypeDeleteIsolationIdentitySQL, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	values := make([]driver.Value, 5)
	if err := rows.Next(values); err != nil {
		return err
	}
	id, err := strconv.ParseUint(smallTypeDeleteIsolationDriverText(values[0]), 10, 64)
	if err != nil || id == 0 || g.session != 0 && g.session != id || smallTypeDeleteIsolationDriverText(values[1]) != g.schema || smallTypeDeleteIsolationDriverText(values[2]) != "root@localhost" || smallTypeDeleteIsolationDriverText(values[3]) != smallTypeDeleteIsolationUUID || smallTypeDeleteIsolationDriverText(values[4]) != "13306" {
		return errors.New("Delete command session/catalog/root/server/port differs")
	}
	if err := rows.Next(make([]driver.Value, 5)); err != io.EOF {
		return errors.New("Delete fixture identity is ambiguous")
	}
	g.session = id
	g.checks++
	if query != "" {
		g.queries = append(g.queries, query)
	}
	return nil
}

func (g *smallTypeDeleteIsolationGuard) observe(ctx context.Context, _ driver.Conn, query string, args []driver.NamedValue, result driver.Result, actual error) {
	if query != smallTypeDeleteQuery {
		return
	}
	_, deadlinePresent := ctx.Deadline()
	e := map[string]any{"query": query, "args": args, "error": nil, "deadline_present": deadlinePresent}
	if actual != nil {
		e["error"] = actual.Error()
		var native *mysql.MySQLError
		if errors.As(actual, &native) {
			e["mysql_number"], e["mysql_sqlstate"] = native.Number, string(native.SQLState[:])
		}
	} else if result != nil {
		count, err := result.RowsAffected()
		e["rows_affected"] = count
		if err != nil {
			e["rows_affected_error"] = err.Error()
		}
	}
	g.executions = append(g.executions, e)
}

func newSmallTypeDeleteIsolation(t *testing.T, cfg config.MySQL, output, mode string) (*sql.DB, *smallTypeDeleteIsolationGuard) {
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
	var table, sourceDDL string
	if err := creator.scan("SHOW CREATE TABLE `wap2_smalltype`", nil, &table, &sourceDDL); err != nil || table != "wap2_smalltype" || !smallTypeListDDLProven(sourceDDL) {
		t.Fatal("Delete source complete eight-column mapped DDL differs", err)
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_small_type_delete_verify_" + hex.EncodeToString(nonce[:])
	var exists int
	if err := creator.scan("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", []any{schema}, &exists); err != nil || exists != 0 {
		t.Fatal("Delete owned catalog must be new", err)
	}
	ledger := map[string]any{"database": schema, "mode": mode, "creator_session": creator.session, "creation_attempted": false, "created": false, "ready": false, "drop_confirmed_absent": false, "source_ddl": sourceDDL, "source_ddl_sha256": fmt.Sprintf("%X", sha256.Sum256([]byte(sourceDDL))), "server_uuid": smallTypeDeleteIsolationUUID, "port": 13306, "principal": "root@localhost"}
	save := func() { smallTypeDeleteIsolationSave(t, filepath.Join(output, schema+"-ledger.json"), ledger, false) }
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
			if exists != 1 || ledger["created"] != true || !smallTypeDeleteIsolationName.MatchString(schema) {
				return errors.New("Delete cleanup ownership differs; refusing DROP")
			}
			var unexpected, tables int
			query := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'wap2_smalltype' OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)"
			if err := creator.scan(query, []any{schema, schema, schema, schema}, &unexpected); err != nil || unexpected != 0 {
				return errors.New("Delete cleanup unexpected objects; refusing DROP")
			}
			if err := creator.scan("SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=?", []any{schema}, &tables); err != nil {
				return err
			}
			if tables == 1 {
				var name, ddl string
				if err := creator.scan("SHOW CREATE TABLE `"+schema+"`.`wap2_smalltype`", nil, &name, &ddl); err != nil || name != "wap2_smalltype" || !smallTypeListDDLProven(ddl) {
					return errors.New("Delete cleanup full DDL differs; refusing DROP")
				}
			} else if tables != 0 {
				return errors.New("Delete cleanup table inventory differs; refusing DROP")
			}
			if err := creator.exec("DROP DATABASE `" + schema + "`"); err != nil {
				return err
			}
			if err := creator.scan("SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", []any{schema}, &exists); err != nil || exists != 0 {
				return errors.New("Delete DROP absence not confirmed")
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
	g := &smallTypeDeleteIsolationGuard{schema: schema}
	db, err = database.OpenGuardedLegacyCommandPool(cfg, g.check, g.observe)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err := db.Exec("SET SESSION sql_mode=?", mode); err != nil {
		t.Fatal(err)
	}
	var actualMode string
	if err := db.QueryRow("SELECT @@session.sql_mode").Scan(&actualMode); err != nil {
		t.Fatal(err)
	}
	want, actual := strings.Split(mode, ","), strings.Split(actualMode, ",")
	slices.Sort(want)
	slices.Sort(actual)
	if !slices.Equal(want, actual) {
		t.Fatal("Delete actual SQL mode differs", actualMode)
	}
	if _, err := db.Exec(sourceDDL); err != nil {
		t.Fatal(err)
	}
	ledger["ready"], ledger["command_session"] = true, g.session
	save()
	return db, g
}

type smallTypeDeleteIsolationState struct {
	Rows      [][8]sql.NullString `json:"rows"`
	DDL       string              `json:"ddl"`
	Allocator string              `json:"allocator"`
	Triggers  int                 `json:"triggers"`
}

func readSmallTypeDeleteIsolationState(t *testing.T, db *sql.DB) smallTypeDeleteIsolationState {
	t.Helper()
	s := smallTypeDeleteIsolationState{}
	rows, err := db.Query(smallTypeListCandidatesSQL)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var cells [8]sql.NullString
		dest := make([]any, 8)
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		s.Rows = append(s.Rows, cells)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	var table string
	if err := db.QueryRow("SHOW CREATE TABLE `wap2_smalltype`").Scan(&table, &s.DDL); err != nil || table != "wap2_smalltype" || !smallTypeListDDLProven(s.DDL) {
		t.Fatal("Delete complete eight-column DDL differs", err)
	}
	allocator := smallTypeDeleteIsolationAllocator.FindAllStringSubmatch(s.DDL, -1)
	s.Allocator = "1"
	if len(allocator) == 1 {
		s.Allocator = allocator[0][1]
	} else if len(allocator) > 1 {
		t.Fatal("Delete allocator metadata ambiguous")
	}
	if err := db.QueryRow(smallTypeDeleteIsolationTriggersSQL).Scan(&s.Triggers); err != nil || s.Triggers != 0 {
		t.Fatal("Delete zero-trigger inventory differs", err)
	}
	return s
}

func TestWAPSmallTypeDeleteMySQLIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_SMALL_TYPE_DELETE_ISOLATED") != "owned-classification-delete-only" {
		t.Skip("requires approved fresh classification Delete-only independent runner")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	output := os.Getenv("KELIN_TEST_SMALL_TYPE_DELETE_OUTPUT")
	rel, err := filepath.Rel(filepath.Join(root, ".tools"), output)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		t.Fatal("Delete output escaped project .tools")
	}
	source, err := os.ReadFile(filepath.Join(root, "internal", "repository", "wap_small_type_delete.go"))
	if err != nil || strings.Count(string(source), "context.WithTimeout(ctx, 30*time.Second)") != 1 {
		t.Fatal("Delete current source timeout step differs; elapsed time is not proof", err)
	}
	flag, err := os.ReadFile(filepath.Join(root, "internal", "httpapp", "wap_small_type_del.go"))
	if err != nil || !regexp.MustCompile(`(?m)^const smallTypeDeleteNormalFlowVerified = false\r?$`).Match(flag) {
		t.Fatal("Delete production rollout must remain disabled", err)
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_SMALL_TYPE_DELETE_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("Delete config is not the pinned local development source", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_SMALL_TYPE_DELETE_ROOT_PASSWORD"
	var reports []map[string]any
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			db, g := newSmallTypeDeleteIsolation(t, cfg.MySQL, output, mode)
			state := readSmallTypeDeleteIsolationState(t, db)
			if len(state.Rows) != 0 {
				t.Fatal("Delete copied table is not empty")
			}
			var records, seeds []map[string]any
			snapshot := func() map[string]any {
				return map[string]any{"checks": g.checks, "queries": len(g.queries), "delete_executions": len(g.executions)}
			}
			saveCase := func(name string, result any, actual error, before smallTypeDeleteIsolationState, operation map[string]any, seed bool) {
				record := map[string]any{"name": name, "result": result, "error": nil, "pending": errors.Is(actual, auth.ErrWAPSmallTypeListPending), "before": before, "session": g.session, "operation_before_observation": operation, "observed_before_state_and_assertions": true}
				if actual != nil {
					record["error"] = actual.Error()
					var native *mysql.MySQLError
					if errors.As(actual, &native) {
						record["mysql_number"], record["mysql_sqlstate"] = native.Number, string(native.SQLState[:])
					}
				}
				smallTypeDeleteIsolationSave(t, filepath.Join(output, g.schema+"-return-"+name+".json"), record, true)
				state = readSmallTypeDeleteIsolationState(t, db)
				record["after"] = state
				smallTypeDeleteIsolationSave(t, filepath.Join(output, g.schema+"-case-"+name+".json"), record, true)
				if seed {
					seeds = append(seeds, record)
				} else {
					records = append(records, record)
				}
			}
			types := []string{"card", "CARD", "cArD", "\uff43\uff41\uff52\uff44", "c\uff21r\uff24", "card  ", "card\u3000", "CARD \u3000", " card", "ca rd", "", "identity", "default", "c\u00e1rd", "car\u0111", "card", "\u672a\u77e5", "\u672a\u77e5", "card\n", "x._@?-\u0027", "card", "card", "\uff29\uff24\uff25\uff2e\uff34\uff29\uff34\uff39", "card", "card"}
			ids := []int64{100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 112, 113, 114, 115, 116, 117, 118, 119, 120, 121, 122, -7, 2147483648}
			var seedInputs []map[string]any
			for i, id := range ids {
				site := int64(1000)
				if id == 115 || id == 116 {
					site = 1001
				}
				var date, marker any
				if i%2 == 0 {
					date, marker = "2020-02-03 04:05:06.123", int32(i+1)
				}
				args := []any{id, site, " raw-seed-" + strconv.Itoa(i) + " ", int64(2000 + i), int64(i * 31), types[i], date, marker}
				seedInputs = append(seedInputs, map[string]any{"id": id, "args": args})
			}
			smallTypeDeleteIsolationSave(t, filepath.Join(output, g.schema+"-seed-inputs.json"), seedInputs, true)
			for i, seed := range seedInputs {
				before, pre := state, snapshot()
				args := seed["args"].([]any)
				var expected [8]sql.NullString
				for column, value := range args {
					if value != nil {
						expected[column] = sql.NullString{String: fmt.Sprint(value), Valid: true}
					}
				}
				_, actual := db.Exec(smallTypeDeleteIsolationSeedSQL, args...)
				operation := map[string]any{"before": pre, "after": snapshot(), "expected_inserted_row": expected}
				saveCase("seed-"+strconv.Itoa(i), nil, actual, before, operation, true)
				if actual != nil || len(state.Rows) != i+1 {
					t.Fatal("Delete necessary seed failed", i, actual)
				}
				want := append(slices.Clone(before.Rows), expected)
				slices.SortFunc(want, func(a, b [8]sql.NullString) int {
					x, _ := strconv.ParseInt(a[0].String, 10, 64)
					y, _ := strconv.ParseInt(b[0].String, 10, 64)
					if x < y {
						return -1
					}
					if x > y {
						return 1
					}
					return 0
				})
				if !reflect.DeepEqual(want, state.Rows) || smallTypeDeleteIsolationAllocator.ReplaceAllString(before.DDL, "AUTO_INCREMENT=0") != smallTypeDeleteIsolationAllocator.ReplaceAllString(state.DDL, "AUTO_INCREMENT=0") || state.Triggers != 0 {
					t.Fatal("Delete seed did not add exactly the expected full eight-column row", i)
				}
			}
			resolves := 0
			connection := &WAPBLLConnection{CommandDB: db}
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return connection, nil }}
			b, err := runtime.NewUserBLL(legacy.TextFromString("saved-delete-only"))
			if err != nil {
				t.Fatal(err)
			}
			runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
				return nil, errors.New("Delete must not resolve saved MainBll again")
			}
			unchanged := func(before smallTypeDeleteIsolationState, removed int64, remove bool) {
				want := before.Rows
				if remove {
					want = nil
					for _, row := range before.Rows {
						if row[0].String != strconv.FormatInt(removed, 10) {
							want = append(want, row)
						}
					}
				}
				if !reflect.DeepEqual(want, state.Rows) || before.DDL != state.DDL || before.Allocator != state.Allocator || state.Triggers != 0 {
					t.Fatal("Delete full state/optional columns/allocator differs")
				}
			}
			direct := func(name string, site, id int64, count int64, nativePending bool, raw legacy.Text) {
				before, pre := state, snapshot()
				if raw == nil {
					raw = smallTypeDeleteText(strconv.FormatInt(site, 10), strconv.FormatInt(id, 10))
				}
				got, actual := b.UpdateSQLSmallTypeDelete(context.Background(), raw)
				operation := map[string]any{"before": pre, "after": snapshot(), "original_sql": raw}
				saveCase(name, got, actual, before, operation, false)
				if nativePending {
					var native *mysql.MySQLError
					if !errors.Is(actual, auth.ErrWAPSmallTypeListPending) || !errors.As(actual, &native) || native.Number != 3141 || got != 0 {
						t.Fatal("Delete unknown target did not return actual 3141 wrapped pending", name, got, actual)
					}
				} else if count < 0 {
					if !errors.Is(actual, auth.ErrWAPSmallTypeListPending) || got != 0 || len(g.executions) != pre["delete_executions"] {
						t.Fatal("Delete unproved SQL executed or escaped pending", name, got, actual)
					}
				} else if actual != nil || got != count {
					t.Fatal("Delete actual result differs", name, got, count, actual)
				}
				unchanged(before, id, count == 1)
			}
			for _, id := range ids[:8] {
				direct("equal-card-"+strconv.FormatInt(id, 10), 1000, id, 1, false, nil)
			}
			for _, id := range []int64{108, 109, 110, 111, 112, 113, 114, 119, 122} {
				direct("noncard-"+strconv.FormatInt(id, 10), 1000, id, 0, false, nil)
			}
			direct("other-site-card", 1000, 115, 0, false, nil)
			direct("other-site-unknown", 1000, 116, 0, false, nil)
			direct("unknown-chinese-target", 1000, 117, 0, true, nil)
			direct("unknown-newline-target", 1000, 118, 0, true, nil)
			direct("missing-id-with-unknown-present", 1000, 999999, 0, false, nil)
			// Zero is absent: these unchanged modes treat an INSERT id=0 as auto-allocation.
			direct("signed-id-0", 1000, 0, 0, false, nil)
			for _, id := range []int64{-7, 2147483648} {
				direct("signed-id-"+strconv.FormatInt(id, 10), 1000, id, 1, false, nil)
			}
			direct("wrong-site-known-target", 1001, 121, 0, false, nil)
			direct("wrong-site-unknown-target", 1001, 117, 0, false, nil)
			direct("unproved-sql-whitespace", 1000, 121, -1, false, legacy.TextFromString("delete from wap2_smallType where siteid=1000 and systype='card' and id=121"))
			direct("unproved-sql-plus-literal", 1000, 121, -1, false, smallTypeDeleteText("+1000", "121"))
			for index, action := range []string{"godel", "godel", "godelall"} {
				name := "page-" + action
				if action == "godel" && index == 1 {
					name = "page-godel-repeat-missing"
				}
				s, err := auth.NewWAPSmallTypeDelState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("page-delete-instance"), nil })
				if err != nil {
					t.Fatal(err)
				}
				s.SiteID, s.UserID, s.BLL = legacy.TextFromString(" +001000 "), legacy.TextFromString("0007"), b
				user := auth.NewWAPUserModel()
				user.ManagerLevel = legacy.TextFromString("01")
				s.User = user
				admissions, parses, updates, rowsAffected := 0, 0, 0, int64(-1)
				p := auth.WAPSmallTypeDelPageSteps{WAPSmallTypeListPageSteps: auth.WAPSmallTypeListPageSteps{
					RequestValue: func(key legacy.Text) (legacy.Text, error) {
						if key.String() != "action" {
							return nil, errors.New("Delete Page tried non-action RequestValue")
						}
						return legacy.TextFromString(action), nil
					},
					QueryGet: func(key legacy.Text) (legacy.Text, error) {
						return map[string]legacy.Text{"id": legacy.TextFromString("00120"), "page": legacy.TextFromString("2"), "favtypeid": legacy.TextFromString("7")}[key.String()], nil
					},
					FormGet: func(legacy.Text) (legacy.Text, error) { return nil, nil }, URLDecode: func(v legacy.Text) (legacy.Text, error) { return v, nil }, URLtoWAP: func(v legacy.Text) (legacy.Text, error) { return v, nil },
					IsNumeric: func(legacy.Text) (bool, error) { return true, nil },
					IsCheckUserManager: func(id, level, admin, back legacy.Text) error {
						admissions++
						if id.String() != "0007" || level.String() != "01" || admin == nil || len(admin) != 0 || back.String() != "admin/basesitemodifywml.aspx?siteid= +001000 " {
							return errors.New("controlled Delete admission arguments differ")
						}
						return nil
					},
					ParseInt64: func(v legacy.Text) (int64, error) { parses++; return legacy.ParseCLRInt64ZhCN(v) },
				}, UpdateSQL: func(saved any, raw legacy.Text) error {
					if saved != b {
						return errors.New("controlled Delete saved MainBll differs")
					}
					updates++
					var actual error
					rowsAffected, actual = b.UpdateSQLSmallTypeDelete(context.Background(), raw)
					return actual
				}}
				before, pre := state, snapshot()
				actual := auth.LoadWAPSmallTypeDelPage(s, p)
				post := snapshot()
				result := map[string]any{"INFO": s.INFO.String(), "ERROR": s.ERROR.String(), "admissions": admissions, "parses": parses, "updates": updates, "rows_affected": rowsAffected}
				saveCase(name, result, actual, before, map[string]any{"before": pre, "after": post}, false)
				if actual != nil || s.INFO.String() != "OK" || s.ERROR.String() != "" || admissions != 1 {
					t.Fatal("controlled Delete Page/real saved storage differs", name, actual)
				}
				if action == "godelall" {
					if parses != 0 || updates != 0 || !reflect.DeepEqual(pre, post) {
						t.Fatal("godelall performed parse/SQL/session guard before observation")
					}
					unchanged(before, 120, false)
				} else {
					want := int64(1)
					if name == "page-godel-repeat-missing" {
						want = 0
					}
					if parses != 2 || updates != 1 || rowsAffected != want {
						t.Fatal("godel success/missing INFO=OK or numeric source differs", name, result)
					}
					unchanged(before, 120, want == 1)
				}
			}
			direct("other-site-missing-id-with-unknown-present", 1001, 999999, 0, false, nil)
			if resolves != 1 || len(seeds) != 25 || len(records) != 33 || len(state.Rows) != 14 || len(g.executions) != 30 {
				t.Fatal("Delete fresh seed/case/actual execution/saved owner counts differ", resolves, len(seeds), len(records), len(state.Rows), len(g.executions))
			}
			for _, event := range g.executions {
				if event["deadline_present"] != true {
					t.Fatal("Delete driver execution has no inherited command deadline")
				}
			}
			report := map[string]any{"database": g.schema, "mode": mode, "seeds": seeds, "records": records, "seed_count": 25, "seed_full_eight_columns_verified": true, "case_count": 33, "final_rows": 14, "full_table_columns": 8, "saved_MainBLL_resolves": resolves, "command_session": g.session, "guard_checks": g.checks, "queries": g.queries, "actual_delete_executions": g.executions, "actual_delete_count": len(g.executions), "timeout_source_step_seconds": 30, "timeout_source_sha256": fmt.Sprintf("%X", sha256.Sum256(source)), "elapsed_time_used_as_timeout_proof": false, "optional_columns_and_allocator_unchanged_by_delete": true, "actual_atomic_comparison_verified": true, "actual_3141_pending_target_errors_verified": true, "non_target_unknown_and_missing_id_verified": true, "controlled_godel_real_storage_and_missing_OK_verified": true, "godelall_zero_parse_sql_guard_before_observation_verified": true, "normal_Delete_HTTP_enabled": false, "HTTP_verified": false, "full_native_error_parity": false, "closed_acceptance_replayed": false, "grants": 0, "created_triggers": 0}
			smallTypeDeleteIsolationSave(t, filepath.Join(output, g.schema+"-report.json"), report, true)
			reports = append(reports, report)
		})
	}
	if !t.Failed() {
		smallTypeDeleteIsolationSave(t, filepath.Join(output, "delete-report.json"), reports, true)
	}
}
