package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const normalPubScope = "normal-named-pub-read-only-v1"
const normalPubIdentitySQL = "SELECT DATABASE(),CURRENT_USER(),@@server_uuid,@@port,CONNECTION_ID(),@@character_set_client,@@character_set_connection,@@character_set_results,@@collation_connection,@@session.sql_mode,@@session.time_zone,@@session.autocommit"
const normalPubColumnsSQL = "SELECT COLUMN_NAME,ORDINAL_POSITION,COLUMN_DEFAULT,IS_NULLABLE,DATA_TYPE,CHARACTER_MAXIMUM_LENGTH,CHARACTER_OCTET_LENGTH,NUMERIC_PRECISION,NUMERIC_SCALE,DATETIME_PRECISION,CHARACTER_SET_NAME,COLLATION_NAME,COLUMN_TYPE,COLUMN_KEY,EXTRA,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=? AND TABLE_NAME=? ORDER BY ORDINAL_POSITION"
const normalPubEchoSQL = "SELECT ? AS raw_key,HEX(?) AS raw_hex,OCTET_LENGTH(?) AS raw_octets,CHAR_LENGTH(?) AS raw_chars,(? IS NULL) AS raw_is_null"
const normalPubFields = "book_classid,classname,id,book_title,book_date,book_click,book_re,book_author,book_pub,book_top,book_good,topic,islock,ischeck,sendMoney,isvote,isdown,hangbiaoshi,freeMoney"

type normalPubQuery struct {
	SQL        string
	Arguments  []any
	Names      []string
	DriverRows [][]any
	CellTypes  [][]string
	Types      []string
}

func normalPubCopyValue(v any) any {
	if raw, ok := v.([]byte); ok {
		return append([]byte{}, raw...)
	}
	return v
}

func normalPubOutputScope(out string) bool {
	return filepath.Dir(out) == `E:\kelin-go\.tools` && regexp.MustCompile(`^bbs-pub-normal-readonly-[a-f0-9]{32}$`).MatchString(filepath.Base(out))
}

func normalPubRejectLinks(path string) error {
	for cursor := filepath.Clean(path); ; cursor = filepath.Dir(cursor) {
		info, err := os.Lstat(cursor)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return errors.New("normal probe forbids reparse/symlink paths")
		}
		if filepath.Dir(cursor) == cursor {
			return nil
		}
	}
}

func TestNewBBSPubNormalStaticScopeAndCells(t *testing.T) {
	good := `E:\kelin-go\.tools\bbs-pub-normal-readonly-00000000000000000000000000000000`
	if !normalPubOutputScope(good) {
		t.Fatal("exact finite normal output rejected")
	}
	for _, bad := range []string{good + `\child`, good + "_tail", strings.ToUpper(good), `E:\kelin-go\.tools-foreign\bbs-pub-normal-readonly-00000000000000000000000000000000`, `E:\kelin-go\.tools\bbs-pub-normal-readonly-0000000000000000`, `E:\kelin-go\.tools\bbs-pub-normal-readonly-00000000000000000123456789abcdeg`} {
		if normalPubOutputScope(bad) {
			t.Fatal("foreign/reused output shape admitted", bad)
		}
	}
	input := []byte("1000")
	copyValue := normalPubCopyValue(input).([]byte)
	input[0] = '9'
	if string(copyValue) != "1000" || normalPubCopyValue(nil) != nil {
		t.Fatal("driver bytes borrowed or SQL NULL changed")
	}
	empty := normalPubCopyValue([]byte{}).([]byte)
	if empty == nil || len(empty) != 0 {
		t.Fatal("empty driver bytes collapsed into SQL NULL")
	}
	raw, err := json.Marshal([]any{normalPubCopyValue(nil), empty, copyValue})
	if err != nil || string(raw) != `[null,"","MTAwMA=="]` {
		t.Fatal("receipt cannot distinguish SQL NULL/empty/native bytes", string(raw), err)
	}
}

func normalPubValue(v any) string {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case nil:
		return "<SQL NULL>"
	default:
		return fmt.Sprint(v)
	}
}

