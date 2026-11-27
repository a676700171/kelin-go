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

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var smallTypeAddIsolatedName = regexp.MustCompile(`^kelin_small_type_add_verify_[0-9a-f]{32}$`)

const smallTypeAddDefaultSQL = "INSERT INTO `wap2_smalltype` (`siteid`,`subclassName`,`maker`,`systype`) VALUES (?,?,?,?)"
const smallTypeAddSeedSQL = "INSERT INTO `wap2_smalltype` (`id`,`siteid`,`subclassName`,`maker`,`rank`,`systype`,`addtime`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?)"
const smallTypeAddTriggerSQL = "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap2_smalltype'"

type smallTypeAddIsolationGuard struct {
	schema  string
	session uint64
	checks  int
	queries []string
}

func (g *smallTypeAddIsolationGuard) check(ctx context.Context, conn driver.Conn, query string) error {
	allowed := query == "" || query == bbsUpdateSessionSQL || query == smallTypeListCandidatesSQL || query == smallTypeAddSQL || query == smallTypeAddSessionSQL || query == "SELECT LAST_INSERT_ID()" || query == "SHOW GRANTS" || query == smallTypeAddDefaultSQL || query == smallTypeAddSeedSQL || query == smallTypeAddTriggerSQL || query == "SET SESSION sql_mode=?" || query == "SELECT @@session.sql_mode" || query == "SHOW CREATE TABLE `wap2_smalltype`" || smallTypeListDDLProven(query)
	if !smallTypeAddIsolatedName.MatchString(g.schema) || !allowed {
		return errors.New("classification Add fixture outside finite SQL/owned catalog")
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

func newSmallTypeAddIsolation(t *testing.T, cfg config.MySQL, output, mode string) (*sql.DB, *smallTypeAddIsolationGuard) {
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
	schema := "kelin_small_type_add_verify_" + hex.EncodeToString(nonce[:])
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
			if exists != 1 || !smallTypeAddIsolatedName.MatchString(schema) || ledger["created"] != true {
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
	g := &smallTypeAddIsolationGuard{schema: schema}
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

func smallTypeAddIsolationState(t *testing.T, db *sql.DB) ([][8]sql.NullString, string) {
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
	if err := db.QueryRow(smallTypeAddTriggerSQL).Scan(&triggers); err != nil || triggers != 0 {
		t.Fatal("classification trigger inventory differs", err)
	}
	return state, ddl
}

func TestWAPSmallTypeAddMySQLIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_SMALL_TYPE_ADD_ISOLATED") != "owned-classification-add-only" {
		t.Skip("requires approved independent classification Add runner")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	output := os.Getenv("KELIN_TEST_SMALL_TYPE_ADD_OUTPUT")
	rel, err := filepath.Rel(filepath.Join(root, ".tools"), output)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		t.Fatal("Add output escaped project .tools")
	}
	for path, hash := range map[string]string{
		".tools/small-type-native-isolated-7330a7c22f0348f4afe1216ec89c8fc7/receipt.json": "9647CC153BA6B2FE39168A9750124897DD02DED178C64DD78336D7BD1A1F9A18",
		".tools/small-type-write-metadata-e17685c25a5a4d27b97b40afcc037a19/receipt.json":  "2F072D50716E98A0BF01F375DB75AE1C7B6DB4E4902BF55CDDD84BB81FBD3239",
	} {
		raw, err := os.ReadFile(filepath.Join(root, path))
		if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != hash {
			t.Fatal("closed evidence changed; do not replay", path, err)
		}
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_SMALL_TYPE_ADD_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("Add config differs", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_SMALL_TYPE_ADD_ROOT_PASSWORD"
	var reports []map[string]any
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			db, g := newSmallTypeAddIsolation(t, cfg.MySQL, output, mode)
			owner := &WAPBLLConnection{CommandDB: db}
			resolves := 0
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return owner, nil }}
			b, err := runtime.NewSmallTypeBLL(context.Background(), legacy.TextFromString("saved-add"))
			if err != nil {
				t.Fatal(err)
			}
			var records []map[string]any
			saveCase := func(name string, result int32, actual error, before [][8]sql.NullString, ddlBefore string) ([][8]sql.NullString, string) {
				record := map[string]any{"name": name, "result": result, "error": nil, "before": before, "ddl_before": ddlBefore, "session": g.session}
				if actual != nil {
					record["error"] = actual.Error()
					var native *mysql.MySQLError
					if errors.As(actual, &native) {
						record["mysql_number"] = native.Number
						record["mysql_sqlstate"] = string(native.SQLState[:])
					}
				}
				// Persist the actual return/error before post-command state or assertions.
				smsRegIsolationSave(t, filepath.Join(output, g.schema+"-return-"+name+".json"), record)
				after, ddlAfter := smallTypeAddIsolationState(t, db)
				record["after"], record["ddl_after"] = after, ddlAfter
				smsRegIsolationSave(t, filepath.Join(output, g.schema+"-case-"+name+".json"), record)
				records = append(records, record)
				return after, ddlAfter
			}
			before, ddl := smallTypeAddIsolationState(t, db)
			if len(before) != 0 {
				t.Fatal("fresh copied table not empty")
			}
			m := smallTypeAddTestModel()
			id, err := b.Add(m)
			state, ddl := saveCase("raw-five-field", id, err, before, ddl)
			if err != nil || id != 102 || len(state) != 1 || state[0][1].String != "1000" || state[0][2].String != m.SubclassName.String() || state[0][3].String != "2000" || state[0][4].String != "9223372036854775807" || state[0][5].String != "card" || state[0][6].Valid || state[0][7].Valid {
				t.Fatal("actual raw Add/default/signed64 output differs", id, err, state)
			}
			m.SubclassName = legacy.TextFromString(strings.Repeat("x", 198) + "\U0001f600")
			m.Rank = -9223372036854775808
			id, err = b.Add(m)
			before = state
			state, ddl = saveCase("utf16-200", id, err, before, ddl)
			if err != nil || id != 103 || len(state) != 2 || state[1][2].String != m.SubclassName.String() || state[1][4].String != "-9223372036854775808" {
				t.Fatal("actual UTF16 boundary/signed64 Add differs", id, err)
			}
			for _, kind := range []string{"utf16-201-pending", "null-name-pending", "type51-pending"} {
				bad := smallTypeAddTestModel()
				switch kind {
				case "utf16-201-pending":
					bad.SubclassName = legacy.TextFromString(strings.Repeat("x", 199) + "\U0001f600")
				case "null-name-pending":
					bad.SubclassName = nil
				case "type51-pending":
					bad.SysType = legacy.TextFromString(strings.Repeat("x", 51))
				}
				before = state
				oldDDL := ddl
				id, err = b.Add(bad)
				state, ddl = saveCase(kind, id, err, before, ddl)
				if !errors.Is(err, auth.ErrWAPSmallTypeListPending) || !reflect.DeepEqual(state, before) || ddl != oldDDL {
					t.Fatal("unsupported native failure silently wrote", kind, err)
				}
			}
			before = state
			_, err = db.Exec(smallTypeAddDefaultSQL, int64(1000), "default-rank", int64(2000), "card")
			state, ddl = saveCase("schema-default-rank", 0, err, before, ddl)
			if err != nil || len(state) != 3 || state[2][4].String != "0" || state[2][6].Valid || state[2][7].Valid {
				t.Fatal("schema omission/default differs", err, state)
			}
			// Direct owned SQL observes MySQL's native failures separately from
			// the adapter's unsupported SQLServer error/identity domain.
			for _, name := range []string{"native-wide-name", "native-null-name"} {
				var text any = strings.Repeat("x", 201)
				wantNumber := uint16(1406)
				if name == "native-null-name" {
					text = nil
					wantNumber = 1048
				}
				before = state
				_, err = db.Exec(smallTypeAddSQL, int64(1000), text, int64(2000), int64(0), "card")
				state, ddl = saveCase(name, 0, err, before, ddl)
				var native *mysql.MySQLError
				if !errors.As(err, &native) || native.Number != wantNumber || !reflect.DeepEqual(state, before) {
					t.Fatal("actual native MySQL failure/rows differ", name, err)
				}
			}
			// Controlled original Add leaf plus real saved storage/fresh showclass;
			// this is not the original DLL Page_Load or authenticated HTTP.
			s, err := auth.NewWAPSmallTypeListState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("page-add"), nil })
			if err != nil {
				t.Fatal(err)
			}
			s.SiteID, s.UserID = legacy.TextFromString("1000"), legacy.TextFromString("2000")
			p := auth.WAPSmallTypeListPageSteps{RequestValue: func(k legacy.Text) (legacy.Text, error) {
				if k.String() == "subjectname" {
					return legacy.TextFromString(" page raw <&> "), nil
				}
				return legacy.TextFromString("-7"), nil
			}, NewBLL: func(instance legacy.Text) (any, error) {
				return runtime.NewSmallTypeBLL(context.Background(), instance)
			}, Add: func(saved any, m *auth.WAPSmallTypeModel) (int32, error) { return saved.(*WAPSmallTypeBLL).Add(m) }, GetList: func(saved any, size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPSmallTypeList, error) {
				return saved.(*WAPSmallTypeBLL).GetListVo(size, index, where, fields, order, total, direction)
			}}
			before = state
			startResolves := resolves
			err = auth.AddWAPSmallTypeList(s, p)
			state, ddl = saveCase("page-raw-add", 0, err, before, ddl)
			if err != nil || s.INFO.String() != "ADDOK" || resolves-startResolves != 2 || len(state) != 4 || state[3][2].String != " page raw <&> " || state[3][4].String != "-7" || s.List == nil || len(s.List.Rows) != 4 {
				t.Fatal("actual Add/page/list joint differs", err, s.INFO, resolves, state)
			}
			p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
				if k.String() == "subjectname" {
					return legacy.TextFromString("   "), nil
				}
				return legacy.TextFromString("0"), nil
			}
			before = state
			oldDDL := ddl
			startResolves = resolves
			err = auth.AddWAPSmallTypeList(s, p)
			state, ddl = saveCase("page-empty-no-write", 0, err, before, ddl)
			if err != nil || s.INFO.String() != "NULL" || resolves-startResolves != 1 || !reflect.DeepEqual(state, before) || ddl != oldDDL {
				t.Fatal("blank page wrote or changed fresh list flow", err)
			}
			before = state
			_, err = db.Exec(smallTypeAddSeedSQL, int64(2147483647), int64(1000), "owned-high-seed", int64(2000), int64(0), "card", nil, nil)
			state, ddl = saveCase("owned-high-identity-seed", 0, err, before, ddl)
			if err != nil || len(state) != 5 {
				t.Fatal(err)
			}
			m = smallTypeAddTestModel()
			m.Rank = 0
			m.SubclassName = legacy.TextFromString("commits-before-int32-overflow")
			before = state
			id, err = b.Add(m)
			state, ddl = saveCase("committed-scalar-overflow", id, err, before, ddl)
			if !errors.Is(err, legacy.ErrCLROverflow) || len(state) != 6 || state[5][0].String != "2147483648" || state[5][2].String != m.SubclassName.String() {
				t.Fatal("overflow did not retain committed row", err, state)
			}
			if len(records) != 12 || resolves != 4 {
				t.Fatal("Add fixture scope/ownership differs", len(records), resolves)
			}
			report := map[string]any{"database": g.schema, "mode": mode, "records": records, "saved_BLL_DAL": true, "actual_Add_and_controlled_page_list_verified": true, "postcommit_scalar_overflow_row_retained": true, "full_table_columns": 8, "final_rows": len(state), "guard_checks": g.checks, "command_session": g.session, "queries": g.queries, "grants": 0, "created_triggers": 0, "original_native_replayed": false, "HTTP_verified": false, "full_native_exception_or_failed_identity_parity": false}
			smsRegIsolationSave(t, filepath.Join(output, g.schema+"-report.json"), report)
			reports = append(reports, report)
		})
	}
	smsRegIsolationSave(t, filepath.Join(output, "add-report.json"), reports)
}
