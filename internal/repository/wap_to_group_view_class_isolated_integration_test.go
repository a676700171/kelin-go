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
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

var groupClassIsolationName = regexp.MustCompile(`^kelin_group_class_mysql_verify_[0-9a-f]{32}$`)
var groupClassIsolationCaseName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,80}$`)

var groupClassIsolationColumns = map[string][]string{
	"class":          strings.Split("classid,childid,userid,classname,typeid,position,smallimg,siteimg,sitelist,siterowremark,sitedowntip,hits,articlenum,adminusername,introduce,rank,creatdate,ismodel,ishidden,password,needMoney,subMoney,allowUser,topicID,bbsFace,bbsType,total,HangBiaoShi,isCheck", ","),
	"systype":        strings.Split("typeid,typename,typepath,type,remark,createuserid,createdate,rank,version,HangBiaoShi", ","),
	"wap2_smalltype": strings.Split("id,siteid,subclassName,maker,rank,systype,addtime,HangBiaoShi", ","),
}

const groupClassIsolationIdentitySQL = "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid,@@port"
const groupClassIsolationUUID = "9389647c-d2a4-11f1-92c6-e43a6e12ac2d"
const groupClassIsolationTriggersSQL = "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE()"

type groupClassNativeSeed struct {
	Name, Table string
	Columns     []string
	Values      []*string
}

type groupClassNativeCase struct {
	Name, Where, Size, Page, Total string
	Count                          int32
	CountError                     json.RawMessage      `json:"count_error"`
	ListError                      json.RawMessage      `json:"list_error"`
	Models                         []map[string]*string `json:"models"`
	OrderedIDs                     []string             `json:"ordered_ids"`
	NativeOnlyErrorDomain          bool                 `json:"native_only_error_domain"`
	SavedProviderVerified          bool                 `json:"saved_provider_verified"`
	ListParameters                 json.RawMessage      `json:"list_parameters"`
}

type groupClassNativeReceipt struct {
	Manifest struct {
		Page    string
		Version int
	}
	Complete               bool
	HTTP                   bool `json:"http"`
	OldCaptureReplayed     bool `json:"old_capture_replayed"`
	NormalClassReadEnabled bool `json:"normal_class_read_enabled"`
	Seeds                  []groupClassNativeSeed
	Cases                  []groupClassNativeCase
	OwnedDatabase          string `json:"owned_database"`
	DropAbsent             bool   `json:"all_owned_drop_absence_verified"`
	SourceUnchanged        bool   `json:"complete_source_witness_unchanged"`
	SavedBLL               bool   `json:"saved_BLL_verified"`
	OriginalDML            int    `json:"original_source_DML"`
	DevelopmentDML         int    `json:"development_DML"`
	Grants                 int
	CreatedTriggers        int    `json:"created_triggers"`
	SourceWitnessSHA256    string `json:"source_witness_sha256"`
}

func groupClassIsolationSave(t *testing.T, path string, value any, exclusive bool) {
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

func groupClassIsolationPath(root, path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(filepath.Join(root, ".tools"), abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("group class evidence escaped project .tools")
	}
	return abs, nil
}

func groupClassIsolationReadHash(path, want string) ([]byte, error) {
	if !regexp.MustCompile(`^[0-9A-F]{64}$`).MatchString(want) {
		return nil, errors.New("group class prerequisite requires explicit SHA256")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != want {
		return nil, errors.New("group class prerequisite hash differs")
	}
	return raw, nil
}

func groupClassIsolationNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(raw) == "null"
}

func groupClassIsolationNative(t *testing.T, root string) groupClassNativeReceipt {
	t.Helper()
	receiptPath, err := groupClassIsolationPath(root, os.Getenv("KELIN_TEST_TO_GROUP_CLASS_NATIVE_RECEIPT"))
	if err != nil {
		t.Fatal(err)
	}
	auditPath, err := groupClassIsolationPath(root, os.Getenv("KELIN_TEST_TO_GROUP_CLASS_NATIVE_AUDIT"))
	if err != nil || filepath.Dir(receiptPath) != filepath.Dir(auditPath) {
		t.Fatal("native receipt/audit must be paired", err)
	}
	raw, err := groupClassIsolationReadHash(receiptPath, os.Getenv("KELIN_TEST_TO_GROUP_CLASS_NATIVE_RECEIPT_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	auditRaw, err := groupClassIsolationReadHash(auditPath, os.Getenv("KELIN_TEST_TO_GROUP_CLASS_NATIVE_AUDIT_SHA256"))
	if err != nil {
		t.Fatal(err)
	}
	var audit map[string]json.RawMessage
	if err := json.Unmarshal(auditRaw, &audit); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"complete", "all_owned_drop_absence_verified", "complete_source_witness_unchanged"} {
		if string(audit[name]) != "true" {
			t.Fatal("new native prerequisite not closed", name)
		}
	}
	for _, name := range []string{"old_capture_replayed", "http", "normal_class_read_enabled"} {
		if string(audit[name]) != "false" {
			t.Fatal("native prerequisite scope differs", name)
		}
	}
	for _, name := range []string{"new_grants", "development_DML", "original_source_DML", "native_terminal_exit"} {
		if string(audit[name]) != "0" {
			t.Fatal("native prerequisite terminal/write boundary differs", name)
		}
	}
	var pinned string
	if err := json.Unmarshal(audit["native_receipt_sha256"], &pinned); err != nil || pinned != os.Getenv("KELIN_TEST_TO_GROUP_CLASS_NATIVE_RECEIPT_SHA256") {
		t.Fatal("native audit does not identify this receipt", err)
	}
	var data groupClassNativeReceipt
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Manifest.Page != "to-group-view-class" || data.Manifest.Version != 1 || !data.Complete || !data.DropAbsent || !data.SourceUnchanged || !data.SavedBLL || data.OriginalDML != 0 || data.DevelopmentDML != 0 || data.Grants != 0 || data.CreatedTriggers != 0 || data.OldCaptureReplayed || data.HTTP || data.NormalClassReadEnabled {
		t.Fatal("native complete source/saved BLL/owned fixture proof differs")
	}
	for _, name := range []string{"source_witness_before_sha256", "source_witness_after_sha256"} {
		var hash string
		if err := json.Unmarshal(audit[name], &hash); err != nil || hash != data.SourceWitnessSHA256 {
			t.Fatal("native audit source witness identity differs", name, err)
		}
	}
	for _, name := range []string{"before-source-witness.json", "after-source-witness.json"} {
		if _, err := groupClassIsolationReadHash(filepath.Join(filepath.Dir(receiptPath), name), data.SourceWitnessSHA256); err != nil {
			t.Fatal("native full source witness differs", name, err)
		}
	}
	seen := map[string]bool{}
	for _, seed := range data.Seeds {
		table := strings.ToLower(seed.Table)
		if !groupClassIsolationCaseName.MatchString(seed.Name) || seen["seed:"+seed.Name] || !slices.Equal(seed.Columns, groupClassIsolationColumns[table]) || len(seed.Values) != len(seed.Columns) {
			t.Fatal("native seed must name every bounded physical column", seed.Name)
		}
		seen["seed:"+seed.Name] = true
	}
	for _, c := range data.Cases {
		if !groupClassIsolationCaseName.MatchString(c.Name) || seen["case:"+c.Name] || !c.SavedProviderVerified || !groupClassIsolationNull(c.CountError) || c.NativeOnlyErrorDomain == groupClassIsolationNull(c.ListError) {
			t.Fatal("native case name/saved provider/error distinction differs", c.Name)
		}
		seen["case:"+c.Name] = true
		for _, m := range c.Models {
			if len(m) != 30 || m["HangBiaoShi"] == nil || *m["HangBiaoShi"] != "0" {
				t.Fatal("native full model/constructor-only HangBiaoShi differs", c.Name)
			}
		}
	}
	for _, name := range []string{"orphan-page1", "orphan-page2", "orphan-page3", "orphan-stale-total3-page2", "orphan-page0", "allow-all-ascii", "allow-identity7", "allow-identity17", "allow-identity-minus7", "dense-full-mapper", "nullable-full-mapper", "zero-count-default-page0", "zero-count-explicit-page1", "native-negative-top", "native-parameter-int-overflow"} {
		if !seen["case:"+name] {
			t.Fatal("required new native branch absent", name)
		}
	}
	var declaredCases int
	if err := json.Unmarshal(audit["native_cases"], &declaredCases); err != nil || declaredCases != 15 || declaredCases != len(data.Cases) || len(data.Seeds) != 22 {
		t.Fatal("native case accounting differs", err)
	}
	return data
}

func groupClassIsolationQuoted(columns []string) string {
	parts := make([]string, len(columns))
	for i, column := range columns {
		parts[i] = "`" + column + "`"
	}
	return strings.Join(parts, ",")
}

func groupClassIsolationSeedSQL(table string) string {
	columns := groupClassIsolationColumns[table]
	return "INSERT INTO `" + table + "` (" + groupClassIsolationQuoted(columns) + ") VALUES (" + strings.TrimRight(strings.Repeat("?,", len(columns)), ",") + ")"
}

func groupClassIsolationRowsSQL(table string) string {
	return "SELECT " + groupClassIsolationQuoted(groupClassIsolationColumns[table]) + " FROM `" + table + "` ORDER BY `" + groupClassIsolationColumns[table][0] + "`"
}

func groupClassIsolationDDL(table, ddl string) bool {
	switch table {
	case "class":
		return wapIndexEditClassDDLProven(ddl)
	case "systype":
		return toGroupViewSystypeDDLProven(ddl)
	case "wap2_smalltype":
		return smallTypeListDDLProven(ddl)
	}
	return false
}

type groupClassIsolationGuard struct {
	schema      string
	session     uint64
	checks      int
	queries     []map[string]any
	ddl         map[string]string
	setup, seed bool
}

func (g *groupClassIsolationGuard) permits(query string) bool {
	if !groupClassIsolationName.MatchString(g.schema) {
		return false
	}
	if query == "" || query == bbsUpdateSessionSQL || query == toGroupViewClassCountCandidatesSQL || query == toGroupViewClassListCandidatesSQL || query == groupClassIsolationTriggersSQL || query == "SELECT @@session.sql_mode" {
		return true
	}
	if g.setup && query == "SET SESSION sql_mode=?" {
		return true
	}
	for table := range groupClassIsolationColumns {
		if query == "SHOW CREATE TABLE `"+table+"`" || query == groupClassIsolationRowsSQL(table) || g.seed && query == groupClassIsolationSeedSQL(table) || g.setup && query == g.ddl[table] {
			return true
		}
	}
	return false
}

func (g *groupClassIsolationGuard) check(ctx context.Context, conn driver.Conn, query string) error {
	if !g.permits(query) {
		return errors.New("group class operation outside finite SQL/owned catalog/phase")
	}
	reader, ok := conn.(driver.QueryerContext)
	if !ok {
		return errors.New("group class driver lacks actual identity reader")
	}
	rows, err := reader.QueryContext(ctx, groupClassIsolationIdentitySQL, nil)
	if err != nil {
		return err
	}
	defer rows.Close()
	values := make([]driver.Value, 5)
	if err := rows.Next(values); err != nil {
		return err
	}
	id, err := strconv.ParseUint(smsRegIsolationDriverText(values[0]), 10, 64)
	if err != nil || id == 0 || g.session != 0 && g.session != id || smsRegIsolationDriverText(values[1]) != g.schema || smsRegIsolationDriverText(values[2]) != "root@localhost" || smsRegIsolationDriverText(values[3]) != groupClassIsolationUUID || smsRegIsolationDriverText(values[4]) != "13306" {
		return errors.New("group class actual session/catalog/principal/server/port differs")
	}
	if err := rows.Next(make([]driver.Value, 5)); err != io.EOF {
		return errors.New("group class identity is ambiguous")
	}
	g.session, g.checks = id, g.checks+1
	if query != "" {
		_, deadline := ctx.Deadline()
		g.queries = append(g.queries, map[string]any{"query": query, "session": id, "deadline_present": deadline})
	}
	return nil
}

type groupClassIsolationState struct {
	Rows     map[string][][]sql.NullString `json:"rows"`
	DDL      map[string]string             `json:"ddl"`
	Triggers int                           `json:"triggers"`
}

func groupClassIsolationStateRead(t *testing.T, db *sql.DB) groupClassIsolationState {
	t.Helper()
	s := groupClassIsolationState{Rows: map[string][][]sql.NullString{}, DDL: map[string]string{}}
	for _, table := range []string{"class", "systype", "wap2_smalltype"} {
		rows, err := db.Query(groupClassIsolationRowsSQL(table))
		if err != nil {
			t.Fatal(err)
		}
		s.Rows[table], err = toGroupViewClassReadCells(rows, groupClassIsolationColumns[table])
		if err != nil {
			t.Fatal(err)
		}
		var name string
		var ddl string
		if err := db.QueryRow("SHOW CREATE TABLE `"+table+"`").Scan(&name, &ddl); err != nil || name != table || !groupClassIsolationDDL(table, ddl) {
			t.Fatal("group class complete DDL changed", table, err)
		}
		s.DDL[table] = ddl
	}
	if err := db.QueryRow(groupClassIsolationTriggersSQL).Scan(&s.Triggers); err != nil || s.Triggers != 0 {
		t.Fatal("group class owned zero-trigger inventory differs", err)
	}
	return s
}

func groupClassIsolationNew(t *testing.T, cfg config.MySQL, output, mode string) (*sql.DB, *groupClassIsolationGuard) {
	t.Helper()
	admin, err := database.OpenLegacyCommandPool(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	creator, err := admin.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = creator.Close() })
	var creatorID uint64
	verify := func() error {
		var id uint64
		var catalog, principal, uuid, port string
		if err := creator.QueryRowContext(context.Background(), groupClassIsolationIdentitySQL).Scan(&id, &catalog, &principal, &uuid, &port); err != nil {
			return err
		}
		if id == 0 || creatorID != 0 && creatorID != id || catalog != "kelin" || principal != "root@localhost" || uuid != groupClassIsolationUUID || port != "13306" {
			return errors.New("group class creator identity changed")
		}
		creatorID = id
		return nil
	}
	if err := verify(); err != nil {
		t.Fatal(err)
	}
	ddl := map[string]string{}
	for _, table := range []string{"class", "systype", "wap2_smalltype"} {
		if err := verify(); err != nil {
			t.Fatal(err)
		}
		var name, definition string
		if err := creator.QueryRowContext(context.Background(), "SHOW CREATE TABLE `"+table+"`").Scan(&name, &definition); err != nil || name != table || !groupClassIsolationDDL(table, definition) {
			t.Fatal("group class source complete mapped DDL differs", table, err)
		}
		ddl[table] = definition
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	schema := "kelin_group_class_mysql_verify_" + hex.EncodeToString(nonce[:])
	absence := func() (int, error) {
		if err := verify(); err != nil {
			return -1, err
		}
		var n int
		err := creator.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", schema).Scan(&n)
		return n, err
	}
	if n, err := absence(); err != nil || n != 0 {
		t.Fatal("group class catalog is not new", err)
	}
	ledger := map[string]any{"database": schema, "mode": mode, "creator_session": creatorID, "server_uuid": groupClassIsolationUUID, "port": 13306, "principal": "root@localhost", "source_ddl": ddl, "creation_attempted": false, "created": false, "ready": false, "drop_confirmed_absent": false}
	save := func() { groupClassIsolationSave(t, filepath.Join(output, schema+"-ledger.json"), ledger, false) }
	save()
	var db *sql.DB
	t.Cleanup(func() {
		if db != nil {
			_ = db.Close()
		}
		cleanup := func() error {
			n, err := absence()
			if err != nil {
				return err
			}
			if n == 0 {
				ledger["drop_confirmed_absent"] = true
				return nil
			}
			if n != 1 || ledger["created"] != true || !groupClassIsolationName.MatchString(schema) {
				return errors.New("group class cleanup refuses unowned catalog")
			}
			if err := verify(); err != nil {
				return err
			}
			var unexpected int
			query := "SELECT (SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND (TABLE_NAME NOT IN ('class','systype','wap2_smalltype') OR TABLE_TYPE<>'BASE TABLE'))+(SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=?)+(SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=?)"
			if err := creator.QueryRowContext(context.Background(), query, schema, schema, schema, schema).Scan(&unexpected); err != nil || unexpected != 0 {
				return errors.New("group class cleanup refuses unexpected objects")
			}
			for _, table := range []string{"class", "systype", "wap2_smalltype"} {
				if err := verify(); err != nil {
					return err
				}
				var exists int
				if err := creator.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM information_schema.TABLES WHERE TABLE_SCHEMA=? AND TABLE_NAME=?", schema, table).Scan(&exists); err != nil {
					return err
				}
				if exists == 0 {
					continue
				}
				var name, definition string
				if exists != 1 {
					return errors.New("group class cleanup table ambiguous")
				}
				if err := creator.QueryRowContext(context.Background(), "SHOW CREATE TABLE `"+schema+"`.`"+table+"`").Scan(&name, &definition); err != nil || name != table || !groupClassIsolationDDL(table, definition) {
					return errors.New("group class cleanup full DDL differs")
				}
			}
			if err := verify(); err != nil {
				return err
			}
			if _, err := creator.ExecContext(context.Background(), "DROP DATABASE `"+schema+"`"); err != nil {
				return err
			}
			if n, err := absence(); err != nil || n != 0 {
				return errors.New("group class DROP absence not observed")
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
	if err := verify(); err != nil {
		t.Fatal(err)
	}
	if _, err := creator.ExecContext(context.Background(), "CREATE DATABASE `"+schema+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	ledger["created"] = true
	save()
	cfg.Database = schema
	g := &groupClassIsolationGuard{schema: schema, ddl: ddl, setup: true}
	db, err = database.OpenGuardedLegacyCommandPool(cfg, g.check)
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
		t.Fatal("group class SQL mode differs", actualMode)
	}
	for _, table := range []string{"class", "systype", "wap2_smalltype"} {
		if _, err := db.Exec(ddl[table]); err != nil {
			t.Fatal(err)
		}
	}
	g.setup = false
	state := groupClassIsolationStateRead(t, db)
	for table, rows := range state.Rows {
		if len(rows) != 0 {
			t.Fatal("cloned table was not empty", table)
		}
	}
	ledger["ready"], ledger["command_session"] = true, g.session
	save()
	return db, g
}

