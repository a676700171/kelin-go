package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func testRepo(t *testing.T) (Users, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return Users{DB: db, Timeout: time.Second}, mock
}

func TestOriginalUsernameLookupAndParameterBinding(t *testing.T) {
	// This test measures query binding, not first-use resource decoding under
	// concurrent package-test load. Keep its query deadline unchanged.
	if _, err := wapUsernameResource(); err != nil {
		t.Fatal(err)
	}
	r, m := testRepo(t)
	m.ExpectQuery(wapByNameCandidates).WithArgs(int64(1000)).WillReturnRows(
		sqlmock.NewRows([]string{"password", "lockuser", "userid", "username", "MailServerUserName"}).
			AddRow("ignored", nil, 10, "member", nil).
			AddRow("hash", 0, 9, "x' OR 1=1", nil))
	a, err := r.FindWAPByName(context.Background(), 1000, "x' OR 1=1")
	if err != nil || a == nil || a.UserID != 9 || a.MailServerUserName != "" {
		t.Fatalf("unexpected result: %v", err)
	}
}

func TestWAPUsernameParametersAgainstSQLServerVectors(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "legacy", "testdata", "sql_semantics_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Pairs []struct {
			ID      string   `json:"id"`
			Input   []uint16 `json:"right_utf16"`
			Varchar []uint16 `json:"varchar_utf16"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors.Pairs) != 54 {
		t.Fatal("SQL oracle is incomplete")
	}
	for _, v := range vectors.Pairs {
		t.Run(v.ID, func(t *testing.T) {
			want := string(utf16.Decode(v.Varchar))
			names, err := wapUsernameParameters(1000, legacy.Text(v.Input))
			if err != nil || names[0] == nil || names[0].String() != want || names[1].String() != "1000"+want {
				t.Fatal("original name parameter boundary changed", err)
			}
		})
	}
}

func TestIDQueryAndNoRows(t *testing.T) {
	r, m := testRepo(t)
	m.ExpectQuery(wapByID).WithArgs(int64(99), int64(1000)).WillReturnError(sql.ErrNoRows)
	a, err := r.FindWAPByID(context.Background(), 1000, 99)
	if err != nil || a != nil {
		t.Fatal("missing account semantics changed")
	}
}

func TestAdminPredicateAndOriginalRoleString(t *testing.T) {
	r, m := testRepo(t)
	fixture := adminFixtures(t)[0]
	role := "00"
	fixture.Row[5].Value = &role
	m.ExpectQuery(adminByName).WithArgs("admin").WillReturnRows(adminRows(t, fixture))
	a, err := r.FindAdminByName(context.Background(), "admin")
	if err != nil || a.ManagerLevel != "00" {
		t.Fatal("admin role modified")
	}
}

func TestWritesUseOnlyOriginalColumns(t *testing.T) {
	r, m := testRepo(t)
	m.ExpectExec(setSID).WithArgs("ABCDEF", int64(1000), int64(1001)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := r.SetUserSID(context.Background(), 1000, 1001, "ABCDEF"); err != nil {
		t.Fatal(err)
	}
	m.ExpectQuery(readFlag).WithArgs("127.0.0.1", int64(1000), int64(0)).WillReturnError(sql.ErrNoRows)
	flag, err := r.ReadFlag(context.Background(), 1000, 0, "127.0.0.1")
	if err != nil || flag != "" {
		t.Fatal("missing fcount semantics changed")
	}
	m.ExpectExec(writeFlag).WithArgs("~,", "127.0.0.1", int64(1000), int64(0)).WillReturnResult(sqlmock.NewResult(0, 0))
	if err := r.WriteFlag(context.Background(), 1000, 0, "127.0.0.1", "~,"); err != nil {
		t.Fatal(err)
	}
}