// Consume actual database/sql results separately from guard admissions.
// The existing command observer does not observe SELECT executions.
func normalPubQueryRows(ctx context.Context, db *sql.DB, query string, args ...any) (normalPubQuery, error) {
	r := normalPubQuery{SQL: query, Arguments: args}
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	r.Names, err = rows.Columns()
	if err != nil {
		return r, err
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return r, err
	}
	for _, column := range types {
		r.Types = append(r.Types, column.DatabaseTypeName()+"/"+column.ScanType().String())
	}
	for rows.Next() {
		values := make([]any, len(r.Names))
		pointers := make([]any, len(values))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return r, err
		}
		kinds := make([]string, len(values))
		for i, value := range values {
			kinds[i] = fmt.Sprintf("%T", value)
			values[i] = normalPubCopyValue(value)
		}
		r.DriverRows = append(r.DriverRows, values)
		r.CellTypes = append(r.CellTypes, kinds)
	}
	return r, errors.Join(rows.Err(), rows.Close())
}

type normalPubCase struct {
	Continuation bool
	Condition    legacy.Text
	Key          legacy.Text
	Calls        []string
	Fields       legacy.Text
	Order        legacy.Text
	Size         int64
	Page         int64
	Total        int64
	Direction    int32
	Index        int64
	Error        string
	GuardBefore  int
	GuardAfter   int
}

type normalPubResolve struct {
	Instance string
	Identity string
	SamePool bool
}

func normalPubSearchCase(t *testing.T, ctx context.Context, flow LegacyFlow, continuation bool, checks func() int, resolved func() []normalPubResolve) normalPubCase {
	t.Helper()
	text := legacy.TextFromString
	s, err := auth.NewWAPBookListState(func() (legacy.Text, error) { return flow.WAPSettings.GetAppString(text("InstanceName")) })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.ClassID, s.UserID = text("1000"), text("0"), text("0")
	s.SID, s.HTTPStart, s.Ver, s.Lang = text(""), text("/"), text("2"), text("0")
	s.Class, s.User = auth.NewWAPClassModel(), auth.NewWAPUserModel()
	site := auth.NewWAPUserModel()
	site.MaxPerPageDefault, site.CharFilter = 20, text("")
	s.Site = site
	url := "http://kelin.local/bbs/book_list.aspx?action=search&siteid=1000&classid=0&key=1000&type=pub"
	if continuation {
		url += "&getTotal=0&page=1"
	}
	w := httptest.NewRecorder()
	g, _ := gin.CreateTestContext(w)
	g.Request = httptest.NewRequest(http.MethodGet, url, nil)
	h := NewWAPHomepageHTTP(g, WAPHomepageHTTPOptions{})
	base := (auth.WAPHomepageSteps{}).WithUserModelAccessors()
	base.Body.ShowTip = func(legacy.Text, legacy.Text) error { return errors.New("normal pub probe reached ShowTip") }
	base.Page.Visit = func(legacy.Text) error { return errors.New("normal pub probe forbids Visit") }
	base = flow.bindHomepageRequestValue(h, s.WAPLoadBodyState, base)
	common := flow.bindBookListNew(ctx, s, h, base, auth.WAPBookListNewSteps{})
	r := normalPubCase{Continuation: continuation}
	newBBS, count, getList, newAd, adModel := common.NewBBS, common.Count, common.GetList, common.NewAd, common.AdModel
	var owner any
	common.NewBBS = func(instance legacy.Text) (any, error) {
		r.Calls = append(r.Calls, "NewBBS")
		if instance.String() != "kelinkWAP_Check" {
			return nil, errors.New("Search changed the original named instance")
		}
		before := len(resolved())
		owner, err = newBBS(instance)
		captures := resolved()
		if err == nil && (len(captures) != before+1 || !captures[len(captures)-1].SamePool || captures[len(captures)-1].Identity != "kelinkWAP_Check") {
			return nil, errors.New("BLL constructor did not retain the actual delegated normal provider")
		}
		return owner, err
	}
	common.Count = func(actual any, where legacy.Text) (int32, error) {
		r.Calls = append(r.Calls, "Count")
		r.Condition = append(legacy.Text(nil), where...)
		if actual != owner {
			return 0, errors.New("Count replaced the retained BLL")
		}
		return count(actual, where)
	}
	common.GetList = func(actual any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSList, error) {
		r.Calls = append(r.Calls, "Page")
		r.Condition, r.Fields, r.Order = where, fields, order
		r.Size, r.Page, r.Total, r.Direction = size, page, total, direction
		if actual != owner {
			return nil, errors.New("Page replaced the retained BLL")
		}
		return getList(actual, size, page, where, fields, order, total, direction)
	}
	common.NewAd = func(instance legacy.Text) (any, error) {
		r.Calls = append(r.Calls, "unexpected-ad")
		return newAd(instance)
	}
	common.AdModel = func(actual any, where legacy.Text) (*auth.WAPAdShowModel, error) {
		r.Calls = append(r.Calls, "unexpected-ad-query")
		return adModel(actual, where)
	}
	search := flow.bindBookListSearch(auth.WAPBookListSearchSteps{Common: common})
	r.GuardBefore = checks()
	err = auth.ShowWAPBookListSearch(s, search)
	r.GuardAfter = checks()
	r.Key, r.Index = s.Key, s.Index
	if err != nil {
		r.Error = err.Error()
	}
	wantCalls, reason := []string{"NewBBS", "Count"}, "SQL80 pub sequence comparator"
	if continuation {
		wantCalls, reason = []string{"NewBBS", "Page"}, "complete forum predicate"
		if r.Size != 20 || r.Page != 0 || r.Total != 0 || r.Index != -20 || r.Fields.String() != normalPubFields || r.Order.String() != "id" || r.Direction != 1 {
			t.Fatal("original getTotal/Page zero-total behavior changed", r)
		}
	}
	if !errors.Is(err, repository.ErrWAPBBSListStoragePending) || !strings.Contains(r.Error, reason) || !reflect.DeepEqual(r.Calls, wantCalls) || r.Condition.String() != " ischeck=0 and userid=1000 and book_pub='1000'" || r.Key.String() != "1000" || r.GuardAfter <= r.GuardBefore || h.committed || h.ended {
		t.Fatal("real parsed/filter/bound public Pending boundary not reached", r, err)
	}
	return r
}

