package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

const smsRegIsolationUUID = "9389647c-d2a4-11f1-92c6-e43a6e12ac2d"
const smsRegIsolationIdentitySQL = "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid,@@port"
const smsRegIsolationAlterSQL = "ALTER TABLE `wap_sms_reg` AUTO_INCREMENT=2147483648"

var smsRegIsolationName = regexp.MustCompile(`^kelin_sms_reg_verify_[0-9a-f]{32}$`)

var smsRegIsolationCases = []string{
	"empty-model", "typed-site-null", "typed-site-empty", "add-eight-fields", "mapped-roundtrip",
	"update-eight-fields", "update-noop", "update-zero-match", "nullable-strings", "page-add", "page-update",
	"typed-isclose-overflow", "typed-hang-overflow", "pending-utf16-length", "pending-surrogate",
	"pending-not-null", "identity-overflow-committed",
}

func smsRegIsolationSnapshotSQL() string {
	columns := make([]string, len(smsRegColumns))
	for i, name := range smsRegColumns {
		columns[i] = "HEX(CAST(`" + name + "` AS BINARY))"
	}
	return "SELECT " + strings.Join(columns, ",") + " FROM `wap_sms_reg` ORDER BY `id`"
}

func smsRegIsolationSQLAllowed(query string) bool {
	switch query {
	case "", smsRegModelQuery, smsRegSessionQuery, smsRegInsertQuery, smsRegUpdateQuery,
		"SHOW CREATE TABLE `wap_sms_reg`", "SHOW GRANTS", "SELECT LAST_INSERT_ID()",
		"SELECT @@session.sql_mode",
		"SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_sms_reg'",
		"SET SESSION sql_mode=?", smsRegIsolationAlterSQL:
		return true
	}
	return query == smsRegIsolationSnapshotSQL() || smsRegDDLProven(query)
}

type smsRegIsolationGuard struct {
	mu       sync.Mutex
	schema   string
	session  uint64
	checks   int
	queries  []string
	denied   []string
	inserts  int
	updates  int
	ddl      int
	identity int
}

func smsRegIsolationDriverText(v driver.Value) string {
	switch v := v.(type) {
	case []byte:
		return string(v)
	case string:
		return v
	case int64:
		return strconv.FormatInt(v, 10)
	case uint64:
		return strconv.FormatUint(v, 10)
	}
	return ""
}

