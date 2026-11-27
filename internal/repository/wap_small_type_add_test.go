package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func smallTypeAddTestModel() *auth.WAPSmallTypeModel {
	return &auth.WAPSmallTypeModel{ID: 999, SiteID: 1000, Maker: 2000, Rank: math.MaxInt64, SubclassName: legacy.TextFromString(" raw ' \\ \u4e2d\U0001f600 <&> "), SysType: legacy.TextFromString("card")}
}

func smallTypeAddTestParams(t *testing.T, m *auth.WAPSmallTypeModel) []*auth.WAPSmallTypeParameter {
	t.Helper()
	var parameters []*auth.WAPSmallTypeParameter
	_, err := auth.WAPSmallTypeAdd(m, auth.WAPSmallTypeDALAddSteps{Connection: func() (any, error) { return nil, nil }, ExecuteScalar: func(_ any, _ int32, _ legacy.Text, p []*auth.WAPSmallTypeParameter) (any, error) {
		parameters = p
		return nil, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	return parameters
}

func smallTypeAddExpectSession(mock sqlmock.Sqlmock, increment int64) {
	mock.ExpectQuery(regexp.QuoteMeta(smallTypeAddSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "increment", "offset"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(67108864), increment, int64(1)))
}

func smallTypeAddExpectMetadata(t *testing.T, mock sqlmock.Sqlmock, grants string, triggers int64) {
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap2_smalltype`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap2_smalltype", smallTypeCapturedDDL(t)))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grants)).RowsWillBeClosed()
	if strings.Contains(grants, "TRIGGER") || strings.Contains(grants, "ALL PRIVILEGES") {
		mock.ExpectQuery(regexp.QuoteMeta(smallTypeListTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"triggers"}).AddRow(triggers))
	}
}

func TestWAPSmallTypeAddSQLSavedProviderRawFieldsAndPostCommitIdentity(t *testing.T) {
	for _, id := range []int64{102, 2147483648} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		m := smallTypeAddTestModel()
		smallTypeAddExpectSession(mock, 1)
		smallTypeAddExpectMetadata(t, mock, "GRANT INSERT, TRIGGER ON `kelin`.`wap2_smalltype` TO `kelin`@`localhost`", 0)
		mock.ExpectExec(regexp.QuoteMeta(smallTypeAddSQL)).WithArgs(m.SiteID, m.SubclassName.String(), m.Maker, m.Rank, m.SysType.String()).WillReturnResult(sqlmock.NewResult(id, 1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(id))
		owner := &WAPBLLConnection{CommandDB: db}
		resolves := 0
		r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return owner, nil }}
		b, err := r.NewSmallTypeBLL(context.Background(), legacy.TextFromString("saved"))
		if err != nil {
			t.Fatal(err)
		}
		r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("Add refreshed DAL"); return nil, nil }
		got, err := b.Add(m)
		if resolves != 1 || id == 102 && (err != nil || got != 102) || id > math.MaxInt32 && !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal(got, err, resolves)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPSmallTypeAddSQLGuardStopsBeforeWrite(t *testing.T) {
	for _, kind := range []string{"increment", "permission", "trigger"} {
		t.Run(kind, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			increment := int64(1)
			if kind == "increment" {
				increment = 2
			}
			smallTypeAddExpectSession(mock, increment)
			if kind != "increment" {
				grants := "GRANT SELECT ON `kelin`.* TO `kelin`@`localhost`"
				triggers := int64(0)
				if kind == "trigger" {
					grants = "GRANT TRIGGER ON `kelin`.`wap2_smalltype` TO `kelin`@`localhost`"
					triggers = 1
				}
				smallTypeAddExpectMetadata(t, mock, grants, triggers)
			}
			_, err = (&WAPBLLConnection{CommandDB: db}).ExecuteWAPSmallTypeAdd(context.Background(), 1, legacy.TextFromString(auth.WAPSmallTypeAddCommand), smallTypeAddTestParams(t, smallTypeAddTestModel()))
			if !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPSmallTypeAddSQLWidthTypesAndOpenOrdering(t *testing.T) {
	m := smallTypeAddTestModel()
	m.SubclassName = legacy.TextFromString(strings.Repeat("x", 198) + "\U0001f600")
	if p, err := planSmallTypeAdd(1, legacy.TextFromString(auth.WAPSmallTypeAddCommand), smallTypeAddTestParams(t, m)); err != nil || p.args[1] != m.SubclassName.String() {
		t.Fatal(p, err)
	}
	for _, kind := range []string{"wide-name", "wide-type", "nil-name", "surrogate", "numeric-box", "parameter-type", "command"} {
		p := smallTypeAddTestParams(t, smallTypeAddTestModel())
		command := int32(1)
		switch kind {
		case "wide-name":
			p[1].Value = legacy.TextFromString(strings.Repeat("x", 199) + "\U0001f600")
		case "wide-type":
			p[4].Value = legacy.TextFromString(strings.Repeat("x", 51))
		case "nil-name":
			p[1].Value = legacy.Text(nil)
		case "surrogate":
			p[1].Value = legacy.Text{0xd800}
		case "numeric-box":
			p[0].Value = int32(1000)
		case "parameter-type":
			p[1].Type = 22
		case "command":
			command = 0
		}
		if _, err := planSmallTypeAdd(command, legacy.TextFromString(auth.WAPSmallTypeAddCommand), p); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
			t.Fatal(kind, err)
		}
	}
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := (&WAPBLLConnection{CommandDB: db}).ExecuteWAPSmallTypeAdd(context.Background(), 0, nil, nil); err == nil || errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal("Open did not precede plan", err)
	}
	r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{CommandDB: db}, nil }}
	b, err := r.NewSmallTypeBLL(context.Background(), legacy.Text{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Add(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("model did not precede Open", err)
	}
}

func TestWAPSmallTypeAddSQLNativeFailureAndPostCommitScalarCases(t *testing.T) {
	for _, kind := range []string{"native", "identity-error", "null-object", "DBNull"} {
		t.Run(kind, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			smallTypeAddExpectSession(mock, 1)
			smallTypeAddExpectMetadata(t, mock, "GRANT ALL PRIVILEGES ON *.* TO `root`@`localhost`", 0)
			m := smallTypeAddTestModel()
			failure := errors.New("actual scalar query failure")
			exec := mock.ExpectExec(regexp.QuoteMeta(smallTypeAddSQL)).WithArgs(m.SiteID, m.SubclassName.String(), m.Maker, m.Rank, m.SysType.String())
			if kind == "native" {
				exec.WillReturnError(&mysql.MySQLError{Number: 1406, Message: "actual native failure"})
			} else {
				exec.WillReturnResult(sqlmock.NewResult(102, 1))
				query := mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()"))
				if kind == "identity-error" {
					query.WillReturnError(failure)
				} else {
					rows := sqlmock.NewRows([]string{"id"})
					if kind == "DBNull" {
						rows.AddRow(driver.Value(nil))
					}
					query.WillReturnRows(rows)
				}
			}
			b, err := (&WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{CommandDB: db}, nil }}).NewSmallTypeBLL(context.Background(), legacy.Text{})
			if err != nil {
				t.Fatal(err)
			}
			got, err := b.Add(m)
			switch kind {
			case "native", "DBNull":
				if !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
					t.Fatal(err)
				}
			case "identity-error":
				if err != failure {
					t.Fatal(err)
				}
			case "null-object":
				if err != nil || got != 1 {
					t.Fatal(got, err)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
