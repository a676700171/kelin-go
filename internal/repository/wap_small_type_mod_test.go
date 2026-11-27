package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func smallTypeModExpectSession(mock sqlmock.Sqlmock, mode string, packet int64) {
	mock.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow(mode, "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", packet))
}

func smallTypeGetModelTestParams(id int64) []*auth.WAPSmallTypeParameter {
	return []*auth.WAPSmallTypeParameter{{Name: legacy.TextFromString("@id"), Type: 0, Value: id}}
}

func smallTypeUpdateTestParams(t *testing.T, model *auth.WAPSmallTypeModel) []*auth.WAPSmallTypeParameter {
	t.Helper()
	var captured []*auth.WAPSmallTypeParameter
	err := auth.WAPSmallTypeUpdate(model, auth.WAPSmallTypeDALUpdateSteps{
		Connection: func() (any, error) { return nil, nil },
		ExecuteNonQuery: func(_ any, _ int32, _ legacy.Text, p []*auth.WAPSmallTypeParameter) (int64, error) {
			captured = p
			return 0, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return captured
}

func smallTypeGetModelTestRows(values ...driver.Value) *sqlmock.Rows {
	columns := make([]*sqlmock.Column, 6)
	for i, name := range smallTypeListColumns[:6] {
		columns[i] = sqlmock.NewColumn(name).OfType([]string{"BIGINT", "BIGINT", "VARCHAR", "BIGINT", "BIGINT", "VARCHAR"}[i], "")
	}
	rows := sqlmock.NewRowsWithColumnDefinition(columns...)
	if values != nil {
		rows.AddRow(values...)
	}
	return rows
}

func TestWAPSmallTypeModGetModelSQLIDOnlySavedOwnerRawSignedAndAbsent(t *testing.T) {
	for _, absent := range []bool{false, true} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		smallTypeExpectGuard(mock, smallTypeCapturedDDL(t))
		rows := smallTypeGetModelTestRows()
		if !absent {
			rows = smallTypeGetModelTestRows(int64(2147483648), int64(-1000), " raw '<&> ", int64(math.MinInt64), int64(math.MaxInt64), "other-type")
		}
		mock.ExpectQuery(regexp.QuoteMeta(smallTypeGetModelSQL)).WithArgs(int64(2147483648)).WillReturnRows(rows).RowsWillBeClosed()
		owner, resolves := &WAPBLLConnection{CommandDB: db}, 0
		r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return owner, nil }}
		b, err := r.NewSmallTypeBLL(context.Background(), legacy.TextFromString("saved-mod"))
		if err != nil {
			t.Fatal(err)
		}
		r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
			t.Fatal("GetModel re-resolved provider")
			return nil, nil
		}
		got, err := b.GetModel(2147483648)
		if err != nil || resolves != 1 || absent && got != nil {
			t.Fatal(got, err, resolves)
		}
		if !absent && (got == nil || got.ID != 2147483648 || got.SiteID != -1000 || got.Maker != math.MinInt64 || got.Rank != math.MaxInt64 || got.SubclassName.String() != " raw '<&> " || got.SysType.String() != "other-type") {
			t.Fatal("id-only read filtered or changed model", got)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPSmallTypeModGetModelProjectionTypesAndStorageStayPending(t *testing.T) {
	for _, kind := range []string{"projection", "type", "null", "noncanonical", "utf16-wide"} {
		t.Run(kind, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			smallTypeExpectGuard(mock, smallTypeCapturedDDL(t))
			values := []driver.Value{int64(1), int64(2), "raw", int64(3), int64(4), "card"}
			rows := smallTypeGetModelTestRows(values...)
			switch kind {
			case "projection":
				rows = sqlmock.NewRows([]string{"id"}).AddRow(int64(1))
			case "type":
				columns := make([]*sqlmock.Column, 6)
				for i, name := range smallTypeListColumns[:6] {
					columns[i] = sqlmock.NewColumn(name).OfType("DOUBLE", "")
				}
				rows = sqlmock.NewRowsWithColumnDefinition(columns...).AddRow(values...)
			case "null":
				values[2] = nil
				rows = smallTypeGetModelTestRows(values...)
			case "noncanonical":
				values[3] = "3.0"
				rows = smallTypeGetModelTestRows(values...)
			case "utf16-wide":
				values[2] = strings.Repeat("x", 199) + "\U0001f600"
				rows = smallTypeGetModelTestRows(values...)
			}
			mock.ExpectQuery(regexp.QuoteMeta(smallTypeGetModelSQL)).WithArgs(int64(1)).WillReturnRows(rows).RowsWillBeClosed()
			_, err = (&WAPBLLConnection{CommandDB: db}).QueryWAPSmallTypeGetModel(context.Background(), 1, legacy.TextFromString(auth.WAPSmallTypeGetModelCommand), smallTypeGetModelTestParams(1))
			if !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
				t.Fatal(kind, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPSmallTypeModUpdateSQLRawCrossSiteNoRowCountOrIdentity(t *testing.T) {
	for _, id := range []int64{math.MinInt64, math.MaxInt64} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		m := smallTypeAddTestModel()
		m.ID, m.SiteID, m.Maker = id, -2000, math.MinInt64
		smallTypeModExpectSession(mock, "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES", 67108864)
		smallTypeAddExpectMetadata(t, mock, "GRANT UPDATE, TRIGGER ON `kelin`.`wap2_smalltype` TO `kelin`@`localhost`", 0)
		// Both result accessors fail: the original void Update must inspect neither.
		mock.ExpectExec(regexp.QuoteMeta(smallTypeUpdateSQL)).WithArgs(m.SiteID, m.SubclassName.String(), m.Maker, m.Rank, m.SysType.String(), m.ID).WillReturnResult(sqlmock.NewErrorResult(errors.New("result must not be inspected")))
		owner, resolves := &WAPBLLConnection{CommandDB: db}, 0
		r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { resolves++; return owner, nil }}
		b, err := r.NewSmallTypeBLL(context.Background(), legacy.TextFromString("saved-update"))
		if err != nil {
			t.Fatal(err)
		}
		r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("Update re-resolved provider"); return nil, nil }
		if err := b.Update(m); err != nil || resolves != 1 {
			t.Fatal(err, resolves)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWAPSmallTypeModPlansAndModelOpenOrdering(t *testing.T) {
	if id, err := planSmallTypeGetModel(1, legacy.TextFromString(auth.WAPSmallTypeGetModelCommand), smallTypeGetModelTestParams(math.MinInt64)); err != nil || id != math.MinInt64 {
		t.Fatal(id, err)
	}
	for _, kind := range []string{"command", "source", "count", "type", "box", "name"} {
		command, source, params := int32(1), legacy.TextFromString(auth.WAPSmallTypeGetModelCommand), smallTypeGetModelTestParams(1)
		switch kind {
		case "command":
			command = 4
		case "source":
			source = append(source, ' ')
		case "count":
			params = nil
		case "type":
			params[0].Type = 8
		case "box":
			params[0].Value = int32(1)
		case "name":
			params[0].Name = legacy.TextFromString("@siteid")
		}
		if _, err := planSmallTypeGetModel(command, source, params); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
			t.Fatal(kind, err)
		}
	}
	m := smallTypeAddTestModel()
	m.ID = math.MaxInt64
	m.SubclassName = legacy.TextFromString(strings.Repeat("x", 198) + "\U0001f600")
	params := smallTypeUpdateTestParams(t, m)
	plan, err := planSmallTypeUpdate(1, legacy.TextFromString(auth.WAPSmallTypeUpdateCommand), params)
	if err != nil || !reflect.DeepEqual(plan.args, []any{m.SiteID, m.SubclassName.String(), m.Maker, m.Rank, m.SysType.String(), m.ID}) {
		t.Fatal(plan, err)
	}
	for _, kind := range []string{"command", "name", "type", "numeric-box", "null", "wide", "surrogate", "type51"} {
		params := smallTypeUpdateTestParams(t, m)
		command := int32(1)
		switch kind {
		case "command":
			command = 4
		case "name":
			params[0].Name = legacy.TextFromString("@siteid")
		case "type":
			params[0].Type = 8
		case "numeric-box":
			params[0].Value = int32(1)
		case "null":
			params[2].Value = legacy.Text(nil)
		case "wide":
			params[2].Value = legacy.TextFromString(strings.Repeat("x", 199) + "\U0001f600")
		case "surrogate":
			params[2].Value = legacy.Text{0xd800}
		case "type51":
			params[5].Value = legacy.TextFromString(strings.Repeat("x", 51))
		}
		if _, err := planSmallTypeUpdate(command, legacy.TextFromString(auth.WAPSmallTypeUpdateCommand), params); !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
			t.Fatal(kind, err)
		}
	}
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	c := &WAPBLLConnection{CommandDB: db}
	if _, err := c.ExecuteWAPSmallTypeUpdate(context.Background(), 0, nil, nil); err == nil || errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal("Update plan preceded Open", err)
	}
	if _, err := c.QueryWAPSmallTypeGetModel(context.Background(), 0, nil, nil); err == nil || errors.Is(err, auth.ErrWAPSmallTypeListPending) {
		t.Fatal("GetModel plan preceded Open", err)
	}
	b := &WAPSmallTypeBLL{dal: &wapSmallTypeDAL{connection: c}, ctx: context.Background()}
	if err := b.Update(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil model did not precede Open", err)
	}
}

func TestWAPSmallTypeModUpdateGuardsPreventWrite(t *testing.T) {
	for _, kind := range []string{"mode", "packet", "ddl", "visibility", "trigger"} {
		t.Run(kind, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mode, packet := "STRICT_TRANS_TABLES", int64(67108864)
			if kind == "mode" {
				mode = "NO_BACKSLASH_ESCAPES"
			}
			if kind == "packet" {
				packet = 4096
			}
			smallTypeModExpectSession(mock, mode, packet)
			if kind == "ddl" {
				mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap2_smalltype`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap2_smalltype", strings.Replace(smallTypeCapturedDDL(t), "DEFAULT '0'", "DEFAULT '1'", 1)))
			} else if kind != "mode" && kind != "packet" {
				grant, triggers := "GRANT UPDATE, TRIGGER ON `kelin`.`wap2_smalltype` TO `kelin`@`localhost`", int64(0)
				if kind == "visibility" {
					grant = "GRANT UPDATE ON `kelin`.`wap2_smalltype` TO `kelin`@`localhost`"
				}
				if kind == "trigger" {
					triggers = 1
				}
				smallTypeAddExpectMetadata(t, mock, grant, triggers)
			}
			_, err = (&WAPBLLConnection{CommandDB: db}).ExecuteWAPSmallTypeUpdate(context.Background(), 1, legacy.TextFromString(auth.WAPSmallTypeUpdateCommand), smallTypeUpdateTestParams(t, smallTypeAddTestModel()))
			if !errors.Is(err, auth.ErrWAPSmallTypeListPending) {
				t.Fatal(kind, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPSmallTypeModActualErrorsAndPinnedControlledReceivers(t *testing.T) {
	for _, operation := range []string{"read", "update"} {
		for _, native := range []bool{false, true} {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			failure := errors.New("actual command failure")
			if native {
				failure = &mysql.MySQLError{Number: 1406, Message: "actual native SQL failure"}
			}
			c := &WAPBLLConnection{CommandDB: db}
			if operation == "read" {
				smallTypeExpectGuard(mock, smallTypeCapturedDDL(t))
				mock.ExpectQuery(regexp.QuoteMeta(smallTypeGetModelSQL)).WithArgs(int64(1)).WillReturnError(failure)
				_, err = c.QueryWAPSmallTypeGetModel(context.Background(), 1, legacy.TextFromString(auth.WAPSmallTypeGetModelCommand), smallTypeGetModelTestParams(1))
			} else {
				smallTypeModExpectSession(mock, "STRICT_TRANS_TABLES", 67108864)
				smallTypeAddExpectMetadata(t, mock, "GRANT ALL PRIVILEGES ON *.* TO `root`@`localhost`", 0)
				mock.ExpectExec(regexp.QuoteMeta(smallTypeUpdateSQL)).WillReturnError(failure)
				_, err = c.ExecuteWAPSmallTypeUpdate(context.Background(), 1, legacy.TextFromString(auth.WAPSmallTypeUpdateCommand), smallTypeUpdateTestParams(t, smallTypeAddTestModel()))
			}
			if !errors.Is(err, failure) || native && !errors.Is(err, auth.ErrWAPSmallTypeListPending) || !native && err != failure {
				t.Fatal(operation, native, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		}
	}
	owner := &WAPBLLConnection{}
	b := &WAPSmallTypeBLL{dal: &wapSmallTypeDAL{connection: owner}, ctx: context.Background()}
	calls := 0
	get := auth.WAPSmallTypeDALGetModelSteps{Connection: func() (any, error) { t.Fatal("substituted GetModel connection"); return nil, nil }, ExecuteDataset: func(saved any, _ int32, _ legacy.Text, _ []*auth.WAPSmallTypeParameter) (*auth.WAPCounterDataset, error) {
		calls++
		if saved != owner {
			t.Fatal("lost GetModel saved receiver")
		}
		return auth.NewWAPCounterDataset(nil), nil
	}}
	if got, err := b.GetModelControlled(1, get); err != nil || got != nil {
		t.Fatal(got, err)
	}
	update := auth.WAPSmallTypeDALUpdateSteps{Connection: func() (any, error) { t.Fatal("substituted Update connection"); return nil, nil }, ExecuteNonQuery: func(saved any, _ int32, _ legacy.Text, _ []*auth.WAPSmallTypeParameter) (int64, error) {
		calls++
		if saved != owner {
			t.Fatal("lost Update saved receiver")
		}
		return -1, nil
	}}
	if err := b.UpdateControlled(smallTypeAddTestModel(), update); err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
}
