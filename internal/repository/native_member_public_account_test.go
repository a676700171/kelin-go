package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

type nativeMemberPublicAccountFixture struct {
	values                     [][]driver.Value
	queryErr, rowErr, closeErr error
	waitForCancel              bool
	queryCalls, writeCalls     int
	transactionCalls, closes   int
	query                      string
	args                       []driver.NamedValue
	deadline                   bool
	mutateBytesOnClose         bool
}

type nativeMemberPublicAccountConnector struct {
	fixture *nativeMemberPublicAccountFixture
}
type nativeMemberPublicAccountDriver struct {
	fixture *nativeMemberPublicAccountFixture
}
type nativeMemberPublicAccountConnection struct {
	fixture *nativeMemberPublicAccountFixture
}
type nativeMemberPublicAccountRows struct {
	fixture *nativeMemberPublicAccountFixture
	index   int
}

func (c nativeMemberPublicAccountConnector) Connect(context.Context) (driver.Conn, error) {
	return nativeMemberPublicAccountConnection{c.fixture}, nil
}
func (c nativeMemberPublicAccountConnector) Driver() driver.Driver {
	return nativeMemberPublicAccountDriver{c.fixture}
}
func (d nativeMemberPublicAccountDriver) Open(string) (driver.Conn, error) {
	return nativeMemberPublicAccountConnection{d.fixture}, nil
}
func (c nativeMemberPublicAccountConnection) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("public-account read must use QueryContext directly")
}
func (c nativeMemberPublicAccountConnection) Close() error { return nil }
func (c nativeMemberPublicAccountConnection) Begin() (driver.Tx, error) {
	c.fixture.transactionCalls++
	return nil, errors.New("public-account read must not begin a transaction")
}
func (c nativeMemberPublicAccountConnection) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	c.fixture.writeCalls++
	return nil, errors.New("public-account read must not execute a command")
}
func (c nativeMemberPublicAccountConnection) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	f := c.fixture
	f.queryCalls++
	f.query, f.args = query, slices.Clone(args)
	_, f.deadline = ctx.Deadline()
	if f.waitForCancel {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if f.queryErr != nil {
		return nil, f.queryErr
	}
	return &nativeMemberPublicAccountRows{fixture: f}, nil
}
func (r *nativeMemberPublicAccountRows) Columns() []string {
	return []string{"siteid", "weiXinName", "publicName"}
}
func (r *nativeMemberPublicAccountRows) Close() error {
	r.fixture.closes++
	if r.fixture.mutateBytesOnClose {
		for _, row := range r.fixture.values {
			for _, value := range row {
				if bytes, ok := value.([]byte); ok {
					for i := range bytes {
						bytes[i] = 'X'
					}
				}
			}
		}
	}
	return r.fixture.closeErr
}
func (r *nativeMemberPublicAccountRows) Next(dest []driver.Value) error {
	if r.index >= len(r.fixture.values) {
		if r.fixture.rowErr != nil {
			return r.fixture.rowErr
		}
		return io.EOF
	}
	copy(dest, r.fixture.values[r.index])
	r.index++
	return nil
}

func nativeMemberPublicAccountTestRepository(t *testing.T, f *nativeMemberPublicAccountFixture) NativeMemberPublicAccountRepository {
	t.Helper()
	db := sql.OpenDB(nativeMemberPublicAccountConnector{fixture: f})
	t.Cleanup(func() { _ = db.Close() })
	return NativeMemberPublicAccountRepository{ReadDB: db, Timeout: time.Minute}
}

