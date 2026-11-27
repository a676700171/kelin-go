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
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func adShowWriteIncrementModel() *auth.WAPAdShowModel {
	x := legacy.TextFromString
	return &auth.WAPAdShowModel{ID: 71, SiteID: 1000, SysType: x("link"), SecondShowTop: x("T2"), SecondShowDown: x("D2"), ThreeShowTop: x("T3"), ThreeShowDown: x("D3"), HangBiaoShi: 4, MakerID: 22}
}

func adShowWriteIncrementParams(model *auth.WAPAdShowModel, update bool) []*auth.WAPAdShowWriteParameter {
	names := []string{"@siteid", "@systype", "@secondShowTop", "@secondShowDown", "@threeShowTop", "@threeShowDown", "@HangBiaoShi", "@makerID"}
	types := []int32{0, 12, 12, 12, 12, 12, 8, 0}
	values := []any{model.SiteID, model.SysType, model.SecondShowTop, model.SecondShowDown, model.ThreeShowTop, model.ThreeShowDown, model.HangBiaoShi, model.MakerID}
	if update {
		names = append([]string{"@id"}, names...)
		names[8] = "@makerid"
		types = append([]int32{0}, types...)
		values = append([]any{model.ID}, values...)
	}
	params := make([]*auth.WAPAdShowWriteParameter, len(names))
	for i, name := range names {
		value := values[i]
		if text, ok := value.(legacy.Text); ok && text == nil {
			value = &auth.WAPCountDBNull{}
		}
		params[i] = &auth.WAPAdShowWriteParameter{Name: legacy.TextFromString(name), Type: types[i], Value: value}
	}
	return params
}

func adShowWriteIncrementBLL(t *testing.T) (*WAPAdShowBLL, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})
	return &WAPAdShowBLL{ctx: context.Background(), dal: &wapAdShowDAL{connection: &WAPBLLConnection{CommandDB: db}}}, mock
}

