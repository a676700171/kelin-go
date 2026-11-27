package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

var errHomepageFullReadonlyWrite = errors.New("readonly homepage runtime diagnostic refused SQL boundary")

type homepageFullReadonlyTrace struct {
	mu    sync.Mutex
	stack []string
}

func (r *homepageFullReadonlyTrace) stage() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.stack) == 0 {
		return "pool/precondition"
	}
	return r.stack[len(r.stack)-1]
}

// This inventory is before request binding. No callback is filled or invoked.
func (r *homepageFullReadonlyTrace) bind(value reflect.Value, path string) []string {
	var missing []string
	for i := 0; i < value.NumField(); i++ {
		field, definition := value.Field(i), value.Type().Field(i)
		if definition.PkgPath != "" || !field.CanSet() {
			continue
		}
		name := path + "." + definition.Name
		switch field.Kind() {
		case reflect.Func:
			if field.IsNil() {
				missing = append(missing, name)
				continue
			}
		case reflect.Struct:
			missing = append(missing, r.bind(field, name)...)
		case reflect.Pointer:
			if field.Type().Elem().Kind() != reflect.Struct {
				continue
			}
			if field.IsNil() {
				missing = append(missing, name+" (nil container)")
			} else {
				missing = append(missing, r.bind(field.Elem(), name)...)
			}
		}
	}
	return missing
}

type homepageFullReadonlyDenial struct {
	Stage       string `json:"stage"`
	SQLSHA256   string `json:"sql_sha256"`
	SQLRedacted string `json:"sql_redacted"`
}

type homepageFullReadonlyPool struct {
	mu          sync.Mutex
	trace       *homepageFullReadonlyTrace
	username    string
	name        string
	ID          uint64                      `json:"connection_id"`
	Schema      string                      `json:"schema"`
	Principal   string                      `json:"principal"`
	ServerUUID  string                      `json:"server_uuid"`
	Checks      int                         `json:"checks"`
	Queries     int                         `json:"allowed_queries"`
	Denied      int                         `json:"denied_queries"`
	FirstDenied *homepageFullReadonlyDenial `json:"first_denied,omitempty"`
}

var homepageFullReadonlyLiteral = regexp.MustCompile(`'(?:''|\\.|[^'\\])*'|"(?:""|\\.|[^"\\])*"`)

func homepageFullReadonlySQL(query string) bool {
	upper := strings.ToUpper(strings.Join(strings.Fields(query), " "))
	if !strings.HasPrefix(upper, "SELECT ") && !strings.HasPrefix(upper, "SHOW ") {
		return false
	}
	// Only a fixed local homepage request and production-issued SQL are in scope.
	// This deny policy is not a general-purpose sandbox for arbitrary SELECT SQL.
	for _, forbidden := range []string{";", "/*", "--", "#", " INTO ", "FOR UPDATE", "FOR SHARE", "LOCK IN SHARE MODE", "GET_LOCK", "RELEASE_LOCK", "SLEEP", "BENCHMARK", "LOAD_FILE", ":=", "MYSQL.", "SYS.", "PERFORMANCE_SCHEMA."} {
		if strings.Contains(upper, forbidden) {
			return false
		}
	}
	return true
}

