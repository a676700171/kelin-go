package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const classTotalSessionQuery = "SELECT @@session.sql_mode,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"
const classTotalDDLQuery = "SHOW CREATE TABLE `class`"
const classTotalTriggersQuery = "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='class'"

func classTotalDDL(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("testdata/wap_index_edit_class_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(data), "\n")
}
func classTotalExpectGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	mock.ExpectQuery(classTotalSessionQuery).WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "catalog", "roles"}).AddRow("STRICT_TRANS_TABLES", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned_mock", "NONE"))
	mock.ExpectQuery(classTotalDDLQuery).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("class", classTotalDDL(t)))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT TRIGGER ON `owned_mock`.`class` TO 'mock'@'localhost'"))
	mock.ExpectQuery(classTotalTriggersQuery).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func TestWAPClassTotalNormalBindingConstructorBeforeParseStaysPending(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		site, column legacy.Text
		want         error
	}{
		{nil, nil, legacy.ErrCLRInt64ArgumentNull},
		{x("bad"), nil, legacy.ErrCLRFormat},
		{x("1"), nil, legacy.ErrCLRInt64ArgumentNull},
		{x("1"), x("9223372036854775808"), legacy.ErrCLROverflow},
		{x("1"), x("2"), ErrWAPClassTotalStoragePending},
	} {
		var stages []string
		r := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
			stages = append(stages, "resolve")
			if name.String() != "tool-fixed" {
				t.Fatal("wrong WapTool instance")
			}
			return nil, nil
		}}
		user, class := x("user-last"), x("class-last")
		r.last.Store(&user)
		r.classLast.Store(&class)
		err := r.SetWAPClassTotal(context.Background(), func() (legacy.Text, error) { stages = append(stages, "instance"); return x("tool-fixed"), nil }, c.site, c.column, 17)
		if !errors.Is(err, c.want) || !slices.Equal(stages, []string{"instance", "resolve"}) || r.LastInstance().String() != "user-last" || r.LastClassInstance().String() != "class-last" {
			t.Fatal("direct class_DAL order/static state changed", err, stages)
		}
	}
	stop := errors.New("provider failure")
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return nil, stop }}
	if err := r.SetWAPClassTotal(context.Background(), func() (legacy.Text, error) { return x("tool-fixed"), nil }, nil, nil, 0); !errors.Is(err, stop) {
		t.Fatal("parse replaced constructor failure", err)
	}
	if err := r.SetWAPClassTotal(context.Background(), nil, nil, nil, 0); !errors.Is(err, auth.ErrWAPClassTotalPending) {
		t.Fatal("missing instance getter", err)
	}
}