func groupClassIsolationModels(list *auth.WAPClassList) []map[string]*string {
	if list == nil {
		return nil
	}
	result := make([]map[string]*string, 0, len(list.Rows))
	for _, m := range list.Rows {
		if m == nil {
			result = append(result, nil)
			continue
		}
		values, kind := reflect.ValueOf(*m), reflect.TypeOf(*m)
		row := map[string]*string{}
		for i := 0; i < values.NumField(); i++ {
			name := strings.ToLower(kind.Field(i).Tag.Get("legacy"))
			var text string
			switch value := values.Field(i).Interface().(type) {
			case legacy.Text:
				if value == nil {
					row[name] = nil
					continue
				}
				text = value.String()
			case int64:
				text = strconv.FormatInt(value, 10)
			case time.Time:
				text = value.Format("2006-01-02 15:04:05.0000000")
			default:
				panic("unbounded group class model type")
			}
			row[name] = &text
		}
		result = append(result, row)
	}
	return result
}

func groupClassIsolationLower(models []map[string]*string) []map[string]*string {
	if models == nil {
		return nil
	}
	out := make([]map[string]*string, 0, len(models))
	for _, model := range models {
		row := map[string]*string{}
		for name, value := range model {
			row[strings.ToLower(name)] = value
		}
		out = append(out, row)
	}
	return out
}

