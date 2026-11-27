package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

type favoritesSyntaxCapture struct {
	ID       string      `json:"id"`
	Where    legacy.Text `json:"condition_utf16"`
	Messages []struct {
		Number int         `json:"number"`
		State  int         `json:"state"`
		Class  int         `json:"severity"`
		Text   legacy.Text `json:"message_utf16"`
	} `json:"sql_errors"`
}

func favoritesSyntaxCases(t *testing.T) []favoritesSyntaxCapture {
	t.Helper()
	b, err := os.ReadFile("../auth/testdata/favorites_sql_caller_20261110.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(b)) != "2C405215967A7597255273475296EACA1FE379E51F899555331B0CE8530E65EC" {
		t.Fatal("native caller fixture changed")
	}
	var f struct {
		Complete bool                     `json:"complete"`
		Cases    []favoritesSyntaxCapture `json:"cases"`
	}
	if err := json.Unmarshal(b, &f); err != nil || !f.Complete || len(f.Cases) != 3 {
		t.Fatal("bad native fixture", err)
	}
	return f.Cases
}

func favoritesSyntaxQuery(where legacy.Text) auth.WAPFavoritesListQuery {
	q := favoriteQuery()
	q.Where, q.TotalCount, q.PageSize, q.PageIndex = where, 1, 10, 1
	return q
}

func TestWAPFavoritesSQLCallerProcedureMessages(t *testing.T) {
	for _, c := range favoritesSyntaxCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			before := slices.Clone(c.Where)
			p, err := planFavoritesList(favoritesSyntaxQuery(c.Where), false)
			e, ok := err.(*auth.WAPFavoritesListSQLFillError)
			if !ok || e.ClientConnectionID != "" || len(e.Messages) != 2 || errors.Is(err, ErrWAPFavoritesStoragePending) || p.query != "" {
				t.Fatalf("expected pre-identity SQL Fill error: %+v %v", p, err)
			}
			for i, m := range c.Messages {
				got := e.Messages[i]
				if got.Number != m.Number || got.State != m.State || got.Class != m.Class || !slices.Equal(got.Message, m.Text) {
					t.Fatalf("SQL message %d differs from actual proc: %q", i, got.Message.String())
				}
			}
			if !slices.Equal(c.Where, before) {
				t.Fatal("input mutated")
			}
		})
	}
}

func TestWAPFavoritesSQLCallerUncapturedDomain(t *testing.T) {
	long := strings.Repeat("x", 1000)
	for name, where := range map[string]string{
		"already-unclosed": "siteid=1000 and title like '" + long,
		"embedded-quote":   "siteid=1000 and title like '" + long + "''x'",
		"second-literal":   "title like 'a' and title like '" + long + "'",
		"non-final-title":  "title like '" + long + "' and siteid=1000",
		"unknown-field":    "other=1 and title like '" + long + "'",
		"nul":              "siteid=1000 and title like '" + long + "\x00'",
		"newline":          "siteid=1000 and title like '" + long + "\r\n'",
		"N-prefix":         "siteid=1000 and title like N'" + long + "'",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := planFavoritesList(favoritesSyntaxQuery(legacy.TextFromString(where)), false)
			if !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatalf("uncaptured syntax acquired native error: %T %v", err, err)
			}
		})
	}
	q := favoritesSyntaxQuery(legacy.TextFromString("siteid=1000 and title like '" + long + "'"))
	for _, name := range []string{"subject", "projection", "order", "parameter", "TOP"} {
		t.Run(name, func(t *testing.T) {
			q := q
			subject := false
			switch name {
			case "subject":
				subject = true
				q.OrderField = legacy.TextFromString("ordernum")
			case "projection":
				q.Fields = legacy.TextFromString("id")
			case "order":
				q.OrderField = legacy.TextFromString("HangBiaoShi")
			case "parameter":
				q.TotalCount = math.MaxInt32 + 1
			case "TOP":
				q.PageSize = math.MaxInt32
				q.PageIndex = 2
			}
			_, err := planFavoritesList(q, subject)
			if err == nil {
				t.Fatal("earlier failure was skipped")
			}
			if _, ok := err.(*auth.WAPFavoritesListSQLFillError); ok {
				t.Fatal("syntax failure overrode earlier conversion/TOP/projection or subject domain")
			}
		})
	}
}