func TestWAPClassTotalCandidateSavedOwnerAndThreeBigInts(t *testing.T) {
	first, mock := testRepo(t)
	decoy, _ := testRepo(t)
	owner := &WAPBLLConnection{Users: decoy, CommandDB: first.DB, Identity: legacy.TextFromString("saved")}
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return owner, nil }}
	instance := legacy.TextFromString("tool-fixed")
	dal, err := r.NewNavigationDAL(instance)
	if err != nil {
		t.Fatal(err)
	}
	instance[0] = 'X'
	owner.CommandDB = decoy.DB
	owner.Identity[0] = 'X'
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("saved DAL re-resolved"); return nil, nil }
	if err := dal.SetTotal(context.Background(), 1, 2, 3); !errors.Is(err, ErrWAPClassTotalStoragePending) {
		t.Fatal("normal storage was enabled", err)
	}
	for _, total := range []int64{-1 << 63, -1, 0, 1<<63 - 1} {
		classTotalExpectGuard(t, mock)
		mock.ExpectExec(wapClassTotalUpdate).
			WithArgs(total, int64(-1<<63), int64(1<<63-1)).
			WillReturnResult(sqlmock.NewErrorResult(errors.New("RowsAffected must not be read")))
		if err := dal.SetTotalCandidate(context.Background(), -1<<63, 1<<63-1, total); err != nil {
			t.Fatal(err)
		}
	}
	if dal.instance.String() != "tool-fixed" || dal.connection.Identity.String() != "saved" {
		t.Fatal("saved strings aliased")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPClassTotalCandidateFailurePrefixes(t *testing.T) {
	repo, mock := testRepo(t)
	dal := &WAPNavigationDAL{resolved: true, connection: WAPBLLConnection{CommandDB: repo.DB}}
	stop := errors.New("controlled update error")
	classTotalExpectGuard(t, mock)
	mock.ExpectExec(wapClassTotalUpdate).WithArgs(int64(3), int64(1), int64(2)).WillReturnError(stop)
	if err := dal.SetTotalCandidate(context.Background(), 1, 2, 3); !errors.Is(err, stop) {
		t.Fatal("execute error changed", err)
	}
	for _, d := range []*WAPNavigationDAL{{}, {resolved: true}} {
		if err := d.SetTotalCandidate(context.Background(), 1, 2, 3); !errors.Is(err, ErrWAPClassTotalStoragePending) {
			t.Fatal("missing saved command owner", err)
		}
	}
	var nilDAL *WAPNavigationDAL
	if err := nilDAL.SetTotalCandidate(context.Background(), 1, 2, 3); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil receiver", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := dal.SetTotalCandidate(ctx, 1, 2, 3); !errors.Is(err, context.Canceled) {
		t.Fatal("open cancellation changed", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

type classTotalDeadlineDriver struct{}

func (classTotalDeadlineDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("unexpected Open")
}

type classTotalDeadlineConnector struct {
	t                           *testing.T
	connects, executes, queries int
}

func (c *classTotalDeadlineConnector) Driver() driver.Driver { return classTotalDeadlineDriver{} }
func (c *classTotalDeadlineConnector) Connect(ctx context.Context) (driver.Conn, error) {
	c.connects++
	if _, ok := ctx.Deadline(); ok {
		c.t.Fatal("command timeout incorrectly covered connection open")
	}
	return &classTotalDeadlineConn{owner: c}, nil
}

type classTotalDeadlineConn struct{ owner *classTotalDeadlineConnector }

func (c *classTotalDeadlineConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected Prepare")
}
func (c *classTotalDeadlineConn) Close() error { return nil }
func (c *classTotalDeadlineConn) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected transaction")
}

type classTotalDeadlineRows struct {
	values []driver.Value
	done   bool
}

func (r *classTotalDeadlineRows) Columns() []string { return make([]string, len(r.values)) }
func (r *classTotalDeadlineRows) Close() error      { return nil }
func (r *classTotalDeadlineRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	copy(dest, r.values)
	r.done = true
	return nil
}
func (c *classTotalDeadlineConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.owner.queries++
	deadline, ok := ctx.Deadline()
	if left := time.Until(deadline); !ok || left < 119*time.Second || left > 120*time.Second {
		c.owner.t.Fatal("guard did not retain DbHelper timeout", left, ok)
	}
	var values []driver.Value
	switch query {
	case classTotalSessionQuery:
		values = []driver.Value{"STRICT_TRANS_TABLES", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "owned_mock", "NONE"}
	case classTotalDDLQuery:
		values = []driver.Value{"class", classTotalDDL(c.owner.t)}
	case "SHOW GRANTS":
		values = []driver.Value{"GRANT TRIGGER ON `owned_mock`.`class` TO 'mock'@'localhost'"}
	case classTotalTriggersQuery:
		values = []driver.Value{int64(0)}
	default:
		c.owner.t.Fatal("unexpected guard query", query)
	}
	return &classTotalDeadlineRows{values: values}, nil
}
func (c *classTotalDeadlineConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.owner.executes++
	deadline, ok := ctx.Deadline()
	if left := time.Until(deadline); !ok || left < 119*time.Second || left > 120*time.Second {
		c.owner.t.Fatal("DbHelper default CommandTimeout differs", left, ok)
	}
	if query != wapClassTotalUpdate || len(args) != 3 {
		c.owner.t.Fatal("candidate command differs", query, args)
	}
	for i, want := range []int64{3, 1, 2} {
		if got, ok := args[i].Value.(int64); !ok || got != want {
			c.owner.t.Fatal("BIGINT value/order differs", args)
		}
	}
	return sqlmock.NewErrorResult(errors.New("void DAL must not read result")), nil
}
func TestWAPClassTotalCandidateDefaultCommandTimeoutAfterOpen(t *testing.T) {
	connector := &classTotalDeadlineConnector{t: t}
	db := sql.OpenDB(connector)
	defer db.Close()
	dal := &WAPNavigationDAL{resolved: true, connection: WAPBLLConnection{CommandDB: db, Users: Users{Timeout: time.Nanosecond}}}
	if err := dal.SetTotalCandidate(context.Background(), 1, 2, 3); err != nil {
		t.Fatal(err)
	}
	if connector.connects != 1 || connector.executes != 1 || connector.queries != 4 {
		t.Fatal("single guarded independent UPDATE changed", connector)
	}
}

func TestWAPClassTotalCandidateRejectsUnprovenSessionDDLAndTriggers(t *testing.T) {
	for _, scenario := range []string{"session", "ddl", "grants", "triggers"} {
		t.Run(scenario, func(t *testing.T) {
			repo, mock := testRepo(t)
			dal := &WAPNavigationDAL{resolved: true, connection: WAPBLLConnection{CommandDB: repo.DB}}
			mode := "STRICT_TRANS_TABLES"
			if scenario == "session" {
				mode = ""
			}
			mock.ExpectQuery(classTotalSessionQuery).WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "catalog", "roles"}).AddRow(mode, 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned_mock", "NONE"))
			if scenario != "session" {
				ddl := classTotalDDL(t)
				if scenario == "ddl" {
					ddl = strings.Replace(ddl, "`total` bigint", "`total` bigint unsigned", 1)
				}
				mock.ExpectQuery(classTotalDDLQuery).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("class", ddl))
				if scenario != "ddl" {
					grant := "GRANT TRIGGER ON `owned_mock`.`class` TO 'mock'@'localhost'"
					if scenario == "grants" {
						grant = "GRANT SELECT ON `owned_mock`.`class` TO 'mock'@'localhost'"
					}
					mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant))
					if scenario == "triggers" {
						mock.ExpectQuery(classTotalTriggersQuery).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
					}
				}
			}
			if err := dal.SetTotalCandidate(context.Background(), 1, 2, 3); err == nil {
				t.Fatal("unproven storage reached write")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