func TestNativeMemberPublicAccountActualSiteProjectionUsesBoundReadOnlyQuery(t *testing.T) {
	f := &nativeMemberPublicAccountFixture{values: [][]driver.Value{{int64(1000), "gh_public", "Public <account>"}}}
	r := nativeMemberPublicAccountTestRepository(t, f)
	account, err := r.FindMemberLoginPublicAccount(context.Background(), 1000)
	if err != nil || account == nil || account.SiteID != 1000 || account.ID != "gh_public" || account.Name != "Public <account>" {
		t.Fatal(account, err)
	}
	if f.queryCalls != 1 || f.query != nativeMemberPublicAccountSQL || len(f.args) != 1 || f.args[0].Ordinal != 1 ||
		f.args[0].Name != "" || f.args[0].Value != int64(1000) || !f.deadline || f.writeCalls != 0 || f.transactionCalls != 0 || f.closes != 1 {
		t.Fatal("not a single timed bound read with complete cursor close", f)
	}
	for _, forbidden := range []string{"publicID", "token", "AppId", "AppSecret", "SELECT *", "1000"} {
		if strings.Contains(f.query, forbidden) {
			t.Fatal("query leaked unrelated fields or interpolated the site", forbidden, f.query)
		}
	}
}

func TestNativeMemberPublicAccountMissingRowIsNilOnlyAfterRealRead(t *testing.T) {
	f := &nativeMemberPublicAccountFixture{}
	r := nativeMemberPublicAccountTestRepository(t, f)
	account, err := r.FindMemberLoginPublicAccount(context.Background(), 1000)
	if err != nil || account != nil || f.queryCalls != 1 || f.closes != 1 || f.writeCalls != 0 || f.transactionCalls != 0 {
		t.Fatal("unconfigured was not a completed empty query", account, f, err)
	}
}

func TestNativeMemberPublicAccountNullAndTextFollowLatestNVarCharModel(t *testing.T) {
	for _, row := range [][]driver.Value{
		{int64(1000), nil, nil},
		{int64(1000), "", ""},
		{int64(1000), []byte(" gh_public "), []byte("\u516c\u4f17\u53f7 \U0001f680\r\n ")},
	} {
		f := &nativeMemberPublicAccountFixture{values: [][]driver.Value{row}}
		r := nativeMemberPublicAccountTestRepository(t, f)
		account, err := r.FindMemberLoginPublicAccount(context.Background(), 1000)
		if err != nil || account == nil || account.SiteID != 1000 {
			t.Fatal("a real nullable row became missing or failed", account, err)
		}
		if row[1] == nil {
			if account.ID != "" || account.Name != "" {
				t.Fatal("DBNull was replaced with invented display data", account)
			}
		} else if bytes, ok := row[1].([]byte); ok {
			if account.ID != string(bytes) || account.Name != string(row[2].([]byte)) {
				t.Fatal("original Unicode/case/whitespace changed", account)
			}
		} else if account.ID != row[1].(string) || account.Name != row[2].(string) {
			t.Fatal(account)
		}
	}
}

func TestNativeMemberPublicAccountByteResultsAreCopiedBeforeCursorClose(t *testing.T) {
	f := &nativeMemberPublicAccountFixture{values: [][]driver.Value{{int64(1000), []byte("gh_public"), []byte("Display name")}}, mutateBytesOnClose: true}
	r := nativeMemberPublicAccountTestRepository(t, f)
	account, err := r.FindMemberLoginPublicAccount(context.Background(), 1000)
	if err != nil || account == nil || account.ID != "gh_public" || account.Name != "Display name" || f.closes != 1 ||
		string(f.values[0][1].([]byte)) != "XXXXXXXXX" {
		t.Fatal("driver buffer mutation changed the returned model", account, f, err)
	}
}

func TestNativeMemberPublicAccountDuplicateAndMismatchedSiteFailClosed(t *testing.T) {
	for _, rows := range [][][]driver.Value{
		{{int64(1000), "first", "First"}, {int64(1000), "second", "Second"}},
		{{int64(1001), "wrong-site", "Wrong"}},
		{{nil, "null-site", "Wrong"}},
	} {
		f := &nativeMemberPublicAccountFixture{values: rows}
		r := nativeMemberPublicAccountTestRepository(t, f)
		account, err := r.FindMemberLoginPublicAccount(context.Background(), 1000)
		if !errors.Is(err, ErrNativeMemberPublicAccountUnconfirmed) || account != nil || f.queryCalls != 1 || f.closes != 1 || f.writeCalls != 0 || f.transactionCalls != 0 {
			t.Fatal("ambiguous/mismatched row became configured or unconfigured", account, f, err)
		}
	}
}