func (g *smsRegIsolationGuard) check(ctx context.Context, conn driver.Conn, query string) error {
	if !smsRegIsolationName.MatchString(g.schema) || !smsRegIsolationSQLAllowed(query) {
		g.mu.Lock()
		g.denied = append(g.denied, query)
		g.mu.Unlock()
		return errors.New("SMS isolated command outside owned schema/finite SQL scope")
	}
	reader, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("SMS isolation lacks actual driver identity reader")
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
	if err != nil || id == 0 || smsRegIsolationDriverText(values[1]) != g.schema || smsRegIsolationDriverText(values[2]) != "root@localhost" || smsRegIsolationDriverText(values[3]) != smsRegIsolationUUID || smsRegIsolationDriverText(values[4]) != "13306" {
		return errors.New("SMS isolation actual session/catalog/principal/server/port mismatch")
	}
	if err := rows.Next(make([]driver.Value, 5)); err != io.EOF {
		return errors.New("SMS isolation ambiguous actual identity")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.session == 0 {
		g.session = id
	}
	if g.session != id {
		return errors.New("SMS isolated session changed; refusing reconnect")
	}
	g.checks++
	if query != "" {
		g.queries = append(g.queries, query)
		if query == "SELECT LAST_INSERT_ID()" {
			g.identity++
		}
	}
	return nil
}

func (g *smsRegIsolationGuard) observe(_ context.Context, _ driver.Conn, query string, _ []driver.NamedValue, _ driver.Result, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err != nil {
		g.denied = append(g.denied, "execution failed: "+query)
		return
	}
	switch query {
	case smsRegInsertQuery:
		g.inserts++
	case smsRegUpdateQuery:
		g.updates++
	case smsRegIsolationAlterSQL:
		g.ddl++
	}
}

func smsRegIsolationRequirements() error {
	if os.Getenv("KELIN_TEST_SMS_REG_ISOLATED") != "1" || os.Getenv("KELIN_TEST_SMS_REG_APPROVED_FIXTURES") != "owned-wap-sms-reg-only" {
		return errors.New("separate human-approved owned SMS fixture switches are required")
	}
	if os.Getenv("KELIN_TEST_SMS_REG_OUTPUT") == "" || os.Getenv("KELIN_TEST_SMS_REG_CONFIG") == "" {
		return errors.New("fresh SMS output and managed config paths are required")
	}
	return nil
}

func smsRegIsolationSave(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
}

type smsRegIsolationLedger struct {
	Schema            string `json:"database"`
	Mode              string `json:"mode"`
	ServerUUID        string `json:"server_uuid"`
	Port              int    `json:"port"`
	CreatorSession    uint64 `json:"creator_session"`
	CommandSession    uint64 `json:"command_session"`
	CreationAttempted bool   `json:"creation_attempted"`
	Created           bool   `json:"created"`
	Ready             bool   `json:"ready"`
	DropConfirmed     bool   `json:"drop_confirmed_absent"`
	CleanupError      string `json:"cleanup_error,omitempty"`
}

type smsRegIsolation struct {
	db         *sql.DB
	guard      *smsRegIsolationGuard
	ledger     *smsRegIsolationLedger
	path       string
	actualMode string
}

func smsRegIsolationVerifyCreator(ctx context.Context, conn *sql.Conn, session uint64) error {
	var id uint64
	var catalog, principal, uuid string
	var port int
	if err := conn.QueryRowContext(ctx, smsRegIsolationIdentitySQL).Scan(&id, &catalog, &principal, &uuid, &port); err != nil {
		return err
	}
	if id == 0 || session != 0 && id != session || catalog != "kelin" || principal != "root@localhost" || uuid != smsRegIsolationUUID || port != 13306 {
		return errors.New("SMS creator identity/session changed; refusing database DDL")
	}
	return nil
}

func newSMSRegIsolation(t *testing.T, cfg config.MySQL, output, mode string) *smsRegIsolation {
	t.Helper()
	ctx := context.Background()
	admin, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	admin.SetMaxOpenConns(1)
	admin.SetMaxIdleConns(1)
	t.Cleanup(func() { _ = admin.Close() })
	creator, err := admin.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = creator.Close() })
	if err := smsRegIsolationVerifyCreator(ctx, creator, 0); err != nil {
		t.Fatal(err)
	}
	var creatorID uint64
	if err := creator.QueryRowContext(ctx, "SELECT CONNECTION_ID()").Scan(&creatorID); err != nil {
		t.Fatal(err)
	}
	var name, ddl string
	if err := creator.QueryRowContext(ctx, "SHOW CREATE TABLE `wap_sms_reg`").Scan(&name, &ddl); err != nil || name != "wap_sms_reg" || !smsRegDDLProven(ddl) {
		t.Fatal("require actual full captured SMS schema before copying", err)
	}
	var sourceTriggers int
	if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_sms_reg'").Scan(&sourceTriggers); err != nil || sourceTriggers != 0 {
		t.Fatal("source SMS trigger profile changed; no fixture DDL", err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_sms_reg_verify_" + hex.EncodeToString(random[:])
	var exists int
	if !smsRegIsolationName.MatchString(schema) {
		t.Fatal("invalid random SMS schema identity")
	}
	if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
		t.Fatal("SMS schema must be fresh", err)
	}
	ledger := &smsRegIsolationLedger{Schema: schema, Mode: mode, ServerUUID: smsRegIsolationUUID, Port: 13306, CreatorSession: creatorID}
	path := filepath.Join(output, schema+"-ledger.json")
	s := &smsRegIsolation{guard: &smsRegIsolationGuard{schema: schema, queries: []string{}, denied: []string{}}, ledger: ledger, path: path}
	smsRegIsolationSave(t, path, ledger)
	t.Cleanup(func() {
		if s.db != nil {
			if err := s.db.Close(); err != nil {
				t.Error(err)
			}
		}
		if !ledger.CreationAttempted {
			return
		}
		cleanup := func() error {
			if err := smsRegIsolationVerifyCreator(ctx, creator, creatorID); err != nil {
				return err
			}
			if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil {
				return err
			}
			if exists == 0 {
				ledger.DropConfirmed = true
				return nil
			}
			if exists != 1 || !smsRegIsolationName.MatchString(schema) {
				return errors.New("SMS cleanup ownership differs")
			}
			var unexpected int
			query := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME<>'wap_sms_reg' OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)"
			if err := creator.QueryRowContext(ctx, query, schema, schema, schema, schema).Scan(&unexpected); err != nil || unexpected != 0 {
				return errors.New("SMS cleanup found unexpected owned-schema objects; refusing DROP")
			}
			var tables int
			if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME='wap_sms_reg'", schema).Scan(&tables); err != nil {
				return err
			}
			if tables == 1 {
				var observedName, observedDDL string
				if err := creator.QueryRowContext(ctx, "SHOW CREATE TABLE `"+schema+"`.`wap_sms_reg`").Scan(&observedName, &observedDDL); err != nil || observedName != "wap_sms_reg" || !smsRegDDLProven(observedDDL) {
					return errors.New("SMS cleanup complete owned-table DDL differs; refusing DROP")
				}
			} else if tables != 0 {
				return errors.New("SMS cleanup table inventory differs")
			}
			// Verify even an interrupted CREATE outcome before cleanup, never replay it.
			if _, err := creator.ExecContext(ctx, "DROP DATABASE `"+schema+"`"); err != nil {
				return err
			}
			if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&exists); err != nil || exists != 0 {
				return errors.New("SMS DROP absence not confirmed")
			}
			ledger.DropConfirmed = true
			return nil
		}
		if err := cleanup(); err != nil {
			ledger.CleanupError = err.Error()
			t.Error(err)
		}
		smsRegIsolationSave(t, path, ledger)
		if ledger.DropConfirmed {
			t.Logf("owned isolated SMS schema %s DROP confirmed absent", schema)
		}
	})
	ledger.CreationAttempted = true
	smsRegIsolationSave(t, path, ledger)
	if err := smsRegIsolationVerifyCreator(ctx, creator, creatorID); err != nil {
		t.Fatal(err)
	}
	if _, err := creator.ExecContext(ctx, "CREATE DATABASE `"+schema+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	ledger.Created = true
	smsRegIsolationSave(t, path, ledger)
	cfg.Database = schema
	s.db, err = database.OpenGuardedLegacyCommandPool(cfg, s.guard.check, s.guard.observe)
	if err != nil {
		t.Fatal(err)
	}
	s.db.SetMaxOpenConns(1)
	s.db.SetMaxIdleConns(1)
	s.db.SetConnMaxLifetime(0)
	s.db.SetConnMaxIdleTime(0)
	if _, err := s.db.ExecContext(ctx, "SET SESSION sql_mode=?", mode); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRowContext(ctx, "SELECT @@session.sql_mode").Scan(&s.actualMode); err != nil {
		t.Fatal(err)
	}
	wantModes, actualModes := strings.Split(mode, ","), strings.Split(s.actualMode, ",")
	slices.Sort(wantModes)
	slices.Sort(actualModes)
	if !slices.Equal(wantModes, actualModes) {
		t.Fatal("actual SMS fixture SQL mode differs", s.actualMode, mode)
	}
	if _, err := s.db.ExecContext(ctx, ddl); err != nil {
		t.Fatal("copy captured SMS schema only", err)
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := guardSMSRegMutation(ctx, conn, 4096); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	conn.Close()
	ledger.CommandSession = s.guard.session
	ledger.Ready = true
	smsRegIsolationSave(t, path, ledger)
	return s
}

type smsRegIsolationSnapshot struct {
	Rows [][]sql.NullString `json:"rows_hex"`
	Next int64              `json:"next_identity"`
	DDL  string             `json:"ddl"`
}

func snapshotSMSRegIsolation(t *testing.T, s *smsRegIsolation) smsRegIsolationSnapshot {
	t.Helper()
	out := smsRegIsolationSnapshot{Rows: [][]sql.NullString{}}
	rows, err := s.db.Query(smsRegIsolationSnapshotSQL())
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		v, dest := make([]sql.NullString, 9), make([]any, 9)
		for i := range v {
			dest[i] = &v[i]
		}
		if err := rows.Scan(dest...); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		out.Rows = append(out.Rows, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := s.db.QueryRow("SHOW CREATE TABLE `wap_sms_reg`").Scan(&name, &out.DDL); err != nil || name != "wap_sms_reg" || !smsRegDDLProven(out.DDL) {
		t.Fatal("SMS full DDL changed", err)
	}
	match := userVisitWriteAutoIncrement.FindString(out.DDL)
	out.Next = 1
	if match != "" {
		out.Next, err = strconv.ParseInt(strings.TrimPrefix(match, "AUTO_INCREMENT="), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func smsRegIsolationModelRow(m *auth.WAPSMSRegModel) []sql.NullString {
	values := []any{m.ID, m.SiteID, m.MyOrder, m.MyOrderID, m.CheckCode, m.IsClose, m.Remark, m.FirstName, m.HangBiaoShi}
	row := make([]sql.NullString, 9)
	for i, value := range values {
		var text string
		switch value := value.(type) {
		case int64:
			text = strconv.FormatInt(value, 10)
		case legacy.Text:
			if value == nil {
				continue
			}
			text = value.String()
		}
		row[i] = sql.NullString{Valid: true, String: strings.ToUpper(hex.EncodeToString([]byte(text)))}
	}
	return row
}

func TestWAPSMSRegNormalIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_SMS_REG_ISOLATED") != "1" {
		t.Skip("requires separately approved local owned SMS fixture databases; no connection")
	}
	if err := smsRegIsolationRequirements(); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	output, err := filepath.Abs(os.Getenv("KELIN_TEST_SMS_REG_OUTPUT"))
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(filepath.Join(root, ".tools"), output)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatal("SMS output must be a fresh owned project .tools directory")
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatal("runner must create output before connecting", err)
	}
	cfg, err := config.Load(os.Getenv("KELIN_TEST_SMS_REG_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("SMS fixtures restricted to pinned local MySQL")
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_SMS_REG_ROOT_PASSWORD"
	reports := []map[string]any{}
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newSMSRegIsolation(t, cfg.MySQL, output, mode)
			ctx := context.Background()
			initial := snapshotSMSRegIsolation(t, s)
			if len(initial.Rows) != 0 || initial.Next < 1 || initial.Next > math.MaxInt32-2 {
				t.Fatal("fresh fixture copied allocator outside normal success domain", initial)
			}
			done := []string{}
			mark := func(name string) {
				if len(done) >= len(smsRegIsolationCases) || name != smsRegIsolationCases[len(done)] {
					t.Fatal("SMS case sequence changed", done, name)
				}
				done = append(done, name)
				smsRegIsolationSave(t, filepath.Join(output, s.ledger.Schema+"-cases.json"), done)
			}
			connection := &WAPBLLConnection{CommandDB: s.db}
			resolves := 0
			runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
				resolves++
				if instance.String() != "sms-isolated" {
					t.Fatal("SMS saved instance changed", instance)
				}
				return connection, nil
			}}
			b, err := runtime.NewSMSRegBLL(ctx, legacy.TextFromString("sms-isolated"))
			if err != nil {
				t.Fatal(err)
			}
			if m, err := b.GetModel(legacy.TextFromString("1000")); m != nil || err != nil {
				t.Fatal(m, err)
			}
			mark("empty-model")
			if m, err := b.GetModel(nil); m != nil || err != nil {
				t.Fatal(m, err)
			}
			mark("typed-site-null")
			if m, err := b.GetModel(legacy.Text{}); m != nil || !errors.Is(err, legacy.ErrCLRFormat) {
				t.Fatal(m, err)
			}
			mark("typed-site-empty")
			m := &auth.WAPSMSRegModel{ID: 7777, SiteID: 1000, MyOrder: legacy.TextFromString(" order'\\\x00\u4e2d "), MyOrderID: math.MinInt64, CheckCode: legacy.TextFromString("code'\\\x00"), IsClose: -2, Remark: legacy.TextFromString(" raw'\\\x00<>\U0001f600 "), FirstName: legacy.TextFromString("name'\\"), HangBiaoShi: math.MaxInt32}
			id, err := b.Add(m)
			if err != nil || int64(id) != initial.Next || m.ID != 7777 {
				t.Fatal("real Add identity/model changed", id, m.ID, err)
			}
			stored := *m
			stored.ID = int64(id)
			decoy := &auth.WAPSMSRegModel{SiteID: 1001, MyOrder: legacy.TextFromString("decoy"), CheckCode: legacy.Text{}, Remark: nil, FirstName: nil}
			decoyID, err := b.Add(decoy)
			if err != nil || int64(decoyID) != initial.Next+1 {
				t.Fatal(decoyID, err)
			}
			decoy.ID = int64(decoyID)
			afterAdd := snapshotSMSRegIsolation(t, s)
			if len(afterAdd.Rows) != 2 || !reflect.DeepEqual(afterAdd.Rows[0], smsRegIsolationModelRow(&stored)) || !reflect.DeepEqual(afterAdd.Rows[1], smsRegIsolationModelRow(decoy)) {
				t.Fatal("eight raw typed storage fields differ", afterAdd)
			}
			mark("add-eight-fields")
			loaded, err := b.GetModel(legacy.TextFromString(" \t+01000\r\n"))
			if err != nil || !reflect.DeepEqual(loaded, &stored) {
				t.Fatal("nine-slot roundtrip", loaded, err)
			}
			mark("mapped-roundtrip")
			loaded.SiteID, loaded.IsClose, loaded.Remark = 2000, 3, legacy.TextFromString("changed'\\\u4e2d")
			if err := b.Update(loaded); err != nil {
				t.Fatal(err)
			}
			afterUpdate := snapshotSMSRegIsolation(t, s)
			if afterUpdate.Next != afterAdd.Next || !reflect.DeepEqual(afterUpdate.Rows[0], smsRegIsolationModelRow(loaded)) || !reflect.DeepEqual(afterUpdate.Rows[1], afterAdd.Rows[1]) {
				t.Fatal("full id-only Update or unrelated row changed", afterUpdate)
			}
			if m, err := b.GetModel(legacy.TextFromString("1000")); m != nil || err != nil {
				t.Fatal("Update added siteid predicate", m, err)
			}
			mark("update-eight-fields")
			if err := b.Update(loaded); err != nil || !reflect.DeepEqual(afterUpdate, snapshotSMSRegIsolation(t, s)) {
				t.Fatal("no-op void Update", err)
			}
			mark("update-noop")
			missing := *loaded
			missing.ID = math.MaxInt64
			if err := b.Update(&missing); err != nil || !reflect.DeepEqual(afterUpdate, snapshotSMSRegIsolation(t, s)) {
				t.Fatal("zero-match void Update", err)
			}
			mark("update-zero-match")
			loaded.Remark, loaded.FirstName = nil, nil
			if err := b.Update(loaded); err != nil {
				t.Fatal(err)
			}
			nullState := snapshotSMSRegIsolation(t, s)
			if !reflect.DeepEqual(nullState.Rows[0], smsRegIsolationModelRow(loaded)) || !reflect.DeepEqual(nullState.Rows[1], afterAdd.Rows[1]) {
				t.Fatal("nullable string storage", nullState)
			}
			loadedNull, err := b.GetModel(legacy.TextFromString("2000"))
			if err != nil || loadedNull.Remark == nil || len(loadedNull.Remark) != 0 || loadedNull.FirstName != nil {
				t.Fatal("original DBNull/default mapper", loadedNull, err)
			}
			mark("nullable-strings")
			pageLookups, pageWrites := 0, 0
			page := func(close, remark string) *auth.WAPModifySMSCloseState {
				s, err := auth.NewWAPModifySMSCloseState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("sms-isolated"), nil })
				if err != nil {
					t.Fatal(err)
				}
				s.UserID, s.SiteID = legacy.TextFromString("1000"), legacy.TextFromString("3000")
				user := auth.NewWAPUserModel()
				user.ManagerLevel = legacy.TextFromString("01")
				s.User = user
				p := auth.WAPModifySMSClosePageSteps{
					RequestValue: func(key legacy.Text) (legacy.Text, error) {
						switch key.String() {
						case "action":
							return legacy.TextFromString("edit"), nil
						case "isclose":
							return legacy.TextFromString(close), nil
						case "remark":
							return legacy.TextFromString(remark), nil
						}
						return nil, errors.New("unexpected SMS page request")
					},
					IsCheckUserManager: func(id, level, admin, back legacy.Text) error {
						if id.String() != "1000" || level.String() != "01" || admin == nil || len(admin) != 0 || back.String() != "admin/basesitemodifywml.aspx?siteid=3000" {
							t.Fatal(id, level, admin, back)
						}
						return nil
					},
					NewBLL: func(instance legacy.Text) (any, error) { return runtime.NewSMSRegBLL(ctx, instance) },
					GetModel: func(owner any, site legacy.Text) (*auth.WAPSMSRegModel, error) {
						pageLookups++
						return owner.(*WAPSMSRegBLL).GetModel(site)
					},
					Add: func(owner any, m *auth.WAPSMSRegModel) (int32, error) {
						pageWrites++
						return owner.(*WAPSMSRegBLL).Add(m)
					},
					Update:    func(owner any, m *auth.WAPSMSRegModel) error { pageWrites++; return owner.(*WAPSMSRegBLL).Update(m) },
					IsPending: func(err error) bool { return errors.Is(err, ErrWAPSMSRegStoragePending) },
					ExceptionText: func(error) (legacy.Text, error) {
						t.Fatal("normal page reached uncaptured exception formatter")
						return nil, nil
					},
				}
				if err := auth.LoadWAPModifySMSClosePage(s, p); err != nil {
					t.Fatal(err)
				}
				return s
			}
			addPage := page("4", "page'\\\u4e2d")
			if addPage.INFO.String() != "ADDOK" || addPage.ERROR.String() != "" || pageLookups != 1 || pageWrites != 1 {
				t.Fatal("real page Add branch", addPage.INFO, addPage.ERROR, pageLookups, pageWrites)
			}
			pageState := snapshotSMSRegIsolation(t, s)
			wantPage := &auth.WAPSMSRegModel{ID: initial.Next + 2, SiteID: 3000, MyOrder: legacy.Text{}, CheckCode: legacy.Text{}, IsClose: 4, Remark: legacy.TextFromString("page'\\\u4e2d"), FirstName: legacy.Text{}}
			if len(pageState.Rows) != 3 || !reflect.DeepEqual(pageState.Rows[2], smsRegIsolationModelRow(wantPage)) {
				t.Fatal("real page Add defaults", pageState)
			}
			mark("page-add")
			updatePage := page("-2", "updated-page'\\")
			wantPage.IsClose, wantPage.Remark, wantPage.FirstName = -2, legacy.TextFromString("updated-page'\\"), nil
			updatedPageState := snapshotSMSRegIsolation(t, s)
			if updatePage.INFO.String() != "UPOK" || updatePage.ERROR.String() != "" || pageLookups != 2 || pageWrites != 2 || !reflect.DeepEqual(updatedPageState.Rows[2], smsRegIsolationModelRow(wantPage)) || !reflect.DeepEqual(updatedPageState.Rows[:2], nullState.Rows) {
				t.Fatal("real page full Update/defaults/extra lookup", updatedPageState)
			}
			mark("page-update")
			beforeReject := snapshotSMSRegIsolation(t, s)
			for _, item := range []struct {
				name   string
				modify func(*auth.WAPSMSRegModel)
				cause  error
			}{
				{"typed-isclose-overflow", func(m *auth.WAPSMSRegModel) { m.IsClose = math.MaxInt32 + 1 }, legacy.ErrCLROverflow},
				{"typed-hang-overflow", func(m *auth.WAPSMSRegModel) { m.HangBiaoShi = math.MinInt32 - 1 }, legacy.ErrCLROverflow},
				{"pending-utf16-length", func(m *auth.WAPSMSRegModel) { m.Remark = legacy.TextFromString(strings.Repeat("x", 201)) }, ErrWAPSMSRegStoragePending},
				{"pending-surrogate", func(m *auth.WAPSMSRegModel) { m.FirstName = legacy.Text{0xd800} }, ErrWAPSMSRegStoragePending},
				{"pending-not-null", func(m *auth.WAPSMSRegModel) { m.MyOrder = nil }, ErrWAPSMSRegStoragePending},
			} {
				invalid := stored
				item.modify(&invalid)
				writes := s.guard.inserts
				if _, err := b.Add(&invalid); !errors.Is(err, item.cause) || writes != s.guard.inserts || !reflect.DeepEqual(beforeReject, snapshotSMSRegIsolation(t, s)) {
					t.Fatal("unsupported typed/storage domain executed", item.name, err)
				}
				mark(item.name)
			}
			if _, err := s.db.Exec(smsRegIsolationAlterSQL); err != nil {
				t.Fatal(err)
			}
			overflow := stored
			overflow.SiteID = 4000
			if id, err := b.Add(&overflow); id != 0 || !errors.Is(err, legacy.ErrCLROverflow) {
				t.Fatal("identity conversion missing after INSERT", id, err)
			}
			final := snapshotSMSRegIsolation(t, s)
			overflow.ID = math.MaxInt32 + 1
			if len(final.Rows) != 4 || final.Next != math.MaxInt32+2 || !reflect.DeepEqual(final.Rows[3], smsRegIsolationModelRow(&overflow)) || !reflect.DeepEqual(final.Rows[:3], beforeReject.Rows) {
				t.Fatal("committed state lost after identity overflow", final)
			}
			mark("identity-overflow-committed")
			if resolves != 3 || runtime.LastSMSRegInstance().String() != "sms-isolated" || s.guard.inserts != 4 || s.guard.updates != 5 || s.guard.ddl != 1 || s.guard.identity != 4 || len(s.guard.denied) != 0 {
				t.Fatal("saved provider/command sequence/identity count differs", resolves, s.guard)
			}
			report := map[string]any{"database": s.ledger.Schema, "mode": mode, "actual_mode": s.actualMode, "server_uuid": smsRegIsolationUUID, "port": 13306, "creator_session": s.ledger.CreatorSession, "command_session": s.guard.session, "cases": done, "case_count": len(done), "initial": initial, "final": final, "inserts": s.guard.inserts, "updates": s.guard.updates, "owned_allocator_changes": s.guard.ddl, "identity_queries": s.guard.identity, "guard_checks": s.guard.checks, "denied": s.guard.denied, "page_lookups": pageLookups, "page_writes": pageWrites, "provider_resolutions": resolves, "real_bll_dal": true, "controlled_page_admission": true, "full_http": false, "source_sqlserver": false, "duplicate_site_selection_proven": false, "native_exception_equivalence_proven": false, "failed_insert_identity_equivalence_proven": false}
			smsRegIsolationSave(t, filepath.Join(output, s.ledger.Schema+"-report.json"), report)
			reports = append(reports, report)
		})
	}
	smsRegIsolationSave(t, filepath.Join(output, "normal-report.json"), reports)
}