func adShowWriteIncrementGuard(mock sqlmock.Sqlmock, insert bool, ddl, grants string, triggers int) {
	mock.ExpectQuery(regexp.QuoteMeta(linkAddSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "encoding", "results", "database", "roles", "packet", "increment", "offset"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned_fixture", "NONE", 1<<24, 1, 1))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `sys_ad_show`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("sys_ad_show", ddl))
	if ddl != adShowWriteDDL {
		return
	}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grants)).RowsWillBeClosed()
	if !strings.Contains(grants, "ALL PRIVILEGES") && !strings.Contains(grants, "TRIGGER") {
		return
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='sys_ad_show'")).WillReturnRows(sqlmock.NewRows([]string{"triggers"}).AddRow(triggers))
	if triggers != 0 || !insert {
		return
	}
	mock.ExpectExec(regexp.QuoteMeta("SET SESSION information_schema_stats_expiry=0")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='sys_ad_show' AND TABLE_TYPE='BASE TABLE'")).WillReturnRows(sqlmock.NewRows([]string{"AUTO_INCREMENT"}).AddRow(19))
}

func adShowWriteIncrementArgs(update bool) []driver.Value {
	args := []driver.Value{int64(1000), "link", "T2", "D2", "T3", "D3", int64(4), int64(22)}
	if update {
		args = append(args, int64(71))
	}
	return args
}

const adShowWriteIncrementGrants = "GRANT ALL PRIVILEGES ON *.* TO `fixture`@`127.0.0.1`"

// Prepared finite sqlmock coverage only, not native MySQL/CLR qualification.
func TestWAPAdShowStorageWriteIncrement(t *testing.T) {
	t.Run("add-eight-positionals-without-model-id", func(t *testing.T) {
		plan, err := planAdShowWrite(adShowWriteIncrementParams(adShowWriteIncrementModel(), false), false)
		if err != nil || plan.query != adShowInsertSQL || !reflect.DeepEqual(plan.args, []any{int64(1000), "link", "T2", "D2", "T3", "D3", int64(4), int64(22)}) {
			t.Fatal(plan, err)
		}
	})
	t.Run("update-nine-provider-order-id-last-sql", func(t *testing.T) {
		plan, err := planAdShowWrite(adShowWriteIncrementParams(adShowWriteIncrementModel(), true), true)
		if err != nil || plan.query != adShowUpdateSQL || !reflect.DeepEqual(plan.args, []any{int64(1000), "link", "T2", "D2", "T3", "D3", int64(4), int64(22), int64(71)}) {
			t.Fatal(plan, err)
		}
	})
	t.Run("ntext-not-limited-to-sixteen-or-four-thousand", func(t *testing.T) {
		model := adShowWriteIncrementModel()
		model.SecondShowTop = legacy.TextFromString(strings.Repeat("x", 4097))
		plan, err := planAdShowWrite(adShowWriteIncrementParams(model, false), false)
		if err != nil || plan.args[2] != model.SecondShowTop.String() || plan.packetBytes <= 4097 {
			t.Fatal(plan, err)
		}
	})
	t.Run("hang-provider-overflow-precedes-systype-width", func(t *testing.T) {
		model := adShowWriteIncrementModel()
		model.SysType = legacy.TextFromString(strings.Repeat("x", 21))
		model.HangBiaoShi = math.MaxInt64
		if _, err := planAdShowWrite(adShowWriteIncrementParams(model, false), false); !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal(err)
		}
	})
	t.Run("four-null-ntext-values-preserved", func(t *testing.T) {
		model := adShowWriteIncrementModel()
		model.SecondShowTop, model.SecondShowDown, model.ThreeShowTop, model.ThreeShowDown = nil, nil, nil, nil
		plan, err := planAdShowWrite(adShowWriteIncrementParams(model, false), false)
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range plan.args[2:6] {
			if value != nil {
				t.Fatal(plan.args)
			}
		}
	})
	t.Run("null-required-type-is-pending-not-empty", func(t *testing.T) {
		model := adShowWriteIncrementModel()
		model.SysType = nil
		if _, err := planAdShowWrite(adShowWriteIncrementParams(model, false), false); !errors.Is(err, ErrWAPAdShowStoragePending) {
			t.Fatal(err)
		}
	})
	t.Run("complete-ddl-except-moving-allocator", func(t *testing.T) {
		if !adShowWriteDDLMatches(strings.Replace(adShowWriteDDL, " ENGINE=InnoDB ", " ENGINE=InnoDB AUTO_INCREMENT=23 ", 1)) {
			t.Fatal("moving allocator only")
		}
		for _, ddl := range []string{strings.Replace(adShowWriteDDL, "varchar(20)", "varchar(21)", 1), strings.Replace(adShowWriteDDL, "UNIQUE KEY `PK_id`", "KEY `PK_id`", 1), strings.Replace(adShowWriteDDL, "longtext", "varchar(16)", 1)} {
			if adShowWriteDDLMatches(ddl) {
				t.Fatal(ddl)
			}
		}
	})
	t.Run("add-scalar-return-conversion-with-unchanged-model-id", func(t *testing.T) {
		b, mock := adShowWriteIncrementBLL(t)
		model := adShowWriteIncrementModel()
		adShowWriteIncrementGuard(mock, true, adShowWriteDDL, adShowWriteIncrementGrants, 0)
		mock.ExpectExec(regexp.QuoteMeta(adShowInsertSQL)).WithArgs(adShowWriteIncrementArgs(false)...).WillReturnResult(sqlmock.NewResult(19, 1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(19))
		if id, err := b.Add(model); err != nil || id != 19 || model.ID != 71 || b.dal.connection.CommandDB.Stats().InUse != 0 {
			t.Fatal(id, err, model)
		}
	})
	t.Run("update-zero-rows-with-no-identity-query", func(t *testing.T) {
		b, mock := adShowWriteIncrementBLL(t)
		adShowWriteIncrementGuard(mock, false, adShowWriteDDL, adShowWriteIncrementGrants, 0)
		mock.ExpectExec(regexp.QuoteMeta(adShowUpdateSQL)).WithArgs(adShowWriteIncrementArgs(true)...).WillReturnResult(sqlmock.NewResult(0, 0))
		if err := b.Update(adShowWriteIncrementModel()); err != nil || b.dal.connection.CommandDB.Stats().InUse != 0 {
			t.Fatal(err)
		}
	})
	for _, fixture := range []struct {
		name     string
		identity driver.Value
		overflow bool
	}{{"postinsert-overflow", int64(math.MaxInt32) + 1, true}, {"postinsert-dbnull", nil, false}} {
		t.Run(fixture.name, func(t *testing.T) {
			b, mock := adShowWriteIncrementBLL(t)
			adShowWriteIncrementGuard(mock, true, adShowWriteDDL, adShowWriteIncrementGrants, 0)
			mock.ExpectExec(regexp.QuoteMeta(adShowInsertSQL)).WithArgs(adShowWriteIncrementArgs(false)...).WillReturnResult(sqlmock.NewResult(19, 1))
			mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(fixture.identity))
			_, err := b.Add(adShowWriteIncrementModel())
			var cast *auth.WAPAdShowIdentityDBNullError
			if fixture.overflow && !errors.Is(err, legacy.ErrCLROverflow) || !fixture.overflow && !errors.As(err, &cast) || b.dal.connection.CommandDB.Stats().InUse != 0 {
				t.Fatal(err)
			}
		})
	}
	t.Run("scalar-no-row-null-object-is-one", func(t *testing.T) {
		b, mock := adShowWriteIncrementBLL(t)
		adShowWriteIncrementGuard(mock, true, adShowWriteDDL, adShowWriteIncrementGrants, 0)
		mock.ExpectExec(regexp.QuoteMeta(adShowInsertSQL)).WithArgs(adShowWriteIncrementArgs(false)...).WillReturnResult(sqlmock.NewResult(19, 1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}))
		if id, err := b.Add(adShowWriteIncrementModel()); err != nil || id != 1 {
			t.Fatal(id, err)
		}
	})
	t.Run("trigger-profile-rejects-before-write", func(t *testing.T) {
		b, mock := adShowWriteIncrementBLL(t)
		adShowWriteIncrementGuard(mock, true, adShowWriteDDL, adShowWriteIncrementGrants, 1)
		if _, err := b.Add(adShowWriteIncrementModel()); !errors.Is(err, ErrWAPAdShowStoragePending) {
			t.Fatal(err)
		}
	})
	t.Run("ddl-profile-rejects-before-grants-or-write", func(t *testing.T) {
		b, mock := adShowWriteIncrementBLL(t)
		adShowWriteIncrementGuard(mock, false, "wrong ddl", adShowWriteIncrementGrants, 0)
		if err := b.Update(adShowWriteIncrementModel()); !errors.Is(err, ErrWAPAdShowStoragePending) {
			t.Fatal(err)
		}
	})
	t.Run("missing-existing-visibility-does-not-grant", func(t *testing.T) {
		b, mock := adShowWriteIncrementBLL(t)
		adShowWriteIncrementGuard(mock, false, adShowWriteDDL, "GRANT SELECT ON *.* TO `fixture`@`127.0.0.1`", 0)
		if err := b.Update(adShowWriteIncrementModel()); !errors.Is(err, ErrWAPAdShowStoragePending) {
			t.Fatal(err)
		}
	})
	t.Run("closed-pool-open-error-precedes-hang-overflow", func(t *testing.T) {
		b, _ := adShowWriteIncrementBLL(t)
		b.dal.connection.CommandDB.Close()
		model := adShowWriteIncrementModel()
		model.HangBiaoShi = math.MaxInt64
		if _, err := b.Add(model); err == nil || errors.Is(err, legacy.ErrCLROverflow) || !strings.Contains(err.Error(), "database is closed") {
			t.Fatal(err)
		}
	})
	t.Run("identity-query-error-does-not-compensate-insert", func(t *testing.T) {
		b, mock := adShowWriteIncrementBLL(t)
		probe := errors.New("identity read failed")
		adShowWriteIncrementGuard(mock, true, adShowWriteDDL, adShowWriteIncrementGrants, 0)
		mock.ExpectExec(regexp.QuoteMeta(adShowInsertSQL)).WithArgs(adShowWriteIncrementArgs(false)...).WillReturnResult(sqlmock.NewResult(19, 1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnError(probe)
		if _, err := b.Add(adShowWriteIncrementModel()); !errors.Is(err, probe) {
			t.Fatal(err)
		}
	})
}
