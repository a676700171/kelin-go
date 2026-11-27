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

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var smallTypeModIsolatedName = regexp.MustCompile(`^kelin_small_type_mod_verify_[0-9a-f]{32}$`)

const smallTypeModSeedSQL = "INSERT INTO `wap2_smalltype` (`id`,`siteid`,`subclassName`,`maker`,`rank`,`systype`,`addtime`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?)"
const smallTypeModTriggerSQL = "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap2_smalltype'"

type smallTypeModIsolationGuard struct {
	schema  string
	session uint64
	checks  int
	queries []string
}

func (g *smallTypeModIsolationGuard) check(ctx context.Context, conn driver.Conn, query string) error {
	allowed := query == "" || query == bbsUpdateSessionSQL || query == smallTypeListCandidatesSQL || query == smallTypeGetModelSQL || query == smallTypeUpdateSQL || query == "SHOW GRANTS" || query == smallTypeModSeedSQL || query == smallTypeModTriggerSQL || query == "SET SESSION sql_mode=?" || query == "SELECT @@session.sql_mode" || query == "SHOW CREATE TABLE `wap2_smalltype`" || smallTypeListDDLProven(query)
	if !smallTypeModIsolatedName.MatchString(g.schema) || !allowed {
		return errors.New("classification GetModel/Update fixture outside finite SQL/owned catalog")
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

func newSmallTypeModIsolation(t *testing.T, cfg config.MySQL, output, mode string) (*sql.DB, *smallTypeModIsolationGuard) {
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
	schema := "kelin_small_type_mod_verify_" + hex.EncodeToString(nonce[:])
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
			if exists != 1 || !smallTypeModIsolatedName.MatchString(schema) || ledger["created"] != true {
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
	g := &smallTypeModIsolationGuard{schema: schema}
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

func smallTypeModIsolationState(t *testing.T, db *sql.DB) ([][8]sql.NullString, string) {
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
	if err := db.QueryRow(smallTypeModTriggerSQL).Scan(&triggers); err != nil || triggers != 0 {
		t.Fatal("classification trigger inventory differs", err)
	}
	return state, ddl
}

func TestWAPSmallTypeModMySQLIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_SMALL_TYPE_MOD_ISOLATED") != "owned-classification-mod-only" {
		t.Skip("requires approved independent classification GetModel/Update runner")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	output := os.Getenv("KELIN_TEST_SMALL_TYPE_MOD_OUTPUT")
	rel, err := filepath.Rel(filepath.Join(root, ".tools"), output)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		t.Fatal("Mod output escaped project .tools")
	}
	baselinePath := os.Getenv("KELIN_TEST_SMALL_TYPE_MOD_DELTA")
	if baselinePath != filepath.Join(root, ".tools", "small-type-mod-mysql-isolated-7f60b938f32141d2a1388614eda81d06", "continuation-baseline.json") {
		t.Fatal("Initial successful commands must not be replayed; pinned unfinished-only baseline required")
	}
	raw, err := os.ReadFile(baselinePath)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "28250C13A555FB73935C487C79191BA054432C2B4121B6F806A901084A2445EF" {
		t.Fatal("Pinned initial failure/absence/protection baseline differs", err)
	}
	var baseline struct {
		Complete     bool
		OriginalExit int                                             `json:"original_terminal_exit"`
		StateFiles   []struct{ Mode, Path, SHA256, Database string } `json:"state_files"`
	}
	if err := json.Unmarshal(raw, &baseline); err != nil || !baseline.Complete || baseline.OriginalExit != 1 || len(baseline.StateFiles) != 2 {
		t.Fatal("Invalid initial evidence", err)
	}
	for _, f := range baseline.StateFiles {
		if !smallTypeModIsolatedName.MatchString(f.Database) || f.Path != filepath.Join(filepath.Dir(baselinePath), f.Database+"-case-nil-model-before-open.json") {
			t.Fatal("Initial state escaped fixed owned scope")
		}
		data, err := os.ReadFile(f.Path)
		if err != nil || fmt.Sprintf("%X", sha256.Sum256(data)) != f.SHA256 {
			t.Fatal("Closed initial state differs", err)
		}
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_SMALL_TYPE_MOD_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("Mod config differs", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_SMALL_TYPE_MOD_ROOT_PASSWORD"
	var reports []map[string]any
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			var prior [][8]sql.NullString
			for _, f := range baseline.StateFiles {
				if f.Mode != mode {
					continue
				}
				data, err := os.ReadFile(f.Path)
				if err != nil {
					t.Fatal(err)
				}
				var captured struct {
					After [][8]sql.NullString
					Error string
				}
				if err := json.Unmarshal(data, &captured); err != nil || captured.Error != legacy.ErrCLRNullString.Error() {
					t.Fatal("Initial raw nil outcome differs", err)
				}
				prior = captured.After
			}
			if len(prior) != 3 {
				t.Fatal("Three necessary continuation seed rows required")
			}
			db, g := newSmallTypeModIsolation(t, cfg.MySQL, output, mode)
			resolves := 0
			owner := &WAPBLLConnection{CommandDB: db}
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return owner, nil }}
			b, err := runtime.NewSmallTypeBLL(context.Background(), legacy.TextFromString("saved-mod-delta"))
			if err != nil {
				t.Fatal(err)
			}
			var records []map[string]any
			saveCase := func(name string, result any, actual error, before [][8]sql.NullString, ddlBefore string) ([][8]sql.NullString, string) {
				record := map[string]any{"name": name, "result": result, "error": nil, "before": before, "ddl_before": ddlBefore, "session": g.session}
				if actual != nil {
					record["error"] = actual.Error()
				}
				smsRegIsolationSave(t, filepath.Join(output, g.schema+"-return-"+name+".json"), record)
				after, ddlAfter := smallTypeModIsolationState(t, db)
				record["after"], record["ddl_after"] = after, ddlAfter
				smsRegIsolationSave(t, filepath.Join(output, g.schema+"-case-"+name+".json"), record)
				records = append(records, record)
				return after, ddlAfter
			}
			state, ddl := smallTypeModIsolationState(t, db)
			if len(state) != 0 {
				t.Fatal("Fresh continuation table not empty")
			}
			// Necessary owned seed state comes from already-saved initial rows;
			// none of the successful original GetModel/Update cases is replayed.
			for _, row := range prior {
				args := make([]any, 8)
				for i, cell := range row {
					if cell.Valid {
						args[i] = cell.String
					}
				}
				before := state
				_, err := db.Exec(smallTypeModSeedSQL, args...)
				state, ddl = saveCase("delta-seed-"+row[0].String, nil, err, before, ddl)
				if err != nil {
					t.Fatal("Necessary continuation seed failed", err)
				}
			}
			if !reflect.DeepEqual(prior, state) {
				t.Fatal("Continuation seed differs from saved initial full rows")
			}
			unchanged := func(before [][8]sql.NullString, oldDDL string) {
				if !reflect.DeepEqual(before, state) || oldDDL != ddl {
					t.Fatal("Read/no-op/pending changed full rows or DDL/allocator")
				}
			}
			before, oldDDL := state, ddl
			checks := g.checks
			err = b.Update(nil)
			afterCommandChecks := g.checks
			state, ddl = saveCase("nil-model-before-open", map[string]any{"guard_before": checks, "guard_after_command": afterCommandChecks}, err, before, oldDDL)
			if !errors.Is(err, legacy.ErrCLRNullString) || afterCommandChecks != checks {
				t.Fatal("Nil model opened any guarded connection before return", err, checks, afterCommandChecks)
			}
			unchanged(before, oldDDL)
			for _, name := range []string{"page-nonnumeric-keep-rank", "page-numeric-raw", "page-empty-no-write"} {
				s, err := auth.NewWAPSmallTypeModState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("page-mod"), nil })
				if err != nil {
					t.Fatal(err)
				}
				s.SiteID, s.UserID = legacy.TextFromString("1001"), legacy.TextFromString("9876")
				raw, order := legacy.TextFromString(" page raw ' \\ <&> "), legacy.TextFromString("not numeric")
				if name == "page-numeric-raw" {
					order = legacy.TextFromString("-7")
				} else if name == "page-empty-no-write" {
					raw = legacy.TextFromString(" \t ")
				}
				loads, updates := 0, 0
				p := auth.WAPSmallTypeModPageSteps{WAPSmallTypeListPageSteps: auth.WAPSmallTypeListPageSteps{
					RequestValue: func(k legacy.Text) (legacy.Text, error) {
						switch k.String() {
						case "action":
							return legacy.TextFromString("gomod"), nil
						case "id":
							return legacy.TextFromString("103"), nil
						case "subjectname":
							return raw, nil
						case "ordernum":
							return order, nil
						}
						return nil, errors.New("unexpected Mod request field")
					},
					QueryGet:           func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil },
					FormGet:            func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil },
					URLDecode:          func(v legacy.Text) (legacy.Text, error) { return v, nil },
					URLtoWAP:           func(v legacy.Text) (legacy.Text, error) { return v, nil },
					UserText:           func(any, string) (legacy.Text, error) { return legacy.TextFromString("9"), nil },
					IsCheckUserManager: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error { return nil },
					NewBLL:             func(v legacy.Text) (any, error) { return runtime.NewSmallTypeBLL(context.Background(), v) },
				},
					GetModel: func(saved any, id int64) (*auth.WAPSmallTypeModel, error) {
						loads++
						return saved.(*WAPSmallTypeBLL).GetModel(id)
					},
					Update: func(saved any, m *auth.WAPSmallTypeModel) error {
						updates++
						return saved.(*WAPSmallTypeBLL).Update(m)
					},
					End: func() error { return errors.New("unexpected site mismatch") },
				}
				before, oldDDL = state, ddl
				err = auth.LoadWAPSmallTypeModPage(s, p)
				result := map[string]any{"INFO": s.INFO.String(), "model": s.BookVo, "loaded": loads, "updated": updates}
				state, ddl = saveCase(name, result, err, before, oldDDL)
				if err != nil || loads != 1 || s.BookVo == nil || s.BookVo.Maker != 2999 || s.BookVo.SysType.String() != "identity" || ddl != oldDDL {
					t.Fatal("controlled Mod/saved storage/loaded fields differs", name, err)
				}
				if name == "page-empty-no-write" {
					if s.INFO.String() != "NULL" || updates != 0 {
						t.Fatal("blank Mod wrote or reported success")
					}
					unchanged(before, oldDDL)
				} else {
					wantRank := "9223372036854775807"
					if name == "page-numeric-raw" {
						wantRank = "-7"
					}
					if s.INFO.String() != "MODOK" || updates != 1 || state[1][2].String != raw.String() || state[1][4].String != wantRank || state[1][6] != before[1][6] || state[1][7] != before[1][7] {
						t.Fatal("controlled Mod raw/nonnumeric/numeric save differs", name)
					}
				}
			}
			if resolves != 4 || len(records) != 7 || len(state) != 3 {
				t.Fatal("Saved owner/unfinished-only case count differs", resolves, len(records))
			}
			report := map[string]any{"database": g.schema, "mode": mode, "records": records, "final_rows": len(state), "full_table_columns": 8, "saved_BLL_DAL": true, "actual_GetModel_Update_verified": true, "controlled_Mod_page_and_real_saved_storage_verified": true, "optional_columns_and_allocator_unchanged_by_update": true, "nil_guard_checked_before_observation": true, "initial_successful_commands_replayed": false, "baseline_sha256": "28250C13A555FB73935C487C79191BA054432C2B4121B6F806A901084A2445EF", "command_session": g.session, "guard_checks": g.checks, "queries": g.queries, "HTTP_verified": false, "full_native_error_parity": false, "closed_Add_or_native_replayed": false, "grants": 0, "created_triggers": 0}
			smsRegIsolationSave(t, filepath.Join(output, g.schema+"-report.json"), report)
			reports = append(reports, report)
		})
	}
	smsRegIsolationSave(t, filepath.Join(output, "mod-report.json"), reports)
}