func groupClassIsolationSeedCheck(t *testing.T, state groupClassIsolationState, seeds []groupClassNativeSeed) {
	t.Helper()
	for _, table := range []string{"class", "systype", "wap2_smalltype"} {
		wantRows := map[string]groupClassNativeSeed{}
		for _, seed := range seeds {
			if strings.EqualFold(seed.Table, table) {
				if len(seed.Values) == 0 || seed.Values[0] == nil || wantRows[*seed.Values[0]].Name != "" {
					t.Fatal("native seed primary key missing or duplicated", seed.Name)
				}
				wantRows[*seed.Values[0]] = seed
			}
		}
		if len(state.Rows[table]) != len(wantRows) {
			t.Fatal("owned full seed row count differs", table)
		}
		for _, row := range state.Rows[table] {
			seed, ok := wantRows[row[0].String]
			if !ok || !row[0].Valid {
				t.Fatal("owned seed primary key differs", table)
			}
			for i, cell := range row {
				want := seed.Values[i]
				if cell.Valid != (want != nil) {
					t.Fatal("owned seed null differs", seed.Name, seed.Columns[i])
				}
				if want == nil {
					continue
				}
				actualText, wantText := cell.String, *want
				if seed.Columns[i] == "creatdate" || seed.Columns[i] == "createdate" || seed.Columns[i] == "addtime" {
					// Compare the saved wall clock, not a timezone-converted instant.
					actualDate, e1 := time.Parse("2006-01-02 15:04:05.999999999", actualText)
					wantDate, e2 := time.Parse("2006-01-02 15:04:05.999999999", wantText)
					if e1 != nil || e2 != nil {
						t.Fatal("seed date text outside recorded native wall-clock domain", e1, e2)
					}
					actualText, wantText = actualDate.Format("2006-01-02 15:04:05.0000000"), wantDate.Format("2006-01-02 15:04:05.0000000")
				}
				if actualText != wantText {
					t.Fatal("owned complete seed cell differs", seed.Name, seed.Columns[i], actualText, wantText)
				}
			}
		}
	}
}