func (p *homepageFullReadonlyPool) guard(ctx context.Context, conn driver.Conn, query string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	rows, err := homepageChargeRawRows(ctx, conn, "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid")
	if err != nil {
		return fmt.Errorf("readonly homepage actual session witness: %w", err)
	}
	if len(rows.Rows) != 1 || len(rows.Rows[0]) != 4 {
		return errors.New("readonly homepage actual session witness shape changed")
	}
	row := rows.Rows[0]
	for _, cell := range row {
		if !cell.Valid || cell.String == "" {
			return errors.New("readonly homepage actual session witness contains null/empty cell")
		}
	}
	id, err := strconv.ParseUint(row[0].String, 10, 64)
	if err != nil || id == 0 || row[1].String != "kelin" || !strings.HasPrefix(row[2].String, p.username+"@") {
		return errors.New("readonly homepage actual schema/principal boundary failed")
	}
	if p.ID == 0 {
		p.ID, p.Schema, p.Principal, p.ServerUUID = id, row[1].String, row[2].String, row[3].String
	}
	if p.ID != id || p.Schema != row[1].String || p.Principal != row[2].String || p.ServerUUID != row[3].String {
		return errors.New("readonly homepage pinned session reconnected or changed identity")
	}
	p.Checks++
	if query == "" {
		return nil
	}
	if homepageFullReadonlySQL(query) {
		p.Queries++
		return nil
	}
	p.Denied++
	if p.FirstDenied == nil {
		p.FirstDenied = &homepageFullReadonlyDenial{
			Stage: p.trace.stage(), SQLSHA256: homepageFullReadonlyHash([]byte(query)),
			SQLRedacted: homepageFullReadonlyLiteral.ReplaceAllString(query, "'<redacted>'"),
		}
	}
	// A diagnostic refusal is not a SqlException for the original Visit catch
	// to swallow. Preserve the production pending classification and stop here.
	return fmt.Errorf("%w: %w: pool=%s stage=%s sql_sha256=%s", auth.ErrWAPUserVisitDALPending, errHomepageFullReadonlyWrite, p.name, p.trace.stage(), homepageFullReadonlyHash([]byte(query)))
}

func homepageFullReadonlyOpen(t *testing.T, cfg config.MySQL, name string, trace *homepageFullReadonlyTrace) (*sql.DB, *homepageFullReadonlyPool) {
	t.Helper()
	proof := &homepageFullReadonlyPool{trace: trace, username: cfg.Username, name: name}
	db, err := database.OpenGuardedLegacyCommandPool(cfg, proof.guard)
	if err != nil {
		t.Fatalf("readonly homepage open %s: %v", name, err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), cfg.QueryTimeout)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("readonly homepage pin %s: %v", name, err)
	}
	return db, proof
}

func homepageFullReadonlyHash(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}

func homepageFullReadonlyJSONHash(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return homepageFullReadonlyHash(data)
}

type homepageFullReadonlyReport struct {
	Kind               string                               `json:"kind"`
	ConfigPath         string                               `json:"config_path"`
	ConfigSHA256       string                               `json:"config_sha256"`
	CultureSHA256      string                               `json:"culture_sha256"`
	AuthoritySHA256    string                               `json:"authority_sha256"`
	RequestURL         string                               `json:"request_url"`
	UserAgent          string                               `json:"user_agent"`
	Outcome            string                               `json:"outcome"`
	Error              string                               `json:"error,omitempty"`
	NilSlots           []string                             `json:"nil_slots"`
	NilSlotNote        string                               `json:"nil_slot_note"`
	TraceNote          string                               `json:"trace_note"`
	Pools              map[string]*homepageFullReadonlyPool `json:"pools"`
	RowsDDLBefore      map[string]string                    `json:"rows_ddl_before_sha256"`
	RowsDDLAfter       map[string]string                    `json:"rows_ddl_after_sha256"`
	RowsDDLUnchanged   bool                                 `json:"rows_ddl_unchanged"`
	AuthorityUnchanged bool                                 `json:"authority_unchanged"`
	State              map[string]string                    `json:"final_state"`
	HTTP               map[string]any                       `json:"http"`
}

// This is an opt-in read-only diagnostic, not an HTTP success/equivalence gate.
// It assembles current local settings and runs the whole original Load entry.
func TestMySQLWAPHomepageFullReadonlyRuntime(t *testing.T) {
	if os.Getenv("KELIN_TEST_HOMEPAGE_FULL_READONLY") != "1" {
		t.Skip("set KELIN_TEST_HOMEPAGE_FULL_READONLY=1 for current local runtime readonly diagnostic")
	}
	testMySQLWAPFullReadonlyRuntime(t, false, false)
}

