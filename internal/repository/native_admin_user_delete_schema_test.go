package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeAdminUserDeleteSchemaCaptureUsesBoundReadPoolAndAllCurrentTables(t *testing.T) {
	fixture, mock := nativeDirectAccountTestRepository(t)
	pool := fixture.Pool
	pool.CommandDB = nil
	witness := nativeDeleteRepositorySchema(t)
	nativeDirectAccountBinding(mock, false)
	for _, spec := range nativeAdminUserDeleteTables {
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + spec.table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(spec.table, witness.TableDDL[spec.table]))
	}
	nativeDirectAccountBinding(mock, false)
	got, err := CaptureNativeAdminUserDeleteSchema(context.Background(), pool)
	if err != nil || len(got.TableDDL) != 12 {
		t.Fatal(len(got.TableDDL), err)
	}
	for table, ddl := range witness.TableDDL {
		if got.TableDDL[table] != ddl {
			t.Fatal("DDL bytes normalized or lost", table)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminUserDeleteSchemaCaptureNeverReturnsPartialWitness(t *testing.T) {
	for _, scenario := range []string{"sql_error", "duplicate", "wrong_projection", "wrong_table"} {
		t.Run(scenario, func(t *testing.T) {
			fixture, mock := nativeDirectAccountTestRepository(t)
			witness := nativeDeleteRepositorySchema(t)
			nativeDirectAccountBinding(mock, false)
			mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_oauth`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_oauth", witness.TableDDL["wap_oauth"]))
			expect := mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`"))
			switch scenario {
			case "sql_error":
				expect.WillReturnError(errors.New("metadata unavailable"))
			case "duplicate":
				expect.WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", witness.TableDDL["user"]).AddRow("user", witness.TableDDL["user"]))
			case "wrong_projection":
				expect.WillReturnRows(sqlmock.NewRows([]string{"Table", "DDL"}).AddRow("user", witness.TableDDL["user"]))
			case "wrong_table":
				expect.WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("not_user", witness.TableDDL["user"]))
			}
			got, err := CaptureNativeAdminUserDeleteSchema(context.Background(), fixture.Pool)
			if err == nil || got.TableDDL != nil {
				t.Fatal("partial metadata became admitted witness", got, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminUserDeleteSchemaAndConstructorRefuseUnavailablePools(t *testing.T) {
	fixture, mock := nativeDirectAccountTestRepository(t)
	for _, ctx := range []context.Context{nil, context.Background()} {
		pool := fixture.Pool
		pool.ReadDB = nil
		got, err := CaptureNativeAdminUserDeleteSchema(ctx, pool)
		if err == nil || got.TableDDL != nil {
			t.Fatal(got, err)
		}
	}
	if _, err := NewNativeAdminDirectUserDeleteRepository(fixture.Pool, nativeDeleteRepositorySchema(t), &nativeDeleteRepositoryAuthorityFixture{}); err == nil {
		t.Fatal("read/command alias claimed real command provenance")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
