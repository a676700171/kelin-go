package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceReactionCounterScopeDoesNotExpandOldGate(t *testing.T) {
	ddl := onlineBBSViewSchema(t)
	for _, kind := range []string{"0", "+1", "-1", "01", " 1", ""} {
		repo, mock := testRepo(t)
		r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
			return &WAPBLLConnection{CommandDB: repo.DB, userVisitWriteFoundRows: true}, nil
		}}
		b, err := r.NewBBSListBLL(context.Background(), legacy.TextFromString("saved"))
		if err != nil {
			t.Fatal(err)
		}
		if err := b.UpdateReferenceReaction(legacy.TextFromString("1000"), legacy.TextFromString("568"), legacy.TextFromString(kind)); !errors.Is(err, auth.ErrWAPReferenceAjaxPending) {
			t.Fatal(kind, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
	for _, column := range []string{"suport", "oppose"} {
		if wapBBSXiNuHanCommandDDLProven(wapBBSXiNuHanCommand{Column: column, Operator: "+"})(ddl) {
			t.Fatal("old shared gate expanded", column)
		}
	}
}

func TestWAPReferenceReactionSavedSQLAndGuard(t *testing.T) {
	for _, kind := range []string{"1", "2"} {
		for _, mode := range []string{"success", "zero", "overflow", "changed-DDL"} {
			repo, mock := testRepo(t)
			r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) {
				return &WAPBLLConnection{CommandDB: repo.DB, userVisitWriteFoundRows: true}, nil
			}}
			b, err := r.NewBBSListBLL(context.Background(), legacy.TextFromString("saved"))
			if err != nil {
				t.Fatal(err)
			}
			r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("resolved twice"); return nil, nil }
			expectOnlineBBSViewSession(mock, "STRICT_TRANS_TABLES")
			ddl := onlineBBSViewSchema(t)
			if mode == "changed-DDL" {
				ddl = strings.Replace(ddl, "`suport` bigint", "`suport` bigint unsigned", 1)
			}
			expectOnlineBBSViewDDL(mock, ddl)
			if mode != "changed-DDL" {
				mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT SELECT, UPDATE, TRIGGER ON `kelin\\_runtime\\_work\\_scope`.* TO `actor`@`127.0.0.1`"))
				mock.ExpectQuery("SELECT @@global.partial_revokes").WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(0))
				mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbs'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				column := "suport"
				if kind == "2" {
					column = "oppose"
				}
				exec := mock.ExpectExec("UPDATE `wap_bbs` SET `"+column+"`=`"+column+"` + 1  WHERE `userid`=? AND `id`=?").WithArgs(int64(1000), int64(568))
				if mode == "overflow" {
					exec.WillReturnError(&mysql.MySQLError{Number: 1690})
				} else {
					count := int64(1)
					if mode == "zero" {
						count = 0
					}
					exec.WillReturnResult(sqlmock.NewResult(0, count))
				}
			}
			err = b.UpdateReferenceReaction(legacy.TextFromString(" +01000 "), legacy.TextFromString("00568"), legacy.TextFromString(kind))
			switch mode {
			case "changed-DDL":
				if !errors.Is(err, ErrWAPBBSListStoragePending) {
					t.Fatal(mode, err)
				}
			case "overflow":
				var original *WAPBBSListSQLError
				if !errors.As(err, &original) || original.Number != 8115 {
					t.Fatal(err)
				}
			default:
				if err != nil {
					t.Fatal(mode, err)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		}
	}
}