func TestWAPSMSRegIsolatedApprovalBoundaryControlled(t *testing.T) {
	for _, name := range []string{"KELIN_TEST_SMS_REG_ISOLATED", "KELIN_TEST_SMS_REG_APPROVED_FIXTURES", "KELIN_TEST_SMS_REG_OUTPUT", "KELIN_TEST_SMS_REG_CONFIG"} {
		t.Setenv(name, "")
	}
	if err := smsRegIsolationRequirements(); err == nil {
		t.Fatal("missing human fixture opt-in accepted")
	}
	t.Setenv("KELIN_TEST_SMS_REG_ISOLATED", "1")
	if err := smsRegIsolationRequirements(); err == nil {
		t.Fatal("ordinary integration opt-in substituted fixture scope")
	}
	t.Setenv("KELIN_TEST_SMS_REG_APPROVED_FIXTURES", "owned-wap-sms-reg-only")
	if err := smsRegIsolationRequirements(); err == nil {
		t.Fatal("missing artifact/config paths accepted")
	}
	t.Setenv("KELIN_TEST_SMS_REG_OUTPUT", "controlled-output")
	t.Setenv("KELIN_TEST_SMS_REG_CONFIG", "controlled-config")
	if err := smsRegIsolationRequirements(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPSMSRegIsolatedSQLScopeAndSessionGuardControlled(t *testing.T) {
	schema := "kelin_sms_reg_verify_00000000000000000000000000000000"
	g := &smsRegIsolationGuard{schema: schema}
	id, catalog, principal, uuid, port := int64(7), schema, "root@localhost", smsRegIsolationUUID, int64(13306)
	reads := 0
	conn := &replyCommandProbeConn{t: t, query: func(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
		reads++
		if q != smsRegIsolationIdentitySQL || len(args) != 0 {
			t.Fatal(q, args)
		}
		return &replyCommandProbeRows{columns: []string{"id", "database", "user", "uuid", "port"}, values: [][]driver.Value{{id, catalog, principal, uuid, port}}}, nil
	}}
	for _, q := range []string{"", smsRegModelQuery, smsRegInsertQuery, smsRegUpdateQuery, smsRegIsolationAlterSQL, smsRegCapturedDDL(t)} {
		if err := g.check(context.Background(), conn, q); err != nil {
			t.Fatal(q, err)
		}
	}
	before := reads
	for _, q := range []string{"BEGIN", "USE `kelin`", "DELETE FROM `wap_sms_reg`", "GRANT INSERT ON *.* TO 'x'", "CREATE DATABASE `other`", smsRegModelQuery + "; SELECT 1", strings.Replace(smsRegModelQuery, "`wap_sms_reg`", "`kelin`.`wap_sms_reg`", 1), "SHOW CREATE TABLE `user`", smsRegInsertQuery + " /* suffix */"} {
		if err := g.check(context.Background(), conn, q); err == nil {
			t.Fatal("out-of-scope SQL accepted", q)
		}
	}
	if reads != before {
		t.Fatal("forbidden SQL reached driver")
	}
	for _, field := range []string{"session", "database", "principal", "uuid", "port"} {
		id, catalog, principal, uuid, port = 7, schema, "root@localhost", smsRegIsolationUUID, 13306
		switch field {
		case "session":
			id = 8
		case "database":
			catalog = "kelin"
		case "principal":
			principal = "other@localhost"
		case "uuid":
			uuid = "other-server"
		case "port":
			port = 3306
		}
		if err := g.check(context.Background(), conn, smsRegInsertQuery); err == nil {
			t.Fatal("actual guard failed", field)
		}
	}
}
