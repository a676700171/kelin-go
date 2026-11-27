package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeForumDetailActionMock(t *testing.T) (NativeForumDetailActionRepository, sqlmock.Sqlmock) {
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
	return NativeForumDetailActionRepository{DB: db, Timeout: time.Second, Binding: NativeMemberCommonEffectsBinding{"server", "owned", "actor@host"}}, mock
}

func nativeForumDetailActionExpectGuard(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	nativeOnlineBinding(mock, "server")
	ddl := nativeForumDetailWitness(t, "online_visit_user_20261107.sql")
	if !adminSiteSettingsDDLProven(ddl) {
		t.Fatal("action-state user witness is not the identity reader's proven DDL")
	}
	mock.ExpectQuery("SHOW CREATE TABLE `user`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("user", ddl))
}

func TestNativeForumDetailActionReadsPersistedMillisecondsAndEmptyState(t *testing.T) {
	for _, state := range []string{"", "0", "1"} {
		t.Run("state="+state, func(t *testing.T) {
			r, mock := nativeForumDetailActionMock(t)
			nativeForumDetailActionExpectGuard(t, mock)
			mock.ExpectQuery(nativeForumDetailActionReadSQL).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows(nativeForumDetailActionColumns).AddRow(1001, 1000, "2026-11-15 23:59:59.125000", state))
			got, err := r.ReadActionState(context.Background(), 1000, 1001)
			_, zone := got.ActionTime.Zone()
			wantState := state
			if wantState == "" {
				wantState = "0"
			}
			if err != nil || got.SiteID != 1000 || got.UserID != 1001 || got.ActionState != wantState || got.ActionTime.Nanosecond() != 125000000 || zone != 8*60*60 || got.ActionTime.Format("2006-01-02 15:04:05") != "2026-11-15 23:59:59" {
				t.Fatalf("state=%+v err=%v", got, err)
			}
			if strings.Contains(nativeForumDetailActionReadSQL, "COALESCE") || strings.Contains(nativeForumDetailActionReadSQL, "NOW()") {
				t.Fatal("action-state read replaced persisted state with a default")
			}
		})
	}
}

func TestNativeForumDetailActionProjectsLatestDALNULLAndEmptyCells(t *testing.T) {
	for _, tc := range []struct {
		name         string
		clock, state any
		year         int
		wantState    string
	}{{"both-null", nil, nil, 1, "0"}, {"both-empty", "", "", 1, "0"}, {"null-clock", nil, "1", 1, "1"}, {"null-state", "2026-11-15 23:59:59.000000", nil, 2026, "0"}} {
		t.Run(tc.name, func(t *testing.T) {
			r, mock := nativeForumDetailActionMock(t)
			nativeForumDetailActionExpectGuard(t, mock)
			mock.ExpectQuery(nativeForumDetailActionReadSQL).WithArgs(int64(1000), int64(1001)).WillReturnRows(sqlmock.NewRows(nativeForumDetailActionColumns).AddRow(1001, 1000, tc.clock, tc.state))
			got, err := r.ReadActionState(context.Background(), 1000, 1001)
			if err != nil || got.SiteID != 1000 || got.UserID != 1001 || got.ActionTime.Year() != tc.year || got.ActionState != tc.wantState {
				t.Fatalf("source projection=%+v err=%v", got, err)
			}
			if tc.year == 1 && (got.ActionTime.Month() != time.January || got.ActionTime.Day() != 1 || got.ActionTime.Hour() != 0 || got.ActionTime.Minute() != 0 || got.ActionTime.Second() != 0 || got.ActionTime.Nanosecond() != 0 || got.ActionTime.Location().String() != "Asia/Shanghai") {
				t.Fatal("latest model's CLR minimum date was not reproduced")
			}
		})
	}
}

