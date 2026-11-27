package httpapp

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestMySQLWAPCodeWEBAgainstOriginalSource(t *testing.T) {
	path := os.Getenv("KELIN_TEST_MYSQL_CONFIG")
	evidence := os.Getenv("KELIN_TEST_CODE_WEB_SOURCE")
	if path == "" || evidence == "" {
		t.Skip("requires explicit managed MySQL and original read-only SQL Server evidence")
	}
	f := runtimeWAPRender(t)
	cfg, err := config.Load(path)
	if err != nil || cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin" {
		t.Fatal("not managed development MySQL", err)
	}
	raw, err := os.ReadFile(evidence)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "8807D46C7A504B0458FB3167F75A91DA7B554CE60DD80438E7ADF4A42708C15E" {
		t.Fatal("original read-only source evidence changed", err)
	}
	var fixture struct {
		Data   string `json:"data_sha256"`
		Direct []struct {
			ID, Site, Result legacy.Text
			Exception        *string
			Number           *int `json:"sql_number"`
		}
		Composed []wapCodeRenderCase
		Lexical  []struct {
			SQL       legacy.Text
			Value     *string
			Exception *string
			Number    *int `json:"sql_number"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Direct) != 148 || len(fixture.Composed) != 60 || len(fixture.Lexical) != 6 || fixture.Data != "370CB01A565EF6B48EA17240B816D8BD0B66523EECF2281CFD616CBAA05513EE" {
		t.Fatal("incomplete original source comparison", err)
	}
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	var before, after int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM wap3_ModelFunc").Scan(&before); err != nil || before != 0 {
		t.Fatal("source table must be the original empty table, not seeded content", err, before)
	}
	users := repository.Users{DB: db, Timeout: cfg.MySQL.QueryTimeout}
	bll := repository.NewWAPBLLRuntime(users, f.Now)
	f.Users, f.WAPBLL, f.WAPCache = users, bll, NewWAPCacheRuntime(f.WAPSettings, bll, f.Now, f.Culture)
	matched, pending := 0, 0
	for _, c := range fixture.Direct {
		got, err := f.WAPCache.GetCodeWEB(ctx, c.ID, &auth.WAPWMLContext{SiteID: c.Site})
		if errors.Is(err, auth.ErrWAPToWMLPending) && c.ID.String() == "1+1" && len(c.Site) != 0 {
			if got != nil {
				t.Fatal("unverified expression returned fabricated content")
			}
			pending++
			continue
		}
		var exception *string
		var number *int
		if err != nil {
			name := "unclassified:" + err.Error()
			var se *repository.TitleSQLError
			if errors.As(err, &se) {
				name = "System.Data.SqlClient.SqlException"
				number = &se.Number
			}
			exception = &name
		}
		if !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(number, c.Number) {
			t.Fatalf("real original GetCode_WEB id=%v/site=%v differs: result=%v/%v err=%v/%v number=%v/%v", c.ID, c.Site, got, c.Result, exception, c.Exception, number, c.Number)
		}
		matched++
	}
	queries := []legacy.Text{}
	connection, err := f.WAPCache.ConnectionHandle()
	if err != nil {
		t.Fatal(err)
	}
	if err := f.WAPCache.SetConnectionHandle(wapCodeConnection(func(ctx context.Context, sql legacy.Text) (*auth.WAPTitleDataset, error) {
		queries = append(queries, sql)
		return connection.QueryCodeWEB(ctx, sql)
	})); err != nil {
		t.Fatal(err)
	}
	for _, c := range fixture.Composed {
		queries = []legacy.Text{}
		runCodeRenderCase(t, f, c)
		expected := []legacy.Text{}
		for _, q := range c.Queries {
			expected = append(expected, q.SQL)
		}
		if !reflect.DeepEqual(queries, expected) {
			t.Fatal("real source/MySQL code query order differs", queries, expected)
		}
	}
	for _, c := range fixture.Lexical {
		var value string
		statement := strings.ReplaceAll(c.SQL.String(), "\x00", " ")
		statement = strings.Replace(statement, "cast(7 as bigint) as value", "cast(7 as signed) as `value`", 1)
		err := db.QueryRowContext(ctx, statement).Scan(&value)
		var got *string
		var number *int
		if err == nil {
			got = &value
		} else if !errors.Is(err, sql.ErrNoRows) {
			var me *mysql.MySQLError
			if !errors.As(err, &me) || me.Number != 1064 {
				t.Fatal("unexpected MySQL lexical result", err)
			}
			n := 102
			number = &n
		}
		if !reflect.DeepEqual(got, c.Value) || !reflect.DeepEqual(number, c.Number) {
			t.Fatal("NUL wrongly truncated SQL or concatenated numeric tokens", c.SQL, got, c.Value, number, c.Number)
		}
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM wap3_ModelFunc").Scan(&after); err != nil || after != before {
		t.Fatal("code source table changed during read-only replay", after, before, err)
	}
	t.Logf("%d original real-source states matched; %d unverified raw-expression states stayed pending; 60 original complete renderings and 6 NUL lexical probes matched real MySQL. Original 0 rows remain 0: no real nonempty-content or HTTP/payment/permission completion claim.", matched, pending)
}