func TestWAPToGroupViewClassIsolatedContract(t *testing.T) {
	g := &groupClassIsolationGuard{schema: "kelin_group_class_mysql_verify_" + strings.Repeat("a", 32)}
	if len(g.schema) > 64 {
		t.Fatal("owned catalog exceeds MySQL identifier width")
	}
	if !g.permits(toGroupViewClassCountCandidatesSQL) || !g.permits(toGroupViewClassListCandidatesSQL) || g.permits("DELETE FROM `class`") || g.permits("GRANT SELECT ON *.* TO x") || g.permits("BEGIN") || g.permits(groupClassIsolationSeedSQL("class")) {
		t.Fatal("owned finite phase contract differs")
	}
	g.seed = true
	if !g.permits(groupClassIsolationSeedSQL("class")) {
		t.Fatal("approved seed phase refused")
	}
	g.schema = "kelin"
	if g.permits(toGroupViewClassCountCandidatesSQL) {
		t.Fatal("development candidate allowed")
	}
	model := auth.NewWAPClassModel()
	rows := groupClassIsolationModels(&auth.WAPClassList{Rows: []*auth.WAPClassModel{model}})
	if len(rows[0]) != 30 || *rows[0]["hangbiaoshi"] != "0" || *rows[0]["creatdate"] != "0001-01-01 00:00:00.0000000" || rows[0]["classname"] != nil {
		t.Fatal("complete typed constructor model encoding differs", rows)
	}
}