func TestNativeForumDetailActionRejectsMissingDuplicateForeignAndMalformedRows(t *testing.T) {
	for _, kind := range []string{"missing", "duplicate", "foreign-site", "foreign-user", "zero-date", "malformed-date", "oversize-state", "bad-columns"} {
		t.Run(kind, func(t *testing.T) {
			r, mock := nativeForumDetailActionMock(t)
			nativeForumDetailActionExpectGuard(t, mock)
			var user, site, clock, state any = 1001, 1000, "2026-11-15 23:59:59.000000", "0"
			columns := nativeForumDetailActionColumns
			switch kind {
			case "foreign-site":
				site = 2000
			case "foreign-user":
				user = 1002
			case "zero-date":
				clock = "0000-00-00 00:00:00.000000"
			case "malformed-date":
				clock = "2026-11-15"
			case "oversize-state":
				state = "01"
			case "bad-columns":
				columns = []string{"userid", "siteid", "otherTime", "actionState"}
			}
			rows := sqlmock.NewRows(columns)
			if kind != "missing" {
				rows.AddRow(user, site, clock, state)
			}
			if kind == "duplicate" {
				rows.AddRow(user, site, clock, state)
			}
			mock.ExpectQuery(nativeForumDetailActionReadSQL).WithArgs(int64(1000), int64(1001)).WillReturnRows(rows)
			got, err := r.ReadActionState(context.Background(), 1000, 1001)
			if !errors.Is(err, ErrNativeForumDetailActionPending) || got != (NativeForumDetailActionState{}) {
				t.Fatalf("kind=%s state=%+v err=%v", kind, got, err)
			}
		})
	}
}

func TestNativeForumDetailActionBindingAndFullDDLStopBeforeDataRead(t *testing.T) {
	for _, kind := range []string{"foreign-binding", "unproven-ddl", "wrong-table"} {
		t.Run(kind, func(t *testing.T) {
			r, mock := nativeForumDetailActionMock(t)
			if kind == "foreign-binding" {
				nativeOnlineBinding(mock, "other-server")
			} else {
				nativeOnlineBinding(mock, "server")
				table, ddl := "user", nativeForumDetailWitness(t, "online_visit_user_20261107.sql")
				if kind == "wrong-table" {
					table = "other_user"
				} else {
					ddl = strings.Replace(ddl, "`actionTime` datetime(3)", "`actionTime` datetime", 1)
				}
				mock.ExpectQuery("SHOW CREATE TABLE `user`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, ddl))
			}
			if _, err := r.ReadActionState(context.Background(), 1000, 1001); !errors.Is(err, ErrNativeForumDetailActionPending) {
				t.Fatalf("kind=%s err=%v", kind, err)
			}
		})
	}
}

func TestNativeForumDetailActionReadErrorNeverReturnsDefaultState(t *testing.T) {
	r, mock := nativeForumDetailActionMock(t)
	nativeForumDetailActionExpectGuard(t, mock)
	fault := errors.New("owned action-state read fault")
	mock.ExpectQuery(nativeForumDetailActionReadSQL).WithArgs(int64(1000), int64(1001)).WillReturnError(fault)
	got, err := r.ReadActionState(context.Background(), 1000, 1001)
	if !errors.Is(err, fault) || !errors.Is(err, ErrNativeForumDetailActionPending) || got != (NativeForumDetailActionState{}) {
		t.Fatalf("state=%+v err=%v", got, err)
	}
}

func TestNativeForumDetailActionRejectsGuestAndMissingDependenciesWithoutRead(t *testing.T) {
	r, _ := nativeForumDetailActionMock(t)
	for _, ids := range [][2]int64{{1000, 0}, {0, 1001}, {1000, -1}} {
		if _, err := r.ReadActionState(context.Background(), ids[0], ids[1]); !errors.Is(err, ErrNativeForumDetailActionPending) {
			t.Fatal("invalid action-state identity was accepted")
		}
	}
	if _, err := r.ReadActionState(nil, 1000, 1001); !errors.Is(err, ErrNativeForumDetailActionPending) {
		t.Fatal("nil action-state context was accepted")
	}
	if _, err := (NativeForumDetailActionRepository{}).ReadActionState(context.Background(), 1000, 1001); !errors.Is(err, ErrNativeForumDetailActionPending) {
		t.Fatal("unbound action-state reader was accepted")
	}
}