func TestMySQLWAPBookViewFullReadonlyRuntime(t *testing.T) {
	if os.Getenv("KELIN_TEST_BOOK_VIEW_FULL_READONLY") != "1" {
		t.Skip("set KELIN_TEST_BOOK_VIEW_FULL_READONLY=1 for current local detail runtime readonly diagnostic")
	}
	testMySQLWAPFullReadonlyRuntime(t, true, false)
}

func TestMySQLWAPBookReplyFullReadonlyRuntime(t *testing.T) {
	if os.Getenv("KELIN_TEST_BOOK_REPLY_FULL_READONLY") != "1" {
		t.Skip("set KELIN_TEST_BOOK_REPLY_FULL_READONLY=1 for current local reply runtime readonly diagnostic")
	}
	testMySQLWAPFullReadonlyRuntime(t, false, true)
}

func testMySQLWAPFullReadonlyRuntime(t *testing.T, bookView, bookReply bool) {
	t.Helper()
	localPath, err := filepath.Abs(filepath.Join("..", "..", "config", "local.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	if path == "" {
		path = localPath
	}
	path, err = filepath.Abs(path)
	if err != nil || !strings.EqualFold(filepath.Clean(path), filepath.Clean(localPath)) {
		t.Fatal("readonly homepage requires this project's actual config/local.yaml")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" || cfg.MySQL.Username != "kelin" {
		t.Fatal("readonly homepage requires actual local kelin runtime target and principal; no credential override")
	}
	resolve := func(name string) string {
		if filepath.IsAbs(name) {
			return name
		}
		return filepath.Join(filepath.Dir(path), name)
	}
	authorityPath := resolve(cfg.SelfLicense.StateFile)
	authorityBefore, err := os.ReadFile(authorityPath)
	if err != nil {
		t.Fatalf("readonly homepage authority must already exist; refusing issuer-file creation: %v", err)
	}
	configBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	culturePath := resolve(cfg.Legacy.CultureResource)
	cultureBytes, err := os.ReadFile(culturePath)
	if err != nil {
		t.Fatal(err)
	}
	culture, err := clrculture.LoadFile(culturePath)
	if err != nil {
		t.Fatal(err)
	}
	authority, err := licensing.OpenAuthority(authorityPath, cfg.SelfLicense.TrustedPublicKey, cfg.SelfLicense.CanIssue)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := legacy.NewAppSettings(cfg.Legacy.AppSettings)
	if err != nil {
		t.Fatal(err)
	}
	statics, err := NewWAPPageStatics(settings)
	if err != nil {
		t.Fatal(err)
	}
	trace := &homepageFullReadonlyTrace{}
	queryDB, queryProof := homepageFullReadonlyOpen(t, cfg.MySQL, "query", trace)
	commandDB, commandProof := homepageFullReadonlyOpen(t, cfg.MySQL, "command", trace)
	if queryProof.ServerUUID != commandProof.ServerUUID {
		t.Fatal("readonly homepage query/command target UUID mismatch")
	}
	before := homepageChargePersistentWitness(t, queryDB)
	report := homepageFullReadonlyReport{
		Kind:       "readonly runtime diagnostic; not completed homepage migration",
		ConfigPath: path, ConfigSHA256: homepageFullReadonlyHash(configBytes),
		CultureSHA256: homepageFullReadonlyHash(cultureBytes), AuthoritySHA256: homepageFullReadonlyHash(authorityBefore),
		NilSlotNote:   "Production assembly inventory before request binding, not reached missing dependency proof. loadHomepageHTTP binds request/session/membership/visit/charge/view/class count/deployment. Lifecycle inherits Bootstrap.Request/Response/ShowTip, SID.Decode has the original default, page.Model/Lang/ObserveSet and web-template parent slots are inherited later.",
		TraceNote:     "Calls the actual production loadHomepageHTTP entry without callback replacements. Runtime error identifies the first returned blocking boundary; guarded command metadata identifies the first refused SQL. No source-only slot is reported as a reached runtime blocker.",
		Pools:         map[string]*homepageFullReadonlyPool{"query": queryProof, "command": commandProof},
		RowsDDLBefore: map[string]string{}, RowsDDLAfter: map[string]string{},
	}
	defer func() {
		after := homepageChargePersistentWitness(t, queryDB)
		report.RowsDDLUnchanged = reflect.DeepEqual(before, after)
		for table := range before {
			report.RowsDDLBefore[table] = homepageFullReadonlyJSONHash(before[table])
			report.RowsDDLAfter[table] = homepageFullReadonlyJSONHash(after[table])
		}
		authorityAfter, err := os.ReadFile(authorityPath)
		report.AuthorityUnchanged = err == nil && reflect.DeepEqual(authorityBefore, authorityAfter)
		data, marshalErr := json.MarshalIndent(report, "", "  ")
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		t.Logf("readonly homepage runtime diagnostic: %s", data)
		output := os.Getenv("KELIN_TEST_HOMEPAGE_FULL_READONLY_REPORT")
		if bookView {
			output = os.Getenv("KELIN_TEST_BOOK_VIEW_FULL_READONLY_REPORT")
		} else if bookReply {
			output = os.Getenv("KELIN_TEST_BOOK_REPLY_FULL_READONLY_REPORT")
		}
		if output != "" {
			if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
				t.Errorf("save readonly homepage diagnostic: %v", err)
			}
		}
		if !report.RowsDDLUnchanged || !report.AuthorityUnchanged {
			t.Error("readonly homepage original four-table rows/DDL or authority file changed")
		}
	}()
	users := repository.Users{DB: queryDB, Timeout: cfg.MySQL.QueryTimeout}
	bll := repository.NewWAPBLLRuntimeWithCommands(users, commandDB, time.Now)
	sessions, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{
		Users: users, MobileUAs: repository.MobileUAs{DB: queryDB, Timeout: cfg.MySQL.QueryTimeout},
		WAPSettings: settings, WAPStatics: statics, WAPBLL: bll, Culture: culture,
		Sessions: sessions, Now: time.Now, TickCount: legacy.EnvironmentTickCount,
		SelfLicenses: authority, LicenseOperations: &sync.Mutex{}, OfficialDomain: cfg.Branding.OfficialDomain,
	}
	flow.WAPCache = NewWAPCacheRuntime(settings, bll, time.Now, culture)
	report.RequestURL = "http://127.0.0.1:8080/WapIndex.aspx?siteid=1000"
	entry := "Homepage.loadHomepageHTTP"
	if bookView {
		report.Kind = "readonly detail runtime diagnostic; not completed forum migration"
		report.TraceNote = "Calls the actual production loadBookViewHTTP entry without callback replacements. Every SQL command remains guarded read-only; a refused write is diagnostic pending, not an original SqlException."
		report.RequestURL = "http://127.0.0.1:8080/bbs/book_view.aspx?siteid=1000&classid=0&id=101&vpage=2"
		entry = "BookView.loadBookViewHTTP"
	} else if bookReply {
		report.Kind = "readonly reply runtime diagnostic; not completed forum reply migration"
		report.TraceNote = "Calls actual loadBookReplyHTTP without callback replacements. Missing showclass/add/render dependencies remain pending; all SQL is guarded read-only."
		report.RequestURL = "http://127.0.0.1:8080/bbs/book_re.aspx?siteid=1000&classid=0&id=101"
		entry = "BookReply.loadBookReplyHTTP"
	}
	report.UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/192.0.2.59 Safari/537.36"
	request := httptest.NewRequest("GET", report.RequestURL, nil)
	request.RemoteAddr = "127.0.0.1:40000"
	request.Header.Set("User-Agent", report.UserAgent)
	h, recorder := homepageHTTPForTest(request, WAPHomepageHTTPOptions{})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	request = request.WithContext(ctx)
	h.context.Request = request
	steps := flow.homepageSteps(ctx, auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	state := auth.NewWAPHomepageState()
	report.NilSlots = trace.bind(reflect.ValueOf(&steps).Elem(), "Homepage")
	trace.stack = append(trace.stack, entry)
	if bookView {
		detail, constructorErr := auth.NewWAPBookViewState(settings.GetAppString)
		err = constructorErr
		if err == nil {
			state = detail.WAPLoadBodyState
			err = flow.loadBookViewHTTP(h, detail)
		}
	} else if bookReply {
		reply, constructorErr := auth.NewWAPBookReplyState(settings.GetAppString)
		err = constructorErr
		if err == nil {
			state = reply.WAPLoadBodyState
			err = flow.loadBookReplyHTTP(h, reply)
		}
	} else {
		err = flow.loadHomepageHTTP(h, state)
	}
	trace.stack = trace.stack[:len(trace.stack)-1]
	report.Outcome = "production full HTTP entry returned without error; readonly observation, not original-site equivalence proof"
	if err != nil {
		report.Outcome, report.Error = "blocked at actual Load boundary", err.Error()
	}
	if commandProof.Denied+queryProof.Denied > 0 {
		report.Outcome = "actual SQL boundary refused; diagnostic denial is pending, not an original SqlException"
	}
	report.State = map[string]string{"siteid": state.SiteID.String(), "userid": state.UserID.String(), "classid": state.ClassID.String(), "version": state.Ver.String(), "sid_sha256": homepageFullReadonlyJSONHash(state.SID1)}
	report.HTTP = map[string]any{
		"status": h.status, "content_type": h.contentType, "committed": h.committed, "ended": h.ended,
		"derived_output_sha256": homepageFullReadonlyJSONHash(state.Output), "derived_output_units": len(state.Output),
		"buffer_sha256": homepageFullReadonlyJSONHash(h.buffer), "buffer_units": len(h.buffer),
		"recorder_body_sha256": homepageFullReadonlyHash(recorder.Body.Bytes()), "recorder_body_bytes": recorder.Body.Len(),
		"new_session_cookie_emitted": len(recorder.Header().Values("Set-Cookie")) > 0,
	}
	if bookView || bookReply {
		output := os.Getenv("KELIN_TEST_BOOK_VIEW_FULL_READONLY_REPORT")
		if bookReply {
			output = os.Getenv("KELIN_TEST_BOOK_REPLY_FULL_READONLY_REPORT")
		}
		if output != "" {
			if err := os.WriteFile(output+".html", recorder.Body.Bytes(), 0600); err != nil {
				t.Errorf("save readonly detail response: %v", err)
			}
		}
	}
}

func TestWAPHomepageFullReadonlySQLPolicy(t *testing.T) {
	for _, query := range []string{"SELECT * FROM `user` ORDER BY `userid`", "SHOW CREATE TABLE `fcount`", "SELECT CONNECTION_ID(),DATABASE(),CURRENT_USER(),@@server_uuid"} {
		if !homepageFullReadonlySQL(query) {
			t.Errorf("readonly diagnostic rejected simple read: %s", query)
		}
	}
	for _, query := range []string{"UPDATE `user` SET `money`=0", "INSERT INTO `vcount` VALUES (1)", "CREATE TABLE x(id int)", "DROP DATABASE kelin", "SET @x=1", "USE kelin", "BEGIN", "COMMIT", "ROLLBACK", "GRANT SELECT ON kelin.* TO x", "SELECT 1; DELETE FROM `user`", "SELECT 1 INTO OUTFILE 'x'", "SELECT * FROM `user` FOR UPDATE", "SELECT GET_LOCK('x',1)", "SELECT SLEEP(1)", "SELECT /*comment*/ 1", "SELECT @x:=1"} {
		if homepageFullReadonlySQL(query) {
			t.Errorf("readonly diagnostic allowed unsafe SQL: %s", query)
		}
	}
}