func TestWAPToGroupViewClassIsolatedSeedContract(t *testing.T) {
	state := groupClassIsolationState{Rows: map[string][][]sql.NullString{}}
	var seeds []groupClassNativeSeed
	for _, table := range []string{"class", "systype", "wap2_smalltype"} {
		columns := groupClassIsolationColumns[table]
		cells := make([]sql.NullString, len(columns))
		values := make([]*string, len(columns))
		id := "7"
		cells[0], values[0] = sql.NullString{String: id, Valid: true}, &id
		for i, name := range columns {
			if name == "creatdate" || name == "createdate" || name == "addtime" {
				date := "2024-02-29 12:34:00.0000000"
				cells[i], values[i] = sql.NullString{String: "2024-02-29 12:34:00", Valid: true}, &date
			}
		}
		state.Rows[table] = [][]sql.NullString{cells}
		seeds = append(seeds, groupClassNativeSeed{Name: table, Table: table, Columns: columns, Values: values})
	}
	groupClassIsolationSeedCheck(t, state, seeds)
}

func TestWAPToGroupViewClassMySQLIsolated(t *testing.T) {
	if os.Getenv("KELIN_TEST_TO_GROUP_CLASS_ISOLATED") != "approved-new-class-systype-smalltype-owned-mysql" {
		t.Skip("requires newly approved class/systype/smalltype runner and closed new native receipt")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	output, err := groupClassIsolationPath(root, os.Getenv("KELIN_TEST_TO_GROUP_CLASS_OUTPUT"))
	if err != nil {
		t.Fatal(err)
	}
	native := groupClassIsolationNative(t, root)
	cfg, err := config.Load(os.Getenv("KELIN_TEST_TO_GROUP_CLASS_CONFIG"))
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("group class source config is not pinned local development", err)
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_TEST_TO_GROUP_CLASS_ROOT_PASSWORD"
	var reports []map[string]any
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		if !t.Run(mode, func(t *testing.T) {
			db, g := groupClassIsolationNew(t, cfg.MySQL, output, mode)
			var records []map[string]any
			g.seed = true
			for _, seed := range native.Seeds {
				args := make([]any, len(seed.Values))
				for i, value := range seed.Values {
					if value != nil {
						args[i] = *value
					}
				}
				_, actual := db.Exec(groupClassIsolationSeedSQL(strings.ToLower(seed.Table)), args...)
				groupClassIsolationSave(t, filepath.Join(output, g.schema+"-seed-return-"+seed.Name+".json"), map[string]any{"name": seed.Name, "input": seed, "error": fmt.Sprint(actual), "observed_before_state_and_assertions": true}, true)
				if actual != nil {
					t.Fatal("new group class seed failed", seed.Name, actual)
				}
			}
			g.seed = false
			baseline := groupClassIsolationStateRead(t, db)
			groupClassIsolationSave(t, filepath.Join(output, g.schema+"-baseline.json"), baseline, true)
			groupClassIsolationSeedCheck(t, baseline, native.Seeds)
			c := &WAPBLLConnection{CommandDB: db}
			resolves := 0
			r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return c, nil }}
			b, err := r.NewClassBLL(context.Background(), legacy.TextFromString("saved-group-first"))
			if err != nil {
				t.Fatal(err)
			}
			r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
				return nil, errors.New("group class decoy resolver must not execute")
			}
			_, _ = r.NewClassBLL(context.Background(), legacy.TextFromString("group-later-decoy"))
			p := auth.WAPToGroupViewClassDALSteps{Formatting: auth.WAPBBSListFormattingZhCN()}
			var countCall, listCall map[string]any
			p.ExecuteScalar = func(owner any, command int32, source legacy.Text) (any, error) {
				countCall = map[string]any{"command": command, "source": source, "saved_owner": owner == c}
				if owner != c {
					return nil, errors.New("count lost saved BLL owner")
				}
				return c.queryToGroupViewClassCountCandidate(context.Background(), command, source)
			}
			p.ExecuteDataset = func(owner any, command int32, source legacy.Text, parameters []*auth.WAPToGroupViewClassParameter) (*auth.WAPCounterDataset, error) {
				var captured []map[string]any
				for _, parameter := range parameters {
					captured = append(captured, map[string]any{"name": parameter.Name, "type": parameter.Type, "boxed_type": fmt.Sprintf("%T", parameter.Value), "value": parameter.Value})
				}
				listCall = map[string]any{"command": command, "source": source, "parameters": captured, "saved_owner": owner == c}
				if owner != c {
					return nil, errors.New("list lost saved BLL owner")
				}
				return c.queryToGroupViewClassListCandidate(context.Background(), command, source, parameters)
			}
			for _, target := range native.Cases {
				size, e1 := strconv.ParseInt(target.Size, 10, 64)
				page, e2 := strconv.ParseInt(target.Page, 10, 64)
				total, e3 := strconv.ParseInt(target.Total, 10, 64)
				if e1 != nil || e2 != nil || e3 != nil {
					t.Fatal("native boxed numeric parameter malformed", target.Name)
				}
				beforeQueries := len(g.queries)
				count, countErr := b.ToGroupViewGetListCountControlled(legacy.TextFromString(target.Where), p)
				groupClassIsolationSave(t, filepath.Join(output, g.schema+"-count-return-"+target.Name+".json"), map[string]any{"name": target.Name, "count": count, "error": fmt.Sprint(countErr), "observed_before_list_and_assertions": true}, true)
				list, listErr := b.ToGroupViewGetListVoControlled(size, page, legacy.TextFromString(target.Where), legacy.TextFromString("*"), legacy.TextFromString("classid"), total, 1, p)
				models := groupClassIsolationModels(list)
				result := map[string]any{"name": target.Name, "native": target, "count": count, "count_error": fmt.Sprint(countErr), "count_call": countCall, "list_call": listCall, "models": models, "list_error": fmt.Sprint(listErr), "candidate_pending": errors.Is(listErr, auth.ErrWAPToGroupViewClassPending), "queries": g.queries[beforeQueries:], "observed_before_state_and_assertions": true, "native_error_parity_claimed": false}
				groupClassIsolationSave(t, filepath.Join(output, g.schema+"-case-return-"+target.Name+".json"), result, true)
				after := groupClassIsolationStateRead(t, db)
				groupClassIsolationSave(t, filepath.Join(output, g.schema+"-case-state-"+target.Name+".json"), after, true)
				if !reflect.DeepEqual(baseline, after) {
					t.Fatal("read candidate changed full owned rows/DDL/allocator", target.Name)
				}
				if countErr != nil || count != target.Count {
					t.Fatal("native class count differs", target.Name, count, target.Count, countErr)
				}
				if target.NativeOnlyErrorDomain {
					if !errors.Is(listErr, auth.ErrWAPToGroupViewClassPending) {
						t.Fatal("native error domain must remain candidate pending", target.Name, listErr)
					}
				} else if listErr != nil || !reflect.DeepEqual(models, groupClassIsolationLower(target.Models)) {
					t.Fatal("complete native class models/order differ", target.Name, listErr, models, groupClassIsolationLower(target.Models))
				}
				records = append(records, result)
			}
			// Unknown text is added only to this new owned catalog after native comparisons.
			var unknown groupClassNativeSeed
			for _, seed := range native.Seeds {
				if strings.EqualFold(seed.Table, "class") {
					unknown = seed
					break
				}
			}
			unknown.Values = slices.Clone(unknown.Values)
			for i, name := range unknown.Columns {
				value := ""
				switch name {
				case "classid":
					value = "91000001"
				case "userid":
					value = "9997"
				case "typeid":
					value = "1"
				case "allowUser":
					value = "unknown"
				default:
					continue
				}
				unknown.Values[i] = &value
			}
			g.seed = true
			args := make([]any, len(unknown.Values))
			for i, value := range unknown.Values {
				if value != nil {
					args[i] = *value
				}
			}
			_, unknownErr := db.Exec(groupClassIsolationSeedSQL("class"), args...)
			groupClassIsolationSave(t, filepath.Join(output, g.schema+"-unknown-seed-return.json"), map[string]any{"seed": unknown, "error": fmt.Sprint(unknownErr), "observed_before_state_and_assertions": true}, true)
			if unknownErr != nil {
				t.Fatal(unknownErr)
			}
			g.seed = false
			unknownBaseline := groupClassIsolationStateRead(t, db)
			groupClassIsolationSave(t, filepath.Join(output, g.schema+"-unknown-baseline.json"), unknownBaseline, true)
			where := func(site string) legacy.Text {
				return legacy.TextFromString(" userid=" + site + " and allowuser is not null and allowuser<>'' ")
			}
			unknownCount, unknownCountErr := b.ToGroupViewGetListCountControlled(where("9997"), p)
			groupClassIsolationSave(t, filepath.Join(output, g.schema+"-unknown-target-count-return.json"), map[string]any{"count": unknownCount, "error": fmt.Sprint(unknownCountErr), "pending": errors.Is(unknownCountErr, auth.ErrWAPToGroupViewClassPending), "call": countCall, "observed_before_next_call": true}, true)
			unknownList, unknownListErr := b.ToGroupViewGetListVoControlled(2, 1, where("9997"), legacy.TextFromString("*"), legacy.TextFromString("classid"), 1, 1, p)
			groupClassIsolationSave(t, filepath.Join(output, g.schema+"-unknown-target-list-return.json"), map[string]any{"models": groupClassIsolationModels(unknownList), "error": fmt.Sprint(unknownListErr), "pending": errors.Is(unknownListErr, auth.ErrWAPToGroupViewClassPending), "call": listCall, "observed_before_next_call": true}, true)
			otherCount, otherCountErr := b.ToGroupViewGetListCountControlled(where("1000"), p)
			groupClassIsolationSave(t, filepath.Join(output, g.schema+"-unknown-other-count-return.json"), map[string]any{"count": otherCount, "error": fmt.Sprint(otherCountErr), "call": countCall, "observed_before_next_call": true}, true)
			otherList, otherListErr := b.ToGroupViewGetListVoControlled(2, 1, where("1000"), legacy.TextFromString("*"), legacy.TextFromString("classid"), 5, 1, p)
			groupClassIsolationSave(t, filepath.Join(output, g.schema+"-unknown-other-list-return.json"), map[string]any{"models": groupClassIsolationModels(otherList), "error": fmt.Sprint(otherListErr), "call": listCall, "observed_before_next_call": true}, true)
			unknownResult := map[string]any{"target_count": unknownCount, "target_count_error": fmt.Sprint(unknownCountErr), "target_list": groupClassIsolationModels(unknownList), "target_list_error": fmt.Sprint(unknownListErr), "target_count_pending": errors.Is(unknownCountErr, auth.ErrWAPToGroupViewClassPending), "target_list_pending": errors.Is(unknownListErr, auth.ErrWAPToGroupViewClassPending), "other_count": otherCount, "other_count_error": fmt.Sprint(otherCountErr), "other_models": groupClassIsolationModels(otherList), "other_list_error": fmt.Sprint(otherListErr), "observed_before_state_and_assertions": true}
			groupClassIsolationSave(t, filepath.Join(output, g.schema+"-unknown-case-return.json"), unknownResult, true)
			unknownAfter := groupClassIsolationStateRead(t, db)
			groupClassIsolationSave(t, filepath.Join(output, g.schema+"-unknown-case-state.json"), unknownAfter, true)
			if !reflect.DeepEqual(unknownBaseline, unknownAfter) || !errors.Is(unknownCountErr, auth.ErrWAPToGroupViewClassPending) || !errors.Is(unknownListErr, auth.ErrWAPToGroupViewClassPending) || otherCountErr != nil || otherListErr != nil || otherCount != 5 || otherList == nil || len(otherList.Rows) != 2 || otherList.Rows[0].ClassID != 105 || otherList.Rows[1].ClassID != 104 || resolves != 1 {
				t.Fatal("unknown target pending/other-site/saved BLL/full state differs", unknownResult, resolves)
			}
			reports = append(reports, map[string]any{"database": g.schema, "mode": mode, "native_seed_count": len(native.Seeds), "native_case_count": len(native.Cases), "records": records, "unknown": unknownResult, "saved_BLL_resolves": resolves, "command_session": g.session, "guard_checks": g.checks, "all_queries": g.queries, "full_three_table_state_unchanged_by_reads": true, "source_timeout_seconds": 120, "elapsed_used_as_timeout_proof": false, "HTTP": false, "normal_class_read_enabled": false, "native_error_parity": false, "closed_evidence_replayed": false})
		}) {
			break
		}
	}
	groupClassIsolationSave(t, filepath.Join(output, "mysql-report.json"), reports, true)
}