func TestNativeMemberPublicAccountInvalidNVarCharProjectionIsNotCoerced(t *testing.T) {
	for _, row := range [][]driver.Value{
		{int64(1000), []byte{0xff}, "Name"},
		{int64(1000), "ID", string([]byte{0xff})},
		{int64(1000), int64(12), "Name"},
		{int64(1000), "ID", float64(1.5)},
	} {
		f := &nativeMemberPublicAccountFixture{values: [][]driver.Value{row}}
		r := nativeMemberPublicAccountTestRepository(t, f)
		account, err := r.FindMemberLoginPublicAccount(context.Background(), 1000)
		if !errors.Is(err, ErrNativeMemberPublicAccountUnconfirmed) || account != nil || f.closes != 1 {
			t.Fatal("invalid bytes/non-text projection got guessed display values", account, err)
		}
	}
}

func TestNativeMemberPublicAccountQueryIterationAndCloseFailuresAreNotUnconfigured(t *testing.T) {
	queryFailure, rowFailure, closeFailure := errors.New("controlled query failure"), errors.New("controlled iteration failure"), errors.New("controlled close failure")
	for _, scenario := range []string{"query", "iteration", "close-empty", "close-row"} {
		f := &nativeMemberPublicAccountFixture{values: [][]driver.Value{{int64(1000), "ID", "Name"}}}
		var cause error
		switch scenario {
		case "query":
			f.queryErr, cause = queryFailure, queryFailure
		case "iteration":
			f.rowErr, cause = rowFailure, rowFailure
		case "close-empty":
			f.values, f.closeErr, cause = nil, closeFailure, closeFailure
		case "close-row":
			f.closeErr, cause = closeFailure, closeFailure
		}
		r := nativeMemberPublicAccountTestRepository(t, f)
		account, err := r.FindMemberLoginPublicAccount(context.Background(), 1000)
		if !errors.Is(err, cause) || account != nil || f.queryCalls != 1 || f.writeCalls != 0 || f.transactionCalls != 0 {
			t.Fatal("unknown partial read became a false nil/confirmed result", scenario, account, f, err)
		}
	}
}

func TestNativeMemberPublicAccountDependenciesAndDeadlineDoNotFakeRows(t *testing.T) {
	f := &nativeMemberPublicAccountFixture{}
	r := nativeMemberPublicAccountTestRepository(t, f)
	for _, scenario := range []string{"database", "timeout", "site-zero", "site-negative", "context"} {
		repository, ctx, site := r, context.Background(), int64(1000)
		switch scenario {
		case "database":
			repository.ReadDB = nil
		case "timeout":
			repository.Timeout = 0
		case "site-zero":
			site = 0
		case "site-negative":
			site = -1
		case "context":
			ctx = nil
		}
		account, err := repository.FindMemberLoginPublicAccount(ctx, site)
		if !errors.Is(err, ErrNativeMemberPublicAccountDependencies) || account != nil || f.queryCalls != 0 {
			t.Fatal("dependency failure became an unconfigured site", scenario, account, f, err)
		}
	}
	f.waitForCancel = true
	r.Timeout = 100 * time.Millisecond
	account, err := r.FindMemberLoginPublicAccount(context.Background(), 1000)
	if !errors.Is(err, context.DeadlineExceeded) || account != nil || f.queryCalls != 1 || f.writeCalls != 0 || f.transactionCalls != 0 {
		t.Fatal("deadline was not propagated to the actual read", account, f, err)
	}
}