func TestNewMySQLBBSPubNormalNamedCallerReadOnly(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_PUB_NORMAL_READONLY") == "" {
		t.Skip("requires explicit finite normal named-BLL read-only bridge")
	}
	if os.Getenv("KELIN_TEST_BBS_PUB_NORMAL_READONLY") != normalPubScope {
		t.Fatal("unknown normal pub probe scope")
	}
	path := os.Getenv("KELIN_TEST_BBS_PUB_NORMAL_CONFIG")
	out := os.Getenv("KELIN_TEST_BBS_PUB_NORMAL_OUTPUT")
	if path != `E:\kelin-go\config\local.yaml` || !normalPubOutputScope(out) {
		t.Fatal("normal probe config/output scope differs")
	}
	if info, err := os.Stat(out); err != nil || !info.IsDir() {
		t.Fatal("fresh normal output directory required", err)
	}
	for _, target := range []string{path, out} {
		if err := normalPubRejectLinks(target); err != nil {
			t.Fatal(err)
		}
	}
	for _, leaf := range []string{"normal-bridge-receipt.json", "normal-bridge-progress.json"} {
		if _, err := os.Lstat(filepath.Join(out, leaf)); !os.IsNotExist(err) {
			t.Fatal("normal execution already attempted or presence unknown; preserve outputs")
		}
	}
	configRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	configHash := fmt.Sprintf("%X", sha256.Sum256(configRaw))
	if configHash != os.Getenv("KELIN_TEST_BBS_PUB_NORMAL_CONFIG_SHA256") {
		t.Fatal("normal config does not match reviewed execution pin")
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || cfg.MySQL.Username != "kelin" || cfg.MySQL.PasswordEnv != "KELIN_MYSQL_PASSWORD" || cfg.MySQL.Charset != "utf8mb4" || cfg.MySQL.Collation != "utf8mb4_general_ci" {
		t.Fatal("unchanged managed normal config required", err)
	}
	profilePath := `E:\kelin-go\internal\repository\testdata\sql_wap_bbs_search_pub_v1.json`
	profileRaw, err := os.ReadFile(profilePath)
	profileHash := fmt.Sprintf("%X", sha256.Sum256(profileRaw))
	if err != nil || profileHash != "0F3525BD0EE944DDBFB40528E90EF7862A67117C22B2FD13412AF9F3CDA1F9C2" {
		t.Fatal("saved original pub profile changed", err)
	}
	var original struct {
		Identity string `json:"identity"`
		Fields   string `json:"original_search_fields"`
		Profile  struct {
			Type      string `json:"sql_type"`
			Units     int    `json:"max_utf16_units"`
			Bytes     int    `json:"max_length_bytes"`
			Collation string `json:"collation"`
			Nullable  bool   `json:"nullable"`
			Padded    bool   `json:"ansi_padded"`
		} `json:"source_book_pub_profile"`
	}
	if err := json.Unmarshal(profileRaw, &original); err != nil || original.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" || original.Fields != normalPubFields || original.Profile.Type != "nvarchar" || original.Profile.Units != 50 || original.Profile.Bytes != 100 || original.Profile.Collation != "Chinese_PRC_CI_AS" || !original.Profile.Nullable || !original.Profile.Padded {
		t.Fatal("original stored-column profile or Search projection differs", err)
	}
	ddlPath := `E:\kelin-go\.tools\bbs-pub-storage-config-recovery-20261106\before-protection\before-wap_bbs-ddl.txt`
	ddlRaw, err := os.ReadFile(ddlPath)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(ddlRaw)) != "4BFFCB9A6BE5B72C62A2A87F3768A68B41C70610FF4CA7A4F12DD1F9D268FC58" {
		t.Fatal("closed source full DDL witness changed", err)
	}
	expectedDDL := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(string(ddlRaw), "wap_bbs\t"), "\n"), "\r")
	for _, target := range []string{profilePath, ddlPath} {
		if err := normalPubRejectLinks(target); err != nil {
			t.Fatal(err)
		}
	}
	allowed := map[string]bool{normalPubEchoSQL: true, normalPubColumnsSQL: true, "SHOW CREATE TABLE `wap_bbs`": true, "SHOW INDEX FROM `wap_bbs`": true, "SELECT COUNT(*) FROM `wap_bbs`": true, "SELECT * FROM `wap_bbs` ORDER BY `id`": true}
	var identities [][]string
	var admissions []string
	var traceMu sync.Mutex
	executions, observes := 0, 0
	guard := func(ctx context.Context, c driver.Conn, query string) error {
		if query != "" && !allowed[query] {
			return errors.New("normal pub bridge forbids unknown SQL before execution")
		}
		rows, err := c.(driver.QueryerContext).QueryContext(ctx, normalPubIdentitySQL, nil)
		if err != nil {
			return err
		}
		defer rows.Close()
		values := make([]driver.Value, 12)
		if err := rows.Next(values); err != nil {
			return err
		}
		identity := make([]string, len(values))
		for i, value := range values {
			identity[i] = normalPubValue(value)
		}
		if identity[0] != "kelin" || identity[1] != "kelin@localhost" || identity[2] != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || identity[3] != "13306" || identity[4] == "0" || identity[5] != "utf8mb4" || identity[6] != "utf8mb4" || identity[7] != "utf8mb4" || identity[8] != "utf8mb4_general_ci" || identity[11] != "1" {
			return errors.New("actual normal connection identity differs")
		}
		if err := rows.Next(values); err != io.EOF {
			return errors.New("normal identity returned more than one row")
		}
		traceMu.Lock()
		identities = append(identities, identity)
		admissions = append(admissions, query)
		traceMu.Unlock()
		return nil
	}
	commands, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, guard, func(context.Context, driver.Conn, string, []driver.NamedValue, driver.Result, error) {
		traceMu.Lock()
		observes++
		traceMu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer commands.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
	if err != nil {
		t.Fatal(err)
	}
	var culture *clrculture.Engine
	if cfg.Legacy.CultureResource != "" {
		resource := cfg.Legacy.CultureResource
		if !filepath.IsAbs(resource) {
			resource = filepath.Join(filepath.Dir(path), resource)
		}
		if err := normalPubRejectLinks(resource); err != nil {
			t.Fatal(err)
		}
		culture, err = clrculture.LoadFile(resource)
		if err != nil {
			t.Fatal(err)
		}
	}
	flow := LegacyFlow{Users: repository.Users{Timeout: cfg.MySQL.QueryTimeout}, WAPSettings: settings, Culture: culture, Now: time.Now}
	flow.WAPBLL = repository.NewWAPBLLRuntimeWithCommands(flow.Users, commands, flow.Now)
	flow.WAPCache = NewWAPCacheRuntime(settings, flow.WAPBLL, flow.Now, culture)
	var resolves []normalPubResolve
	resolve := flow.WAPBLL.Resolve
	flow.WAPBLL.Resolve = func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		actual, err := resolve(instance)
		r := normalPubResolve{Instance: instance.String()}
		if actual != nil {
			r.Identity, r.SamePool = actual.Identity.String(), actual.CommandDB == commands && actual.CommandDB != flow.Users.DB
		}
		traceMu.Lock()
		resolves = append(resolves, r)
		traceMu.Unlock()
		return actual, err
	}
	var receipts []normalPubQuery
	var cases []normalPubCase
	t.Cleanup(func() {
		traceMu.Lock()
		progress := map[string]any{"complete": !t.Failed(), "scope": normalPubScope, "identities": append([][]string(nil), identities...), "admissions": append([]string(nil), admissions...), "queries": receipts, "cases_completed": cases, "resolves": append([]normalPubResolve(nil), resolves...), "config_before_sha256": configHash, "pub_enabled": false}
		traceMu.Unlock()
		raw, err := json.MarshalIndent(progress, "", "  ")
		if err != nil {
			t.Error("save normal progress", err)
			return
		}
		file, err := os.OpenFile(filepath.Join(out, "normal-bridge-progress.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Error("save normal progress", err)
			return
		}
		_, writeErr := file.Write(append(raw, '\n'))
		if err := errors.Join(writeErr, file.Close()); err != nil {
			t.Error("save normal progress", err)
		}
	})
	read := func(query string, args ...any) normalPubQuery {
		r, err := normalPubQueryRows(ctx, commands, query, args...)
		if err != nil {
			t.Fatal("normal read failed", query, err)
		}
		executions++
		receipts = append(receipts, r)
		return r
	}
	snapshot := func() []normalPubQuery {
		count := read("SELECT COUNT(*) FROM `wap_bbs`")
		if len(count.DriverRows) != 1 || normalPubValue(count.DriverRows[0][0]) != "0" {
			t.Fatal("normal source is no longer the evidenced empty table; no repair or fixture writes")
		}
		state := []normalPubQuery{read("SHOW CREATE TABLE `wap_bbs`"), read(normalPubColumnsSQL, "kelin", "wap_bbs"), read("SHOW INDEX FROM `wap_bbs`"), read("SELECT * FROM `wap_bbs` ORDER BY `id`")}
		if len(state[0].DriverRows) != 1 || len(state[0].DriverRows[0]) != 2 || normalPubValue(state[0].DriverRows[0][1]) != expectedDDL || len(state[1].DriverRows) != 33 || len(state[3].DriverRows) != 0 || len(state[3].Names) != 33 {
			t.Fatal("full normal empty source shape differs")
		}
		pubFound := false
		for _, row := range state[1].DriverRows {
			if normalPubValue(row[0]) == "book_pub" {
				pubFound = normalPubValue(row[3]) == "YES" && normalPubValue(row[4]) == "varchar" && normalPubValue(row[5]) == "50" && normalPubValue(row[6]) == "200" && normalPubValue(row[10]) == "utf8mb4" && normalPubValue(row[11]) == "utf8mb4_bin" && row[2] == nil
			}
		}
		if !pubFound {
			t.Fatal("actual MySQL pub storage metadata differs; not SQL80 collation attestation")
		}
		return state
	}
	before := snapshot()
	checks := func() int {
		traceMu.Lock()
		defer traceMu.Unlock()
		return len(identities)
	}
	resolved := func() []normalPubResolve {
		traceMu.Lock()
		defer traceMu.Unlock()
		return append([]normalPubResolve(nil), resolves...)
	}
	admissionBefore := checks()
	for _, continuation := range []bool{false, true} {
		cases = append(cases, normalPubSearchCase(t, ctx, flow, continuation, checks, resolved))
	}
	traceMu.Lock()
	for _, query := range admissions[admissionBefore:] {
		if query != "" {
			traceMu.Unlock()
			t.Fatal("Search emitted a business command before its expected public Pending")
		}
	}
	traceMu.Unlock()
	key := cases[0].Key.String()
	echo := read(normalPubEchoSQL, key, key, key, key, key)
	if len(echo.DriverRows) != 1 || len(echo.DriverRows[0]) != 5 {
		t.Fatal("normal parameter echo shape differs")
	}
	for i, want := range []string{"1000", "31303030", "4", "4", "0"} {
		if normalPubValue(echo.DriverRows[0][i]) != want {
			t.Fatal("raw parsed ASCII parameter echo differs", i)
		}
	}
	after := snapshot()
	traceMu.Lock()
	execObserverCalls := observes
	identitySnapshot, admissionSnapshot := append([][]string(nil), identities...), append([]string(nil), admissions...)
	resolveSnapshot := append([]normalPubResolve(nil), resolves...)
	traceMu.Unlock()
	configAfter, readErr := os.ReadFile(path)
	if readErr != nil || fmt.Sprintf("%X", sha256.Sum256(configAfter)) != configHash || !reflect.DeepEqual(before, after) || execObserverCalls != 0 || !database.LegacyCommandUsesMatchedRows(commands) {
		t.Fatal("normal config/source/command-pool boundary changed", execObserverCalls, readErr)
	}
	for _, capture := range resolveSnapshot {
		if capture.Instance != "kelinkWAP_Check" || capture.Identity != "kelinkWAP_Check" || !capture.SamePool {
			t.Fatal("normal provider mapping changed")
		}
	}
	raw, err := json.MarshalIndent(map[string]any{"scope": normalPubScope, "complete": true, "normal_config_before_after_sha256": configHash, "normal_settings_unchanged": true, "saved_original_profile_sha256": profileHash, "saved_original_profile": original, "closed_full_source_DDL_sha256": fmt.Sprintf("%X", sha256.Sum256(ddlRaw)), "normal_named_provider_and_ascii_transport_verified": true, "identities": identitySnapshot, "guard_admissions_not_execution_receipts": admissionSnapshot, "explicit_harness_read_executions": executions, "exec_observer_calls": execObserverCalls, "queries": receipts, "cases": cases, "before": before, "after": after, "resolves": resolveSnapshot, "pub_business_SELECT_executions": 0, "controlled_frame": map[string]any{"siteid": "1000", "classid": "0", "userid": "0", "version": "2", "language": "0", "MaxPerPage_Default": 20, "ClassAdmin": "", "CharFilter": "", "SID_empty": true}, "controlled_guest_frame_not_member_HTTP": true, "nonempty_normal_comparator_verified": false, "public_pub_enabled": false, "whole_migration_complete": false}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(out, "normal-bridge-receipt.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = file.Write(append(raw, '\n'))
	if err = errors.Join(err, file.Close()); err != nil {
		t.Fatal(err)
	}
	t.Logf("finite normal named caller/raw echo only; receipt SHA256 %X", sha256.Sum256(append(raw, '\n')))
}