type favoritesIdentityTestConn struct {
	id      string
	err     error
	reads   int
	queries int
}

func (c *favoritesIdentityTestConn) LegacyClientConnectionID() (string, error) {
	c.reads++
	return c.id, c.err
}
func (c *favoritesIdentityTestConn) Prepare(string) (driver.Stmt, error) {
	c.queries++
	return nil, errors.New("unexpected SQL")
}
func (c *favoritesIdentityTestConn) Close() error { return nil }
func (c *favoritesIdentityTestConn) Begin() (driver.Tx, error) {
	c.queries++
	return nil, errors.New("unexpected transaction")
}

type favoritesIdentityTestConnector struct {
	conn  *favoritesIdentityTestConn
	err   error
	opens int
}

func (c *favoritesIdentityTestConnector) Connect(context.Context) (driver.Conn, error) {
	c.opens++
	return c.conn, c.err
}
func (c *favoritesIdentityTestConnector) Driver() driver.Driver { return nil }

func TestWAPFavoritesSQLCallerDALIdentityAndOpenPriority(t *testing.T) {
	q := favoritesSyntaxQuery(favoritesSyntaxCases(t)[0].Where)
	for _, name := range []string{"qualified", "identity-error", "empty-id", "open-error", "open-fill-error", "parameter-before-id", "numeric-no-id"} {
		t.Run(name, func(t *testing.T) {
			sentinel := errors.New("identity/open sentinel")
			conn := &favoritesIdentityTestConn{id: "12345678-1234-4234-8234-123456789abc"}
			connector := &favoritesIdentityTestConnector{conn: conn}
			local := q
			switch name {
			case "identity-error":
				conn.err = sentinel
			case "empty-id":
				conn.id = ""
			case "open-error":
				connector.err = sentinel
				local.TotalCount = math.MaxInt32 + 1
			case "open-fill-error":
				connector.err = &auth.WAPFavoritesListSQLFillError{ClientConnectionID: conn.id}
			case "parameter-before-id":
				local.TotalCount = math.MaxInt32 + 1
			case "numeric-no-id":
				local.Where = legacy.TextFromString("siteid=1000")
			}
			db := sql.OpenDB(connector)
			defer db.Close()
			b := &WAPFavoriteDetailBLL{dal: &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}}}
			_, err := b.GetListVo(local)
			if connector.opens != 1 {
				t.Fatal("unexpected open count", connector.opens)
			}
			switch name {
			case "qualified":
				e, ok := err.(*auth.WAPFavoritesListSQLFillError)
				if !ok || e.ClientConnectionID != conn.id || conn.reads != 1 || conn.queries != 0 {
					t.Fatal("DAL lost actual leased identity", err, conn)
				}
			case "identity-error", "empty-id":
				if !errors.Is(err, ErrWAPFavoritesStoragePending) || conn.reads != 1 || conn.queries != 0 {
					t.Fatal("missing identity did not fail closed", err)
				}
				if name == "identity-error" && !errors.Is(err, sentinel) {
					t.Fatal("identity cause lost")
				}
			case "open-error":
				if err != sentinel || conn.reads != 0 || conn.queries != 0 {
					t.Fatal("Open priority changed", err)
				}
			case "open-fill-error":
				if !errors.Is(err, ErrWAPFavoritesStoragePending) || !errors.Is(err, connector.err) || conn.reads != 0 || conn.queries != 0 {
					t.Fatal("Open misclassified as Fill", err)
				}
			case "parameter-before-id":
				if !errors.Is(err, legacy.ErrCLROverflow) || conn.reads != 0 || conn.queries != 0 {
					t.Fatal("parameter priority changed", err)
				}
			case "numeric-no-id":
				if conn.reads != 0 || conn.queries != 1 {
					t.Fatal("ordinary query read diagnostic ID", conn)
				}
			}
		})
	}
	t.Run("missing-accessor", func(t *testing.T) {
		db, _ := favoritesMock(t)
		b := &WAPFavoriteDetailBLL{dal: &wapFavoritesDAL{ctx: context.Background(), connection: &WAPBLLConnection{CommandDB: db}}}
		_, err := b.GetListVo(q)
		if !errors.Is(err, ErrWAPFavoritesStoragePending) || !errors.Is(err, database.ErrLegacyClientConnectionID) {
			t.Fatal("missing accessor fabricated ID", err)
		}
	})
}
